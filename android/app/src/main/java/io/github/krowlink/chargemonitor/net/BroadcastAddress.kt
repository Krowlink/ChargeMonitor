package io.github.krowlink.chargemonitor.net

/**
 * Computation of the subnet broadcast address (docs/protocol.md §1).
 *
 * The address is `ip | ~mask`, where the mask comes from the prefix length of the Wi-Fi network.
 * The function is pure and uses no Android framework class, so it can be unit tested on the JVM.
 */
object BroadcastAddress {

    /** Number of bytes of an IPv4 address. */
    const val IPV4_BYTES = 4

    /** The limited broadcast address `255.255.255.255`, used when the subnet address fails. */
    val GLOBAL_BROADCAST: ByteArray = byteArrayOf(-1, -1, -1, -1)

    /**
     * Returns the broadcast address of the subnet that [ipv4] belongs to, or `null` when the
     * prefix length leaves no usable broadcast address (31 and 32). The caller falls back to
     * [GLOBAL_BROADCAST] in that case.
     *
     * @param ipv4 the raw 4-byte IPv4 address of the device
     * @param prefixLength the prefix length of the network, 0..32
     */
    fun broadcastAddress(ipv4: ByteArray, prefixLength: Int): ByteArray? {
        require(ipv4.size == IPV4_BYTES) {
            "IPv4 address must be $IPV4_BYTES bytes long"
        }
        require(prefixLength in 0..32) {
            "Prefix length must be between 0 and 32"
        }
        if (prefixLength >= 31) {
            // A /31 or /32 network has no broadcast address.
            return null
        }
        val mask = maskOf(prefixLength)
        val result = ByteArray(IPV4_BYTES)
        for (index in 0 until IPV4_BYTES) {
            result[index] = (ipv4[index].toInt() or (mask[index].toInt() xor 0xFF)).toByte()
        }
        return result
    }

    /**
     * Returns the subnet broadcast address for an IPv4 literal, or `null` when the literal is not
     * a valid IPv4 address or the prefix length leaves no usable broadcast address.
     *
     * @param address the IPv4 literal, for example `192.168.1.42`
     * @param prefixLength the prefix length of the network, 0..32
     */
    fun broadcastAddress(address: String, prefixLength: Int): ByteArray? {
        val ipv4 = parseIpv4(address) ?: return null
        return broadcastAddress(ipv4, prefixLength)
    }

    /**
     * Parses an IPv4 literal into its 4 bytes, or returns `null` when the text is not a valid
     * IPv4 address. Parts with leading zeros are rejected, like in
     * [io.github.krowlink.chargemonitor.protocol.Validation].
     */
    fun parseIpv4(address: String): ByteArray? {
        val parts = address.split('.')
        if (parts.size != IPV4_BYTES) {
            return null
        }
        val bytes = ByteArray(IPV4_BYTES)
        for (index in 0 until IPV4_BYTES) {
            val part = parts[index]
            if (part.isEmpty() || part.length > 3 || !part.all { it in '0'..'9' }) {
                return null
            }
            if (part.length > 1 && part[0] == '0') {
                return null
            }
            val value = part.toInt()
            if (value > 255) {
                return null
            }
            bytes[index] = value.toByte()
        }
        return bytes
    }

    /** Returns the 4-byte netmask of a prefix length, for example `255.255.255.0` for 24. */
    fun maskOf(prefixLength: Int): ByteArray {
        require(prefixLength in 0..32) {
            "Prefix length must be between 0 and 32"
        }
        val mask = ByteArray(IPV4_BYTES)
        var remaining = prefixLength
        for (index in 0 until IPV4_BYTES) {
            val bits = if (remaining >= 8) 8 else if (remaining > 0) remaining else 0
            mask[index] = (0xFF shl (8 - bits)).toByte()
            remaining -= bits
        }
        return mask
    }
}
