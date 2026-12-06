// ChargeMonitor dashboard (docs/desktop.md §7).
//
// The page polls GET /api/devices and GET /api/status every 2 seconds and
// renders the device cards. All data coming from the API is untrusted (the
// device name is chosen by the phone owner), so the DOM is built exclusively
// with element APIs and textContent. innerHTML is never used with API data.

'use strict';

const POLL_INTERVAL_MS = 2000;
const LOW_LEVEL_PERCENT = 20;
const MIN_PORT = 1024;
const MAX_PORT = 65535;

// The four states reported by the sender (docs/protocol.md).
const STATE_LABELS = {
  charging: 'Charging',
  full: 'Full',
  not_charging: 'Not charging',
  discharging: 'Discharging',
};

// The drop counters of docs/protocol.md §5.2 with their human readable
// labels. The keys are the JSON names of the counters object.
const DROP_REASONS = [
  ['rate_limited', 'Rate limited'],
  ['too_large', 'Datagram too large'],
  ['bad_format', 'Unknown datagram format'],
  ['plaintext_rejected', 'Plaintext packet rejected'],
  ['decrypt_failed', 'Decryption failed'],
  ['bad_json', 'Invalid JSON'],
  ['bad_field', 'Invalid field value'],
  ['registry_full', 'Device list full'],
];

const SVG_NS = 'http://www.w3.org/2000/svg';

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

// el creates an HTML element with the given class name and text content.
function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) {
    node.className = className;
  }
  if (text !== undefined && text !== null) {
    node.textContent = String(text);
  }
  return node;
}

// svgEl creates an SVG element with the given attributes.
function svgEl(tag, attrs) {
  const node = document.createElementNS(SVG_NS, tag);
  if (attrs) {
    for (const key of Object.keys(attrs)) {
      node.setAttribute(key, String(attrs[key]));
    }
  }
  return node;
}

// stateIcon returns a distinct inline SVG icon for a charging state.
// The icons are drawn locally: no network asset is ever loaded.
function stateIcon(state) {
  const svg = svgEl('svg', {
    class: 'state-icon state-icon-' + (STATE_LABELS[state] ? state : 'unknown'),
    viewBox: '0 0 24 24',
    width: '18',
    height: '18',
    role: 'img',
    'aria-hidden': 'true',
    focusable: 'false',
  });

  const body = svgEl('rect', {
    x: '2',
    y: '7',
    width: '17',
    height: '10',
    rx: '2.5',
    class: 'state-icon-outline',
  });
  svg.appendChild(body);
  svg.appendChild(svgEl('rect', { x: '20', y: '10', width: '2.5', height: '4', rx: '1', class: 'state-icon-outline' }));

  if (state === 'charging') {
    svg.appendChild(svgEl('path', { d: 'M12.6 2 L7 12.5 h3.4 L10 22 L16.4 10.5 h-3.6 Z', class: 'state-icon-fill' }));
  } else if (state === 'full') {
    svg.appendChild(svgEl('path', { d: 'M6.5 12.2 L10 15.7 L17.5 8.2', class: 'state-icon-stroke' }));
  } else if (state === 'not_charging') {
    svg.appendChild(svgEl('path', { d: 'M7 12 H17', class: 'state-icon-stroke' }));
  } else if (state === 'discharging') {
    svg.appendChild(svgEl('path', { d: 'M12 8 V16 M8.5 12.5 L12 16 L15.5 12.5', class: 'state-icon-stroke' }));
  }
  return svg;
}

// formatAge renders a duration in seconds as a human readable age.
function formatAge(seconds) {
  if (seconds === null || seconds === undefined || !isFinite(seconds) || seconds < 0) {
    return 'unknown';
  }
  const total = Math.floor(seconds);
  if (total < 60) {
    return total + ' s ago';
  }
  const minutes = Math.floor(total / 60);
  if (minutes < 60) {
    return minutes + ' min ago';
  }
  const hours = Math.floor(minutes / 60);
  if (hours < 24) {
    return hours + ' h ago';
  }
  return Math.floor(hours / 24) + ' d ago';
}

