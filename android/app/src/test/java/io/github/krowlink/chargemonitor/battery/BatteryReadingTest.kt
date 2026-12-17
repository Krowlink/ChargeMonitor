package io.github.krowlink.chargemonitor.battery

import io.github.krowlink.chargemonitor.protocol.State
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/**
 * Tests of the reading of the battery (docs/android.md §5 item 5; docs/protocol.md §3.1).
 *
 * The computation of the level is pure, so the tests need no Android device.
 */
class BatteryReadingTest {

    @Test
    fun theLevelIsTheRawLevelInPercent() {
        val reading = BatteryReading.of(rawLevel = 73, scale = 100, status = State.BATTERY_STATUS_CHARGING)

        assertEquals(BatteryReading(73, State.CHARGING), reading)
    }

    @Test
    fun theLevelIsRoundedDown() {
        val reading = BatteryReading.of(rawLevel = 7, scale = 10, status = State.BATTERY_STATUS_DISCHARGING)

        assertEquals(70, reading?.level)
    }

    @Test
    fun theLevelNeverGoesAboveTheScale() {
        val reading = BatteryReading.of(rawLevel = 100, scale = 100, status = State.BATTERY_STATUS_FULL)

        assertEquals(100, reading?.level)
    }

    @Test
    fun theStateComesFromTheBatteryStatus() {
        assertEquals(
            State.CHARGING,
            BatteryReading.of(50, 100, State.BATTERY_STATUS_CHARGING)?.state
        )
        assertEquals(
            State.FULL,
            BatteryReading.of(50, 100, State.BATTERY_STATUS_FULL)?.state
        )
        assertEquals(
            State.NOT_CHARGING,
            BatteryReading.of(50, 100, State.BATTERY_STATUS_NOT_CHARGING)?.state
        )
        assertEquals(
            State.DISCHARGING,
            BatteryReading.of(50, 100, State.BATTERY_STATUS_DISCHARGING)?.state
        )
        assertEquals(
            State.DISCHARGING,
            BatteryReading.of(50, 100, State.BATTERY_STATUS_UNKNOWN)?.state
        )
    }

    @Test
    fun anInvalidLevelIsIgnored() {
        assertNull(BatteryReading.of(rawLevel = -1, scale = 100, status = State.BATTERY_STATUS_CHARGING))
    }

    @Test
    fun anInvalidScaleIsIgnored() {
        assertNull(BatteryReading.of(rawLevel = 50, scale = 0, status = State.BATTERY_STATUS_CHARGING))
        assertNull(BatteryReading.of(rawLevel = 50, scale = -1, status = State.BATTERY_STATUS_CHARGING))
    }

    @Test
    fun aLevelBiggerThanTheScaleIsIgnored() {
        assertNull(BatteryReading.of(rawLevel = 150, scale = 100, status = State.BATTERY_STATUS_CHARGING))
    }
}
