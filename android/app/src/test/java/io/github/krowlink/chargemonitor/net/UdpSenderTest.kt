package io.github.krowlink.chargemonitor.net

import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.TargetMode
import io.github.krowlink.chargemonitor.protocol.PacketFraming
import io.github.krowlink.chargemonitor.protocol.Sealer
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import kotlin.io.encoding.Base64

/**
 * Tests of the sender of the datagrams (docs/protocol.md §1, §2; docs/android.md §5 items 8
 * and 9; docs/architecture.md D11 and D13).
 *
 * The tests use a fake socket, so that the sending logic can be checked without a network.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class UdpSenderTest {

    /** A valid public key: the base64 of 32 bytes. */
    private val validKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

    /** The message that the tests send. */
    private val message = """{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10"}"""
        .toByteArray(Charsets.UTF_8)

    /** One attempt to send a datagram. */
    private class Attempt(val data: ByteArray, val target: SendTarget)

    /**
     * The fake socket: it records the attempts and can fail on demand.
     *
     * @param failures the number of the first attempts that fail with an `IOException`.
     */
    private class FakeSocket(private val failures: Int = 0) : PacketSocket {

        /** The attempts that the socket received. */
        val attempts = mutableListOf<Attempt>()

        /** True when the socket was closed. */
        var closed = false
            private set

        override fun send(data: ByteArray, target: SendTarget) {
            attempts.add(Attempt(data.copyOf(), target))
            if (attempts.size <= failures) {
                throw IOException("The send failed")
            }
        }

        override fun close() {
            closed = true
        }
    }

    /** The factory of the fake socket: it always returns the same socket. */
    private class FakeSocketFactory(private val socket: PacketSocket) : PacketSocketFactory {

        /** The number of the created sockets. */
        var created = 0
            private set

        override fun create(state: WifiState?): PacketSocket {
            created++
            return socket
        }
    }

    /**
     * The fake sealer: it marks the message, so that the tests can see that the sealing happened.
     */
    private class FakeSealer : Sealer {

        /** The number of the sealed messages. */
        var calls = 0
            private set

        /** The keys that the sealer received. */
        val keys = mutableListOf<ByteArray>()

        override fun seal(publicKey: ByteArray, message: ByteArray): ByteArray {
            calls++
            keys.add(publicKey.copyOf())
            return byteArrayOf(0x42) + message
        }
    }

    /** The stored settings with the given changes. */
    private fun settings(
        targetMode: TargetMode = TargetMode.AUTO,
        manualIp: String = "",
        udpPort: Int = 8888,
        publicKey: String = ""
    ) = Settings(
        uid = "3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10",
        name = "Pixel 7",
        targetMode = targetMode,
        manualIp = manualIp,
        udpPort = udpPort,
        publicKey = publicKey,
        running = true
    )

    /** The Wi-Fi state of a device with the given address and prefix length. */
    private fun available(ipv4: String, prefixLength: Int): WifiState.Available {
        val address = BroadcastAddress.parseIpv4(ipv4)
        requireNotNull(address) { "Not a valid IPv4 address: $ipv4" }
        return WifiState.Available(network = null, ipv4 = address, prefixLength = prefixLength)
    }

    /** A sender with the given fake socket and settings. */
    private fun TestScope.sender(
        socket: PacketSocket,
        stored: Settings,
        wifiState: WifiState?,
        sealer: Sealer = FakeSealer(),
        dispatcher: CoroutineDispatcher = StandardTestDispatcher(testScheduler)
    ): UdpSender = UdpSender(
        socketFactory = FakeSocketFactory(socket),
        sealer = sealer,
        settingsProvider = { stored },
        wifiStateProvider = { wifiState },
        dispatcher = dispatcher,
    )

    @Test
    fun theAutoModeSendsToTheBroadcastAddressOfTheSubnet() = runTest {
        val socket = FakeSocket()
        val sender = sender(socket, settings(), available("192.168.1.42", 24))

        val result = sender.send(message)

        assertEquals(SendResult.Sent, result)
        assertEquals(1, socket.attempts.size)
        assertEquals("192.168.1.255", socket.attempts[0].target.addressText)
        assertEquals(8888, socket.attempts[0].target.port)
    }

    @Test
    fun theManualModeSendsToTheStoredAddress() = runTest {
        val socket = FakeSocket()
        val sender = sender(
            socket,
            settings(targetMode = TargetMode.MANUAL, manualIp = "192.168.1.42", udpPort = 9999),
            available("10.0.0.5", 24),
        )

        val result = sender.send(message)

        assertEquals(SendResult.Sent, result)
        assertEquals(1, socket.attempts.size)
        assertEquals("192.168.1.42", socket.attempts[0].target.addressText)
        assertEquals(9999, socket.attempts[0].target.port)
    }

    @Test
    fun theAutoModeFallsBackToTheGlobalBroadcastAfterAFailure() = runTest {
        val socket = FakeSocket(failures = 1)
        val sender = sender(socket, settings(), available("192.168.1.42", 24))

        val result = sender.send(message)

        assertEquals(SendResult.Sent, result)
        assertEquals(2, socket.attempts.size)
        assertEquals("192.168.1.255", socket.attempts[0].target.addressText)
        assertEquals("255.255.255.255", socket.attempts[1].target.addressText)
    }

    @Test
    fun theFallbackIsTriedOnlyOnce() = runTest {
        val socket = FakeSocket(failures = 2)
        val sender = sender(socket, settings(), available("192.168.1.42", 24))

        val result = sender.send(message)

        assertTrue(result is SendResult.Failed)
        // The subnet address and the global broadcast address, and nothing more.
        assertEquals(2, socket.attempts.size)
    }

    @Test
    fun theManualModeDoesNotFallBack() = runTest {
        val socket = FakeSocket(failures = 1)
        val sender = sender(
            socket,
            settings(targetMode = TargetMode.MANUAL, manualIp = "192.168.1.42"),
            available("192.168.1.42", 24),
        )

        val result = sender.send(message)

        assertTrue(result is SendResult.Failed)
        assertEquals(1, socket.attempts.size)
    }

    @Test
    fun theSendErrorDoesNotLeaveTheSender() = runTest {
        val socket = FakeSocket(failures = 5)
        val sender = sender(socket, settings(), available("192.168.1.42", 24))

        val result = sender.send(message)

        assertTrue(result is SendResult.Failed)
        assertEquals(UdpSender.REASON_SEND_FAILED, (result as SendResult.Failed).reason)
    }

    @Test
    fun aMessageWithoutAKeyGoesOutAsPlaintext() = runTest {
        val socket = FakeSocket()
        val sealer = FakeSealer()
        val sender = sender(socket, settings(), available("192.168.1.42", 24), sealer)

        sender.send(message)

        assertEquals(0, sealer.calls)
        assertArrayEquals(message, socket.attempts[0].data)
    }

    @Test
    fun aMessageWithAKeyGoesOutAsASealedBox() = runTest {
        val socket = FakeSocket()
        val sealer = FakeSealer()
        val sender = sender(
            socket,
            settings(publicKey = validKey),
            available("192.168.1.42", 24),
            sealer,
        )

        sender.send(message)

        assertEquals(1, sealer.calls)
        val sent = socket.attempts[0].data
        assertEquals(PacketFraming.SEALED_BOX_PREFIX, sent[0].toInt() and 0xFF)
        assertEquals(0x42, sent[1].toInt() and 0xFF)
    }

    @Test
    fun theSealingUsesTheRawBytesOfTheStoredKey() = runTest {
        val socket = FakeSocket()
        val sealer = FakeSealer()
        val sender = sender(
            socket,
            settings(publicKey = validKey),
            available("192.168.1.42", 24),
            sealer,
        )

        sender.send(message)

        assertArrayEquals(Base64.Default.decode(validKey), sealer.keys[0])
    }

    @Test
    fun anInvalidKeyIsNeverIgnored() = runTest {
        val socket = FakeSocket()
        val sender = sender(
            socket,
            settings(publicKey = "not base64!!"),
            available("192.168.1.42", 24),
        )

        val result = sender.send(message)

        assertEquals(SendResult.Failed(UdpSender.REASON_INVALID_PUBLIC_KEY), result)
        assertEquals(0, socket.attempts.size)
    }

    @Test
    fun anInvalidManualAddressIsReported() = runTest {
        val socket = FakeSocket()
        val sender = sender(
            socket,
            settings(targetMode = TargetMode.MANUAL, manualIp = "not-an-ip"),
            available("192.168.1.42", 24),
        )

        val result = sender.send(message)

        assertEquals(SendResult.Failed(UdpSender.REASON_INVALID_IP), result)
        assertEquals(0, socket.attempts.size)
    }

    @Test
    fun theSocketIsRecreatedWhenTheNetworkChanges() = runTest {
        val socket = FakeSocket()
        val factory = FakeSocketFactory(socket)
        var current: WifiState = available("192.168.1.42", 24)
        val sender = UdpSender(
            socketFactory = factory,
            sealer = FakeSealer(),
            settingsProvider = { settings() },
            wifiStateProvider = { current },
            dispatcher = StandardTestDispatcher(testScheduler),
        )

        sender.send(message)
        assertEquals(1, factory.created)

        // The same state: the socket stays.
        sender.send(message)
        assertEquals(1, factory.created)

        // A new address configuration: the bound socket would not work any more, so a new
        // socket is created.
        current = available("192.168.1.43", 24)
        sender.send(message)
        assertEquals(2, factory.created)
    }

    @Test
    fun aSocketThatCannotBeCreatedIsReported() = runTest {
        val factory = object : PacketSocketFactory {
            override fun create(state: WifiState?): PacketSocket =
                throw IOException("The socket could not be bound")
        }
        val sender = UdpSender(
            socketFactory = factory,
            sealer = FakeSealer(),
            settingsProvider = { settings() },
            wifiStateProvider = { available("192.168.1.42", 24) },
            dispatcher = StandardTestDispatcher(testScheduler),
        )

        val result = sender.send(message)

        assertEquals(SendResult.Failed(UdpSender.REASON_SOCKET_FAILED), result)
    }

    @Test
    fun closingTheSenderClosesTheSocket() = runTest {
        val socket = FakeSocket()
        val sender = sender(socket, settings(), available("192.168.1.42", 24))

        sender.send(message)
        sender.close()

        assertTrue(socket.closed)
    }
}
