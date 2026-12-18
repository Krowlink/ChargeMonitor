package io.github.krowlink.chargemonitor.net

import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.TargetMode
import io.github.krowlink.chargemonitor.protocol.PacketFraming
import io.github.krowlink.chargemonitor.protocol.Sealer
import io.github.krowlink.chargemonitor.protocol.Validation
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import java.io.IOException

/**
 * The result of one send.
 */
sealed interface SendResult {

    /** The datagram was handed over to the socket. */
    data object Sent : SendResult

    /**
     * The datagram could not be sent.
     *
     * @param reason a short English reason, shown in the status line.
     */
    data class Failed(val reason: String) : SendResult
}

/**
 * The sender of the datagrams (docs/protocol.md §1, §2; docs/android.md §5 items 8 and 9;
 * docs/architecture.md D11 and D13).
 *
 * The sender frames the message (plaintext or sealed box), writes it into the socket and, in the
 * auto mode, falls back to `255.255.255.255` when the send to the subnet address fails with an
 * `IOException`. The fallback happens only for a local error: UDP has no delivery confirmation,
 * so a packet that the network silently drops is not noticed (docs/protocol.md §1).
 *
 * The send runs on a background dispatcher, never on the main thread. The errors never leave the
 * sender: they are returned as a [SendResult.Failed], so that the service does not crash and
 * retries at the next event.
 *
 * The class holds no Android class, except the network object of the socket implementation: the
 * socket itself comes from a [PacketSocketFactory], so that the tests can use a fake.
 */
