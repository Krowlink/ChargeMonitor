package io.github.krowlink.chargemonitor.net

import io.github.krowlink.chargemonitor.battery.BatteryReading
import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.TargetMode
import io.github.krowlink.chargemonitor.protocol.PacketEncoder
import io.github.krowlink.chargemonitor.protocol.Sealer
import io.github.krowlink.chargemonitor.protocol.State
import io.github.krowlink.chargemonitor.service.PacketFactory
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Test
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress

/**
 * Test of the sender against a receiver that listens on the UDP port
 * (docs/protocol.md §1, §2).
 *
 * The test uses the real socket implementation, so that the datagram goes through the real
 * network stack. A receiver that runs in the same process collects the datagram.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class SenderToPcReceiverTest {

    /** A sealer that is never used, because the test runs in plaintext mode. */
    private val unusedSealer = object : Sealer {
        override fun seal(publicKey: ByteArray, message: ByteArray): ByteArray = message
    }

    @Test
    fun aPlaintextDatagramGoesOutAsTheProtocolSays() = runTest {
        val receiver = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        receiver.soTimeout = 5000
        val port = receiver.localPort

        val settings = Settings(
            uid = "3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10",
            name = "Pixel 7",
            targetMode = TargetMode.MANUAL,
            manualIp = "127.0.0.1",
            udpPort = port,
            publicKey = "",
            running = true,
        )
        val sender = UdpSender(
            socketFactory = DatagramSocketFactory(),
            sealer = unusedSealer,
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

        val text = String(datagram.data, 0, datagram.length, Charsets.UTF_8)
        assertEquals(PacketEncoder.encodeToString(packet), text)
        assertEquals('{', text[0])

        receiver.close()
        sender.close()
    }
}
