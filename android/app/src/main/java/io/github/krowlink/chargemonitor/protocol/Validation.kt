package io.github.krowlink.chargemonitor.protocol

import kotlin.io.encoding.Base64

/**
 * Result of a validation: either valid, or invalid with an English message that can be shown
 * next to the input field (docs/android.md §3).
 */
sealed interface ValidationResult {

    /** The value satisfies the rule. */
    data object Valid : ValidationResult

    /** The value breaks the rule; [message] explains why. */
    data class Invalid(val message: String) : ValidationResult

    /** True when the value satisfies the rule. */
    val isValid: Boolean
        get() = this is Valid
}

/**
 * Validation of the settings entered by the user (docs/android.md §3).
 *
 * All functions are pure and use no Android framework class, so they can be unit tested on the
 * JVM.
 */
object Validation {

    /** Maximum number of characters of a device name (docs/architecture.md §4). */
    const val MAX_NAME_CHARS = 32

    /** Lowest allowed UDP port (docs/architecture.md §4). */
    const val MIN_PORT = 1024

    /** Highest allowed UDP port (docs/architecture.md §4). */
    const val MAX_PORT = 65535

    /** Length of an X25519 public key in bytes (docs/protocol.md §6). */
    const val PUBLIC_KEY_BYTES = 32

    /**
     * Validates a device name: after trimming it must have 1..[MAX_NAME_CHARS] characters and must
     * not contain control characters. The length is counted in Unicode characters, not bytes.
     */
    fun validateName(name: String): ValidationResult {
        val trimmed = trimmedName(name)
        if (trimmed.isEmpty()) {
            return ValidationResult.Invalid("Name must not be empty")
        }
        val length = trimmed.codePointCount(0, trimmed.length)
        if (length > MAX_NAME_CHARS) {
            return ValidationResult.Invalid("Name must not be longer than $MAX_NAME_CHARS characters")
        }
        var index = 0
        while (index < trimmed.length) {
            val codePoint = trimmed.codePointAt(index)
            if (Character.isISOControl(codePoint)) {
                return ValidationResult.Invalid("Name must not contain control characters")
            }
            index += Character.charCount(codePoint)
        }
        return ValidationResult.Valid
    }

    /**
     * Validates an IPv4 literal of the form `a.b.c.d`. Every part must be a number between 0 and
     * 255. No name resolution is performed: a host name is rejected.
     */
    fun validateIpv4(address: String): ValidationResult {
        val parts = address.split('.')
        if (parts.size != 4) {
            return ValidationResult.Invalid("IP address must be a literal IPv4 address (a.b.c.d)")
        }
        for (part in parts) {
            if (part.isEmpty() || part.length > 3 || !part.all { it in '0'..'9' }) {
                return ValidationResult.Invalid("IP address must be a literal IPv4 address (a.b.c.d)")
            }
            if (part.length > 1 && part[0] == '0') {
                return ValidationResult.Invalid("IP address parts must not have leading zeros")
            }
            if (part.toInt() > 255) {
                return ValidationResult.Invalid("Every part of the IP address must be between 0 and 255")
            }
        }
        return ValidationResult.Valid
    }

    /** Validates a UDP port: it must be between [MIN_PORT] and [MAX_PORT]. */
    fun validatePort(port: Int): ValidationResult {
        if (port < MIN_PORT || port > MAX_PORT) {
            return ValidationResult.Invalid("Port must be between $MIN_PORT and $MAX_PORT")
        }
        return ValidationResult.Valid
    }

    /**
     * Validates a public key: an empty key means plaintext mode and is valid, otherwise the key
     * must be standard base64 that decodes to exactly [PUBLIC_KEY_BYTES] bytes.
     */
    fun validatePublicKey(publicKey: String): ValidationResult {
        val trimmed = publicKey.trim { it.isWhitespace() }
        if (trimmed.isEmpty()) {
            return ValidationResult.Valid
        }
        val bytes = decodePublicKey(trimmed)
            ?: return ValidationResult.Invalid("Public key must be base64 of a $PUBLIC_KEY_BYTES byte key")
        if (bytes.size != PUBLIC_KEY_BYTES) {
            return ValidationResult.Invalid("Public key must be base64 of a $PUBLIC_KEY_BYTES byte key")
        }
        return ValidationResult.Valid
    }

    /**
     * Returns the device name after trimming, as it is stored and sent in the packet.
     */
    fun trimmedName(name: String): String = name.trim { it.isWhitespace() }

    /**
     * Decodes a standard base64 public key, or returns `null` when the text is not valid base64.
     *
     * `kotlin.io.encoding.Base64` is used on purpose: neither `android.util.Base64` nor
     * `java.util.Base64` (API 26) is available on API 21.
     */
    fun decodePublicKey(publicKey: String): ByteArray? = try {
        Base64.Default.decode(publicKey.trim { it.isWhitespace() })
    } catch (e: IllegalArgumentException) {
        null
    }
}
