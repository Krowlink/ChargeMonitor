package io.github.krowlink.chargemonitor.service

import io.github.krowlink.chargemonitor.protocol.State
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * The state of the sender, as it is shown in the status line of the screen
 * (docs/android.md §3, §3.1).
 *
 * The service writes the state into the [SenderStatusHolder] and the screen collects it, so that
 * the two parts of the app do not need to know each other.
 */
sealed interface SenderStatus {

    /** The sender is not running. */
    data object Stopped : SenderStatus

    /**
     * The sender is running and sends packets.
     *
     * @param lastSentTimeMillis the time of the last sent packet, or `null` when nothing was
     *   sent yet.
     * @param level the battery level of the last sent packet in percent, or `null` when it is
     *   unknown.
     * @param state the charging state of the last sent packet, or `null` when it is unknown.
     */
    data class Running(
        val lastSentTimeMillis: Long?,
        val level: Int?,
        val state: State?
    ) : SenderStatus

    /** The sender is running, but there is no Wi-Fi, so nothing is sent. */
    data object WaitingForWifi : SenderStatus

    /**
     * The sender could not start.
     *
     * @param message a short reason, shown after `Error:`.
     */
    data class Error(val message: String) : SenderStatus

    /**
     * True while the sender is running, that is while the foreground service sends packets.
     *
     * The screen uses it to disable the settings fields while the service runs
     * (docs/android.md §3).
     */
    val isRunning: Boolean
        get() = this is Running || this is WaitingForWifi
}

/**
 * The process-wide holder of the sender status (docs/android.md §3.1).
 *
 * The holder is the only place where the service and the screen meet: the service writes the
 * status, the screen collects it. After the whole process was killed the holder starts as
 * [SenderStatus.Stopped], which is the documented state of a fresh process.
 *
 * The class has a [global] instance for the application. The unit tests create their own
 * instances, so that they do not depend on each other.
 */
class SenderStatusHolder {

    private val _status = MutableStateFlow<SenderStatus>(SenderStatus.Stopped)

    /** The current status of the sender. */
    val status: StateFlow<SenderStatus> = _status.asStateFlow()

    private val _serviceAlive = MutableStateFlow(false)

    /** True while the foreground service is alive. */
    val serviceAlive: StateFlow<Boolean> = _serviceAlive.asStateFlow()

    /** Replaces the current status. */
    fun setStatus(status: SenderStatus) {
        _status.value = status
    }

    /** Reports whether the foreground service is alive. */
    fun setServiceAlive(alive: Boolean) {
        _serviceAlive.value = alive
    }

    /** Reports that the sender runs and sends the given values. */
    fun setRunning(lastSentTimeMillis: Long?, level: Int?, state: State?) {
        setStatus(SenderStatus.Running(lastSentTimeMillis, level, state))
    }

    /** Reports that the sender waits for Wi-Fi. */
    fun setWaitingForWifi() {
        setStatus(SenderStatus.WaitingForWifi)
    }

    /** Reports that the sender could not start. */
    fun setError(message: String) {
        setStatus(SenderStatus.Error(message))
    }

    /** Reports that the sender is stopped. */
    fun setStopped() {
        setStatus(SenderStatus.Stopped)
    }

    /** Returns the holder to the state of a fresh process. */
    fun reset() {
        _status.value = SenderStatus.Stopped
        _serviceAlive.value = false
    }

    companion object {

        /**
         * The holder of the application process.
         *
         * The service and the screen must use the same instance, so that the screen sees the
         * status of the service.
         */
        val global = SenderStatusHolder()
    }
}
