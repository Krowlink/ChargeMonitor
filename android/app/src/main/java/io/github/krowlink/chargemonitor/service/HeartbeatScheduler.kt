package io.github.krowlink.chargemonitor.service

import android.app.AlarmManager
import android.app.PendingIntent
import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.annotation.RequiresApi

/*
 * The heartbeat alarm of the sender (docs/android.md §5 item 6; docs/architecture.md D14).
 *
 * The heartbeat must fire even when the CPU of the device sleeps, so the alarm is set with
 * `AlarmManager.setAndAllowWhileIdle()` on Android 6.0 (API 23) and newer, and with the plain
 * `AlarmManager.set()` on Android 5.0 and 5.1 (API 21 and 22), where the idle mode does not
 * exist. A handler delay or a coroutine delay must not be used for the heartbeat: both of them
 * stop while the device sleeps.
 *
 * The alarm is inexact, and the offline threshold of the receiver (three intervals) tolerates
 * the imprecision.
 *
 * The scheduler is a thin wrapper: the timing logic lives in HeartbeatScheduler and is tested
 * with a fake AlarmBackend, so that no Android device is needed for the tests.
 */

/**
 * The way an alarm is scheduled.
 */
enum class AlarmMethod {

    /** The alarm may fire while the device is in the idle mode (Android 6.0 and newer). */
    SetAllowWhileIdle,

    /** The plain alarm of Android 5.0 and 5.1. */
    Set
}

/**
 * The parts of the alarm API that depend on the version of Android.
 *
 * The functions are pure, so that the version rules can be unit tested.
 */
object AlarmApi {

    /** The first API level that knows the idle mode (Android 6.0). */
    const val MIN_SDK_ALLOW_WHILE_IDLE = 23

    /**
     * The way the alarm has to be scheduled on the given API level.
     *
     * @param sdkInt the API level of the device.
     */
    fun methodFor(sdkInt: Int): AlarmMethod =
        if (sdkInt >= MIN_SDK_ALLOW_WHILE_IDLE) AlarmMethod.SetAllowWhileIdle else AlarmMethod.Set

    /**
     * The flags of the pending intent of the alarm on the given API level.
     *
     * The pending intent is immutable on Android 6.0 and newer, so that no other application
     * can change it. On the older versions the flag does not exist.
     *
     * @param sdkInt the API level of the device.
     */
    fun pendingIntentFlags(sdkInt: Int): Int =
        if (sdkInt >= MIN_SDK_ALLOW_WHILE_IDLE) PendingIntent.FLAG_IMMUTABLE else 0
}

/**
 * The alarm behind the heartbeat, as the scheduler needs it.
 *
 * The interface is the seam that keeps the scheduler testable: the unit tests replace the
 * alarm with a fake one.
 */
interface AlarmBackend {

    /**
     * Schedules the alarm.
     *
     * @param triggerAtMillis the absolute time, in milliseconds since the epoch, at which the
     *   alarm has to fire.
     */
    fun schedule(triggerAtMillis: Long)

    /** Cancels the pending alarm. */
    fun cancel()
}

/**
 * The scheduler of the heartbeat alarm (docs/android.md §5 item 6).
 *
 * The scheduler knows only when the next alarm has to fire; how the alarm is set is the task
 * of the [AlarmBackend]. The clock is injectable, so that the tests can control it.
 *
 * @param backend the alarm of the device.
 * @param clock the clock of the scheduler; the tests replace it with a clock they control.
 * @param intervalMillis the time between two heartbeats.
 */
class HeartbeatScheduler(
    private val backend: AlarmBackend,
    private val clock: () -> Long = { System.currentTimeMillis() },
    private val intervalMillis: Long = HEARTBEAT_INTERVAL_MILLIS
) {

    /** The time of the pending alarm, or `null` when no alarm is pending. */
    var triggerAtMillis: Long? = null
        private set

    /** True while an alarm is pending. */
    var scheduled: Boolean = false
        private set

    /**
     * Arms the next alarm, about [intervalMillis] from now.
     *
     * The alarm is re-armed after every firing, so that the heartbeat repeats until the
     * sender is stopped.
     */
    fun scheduleNext() {
        val triggerAt = clock() + intervalMillis
        triggerAtMillis = triggerAt
        scheduled = true
        backend.schedule(triggerAt)
    }

    /** Cancels the pending alarm; the sender is stopped. */
    fun cancel() {
        backend.cancel()
        scheduled = false
        triggerAtMillis = null
    }

    companion object {

        /**
         * The time between two heartbeats in milliseconds (docs/architecture.md §4).
         *
         * The same value is sent in the `interval` field of the packet, in seconds.
         */
        const val HEARTBEAT_INTERVAL_MILLIS = 300_000L
    }
}

/**
 * The alarm of the device, behind [HeartbeatScheduler] (docs/android.md §5 item 6).
 *
 * The pending intent names the [HeartbeatReceiver] explicitly and is immutable, so that no
 * other application can receive the alarm or change it.
 *
 * @param context the context of the application.
 */
class AlarmManagerBackend(
    private val context: Context,
    private val sdkInt: Int = Build.VERSION.SDK_INT
) : AlarmBackend {

    /** The alarm manager of the system. */
    private val alarmManager: AlarmManager =
        context.getSystemService(Context.ALARM_SERVICE) as AlarmManager

    /** The pending intent of the heartbeat; the same instance is used for every alarm. */
    private val pendingIntent: PendingIntent by lazy { buildPendingIntent() }

    @SuppressLint("NewApi")
    override fun schedule(triggerAtMillis: Long) {
        when (AlarmApi.methodFor(sdkInt)) {
            AlarmMethod.SetAllowWhileIdle -> setAllowWhileIdle(triggerAtMillis)
            AlarmMethod.Set -> alarmManager.set(
                AlarmManager.RTC_WAKEUP,
                triggerAtMillis,
                pendingIntent
            )
        }
    }

    override fun cancel() {
        alarmManager.cancel(pendingIntent)
    }

    /**
     * Sets the alarm with the idle mode, on Android 6.0 and newer.
     *
     * The alarm may fire while the device sleeps, which is the whole point of the heartbeat.
     */
    @RequiresApi(Build.VERSION_CODES.M)
    @SuppressLint("NewApi")
    private fun setAllowWhileIdle(triggerAtMillis: Long) {
        alarmManager.setAndAllowWhileIdle(
            AlarmManager.RTC_WAKEUP,
            triggerAtMillis,
            pendingIntent
        )
    }

    /**
     * Builds the pending intent of the heartbeat.
     *
     * The intent names the receiver explicitly: the receiver is not exported, and the alarm
     * must reach this application only. The intent is immutable on Android 6.0 and newer.
     */
    private fun buildPendingIntent(): PendingIntent {
        val intent = Intent(context, HeartbeatReceiver::class.java)
            .setAction(HeartbeatReceiver.ACTION_HEARTBEAT)
        val flags = PendingIntent.FLAG_UPDATE_CURRENT or AlarmApi.pendingIntentFlags(sdkInt)
        return PendingIntent.getBroadcast(context, REQUEST_CODE, intent, flags)
    }

    companion object {

        /** The number of the request of the pending intent. */
        const val REQUEST_CODE = 1001
    }
}
