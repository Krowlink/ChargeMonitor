package io.github.krowlink.chargemonitor.protocol

/**
 * Framing of one datagram (docs/protocol.md §2).
 *
 * The first byte selects the format: `0x01` marks a sealed box, a plaintext datagram starts with
 * the JSON object itself.
 */
object PacketFraming {

    /** First byte of a datagram that carries a sealed box. */
    const val SEALED_BOX_PREFIX = 0x01

    /**
     * Frames the JSON message for one datagram.
     *
     * Without a [publicKey] the plaintext JSON is returned unchanged. With a public key the
     * message is sealed and the result is prefixed with [SEALED_BOX_PREFIX].
     *
     * @param json the UTF-8 JSON message
     * @param publicKey the raw 32-byte X25519 public key, or `null` for plaintext mode
     * @param sealer the implementation that seals the message
     */
    fun frame(json: ByteArray, publicKey: ByteArray?, sealer: Sealer): ByteArray {
        if (publicKey == null) {
            return json
        }
        val sealed = sealer.seal(publicKey, json)
        val framed = ByteArray(sealed.size + 1)
        framed[0] = SEALED_BOX_PREFIX.toByte()
        sealed.copyInto(framed, 1)
        return framed
    }
}
