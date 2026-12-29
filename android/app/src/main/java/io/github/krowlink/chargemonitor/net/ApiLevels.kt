package io.github.krowlink.chargemonitor.net

/**
 * The API levels that decide which calls of the platform the sender may use.
 *
 * The application supports Android 5.0 (API level 21), so every call that was added later
 * must be guarded. The decisions are kept here as pure functions of the API level, so that
 * they can be tested on the JVM without an Android device.
 */
object ApiLevels {

    /** The API level of Android 5.0, the oldest version that is supported. */
    const val MIN_SUPPORTED = 21

    /** The API level of Android 5.1, the first version with `Network.bindSocket`. */
    const val BIND_SOCKET = 22

    /** The API level of Android 9, the first version with `NetworkRequest.hasCapability`. */
    const val REQUEST_CAPABILITIES = 28

    /**
     * Reports whether a socket may be bound to a network.
     *
     * `Network.bindSocket` was added in API level 22. On Android 5.0 the socket stays on the
     * default route; the sender sends nothing while there is no Wi-Fi network, because the
     * Wi-Fi watcher reports it (docs/android.md §5 item 7).
     */
    fun canBindSocketToNetwork(sdkInt: Int): Boolean = sdkInt >= BIND_SOCKET

    /**
     * Reports whether the capabilities of a network request may be read.
     *
     * `NetworkRequest.hasCapability` was added in API level 28. On the older versions the
     * capability list of the request is not readable, so the check is skipped there: the
     * capabilities were removed from the builder anyway, and the builder itself reports a
     * removal that it cannot do.
     */
    fun canReadRequestCapabilities(sdkInt: Int): Boolean = sdkInt >= REQUEST_CAPABILITIES
}
