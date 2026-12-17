package io.github.krowlink.chargemonitor.battery

import io.github.krowlink.chargemonitor.protocol.State

/**
 * One reading of the battery of the device (docs/android.md §5 item 5; docs/protocol.md §3).
 *
 * @param level the battery level in percent, 0..100.
 * @param state the charging state, mapped from the Android battery status
 *   (docs/protocol.md §3.1). The state is never derived from the level.
 */
data class BatteryReading(
    val level: Int,
    val state: State
) {

    companion object {

        /**
         * Builds a reading from the raw values of the battery broadcast.
         *
         * The level is `EXTRA_LEVEL * 100 / EXTRA_SCALE` (docs/android.md §5 item 5). Values
         * that cannot be used are ignored: a negative level, a scale that is not positive or a
         * level that is bigger than the scale describe no battery at all, so no reading is
         * produced for them.
         *
         * The function is pure, so that it can be unit tested on the JVM without the Android
         * framework.
         *
         * @param rawLevel the value of `BatteryManager.EXTRA_LEVEL`.
         * @param scale the value of `BatteryManager.EXTRA_SCALE`.
         * @param status the value of `BatteryManager.EXTRA_STATUS`.
         * @return the reading, or `null` when the values are invalid.
         */
        fun of(rawLevel: Int, scale: Int, status: Int): BatteryReading? {
            if (rawLevel < 0 || scale <= 0 || rawLevel > scale) {
                return null
            }
            return BatteryReading(
                level = rawLevel * 100 / scale,
                state = State.fromBatteryStatus(status)
            )
        }
    }
}
