# Open questions

Notes about decisions that are not covered by the documentation, and about work that still needs a
device, an emulator or another environment.

## P18 — Android sealed box and broadcast address

- **The instrumented test needs a device or an emulator.** The unit test `SealedBoxTest` proves
  the cross-platform compatibility of the sealed box with the JVM variant of Lazysodium
  (`lazysodium-java`), which loads the bundled `libsodium.dll` on the host. The Android
  implementation (`lazysodium-android`, `LazySodiumAndroid`) loads `libsodium.so` from the APK and
  cannot run on the JVM, so it is exercised only by
  `android/app/src/androidTest/java/io/github/krowlink/chargemonitor/protocol/SealedBoxInstrumentedTest.kt`.
  That test has **not** been executed in this environment: no emulator or device was available.
  It must be run with `./gradlew connectedDebugAndroidTest` on a device or an emulator before the
  release, to confirm that the Android implementation produces a sealed box that the vector's
  private key opens.
- **`/31` and `/32` prefixes have no broadcast address.** `docs/protocol.md` §1 defines the auto
  target as `ip | ~mask` and the fallback as `255.255.255.255` when the subnet address throws an
  `IOException`. For a prefix length of 31 or 32 there is no usable broadcast address at all, so
  `BroadcastAddress.broadcastAddress` returns `null` and the caller must use the global broadcast
  address directly. This is the most conservative reading; the alternative (computing
  `ip | ~mask` anyway, which yields the address itself for a /32) was not chosen.
- **The `Sealer` interface is not wired into the app yet.** `LazysodiumSealer` takes a `LazySodium`
  instance from the caller: the app will pass a `LazySodiumAndroid`, the unit tests a
  `LazySodiumJava`. The service and the sender that use it are part of a later task.
