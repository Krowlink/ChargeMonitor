# Roadmap

## 1. v1 milestones

| ID | Milestone | Result |
|---|---|---|
| M0 | Repository scaffold | Layout from `architecture.md` §5, CI skeleton, empty Go module that builds, existing Android project builds |
| M1 | Protocol and test vectors | `testdata/protocol/*` (without the sealed box vector), Go parser/validator, tests green |
| M2 | Crypto and config (PC) | Key pair generation, sealed box open, fingerprint, config file with all unreadable-file cases; shared vector test passes |
| M3 | Registry and receiver (PC) | UDP listener, rate limiter, counters, registry rules, integration test |
| M4 | Web dashboard (PC) | API, security checks, embedded UI, settings and key panels |
| M5 | Tray and packaging (PC) | Tray icon, flags, Windows GUI build, Linux build, Makefile |
| M6 | Android foundation | Dependencies, DataStore with failure handling, packet/validation, sealed box + shared vector test |
| M7 | Android UI | Compose screen, portrait and landscape layouts, validation, ViewModel, status line |
| M8 | Android service | Foreground service, battery events, heartbeat alarm and watchdog, Wi-Fi handling, broadcast/manual sending, notification permission flow |
| M9 | Integration and release | End-to-end test with a real phone, README polish, release workflow, acceptance checklist |

PC (M1–M5) and Android (M6–M8) are independent after M2 and share only `protocol.md` and the test vectors.

## 2. After v1 (candidates, in rough priority order)

1. Android **Receiver** tab (same features as the PC: start/stop, optional encryption, add/remove devices); see `android.md` §10.
2. Desktop notifications on the PC (low battery, device lost).
3. QR code for the public key (shown on the dashboard, scanned by the app).
4. Optional autostart (PC and Android).
5. Sender authentication (shared-secret HMAC) and replay protection.
6. mDNS discovery as an alternative to broadcast ([`grandcat/zeroconf`](https://github.com/grandcat/zeroconf), Android [NsdManager](https://developer.android.com/develop/connectivity/wifi/use-nsd)).
7. History and graphs; optional JSON export for external tools such as [Grafana](https://grafana.com) with the [Infinity data source](https://github.com/grafana/grafana-infinity-datasource).
8. Windows/Linux agents so laptops can report their own battery.

## 3. Acceptance checklist (v1)

**Protocol and PC**
- [ ] All vectors in `testdata/protocol/` pass on Go and on Android.
- [ ] The 101st distinct device follows the eviction rule (`protocol.md` §5.1); counters increase correctly.
- [ ] Oversized, malformed, unknown-`state` and wrong-key packets never crash the receiver.
- [ ] "Accept only encrypted" rejects plaintext; with a wrong key `decrypt_failed` grows.
- [ ] Changing the UDP port, HTTP port and access mode works live; invalid values keep the old settings.
- [ ] POST requests from another machine or with a foreign `Host`/`Origin` are rejected; in `lan` mode other machines see a read-only dashboard.
- [ ] The config survives a restart and the same key is used afterwards; a missing, corrupt, invalid or unknown-version config is handled as specified in `desktop.md` §3.
- [ ] Windows 10 and Linux builds start, show the dashboard and handle Quit; the Windows build opens no console window.

**Android**
- [ ] Nothing is sent before Start; opening the app never starts sending.
- [ ] Rotation (portrait ↔ landscape) neither crashes nor creates a second sender; both layouts scroll and show all controls.
- [ ] Swiping the app away keeps the service running; Stop in the notification stops it.
- [ ] A packet is sent on each level change and on plug/unplug (`state` changes), never more than one per second.
- [ ] `state` values `charging`, `full`, `not_charging` and `discharging` are reported correctly (a full battery on a charger is `full`, not `charging`).
- [ ] The heartbeat arrives about every 5 min with the screen off for at least 8 hours (test on at least two vendors if possible), also after `adb shell dumpsys deviceidle force-idle`.
- [ ] After the OS kills the process while running, sending resumes (START_STICKY or watchdog); after a reboot nothing is sent until the user presses Start.
- [ ] Wi-Fi off → `Waiting for Wi-Fi`; Wi-Fi on → immediate send; mobile data enabled at the same time does not carry packets; a Wi-Fi network without internet access still works.
- [ ] Invalid name, IP, port and key are rejected at Save with inline errors; a stored invalid key prevents Start (no plaintext fallback).
- [ ] A corrupted DataStore resets to defaults without crashing.
- [ ] Works on Android 5.x and on the newest Android available for testing (notification permission flow on 13+).
- [ ] Encrypted sending works from the **release** APK (built by `assembleRelease`, not only the debug build): with the public key set, packets are accepted by the PC with "accept only encrypted" on. This checks that code minification, if enabled, does not break Lazysodium or JNA.
- [ ] No `Toast` is created from the service.

**End to end**
- [ ] A phone appears on the dashboard within a few seconds of Start and goes offline about 15 min after the service stops.
- [ ] Two phones with the same name are distinguished by the UID suffix.
- [ ] Encrypted mode works end to end; the fingerprints on both sides match.
- [ ] Manual-IP mode works when broadcast is blocked.
