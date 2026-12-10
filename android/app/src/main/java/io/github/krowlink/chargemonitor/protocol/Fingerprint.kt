package io.github.krowlink.chargemonitor.protocol

import java.security.MessageDigest

/**
 * Fingerprint of a public key, shown on the dashboard and in the app so that the user can compare
 * them (docs/protocol.md §6).
 *
 * It is the first 6 bytes of the SHA-256 sum over the raw 32-byte public key, written as
 * uppercase hex in groups of 4: `A1B2-C3D4-E5F6`.
 */
object Fingerprint {

    /** Number of bytes of the SHA-256 sum that make up the fingerprint. */
    const val BYTES = 6

    /** Number of hex characters per group. */
    const val GROUP_CHARS = 4

    private val HEX = "0123456789ABCDEF".toCharArray()

    /** Computes the fingerprint of the given raw public key. */
    fun of(publicKey: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(publicKey)
        val hex = StringBuilder(BYTES * 2)
        for (index in 0 until BYTES) {
            val value = digest[index].toInt() and 0xFF
            hex.append(HEX[value ushr 4])
            hex.append(HEX[value and 0x0F])
        }
        val groups = mutableListOf<String>()
        var start = 0
        while (start < hex.length) {
            groups.add(hex.substring(start, minOf(start + GROUP_CHARS, hex.length)))
            start += GROUP_CHARS
        }
        return groups.joinToString("-")
    }
}
