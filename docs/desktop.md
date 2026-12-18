# PC receiver

[Go](https://go.dev), one executable for Windows 10+ (amd64) and Linux (amd64). Module in `desktop/` with module path `github.com/krowlink/chargemonitor/desktop`. Pin the Go version in `go.mod` at implementation time. Dependencies are kept minimal: standard library for UDP/HTTP/JSON/embed, `golang.org/x/crypto/nacl/box`, and [`fyne.io/systray`](https://github.com/fyne-io/systray) for the tray (verify the current state of the library and its Windows/Linux requirements at implementation time). Protocol: `protocol.md`.

## 1. Process structure

One process, several goroutines:

- `receiver`: UDP listener on `0.0.0.0:<udp_port>`.
- `registry`: in-memory device store guarded by a mutex.
- `web`: HTTP server with embedded static files and a JSON API.
- `tray`: tray icon and menu (best-effort).

Shutdown (tray **Quit**, SIGINT/SIGTERM): close the UDP socket and the HTTP server gracefully.

## 2. Command line

| Flag | Meaning |
|---|---|
| `--no-browser` | Do not open the dashboard on start |
| `--verbose` | Log every accepted and dropped packet |
| `--config <path>` | Use another config file; intended for tests and development, not documented for end users |
| `--version` | Print the program version and exit |

## 3. Configuration file

Location: `os.UserConfigDir()/chargemonitor/config.json` ([docs](https://pkg.go.dev/os#UserConfigDir)), i.e. `%AppData%\chargemonitor\` on Windows and `~/.config/chargemonitor/` on Linux. The program is a single executable that can be placed anywhere; its data lives only in this profile directory (no files next to the executable, no portable mode). Removing the program means deleting the executable and this directory.

```json
{
  "version": 1,
  "private_key": "<base64, 32 bytes>",
  "udp_port": 8888,
  "http_port": 8080,
  "dashboard_access": "localhost",
  "require_encrypted": false
}
```

- `dashboard_access`: `localhost` (bind `127.0.0.1`) or `lan` (bind `0.0.0.0`).
- Created on the first run with defaults and a freshly generated key pair.
- **Atomic writes:** write to a temporary file in the same directory, flush, then rename over `config.json`, so a crash cannot truncate the key.
- **Permissions:** mode `0600` on Linux. On Windows the file inherits the access rules of the user profile directory.
- The private key is stored in clear text, never returned by the API, never shown on the dashboard and never logged. The public key is derived from it. A backup is a copy of `config.json`.
- **Unreadable file** (missing → create defaults; unparsable, invalid values or unknown `version` → rename it to `config.json.bad`, report the problem in the log and on the dashboard, start with defaults and a **new** key pair). A new key pair means phones need the new public key; the dashboard says so.
- The device list is **not** stored. After a restart, devices reappear with their next packet (at most one heartbeat, 5 min).

## 4. Receiver

- Implements the pipeline in `protocol.md` §5: rate limit, size check, plaintext / sealed-box handling, validation, registry update.
- Counters per drop reason and a total of accepted packets are kept in memory and exposed via the API.
- If the UDP port cannot be bound, the program keeps running and shows the error on the dashboard, in the tray tooltip and in the log.
- The first run on Windows triggers the firewall prompt for inbound UDP. On Linux the port may need to be opened manually (for example in `ufw`). Both are documented in the README.

## 5. Registry

Rules are defined in `protocol.md` §5.1 (key = `uid`, cap 100 with eviction of the longest-silent offline entry, offline after `3 × interval`, name-collision suffix). The registry offers a snapshot method returning devices sorted by display name, with computed `online` and `display_name`, and a `Remove(uid)` method.

## 6. Web server and API

Default `http://localhost:8080`. Static files are embedded with `go:embed`.

| Method and path | Purpose |
|---|---|
| `GET /` | Dashboard page |
| `GET /api/devices` | Snapshot: list of `{uid, display_name, name, level, state, online, source_ip, last_seen_unix, seconds_since_seen}` |
| `GET /api/status` | `{public_key, fingerprint, udp_port, http_port, dashboard_access, require_encrypted, counters, bind_errors, config_notice, can_modify}` |
| `POST /api/devices/{uid}/remove` | Remove one entry |
| `POST /api/settings` | Change `udp_port`, `http_port`, `dashboard_access`, `require_encrypted` |
| `POST /api/key/regenerate` | Generate a new key pair (invalidates all phones) |

`can_modify` is `true` only when the requesting client satisfies the rule for state-changing endpoints below; the dashboard uses it to enable or disable its controls.

Security rules:
- **State-changing endpoints** (`POST`) are accepted only when the TCP peer is a loopback address **and** the `Host` header is `localhost`, `127.0.0.1` or `[::1]`. This blocks other machines on the LAN and DNS-rebinding attacks. If an `Origin` header is present it must match the same host.
- In `lan` mode other machines can use the `GET` endpoints only; the Remove button, the key controls and the settings panel are disabled for them.
- The private key is never returned; the public key is not secret.
- Request bodies are limited (for example 4 KB) and decoded strictly; unknown fields are rejected.

Settings apply live: a new UDP port rebinds the listener; a new HTTP port or access mode restarts the HTTP server (the dashboard shows the new URL); `require_encrypted` applies immediately. Ports must be within 1024–65535. On failure the previous settings stay active and the API returns an error message. Ports can also be edited in the config file (applied at the next start).

## 7. Dashboard UI

Single page, vanilla HTML/CSS/JS (no build step), polling `/api/devices` and `/api/status` every 2 s. English only; responsive for narrow screens.

- **Header:** listening status (`UDP :8888`), dashboard URL, encryption state, a notice if the config was reset (`config_notice`), and an error banner if a port could not be bound (`bind_errors`).
- **Device cards** (the successor of the vertical progress bars of the prototype): vertical battery bar with percentage, a distinct indicator per `state` (`charging`, `full`, `not_charging`, `discharging`), display name, source IP, "last seen X s/min ago". Levels ≤ 20 % are highlighted. Offline devices are greyed out and keep the last known level.
- **Remove** button on each card.
- **Encryption panel:** public key with a Copy button, fingerprint, "Accept only encrypted packets" toggle, "Regenerate key" with a confirmation warning that every phone must be updated.
- **Settings panel:** UDP port, HTTP port, dashboard access (localhost / local network) with a note that the dashboard has no password.
- **Diagnostics:** counters of dropped packets by reason.
- An empty state explains how to add a device.

## 8. Tray

- Menu: **Open dashboard**, **Quit**. The tooltip shows the number of online devices.
- Windows: works out of the box.
- Linux: best-effort. Some desktop environments need an extension or an AppIndicator host (for example GNOME). If the tray cannot be created, the program continues headless and prints the dashboard URL.
- By default the dashboard opens in the default browser on start unless `--no-browser` is given. There is no autostart.

The tray uses `fyne.io/systray` v1.12.2. On Windows it creates a hidden `SystrayClass` window and registers the icon with `Shell_NotifyIconW`; the icon must be an `.ico` file, so the program embeds a generated `icon.ico` (16×16 and 32×32). On Linux it speaks the StatusNotifierItem specification over D-Bus (`github.com/godbus/dbus/v5` v5.1.0) and the icon must be a PNG, so the program embeds a generated `icon.png`; the session bus and the `org.kde.StatusNotifierWatcher` service are checked before the icon is created, and the program continues headless when either is missing. The library locks the OS thread in its `init` function, so the tray must run on the main goroutine; the library needs no cgo on Windows or Linux. The library version is pinned in `desktop/go.mod`.

## 9. Build and run

- `make build-windows`: `GOOS=windows GOARCH=amd64` with linker flag `-H=windowsgui` so no console window opens; logs go to `chargemonitor.log` in the config directory.
- `make build-linux`: `GOOS=linux GOARCH=amd64`; logs go to stderr.
- `make test`: `go test ./...`.
- Release artifacts: `chargemonitor-windows-amd64.exe`, `chargemonitor-linux-amd64`. The Android sender is published in the same release as `chargemonitor-android.apk`; see `roadmap.md` §3 and the `Release` workflow (`.github/workflows/release.yml`).

## 10. Tests

Go unit tests for: packet parsing and validation against `testdata/protocol/`; sealed-box decryption of the shared vector; fingerprint format; registry (update, cap and eviction, offline calculation, name collisions); rate limiter; config load/save, atomic write and every unreadable-file case in §3; API security checks (peer, `Host`, `Origin`, read-only mode); settings validation. An integration test sends real UDP datagrams to a receiver on a random port and checks `/api/devices`.
