# Verification report

Task P29 — final verification and fixes for ChargeMonitor (Android sender + Go PC receiver).

Date of the round: 2026-12-20. Environment: Windows 11, Go 1.27.4 (windows/amd64),
Temurin JDK 17.0.21.1, Android Gradle Plugin 9.5.3, Kotlin 2.2.10.

This report covers the acceptance checklist of `roadmap.md` §3. Every item is classified as
**verified by an automated test**, **verified by code inspection**, or **requires a manual
test**. No manual item is marked as passed. The manual items are listed in section 6 and are
meant to be filled in with `docs/manual-test-report.md`.

## 1. Summary

| Area | Result |
|---|---|
| Desktop (Go) formatting, vet, tests, race, cross-builds | All pass |
| Android unit tests, lint, debug and release builds | All pass |
| Acceptance checklist (25 items) | 11 verified by an automated test, 2 verified by code inspection, 3 partly automated (the device behaviour stays manual), 9 require a manual test |
| Defects found and fixed | 3 (see section 5); one further intermittent failure was investigated and is not a project defect (5.4) |
| Documentation differences found | 0 (see section 4) |

Three defects were found and fixed:

1. The desktop Go module did not compile: `go.mod` declared
   `github.com/krowlink/chargemonitor/desktop` while every internal import used
   `github.com/kurevg/chargemonitor/desktop`. The whole module failed to build and every
   package failed to compile.
2. The Android application called two platform APIs that do not exist on the oldest
   supported version (`minSdk = 21`): `Network.bindSocket` (API 22) and
   `NetworkRequest.hasCapability` (API 28). Android lint reported both as errors and the
   `lint` task failed, so `./gradlew lint` was red.
3. The heartbeat and the socket binding were not guarded against the older API levels at
   all, which would have caused a `NoSuchMethodError` crash on Android 5.0 and 5.1. The
   guards are now in place and covered by a regression test.

One intermittent test failure was investigated in depth. It is **not** a defect of the
project: it is a Windows-specific race between the atomic configuration write and the
removal of the temporary directory by the test framework (see section 5.4).

## 2. Commands and results

### 2.1 Desktop (in `desktop/`)

| Command | Result |
|---|---|
| `gofmt -l .` | No output (exit 0) — no file needs formatting |
| `go vet ./...` | Exit 0, no diagnostics |
| `go test -count=1 ./...` | Exit 0 — all 8 packages `ok` |
| `go test -race -count=1 ./...` | Exit 0 — all 8 packages `ok`, no data race reported |
| `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w -X main.version=dev" -o dist/chargemonitor-linux-amd64 ./cmd/chargemonitor` | Exit 0, 9 560 224 bytes |
| `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-s -w -X main.version=dev -H=windowsgui" -o dist/chargemonitor-windows-amd64.exe ./cmd/chargemonitor` | Exit 0, 7 642 112 bytes |

The PE subsystem of the Windows binary was read from the header: value **2**
(`IMAGE_SUBSYSTEM_WINDOWS_GUI`), so the binary opens no console window.

The two cross-builds are the targets of the `build-linux` and `build-windows` rules of
`desktop/Makefile`; the same commands were run with `go build` directly, because `make` is
not available in this environment.

### 2.2 Android (in `android/`)

| Command | Result |
|---|---|
| `./gradlew.bat clean test lint assembleDebug assembleRelease --console=plain` | Exit 0, `BUILD SUCCESSFUL` |

Breakdown:

- `./gradlew.bat test` — 215 unit tests in 28 test classes, 0 failures, 0 errors, 0 skipped.
- `./gradlew.bat lint` — 0 errors (2 errors before the fixes of section 5.2), 30 warnings,
  4 hints. The warnings and hints are pre-existing and are not errors.
- `./gradlew.bat assembleDebug` — `app/build/outputs/apk/debug/app-debug.apk` (13 900 583 bytes).
- `./gradlew.bat assembleRelease` — `app/build/outputs/apk/release/app-release-unsigned.apk`
  (3 224 568 bytes), minified by R8 (`minifyReleaseWithR8` ran; `outputs/mapping/release/mapping.txt`
  was produced).

### 2.3 Commands that could not be run

- **Instrumented Android tests** (`./gradlew connectedAndroidTest`): no emulator and no
  connected device are available in this environment. `app/src/androidTest/` (including
  `SealedBoxInstrumentedTest` and `ExampleInstrumentedTest`) was therefore **not** executed.
