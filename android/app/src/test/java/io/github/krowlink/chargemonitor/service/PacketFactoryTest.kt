package io.github.krowlink.chargemonitor.service

import io.github.krowlink.chargemonitor.battery.BatteryReading
import io.github.krowlink.chargemonitor.protocol.State
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * Tests of the shape of the packets of the sender (docs/protocol.md §3).
 *
 * The factory is pure, so the tests need no Android device.
 */
class PacketFactoryTest {

    /** The UID of the device used by the tests. */
    private val uid = "3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10"

    /** A factory with the UID and the name of the device. */
    private fun factory() = PacketFactory(uid = uid, name = "Pixel 7")

    /** A reading with the given level and state. */
    private fun reading(level: Int, state: State = State.DISCHARGING) =
        BatteryReading(level, state)

    @Test
    fun theFirstPacketHasTheSequenceNumberZero() {
        val packet = factory().next(reading(73))

        assertEquals(0, packet.seq)
    }

    @Test
    fun theSequenceNumberIncreasesByOnePerPacket() {
        val factory = factory()

        assertEquals(0, factory.next(reading(73)).seq)
        assertEquals(1, factory.next(reading(72)).seq)
        assertEquals(2, factory.next(reading(71)).seq)
    }

    @Test
    fun thePacketCarriesTheUidAndTheNameOfTheDevice() {
        val packet = factory().next(reading(73))

        assertEquals(uid, packet.uid)
        assertEquals("Pixel 7", packet.name)
    }

    @Test
    fun thePacketCarriesTheLevelAndTheStateOfTheReading() {
        val packet = factory().next(reading(73, State.CHARGING))

        assertEquals(73, packet.level)
        assertEquals(State.CHARGING, packet.state)
    }

    @Test
    fun theIntervalIsTheHeartbeatPeriod() {
        val packet = factory().next(reading(73))

        assertEquals(300, packet.interval)
        assertEquals(SenderService.HEARTBEAT_SECONDS, packet.interval)
    }

    @Test
    fun theSequenceNumberContinuesAfterARestart() {
        val factory = factory()
        factory.next(reading(73))
        factory.next(reading(72))

        val restarted = PacketFactory(uid = uid, name = "Pixel 7", firstSeq = factory.nextSeq)

        assertEquals(2, restarted.next(reading(71)).seq)
        assertEquals(3, restarted.next(reading(70)).seq)
    }
}
