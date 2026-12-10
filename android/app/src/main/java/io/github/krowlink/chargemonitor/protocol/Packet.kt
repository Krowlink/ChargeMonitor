package io.github.krowlink.chargemonitor.protocol

/**
 * One status message of protocol v1 (docs/protocol.md §3).
 *
 * @param uid canonical lowercase UUID of the device
 * @param name device name, 1..32 characters after trimming
 * @param level battery level, 0..100
 * @param state charging state
 * @param seq diagnostic sequence counter, starting at 0
 * @param interval seconds between heartbeats the sender intends to keep
 */
data class Packet(
    val uid: String,
    val name: String,
    val level: Int,
    val state: State,
    val seq: Int,
    val interval: Int,
)
