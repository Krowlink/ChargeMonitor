package io.github.krowlink.chargemonitor.protocol

import org.json.JSONObject

/**
 * Encoder of the protocol v1 status message (docs/protocol.md §3).
 *
 * The datagram is a UTF-8 JSON object with the fields in the fixed order
 * `v, uid, name, level, state, seq, interval`.
 *
 * The values are produced by `org.json`. The field order is written out explicitly because the
 * `org.json` reference implementation used by the JVM unit tests keeps its members in a hash map
 * and therefore does not preserve the insertion order, while the Android runtime does. Writing the
 * order explicitly keeps the encoder identical on both platforms.
 */
object PacketEncoder {

    /** Schema version of the packet (docs/protocol.md §7). */
    const val VERSION = 1

    /** Encodes the packet as the UTF-8 bytes of a protocol v1 JSON object. */
    fun encode(packet: Packet): ByteArray = encodeToString(packet).toByteArray(Charsets.UTF_8)

    /** Encodes the packet as the text of a protocol v1 JSON object. */
    fun encodeToString(packet: Packet): String {
        val json = JSONObject()
        json.put("v", VERSION)
        json.put("uid", packet.uid)
        json.put("name", packet.name)
        json.put("level", packet.level)
        json.put("state", packet.state.wireName)
        json.put("seq", packet.seq)
        json.put("interval", packet.interval)

        val fields = listOf(
            "\"v\":" + json.get("v"),
            "\"uid\":" + JSONObject.quote(json.getString("uid")),
            "\"name\":" + JSONObject.quote(json.getString("name")),
            "\"level\":" + json.getInt("level"),
            "\"state\":" + JSONObject.quote(json.getString("state")),
            "\"seq\":" + json.getInt("seq"),
            "\"interval\":" + json.getInt("interval"),
        )
        return "{" + fields.joinToString(",") + "}"
    }
}
