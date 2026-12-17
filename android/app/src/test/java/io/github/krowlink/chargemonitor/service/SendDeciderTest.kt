package io.github.krowlink.chargemonitor.service

import io.github.krowlink.chargemonitor.battery.BatteryReading
import io.github.krowlink.chargemonitor.protocol.State
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/**
 * Tests of the decision logic of the sender (docs/protocol.md §4; docs/android.md §5 item 5;
 * docs/architecture.md D1 and §4).
 *
 * The decider is pure and takes its time from an injectable clock, so the tests need no Android
 * device.
 */
class SendDeciderTest {

    /** The current time of the clock of the decider. */
    private var now = 1_000_000L

    /** A decider that uses the clock of the test. */
    private fun decider() = SendDecider { now }

    /** A reading with the given level and state. */
    private fun reading(level: Int, state: State = State.DISCHARGING) =
        BatteryReading(level, state)

    @Test
    fun theFirstReadingIsSentAtOnce() {
        val decider = decider()

        assertEquals(SendAction.SendNow, decider.onReading(reading(50)))
    }

    @Test
    fun anUnchangedReadingSendsNothing() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)
        decider.onSent(value)

        assertEquals(SendAction.Nothing, decider.onReading(reading(50)))
    }

    @Test
    fun anUnchangedReadingSendsNothingEvenWithAnotherStateValue() {
        val decider = decider()
        val value = reading(50, State.CHARGING)
        decider.onReading(value)
        decider.onSent(value)

        assertEquals(SendAction.Nothing, decider.onReading(reading(50, State.CHARGING)))
    }

    @Test
    fun aChangedLevelIsSent() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)
        decider.onSent(value)
        now += SendDecider.MIN_SEND_GAP_MS

        assertEquals(SendAction.SendNow, decider.onReading(reading(51)))
    }

    @Test
    fun aChangedStateIsSent() {
        val decider = decider()
        val value = reading(50, State.DISCHARGING)
        decider.onReading(value)
        decider.onSent(value)
        now += SendDecider.MIN_SEND_GAP_MS

        assertEquals(SendAction.SendNow, decider.onReading(reading(50, State.CHARGING)))
    }

    @Test
    fun aChangedStateAloneIsSentWhenTheLevelIsTheSame() {
        val decider = decider()
        val value = reading(50, State.DISCHARGING)
        decider.onReading(value)
        decider.onSent(value)
        now += SendDecider.MIN_SEND_GAP_MS

        assertEquals(SendAction.SendNow, decider.onReading(reading(50, State.FULL)))
    }

    @Test
    fun aChangeInsideTheGapIsDelayed() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)
        decider.onSent(value)
        now += 100

        assertEquals(
            SendAction.SendAt(value.let { 1_000_000L } + SendDecider.MIN_SEND_GAP_MS),
            decider.onReading(reading(51))
        )
    }

    @Test
    fun aChangeExactlyAtTheEndOfTheGapIsSentAtOnce() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)
        decider.onSent(value)
        now += SendDecider.MIN_SEND_GAP_MS

        assertEquals(SendAction.SendNow, decider.onReading(reading(51)))
    }

    @Test
    fun rapidChangesAreCoalescedAndTheLatestStateWins() {
        val decider = decider()
        val first = reading(50)
        decider.onReading(first)
        decider.onSent(first)

        // Three changes inside the gap: only one packet is sent, with the last values.
        now += 100
        assertEquals(SendAction.SendAt(1_000_000L + SendDecider.MIN_SEND_GAP_MS), decider.onReading(reading(51)))
        now += 100
        assertEquals(SendAction.SendAt(1_000_000L + SendDecider.MIN_SEND_GAP_MS), decider.onReading(reading(52)))
        now += 100
        assertEquals(SendAction.SendAt(1_000_000L + SendDecider.MIN_SEND_GAP_MS), decider.onReading(reading(53, State.CHARGING)))

        assertEquals(reading(53, State.CHARGING), decider.pending)
    }

    @Test
    fun aChangeBackToTheSentValuesSendsNothingAndDropsTheWaitingSend() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)
        decider.onSent(value)

        now += 100
        assertEquals(SendAction.SendAt(1_000_000L + SendDecider.MIN_SEND_GAP_MS), decider.onReading(reading(51)))
        assertEquals(SendAction.Nothing, decider.onReading(reading(50)))
        assertNull(decider.pending)
    }

    @Test
    fun aHeartbeatAlwaysSends() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)
        decider.onSent(value)

        assertEquals(SendAction.SendNow, decider.onHeartbeat())
    }

    @Test
    fun aHeartbeatSendsEvenWhenNothingChangedAtAll() {
        val decider = decider()

        assertEquals(SendAction.SendNow, decider.onHeartbeat())
    }

    @Test
    fun aHeartbeatSendsEvenRightAfterAnotherSend() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)
        decider.onSent(value)

        assertEquals(SendAction.SendNow, decider.onHeartbeat())
        assertEquals(SendAction.SendNow, decider.onHeartbeat())
    }

    @Test
    fun aForcedSendAlwaysSends() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)
        decider.onSent(value)
        now += 100

        assertEquals(SendAction.SendNow, decider.forceSend())
    }

    @Test
    fun aForcedSendSendsTheLatestValues() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)
        decider.onSent(value)
        now += 100
        decider.onReading(reading(51))

        assertEquals(SendAction.SendNow, decider.forceSend())
        assertEquals(reading(51), decider.pending)
    }

    @Test
    fun aForcedSendIsNotDelayedByTheGap() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)
        decider.onSent(value)
        now += 100

        // The forced send goes out at once, not at the end of the gap.
        assertEquals(SendAction.SendNow, decider.forceSend())
    }

    @Test
    fun theSentValuesAndTimeAreRecorded() {
        val decider = decider()
        val value = reading(50)
        decider.onReading(value)

        decider.onSent(value)

        assertEquals(value, decider.lastSent)
        assertEquals(1_000_000L, decider.lastSentTimeMillis)
    }

    @Test
    fun nothingIsRecordedBeforeTheFirstSend() {
        val decider = decider()

        assertNull(decider.lastSent)
        assertNull(decider.lastSentTimeMillis)
    }

    @Test
    fun theLatestReadingIsRemembered() {
        val decider = decider()

        decider.onReading(reading(50))

        assertEquals(reading(50), decider.latest)
    }

    @Test
    fun aSentWithoutAReadingDoesNothing() {
        val decider = decider()

        decider.onSent()

        assertNull(decider.lastSent)
        assertNull(decider.lastSentTimeMillis)
    }
}