// sleep waits for the given number of milliseconds.
function sleep(ms) {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

// ---------------------------------------------------------------------------
// Card rendering
// ---------------------------------------------------------------------------

// card is one rendered device card.
class Card {
  constructor(device) {
    this.uid = device.uid;
    this.node = el('article', 'card');
    this.nameNode = el('h3', 'card-name');
    this.stateTextNode = el('span', 'state-text');
    this.ipNode = el('div', 'card-ip');
    this.lastSeenNode = el('div', 'card-lastseen');
    this.percentNode = el('div', 'battery-percent');
    this.fillNode = el('div', 'battery-fill');
    this.iconHolder = el('span', 'state-icon-holder');

    const battery = el('div', 'battery');
    const body = el('div', 'battery-body');
    body.appendChild(this.fillNode);
    battery.appendChild(el('div', 'battery-cap'));
    battery.appendChild(body);

    const gauge = el('div', 'card-gauge');
    gauge.appendChild(battery);
    gauge.appendChild(this.percentNode);

    const stateRow = el('div', 'card-state');
    stateRow.appendChild(this.iconHolder);
    stateRow.appendChild(this.stateTextNode);

    const info = el('div', 'card-info');
    info.appendChild(this.nameNode);
    info.appendChild(stateRow);
    info.appendChild(this.ipNode);
    info.appendChild(this.lastSeenNode);

    this.removeButton = el('button', 'card-remove', 'Remove');
    this.removeButton.type = 'button';

    this.node.appendChild(gauge);
    this.node.appendChild(info);
    this.node.appendChild(this.removeButton);

    // The age is counted from the value reported by the receiver, so that a
    // clock difference between the PC and the browser does not distort it.
    this.secondsSinceSeen = 0;
    this.secondsAtFetch = 0;
  }

  // update refreshes the card with a new device snapshot.
  update(device) {
    const level = Math.max(0, Math.min(100, Number(device.level) || 0));
    const state = typeof device.state === 'string' ? device.state : '';
    const online = device.online === true;

    this.nameNode.textContent = device.display_name || device.name || device.uid || 'Unknown device';
    this.ipNode.textContent = device.source_ip ? 'from ' + device.source_ip : 'source unknown';
    this.percentNode.textContent = level + '%';
    this.fillNode.style.height = level + '%';

    this.iconHolder.replaceChildren(stateIcon(state));
    this.stateTextNode.textContent = STATE_LABELS[state] || 'Unknown';

    this.secondsSinceSeen = Number(device.seconds_since_seen) || 0;
    this.secondsAtFetch = nowSeconds();

    this.node.classList.toggle('offline', !online);
    this.node.classList.toggle('low', level <= LOW_LEVEL_PERCENT);
    this.node.classList.toggle('online', online);

    this.updateAge();
  }

  // updateAge recomputes the "last seen" text from the local clock.
  updateAge() {
    const seconds = this.secondsSinceSeen + Math.max(0, nowSeconds() - this.secondsAtFetch);
    this.lastSeenNode.textContent = 'last seen ' + formatAge(seconds);
  }
}

// nowSeconds returns the current local time in whole seconds.
function nowSeconds() {
  return Math.floor(Date.now() / 1000);
}

// ---------------------------------------------------------------------------
// Page state
// ---------------------------------------------------------------------------

const state = {
  cards: new Map(), // uid -> Card
  canModify: false,
  // settingsDirty is true while the user is editing the settings form: the
  // polled values must not overwrite what is being typed.
  settingsDirty: false,
  // redirecting is true while the page waits for the dashboard to move to a
  // new address; the polls are stopped in the meantime.
  redirecting: false,
};

const dom = {
  banner: document.getElementById('banner'),
  bannerText: document.querySelector('#banner .banner-text'),
  message: document.getElementById('message'),
  devices: document.getElementById('devices'),
  emptyState: document.getElementById('empty-state'),
  udpPort: document.getElementById('udp-port'),
  dashboardUrl: document.getElementById('dashboard-url'),
  encryptionState: document.getElementById('encryption-state'),
  configNotice: document.getElementById('config-notice'),
  configNoticeText: document.getElementById('config-notice-text'),
  bindErrors: document.getElementById('bind-errors'),
  bindErrorsText: document.getElementById('bind-errors-text'),

  publicKey: document.getElementById('public-key'),
  copyKey: document.getElementById('copy-key'),
  fingerprint: document.getElementById('fingerprint'),
  requireEncrypted: document.getElementById('require-encrypted'),
  regenerateKey: document.getElementById('regenerate-key'),
  encryptionReadonlyNote: document.getElementById('encryption-readonly-note'),
  encryptionReadonlyUrl: document.getElementById('encryption-readonly-url'),

  settingsForm: document.getElementById('settings-form'),
  udpPortInput: document.getElementById('udp-port-input'),
  httpPortInput: document.getElementById('http-port-input'),
  accessRadios: Array.from(document.querySelectorAll('input[name="dashboard-access"]')),
  settingsSave: document.getElementById('settings-save'),
  settingsError: document.getElementById('settings-error'),
  settingsReadonlyNote: document.getElementById('settings-readonly-note'),
  settingsReadonlyUrl: document.getElementById('settings-readonly-url'),

  diagnosticsBody: document.getElementById('diagnostics-body'),
  diagAccepted: document.getElementById('diag-accepted'),
  diagTotal: document.getElementById('diag-total'),
};

// showBanner shows or hides the "connection lost" banner.
function showBanner(text) {
  dom.bannerText.textContent = text;
  dom.banner.hidden = false;
}

// hideBanner hides the "connection lost" banner.
function hideBanner() {
  dom.banner.hidden = true;
}

// showMessage shows a short status message below the header.
function showMessage(text) {
  if (!text) {
    dom.message.textContent = '';
    dom.message.hidden = true;
    return;
  }
  dom.message.textContent = text;
  dom.message.hidden = false;
}

// showSettingsError shows the error message of the last settings request.
function showSettingsError(text) {
  if (!text) {
    dom.settingsError.textContent = '';
    dom.settingsError.hidden = true;
    return;
  }
  dom.settingsError.textContent = text;
  dom.settingsError.hidden = false;
}

// setNotice shows or hides one of the header banners.
function setNotice(node, textNode, text) {
  if (text) {
    textNode.textContent = text;
    node.hidden = false;
    return;
  }
  textNode.textContent = '';
  node.hidden = true;
}

// dashboardURL builds the dashboard address from the status endpoint.
// In LAN mode the address of the machine running the browser is used, since
// the status endpoint does not carry the LAN address of the receiver.
function dashboardURL(status) {
  const port = Number(status.http_port) || 0;
  if (!port) {
    return '—';
  }
  if (status.dashboard_access === 'lan') {
    const host = window.location.hostname;
    if (host && host !== 'localhost' && host !== '127.0.0.1' && host !== '::1') {
      return 'http://' + host + ':' + port;
    }
    return 'http://localhost:' + port + ' (LAN mode)';
  }
  return 'http://localhost:' + port;
}

// renderStatus updates the header and the can_modify flag.
function renderStatus(status) {
  const udpPort = Number(status.udp_port) || 0;
  dom.udpPort.textContent = udpPort ? ':' + udpPort : '—';
  dom.dashboardUrl.textContent = dashboardURL(status);
  dom.encryptionState.textContent = status.require_encrypted === true ? 'on (encrypted only)' : 'off (plaintext allowed)';

  state.canModify = status.can_modify === true;

  // The configuration notice and the bind errors are shown as banners in the
  // header (docs/desktop.md §7).
  const notice = typeof status.config_notice === 'string' ? status.config_notice : '';
  const bindErrors = Array.isArray(status.bind_errors) ? status.bind_errors.filter(Boolean) : [];
  setNotice(dom.configNotice, dom.configNoticeText, notice);
  setNotice(dom.bindErrors, dom.bindErrorsText, bindErrors.join(' | '));

  renderEncryption(status);
  renderSettings(status);
  renderDiagnostics(status);

  // The read-only notes name the address of the local machine, where the
  // changes can be made.
  const localURL = 'http://localhost:' + (Number(status.http_port) || 0);
  dom.encryptionReadonlyUrl.textContent = localURL;
  dom.settingsReadonlyUrl.textContent = localURL;

  for (const card of state.cards.values()) {
    card.removeButton.disabled = !state.canModify;
    card.removeButton.hidden = !state.canModify;
  }
}

// renderDevices rebuilds the device grid in the order returned by the API.
function renderDevices(devices) {
  const list = Array.isArray(devices) ? devices : [];
  const seen = new Set();

  for (const device of list) {
    const uid = device && typeof device.uid === 'string' ? device.uid : '';
    if (!uid) {
      continue;
    }
    seen.add(uid);
    let card = state.cards.get(uid);
    if (!card) {
      card = new Card(device);
      state.cards.set(uid, card);
      card.removeButton.addEventListener('click', () => removeDevice(uid, card));
    }
    card.update(device);
    card.removeButton.disabled = !state.canModify;
    card.removeButton.hidden = !state.canModify;
    // appendChild moves an existing node, so the DOM order always follows the
    // order of the API answer without recreating the cards.
    dom.devices.appendChild(card.node);
  }

  for (const [uid, card] of state.cards) {
    if (!seen.has(uid)) {
      card.node.remove();
      state.cards.delete(uid);
    }
  }

  dom.emptyState.hidden = state.cards.size !== 0;
}

// ---------------------------------------------------------------------------
// Encryption panel
// ---------------------------------------------------------------------------

// renderEncryption updates the encryption panel.
function renderEncryption(status) {
  const publicKey = typeof status.public_key === 'string' ? status.public_key : '';
  if (dom.publicKey.value !== publicKey) {
    dom.publicKey.value = publicKey;
  }
  const fingerprint = typeof status.fingerprint === 'string' ? status.fingerprint : '';
  dom.fingerprint.textContent = fingerprint || '—';

  const required = status.require_encrypted === true;
  if (dom.requireEncrypted.checked !== required) {
    dom.requireEncrypted.checked = required;
  }

  // In read-only mode every control of the panel is disabled, except the
  // Copy button, which only reads data that is already on the page.
  dom.requireEncrypted.disabled = !state.canModify;
  dom.regenerateKey.disabled = !state.canModify;
  dom.encryptionReadonlyNote.hidden = state.canModify;
}

// copyText copies the given text to the clipboard.
//
// The asynchronous clipboard API is only available in a secure context, so
// a plain HTTP dashboard (a LAN address, for example) falls back to the
// legacy selection based copy.
async function copyText(text) {
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch (err) {
      // The permission was refused or the API failed: try the fallback.
    }
  }
  return legacyCopy(text);
}

