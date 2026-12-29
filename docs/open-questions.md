# Open questions

Unresolved points that need a decision or a manual test. The verification round of
2026-12-20 is described in `verification-report.md`.

## Q1. The `go test` cleanup flake on Windows

**Observed:** `go test ./...` fails roughly once in 30 runs of
`desktop/cmd/chargemonitor` on Windows with

```
TempDir RemoveAll cleanup: unlinkat ...: The directory is not empty.
```

**Analysis:** the atomic configuration write (`config.Save`, `desktop/internal/config/config.go:329-362`)
renames a temporary file over `config.json`. On Windows, `MoveFileEx` with
`MOVEFILE_REPLACE_EXISTING` can leave the replaced file in the "delete pending" state for a
short time. During that window the directory still has an entry that `ReadDir` does not
list, and `os.RemoveAll` fails with `ERROR_DIR_NOT_EMPTY`. The Go test framework retries
only `ERROR_ACCESS_DENIED` and `ERROR_SHARING_VIOLATION`
(`$GOROOT/src/testing/testing_windows.go:19-34`), so it does not retry this code. A second
removal a moment later always succeeds.

The same sequence was reproduced in a standalone Go program outside this repository with
no project code: 2 failures in 20 000 iterations.

**Decision taken:** no code change. The atomic write is required by `desktop.md` §3 (a crash
must never truncate the key), and the failure is in the test framework's cleanup, not in
the program.

**Open point:** on a Windows build server this will produce an occasional red build. The
options are to accept it, to move the configuration path of the affected tests out of
`t.TempDir()`, or to retry the cleanup in the tests. The choice needs a decision from the
maintainer.

## Q2. The release build keeps Lazysodium and JNA explicitly — the manual check is still missing

**Observed:** the release build is minified by R8 (the `optimization` block of
`android/app/build.gradle.kts`). The project has explicit keep rules in
`android/app/src/main/keepRules/rules.keep`:

```
-keep class com.sun.jna.** { *; }
-keep interface com.sun.jna.** { *; }
-keep class com.goterl.lazysodium.** { *; }
-keep interface com.goterl.lazysodium.** { *; }
-keepclassmembers class * implements com.sun.jna.Library { *; }
-keepclassmembers class * implements com.sun.jna.Callback { *; }
-keepclassmembers class * implements com.sun.jna.Structure { *; }
```

They are applied: the merged R8 configuration
(`android/app/build/outputs/mapping/release/configuration.txt`) contains them, and the
classes `com.sun.jna.**` and `com.goterl.lazysodium.**` appear in the release dex with
their original names (138 and 115 class-name occurrences). Neither the `com.goterl` nor the
`net.java.dev.jna` artifact ships consumer rules of its own, so the project rules are the
only reason those names survive — they must not be removed.

**Open point:** checklist item 20 ("encrypted sending works from the release APK") still
needs a manual test on a real phone. The keep rules make it very likely to work, but the
check was **not** performed, so it is not marked as passed. If the manual test fails, the
next candidate is the `libsodium.so` native library of the four ABIs, which is present in
the APK for `arm64-v8a`, `armeabi-v7a`, `armeabi`, `x86` and `x86_64`.

## Q3. The Android 5.x path of the socket binding

**Observed:** `Network.bindSocket` needs API level 22, so on Android 5.0 the socket of the
sender cannot be bound to the Wi-Fi network and stays on the default route
(`android/app/src/main/java/io/github/krowlink/chargemonitor/net/PacketSocket.kt`).

**Decision taken:** the most conservative option was used — the sender keeps working
without the binding and relies on the Wi-Fi watcher, which sends nothing while there is no
Wi-Fi network. The limitation is logged as a warning.

**Open point:** on Android 5.0 a mobile data connection could carry a packet if the Wi-Fi
watcher reports a network that is no longer there. Checklist item 16 ("mobile data enabled
at the same time does not carry packets") must therefore be checked explicitly on an
Android 5.x device. If the behaviour is wrong there, the alternative is to raise `minSdk`
to 22 or to use `ConnectivityManager.setProcessDefaultNetwork` (API 21) for the socket.

## Q4. The corrupted-DataStore path has no automated test

**Observed:** the corruption handler of the DataStore is
`ReplaceFileCorruptionHandler { emptyPreferences() }`
(`android/app/src/main/java/io/github/krowlink/chargemonitor/data/SettingsRepository.kt:185-188`).
The unit tests use a fake store, so the real corruption path is not executed by a test.

**Open point:** checklist item 18 ("a corrupted DataStore resets to defaults without
crashing") is verified by code inspection only. A manual test on a device is listed in
`verification-report.md` section 6. If a device test is not planned, the item could be
covered by an instrumented test that writes a corrupted file into the app's data
directory.

## Q5. The minification of the release build and the startup of the app

**Observed:** the release APK is minified by R8 and the app classes are renamed (the
mapping file contains no `io.github.krowlink` entry, because the classes are renamed to
short names). The manifest, the DataStore and the alarm intents are not affected, but the
release APK has not been started yet.

**Open point:** checklist item 20 needs the release APK to be installed and started. The
manual test in `verification-report.md` section 6 covers it.