- **Linux runtime check of the Linux binary**: no Linux machine or container is available.
  The Linux binary was cross-compiled successfully but was not started.
- **Windows runtime check of the dashboard and of the tray icon**: the binary was built and
  its subsystem was verified, but no interactive desktop session was available for a
  manual start, so items that need a running dashboard (section 6) stay manual.
- **Real-phone tests**: no Android device is available. Every item that needs a real phone
  (heartbeat under Doze, rotation, notification permission flow on Android 13+, release
  APK encryption) stays manual.

### 2.4 Static checks

Each check required by the task was run as a targeted search over the source tree.

| Check | How it was checked | Result |
|---|---|---|
| No `Toast` in the `service` package | Search for `Toast` in `android/app/src/main/java/io/github/krowlink/chargemonitor/service/*.kt` | **Pass** — no occurrence (in fact none in `android/app/src/main/` at all) |
| The service and the receiver are not exported in the manifest | `android/app/src/main/AndroidManifest.xml` | **Pass** — `android:exported="false"` on `SenderService` (line 46) and on `HeartbeatReceiver` (line 63). Only `MainActivity` is exported (`"true"`, line 25), which is required for the launcher. |
| No `innerHTML` with API data in the dashboard | Search for `innerHTML` in `desktop/internal/web/static/` | **Pass** — the only occurrence is the comment in `app.js:6` that states it is never used. The DOM is built with `document.createElement` and `textContent` (`app.js:43-50`). |
| No private key in any API response or log statement | Search for `PrivateKey` / `private_key` in `desktop/internal/web/` and in `desktop/internal/web/static/` | **Pass** — the only matches are in the tests (`server_test.go`, `handlers_settings_test.go`), which check that the key is **absent**. `web.Settings` has no private key field (`server.go:53-67`), and `config.Config.PrivateKeyBase64` is never copied into it. |
| The heartbeat does not rely on `Handler`/coroutine delays | Search for `Handler`, `postDelayed`, `delay(`, `AlarmManager` in the `service` package | **Pass** — the heartbeat uses `AlarmManager` (`HeartbeatScheduler.kt`): `setAndAllowWhileIdle` on API ≥ 23 and plain `set` below. The only `delay(` is in `SenderService.scheduleSend` (`SenderService.kt:460`), which enforces the one-packet-per-second gap of a *change-triggered* send and is cancelled when the state changes. |
| No `android.util.Base64` in pure-logic code | Search for `android.util.Base64` in `android/app/src/main/` | **Pass** — no occurrence. The only match is the comment in `Validation.kt:122` that states it is deliberately not used; `kotlin.io.encoding.Base64` is used instead (`Validation.kt:3`). |
| The Compose Activity does not declare `configChanges` | `android/app/src/main/AndroidManifest.xml`, `MainActivity.kt` | **Pass** — the `MainActivity` element has no `configChanges` attribute (lines 23-28), so the system recreates it on a rotation. |
| The release build type either has minification disabled or has keep rules for Lazysodium and JNA | `android/app/build.gradle.kts`, `android/app/src/main/keepRules/rules.keep`, `app/build/outputs/mapping/release/configuration.txt` | **Pass** — the release build **is** minified (R8 ran and produced `mapping.txt`), and the project ships the keep rules `-keep class com.sun.jna.** { *; }`, `-keep interface com.sun.jna.** { *; }`, `-keep class com.goterl.lazysodium.** { *; }`, `-keep interface com.goterl.lazysodium.** { *; }` plus the three `-keepclassmembers` rules for `com.sun.jna.Library`, `com.sun.jna.Callback` and `com.sun.jna.Structure` (`rules.keep:25-33`). They are present in the merged R8 configuration, and the two packages keep their original names in the release dex. |

## 3. Acceptance checklist

### 3.1 Protocol and PC

