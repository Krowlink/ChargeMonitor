package io.github.krowlink.chargemonitor.service

import io.github.krowlink.chargemonitor.battery.BatteryReading

/**
 * What the sender has to do after a battery event (docs/protocol.md §4; docs/android.md §5).
 *
 * The decisions are separate from the sending itself, so that the decision logic can be unit
 * tested without an Android device.
 */
sealed interface SendAction {

    /** The packet must be sent now. */
    data object SendNow : SendAction

    /**
     * The packet must be sent at the given time.
     *
     * The time is an absolute time in milliseconds since the epoch, as returned by the clock of
     * the system.
     */
    data class SendAt(val timeMillis: Long) : SendAction

    /** Nothing has to be sent: the values are the same as the ones that were sent already. */
    data object Nothing : SendAction
}

/**
 * The decision logic of the sender (docs/protocol.md §4; docs/architecture.md D1 and D7).
 *
 * The decider is pure: it has no Android dependency and gets the current time from an
 * injectable clock, so that the tests can control it.
 *
 * The rules (docs/protocol.md §4):
 * - the first packet goes out at once, when the service starts;
 * - a packet is sent when the level or the state differs from the values of the last sent
 *   packet;
 * - two change-triggered sends are at least [MIN_SEND_GAP_MS] apart, and the latest state
 *   wins: a change that arrives inside the gap delays the send instead of adding a packet;
 * - a heartbeat always sends;
 * - a forced send (the network came back) always sends.
 */
class SendDecider(
    /** The clock of the decider; the tests replace it with a clock they control. */
    private val clock: () -> Long = { System.currentTimeMillis() }
) {

    /** The values of the last sent packet, or `null` when nothing was sent yet. */
    var lastSent: BatteryReading? = null
        private set

    /** The time of the last sent packet, or `null` when nothing was sent yet. */
    var lastSentTimeMillis: Long? = null
        private set

    /** The latest reading that was seen, or `null` when no reading was seen yet. */
    var latest: BatteryReading? = null
        private set

    /**
     * The reading that waits for its turn to be sent, or `null` when there is none.
     *
     * A waiting send holds the latest values only: when the gap has elapsed, the newest state
     * is the one that is sent.
     */
    var pending: BatteryReading? = null
        private set

    /**
     * Handles a new reading of the battery.
     *
     * @param reading the new reading.
     * @return the action that the sender has to take.
     */
    fun onReading(reading: BatteryReading): SendAction {
        latest = reading
        val sent = lastSent
        if (sent != null && sent.level == reading.level && sent.state == reading.state) {
            // The values are the same as the ones that were sent already: nothing has to be
            // sent. A waiting send is dropped, because the receiver knows this state already.
            pending = null
            return SendAction.Nothing
        }
        pending = reading
        val lastSentAt = lastSentTimeMillis
        if (lastSentAt == null) {
            // Nothing was sent yet: the first packet goes out at once.
            return SendAction.SendNow
        }
        val earliest = lastSentAt + MIN_SEND_GAP_MS
        return if (clock() >= earliest) SendAction.SendNow else SendAction.SendAt(earliest)
    }

    /**
     * Handles the heartbeat.
     *
     * A heartbeat always sends, no matter how recent the last packet was: the heartbeat keeps
     * the device alive on the receiver.
     */
    fun onHeartbeat(): SendAction = SendAction.SendNow

    /**
     * Records that a packet was sent.
     *
     * @param reading the values that were sent.
     * @param timeMillis the time of the send; the clock of the decider is used by default.
     */
    fun onSent(reading: BatteryReading, timeMillis: Long = clock()) {
        lastSent = reading
        lastSentTimeMillis = timeMillis
        if (pending == reading) {
            pending = null
        }
    }

    /**
     * Records that a packet with the latest known values was sent.
     *
     * Nothing happens when no reading was seen yet, because there is nothing to send.
     */
    fun onSent() {
        val reading = pending ?: latest ?: return
        onSent(reading)
    }

    /**
     * Handles the moment when the network became available again.
     *
     * The packet is sent at once: the receiver must learn that the device is back as soon as
     * possible. The send is not delayed by the minimum gap.
     *
     * @return the action that the sender has to take.
     */
    fun forceSend(): SendAction {
        pending = latest
        return SendAction.SendNow
    }

    companion object {

        /**
         * The minimum time between two change-triggered sends (docs/architecture.md §4).
         *
         * The rapid battery events are coalesced: the latest state wins.
         */
        const val MIN_SEND_GAP_MS = 1000L
    }
}