// legacyCopy copies the text with a temporary selection.
function legacyCopy(text) {
  const area = document.createElement('textarea');
  area.value = text;
  area.setAttribute('readonly', '');
  area.style.position = 'fixed';
  area.style.top = '-1000px';
  area.style.opacity = '0';
  document.body.appendChild(area);
  let copied = false;
  try {
    area.select();
    area.setSelectionRange(0, area.value.length);
    copied = document.execCommand('copy');
  } catch (err) {
    copied = false;
  }
  area.remove();
  return copied;
}

// copyPublicKey copies the public key to the clipboard.
async function copyPublicKey() {
  const key = dom.publicKey.value;
  if (!key) {
    showMessage('There is no public key to copy yet.');
    return;
  }
  const copied = await copyText(key);
  if (copied) {
    showMessage('The public key was copied to the clipboard.');
  } else {
    showMessage('The public key could not be copied. Select it and copy it manually.');
  }
}

// setRequireEncrypted turns the "accept only encrypted packets" mode on or off.
async function setRequireEncrypted(required) {
  try {
    await postJSON('/api/settings', { require_encrypted: required });
    showMessage(required ? 'Only encrypted packets are accepted now.' : 'Plaintext packets are accepted again.');
    await poll();
  } catch (err) {
    // The checkbox is put back to the value of the server.
    dom.requireEncrypted.checked = !required;
    showMessage('Could not change the encryption mode: ' + err.message);
  }
}

