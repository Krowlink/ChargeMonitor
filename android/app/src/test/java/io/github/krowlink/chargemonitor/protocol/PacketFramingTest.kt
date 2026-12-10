package io.github.krowlink.chargemonitor.protocol

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Tests of the datagram framing (docs/protocol.md §2). */
class PacketFramingTest {

    private val json = """{"v":1,"uid":"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10"}""".toByteArray()

    /** A fake sealer that only records its arguments and returns a marker. */
    private class FakeSealer : Sealer {
        var lastPublicKey: ByteArray? = null
        var lastMessage: ByteArray? = null

        override fun seal(publicKey: ByteArray, message: ByteArray): ByteArray {
            lastPublicKey = publicKey
            lastMessage = message
            return byteArrayOf(9, 8, 7)
        }
    }

    @Test
    fun withoutAKeyThePlaintextJsonIsReturned() {
        val sealer = FakeSealer()
        val framed = PacketFraming.frame(json, null, sealer)
        assertArrayEquals(json, framed)
        assertEquals(null, sealer.lastMessage)
    }

    @Test
    fun withAKeyTheDatagramStartsWithTheSealedBoxPrefix() {
        val sealer = FakeSealer()
        val framed = PacketFraming.frame(json, ByteArray(32), sealer)
        assertEquals(PacketFraming.SEALED_BOX_PREFIX, framed[0].toInt() and 0xFF)
        assertEquals(4, framed.size)
        assertArrayEquals(byteArrayOf(9, 8, 7), framed.copyOfRange(1, framed.size))
    }

    @Test
    fun theSealerReceivesThePublicKeyAndTheJson() {
        val sealer = FakeSealer()
        val publicKey = ByteArray(32) { it.toByte() }
        PacketFraming.frame(json, publicKey, sealer)
        assertArrayEquals(publicKey, sealer.lastPublicKey)
        assertArrayEquals(json, sealer.lastMessage)
    }

    @Test
    fun thePlaintextIsNotModified() {
        val sealer = FakeSealer()
        val json = """{"v":1}""".toByteArray()
        PacketFraming.frame(json, ByteArray(32), sealer)
        assertArrayEquals("""{"v":1}""".toByteArray(), sealer.lastMessage)
        assertEquals(7, sealer.lastMessage?.size)
    }

    @Test
    fun theSealedBoxPrefixIsNotTheJsonBrace() {
        // The plaintext format starts with '{' (0x7B), the sealed box format with 0x01.
        assertTrue(PacketFraming.SEALED_BOX_PREFIX != '{'.code)
    }
}
