# Android sender

Kotlin, Jetpack Compose (Material 3), Android Studio project in `android/`. minSdk **21** (Android 5.0), targetSdk = latest stable at implementation time. Settings in [DataStore](https://developer.android.com/topic/libraries/architecture/datastore). Protocol: `protocol.md`.

## 1. Behavior summary

- One screen: configure the sender, start and stop it.
- Nothing is sent until the user presses **Start**. There is no autostart after reboot.
- Sending is done by a foreground service, independent of the Activity (rotation and swiping the app away do not affect it).
- Packets are sent on battery changes (level or state) plus a 300 s heartbeat.

## 2. Project setup (done by the owner in Android Studio)

Create the project in [Android Studio](https://developer.android.com/studio) with these settings, saved into `android/` of the repository:

| Setting | Value |
|---|---|
| Template | **Empty Activity** (the Compose template; not "Empty Views Activity") |
| Name | `ChargeMonitor` |
| Package name | `io.github.krowlink.chargemonitor` (see `architecture.md` §7 for the identifier rules) |
| Language | Kotlin |
| Minimum SDK | API 21 |
| Build configuration language | Kotlin DSL (`build.gradle.kts`) |

`namespace` and `applicationId` in `app/build.gradle.kts` are both `io.github.krowlink.chargemonitor`. `applicationId` identifies the app on the device and is the key for its data; it must not change after the first installation. Check after creation: `compose = true` under `buildFeatures`, `minSdk = 21`, and no `layout/activity_main.xml` in `res`. 

The release workflow publishes the APK as `chargemonitor-android.apk`.

Dependencies and versions (Compose BOM, activity-compose, lifecycle, DataStore, coroutines, Lazysodium with its JNA dependency) are added by the agent and pinned in `gradle/libs.versions.toml`.

## 3. Screen

One Compose screen (`MainScreen`) driven by `MainViewModel`. Layout:

- **Portrait:** one vertically scrollable column.
- **Landscape:** two panes side by side, each vertically scrollable: settings on the left, status and buttons on the right.
- The layout is chosen from the current orientation in code. The Activity does not declare `configChanges`; the ViewModel survives rotation, so form input is kept. Handle window insets (edge-to-edge) so content is not hidden by system bars.

| Element | Details |
|---|---|
| Device name | Text, required, trimmed, 1–32 chars. Prefilled with `Build.MODEL` on first launch. The trimmed value is what is stored and sent.|
| Target mode | **Broadcast (auto)** (default) or **Manual IP**. |
| Manual IP | IPv4 literal only (`a.b.c.d`, each part 0–255). Enabled only in Manual mode. Validated locally without DNS. Parts with leading zeros (for example `010.0.0.1`) are rejected. Not validated in Broadcast mode.|
| UDP port | Number, default 8888, range 1024–65535. |
| Public key | Optional. Standard base64 of a 32-byte X25519 public key. Empty = plaintext. After a valid key is entered, the app shows its fingerprint (`A1B2-C3D4-E5F6`). Invalid input shows an inline error. |
| Save | Validates and stores the settings. Disabled while the service is running. |
| Start / Stop | A single toggle button. Start is enabled only when the stored settings are valid. |
| Status line | `Stopped`, `Running · last sent 14:02 · 73 %`, `Waiting for Wi-Fi`, `Error: <short reason>`. |
| Device ID | Read-only short UID (first 8 chars) for reference. |

All settings fields are read-only while the service is running. The old delay spinner and lookup maps of the prototype do not exist; the heartbeat period is a constant. The notification permission (Android 13+) is requested on the first Start via the Activity Result API.

### 3.1 UI state

- `MainViewModel` holds the form draft, validation errors and the derived fingerprint, and reads stored settings from `SettingsRepository`.
- The status line comes from `SenderStatusHolder`, a process-wide `StateFlow` that the service updates (`Stopped`, `Running(lastSentTime, level, state)`, `WaitingForWifi`, `Error(message)`). The UI collects it lifecycle-aware.
- After the whole process was killed, the holder starts as `Stopped`; the reconciliation rule in §5 item 3 applies.

## 4. Permissions and manifest

| Permission | Why |
|---|---|
| `INTERNET` | UDP sockets |
| `ACCESS_NETWORK_STATE` | Network callbacks, `LinkProperties` (subnet) |
| `FOREGROUND_SERVICE` | Foreground service |
| `FOREGROUND_SERVICE_SPECIAL_USE` | Service type `specialUse` (Android 14+) |
| `POST_NOTIFICATIONS` | Notification of the foreground service (Android 13+) |
| `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS` | Optional prompt to exempt the app from battery optimization |

The service is declared with `android:foregroundServiceType="specialUse"` and the `PROPERTY_SPECIAL_USE_FGS_SUBTYPE` property (value `battery_status_broadcast`). The service and the heartbeat receiver are not exported. See [foreground service types](https://developer.android.com/develop/background-work/services/fgs/service-types); unlike `dataSync`, `specialUse` has no daily runtime limit on Android 15.

## 5. Service design

`SenderService` (foreground):

1. **Start.** The Activity calls `ContextCompat.startForegroundService()`; the service calls `startForeground()` within 5 s (API 26+). On API 21–25 a normal start is used. The notification channel is created on API 26+ with low importance. If the notification permission was denied, the service still starts.
2. **Pre-start checks.** Settings are loaded; an invalid stored public key, invalid IP or port aborts the start with `Error: <reason>` and the `running` flag stays false. A non-empty public key is never ignored.
3. **Running flag and recovery.**
   - `running = true` is written to DataStore at Start and `false` at Stop.
   - `START_STICKY`: if the OS kills the process, the service is recreated (possibly after a delay) with a null intent, reads the flag and continues sending if it is true.
   - **Watchdog:** the heartbeat alarm receiver checks the flag; if it is true while the service is not alive, it tries to start the service again. This is best-effort: Android 12+ restricts starting foreground services from the background (a `ForegroundServiceStartNotAllowedException` is caught and logged), and force-stopped apps do not restart until opened by the user. If the app is opened in the short window after an OS kill and before the system restarts the service, the flag is cleared and the user has to press Start again.
   - No autostart after reboot (alarms are cleared by a reboot). When the app is opened and the flag is true but the service is not alive, the flag is cleared and the UI shows `Stopped`.
4. **Notification.** Ongoing, text `Sending battery status to <target>`, with a **Stop** action; tapping it opens the app.
5. **Battery events.** `BatteryMonitor` calls `registerReceiver()` for `ACTION_BATTERY_CHANGED` (it cannot be declared in the manifest); the initial state comes from the sticky intent. Level = `EXTRA_LEVEL * 100 / EXTRA_SCALE` (invalid values are ignored). `state` follows the mapping in `protocol.md` §3.1. A packet is built only if `(level, state)` changed since the last send; sends are at least 1000 ms apart and the latest state wins. Reference: [BatteryManager](https://developer.android.com/reference/android/os/BatteryManager).
6. **Heartbeat.** `AlarmManager.setAndAllowWhileIdle()` (inexact, no special permission) with a `PendingIntent` to `HeartbeatReceiver`, re-armed after each firing, about every 300 s. Handler or coroutine delays must not be used for this: they pause while the CPU sleeps. The offline threshold (3 intervals, 15 min) tolerates inexact timing. **Known risk:** verify on real devices (`roadmap.md` §3); if heartbeats are unreliable in Doze, evaluate exact alarms or a partial wake lock.
7. **Network.** `ConnectivityManager.registerNetworkCallback` with a request for `TRANSPORT_WIFI`; do **not** require `NET_CAPABILITY_INTERNET` or `NET_CAPABILITY_VALIDATED`. Without Wi-Fi the status is `Waiting for Wi-Fi` and nothing is sent. When Wi-Fi returns or its `LinkProperties` change, the broadcast address is recomputed and a packet is sent immediately. The socket is bound with [`Network.bindSocket`](https://developer.android.com/reference/android/net/Network#bindSocket(java.net.DatagramSocket)).
8. **Sending.** `UdpSender` runs on a background dispatcher (never the main thread). `DatagramSocket` with `setBroadcast(true)`. Auto mode: send to the subnet broadcast address; on `IOException` retry once to `255.255.255.255`. Failures are logged and shown in the status line; the service does not crash and retries at the next event or heartbeat.
9. **Encryption.** If a public key is stored, wrap the JSON in a sealed box and prefix `0x01`; otherwise send plaintext JSON (`protocol.md` §2, §6).
10. **Stop.** Cancel the alarm, unregister callbacks and receivers, close the socket, write `running = false`, `stopSelf()`.

### 5.1 Battery optimization

On the first Start the app explains the issue and offers to open the system dialog for `ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS` (optional; the user may decline). This permission is restricted on Google Play, which is irrelevant because distribution is GitHub only. The README links to [dontkillmyapp.com](https://dontkillmyapp.com) for vendor-specific settings.

## 6. Storage

DataStore Preferences keys:

| Key | Type | Default |
|---|---|---|
| `uid` | String (UUID) | generated on first launch |
| `name` | String | `Build.MODEL` |
| `target_mode` | enum `AUTO` / `MANUAL` | `AUTO` |
| `manual_ip` | String | empty |
| `udp_port` | Int | 8888 |
| `public_key` | String (base64) | empty |
| `running` | Boolean | false |
| `battery_prompt_shown` | Boolean | false |

Failure handling:
- **Store missing:** defaults are used; a new `uid` is generated.
- **Store corrupted:** a `ReplaceFileCorruptionHandler` resets it to defaults. The `uid` is lost, so the PC shows the device as a new one and the old entry goes offline and is later evicted or removed.
- **Invalid values** (port out of range, malformed IP) are replaced with defaults when read.
- **Invalid public key** is never replaced silently; see §5 item 2.

## 7. Errors and logging

- No `Toast` for background events. User-visible problems go to the status line; details go to `Log.d` / `Log.w` with tag `ChargeMonitor`.
- Invalid settings are rejected at Save with inline errors.

## 8. Dependencies

AndroidX: core-ktx, activity-compose, Compose BOM (ui, material3, tooling), lifecycle-viewmodel-compose, lifecycle-runtime-compose, datastore-preferences, kotlinx-coroutines-android. Sealed box: [Lazysodium for Android](https://github.com/terl/lazysodium-android) (with JNA). Check its compatibility with minSdk 21 and the APK size impact at implementation time, and record the result here.

Pinned versions (see `android/gradle/libs.versions.toml`): core-ktx 1.17.0, activity-compose 1.11.0, Compose BOM 2025.09.01, lifecycle 2.9.4, datastore-preferences 1.1.7, kotlinx-coroutines-android 1.11.0, Lazysodium 5.1.0, JNA 5.19.1, org.json:json 20260814, JUnit 4.13.2, kotlinx-coroutines-test 1.11.0. The versions are the newest that still support `minSdk = 21`: from activity-compose 1.12.0, core-ktx 1.18.0, Compose 1.10.x and datastore-preferences 1.2.0 on, the published AARs declare `minSdkVersion` 23 or 24. Lazysodium 5.1.0 declares `minSdkVersion 19`, so it is compatible with 21.

Lazysodium 5.2.0 (the current release) cannot be used: it and its `resource-loader` 2.1.0 dependency are compiled for Java 21 (class file version 65), while the project builds and tests on Java 17 (CI). 5.1.0 is the newest version built for Java 8 (class file version 52); its public API is identical to 5.2.0. The unit tests use `lazysodium-java` 5.1.0 with `jna` 5.19.1; the app uses `lazysodium-android` 5.1.0 with the same JNA version.

Debug APK size: 9,560,706 bytes before the new dependencies, 13,899,877 bytes after (measured with `assembleDebug` on 2026-12-18; the size moves by a few tens of kilobytes between builds, because the baseline profile and the dex file order change). The increase comes from `libsodium.so` (about 1.4 MB for the four ABIs) and the JNA dispatch library (about 0.9 MB for the four ABIs).

The release APK (`assembleRelease`) is 3,223,936 bytes unsigned, because the release build type runs R8. R8 renames and removes code, so the classes that Lazysodium and JNA resolve at run time need keep rules; they are in `android/app/src/main/keepRules/rules.keep`.

## 9. Tests

- **Unit (JUnit):** packet JSON encoding and field limits; validation of name, IP, port and key; `state` mapping; fingerprint; broadcast address math (`ip | ~mask` for several prefix lengths); change detection and send coalescing; sealed-box decryption of the shared vector from `testdata/protocol/`; handling of a corrupted or invalid stored configuration.
- **Manual:** see `roadmap.md` §3. Use an emulator or device from [Android Studio](https://developer.android.com/studio): Android 5.x and the newest available version.

## 10. Future: receiver tab (not in v1)

A second tab "Receiver" with the same features as the PC (start/stop, optional encryption key pair, device list with remove) will reuse the protocol and registry rules. Receiving broadcast on Android needs a `MulticastLock` and a foreground service. Nothing in v1 may hard-code the sender role: keep `protocol/` and `data/` reusable.
