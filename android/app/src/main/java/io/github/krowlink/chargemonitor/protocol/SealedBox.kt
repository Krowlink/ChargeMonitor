package io.github.krowlink.chargemonitor.protocol

import com.goterl.lazysodium.LazySodium

/**
 * Sealing of a message for one receiver (docs/protocol.md §6).
 *
 * The interface hides the crypto library so that the rest of the app and the unit tests can work
 * with a fake instead of the real implementation.
 */
interface Sealer {

    /**
     * Seals [message] for the holder of the private key that belongs to [publicKey] and returns
     * the sealed box: the 32-byte ephemeral public key, the ciphertext and the 16-byte Poly1305
     * tag.
     *
     * @param publicKey the raw 32-byte X25519 public key of the receiver
     * @param message the plaintext bytes
     */
    fun seal(publicKey: ByteArray, message: ByteArray): ByteArray
}

/**
 * [Sealer] backed by Lazysodium `crypto_box_seal` (X25519 + XSalsa20-Poly1305 with an ephemeral
 * sender key), the Android implementation named in docs/protocol.md §6.
 *
 * The Lazysodium instance is passed in by the caller: on Android it is a `LazySodiumAndroid`,
 * in the JVM unit tests a `LazySodiumJava`. That keeps the native library out of the class
 * loading path of the unit tests.
 */
class LazysodiumSealer(private val sodium: LazySodium) : Sealer {

    override fun seal(publicKey: ByteArray, message: ByteArray): ByteArray {
        require(publicKey.size == PUBLIC_KEY_BYTES) {
            "Public key must be $PUBLIC_KEY_BYTES bytes long"
        }
        val sealed = ByteArray(message.size + SEAL_OVERHEAD)
        val ok = sodium.cryptoBoxSeal(sealed, message, message.size.toLong(), publicKey)
        check(ok) { "crypto_box_seal failed" }
        return sealed
    }

    companion object {

        /** Length of an X25519 public key in bytes. */
        const val PUBLIC_KEY_BYTES = 32

        /**
         * Number of bytes that a sealed box adds to the plaintext: the 32-byte ephemeral public
         * key plus the 16-byte Poly1305 tag.
         */
        const val SEAL_OVERHEAD = 48
    }
}