// regenerateKey asks for a new key pair after a confirmation.
//
// A new key invalidates every phone: they must all receive the new public
// key (docs/desktop.md §7).
async function regenerateKey() {
  const confirmed = window.confirm(
    'Regenerate the encryption key?\n\n' +
    'A new key pair is generated and the old one is thrown away. ' +
    'EVERY phone must receive the new public key before it can send data again.'
  );
  if (!confirmed) {
    return;
  }
  dom.regenerateKey.disabled = true;
  try {
    const result = await postJSON('/api/key/regenerate');
    if (result && typeof result.public_key === 'string') {
      dom.publicKey.value = result.public_key;
    }
    if (result && typeof result.fingerprint === 'string') {
      dom.fingerprint.textContent = result.fingerprint;
    }
    showMessage('A new key pair was generated. Enter the new public key on every phone.');
    await poll();
  } catch (err) {
    showMessage('Could not regenerate the key: ' + err.message);
  } finally {
    dom.regenerateKey.disabled = !state.canModify;
  }
}

// ---------------------------------------------------------------------------
// Settings panel
// ---------------------------------------------------------------------------

// renderSettings updates the settings panel.
//
// The values of the form are only refreshed when the user is not editing
// them, so that a poll never overwrites a half typed port.
function renderSettings(status) {
  const udpPort = Number(status.udp_port) || 0;
  const httpPort = Number(status.http_port) || 0;

  if (!state.settingsDirty) {
    dom.udpPortInput.value = udpPort ? String(udpPort) : '';
    dom.httpPortInput.value = httpPort ? String(httpPort) : '';
    const access = status.dashboard_access === 'lan' ? 'lan' : 'localhost';
    for (const radio of dom.accessRadios) {
      radio.checked = radio.value === access;
    }
  }

  dom.udpPortInput.disabled = !state.canModify;
  dom.httpPortInput.disabled = !state.canModify;
  for (const radio of dom.accessRadios) {
    radio.disabled = !state.canModify;
  }
  dom.settingsSave.disabled = !state.canModify;
  dom.settingsReadonlyNote.hidden = state.canModify;
}

