package io.github.krowlink.chargemonitor.net

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Tests of the subnet broadcast address math (docs/protocol.md §1). */
class BroadcastAddressTest {

    private fun address(text: String): ByteArray {
        val bytes = BroadcastAddress.parseIpv4(text)
        requireNotNull(bytes) { "Not a valid IPv4 address: $text" }
        return bytes
    }

    @Test
    fun prefixZeroGivesTheGlobalBroadcast() {
        assertArrayEquals(
            byteArrayOf(-1, -1, -1, -1),
            BroadcastAddress.broadcastAddress(address("192.168.1.42"), 0),
        )
    }

    @Test
    fun prefixEightGivesTheBlockBroadcast() {
        // 192.168.1.42/8 -> the subnet is 192.0.0.0/8, the broadcast is 192.255.255.255.
        assertArrayEquals(
            byteArrayOf(192.toByte(), 255.toByte(), 255.toByte(), 255.toByte()),
            BroadcastAddress.broadcastAddress(address("192.168.1.42"), 8),
        )
    }

    @Test
    fun prefixSixteenGivesTheSubnetBroadcast() {
        assertArrayEquals(
            byteArrayOf(192.toByte(), 168.toByte(), 255.toByte(), 255.toByte()),
            BroadcastAddress.broadcastAddress(address("192.168.1.42"), 16),
        )
    }

    @Test
    fun prefixTwentyFourGivesTheHostBroadcast() {
        assertArrayEquals(
            byteArrayOf(192.toByte(), 168.toByte(), 1.toByte(), 255.toByte()),
            BroadcastAddress.broadcastAddress(address("192.168.1.42"), 24),
        )
    }

    @Test
    fun prefixTwentyFiveGivesTheHalfSubnetBroadcast() {
        assertArrayEquals(
            byteArrayOf(192.toByte(), 168.toByte(), 1.toByte(), 127.toByte()),
            BroadcastAddress.broadcastAddress(address("192.168.1.42"), 25),
        )
    }

    @Test
    fun prefixThirtyGivesTheSmallSubnetBroadcast() {
        // 192.168.1.42/30 -> the subnet is 192.168.1.40/30, the broadcast is 192.168.1.43.
        assertArrayEquals(
            byteArrayOf(192.toByte(), 168.toByte(), 1.toByte(), 43),
            BroadcastAddress.broadcastAddress(address("192.168.1.42"), 30),
        )
    }

    @Test
    fun prefixThirtyOneHasNoBroadcastAddress() {
        assertNull(BroadcastAddress.broadcastAddress(address("192.168.1.42"), 31))
    }

    @Test
    fun prefixThirtyTwoHasNoBroadcastAddress() {
        assertNull(BroadcastAddress.broadcastAddress(address("192.168.1.42"), 32))
    }

    @Test
    fun aNonAlignedAddressKeepsItsHostPart() {
        // 10.1.2.3/20 -> the subnet is 10.1.0.0/20, the broadcast is 10.1.15.255.
        assertArrayEquals(
            byteArrayOf(10, 1, 15, -1),
            BroadcastAddress.broadcastAddress(address("10.1.2.3"), 20),
        )
    }

    @Test
    fun aNonAlignedAddressWithAnOddPrefix() {
        // 172.16.5.9/23 -> the subnet is 172.16.4.0/23, the broadcast is 172.16.5.255.
        assertArrayEquals(
            byteArrayOf(172.toByte(), 16, 5, -1),
            BroadcastAddress.broadcastAddress(address("172.16.5.9"), 23),
        )
    }

    @Test
    fun anAddressAtTheEdgeOfTheSubnet() {
        // 192.168.0.1/24 and 192.168.0.255/24 give the same broadcast address.
        assertArrayEquals(
            byteArrayOf(192.toByte(), 168.toByte(), 0, -1),
            BroadcastAddress.broadcastAddress(address("192.168.0.1"), 24),
        )
        assertArrayEquals(
            byteArrayOf(192.toByte(), 168.toByte(), 0, -1),
            BroadcastAddress.broadcastAddress(address("192.168.0.255"), 24),
        )
    }

    @Test
    fun theGlobalBroadcastIsTheFallbackForAPrefixWithoutBroadcastAddress() {
        assertArrayEquals(
            byteArrayOf(-1, -1, -1, -1),
            BroadcastAddress.GLOBAL_BROADCAST,
        )
    }

    @Test
    fun theMaskOfAPrefixLength() {
        assertArrayEquals(byteArrayOf(0, 0, 0, 0), BroadcastAddress.maskOf(0))
        assertArrayEquals(byteArrayOf(-128, 0, 0, 0), BroadcastAddress.maskOf(1))
        assertArrayEquals(byteArrayOf(-1, -128, 0, 0), BroadcastAddress.maskOf(9))
        assertArrayEquals(byteArrayOf(-1, -1, -1, 0), BroadcastAddress.maskOf(24))
        assertArrayEquals(byteArrayOf(-1, -1, -1, -2), BroadcastAddress.maskOf(31))
        assertArrayEquals(byteArrayOf(-1, -1, -1, -1), BroadcastAddress.maskOf(32))
    }

    @Test
    fun theLiteralOverloadGivesTheSameResult() {
        assertArrayEquals(
            BroadcastAddress.broadcastAddress(address("192.168.1.42"), 24),
            BroadcastAddress.broadcastAddress("192.168.1.42", 24),
        )
    }

    @Test
    fun anInvalidLiteralGivesNoAddress() {
        assertNull(BroadcastAddress.broadcastAddress("192.168.1", 24))
        assertNull(BroadcastAddress.broadcastAddress("192.168.1.256", 24))
        assertNull(BroadcastAddress.broadcastAddress("192.168.01.1", 24))
        assertNull(BroadcastAddress.broadcastAddress("not-an-address", 24))
    }

    @Test
    fun anAddressWithTheWrongNumberOfBytesIsRejected() {
        var thrown = false
        try {
            BroadcastAddress.broadcastAddress(ByteArray(3), 24)
        } catch (e: IllegalArgumentException) {
            thrown = true
        }
        assertEquals(true, thrown)
    }

    @Test
    fun anImpossiblePrefixLengthIsRejected() {
        var thrown = false
        try {
            BroadcastAddress.broadcastAddress(address("192.168.1.42"), 33)
        } catch (e: IllegalArgumentException) {
            thrown = true
        }
        assertEquals(true, thrown)
    }
}
