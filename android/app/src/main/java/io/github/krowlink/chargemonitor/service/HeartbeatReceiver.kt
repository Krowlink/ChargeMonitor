package io.github.krowlink.chargemonitor.service

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.util.Log
import androidx.core.content.ContextCompat
import io.github.krowlink.chargemonitor.data.SettingsRepository
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

/**
 * The receiver of the heartbeat alarm (docs/android.md §5 items 3 and 6;
 * docs/architecture.md D2).
 *
 * The alarm wakes the application up every five minutes, also while the device sleeps. The
 * receiver does two things:
 *
 * - it forwards the heartbeat to the service, when the service is alive, so that the current
 *   state goes to the PC;
 * - it is the watchdog: when the `running` flag is still true but the service is not alive
 *   any more, the service is started again (best effort; Android 12+ forbids the start of a
 *   foreground service from the background, and the failure is logged).
 *
 * The alarm is re-armed after every firing, as long as the `running` flag is true.
 */
class HeartbeatReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent?) {
        val appContext = context.applicationContext
        val pendingResult = goAsync()
        scope.launch {
            try {
                handleHeartbeat(appContext)
            } catch (throwable: Throwable) {
                // The receiver must never crash: the alarm would be lost then.
                Log.w(TAG, "The heartbeat failed: ${throwable.message}")
            } finally {
                pendingResult.finish()
            }
        }
    }

    /**
     * Handles one firing of the alarm.
     *
     * @param context the context of the application.
     */
    private suspend fun handleHeartbeat(context: Context) {
        val running = readRunningFlag(context)
        val alive = isServiceAlive()
        val action = Watchdog.decide(running, serviceAlive = alive)
        Log.d(TAG, "The heartbeat fired: running=$running, service alive=$alive, action=$action")
        when (action) {
            Watchdog.Action.None -> Unit
            Watchdog.Action.ForwardHeartbeat -> forwardHeartbeat(context)
            Watchdog.Action.RestartService -> restartService(context)
        }
        if (running) {
            // The heartbeat repeats until the sender is stopped.
            rearmAlarm(context)
        }
    }

    /**
     * Reads the stored `running` flag.
     *
     * The flag is the truth about the wish of the user: the sender sends only while it is
     * true.
     *
     * @param context the context of the application.
     * @return the value of the flag; `false` when the store cannot be read.
     */
    private suspend fun readRunningFlag(context: Context): Boolean =
        try {
            SettingsRepository.create(context).currentSettings().running
        } catch (throwable: Exception) {
            Log.w(TAG, "The running flag cannot be read: ${throwable.message}")
            false
        }

    /**
     * Forwards the heartbeat to the service.
     *
     * The service is alive, so it is already in the foreground: the start is allowed even on
     * Android 12+.
     *
     * @param context the context of the application.
     */
    private fun forwardHeartbeat(context: Context) {
        val intent = Intent(context, SenderService::class.java).setAction(SenderService.ACTION_HEARTBEAT)
        try {
            context.startService(intent)
        } catch (throwable: Exception) {
            Log.w(TAG, "The heartbeat cannot be forwarded: ${throwable.message}")
        }
    }

    /**
     * Starts the service again: the watchdog of the sender (docs/android.md §5 item 3).
     *
     * The start of a foreground service from the background is forbidden on Android 12+; the
     * `ForegroundServiceStartNotAllowedException` is caught and logged, and so is every other
     * failure: the receiver must never crash, and the alarm is re-armed anyway.
     *
     * @param context the context of the application.
     */
    private fun restartService(context: Context) {
        try {
            ContextCompat.startForegroundService(
                context,
                Intent(context, SenderService::class.java).setAction(SenderService.ACTION_HEARTBEAT)
            )
            Log.d(TAG, "The service is started again by the watchdog")
        } catch (failure: Exception) {
            // Every failure is logged: the receiver must never crash, and the alarm is
            // re-armed anyway.
            if (isBackgroundStartForbidden(failure)) {
                // Android 12+ forbids the start of a foreground service from the background.
                Log.w(TAG, "Android does not allow the start of the service from the background")
            } else {
                Log.w(TAG, "The service cannot be started again: ${failure.message}")
            }
        }
    }

    /**
     * Arms the next alarm.
     *
     * @param context the context of the application.
     */
    private fun rearmAlarm(context: Context) {
        try {
            HeartbeatScheduler(AlarmManagerBackend(context)).scheduleNext()
        } catch (throwable: Exception) {
            Log.w(TAG, "The alarm cannot be armed again: ${throwable.message}")
        }
    }

    /** True while the foreground service of the application is alive. */
    private fun isServiceAlive(): Boolean = SenderStatusHolder.global.serviceAlive.value

    /**
     * True when the failure is the refusal of Android to start a foreground service from the
     * background.
     *
     * The class `ForegroundServiceStartNotAllowedException` exists only on Android 12 and
     * newer, so it cannot be caught by type on the older versions: the name of the class is
     * compared instead.
     */
    private fun isBackgroundStartForbidden(failure: Throwable): Boolean =
        failure.javaClass.simpleName == "ForegroundServiceStartNotAllowedException"

    companion object {

        /** The action of the intent of the alarm. */
        const val ACTION_HEARTBEAT = "io.github.krowlink.chargemonitor.action.HEARTBEAT"

        /** The tag of the log messages of the app (docs/android.md §7). */
        const val TAG = "ChargeMonitor"

        /** The scope of the work of the receiver. */
        private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    }
}

/**
 * The decision of the watchdog (docs/android.md §5 item 3).
 *
 * The decision is pure, so that it can be unit tested without an Android device.
 */
object Watchdog {

    /** What the receiver of the alarm has to do. */
    sealed interface Action {

        /** Nothing has to be done: the sender is not running any more. */
        data object None : Action

        /** The heartbeat has to be forwarded to the alive service. */
        data object ForwardHeartbeat : Action

        /** The service has to be started again: it is not alive, but the user wants it. */
        data object RestartService : Action
    }

    /**
     * Decides what the receiver of the alarm has to do.
     *
     * @param running the value of the stored `running` flag.
     * @param serviceAlive true while the foreground service is alive.
     * @return the action of the receiver.
     */
    fun decide(running: Boolean, serviceAlive: Boolean): Action = when {
        !running -> Action.None
        serviceAlive -> Action.ForwardHeartbeat
        else -> Action.RestartService
    }
}
