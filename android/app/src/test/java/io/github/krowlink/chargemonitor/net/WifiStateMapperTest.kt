package io.github.krowlink.chargemonitor.net

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The tests of the pure mapping of the addresses of a network to a state
 * (docs/android.md §5 item 7; docs/protocol.md §1).
 *
 * The mapping uses no Android class, so the tests run on the JVM.
 */
class WifiStateMapperTest {

    /** Returns the bytes of an IPv4 literal, for example `192.168.1.42`. */
    private fun ipv4(text: String): ByteArray =
        text.split('.').map { it.toInt().toByte() }.toByteArray()

    /** Returns 16 bytes of an IPv6 address. */
    private fun ipv6(): ByteArray = ByteArray(16) { it.toByte() }

    @Test
    fun `a network with an IPv4 address is available`() {
        val addresses = listOf(
            AddressPrefix(AddressFamily.IPV4, ipv4("192.168.1.42"), 24)
        )

        val state = WifiStateMapper.map(addresses)

        assertTrue(state is WifiState.Available)
        val available = state as WifiState.Available
        assertEquals(ipv4("192.168.1.42").toList(), available.ipv4.toList())
        assertEquals(24, available.prefixLength)
    }

    @Test
    fun `a network without an IPv4 address is unavailable`() {
        val addresses = listOf(
            AddressPrefix(AddressFamily.IPV6, ipv6(), 64)
        )

        val state = WifiStateMapper.map(addresses)

        assertEquals(WifiState.Unavailable, state)
    }

    @Test
    fun `a network without any address is unavailable`() {
        assertEquals(WifiState.Unavailable, WifiStateMapper.map(emptyList()))
    }

    @Test
    fun `the IPv6 addresses are ignored`() {
        val addresses = listOf(
            AddressPrefix(AddressFamily.IPV6, ipv6(), 64),
            AddressPrefix(AddressFamily.IPV4, ipv4("10.0.0.7"), 8)
        )

        val state = WifiStateMapper.map(addresses)

        assertTrue(state is WifiState.Available)
        val available = state as WifiState.Available
        assertEquals(ipv4("10.0.0.7").toList(), available.ipv4.toList())
        assertEquals(8, available.prefixLength)
    }

    @Test
    fun `the first IPv4 address of several addresses is used`() {
        val addresses = listOf(
            AddressPrefix(AddressFamily.IPV6, ipv6(), 64),
            AddressPrefix(AddressFamily.IPV4, ipv4("192.168.0.10"), 24),
            AddressPrefix(AddressFamily.IPV4, ipv4("192.168.0.11"), 24),
            AddressPrefix(AddressFamily.IPV6, ipv6(), 64)
        )

        val state = WifiStateMapper.map(addresses)

        assertTrue(state is WifiState.Available)
        val available = state as WifiState.Available
        assertEquals(ipv4("192.168.0.10").toList(), available.ipv4.toList())
        assertEquals(24, available.prefixLength)
    }

    @Test
    fun `an IPv4 address with a wrong size is not used`() {
        val addresses = listOf(
            AddressPrefix(AddressFamily.IPV4, ByteArray(16), 64)
        )

        assertEquals(WifiState.Unavailable, WifiStateMapper.map(addresses))
    }

    @Test
    fun `a change of the address is a change of the state`() {
        val first = WifiStateMapper.map(
            listOf(AddressPrefix(AddressFamily.IPV4, ipv4("192.168.1.42"), 24))
        )
        val second = WifiStateMapper.map(
            listOf(AddressPrefix(AddressFamily.IPV4, ipv4("192.168.1.43"), 24))
        )

        assertTrue(wifiStateChanged(first, second))
    }

    @Test
    fun `the same state is no change`() {
        val first = WifiStateMapper.map(
            listOf(AddressPrefix(AddressFamily.IPV4, ipv4("192.168.1.42"), 24))
        )
        val second = WifiStateMapper.map(
            listOf(AddressPrefix(AddressFamily.IPV4, ipv4("192.168.1.42"), 24))
        )

        assertEquals(first, second)
        assertTrue(!wifiStateChanged(first, second))
    }

    @Test
    fun `the first state is a change`() {
        val state = WifiStateMapper.map(
            listOf(AddressPrefix(AddressFamily.IPV4, ipv4("192.168.1.42"), 24))
        )

        assertTrue(wifiStateChanged(null, state))
    }

    @Test
    fun `the loss of the network is a change`() {
        val available = WifiStateMapper.map(
            listOf(AddressPrefix(AddressFamily.IPV4, ipv4("192.168.1.42"), 24))
        )

        assertTrue(wifiStateChanged(available, WifiState.Unavailable))
        assertTrue(wifiStateChanged(WifiState.Unavailable, available))
        assertTrue(!wifiStateChanged(WifiState.Unavailable, WifiState.Unavailable))
    }
}