// selectedAccess returns the access mode selected in the form.
function selectedAccess() {
  for (const radio of dom.accessRadios) {
    if (radio.checked) {
      return radio.value;
    }
  }
  return 'localhost';
}

// parsePort reads a port from an input and checks the documented range.
function parsePort(input, label) {
  const raw = String(input.value || '').trim();
  if (raw === '') {
    // A number input reports an unparsable value as an empty one, so the
    // validity of the input tells the two cases apart.
    if (input.validity && input.validity.badInput) {
      throw new Error('The ' + label + ' must be a number.');
    }
    throw new Error('The ' + label + ' must not be empty.');
  }
  if (!/^\d+$/.test(raw)) {
    throw new Error('The ' + label + ' must be a number.');
  }
  const port = Number(raw);
  if (port < MIN_PORT || port > MAX_PORT) {
    throw new Error('The ' + label + ' must be within ' + MIN_PORT + '–' + MAX_PORT + '.');
  }
  return port;
}

// saveSettings applies the settings of the form.
async function saveSettings(event) {
  if (event) {
    event.preventDefault();
  }
  showSettingsError('');

  let udpPort;
  let httpPort;
  try {
    udpPort = parsePort(dom.udpPortInput, 'UDP port');
    httpPort = parsePort(dom.httpPortInput, 'HTTP port');
  } catch (err) {
    showSettingsError(err.message);
    return;
  }

  const access = selectedAccess();
  const body = {
    udp_port: udpPort,
    http_port: httpPort,
    dashboard_access: access,
  };

  dom.settingsSave.disabled = true;
  try {
    const result = await postJSON('/api/settings', body);
    state.settingsDirty = false;
    showMessage('The settings were applied.');
    if (result && typeof result.url === 'string' && result.url) {
      // The dashboard moves to another address: the polls of the old address
      // would only report a lost connection.
      state.redirecting = true;
      await followNewAddress(result);
      return;
    }
    await poll();
  } catch (err) {
    // The message of the server is shown next to the form.
    showSettingsError(err.message);
    showMessage('The settings were not applied: ' + err.message);
  } finally {
    dom.settingsSave.disabled = !state.canModify;
  }
}

// followNewAddress tells the user the new dashboard address and opens it
// once the dashboard answers there.
//
// The server restarts the HTTP server in the background after the answer,
// so the new address is only reachable a moment later.
async function followNewAddress(result) {
  if (!result || typeof result.url !== 'string' || !result.url) {
    return;
  }
  const url = result.url;
  state.redirecting = true;
  showMovedMessage(url, false);

  for (let attempt = 0; attempt < 20; attempt += 1) {
    if (await isReachable(url)) {
      window.location.href = url;
      return;
    }
    await sleep(500);
  }
  showMovedMessage(url, true);
}

// showMovedMessage reports the new address of the dashboard.
//
// The address is a link, so that the user can open it even when the page
// cannot reach it by itself.
function showMovedMessage(url, failed) {
  dom.message.replaceChildren();
  dom.message.appendChild(document.createTextNode('The dashboard has moved to '));
  const link = el('a', 'message-link mono', url);
  link.href = url;
  dom.message.appendChild(link);
  dom.message.appendChild(document.createTextNode(
    failed
      ? ', but it did not answer. Open the address above manually.'
      : '. Opening it…'));
  dom.message.hidden = false;
}