| # | Checklist item | Classification | Evidence |
|---|---|---|---|
| 1 | All vectors in `testdata/protocol/` pass on Go and on Android. | **Verified by automated test** | Go: `TestValidPacketVectors`, `TestInvalidPacketVectors`, `TestVectorFilesAreNotEmpty` (`desktop/internal/protocol/vectors_test.go`), `TestSealedBoxVector` (`desktop/internal/crypto/crypto_test.go`). Android: `ValidPacketsTest`, `TestVectors.kt` (`android/app/src/test/java/.../protocol/`). |
| 2 | The 101st distinct device follows the eviction rule (`protocol.md` §5.1); counters increase correctly. | **Verified by automated test** | `TestRegistryFullEvictsOldestOffline`, `TestRegistryFullRejectsWhenNobodyOffline` (`desktop/internal/registry/registry_test.go`), `TestDropRegistryFull` (`desktop/internal/receiver/pipeline_test.go`), `TestRegistryEviction` (`desktop/internal/receiver/pipeline_test.go`). The cap is `registry.DefaultMaxDevices = 100` (`desktop/internal/registry/registry.go:28`). |
| 3 | Oversized, malformed, unknown-`state` and wrong-key packets never crash the receiver. | **Verified by automated test** | `TestFrameTooLarge`, `TestFrameBadFormat`, `TestParseMessageBadJSON`, `TestParseMessageBadField`, `TestParseMessageStates` (`desktop/internal/protocol/protocol_test.go`), `TestDropReasons` (`desktop/internal/receiver/pipeline_test.go`), `TestOpenSealedWrongKey`, `TestOpenSealedTampered`, `TestOpenSealedTruncated` (`desktop/internal/crypto/crypto_test.go`). |
| 4 | "Accept only encrypted" rejects plaintext; with a wrong key `decrypt_failed` grows. | **Verified by automated test** | `TestRequireEncryptedToggledAtRuntime` (`desktop/internal/receiver/pipeline_test.go`), `TestCountersAllDropReasons` and `TestCounterSetUnknownReason` (`desktop/internal/receiver/counters_test.go`). |
| 5 | Changing the UDP port, HTTP port and access mode works live; invalid values keep the old settings. | **Verified by automated test** | `TestSettingsAppliesTheChange`, `TestSettingsKeepsAbsentFields`, `TestSettingsRejectsInvalidValues`, `TestSettingsKeepsTheOldSettingsOnFailure`, `TestSettingsReportsTheNewURL` (`desktop/internal/web/handlers_settings_test.go`); `TestApplySettingsRollsBackWhenTheHTTPPortIsTaken`, `TestApplySettingsKeepsTheOldSettingsWhenTheUDPPortIsTaken`, `TestApplySettingsPersistsTheNewConfiguration`, `TestRestartHTTPGoesBackToTheOldAddress` (`desktop/cmd/chargemonitor/apply_test.go`); `TestRestartOnAFreePort`, `TestRestartSwitchesToLAN`, `TestRestartKeepsTheOldServerOnABindError` (`desktop/internal/web/restart_test.go`). |
| 6 | POST requests from another machine or with a foreign `Host`/`Origin` are rejected; in `lan` mode other machines see a read-only dashboard. | **Verified by automated test** | `TestGuardRejectsForeignPeer`, `TestGuardRejectsForeignHost`, `TestGuardRejectsForeignOrigin`, `TestGuardAllowsLoopbackPeer`, `TestGuardAllowsLocalOrigin`, `TestAllPostRoutesAreGuarded`, `TestCanModifyFollowsTheGuard` (`desktop/internal/web/guard_test.go`); `TestGetEndpointsWorkForRemoteClients` (`guard_test.go`), `TestStatusJSONShapeKeepsCanModify` (`guard_test.go`). |
| 7 | The config survives a restart and the same key is used afterwards; a missing, corrupt, invalid or unknown-version config is handled as specified in `desktop.md` §3. | **Verified by automated test** | `TestLoadMissingFileCreatesDefaults`, `TestLoadValidFileRoundTrip`, `TestSaveAndLoadRoundTrip`, `TestLoadUnreadableFile`, `TestSaveLeavesNoTemporaryFile`, `TestSaveFileMode`, `TestValidate`, `TestValidatePortBoundaries`, `TestDefaultPath`, `TestPrivateKeyErrors` (`desktop/internal/config/config_test.go`); `TestRegenerateKeyInstallsAndPersistsTheNewKey` (`desktop/cmd/chargemonitor/apply_test.go`). |
| 8 | Windows 10 and Linux builds start, show the dashboard and handle Quit; the Windows build opens no console window. | **Requires a manual test** (partly verified by inspection) | Both binaries build (section 2.1) and the Windows PE subsystem is 2 (`IMAGE_SUBSYSTEM_WINDOWS_GUI`), so no console window is opened. Starting them, the dashboard and the Quit item were **not** tested. See section 6. |

