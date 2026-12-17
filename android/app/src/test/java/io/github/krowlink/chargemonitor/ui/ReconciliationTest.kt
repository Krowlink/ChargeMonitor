package io.github.krowlink.chargemonitor.ui

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Tests of the reconciliation of the stored `running` flag (docs/android.md §5 item 3).
 *
 * The rule is pure, so the tests need no Android device.
 */
class ReconciliationTest {

    @Test
    fun aFlagOfALiveServiceIsKept() {
        assertFalse(
            "the sender runs: the flag must stay",
            Reconciliation.needsFlagClear(storedRunning = true, serviceAlive = true)
        )
    }

    @Test
    fun aFlagWithoutAServiceIsCleared() {
        assertTrue(
            "the service is not alive: the flag must be cleared",
            Reconciliation.needsFlagClear(storedRunning = true, serviceAlive = false)
        )
    }

    @Test
    fun aClearedFlagIsNotTouched() {
        assertFalse(
            "the sender was stopped already",
            Reconciliation.needsFlagClear(storedRunning = false, serviceAlive = false)
        )
    }

    @Test
    fun aStoppedSenderWithALiveServiceKeepsTheFlag() {
        assertFalse(
            "the service is alive: the flag must stay",
            Reconciliation.needsFlagClear(storedRunning = false, serviceAlive = true)
        )
    }
}