// isReachable reports whether the given URL answers.
async function isReachable(url) {
  try {
    // The address may be on another origin, so the answer is not read: only
    // the fact that the request did not fail matters.
    await fetch(url, { mode: 'no-cors', cache: 'no-store' });
    return true;
  } catch (err) {
    return false;
  }
}

// ---------------------------------------------------------------------------
// Diagnostics panel
// ---------------------------------------------------------------------------

// renderDiagnostics updates the table of the drop counters.
function renderDiagnostics(status) {
  const counters = status.counters && typeof status.counters === 'object' ? status.counters : {};

  const rows = DROP_REASONS.map(([key, label]) => {
    const value = Number(counters[key]);
    const row = el('tr');
    const name = el('th', null, label);
    name.setAttribute('scope', 'row');
    const count = el('td', 'diag-count mono', isFinite(value) ? String(value) : '0');
    row.appendChild(name);
    row.appendChild(count);
    return row;
  });
  dom.diagnosticsBody.replaceChildren(...rows);

  const accepted = Number(counters.accepted);
  const total = Number(counters.total);
  dom.diagAccepted.textContent = isFinite(accepted) ? String(accepted) : '0';
  dom.diagTotal.textContent = isFinite(total) ? String(total) : '0';
}

// ---------------------------------------------------------------------------
// Networking
// ---------------------------------------------------------------------------

// getJSON fetches a JSON endpoint and returns the parsed value.
async function getJSON(url) {
  const response = await fetch(url, { cache: 'no-store', headers: { Accept: 'application/json' } });
  if (!response.ok) {
    throw new Error(url + ' returned HTTP ' + response.status);
  }
  return response.json();
}

// postJSON sends a POST request with an optional JSON body.
//
// The error message of the server (the "error" field of the answer) is used
// as the message of the thrown error.
async function postJSON(url, body) {
  const options = {
    method: 'POST',
    headers: { Accept: 'application/json' },
  };
  if (body !== undefined) {
    options.headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(body);
  }

  const response = await fetch(url, options);
  let payload = null;
  try {
    payload = await response.json();
  } catch (err) {
    payload = null;
  }
  if (!response.ok) {
    let message = 'HTTP ' + response.status;
    if (payload && typeof payload.error === 'string' && payload.error) {
      message = payload.error;
    }
    throw new Error(message);
  }
  return payload;
}

// removeDevice removes one device from the registry and refreshes the view.
async function removeDevice(uid, card) {
  card.removeButton.disabled = true;
  try {
    const response = await fetch('/api/devices/' + encodeURIComponent(uid) + '/remove', {
      method: 'POST',
      headers: { Accept: 'application/json' },
    });
    if (!response.ok) {
      throw new Error('HTTP ' + response.status);
    }
    card.node.remove();
    state.cards.delete(uid);
    await poll();
  } catch (err) {
    showMessage('Could not remove the device: ' + err.message);
    card.removeButton.disabled = !state.canModify;
  }
}

// poll fetches both endpoints once and updates the page.
async function poll() {
  if (state.redirecting) {
    return;
  }
  try {
    const results = await Promise.all([getJSON('/api/devices'), getJSON('/api/status')]);
    renderDevices(results[0]);
    renderStatus(results[1]);
    hideBanner();
  } catch (err) {
    // The error is written to the console of the browser: the page itself
    // only shows the "connection lost" banner.
    console.error('poll failed:', err);
    showBanner('Connection lost — retrying…');
  }
}

// tick refreshes the local "last seen" texts between two polls.
function tick() {
  for (const card of state.cards.values()) {
    card.updateAge();
  }
}

// ---------------------------------------------------------------------------
// Start
// ---------------------------------------------------------------------------

document.addEventListener('DOMContentLoaded', () => {
  dom.copyKey.addEventListener('click', copyPublicKey);
  dom.regenerateKey.addEventListener('click', regenerateKey);
  dom.requireEncrypted.addEventListener('change', () => setRequireEncrypted(dom.requireEncrypted.checked));
  dom.settingsForm.addEventListener('submit', saveSettings);

  // Any change of the form marks it as edited, so that the polled values do
  // not overwrite it.
  dom.settingsForm.addEventListener('input', () => {
    state.settingsDirty = true;
  });
  dom.settingsForm.addEventListener('change', () => {
    state.settingsDirty = true;
  });

  poll();
  window.setInterval(poll, POLL_INTERVAL_MS);
  window.setInterval(tick, 1000);
});
