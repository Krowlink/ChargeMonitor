package io.github.krowlink.chargemonitor.service

import io.github.krowlink.chargemonitor.protocol.State
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Tests of the status holder (docs/android.md §3.1).
 */
class SenderStatusHolderTest {

    @Test
    fun aFreshHolderIsStopped() = runTest {
        val holder = SenderStatusHolder()

        assertEquals(SenderStatus.Stopped, holder.status.value)
        assertFalse(holder.serviceAlive.value)
    }

    @Test
    fun theStatusIsPublished() = runTest {
        val holder = SenderStatusHolder()

        holder.setRunning(1_000L, 73, State.CHARGING)

        assertEquals(SenderStatus.Running(1_000L, 73, State.CHARGING), holder.status.first())
    }

    @Test
    fun theServiceAliveFlagIsPublished() = runTest {
        val holder = SenderStatusHolder()

        holder.setServiceAlive(true)

        assertTrue(holder.serviceAlive.value)
    }

    @Test
    fun everyStatusHasItsOwnSetter() = runTest {
        val holder = SenderStatusHolder()

        holder.setRunning(1_000L, 73, State.CHARGING)
        assertEquals(SenderStatus.Running(1_000L, 73, State.CHARGING), holder.status.value)

        holder.setWaitingForWifi()
        assertEquals(SenderStatus.WaitingForWifi, holder.status.value)

        holder.setError("bad settings")
        assertEquals(SenderStatus.Error("bad settings"), holder.status.value)

        holder.setStopped()
        assertEquals(SenderStatus.Stopped, holder.status.value)
    }

    @Test
    fun runningAndWaitingForWifiMeanThatTheSenderRuns() {
        assertTrue(SenderStatus.Running(1_000L, 73, State.CHARGING).isRunning)
        assertTrue(SenderStatus.WaitingForWifi.isRunning)
        assertFalse(SenderStatus.Stopped.isRunning)
        assertFalse(SenderStatus.Error("bad settings").isRunning)
    }

    @Test
    fun resetReturnsTheHolderToTheFreshState() {
        val holder = SenderStatusHolder()
        holder.setRunning(1_000L, 73, State.CHARGING)
        holder.setServiceAlive(true)

        holder.reset()

        assertEquals(SenderStatus.Stopped, holder.status.value)
        assertFalse(holder.serviceAlive.value)
    }
}