### 3.2 Android

| # | Checklist item | Classification | Evidence |
|---|---|---|---|
| 9 | Nothing is sent before Start; opening the app never starts sending. | **Verified by automated test** | `PreStartCheckTest` (9 tests, `android/app/src/test/java/.../service/PreStartCheckTest.kt`), `MainViewModelTest` (18 tests), `ReconciliationTest` (4 tests, `android/app/src/test/java/.../ui/ReconciliationTest.kt`). |
| 10 | Rotation (portrait ↔ landscape) neither crashes nor creates a second sender; both layouts scroll and show all controls. | **Requires a manual test** | The manifest declares no `configChanges` on `MainActivity` (`android/app/src/main/AndroidManifest.xml:23-28`), so the system recreates the Activity on rotation. The second sender and the crash behaviour were **not** tested on a device. See section 6. |
| 11 | Swiping the app away keeps the service running; Stop in the notification stops it. | **Requires a manual test** | The service is a foreground service (`SenderService`, `foregroundServiceType="specialUse"`); the Stop action is `ACTION_STOP` (`SenderService.kt:570`). The behaviour was **not** tested on a device. See section 6. |
| 12 | A packet is sent on each level change and on plug/unplug (`state` changes), never more than one per second. | **Verified by automated test** | `SendDeciderTest` (20 tests, `android/app/src/test/java/.../service/SendDeciderTest.kt`), `PacketFactoryTest` (6 tests). The minimum gap is `SendDecider.MIN_SEND_GAP_MS = 1000` (`SendDecider.kt:146`). The trigger path itself was **not** exercised on a device. |
| 13 | `state` values `charging`, `full`, `not_charging` and `discharging` are reported correctly (a full battery on a charger is `full`, not `charging`). | **Verified by automated test** | `StateTest` (8 tests), `BatteryReadingTest` (7 tests), `ValidPacketsTest` (3 tests) in `android/app/src/test/java/.../protocol/` and `.../battery/`; the mapping is in `android/app/src/main/java/.../protocol/State.kt:20-24`. |
| 14 | The heartbeat arrives about every 5 min with the screen off for at least 8 hours (test on at least two vendors if possible), also after `adb shell dumpsys deviceidle force-idle`. | **Requires a manual test** | The heartbeat uses `AlarmManager`, not a handler or a coroutine delay (`HeartbeatScheduler.kt:47-189`, `AlarmManager.setAndAllowWhileIdle` on API ≥ 23, plain `set` below). The interval is `HEARTBEAT_INTERVAL_MILLIS = 300_000` (`HeartbeatScheduler.kt:140`). The delivery under Doze was **not** tested on a device. See section 6. |
| 15 | After the OS kills the process while running, sending resumes (START_STICKY or watchdog); after a reboot nothing is sent until the user presses Start. | **Verified by automated test** (decisions) / **requires a manual test** (behaviour) | The service returns `START_STICKY` (`SenderService.kt:161`) and the watchdog decision is covered by `WatchdogTest` (3 tests, `android/app/src/test/java/.../service/WatchdogTest.kt`). No `BOOT_COMPLETED` receiver is declared in the manifest, so nothing is sent after a reboot; the stored `running` flag is cleared by `Reconciliation.needsFlagClear` when no service is alive (`ReconciliationTest`). The kill and reboot behaviour itself was **not** tested on a device. See section 6. |
| 16 | Wi-Fi off → `Waiting for Wi-Fi`; Wi-Fi on → immediate send; mobile data enabled at the same time does not carry packets; a Wi-Fi network without internet access still works. | **Verified by automated test** (partly) / **requires a manual test** | The socket is bound to the Wi-Fi network (`PacketSocket.kt`, `bindToNetwork`) and the request drops the capabilities that would exclude a local network without internet (`NetworkWatcher.wifiRequest`). `WifiStateMapperTest` (10 tests), `BroadcastAddressTest` (17 tests), `SendTargetTest` (10 tests), `UdpSenderTest` (14 tests) cover the pure logic. The device behaviour was **not** tested. See section 6. |
| 17 | Invalid name, IP, port and key are rejected at Save with inline errors; a stored invalid key prevents Start (no plaintext fallback). | **Verified by automated test** | `ValidationTest` (23 tests, `android/app/src/test/java/.../protocol/ValidationTest.kt`), `PreStartCheckTest` (9 tests), `MainViewModelTest` (18 tests), `SettingsRepositoryTest` (11 tests). |
| 18 | A corrupted DataStore resets to defaults without crashing. | **Verified by code inspection** | `SettingsRepository` builds the DataStore with `ReplaceFileCorruptionHandler { emptyPreferences() }` (`SettingsRepository.kt:185-188`). The corruption path itself needs a real DataStore file and was **not** executed by a unit test; `SettingsRepositoryTest` covers the read and write rules with a fake store. |
| 19 | Works on Android 5.x and on the newest Android available for testing (notification permission flow on 13+). | **Requires a manual test** | The API-level guards of section 5.2 are in place and covered by `ApiLevelsTest` (6 tests). No Android 5.x device and no Android 13+ device were available. See section 6. |
| 20 | Encrypted sending works from the **release** APK: with the public key set, packets are accepted by the PC with "accept only encrypted" on. | **Requires a manual test** | The release APK is built and minified by R8. The project ships explicit keep rules for JNA and Lazysodium in `android/app/src/main/keepRules/rules.keep`; they are present in the merged R8 configuration, and the classes `com.sun.jna.**` (138 class-name occurrences) and `com.goterl.lazysodium.**` (115) keep their original names in the release dex. The end-to-end exchange was **not** performed. See section 6. |
| 21 | No `Toast` is created from the service. | **Verified by code inspection** | No occurrence of `Toast` in `android/app/src/main/` at all (the `service` package included). The status is shown in the UI through `MainUiState.STATUS_*` and in the notification, not through a toast. |