class UdpSender(
    /** The factory of the sockets; a new socket is needed when the network changes. */
    private val socketFactory: PacketSocketFactory,

    /** The sealer that wraps the message into a sealed box when a public key is stored. */
    private val sealer: Sealer,

    /** The stored settings; they are read for every send. */
    private val settingsProvider: () -> Settings,

    /** The current state of the Wi-Fi network, or `null` when it is not known. */
    private val wifiStateProvider: () -> WifiState?,

    /** The dispatcher of the sending; it is never the main thread. */
    private val dispatcher: CoroutineDispatcher = Dispatchers.IO
) {

    /** The lock that keeps the sends apart, so that the socket is used by one send at a time. */
    private val mutex = Mutex()

    /** The socket that is used at the moment, or `null` when there is none. */
    private var socket: PacketSocket? = null

    /** The state of the Wi-Fi network the socket of the moment is bound to. */
    private var boundState: WifiState? = null

    /**
     * Sends one message.
     *
     * The message is the UTF-8 JSON of a packet. It is framed by [PacketFraming]: a stored valid
     * public key seals it into a sealed box, otherwise it goes out as plaintext.
     *
     * @param message the UTF-8 JSON of the packet.
     * @return [SendResult.Sent] when the datagram was handed over to the socket, otherwise the
     *   reason of the failure.
     */
    suspend fun send(message: ByteArray): SendResult = withContext(dispatcher) {
        mutex.withLock {
            try {
                sendNow(message)
            } catch (e: Exception) {
                // No error leaves the sender: the service keeps running and the next event or
                // heartbeat tries again.
                SendResult.Failed(REASON_SEND_FAILED)
            }
        }
    }

    /**
     * Closes the socket of the sender.
     *
     * The service calls it when it stops, so that the socket does not stay open (docs/android.md
     * §5 item 10).
     */
    fun close() {
        socket?.close()
        socket = null
        boundState = null
    }

    /**
     * The sending itself, without the dispatcher and without the lock.
     *
     * @param message the UTF-8 JSON of the packet.
     */
    private fun sendNow(message: ByteArray): SendResult {
        val settings = settingsProvider()
        val publicKey = when (val key = publicKeyOf(settings)) {
            is PublicKeyState.Plaintext -> null
            is PublicKeyState.Valid -> key.bytes
            is PublicKeyState.Invalid -> return SendResult.Failed(REASON_INVALID_PUBLIC_KEY)
        }
        val framed = try {
            PacketFraming.frame(message, publicKey, sealer)
        } catch (e: Exception) {
            return SendResult.Failed(REASON_SEALING_FAILED)
        }
        val state = wifiStateProvider()
        val target = SendTargetResolver.resolve(
            mode = settings.targetMode,
            manualIp = settings.manualIp,
            port = settings.udpPort,
            wifiState = state
        ) ?: return SendResult.Failed(REASON_INVALID_IP)
        val socket = try {
            socketFor(state)
        } catch (e: IOException) {
            return SendResult.Failed(REASON_SOCKET_FAILED)
        }
        try {
            socket.send(framed, target)
        } catch (e: IOException) {
            if (settings.targetMode == TargetMode.AUTO && !target.isGlobalBroadcast) {
                // The subnet address failed: the fallback to the limited broadcast address is
                // tried once. A failure of the fallback is reported as a failure.
                return try {
                    socket.send(framed, target.withAddress(BroadcastAddress.GLOBAL_BROADCAST))
                    SendResult.Sent
                } catch (retry: IOException) {
                    SendResult.Failed(REASON_SEND_FAILED)
                }
            }
            return SendResult.Failed(REASON_SEND_FAILED)
        }
        return SendResult.Sent
    }

    /**
     * Returns the socket for the given state of the Wi-Fi network.
     *
     * The socket is bound to the Wi-Fi network, so a new one is needed when the network changes
     * (docs/android.md §5 item 7). The whole state is compared, so that a new network and a
     * changed address configuration both lead to a new socket: the bound socket would not work
     * any more.
     *
     * @param state the current state of the Wi-Fi network.
     */
    private fun socketFor(state: WifiState?): PacketSocket {
        val current = socket
        if (current != null && boundState == state) {
            return current
        }
        current?.close()
        // The old socket is closed and must not be used again, not even when the creation of the
        // new one fails.
        socket = null
        boundState = null
        val created = socketFactory.create(state)
        socket = created
        boundState = state
        return created
    }

    /**
     * Returns the state of the stored public key.
     *
     * An invalid key is never ignored: the sender refuses to send instead of falling back to
     * plaintext (docs/architecture.md D20). The key is checked before the service starts, so
     * this case does not happen in the running service.
     */
    private fun publicKeyOf(settings: Settings): PublicKeyState {
        val text = settings.publicKey.trim { it.isWhitespace() }
        if (text.isEmpty()) {
            return PublicKeyState.Plaintext
        }
        val bytes = Validation.decodePublicKey(text)
            ?: return PublicKeyState.Invalid
        if (bytes.size != Validation.PUBLIC_KEY_BYTES) {
            return PublicKeyState.Invalid
        }
        return PublicKeyState.Valid(bytes)
    }

    companion object {

        /** The reason of an invalid stored public key. */
        const val REASON_INVALID_PUBLIC_KEY = "Invalid public key"

        /** The reason of a sealing that failed. */
        const val REASON_SEALING_FAILED = "Encryption failed"

        /** The reason of an invalid manual address. */
        const val REASON_INVALID_IP = "Invalid IP address"

        /** The reason of a socket that could not be created. */
        const val REASON_SOCKET_FAILED = "Socket failed"

        /** The reason of a datagram that could not be sent. */
        const val REASON_SEND_FAILED = "Send failed"
    }
}

/**
 * The state of the stored public key, as the sender sees it.
 */
sealed interface PublicKeyState {

    /** No key is stored: the datagram goes out as plaintext. */
    data object Plaintext : PublicKeyState

    /**
     * A usable key is stored: the message is sealed with it.
     *
     * @param bytes the raw 32-byte public key.
     */
    data class Valid(val bytes: ByteArray) : PublicKeyState {

        override fun equals(other: Any?): Boolean {
            if (this === other) return true
            if (other !is Valid) return false
            return bytes.contentEquals(other.bytes)
        }

        override fun hashCode(): Int = bytes.contentHashCode()
    }

    /** A key is stored, but it is not a valid base64 32 byte key. */
    data object Invalid : PublicKeyState
}
