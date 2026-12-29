# ChargeMonitor

Monitor the battery level of all your Android devices from one PC, so you can charge them in time.

Each Android phone or tablet runs a small background service that sends its battery level and charging state over UDP on the local network. A small program on a Windows or Linux PC receives these packets and shows every device on a live dashboard.

```
  Android device(s)                          PC (Windows 10+ / Linux)
 ┌──────────────────┐   UDP broadcast       ┌───────────────────────────┐
 │ Sender service   │ ────────────────────▶ │ Receiver (UDP :8888)      │
 │ battery events   │   JSON (optionally    │   ├─ device registry      │
 │ + 5 min heartbeat│   sealed-box          │   ├─ web dashboard :8080  │
 └──────────────────┘   encrypted)          │   └─ system tray icon     │
                                            └───────────────────────────┘
```

## Features

- Sends data only when the battery level or the charging state changes, plus a heartbeat every 5 minutes.
- Shows level, charging state (charging / full / not charging / discharging), source IP and "last seen" for every device; marks silent devices as offline.
- Automatic discovery: the phone broadcasts to the local subnet, no IP entry needed (manual IPv4 is available as a fallback).
- Optional encryption with a public key generated on the PC (sealed box, X25519).
- Runs as a single binary on Windows and Linux; the dashboard opens in any browser.
- The Android sender never starts by itself: it runs only after the user presses **Start**.
- Works in portrait and landscape orientation.

## Requirements

| Component | Requirement |
|---|---|
| PC | Windows 10 or newer, or Linux (x86_64). No installer, one executable. |
| Android | Android 5.0 (API 21) or newer, on the same local network (Wi-Fi) as the PC. |
| Network | UDP between phone and PC must be allowed (no "client isolation" on the router). |

## Quick start

1. **PC:** download `chargemonitor-windows-amd64.exe` (Windows) or `chargemonitor-linux-amd64` (Linux) from [GitHub Releases](https://github.com/Krowlink/ChargeMonitor/releases) and run it. A tray icon appears and the dashboard opens at `http://localhost:8080`. Allow the program through the firewall when prompted: the prompt covers **inbound UDP 8888**, the port the receiver listens on. On Linux no prompt appears, so open the port yourself if the firewall blocks it (for example `sudo ufw allow 8888/udp`).
2. **Android:** install `chargemonitor-android.apk` from the same release page, open the app, enter a device name and press **Start**. Allow notifications when asked (Android 13 and newer).
3. The device appears on the dashboard within seconds.

The receiver keeps its settings in `chargemonitor/config.json` inside the user profile directory (`%AppData%\chargemonitor\` on Windows, `~/.config/chargemonitor/` on Linux). Nothing is written next to the executable. On Windows the log goes to `chargemonitor.log` in the same directory; on Linux the log goes to stderr.

### Command line flags

| Flag | Meaning |
|---|---|
| `--no-browser` | Do not open the dashboard in the browser on start. |
| `--verbose` | Log every accepted and dropped packet. |
| `--config <path>` | Use another configuration file. Intended for tests and development, not for end users. |
| `--version` | Print the program version and exit. |

The flags accept the standard forms `--no-browser`, `-no-browser` and `--no-browser=true`.

### Optional: encryption

1. On the dashboard, copy the **public key** and note its fingerprint.
2. In the Android app, paste the key into the **Public key (base64)** field and press **Save**; the app shows a fingerprint. Check that both fingerprints match.
3. Optionally enable **Accept only encrypted packets** in the dashboard settings.

## Screenshots

<!-- Placeholders: the images are not in the repository yet. -->
<!--
| Dashboard | Android sender |
|---|---|
| ![The dashboard with a list of devices](docs/images/dashboard.png) | ![The Android sender screen](docs/images/android-sender.png) |
-->

## Security model (short)

- Trusted-network model: unencrypted mode is meant for home networks.
- With a public key set on the phone, packets are encrypted; only the PC holding the private key can read them.
- Sender authenticity is **not** verified: anyone who knows the public key can send a valid packet. See `docs/protocol.md` §6.
- The dashboard listens on `localhost` by default. Local-network access is an explicit opt-in (**Settings → Dashboard access → Local network**) and has no password; in that mode other machines get a read-only view.

## Troubleshooting

- **No device appears:** check that both devices are on the same Wi-Fi, the firewall allows UDP 8888, and the router does not isolate wireless clients (common on guest networks). Try the manual-IP mode in the app (**Target → Manual IP**).
- **A device goes offline after some hours:** some Android vendors stop background apps aggressively. Allow the app to ignore battery optimization and see [dontkillmyapp.com](https://dontkillmyapp.com) for your device.
- **Encrypted packets are dropped:** the public key on the phone does not match this PC (for example after regenerating the key). The dashboard shows a counter of undecryptable packets in the **Diagnostics** panel.
- **Sending stops without Wi-Fi:** this is by design; the app only sends over Wi-Fi and resumes when it reconnects. The status line shows **Waiting for Wi-Fi**.
- **The tray icon is missing on Linux:** the program continues headless and prints the dashboard URL; some desktop environments need an AppIndicator extension.

## Build from source

The PC receiver is a Go module in `desktop/`, the Android sender is an Android project in `android/`.

```sh
# PC receiver (Go). Produces desktop/dist/chargemonitor-linux-amd64
# and desktop/dist/chargemonitor-windows-amd64.exe.
cd desktop
make build-linux build-windows

# Tests and static analysis.
make test
make vet
```

```sh
# Android sender (JDK 17 and the Android SDK are required).
cd android
./gradlew assembleDebug     # app/build/outputs/apk/debug/app-debug.apk
./gradlew assembleRelease   # app/build/outputs/apk/release/app-release-unsigned.apk
```

The release build type runs R8 (code minification). The keep rules that Lazysodium and JNA need live in `android/app/src/main/keepRules/`.

### How releases are produced

Releases are built by CI only, from a tag: push a tag that starts with `v` (for example `v1.0.0`) and the `Release` workflow (`.github/workflows/release.yml`) builds the two binaries with the Makefile and the Android APK with `assembleRelease`, signs the APK and publishes all three files as a GitHub Release. The APK is signed with the release keystore from the repository secrets; when no keystore is configured, the workflow falls back to a debug key and says so in the release notes.

## Documentation

References between documents use the form `<file> §<number>`, for example `protocol.md §5`. Decisions have stable IDs (`D1`, `D2`, ...) in `architecture.md` §3.

| File | Content |
|---|---|
| `docs/architecture.md` | Goals, components, decision log, constants, repository layout, bootstrap steps |
| `docs/protocol.md` | Wire format, validation, encryption, offline logic, test vectors |
| `docs/android.md` | Android sender: setup, UI, service, networking, storage |
| `docs/desktop.md` | PC receiver: config, registry, dashboard, tray, build |
| `docs/roadmap.md` | Milestones, future work, acceptance checklist |
| `docs/manual-test-report.md` | Template for the manual test of the acceptance checklist |
