package io.github.krowlink.chargemonitor.protocol

import org.json.JSONObject
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Tests of the JSON encoding of a protocol v1 packet. */
class PacketEncoderTest {

    private val knownPacket = Packet(
        uid = "3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10",
        name = "Pixel 7",
        level = 73,
        state = State.CHARGING,
        seq = 1042,
        interval = 300,
    )

    @Test
    fun encodesKnownPacketExactly() {
        val expected = "{\"v\":1,\"uid\":\"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10\",\"name\":\"Pixel 7\"," +
            "\"level\":73,\"state\":\"charging\",\"seq\":1042,\"interval\":300}"
        assertEquals(expected, PacketEncoder.encodeToString(knownPacket))
    }

    @Test
    fun encodesUtf8Bytes() {
        val expected = ("{\"v\":1,\"uid\":\"3f2c9a1e-7b44-4c1d-9a5e-0d2b6c8e1f10\",\"name\":\"Pixel 7\"," +
            "\"level\":73,\"state\":\"charging\",\"seq\":1042,\"interval\":300}").toByteArray(Charsets.UTF_8)
        assertArrayEquals(expected, PacketEncoder.encode(knownPacket))
    }

    @Test
    fun fieldOrderIsFixed() {
        val text = PacketEncoder.encodeToString(knownPacket)
        val order = listOf("\"v\"", "\"uid\"", "\"name\"", "\"level\"", "\"state\"", "\"seq\"", "\"interval\"")
        var previous = -1
        for (field in order) {
            val index = text.indexOf(field)
            assertTrue("Field $field is missing in $text", index >= 0)
            assertTrue("Field $field is out of order in $text", index > previous)
            previous = index
        }
    }

    @Test
    fun encodesNonAsciiNameAsUtf8() {
        val packet = knownPacket.copy(name = "電")
        val text = PacketEncoder.encodeToString(packet)
        val parsed = JSONObject(text)
        assertEquals("電", parsed.getString("name"))
        assertArrayEquals(text.toByteArray(Charsets.UTF_8), PacketEncoder.encode(packet))
    }

    @Test
    fun encodesEveryStateValue() {
        for (state in State.values()) {
            val text = PacketEncoder.encodeToString(knownPacket.copy(state = state))
            assertEquals(state.wireName, JSONObject(text).getString("state"))
        }
    }
}
