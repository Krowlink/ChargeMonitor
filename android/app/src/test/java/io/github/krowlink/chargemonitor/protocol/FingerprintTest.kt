package io.github.krowlink.chargemonitor.protocol

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Tests of the fingerprint of a public key (docs/protocol.md §6). */
class FingerprintTest {

    @Test
    fun fingerprintOfTheSharedVectorMatches() {
        val vector = JSONObject(TestVectors.file("sealed_box_vector.json").readText())
        val publicKey = Validation.decodePublicKey(vector.getString("public_key"))
        assertEquals(32, publicKey?.size)
        assertEquals(vector.getString("fingerprint"), Fingerprint.of(publicKey!!))
    }

    @Test
    fun fingerprintHasThreeGroupsOfFourHexCharacters() {
        val fingerprint = Fingerprint.of(ByteArray(32) { it.toByte() })
        assertEquals(3, fingerprint.split('-').size)
        for (group in fingerprint.split('-')) {
            assertEquals(4, group.length)
            assertTrue(group.all { it in '0'..'9' || it in 'A'..'F' })
        }
    }

    @Test
    fun fingerprintIsUppercaseHex() {
        val fingerprint = Fingerprint.of(ByteArray(32) { it.toByte() })
        assertEquals(fingerprint.uppercase(), fingerprint)
    }

    @Test
    fun differentKeysGiveDifferentFingerprints() {
        val first = Fingerprint.of(ByteArray(32) { 0 })
        val second = Fingerprint.of(ByteArray(32) { 1 })
        assertTrue(first != second)
    }
}