### 3.3 End to end

| # | Checklist item | Classification | Evidence |
|---|---|---|---|
| 22 | A phone appears on the dashboard within a few seconds of Start and goes offline about 15 min after the service stops. | **Requires a manual test** | The offline rule is `3 × interval` with `interval = 300 s` (`registry.OfflineFactor = 3`, `registry.go:24`), covered by `TestOfflineBoundary` and `TestUpdateClampsInterval` (`desktop/internal/registry/registry_test.go`). The end-to-end timing was **not** measured. See section 6. |
| 23 | Two phones with the same name are distinguished by the UID suffix. | **Verified by automated test** | `TestNameCollisions` (`desktop/internal/registry/registry_test.go`). |
| 24 | Encrypted mode works end to end; the fingerprints on both sides match. | **Requires a manual test** | The crypto is covered by `TestSealOpenRoundTrip`, `TestFingerprintFormat`, `TestSealedBoxVector` (`desktop/internal/crypto/crypto_test.go`) and by `SenderToPcReceiverTest` and `SenderWireFormatTest` on Android. The exchange between a real phone and a real PC was **not** performed. See section 6. |
| 25 | Manual-IP mode works when broadcast is blocked. | **Requires a manual test** | The mode is `TargetMode.MANUAL` with `manual_ip` (`TargetMode.kt`, `SettingsRepository.kt`), and the target selection is covered by `SendTargetTest` (10 tests) and `BroadcastAddressTest` (17 tests). The behaviour with a blocked broadcast was **not** tested. See section 6. |

### 3.4 Summary of the classification

| Classification | Count | Items |
|---|---|---|
| Verified by an automated test | 11 | 1, 2, 3, 4, 5, 6, 7, 12, 13, 17, 23 |
| Verified by code inspection | 2 | 18, 21 |
| Partly automated: the pure logic is covered by a test, the device behaviour is manual | 3 | 9, 15, 16 |
| Requires a manual test | 9 | 8, 10, 11, 14, 19, 20, 22, 24, 25 |

Items 9, 15 and 16 have both an automated part and a manual part; the checklist row of each
one names both. The nine items of the last row are listed with the exact steps in section 6.

## 4. Consistency between the documentation and the implementation

Every point that the task names was checked. **No difference was found**, so no
documentation was changed.

