package io.github.krowlink.chargemonitor.service

import io.github.krowlink.chargemonitor.protocol.State
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Tests of the stub controller (docs/android.md §3.1).
 *
 * The stub stands in for the foreground service until the service is implemented.
 */
class StubSenderControllerTest {

    @Test
    fun startMakesTheSenderRun() {
        val holder = SenderStatusHolder()
        val controller = StubSenderController(holder)

        controller.start()

        assertEquals(SenderStatus.Running(null, null, null), holder.status.value)
        assertTrue(holder.serviceAlive.value)
    }

    @Test
    fun stopStopsTheSender() {
        val holder = SenderStatusHolder()
        val controller = StubSenderController(holder)
        controller.start()

        controller.stop()

        assertEquals(SenderStatus.Stopped, holder.status.value)
        assertFalse(holder.serviceAlive.value)
    }

    @Test
    fun theStubReportsTheSimulatedValues() {
        val holder = SenderStatusHolder()
        val controller = StubSenderController(
            holder = holder,
            simulatedLevel = 73,
            simulatedState = State.CHARGING,
            simulatedLastSentTimeMillis = 1_000L
        )

        controller.start()

        assertEquals(
            SenderStatus.Running(1_000L, 73, State.CHARGING),
            holder.status.value
        )
    }
}
