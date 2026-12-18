# Manual test report

Template for the manual test of the v1 acceptance checklist (`roadmap.md` §3).

**How to use:** copy this file for every test round, fill in one row per checklist item, and commit the filled copy next to the template. Use `Pass`, `Fail` or `Skip` in the **Result** column and describe what was seen in **Notes**. Add a link to a screenshot, a log excerpt or a video in the **Notes** column when the result needs proof.

Round: _(leave empty)_ · Tester: _(leave empty)_ · Date of the round: _(leave empty)_

## Protocol and PC

| # | Checklist item | Result | Date | Device/OS | Notes |
|---|---|---|---|---|---|
| 1 | All vectors in `testdata/protocol/` pass on Go and on Android. | | | | |
| 2 | The 101st distinct device follows the eviction rule (`protocol.md` §5.1); counters increase correctly. | | | | |
| 3 | Oversized, malformed, unknown-`state` and wrong-key packets never crash the receiver. | | | | |
| 4 | "Accept only encrypted" rejects plaintext; with a wrong key `decrypt_failed` grows. | | | | |
| 5 | Changing the UDP port, HTTP port and access mode works live; invalid values keep the old settings. | | | | |
| 6 | POST requests from another machine or with a foreign `Host`/`Origin` are rejected; in `lan` mode other machines see a read-only dashboard. | | | | |
| 7 | The config survives a restart and the same key is used afterwards; a missing, corrupt, invalid or unknown-version config is handled as specified in `desktop.md` §3. | | | | |
| 8 | Windows 10 and Linux builds start, show the dashboard and handle Quit; the Windows build opens no console window. | | | | |

## Android

| # | Checklist item | Result | Date | Device/OS | Notes |
|---|---|---|---|---|---|
| 9 | Nothing is sent before Start; opening the app never starts sending. | | | | |
| 10 | Rotation (portrait ↔ landscape) neither crashes nor creates a second sender; both layouts scroll and show all controls. | | | | |
| 11 | Swiping the app away keeps the service running; Stop in the notification stops it. | | | | |
| 12 | A packet is sent on each level change and on plug/unplug (`state` changes), never more than one per second. | | | | |
| 13 | `state` values `charging`, `full`, `not_charging` and `discharging` are reported correctly (a full battery on a charger is `full`, not `charging`). | | | | |
| 14 | The heartbeat arrives about every 5 min with the screen off for at least 8 hours (test on at least two vendors if possible), also after `adb shell dumpsys deviceidle force-idle`. | | | | |
| 15 | After the OS kills the process while running, sending resumes (START_STICKY or watchdog); after a reboot nothing is sent until the user presses Start. | | | | |
| 16 | Wi-Fi off → `Waiting for Wi-Fi`; Wi-Fi on → immediate send; mobile data enabled at the same time does not carry packets; a Wi-Fi network without internet access still works. | | | | |
| 17 | Invalid name, IP, port and key are rejected at Save with inline errors; a stored invalid key prevents Start (no plaintext fallback). | | | | |
| 18 | A corrupted DataStore resets to defaults without crashing. | | | | |
| 19 | Works on Android 5.x and on the newest Android available for testing (notification permission flow on 13+). | | | | |
| 20 | Encrypted sending works from the **release** APK (built by `assembleRelease`, not only the debug build): with the public key set, packets are accepted by the PC with "accept only encrypted" on. This checks that code minification, if enabled, does not break Lazysodium or JNA. | | | | |
| 21 | No `Toast` is created from the service. | | | | |

## End to end

| # | Checklist item | Result | Date | Device/OS | Notes |
|---|---|---|---|---|---|
| 22 | A phone appears on the dashboard within a few seconds of Start and goes offline about 15 min after the service stops. | | | | |
| 23 | Two phones with the same name are distinguished by the UID suffix. | | | | |
| 24 | Encrypted mode works end to end; the fingerprints on both sides match. | | | | |
| 25 | Manual-IP mode works when broadcast is blocked. | | | | |

## Summary

| Result | Count |
|---|---|
| Pass | |
| Fail | |
| Skip | |

Failures and skipped items (item number, reason, follow-up):
