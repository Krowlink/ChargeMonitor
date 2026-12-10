package io.github.krowlink.chargemonitor.protocol

import androidx.test.ext.junit.runners.AndroidJUnit4
import com.goterl.lazysodium.LazySodiumAndroid
import com.goterl.lazysodium.SodiumAndroid
import kotlin.io.encoding.Base64
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Instrumented test of the Android implementation of the sealed box.
 *
 * The unit test SealedBoxTest runs the JVM variant of Lazysodium on the host, which cannot load
 * the `libsodium.so` of the APK. This test runs the Android variant (`lazysodium-android`) on a
 * device or emulator and checks that it produces a sealed box that the private key of the shared
 * vector opens.
 *
 * The values of `testdata/protocol/sealed_box_vector.json` are repeated here, because an
 * instrumented test has no access to the repository directory.
 *
 * It needs a device or an emulator: `./gradlew connectedDebugAndroidTest`.
 */
@RunWith(AndroidJUnit4::class)
class SealedBoxInstrumentedTest {

    @Test
    fun theAndroidImplementationSealsAMessageThatTheVectorKeyOpens() {
        val sodium = LazySodiumAndroid(SodiumAndroid())
        val sealer = LazysodiumSealer(sodium)

        val sealed = sealer.seal(PUBLIC_KEY, PLAINTEXT)
        assertEquals(PLAINTEXT.size + LazysodiumSealer.SEAL_OVERHEAD, sealed.size)

        val opened = ByteArray(sealed.size - LazysodiumSealer.SEAL_OVERHEAD)
        val ok = sodium.cryptoBoxSealOpen(
            opened,
            sealed,
            sealed.size.toLong(),
            PUBLIC_KEY,
            PRIVATE_KEY,
        )
        assertTrue("crypto_box_seal_open failed", ok)
        assertArrayEquals(PLAINTEXT, opened)
    }

    @Test
    fun theAndroidImplementationProducesTheFramedDatagram() {
        val sodium = LazySodiumAndroid(SodiumAndroid())
        val framed = PacketFraming.frame(PLAINTEXT, PUBLIC_KEY, LazysodiumSealer(sodium))
        assertEquals(PacketFraming.SEALED_BOX_PREFIX, framed[0].toInt() and 0xFF)
        assertEquals(
            1 + PLAINTEXT.size + LazysodiumSealer.SEAL_OVERHEAD,
            framed.size,
        )
    }

    private companion object {

        /** The public key of `testdata/protocol/sealed_box_vector.json`, standard base64. */
        const val PUBLIC_KEY_BASE64 = "B6N8vBQgk8i3VdwbEOhstCY3StFqqFPtC9/AsrhtHHw="

        /** The private key of `testdata/protocol/sealed_box_vector.json`, standard base64. */
        const val PRIVATE_KEY_BASE64 = "AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA="

        /** The plaintext of `testdata/protocol/sealed_box_vector.json`. */
        const val PLAINTEXT_TEXT =
            """{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10","name":"Pixel 7",""" +
                """"level":73,"state":"charging","seq":1042,"interval":300}"""

        val PUBLIC_KEY: ByteArray = Base64.Default.decode(PUBLIC_KEY_BASE64)

        val PRIVATE_KEY: ByteArray = Base64.Default.decode(PRIVATE_KEY_BASE64)

        val PLAINTEXT: ByteArray = PLAINTEXT_TEXT.toByteArray(Charsets.UTF_8)
    }
}
