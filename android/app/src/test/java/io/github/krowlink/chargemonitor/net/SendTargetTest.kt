package io.github.krowlink.chargemonitor.net

import io.github.krowlink.chargemonitor.data.TargetMode
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Tests of the resolution of the target of the packets (docs/protocol.md §1;
 * docs/android.md §5 item 8; docs/architecture.md D13).
 *
 * The resolution is pure, so the tests need no Android device.
 */
class SendTargetTest {

    /** The Wi-Fi state of a device with the given address and prefix length. */
    private fun available(ipv4: String, prefixLength: Int): WifiState.Available {
        val address = BroadcastAddress.parseIpv4(ipv4)
        requireNotNull(address) { "Not a valid IPv4 address: $ipv4" }
        return WifiState.Available(network = null, ipv4 = address, prefixLength = prefixLength)
    }

    @Test
    fun theAutoModeUsesTheBroadcastAddressOfTheSubnet() {
        val target = SendTargetResolver.resolve(
            mode = TargetMode.AUTO,
            manualIp = "",
            port = 8888,
            wifiState = available("192.168.1.42", 24),
        )

        requireNotNull(target)
        assertEquals("192.168.1.255", target.addressText)
        assertEquals(8888, target.port)
    }

    @Test
    fun theAutoModeUsesTheGlobalBroadcastWithoutWifi() {
        val target = SendTargetResolver.resolve(
            mode = TargetMode.AUTO,
            manualIp = "",
            port = 8888,
            wifiState = WifiState.Unavailable,
        )

        requireNotNull(target)
        assertEquals("255.255.255.255", target.addressText)
        assertTrue(target.isGlobalBroadcast)
    }

    @Test
    fun theAutoModeUsesTheGlobalBroadcastWhenThePrefixHasNoBroadcastAddress() {
        val target = SendTargetResolver.resolve(
            mode = TargetMode.AUTO,
            manualIp = "",
            port = 8888,
            wifiState = available("192.168.1.42", 32),
        )

        requireNotNull(target)
        assertEquals("255.255.255.255", target.addressText)
    }

    @Test
    fun theAutoModeUsesTheGlobalBroadcastWhenTheWifiStateIsUnknown() {
        val target = SendTargetResolver.resolve(
            mode = TargetMode.AUTO,
            manualIp = "",
            port = 9000,
            wifiState = null,
        )

        requireNotNull(target)
        assertEquals("255.255.255.255", target.addressText)
        assertEquals(9000, target.port)
    }

    @Test
    fun theManualModeUsesTheStoredAddress() {
        val target = SendTargetResolver.resolve(
            mode = TargetMode.MANUAL,
            manualIp = "192.168.1.42",
            port = 9999,
            wifiState = available("10.0.0.5", 24),
        )

        requireNotNull(target)
        assertEquals("192.168.1.42", target.addressText)
        assertEquals(9999, target.port)
    }

    @Test
    fun theManualModeNeedsAValidAddress() {
        val target = SendTargetResolver.resolve(
            mode = TargetMode.MANUAL,
            manualIp = "not-an-ip",
            port = 8888,
            wifiState = available("192.168.1.42", 24),
        )

        assertNull(target)
    }

    @Test
    fun theManualModeWorksWithoutWifi() {
        val target = SendTargetResolver.resolve(
            mode = TargetMode.MANUAL,
            manualIp = "192.168.1.42",
            port = 8888,
            wifiState = null,
        )

        requireNotNull(target)
        assertEquals("192.168.1.42", target.addressText)
    }

    @Test
    fun thePortComesFromTheSettings() {
        val target = SendTargetResolver.resolve(
            mode = TargetMode.AUTO,
            manualIp = "",
            port = 1024,
            wifiState = available("192.168.1.42", 24),
        )

        requireNotNull(target)
        assertEquals(1024, target.port)
    }

    @Test
    fun theGlobalBroadcastIsNotShared() {
        val first = SendTargetResolver.autoAddress(null)
        val second = SendTargetResolver.autoAddress(null)

        assertArrayEquals(first, second)
        first[0] = 0
        assertEquals(-1, BroadcastAddress.GLOBAL_BROADCAST[0].toInt())
    }

    @Test
    fun theTargetWithAnotherAddressKeepsThePort() {
        val target = SendTarget("192.168.1.255".let {
            requireNotNull(BroadcastAddress.parseIpv4(it))
        }, 8888)

        val fallback = target.withAddress(BroadcastAddress.GLOBAL_BROADCAST)

        assertEquals(8888, fallback.port)
        assertEquals("255.255.255.255", fallback.addressText)
    }
}
