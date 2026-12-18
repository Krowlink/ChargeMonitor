package io.github.krowlink.chargemonitor.net

import io.github.krowlink.chargemonitor.data.TargetMode

/**
 * The address and the port of one datagram (docs/protocol.md §1).
 *
 * The class is pure: it holds the raw bytes of the IPv4 address and the port, so that the
 * resolution of the target can be unit tested on the JVM without any Android class.
 *
 * @param address the raw 4-byte IPv4 address of the target.
 * @param port the UDP port of the target.
 */
class SendTarget(val address: ByteArray, val port: Int) {

    init {
        require(address.size == BroadcastAddress.IPV4_BYTES) {
            "An IPv4 address must be ${BroadcastAddress.IPV4_BYTES} bytes long"
        }
    }

    /** The address as text, for example `192.168.1.255`. */
    val addressText: String
        get() = address.joinToString(".") { (it.toInt() and 0xFF).toString() }

    /** True when the target is the limited broadcast address `255.255.255.255`. */
    val isGlobalBroadcast: Boolean
        get() = address.contentEquals(BroadcastAddress.GLOBAL_BROADCAST)

    /**
     * Returns the same target with another address and the same port.
     *
     * The method is used for the fallback to `255.255.255.255` (docs/protocol.md §1).
     */
    fun withAddress(newAddress: ByteArray): SendTarget = SendTarget(newAddress.copyOf(), port)

    override fun equals(other: Any?): Boolean {
        if (this === other) return true
        if (other !is SendTarget) return false
        return port == other.port && address.contentEquals(other.address)
    }

    override fun hashCode(): Int = 31 * address.contentHashCode() + port

    override fun toString(): String = "$addressText:$port"
}

/**
 * The resolution of the target of the packets (docs/protocol.md §1; docs/android.md §5 item 8;
 * docs/architecture.md D13).
 *
 * The resolution is pure: it depends only on the stored settings and on the current state of the
 * Wi-Fi network, so that it can be unit tested on the JVM.
 *
 * - **Auto:** the broadcast address of the subnet of the Wi-Fi network. When no broadcast address
 *   can be computed, the limited broadcast address `255.255.255.255` is used.
 * - **Manual:** the IPv4 literal that the user stored.
 */
object SendTargetResolver {

    /**
     * Resolves the target of the packets.
     *
     * @param mode the stored target mode.
     * @param manualIp the stored IPv4 literal of the manual mode.
     * @param port the stored UDP port.
     * @param wifiState the current state of the Wi-Fi network, or `null` when it is not known.
     * @return the target, or `null` when the manual address is not a valid IPv4 literal.
     */
    fun resolve(
        mode: TargetMode,
        manualIp: String,
        port: Int,
        wifiState: WifiState?
    ): SendTarget? = when (mode) {
        TargetMode.AUTO -> SendTarget(autoAddress(wifiState), port)
        TargetMode.MANUAL -> {
            val address = BroadcastAddress.parseIpv4(manualIp) ?: return null
            SendTarget(address, port)
        }
    }

    /**
     * Returns the broadcast address of the subnet of the Wi-Fi network.
     *
     * The limited broadcast address `255.255.255.255` is returned when there is no Wi-Fi network
     * or when the prefix length of the network leaves no usable broadcast address.
     *
     * @param wifiState the current state of the Wi-Fi network, or `null` when it is not known.
     */
    fun autoAddress(wifiState: WifiState?): ByteArray {
        val available = wifiState as? WifiState.Available
            ?: return BroadcastAddress.GLOBAL_BROADCAST.copyOf()
        val address = BroadcastAddress.broadcastAddress(available.ipv4, available.prefixLength)
            ?: return BroadcastAddress.GLOBAL_BROADCAST.copyOf()
        return address
    }
}
