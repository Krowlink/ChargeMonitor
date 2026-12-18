package io.github.krowlink.chargemonitor.net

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
import org.junit.Test
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress

/**
 * The manual end-to-end check of the sender against the PC receiver of P15
 * (docs/protocol.md §1; docs/android.md §5 items 8 and 9).
 *
 * The test is disabled by default, because it needs the PC program to run. It is enabled with
 * the environment variable `CHARGEMONITOR_E2E=1`, and then it sends a packet of the real sender
 * to the receiver and looks for the device in the answer of the dashboard API.
 *
 * Run it with:
 * `CHARGEMONITOR_E2E=1 gradlew testDebugUnitTest --tests '*ManualEndToEndTest*'`
 */
@OptIn(ExperimentalCoroutinesApi::class)
class ManualEndToEndTest {

    /** The port of the PC receiver (docs/architecture.md §4). */
    private val udpPort = 8888

    /** The port of the dashboard of the PC receiver (docs/architecture.md §4). */
    private val httpPort = 8090

    /**
     * The public key of the PC receiver, read from the environment variable
     * `CHARGEMONITOR_E2E_KEY`.
     */
    private fun publicKey(): String = System.getenv("CHARGEMONITOR_E2E_KEY").orEmpty()

    @Test
    fun theDeviceAppearsOnTheDashboardOfThePcReceiver() = runTest {
        if (System.getenv("CHARGEMONITOR_E2E") != "1") {
            return@runTest
        }
        val settings = Settings(
            uid = "3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10",
            name = "End to end phone",
            targetMode = TargetMode.MANUAL,
            manualIp = "127.0.0.1",
            udpPort = udpPort,
            publicKey = "",
            running = true,
        )
        val sender = UdpSender(
            socketFactory = DatagramSocketFactory(),
            sealer = LazysodiumSealer(LazySodiumJava(SodiumJava(LibraryLoader.Mode.PREFER_BUNDLED))),
            settingsProvider = { settings },
            wifiStateProvider = { null },
            dispatcher = StandardTestDispatcher(testScheduler),
        )

        val factory = PacketFactory(settings.uid, settings.name, 300)
        val packet = factory.next(BatteryReading(73, State.CHARGING))
        assertEquals(SendResult.Sent, sender.send(PacketEncoder.encode(packet)))

        // The dashboard of the PC receiver must show the device.
        val body = devices()

        assert(body.contains(settings.uid)) { "The device is not on the dashboard: $body" }
        assert(body.contains("End to end phone")) { "The device is not on the dashboard: $body" }

        sender.close()
    }

    @Test
    fun theEncryptedDeviceAppearsOnTheDashboardOfThePcReceiver() = runTest {
        if (System.getenv("CHARGEMONITOR_E2E") != "1") {
            return@runTest
        }
        val key = publicKey()
        check(key.isNotEmpty()) { "CHARGEMONITOR_E2E_KEY must hold the public key of the receiver" }
        val settings = Settings(
            uid = "7a1c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f11",
            name = "Encrypted phone",
            targetMode = TargetMode.MANUAL,
            manualIp = "127.0.0.1",
            udpPort = udpPort,
            publicKey = key,
            running = true,
        )
        val sender = UdpSender(
            socketFactory = DatagramSocketFactory(),
            sealer = LazysodiumSealer(LazySodiumJava(SodiumJava(LibraryLoader.Mode.PREFER_BUNDLED))),
            settingsProvider = { settings },
            wifiStateProvider = { null },
            dispatcher = StandardTestDispatcher(testScheduler),
        )

        val factory = PacketFactory(settings.uid, settings.name, 300)
        val packet = factory.next(BatteryReading(42, State.DISCHARGING))
        assertEquals(SendResult.Sent, sender.send(PacketEncoder.encode(packet)))

        val body = devices()

        assert(body.contains(settings.uid)) { "The encrypted device is not on the dashboard: $body" }
        assert(body.contains("Encrypted phone")) { "The encrypted device is not on the dashboard: $body" }

        sender.close()
    }

    /** Reads the device list of the dashboard of the PC receiver. */
    private fun devices(): String {
        val url = java.net.URL("http://127.0.0.1:$httpPort/api/devices")
        val connection = url.openConnection() as java.net.HttpURLConnection
        connection.connectTimeout = 5000
        connection.readTimeout = 5000
        val body = connection.inputStream.bufferedReader().readText()
        connection.disconnect()
        assertEquals(200, connection.responseCode)
        return body
    }
}
