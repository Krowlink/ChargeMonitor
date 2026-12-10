package io.github.krowlink.chargemonitor.protocol

/**
 * Charging state of the device, as sent in the `state` field of a protocol v1 packet
 * (docs/protocol.md §3.1).
 *
 * The state is never derived from the battery level: it is mapped from the Android battery
 * status reported by `android.os.BatteryManager`.
 */
enum class State(val wireName: String) {
    CHARGING("charging"),
    FULL("full"),
    NOT_CHARGING("not_charging"),
    DISCHARGING("discharging");

    companion object {
        // Values of android.os.BatteryManager.BATTERY_STATUS_* copied into plain constants so
        // that the mapping stays a pure function that can be unit tested on the JVM without the
        // Android framework. Do not use android.os.BatteryManager here.
        const val BATTERY_STATUS_UNKNOWN = 1
        const val BATTERY_STATUS_CHARGING = 2
        const val BATTERY_STATUS_DISCHARGING = 3
        const val BATTERY_STATUS_NOT_CHARGING = 4
        const val BATTERY_STATUS_FULL = 5

        /**
         * Maps an Android battery status to a protocol state (docs/protocol.md §3.1).
         *
         * `BATTERY_STATUS_UNKNOWN` and any other unrecognized value are treated as
         * `discharging`.
         */
        fun fromBatteryStatus(status: Int): State = when (status) {
            BATTERY_STATUS_CHARGING -> CHARGING
            BATTERY_STATUS_FULL -> FULL
            BATTERY_STATUS_NOT_CHARGING -> NOT_CHARGING
            BATTERY_STATUS_DISCHARGING -> DISCHARGING
            BATTERY_STATUS_UNKNOWN -> DISCHARGING
            else -> DISCHARGING
        }

        /** Returns the state with the given wire name, or `null` when the name is unknown. */
        fun fromWireName(wireName: String): State? = entries.firstOrNull { it.wireName == wireName }
    }
}