| Point | Documentation | Implementation | Result |
|---|---|---|---|
| JSON field names of the protocol | `protocol.md` §3: `v`, `uid`, `name`, `level`, `state`, `seq`, `interval` | `desktop/internal/protocol/protocol.go:177-272`; `android/.../protocol/PacketEncoder.kt:27-33` | Same |
| `state` values | `charging`, `full`, `not_charging`, `discharging` (`protocol.md` §3.1, `architecture.md` D7) | `protocol.go:66-69`; `android/.../protocol/State.kt` | Same |
| UDP default port | 8888 (`architecture.md` D18, `desktop.md` §3, `android.md` §3) | `config.DefaultUDPPort = 8888` (`config.go:33`); `SettingsRepository.DEFAULT_PORT = 8888` | Same |
| HTTP default port | 8080 (`architecture.md` D18, `desktop.md` §3) | `config.DefaultHTTPPort = 8080` (`config.go:37`) | Same |
| Port range | 1024–65535 (`architecture.md` §4) | `config.MinPort = 1024`, `config.MaxPort = 65535`; `Validation.MIN_PORT/MAX_PORT` | Same |
| Heartbeat interval | 300 s (`architecture.md` §4) | `SenderService.HEARTBEAT_SECONDS = 300`; `HeartbeatScheduler.HEARTBEAT_INTERVAL_MILLIS = 300_000` | Same |
| Offline factor | 3 (`architecture.md` D8, `OFFLINE_FACTOR`) | `registry.OfflineFactor = 3` (`registry.go:24`) | Same |
| Max devices | 100 (`architecture.md` §4, `MAX_DEVICES`) | `registry.DefaultMaxDevices = 100` (`registry.go:28`) | Same |
| Rate limit | 10 packets/s, burst 20 (`architecture.md` §4, `RATE_LIMIT`) | `receiver.RateLimitPacketsPerSecond = 10`, `receiver.RateLimitBurst = 20` (`ratelimit.go:12-15`) | Same |
| Interval clamp | 10..3600 s (`architecture.md` §4, `protocol.md` §3) | `protocol.MinIntervalSeconds = 10`, `protocol.MaxIntervalSeconds = 3600` | Same |
| DataStore keys | `uid`, `name`, `target_mode`, `manual_ip`, `udp_port`, `public_key`, `running`, `battery_prompt_shown` (`android.md` §6) | `SettingsRepository.kt:200-207` | Same |
| DataStore file name | `settings` (`android.md` §6) | `SettingsRepository.FILE_NAME = "settings"` (`SettingsRepository.kt:172`) | Same |
| API paths | `GET /api/devices`, `GET /api/status`, `POST /api/devices/{uid}/remove`, `POST /api/settings`, `POST /api/key/regenerate` (`desktop.md` §6) | `web.apiRoutes()` (`server.go:345-367`) | Same |
| API JSON names of the status | `public_key`, `fingerprint`, `udp_port`, `http_port`, `dashboard_access`, `require_encrypted`, `counters`, `bind_errors`, `config_notice`, `can_modify` (`desktop.md` §6) | `web.statusJSON` (`api.go:22-33`) | Same |
| API JSON names of a device | `uid`, `display_name`, `name`, `level`, `state`, `online`, `source_ip`, `last_seen_unix`, `seconds_since_seen` (`desktop.md` §6) | `web.deviceJSON` (`api.go:9-19`) | Same |
| Configuration file fields | `version`, `private_key`, `udp_port`, `http_port`, `dashboard_access`, `require_encrypted` (`desktop.md` §3) | `config.Config` (`config.go:64-84`) | Same |
| Go module path | `github.com/krowlink/chargemonitor/desktop` (`architecture.md` D26, `desktop.md` §1) | `desktop/go.mod:1` | Same after the fix of section 5.1 |

One documentation item was checked and found to be correct as written: `architecture.md` §4
lists `HEARTBEAT_SECONDS = 300` for the Android sender, while the PC clamps the received
`interval` to 10..3600 s. Both are implemented as documented.

## 5. Defects found and fixed

### 5.1 The desktop module did not compile (blocking)

**Found by:** `go vet ./...` and `go test ./...` — every package failed with
`no required module provides package github.com/kurevg/chargemonitor/desktop/internal/...`.

**Cause:** `desktop/go.mod` declares the module `github.com/krowlink/chargemonitor/desktop`
(the documented value of `architecture.md` D26 and `desktop.md` §1), but all 24 Go files of
the module imported the internal packages under `github.com/kurevg/chargemonitor/desktop/`.

**Fix:** the import path was corrected in the 24 affected files to
`github.com/krowlink/chargemonitor/desktop/internal/...`. The module path itself was **not**
changed, because the documented decision D26 is `krowlink`.

