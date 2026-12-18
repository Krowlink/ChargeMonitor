package io.github.krowlink.chargemonitor.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The tests of the scheduler of the heartbeat alarm (docs/android.md §5 item 6;
 * docs/architecture.md D14).
 *
 * The alarm itself is replaced by a fake, so that the tests need no Android device.
 */
class HeartbeatSchedulerTest {

    /** The alarm of the fake device. */
    private class FakeAlarmBackend : AlarmBackend {

        /** The times at which the alarm was scheduled. */
        val scheduledAt = mutableListOf<Long>()

        /** The number of the calls of [cancel]. */
        var cancelCount = 0
            private set

        override fun schedule(triggerAtMillis: Long) {
            scheduledAt.add(triggerAtMillis)
        }

        override fun cancel() {
            cancelCount++
        }
    }

    @Test
    fun `the first alarm fires about five minutes from now`() {
        val alarm = FakeAlarmBackend()
        val scheduler = HeartbeatScheduler(alarm, clock = { 1_000L })

        scheduler.scheduleNext()

        assertEquals(listOf(1_000L + 300_000L), alarm.scheduledAt)
        assertEquals(1_000L + 300_000L, scheduler.triggerAtMillis)
        assertTrue(scheduler.scheduled)
    }

    @Test
    fun `the interval is three hundred seconds`() {
        assertEquals(300_000L, HeartbeatScheduler.HEARTBEAT_INTERVAL_MILLIS)
    }

    @Test
    fun `the alarm is re-armed after every firing`() {
        val alarm = FakeAlarmBackend()
        var now = 1_000L
        val scheduler = HeartbeatScheduler(alarm, clock = { now })

        scheduler.scheduleNext()
        now += 300_000L
        scheduler.scheduleNext()
        now += 300_000L
        scheduler.scheduleNext()

        assertEquals(
            listOf(301_000L, 601_000L, 901_000L),
            alarm.scheduledAt
        )
    }

    @Test
    fun `the alarm is cancelled when the sender stops`() {
        val alarm = FakeAlarmBackend()
        val scheduler = HeartbeatScheduler(alarm, clock = { 0L })
        scheduler.scheduleNext()

        scheduler.cancel()

        assertEquals(1, alarm.cancelCount)
        assertFalse(scheduler.scheduled)
        assertNull(scheduler.triggerAtMillis)
    }

    @Test
    fun `the alarm uses the idle mode on Android 6 and newer`() {
        assertEquals(AlarmMethod.SetAllowWhileIdle, AlarmApi.methodFor(23))
        assertEquals(AlarmMethod.SetAllowWhileIdle, AlarmApi.methodFor(24))
        assertEquals(AlarmMethod.SetAllowWhileIdle, AlarmApi.methodFor(37))
    }

    @Test
    fun `the alarm is plain on Android 5`() {
        assertEquals(AlarmMethod.Set, AlarmApi.methodFor(21))
        assertEquals(AlarmMethod.Set, AlarmApi.methodFor(22))
    }

    @Test
    fun `the pending intent is immutable on Android 6 and newer`() {
        assertTrue(AlarmApi.pendingIntentFlags(23) and android.app.PendingIntent.FLAG_IMMUTABLE != 0)
        assertEquals(0, AlarmApi.pendingIntentFlags(21))
        assertEquals(0, AlarmApi.pendingIntentFlags(22))
    }
}
