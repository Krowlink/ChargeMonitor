package io.github.krowlink.chargemonitor.protocol

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Test of the encoder against the shared test vectors `testdata/protocol/valid_packets.json`.
 *
 * Every expected message of the file is encoded again and the produced JSON must parse back to
 * the same field values.
 */
class ValidPacketsTest {

    @Test
    fun everyExpectedMessageEncodesAndParsesBack() {
        val vectors = JSONObject(TestVectors.file("valid_packets.json").readText())
        val cases = vectors.getJSONArray("cases")
        assertTrue("No test cases found", cases.length() > 0)

        for (index in 0 until cases.length()) {
            val testCase = cases.getJSONObject(index)
            val name = testCase.getString("name")
            val expect = testCase.getJSONObject("expect")

            val packet = Packet(
                uid = expect.getString("uid"),
                name = expect.getString("name"),
                level = expect.getInt("level"),
                state = State.fromWireName(expect.getString("state"))!!,
                seq = expect.getInt("seq"),
                interval = expect.getInt("interval"),
            )

            val text = PacketEncoder.encodeToString(packet)
            val parsed = JSONObject(text)

            assertEquals(name, 1, expect.getInt("v"))
            assertEquals(name, 1, parsed.getInt("v"))
            assertEquals(name, expect.getString("uid"), parsed.getString("uid"))
            assertEquals(name, expect.getString("name"), parsed.getString("name"))
            assertEquals(name, expect.getInt("level"), parsed.getInt("level"))
            assertEquals(name, expect.getString("state"), parsed.getString("state"))
            assertEquals(name, expect.getInt("seq"), parsed.getInt("seq"))
            assertEquals(name, expect.getInt("interval"), parsed.getInt("interval"))
        }
    }

    @Test
    fun encodedTextOfEveryCaseMatchesTheExpectation() {
        val vectors = JSONObject(TestVectors.file("valid_packets.json").readText())
        val cases = vectors.getJSONArray("cases")

        for (index in 0 until cases.length()) {
            val testCase = cases.getJSONObject(index)
            val name = testCase.getString("name")
            val expect = testCase.getJSONObject("expect")

            val packet = Packet(
                uid = expect.getString("uid"),
                name = expect.getString("name"),
                level = expect.getInt("level"),
                state = State.fromWireName(expect.getString("state"))!!,
                seq = expect.getInt("seq"),
                interval = expect.getInt("interval"),
            )

            // The fields of the encoded message in the fixed order of the protocol.
            val expectedText = "{\"v\":1,\"uid\":\"" + expect.getString("uid") +
                "\",\"name\":" + JSONObject.quote(expect.getString("name")) +
                ",\"level\":" + expect.getInt("level") +
                ",\"state\":\"" + expect.getString("state") +
                "\",\"seq\":" + expect.getInt("seq") +
                ",\"interval\":" + expect.getInt("interval") + "}"

            assertEquals(name, expectedText, PacketEncoder.encodeToString(packet))
        }
    }

    @Test
    fun everyStateValueAppearsInTheVectors() {
        val vectors = JSONObject(TestVectors.file("valid_packets.json").readText())
        val cases = vectors.getJSONArray("cases")
        val states = mutableSetOf<String>()
        for (index in 0 until cases.length()) {
            states.add(cases.getJSONObject(index).getJSONObject("expect").getString("state"))
        }
        for (state in State.values()) {
            assertTrue("State ${state.wireName} is missing in the vectors", states.contains(state.wireName))
        }
    }
}