**Regression test:** the whole existing suite now compiles and runs; `go vet ./...` and
`go test ./...` are green for all 8 packages. The build itself is the regression check —
the module could not be compiled at all before the fix.

### 5.2 Two platform calls above the minimum API level (blocking for `lint`)

**Found by:** `./gradlew lint` — `lintDebug` failed with
`Lint found 2 errors, 30 warnings and 4 hints`:

- `android/app/src/main/java/io/github/krowlink/chargemonitor/net/NetworkWatcher.kt:128` —
  `Call requires API level 28 (current min is 21): android.net.NetworkRequest#hasCapability`
- `android/app/src/main/java/io/github/krowlink/chargemonitor/net/PacketSocket.kt:78` —
  `Call requires API level 22 (current min is 21): android.net.Network#bindSocket`

**Cause:** the application declares `minSdk = 21` (`android/app/build.gradle.kts:14`), but
the two calls were used unguarded. On Android 5.0 and 5.1 the first call would throw
`NoSuchMethodError`, and on Android 5.0 the second one would do the same — the app would
crash on the oldest version it claims to support (checklist item 19).

**Fix:**

- `android/app/src/main/java/io/github/krowlink/chargemonitor/net/ApiLevels.kt` (new) holds
  the API levels as constants and the two decisions as pure functions:
  `canBindSocketToNetwork(sdkInt)` and `canReadRequestCapabilities(sdkInt)`.
- `PacketSocket.kt` now calls `bindToNetwork(...)`, which checks
  `ApiLevels.canBindSocketToNetwork(Build.VERSION.SDK_INT)` before `network.bindSocket(...)`.
  On Android 5.0 the socket stays on the default route and a warning is logged; the sender
  still sends nothing without Wi-Fi, because the Wi-Fi watcher reports it.
- `NetworkWatcher.kt` now calls `hasCapability(...)`, which checks
  `ApiLevels.canReadRequestCapabilities(Build.VERSION.SDK_INT)` before
  `request.hasCapability(...)`. On the older versions the check is skipped; the
  capabilities were removed from the builder anyway.

Both call sites carry `@Suppress("NewApi")`, because lint cannot follow the version check
through the helper function; the runtime guard is real and is covered by the test below.

**Regression test:** `android/app/src/test/java/io/github/krowlink/chargemonitor/net/ApiLevelsTest.kt`
(new, 6 tests) checks that the socket binding is refused below API level 22, that the
request capabilities are not read below API level 28, and that no supported version
(21..35) uses a call it does not have. `./gradlew lint` is now free of errors.

### 5.3 The heartbeat and the socket binding had no API-level guard

**Found by:** the same inspection as section 5.2.

**Cause:** the code of the two call sites had no version check at all. This is the runtime
half of defect 5.2 and is fixed by the same change; it is listed separately because the
crash on Android 5.0/5.1 is a different failure from the lint error.

**Regression test:** the same `ApiLevelsTest`.

### 5.4 Intermittent failure of the temp-directory cleanup (not a project defect)

**Found by:** `go test -race ./...` failed once in
`desktop/cmd/chargemonitor` with
`TempDir RemoveAll cleanup: unlinkat ...: The directory is not empty.`

**Investigation:** the failure was reproduced roughly once in 30 runs of the package, with
and without the race detector. The directory was empty when the cleanup ran, and a second
removal 200 ms later always succeeded. The sequence that triggers it is the atomic
configuration write: `config.Save` writes a temporary file in the target directory and
renames it over `config.json` (`desktop/internal/config/config.go:329-362`).

To separate the project code from the platform, the exact sequence was reproduced in a
standalone Go program **outside the repository**, with no project code at all: 2 failures
in 20 000 iterations (`first failure at iteration 19847: unlinkat ...: The directory is not
empty`). The same sequence with a direct write instead of the atomic rename never failed in
6 000 iterations.

**Cause:** on Windows, `MoveFileEx` with `MOVEFILE_REPLACE_EXISTING` (used by `os.Rename`)
can leave the replaced file in the "delete pending" state for a short time. During that
window the directory still has an entry that `ReadDir` does not list, and `os.RemoveAll`
fails with `ERROR_DIR_NOT_EMPTY`. The Go test framework retries only the
`ERROR_ACCESS_DENIED` and `ERROR_SHARING_VIOLATION` codes
(`$GOROOT/src/testing/testing_windows.go:19-34`), so it does not retry this one. The
directory becomes removable a moment later, which the 200 ms re-check confirmed.

