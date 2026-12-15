package io.github.krowlink.chargemonitor.data

/**
 * How the sender finds the PC receiver (docs/android.md §3, §6).
 *
 * [AUTO] broadcasts to the local subnet, [MANUAL] sends to a fixed IPv4 address.
 */
enum class TargetMode {

    /** Broadcast to the local subnet (default). */
    AUTO,

    /** Send to the manually entered IPv4 address. */
    MANUAL;

    companion object {

        /**
         * Parses a stored value; an unknown value falls back to [AUTO], the documented default.
         */
        fun fromWireName(value: String?): TargetMode =
            values().firstOrNull { it.name == value } ?: AUTO
    }
}
