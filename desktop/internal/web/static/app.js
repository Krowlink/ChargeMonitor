// ChargeMonitor dashboard (docs/desktop.md §7).
//
// The page polls GET /api/devices and GET /api/status every 2 seconds and
// renders the device cards. All data coming from the API is untrusted (the
// device name is chosen by the phone owner), so the DOM is built exclusively
// with element APIs and textContent. innerHTML is never used with API data.

'use strict';

const POLL_INTERVAL_MS = 2000;
const LOW_LEVEL_PERCENT = 20;

// The four states reported by the sender (docs/protocol.md).
const STATE_LABELS = {
  charging: 'Charging',
  full: 'Full',
  not_charging: 'Not charging',
  discharging: 'Discharging',
};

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
};

const dom = {
  banner: document.getElementById('banner'),
  bannerText: document.querySelector('#banner .banner-text'),
  message: document.getElementById('message'),
  devices: document.getElementById('devices'),
  emptyState: document.getElementById('empty-state'),
  udpPort: document.getElementById('udp-port'),
  dashboardUrl: document.getElementById('dashboard-url'),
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

  state.canModify = status.can_modify === true;

  const notice = typeof status.config_notice === 'string' ? status.config_notice : '';
  const bindErrors = Array.isArray(status.bind_errors) ? status.bind_errors.filter(Boolean) : [];
  let text = '';
  if (notice) {
    text = notice;
  } else if (bindErrors.length > 0) {
    text = bindErrors.join(' | ');
  }
  showMessage(text);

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
  try {
    const results = await Promise.all([getJSON('/api/devices'), getJSON('/api/status')]);
    renderDevices(results[0]);
    renderStatus(results[1]);
    hideBanner();
  } catch (err) {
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
  poll();
  window.setInterval(poll, POLL_INTERVAL_MS);
  window.setInterval(tick, 1000);
});
