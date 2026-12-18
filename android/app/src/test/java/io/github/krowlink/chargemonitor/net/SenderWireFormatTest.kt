package io.github.krowlink.chargemonitor.net

import com.goterl.lazysodium.LazySodium
import com.goterl.lazysodium.LazySodiumJava
import com.goterl.lazysodium.SodiumJava
import com.goterl.lazysodium.utils.LibraryLoader
import io.github.krowlink.chargemonitor.battery.BatteryReading
import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.TargetMode
import io.github.krowlink.chargemonitor.protocol.LazysodiumSealer
import io.github.krowlink.chargemonitor.protocol.PacketEncoder
import io.github.krowlink.chargemonitor.protocol.State
import io.github.krowlink.chargemonitor.service.PacketFactory
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress

/**
 * Test of the wire format of the sender against the real libsodium (docs/protocol.md §2, §6;
 * docs/android.md §5 items 8 and 9).
 *
 * The test seals a message with the real JVM variant of Lazysodium and opens it again with the
 * key of the shared vector, so that the datagram of the sender is proven to be readable by the
 * PC receiver.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class SenderWireFormatTest {

    private val sodium: LazySodium by lazy {
        LazySodiumJava(SodiumJava(LibraryLoader.Mode.PREFER_BUNDLED))
    }

    /** The public key of `testdata/protocol/sealed_box_vector.json`, standard base64. */
    private val publicKeyBase64 = "B6N8vBQgk8i3VdwbEOhstCY3StFqqFPtC9/AsrhtHHw="

    /** The private key of `testdata/protocol/sealed_box_vector.json`, standard base64. */
    private val privateKeyBase64 = "AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA="

    /** The sender with a socket that writes into a real datagram socket. */
    private class LoopbackSocket(private val socket: DatagramSocket) : PacketSocket {
        override fun send(data: ByteArray, target: SendTarget) {
            val address = InetAddress.getByAddress(target.address)
            socket.send(DatagramPacket(data, data.size, address, target.port))
        }

        override fun close() = Unit
    }

    @Test
    fun theDatagramOfTheSenderIsAcceptedByTheReceiver() = runTest {
        val receiver = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        receiver.soTimeout = 5000
        val local = receiver.localAddress as InetAddress
        val port = receiver.localPort

        val socket = LoopbackSocket(receiver)
        val settings = Settings(
            uid = "3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10",
            name = "Pixel 7",
            targetMode = TargetMode.MANUAL,
            manualIp = requireNotNull(local.hostAddress),
            udpPort = port,
            publicKey = publicKeyBase64,
            running = true,
        )
        val sender = UdpSender(
            socketFactory = object : PacketSocketFactory {
                override fun create(state: WifiState?): PacketSocket = socket
            },
            sealer = LazysodiumSealer(sodium),
            settingsProvider = { settings },
            wifiStateProvider = { null },
            dispatcher = StandardTestDispatcher(testScheduler),
        )

        val factory = PacketFactory(settings.uid, settings.name, 300)
        val packet = factory.next(BatteryReading(73, State.CHARGING))
        val result = sender.send(PacketEncoder.encode(packet))
        assertEquals(SendResult.Sent, result)

        val buffer = ByteArray(1024)
        val datagram = DatagramPacket(buffer, buffer.size)
        receiver.receive(datagram)

        // The datagram is a sealed box, and the private key of the vector opens it.
        val datagramBytes = datagram.data.copyOf(datagram.length)
        assertEquals(0x01, datagramBytes[0].toInt() and 0xFF)
        val opened = ByteArray(datagramBytes.size - 1 - 48)
        val ok = sodium.cryptoBoxSealOpen(
            opened,
            datagramBytes.copyOfRange(1, datagramBytes.size),
            (datagramBytes.size - 1).toLong(),
            decode(publicKeyBase64),
            decode(privateKeyBase64),
        )
        assertTrue("The sealed box of the sender did not open", ok)

        val json = String(opened, Charsets.UTF_8)
        assertTrue(json.startsWith("{\"v\":1,"))
        assertTrue(json.contains("\"name\":\"Pixel 7\""))
        assertTrue(json.contains("\"level\":73"))
        assertTrue(json.contains("\"state\":\"charging\""))
        assertTrue(json.contains("\"interval\":300"))

        receiver.close()
    }

    private fun decode(text: String): ByteArray =
        kotlin.io.encoding.Base64.Default.decode(text.trim { it.isWhitespace() })
}
