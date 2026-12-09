# Architecture

Documents are numbered by section; cite them as `<file> §<number>`. All project text (code, comments, identifiers, UI strings, documentation, commit messages) is in **English only**. The license is added by GitHub at repository creation; do not add a license file manually.

## 1. Goal and scope

A user owns several Android devices and one or more PCs. The PC must show the battery level and charging state of every device so they can be charged in time.

**In scope (v1)**
- Android sender app (Kotlin, Jetpack Compose, Android Studio project).
- PC receiver (Go, one binary for Windows 10+ and Linux) with a web dashboard and a tray icon.
- UDP transport on the local network, JSON payload, optional sealed-box encryption.

**Out of scope (v1)** — see `roadmap.md` §2
- Android as a receiver, PC desktop notifications, history/graphs, mDNS discovery, replay protection, sender authentication, autostart (Android and PC), iOS, Android 4.x, IPv6.

## 2. Components

| Component | Tech | Role |
|---|---|---|
| Android app | Kotlin, Jetpack Compose (Material 3), AndroidX, DataStore, minSdk 21 | UI for settings and Start/Stop; foreground service that sends packets |
| PC receiver | Go | UDP listener, in-memory device registry, HTTP dashboard + JSON API, tray icon |
| Protocol | UTF-8 JSON in a UDP datagram, optional sealed box | `protocol.md` |

### Data flow

1. User presses **Start** in the Android app; the foreground service starts.
2. The service watches `ACTION_BATTERY_CHANGED`. When `level` or `state` differs from the last sent values (and at least 1 s passed since the last send), it sends a packet.
3. A heartbeat alarm re-sends the current state every 300 s.
4. Packets go to the subnet broadcast address (fallback `255.255.255.255`) or to a manually entered IPv4 address, UDP port 8888 by default.
5. The PC validates and, if needed, decrypts the packet and updates the in-memory registry.
6. The dashboard polls `/api/devices` and renders the registry.

## 3. Decision log

All decisions below are accepted.

| ID | Topic | Decision |
|---|---|---|
| D1 | Sender trigger | Event-driven via `ACTION_BATTERY_CHANGED`: send when `level` or `state` changes; plus a heartbeat every 300 s |
| D2 | Sender lifetime | Foreground service, type `specialUse`; keeps running after the Activity is swiped away; stops only via Stop (app or notification). After an OS kill it is restarted by `START_STICKY` and by a watchdog in the heartbeat alarm (best-effort), resuming sending if it was running |
| D3 | Start control | Nothing is sent until the user presses **Start**; no autostart after device reboot |
| D4 | Device identity | Random UUID generated on first launch and stored in DataStore; user-entered device name (prefilled with `Build.MODEL`) |
| D5 | Duplicate names | Dashboard shows `Name (xxxx)`, where `xxxx` is the first 4 hex chars of the UID, only when names collide |
| D6 | Packet format | JSON v1: `{v, uid, name, level, state, seq, interval}`; strict parsing, size limit |
| D7 | Charging state | Field `state` with values `charging`, `full`, `not_charging`, `discharging` (mapped from Android battery status; never derived from the level) |
| D8 | Offline | No packet for `3 × interval` marks a device offline (constants: heartbeat 300 s, factor 3) |
| D9 | Registry | In memory only; max 100 devices; when full, a new UID evicts the longest-silent *offline* entry, otherwise the packet is dropped; "Remove" button removes an entry |
| D10 | Rate limit | Per source IP: 10 packets/s sustained, burst 20; excess dropped and counted |
| D11 | Encryption | Optional. Sealed box (libsodium / `nacl/box`, X25519). The PC generates the key pair; the public key is copied to phones; a fingerprint is shown on both sides. PC option "accept only encrypted" (default off) |
| D12 | Authenticity / replay | Not addressed in v1; `seq` is diagnostic only |
| D13 | Discovery and sending | Subnet broadcast; on `IOException` retry to `255.255.255.255`; manual IPv4 literal as an option. Socket bound to the Wi-Fi network; Wi-Fi is requested without requiring internet access. UDP gives no delivery confirmation, so only immediate local send errors trigger the fallback |
| D14 | Heartbeat timer | `AlarmManager.setAndAllowWhileIdle` (not handler/coroutine delays, which stop while the CPU sleeps) |
| D15 | PC stack | Go, one binary for Windows 10+ and Linux |
| D16 | PC UI | Embedded web dashboard polled every 2 s, plus a tray icon (best-effort on Linux). Level ≤ 20 % is highlighted (visual only). The dashboard opens in the browser on start unless `--no-browser` is given |
| D17 | Dashboard access | Option `localhost` (default) or local network; default port 8080. State-changing requests are accepted only from the PC itself (loopback peer and `Host`/`Origin` check); in local-network mode other machines get a read-only view |
| D18 | Ports | UDP default 8888, HTTP default 8080. Editable in the Android UI; on PC in the dashboard settings and in the config file |
| D19 | PC storage | One config file in the user profile directory only (private key + settings), written atomically. The device list is not stored. No autostart, no portable mode |
| D20 | Android storage | DataStore (replaces the old `info.txt`); corrupted store resets to defaults; an invalid stored public key prevents starting (no silent downgrade to plaintext) |
| D21 | Android UI | Jetpack Compose; portrait and landscape layouts, both scrollable; settings editable only while the service is stopped; status line instead of `Toast`; state held in a `ViewModel` |
| D22 | Android versions | minSdk 21 (Android 5.0); Android 4.x is out of scope |
| D23 | Deferred | Android receiver tab and PC desktop notifications are not part of v1 |
| D24 | Distribution | GitHub Releases only; English only; license added by GitHub |
| D25 | Timestamps | The packet carries no timestamp; `last_seen` is the arrival time on the PC |
| D26 | Naming | Project `ChargeMonitor`; repository `chargemonitor`; Android `applicationId` and `namespace` `io.github.krowlink.chargemonitor`; Go module `github.com/krowlink/chargemonitor/desktop` |

