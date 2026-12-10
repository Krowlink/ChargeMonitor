package io.github.krowlink.chargemonitor.protocol

import com.goterl.lazysodium.LazySodium
import com.goterl.lazysodium.LazySodiumJava
import com.goterl.lazysodium.SodiumJava
import com.goterl.lazysodium.utils.LibraryLoader
import kotlin.io.encoding.Base64
import org.json.JSONObject
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Tests of the sealed box against the shared cross-platform vector
 * `testdata/protocol/sealed_box_vector.json` (docs/protocol.md §6, §8).
 *
 * The JVM variant of Lazysodium (`lazysodium-java`) is used here; the Android variant is
 * exercised by the instrumented test `SealedBoxInstrumentedTest`.
 */
class SealedBoxTest {

    private val vector: JSONObject =
        JSONObject(TestVectors.file("sealed_box_vector.json").readText())

    private val sodium: LazySodium by lazy {
        LazySodiumJava(SodiumJava(LibraryLoader.Mode.PREFER_BUNDLED))
    }

    private val publicKey: ByteArray by lazy { decode(vector.getString("public_key")) }

    private val privateKey: ByteArray by lazy { decode(vector.getString("private_key")) }

    private val plaintext: ByteArray by lazy {
        vector.getString("plaintext").toByteArray(Charsets.UTF_8)
    }

    @Test
    fun theVectorPublicKeyMatchesThePrivateKey() {
        assertEquals(32, publicKey.size)
        assertEquals(32, privateKey.size)
        assertEquals(
            vector.getString("fingerprint"),
            Fingerprint.of(publicKey),
        )
    }

    @Test
    fun theSealedBoxOfTheVectorDecryptsToThePlaintext() {
        val sealed = decode(vector.getString("ciphertext"))
        val opened = open(sealed)
        assertArrayEquals(plaintext, opened)
    }

    @Test
    fun theDatagramOfTheVectorDecryptsToThePlaintext() {
        val datagram = decode(vector.getString("datagram"))
        assertEquals(PacketFraming.SEALED_BOX_PREFIX, datagram[0].toInt() and 0xFF)
        val opened = open(datagram.copyOfRange(1, datagram.size))
        assertArrayEquals(plaintext, opened)
    }

    @Test
    fun sealingWithTheJvmLibraryProducesAMessageThatOpensAgain() {
        val sealed = LazysodiumSealer(sodium).seal(publicKey, plaintext)
        assertEquals(plaintext.size + LazysodiumSealer.SEAL_OVERHEAD, sealed.size)
        assertArrayEquals(plaintext, open(sealed))
    }

    @Test
    fun sealingIsNotDeterministic() {
        val sealer = LazysodiumSealer(sodium)
        val first = sealer.seal(publicKey, plaintext)
        val second = sealer.seal(publicKey, plaintext)
        assertTrue("two sealed boxes of the same message must differ", !first.contentEquals(second))
        assertArrayEquals(plaintext, open(first))
        assertArrayEquals(plaintext, open(second))
    }

    @Test
    fun aTamperedSealedBoxDoesNotOpen() {
        val sealed = LazysodiumSealer(sodium).seal(publicKey, plaintext)
        sealed[sealed.size - 1] = (sealed[sealed.size - 1].toInt() xor 0x01).toByte()
        val opened = runCatching { open(sealed) }.getOrNull()
        assertTrue("a tampered sealed box must not open", opened == null || !opened.contentEquals(plaintext))
    }

    @Test
    fun aSealedBoxForAnotherKeyDoesNotOpen() {
        val otherKey = ByteArray(32) { (it + 1).toByte() }
        val sealed = LazysodiumSealer(sodium).seal(otherKey, plaintext)
        val opened = runCatching { open(sealed) }.getOrNull()
        assertTrue("a sealed box must not open with the wrong key", opened == null || !opened.contentEquals(plaintext))
    }

    /** Opens a sealed box with the private key of the vector and returns the plaintext. */
    private fun open(sealed: ByteArray): ByteArray {
        val opened = ByteArray(sealed.size - LazysodiumSealer.SEAL_OVERHEAD)
        val ok = sodium.cryptoBoxSealOpen(
            opened,
            sealed,
            sealed.size.toLong(),
            publicKey,
            privateKey,
        )
        check(ok) { "crypto_box_seal_open failed" }
        return opened
    }

    private fun decode(text: String): ByteArray =
        Base64.Default.decode(text.trim { it.isWhitespace() })
}