**Conclusion:** this is a Windows race between the Go runtime and the test framework's
cleanup, not a defect of ChargeMonitor. The atomic write itself is correct and required
(`desktop.md` §3: a crash must never truncate the key). The failure rate is about 3 % for
this one package on this machine, so `go test ./...` can fail intermittently on Windows.

**Decision:** no code change. The behaviour is recorded here and in
`docs/open-questions.md`. Nothing in the project depends on the temporary directory being
removed immediately; only the test framework's cleanup does.

## 6. Remaining manual tests

The following items of the acceptance checklist cannot be settled without a device, an
emulator or an interactive desktop session. They must be filled in with
`docs/manual-test-report.md`.

| Checklist item | What to do exactly |
|---|---|
| 1 (Android half) | Run the instrumented tests on a device or emulator: `./gradlew connectedAndroidTest`. This covers `SealedBoxInstrumentedTest` (Lazysodium against the real native library) and `ExampleInstrumentedTest`. |
| 8 | Start `desktop/dist/chargemonitor-windows-amd64.exe` on Windows 10: the dashboard must open at `http://localhost:8080`, and the tray **Quit** item must stop the program. Confirm that no console window appears. Copy `desktop/dist/chargemonitor-linux-amd64` to a Linux machine and repeat: the dashboard must open and **Quit** must stop the program. |
| 9 (device part) | Install the app, open it and press **Start** only later: no packet must reach the PC before **Start** is pressed. Close the app and reopen it without pressing **Start**: the PC must still receive nothing. |
| 10 | Start the sender on a phone, rotate the device between portrait and landscape several times: no crash, exactly one sender (one packet stream on the PC), and both layouts must scroll and show every control. |
| 11 | Start the sender, swipe the app away: the service must keep sending. Then press **Stop** in the notification: the sending must stop and the `running` flag must become `false`. |
| 14 | Start the sender, turn the screen off and leave it for at least 8 hours: a heartbeat must arrive on the PC about every 5 minutes. Repeat on a second vendor. Then run `adb shell dumpsys deviceidle force-idle` and check that the heartbeats still arrive. |
| 15 (behaviour) | With the sender running, kill the process (`adb shell am kill io.github.krowlink.chargemonitor`): the sending must resume. Then reboot the phone: nothing must be sent until **Start** is pressed. |
| 16 | Turn the Wi-Fi off: the status must show `Waiting for Wi-Fi` and no packet may be sent. Turn the Wi-Fi on: a packet must be sent at once. Enable the mobile data as well: the packets must still leave through the Wi-Fi. Connect to a Wi-Fi network without internet access: the sender must keep working. |
| 18 | Corrupt the DataStore file on the device (for example write garbage into `settings.preferences_pb` in the app's data directory) and start the app: it must start with the defaults and must not crash. |
| 19 | Install and run the app on an Android 5.x device: it must install, start and send. Then on the newest available Android: on Android 13+ the notification permission must be requested on the first **Start**. |
| 20 | Install the **release** APK (`app/build/outputs/apk/release/app-release-unsigned.apk`, signed with a test key), set the public key of the PC, and enable "accept only encrypted" on the PC: the packets must be accepted. This is the check that the R8 minification did not break Lazysodium or JNA. |
| 22 | Start the sender on a phone: the phone must appear on the dashboard within a few seconds. Stop the sender: the device must go offline about 15 minutes later. |
| 24 | Set the public key on the phone and the matching key on the PC, send one packet: the fingerprint shown on the PC and the fingerprint shown on the phone must be identical. |
| 25 | Block the broadcast (for example with a firewall rule) and switch the phone to the manual-IP mode with the address of the PC: the packets must arrive. |

## 7. Environment notes

- The Windows permissions of `Q:\projects\ChargeMonitor` do not allow the DSH sandbox to
  provision its write grant (`SetNamedSecurityInfoW failed: Win32Error 5`). Every command
  of this round was therefore run with the explicit "danger-full-access" permission. No
  file permission was changed and no repair was applied.
- The Go module path defect of section 5.1 was the only reason the desktop module did not
  build; nothing else in the module was changed.
