package io.github.krowlink.chargemonitor.protocol

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Tests of the validation of the settings entered by the user. */
class ValidationTest {

    private fun message(result: ValidationResult): String =
        (result as ValidationResult.Invalid).message

    // Device name.

    @Test
    fun nameIsTrimmedAndAccepted() {
        assertTrue(Validation.validateName("Pixel 7").isValid)
        assertTrue(Validation.validateName("  Pixel 7  ").isValid)
    }

    @Test
    fun emptyNameIsRejected() {
        assertTrue(!Validation.validateName("").isValid)
        assertTrue(!Validation.validateName("   ").isValid)
    }

    @Test
    fun nameOfOneCharacterIsAccepted() {
        assertTrue(Validation.validateName("X").isValid)
        assertTrue(Validation.validateName("電").isValid)
    }

    @Test
    fun nameOfThirtyTwoCharactersIsAccepted() {
        assertTrue(Validation.validateName("A".repeat(32)).isValid)
    }

    @Test
    fun nameOfThirtyThreeCharactersIsRejected() {
        assertTrue(!Validation.validateName("A".repeat(33)).isValid)
    }

    @Test
    fun nameLengthIsCountedInCharactersNotBytes() {
        val name = "日".repeat(32)
        assertTrue(name.toByteArray(Charsets.UTF_8).size > 32)
        assertTrue(Validation.validateName(name).isValid)
    }

    @Test
    fun nameWithControlCharactersIsRejected() {
        assertTrue(!Validation.validateName("Pixel\u00007").isValid)
        assertTrue(!Validation.validateName("Pixel\u00077").isValid)
        assertTrue(!Validation.validateName("Pixel\n7").isValid)
        assertTrue(!Validation.validateName("Pixel7").isValid)
    }

    @Test
    fun invalidNameCarriesAnEnglishMessage() {
        val message = message(Validation.validateName(""))
        assertTrue(message.isNotEmpty())
        assertTrue(message.all { it.code < 128 })
    }

    // IPv4 address.

    @Test
    fun validIpv4AddressesAreAccepted() {
        assertTrue(Validation.validateIpv4("192.168.1.1").isValid)
        assertTrue(Validation.validateIpv4("0.0.0.0").isValid)
        assertTrue(Validation.validateIpv4("255.255.255.255").isValid)
        assertTrue(Validation.validateIpv4("10.0.0.254").isValid)
    }

    @Test
    fun hostNamesAreRejected() {
        assertTrue(!Validation.validateIpv4("example.com").isValid)
        assertTrue(!Validation.validateIpv4("localhost").isValid)
    }

    @Test
    fun malformedIpv4AddressesAreRejected() {
        assertTrue(!Validation.validateIpv4("").isValid)
        assertTrue(!Validation.validateIpv4("192.168.1").isValid)
        assertTrue(!Validation.validateIpv4("192.168.1.1.1").isValid)
        assertTrue(!Validation.validateIpv4("192.168.1.").isValid)
        assertTrue(!Validation.validateIpv4("192.168..1").isValid)
        assertTrue(!Validation.validateIpv4("192.168.1.a").isValid)
        assertTrue(!Validation.validateIpv4(" 192.168.1.1").isValid)
        assertTrue(!Validation.validateIpv4("192.168.1.1 ").isValid)
    }

    @Test
    fun partsAboveTwoHundredAndFiftyFiveAreRejected() {
        assertTrue(!Validation.validateIpv4("256.1.1.1").isValid)
        assertTrue(!Validation.validateIpv4("1.1.1.999").isValid)
        assertTrue(!Validation.validateIpv4("1.1.1.1000").isValid)
    }

    @Test
    fun invalidIpv4CarriesAnEnglishMessage() {
        val message = message(Validation.validateIpv4("256.1.1.1"))
        assertTrue(message.isNotEmpty())
        assertTrue(message.all { it.code < 128 })
    }

    // UDP port.

    @Test
    fun portsInsideTheAllowedRangeAreAccepted() {
        assertTrue(Validation.validatePort(1024).isValid)
        assertTrue(Validation.validatePort(8888).isValid)
        assertTrue(Validation.validatePort(65535).isValid)
    }

    @Test
    fun portsOutsideTheAllowedRangeAreRejected() {
        assertTrue(!Validation.validatePort(0).isValid)
        assertTrue(!Validation.validatePort(1).isValid)
        assertTrue(!Validation.validatePort(1023).isValid)
        assertTrue(!Validation.validatePort(65536).isValid)
        assertTrue(!Validation.validatePort(-1).isValid)
    }

    @Test
    fun invalidPortCarriesAnEnglishMessage() {
        val message = message(Validation.validatePort(80))
        assertTrue(message.isNotEmpty())
        assertTrue(message.all { it.code < 128 })
    }

    // Public key.

    @Test
    fun emptyPublicKeyIsValidAndMeansPlaintext() {
        assertTrue(Validation.validatePublicKey("").isValid)
        assertTrue(Validation.validatePublicKey("   ").isValid)
    }

    @Test
    fun validPublicKeyIsAccepted() {
        // 32 bytes in standard base64.
        assertTrue(Validation.validatePublicKey("B6N8vBQgk8i3VdwbEOhstCY3StFqqFPtC9/AsrhtHHw=").isValid)
    }

    @Test
    fun publicKeyOfTheWrongLengthIsRejected() {
        // 31 bytes.
        assertTrue(!Validation.validatePublicKey("AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHg==").isValid)
        // 33 bytes.
        assertTrue(!Validation.validatePublicKey("AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8g").isValid)
    }

    @Test
    fun publicKeyOfExactlyThirtyTwoBytesIsAccepted() {
        assertTrue(Validation.validatePublicKey("AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=").isValid)
    }

    @Test
    fun malformedPublicKeyIsRejected() {
        assertTrue(!Validation.validatePublicKey("not base64!").isValid)
        assertTrue(!Validation.validatePublicKey("B6N8vBQgk8i3VdwbEOhstCY3StFqqFPtC9/AsrhtHHw").isValid)
        assertTrue(!Validation.validatePublicKey("B6N8vBQgk8i3VdwbEOhstCY3StFqqFPtC9_AsrhtHHw=").isValid)
    }

    @Test
    fun invalidPublicKeyCarriesAnEnglishMessage() {
        val message = message(Validation.validatePublicKey("not base64!"))
        assertTrue(message.isNotEmpty())
        assertTrue(message.all { it.code < 128 })
    }

    @Test
    fun decodedPublicKeyHasTheExpectedLength() {
        val bytes = Validation.decodePublicKey("B6N8vBQgk8i3VdwbEOhstCY3StFqqFPtC9/AsrhtHHw=")
        assertEquals(32, bytes?.size)
    }
}
