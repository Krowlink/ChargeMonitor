package io.github.krowlink.chargemonitor.service

import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * The tests of the decision of the watchdog (docs/android.md §5 item 3;
 * docs/architecture.md D2).
 */
class WatchdogTest {

    @Test
    fun `nothing happens when the sender was stopped`() {
        assertEquals(
            Watchdog.Action.None,
            Watchdog.decide(running = false, serviceAlive = false)
        )
        assertEquals(
            Watchdog.Action.None,
            Watchdog.decide(running = false, serviceAlive = true)
        )
    }

    @Test
    fun `the heartbeat is forwarded when the service is alive`() {
        assertEquals(
            Watchdog.Action.ForwardHeartbeat,
            Watchdog.decide(running = true, serviceAlive = true)
        )
    }

    @Test
    fun `the service is started again when it is not alive`() {
        assertEquals(
            Watchdog.Action.RestartService,
            Watchdog.decide(running = true, serviceAlive = false)
        )
    }
}
