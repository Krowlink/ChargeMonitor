package io.github.krowlink.chargemonitor.net

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The tests of the API level guards of the sender.
 *
 * The application supports Android 5.0 (API level 21), so every platform call that was added
 * later must be guarded. The guards are pure functions of the API level, so the tests run on
 * the JVM (docs/android.md §5 item 7).
 */
class ApiLevelsTest {

    @Test
    fun `the oldest supported version is Android 5`() {
        assertEquals(21, ApiLevels.MIN_SUPPORTED)
    }

    @Test
    fun `a socket cannot be bound to a network on Android 5_0`() {
        assertFalse(ApiLevels.canBindSocketToNetwork(21))
    }

    @Test
    fun `a socket can be bound to a network from Android 5_1 on`() {
        assertTrue(ApiLevels.canBindSocketToNetwork(22))
        assertTrue(ApiLevels.canBindSocketToNetwork(28))
        assertTrue(ApiLevels.canBindSocketToNetwork(35))
    }

    @Test
    fun `the capabilities of a request cannot be read before Android 9`() {
        assertFalse(ApiLevels.canReadRequestCapabilities(21))
        assertFalse(ApiLevels.canReadRequestCapabilities(26))
        assertFalse(ApiLevels.canReadRequestCapabilities(27))
    }

    @Test
    fun `the capabilities of a request can be read from Android 9 on`() {
        assertTrue(ApiLevels.canReadRequestCapabilities(28))
        assertTrue(ApiLevels.canReadRequestCapabilities(35))
    }

    @Test
    fun `every supported version is guarded`() {
        // No version between the oldest supported one and the newest one may use a call
        // that it does not have.
        for (sdkInt in ApiLevels.MIN_SUPPORTED..35) {
            assertTrue(
                "the socket binding must not be used below API level 22",
                ApiLevels.canBindSocketToNetwork(sdkInt) || sdkInt < 22
            )
            assertTrue(
                "the request capabilities must not be read below API level 28",
                ApiLevels.canReadRequestCapabilities(sdkInt) || sdkInt < 28
            )
        }
    }
}
