package io.github.krowlink.chargemonitor.service

import io.github.krowlink.chargemonitor.protocol.State

/**
 * Starts and stops the foreground service of the sender (docs/android.md §3, §5).
 *
 * The screen talks to the service only through this interface, so that the screen can be
 * developed and tested before the service exists.
 */
interface SenderController {

    /** Starts the sender. */
    fun start()

    /** Stops the sender. */
    fun stop()
}

/**
 * A controller that does not send anything and only simulates the status of the sender
 * (docs/android.md §3.1).
 *
 * It exists so that the screen can be built and tested before the foreground service is
 * implemented: it writes [SenderStatus.Running] and [SenderStatus.Stopped] into a
 * [SenderStatusHolder] and never touches the network.
 *
 * The real controller starts the foreground service and is written in a later step.
 */
class StubSenderController(
    private val holder: SenderStatusHolder = SenderStatusHolder.global,

    /** The battery level that the stub reports as the last sent level. */
    private val simulatedLevel: Int? = null,

    /** The charging state that the stub reports as the last sent state. */
    private val simulatedState: State? = null,

    /** The time of the last simulated send. */
    private val simulatedLastSentTimeMillis: Long? = null
) : SenderController {

    override fun start() {
        holder.setServiceAlive(true)
        holder.setRunning(simulatedLastSentTimeMillis, simulatedLevel, simulatedState)
    }

    override fun stop() {
        holder.setServiceAlive(false)
        holder.setStopped()
    }
}
