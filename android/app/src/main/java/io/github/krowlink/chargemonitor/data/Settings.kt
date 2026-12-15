package io.github.krowlink.chargemonitor.data

import io.github.krowlink.chargemonitor.protocol.Validation

/**
 * State of the stored public key.
 *
 * An empty key means plaintext mode and is valid; an invalid key is never replaced silently
 * (docs/android.md §6, docs/architecture.md D20).
 */
enum class PublicKeyStatus {

    /** No public key is stored: the sender uses plaintext. */
    EMPTY,

    /** A usable base64 X25519 public key is stored. */
    VALID,

    /** A public key is stored, but it is not a valid base64 32 byte key. */
    INVALID
}

/**
 * The stored settings of the sender (docs/android.md §3, §6).
 *
 * The values are always read through [SettingsRepository], which already replaces an invalid port
 * or a malformed manual IP with the documented defaults.
 */
data class Settings(
    /** Stable device identifier (a UUID generated on the first launch). */
    val uid: String,

    /** Device name, trimmed, 1..32 characters. */
    val name: String,

    /** Broadcast (auto) or a fixed manual IP. */
    val targetMode: TargetMode,

    /** The manual IPv4 literal; empty when it is not valid or not set. */
    val manualIp: String,

    /** The UDP port; always inside the allowed range. */
    val udpPort: Int,

    /** The stored public key exactly as it was saved; never replaced silently. */
    val publicKey: String,

    /** True while the foreground service is running. */
    val running: Boolean
) {

    /** The state of [publicKey], computed with the shared validation rules. */
    val publicKeyStatus: PublicKeyStatus
        get() = when {
            publicKey.isBlank() -> PublicKeyStatus.EMPTY
            Validation.validatePublicKey(publicKey).isValid -> PublicKeyStatus.VALID
            else -> PublicKeyStatus.INVALID
        }
}
