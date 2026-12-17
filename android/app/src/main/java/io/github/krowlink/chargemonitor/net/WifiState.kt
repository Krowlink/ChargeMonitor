package io.github.krowlink.chargemonitor.net

import android.net.Network

/**
 * The state of the Wi-Fi network of the device (docs/android.md §5 item 7; docs/protocol.md §1).
 *
 * The state itself has no Android behaviour: only the type of the network object is the Android
 * one, because the socket must be bound to it (`Network.bindSocket`). The mapping of the
 * addresses of a network to a state is pure and lives in [WifiStateMapper], so that it can be
 * unit tested on the JVM.
 */
sealed interface WifiState {

    /** There is no usable Wi-Fi network: nothing can be sent. */
    data object Unavailable : WifiState

    /**
     * A Wi-Fi network is available.
     *
     * @param network the Android network object. It is `null` only in the states that the pure
     *   mapping produces for the unit tests: a real network always comes with its object, so
     *   that the socket can be bound to it.
     * @param ipv4 the raw 4-byte IPv4 address of the device in the network.
     * @param prefixLength the prefix length of the network, 0..32.
     */
    data class Available(
        val network: Network?,
        val ipv4: ByteArray,
        val prefixLength: Int
    ) : WifiState {

        override fun equals(other: Any?): Boolean {
            if (this === other) return true
            if (other !is Available) return false
            return network == other.network &&
                ipv4.contentEquals(other.ipv4) &&
                prefixLength == other.prefixLength
        }

        override fun hashCode(): Int {
            var result = network?.hashCode() ?: 0
            result = 31 * result + ipv4.contentHashCode()
            result = 31 * result + prefixLength
            return result
        }

        override fun toString(): String =
            "Available(network=$network, ipv4=${ipv4.joinToString(".")}, prefixLength=$prefixLength)"
    }
}

/**
 * The family of an address of a network.
 */
enum class AddressFamily {

    /** IPv4. */
    IPV4,

    /** IPv6. */
    IPV6
}

/**
 * An address of a network with its prefix length.
 *
 * The class is the pure input of [WifiStateMapper]: it holds no Android class, so that the
 * mapping can be unit tested on the JVM.
 *
 * @param family the family of the address.
 * @param address the raw bytes of the address: 4 bytes for IPv4, 16 bytes for IPv6.
 * @param prefixLength the prefix length of the network, 0..32.
 */
data class AddressPrefix(
    val family: AddressFamily,
    val address: ByteArray,
    val prefixLength: Int
) {

    override fun equals(other: Any?): Boolean {
        if (this === other) return true
        if (other !is AddressPrefix) return false
        return family == other.family &&
            address.contentEquals(other.address) &&
            prefixLength == other.prefixLength
    }

    override fun hashCode(): Int {
        var result = family.hashCode()
        result = 31 * result + address.contentHashCode()
        result = 31 * result + prefixLength
        return result
    }

    override fun toString(): String =
        "AddressPrefix(family=$family, address=${address.joinToString(".")}, prefixLength=$prefixLength)"
}

/**
 * The pure mapping of the addresses of a network to a [WifiState]
 * (docs/android.md §5 item 7; docs/protocol.md §1).
 *
 * The first IPv4 address of the network is used; the IPv6 addresses are ignored, because the
 * protocol is IPv4 only. A network without an IPv4 address is not usable for the sender.
 */
object WifiStateMapper {

    /** The number of bytes of an IPv4 address. */
    const val IPV4_BYTES = 4

    /**
     * Maps the addresses of a network to a state.
     *
     * @param addresses the addresses of the network, in the order of the platform.
     * @param network the Android network object; it is `null` in the unit tests, where no
     *   Android object exists.
     * @return [WifiState.Available] with the first IPv4 address, or [WifiState.Unavailable]
     *   when the network has no IPv4 address.
     */
    fun map(addresses: List<AddressPrefix>, network: Network? = null): WifiState {
        val ipv4 = addresses.firstOrNull {
            it.family == AddressFamily.IPV4 && it.address.size == IPV4_BYTES
        } ?: return WifiState.Unavailable
        return WifiState.Available(network, ipv4.address, ipv4.prefixLength)
    }
}

/**
 * Returns true when the new state of the Wi-Fi network differs from the previous one in a way
 * that matters for the sender (docs/protocol.md §4; docs/android.md §5 item 7).
 *
 * A new network and a changed address configuration both count as a change: the receiver must
 * learn that the device is back, and the broadcast address of the subnet may have changed.
 *
 * @param previous the state before the change, or `null` when there was none yet.
 * @param current the current state.
 */
fun wifiStateChanged(previous: WifiState?, current: WifiState): Boolean {
    if (previous == null) return true
    if (current !is WifiState.Available) return previous is WifiState.Available
    if (previous !is WifiState.Available) return true
    return previous.network != current.network ||
        !previous.ipv4.contentEquals(current.ipv4) ||
        previous.prefixLength != current.prefixLength
}