## 4. Constants

| Name | Value | Where |
|---|---|---|
| `HEARTBEAT_SECONDS` | 300 | Android sender (sent as `interval`) |
| `OFFLINE_FACTOR` | 3 | PC (offline after `3 × interval`) |
| `MIN_SEND_GAP_MS` | 1000 | Android sender (coalesces rapid battery events) |
| `DEFAULT_UDP_PORT` | 8888 | both |
| `DEFAULT_HTTP_PORT` | 8080 | PC |
| `MAX_DEVICES` | 100 | PC |
| `MAX_DATAGRAM_BYTES` | 1024 | PC (larger datagrams are dropped) |
| `MAX_NAME_CHARS` | 32 | both |
| `INTERVAL_CLAMP` | 10..3600 s | PC (applied to the received `interval`) |
| `RATE_LIMIT` | 10 packets/s, burst 20 | PC, per source IP |
| `LOW_LEVEL_PERCENT` | 20 | dashboard (visual) |
| `PORT_RANGE` | 1024..65535 | both |

## 5. Repository layout

```
chargemonitor/
├── LICENSE                           # added by GitHub, do not create manually
├── README.md
├── docs/
│   ├── architecture.md
│   ├── protocol.md
│   ├── android.md
│   ├── desktop.md
│   └── roadmap.md
├── testdata/
│   └── protocol/
│       ├── valid_packets.json        # accepted examples (plaintext)
│       ├── invalid_packets.json      # rejected examples with the expected drop reason
│       └── sealed_box_vector.json    # fixed key pair + ciphertext, decryptable on both platforms
├── desktop/                          # Go module
│   ├── go.mod
│   ├── cmd/chargemonitor/main.go
│   ├── internal/
│   │   ├── protocol/                 # parse, validate, limits
│   │   ├── crypto/                   # key pair, sealed box open, fingerprint
│   │   ├── registry/                 # devices, offline logic, cap, name collisions
│   │   ├── receiver/                 # UDP listener, rate limiter, counters
│   │   ├── config/                   # load/save config file, defaults
│   │   ├── web/                      # HTTP server, JSON API, security checks
│   │   │   └── static/               # index.html, app.js, style.css (go:embed)
│   │   └── tray/                     # tray icon, best-effort
│   └── Makefile                      # build-windows, build-linux, test
├── android/                          # Android Studio project (created in the IDE, see §8)
│   ├── settings.gradle.kts
│   ├── build.gradle.kts
│   ├── gradle/libs.versions.toml
│   └── app/
│       ├── build.gradle.kts
│       └── src/
│           ├── main/
│           │   ├── AndroidManifest.xml
│           │   ├── java/io/github/krowlink/chargemonitor/
│           │   │   ├── ui/           # MainActivity, MainScreen (Compose), MainViewModel, theme
│           │   │   ├── service/      # SenderService, HeartbeatReceiver (watchdog), notification helper, SenderStatusHolder
│           │   │   ├── battery/      # BatteryMonitor (ACTION_BATTERY_CHANGED)
│           │   │   ├── net/          # NetworkWatcher, BroadcastAddress, UdpSender
│           │   │   ├── protocol/     # Packet, JSON encode, SealedBox, Fingerprint
│           │   │   └── data/         # SettingsRepository (DataStore), Settings
│           │   └── res/              # strings, icons, themes (no layout XML files)
│           ├── test/                 # JUnit: packet, validation, broadcast math, vectors
│           └── androidTest/          # optional instrumented/Compose tests
└── .github/workflows/
    ├── ci.yml                        # go test, gradle test + assembleDebug
    └── release.yml                   # build binaries + APK, attach to a GitHub Release
```

