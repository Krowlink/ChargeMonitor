package io.github.krowlink.chargemonitor.net

import android.net.Network
import android.os.Build
import android.util.Log
import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress

/**
 * The socket that writes the datagrams of the sender (docs/protocol.md §1;
 * docs/android.md §5 item 8).
 *
 * The interface hides the socket implementation, so that the sending logic can be unit tested
 * with a fake instead of a real socket.
 */
interface PacketSocket {

    /**
     * Sends one datagram.
     *
     * @param data the bytes of the datagram.
     * @param target the address and the port of the receiver.
     * @throws IOException when the datagram could not be handed over to the network.
     */
    fun send(data: ByteArray, target: SendTarget)

    /** Closes the socket. */
    fun close()
}

/**
 * The factory of the sockets of the sender.
 *
 * The factory takes the state of the Wi-Fi network, because the socket must be bound to that
 * network (docs/protocol.md §1; docs/android.md §5 item 7).
 */
interface PacketSocketFactory {

    /**
     * Creates a socket for the given state of the Wi-Fi network.
     *
     * @param state the state of the Wi-Fi network, or `null` when it is not known.
     * @throws IOException when the socket could not be bound to the network.
     */
    fun create(state: WifiState?): PacketSocket
}

/**
 * The factory of the real sockets (docs/android.md §5 item 8).
 */
class DatagramSocketFactory : PacketSocketFactory {

    override fun create(state: WifiState?): PacketSocket =
        DatagramPacketSocket((state as? WifiState.Available)?.network)
}

/**
 * The real socket of the sender: a `DatagramSocket` with `SO_BROADCAST`, bound to the Wi-Fi
 * network (docs/protocol.md §1; docs/android.md §5 items 7 and 8).
 *
 * The binding keeps the traffic away from the mobile data and from a VPN tunnel. The socket is
 * bound when it is created, so a new socket is needed when the network changes.
 *
 * @param network the Wi-Fi network to bind the socket to, or `null` when the network is not
 *   known: the socket is then bound to the default route.
 */
class DatagramPacketSocket(network: Network?) : PacketSocket {

    /** The socket that carries the datagrams. */
    private val socket = DatagramSocket()

    init {
        socket.broadcast = true
        if (network != null) {
            // The socket is bound to the Wi-Fi network, so that the traffic does not leave
            // through the mobile data or through a VPN tunnel. The socket is not bound to an
            // address, which is what `Network.bindSocket` needs.
            bindToNetwork(network, socket)
        }
    }

    override fun send(data: ByteArray, target: SendTarget) {
        // `getByAddress` never asks a name server: the address is already an IPv4 literal.
        val address = InetAddress.getByAddress(target.address)
        socket.send(DatagramPacket(data, data.size, address, target.port))
    }

    override fun close() {
        runCatching { socket.close() }
    }
}

/**
 * Binds the socket to the given network.
 *
 * `Network.bindSocket` was added in API level 22. On Android 5.0 (API level 21) the socket
 * cannot be bound to a network, so it stays on the default route; the sender then relies on
 * the Wi-Fi watcher, which does not send anything while there is no Wi-Fi network
 * (docs/android.md §5 item 7).
 *
 * The version of the platform is checked at runtime before the call. Lint cannot see through
 * [ApiLevels.canBindSocketToNetwork], so the warning is suppressed here; the guard is
 * covered by the tests of [ApiLevels].
 */
@Suppress("NewApi")
private fun bindToNetwork(network: Network, socket: DatagramSocket) {
    if (!ApiLevels.canBindSocketToNetwork(Build.VERSION.SDK_INT)) {
        Log.w(TAG, "The socket cannot be bound to the Wi-Fi network on this version")
        return
    }
    network.bindSocket(socket)
}

/** The tag of the log messages of the socket (docs/android.md §7). */
private const val TAG = "ChargeMonitor"
