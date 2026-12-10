package io.github.krowlink.chargemonitor.protocol

import org.junit.Assert.assertEquals
import org.junit.Test

/** Tests of the mapping from the Android battery status to the protocol state. */
class StateTest {

    @Test
    fun chargingStatusMapsToCharging() {
        assertEquals(State.CHARGING, State.fromBatteryStatus(State.BATTERY_STATUS_CHARGING))
    }

    @Test
    fun fullStatusMapsToFull() {
        assertEquals(State.FULL, State.fromBatteryStatus(State.BATTERY_STATUS_FULL))
    }

    @Test
    fun notChargingStatusMapsToNotCharging() {
        assertEquals(State.NOT_CHARGING, State.fromBatteryStatus(State.BATTERY_STATUS_NOT_CHARGING))
    }

    @Test
    fun dischargingStatusMapsToDischarging() {
        assertEquals(State.DISCHARGING, State.fromBatteryStatus(State.BATTERY_STATUS_DISCHARGING))
    }

    @Test
    fun unknownStatusMapsToDischarging() {
        assertEquals(State.DISCHARGING, State.fromBatteryStatus(State.BATTERY_STATUS_UNKNOWN))
    }

    @Test
    fun unrecognizedStatusMapsToDischarging() {
        assertEquals(State.DISCHARGING, State.fromBatteryStatus(0))
        assertEquals(State.DISCHARGING, State.fromBatteryStatus(99))
    }

    @Test
    fun wireNamesAreTheProtocolNames() {
        assertEquals("charging", State.CHARGING.wireName)
        assertEquals("full", State.FULL.wireName)
        assertEquals("not_charging", State.NOT_CHARGING.wireName)
        assertEquals("discharging", State.DISCHARGING.wireName)
    }

    @Test
    fun wireNamesAreUniqueAndRoundTrip() {
        assertEquals(State.values().size, State.values().map { it.wireName }.toSet().size)
        for (state in State.values()) {
            assertEquals(state, State.fromWireName(state.wireName))
        }
        assertEquals(null, State.fromWireName("unknown"))
    }
}