## 6. Prototype notes (legacy, not part of the repository)

The original prototype (Qt/C++ `widget.cpp`, `widget.h`, `main.cpp`; Kotlin `MainActivity.kt`, `activity_main.xml`) is superseded and is not copied into the repository; keep a private copy elsewhere. Behavior carried over: UDP port 8888 and vertical battery bars on the PC. The delay-based sender is replaced by event-driven sending. Defects removed by the new design: sender thread tied to the Activity (killed by the OS, duplicated on rotation), fixed three-device UI, device identity by IPv4 only, plain-number payload without charging state, unvalidated input, `Toast` from a background thread, hard-coded screen index 1 on PC, timers that stop while the CPU sleeps.

## 7. Placeholders to replace

`<login>` is the owner's GitHub login. Replace it in these places:

| File | Where |
|---|---|
| `README.md` | "Quick start" step 1: the Releases URL |
| `docs/architecture.md` | D26 (`applicationId`, `namespace`, Go module path) and the Android source path in the layout tree (§5) |
| `docs/android.md` | §2: the package name row and the `namespace` / `applicationId` sentence |
| `docs/desktop.md` | Introduction (first paragraph): the Go module path |

(The mentions of `<login>` in §7 and §8 of this file are instructions and stay as they are.)

Rules for the Android identifier: lowercase letters, digits and underscores only, must not start with a digit; a GitHub login containing hyphens uses underscores (or omits them) in the package id, while the URLs keep the real login. The Go module path uses the real login.

## 8. Repository bootstrap (done by the owner before the first agent run)

1. Create the GitHub repository `chargemonitor` and choose the license in the creation form; clone it.
2. Copy `README.md` and `docs/` into it, with `<login>` replaced (§7).
3. Create the Android project in [Android Studio](https://developer.android.com/studio) as described in `android.md` §2, saving it into `android/` of the repository.
4. Install [Go](https://go.dev/dl/) (the agent runs `go mod init` and builds).
5. Do not add the legacy Qt/Kotlin prototype files. The agent creates `desktop/`, `testdata/`, `.github/` and `.gitignore` files.
6. Gradle dependencies (Compose, DataStore, Lazysodium, versions) are added by the agent; after each agent run, sync the project in Android Studio and report any build errors.

## 9. External references

- Go: https://go.dev
- `nacl/box` (Go sealed box): https://pkg.go.dev/golang.org/x/crypto/nacl/box
- libsodium sealed boxes: https://doc.libsodium.org/public-key_cryptography/sealed_boxes
- Lazysodium for Android: https://github.com/terl/lazysodium-android
- fyne-io/systray: https://github.com/fyne-io/systray
- Android Studio: https://developer.android.com/studio
- Jetpack Compose: https://developer.android.com/compose
- DataStore: https://developer.android.com/topic/libraries/architecture/datastore
- Foreground service types: https://developer.android.com/develop/background-work/services/fgs/service-types
- Doze and App Standby: https://developer.android.com/training/monitoring-device-state/doze-standby
- Vendor background limits: https://dontkillmyapp.com
