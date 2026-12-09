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

1. **PC:** download the binary for your OS from [GitHub Releases](https://github.com/krowlink/chargemonitor/releases) and run it. A tray icon appears and the dashboard opens at `http://localhost:8080`. Allow the program through the firewall when prompted (inbound UDP 8888).
2. **Android:** install the APK from the same release page, open the app, enter a device name and press **Start**. Allow notifications when asked.
3. The device appears on the dashboard within seconds.

### Optional: encryption

1. On the dashboard, copy the **public key** and note its fingerprint.
2. In the Android app, paste the key into the **Public key** field and press **Save**; the app shows a fingerprint. Check that both fingerprints match.
3. Optionally enable **Accept only encrypted packets** in the dashboard settings.

## Security model (short)

- Trusted-network model: unencrypted mode is meant for home networks.
- With a public key set on the phone, packets are encrypted; only the PC holding the private key can read them.
- Sender authenticity is **not** verified: anyone who knows the public key can send a valid packet. See `docs/protocol.md` §6.
- The dashboard listens on `localhost` by default. Local-network access is an explicit opt-in and has no password; in that mode other machines get a read-only view.

## Troubleshooting

- **No device appears:** check that both devices are on the same Wi-Fi, the firewall allows UDP 8888, and the router does not isolate wireless clients (common on guest networks). Try the manual-IP mode in the app.
- **A device goes offline after some hours:** some Android vendors stop background apps aggressively. Allow the app to ignore battery optimization and see [dontkillmyapp.com](https://dontkillmyapp.com) for your device.
- **Encrypted packets are dropped:** the public key on the phone does not match this PC (for example after regenerating the key). The dashboard shows a counter of undecryptable packets.
- **Sending stops without Wi-Fi:** this is by design; the app only sends over Wi-Fi and resumes when it reconnects.

## Documentation

References between documents use the form `<file> §<number>`, for example `protocol.md §5`. Decisions have stable IDs (`D1`, `D2`, ...) in `architecture.md` §3.

| File | Content |
|---|---|
| `docs/architecture.md` | Goals, components, decision log, constants, repository layout, bootstrap steps |
| `docs/protocol.md` | Wire format, validation, encryption, offline logic, test vectors |
| `docs/android.md` | Android sender: setup, UI, service, networking, storage |
| `docs/desktop.md` | PC receiver: config, registry, dashboard, tray, build |
| `docs/roadmap.md` | Milestones, future work, acceptance checklist |
