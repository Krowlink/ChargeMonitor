package io.github.krowlink.chargemonitor.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.core.app.NotificationCompat
import io.github.krowlink.chargemonitor.MainActivity
import io.github.krowlink.chargemonitor.R
import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.TargetMode

/**
 * The notification of the foreground service (docs/android.md §5 items 1 and 4).
 *
 * The notification is ongoing and shows the text `Sending battery status to <target>`, where the
 * target is the word `Broadcast` or the manual IP address. It has two actions:
 * - tapping the notification opens the app;
 * - the **Stop** action sends the stop command to the service.
 *
 * The channel is created on API 26+ with a low importance, so that the notification makes no
 * sound.
 */
object Notifications {

    /** The id of the channel of the sender (API 26+). */
    const val CHANNEL_ID = "sender"

    /** The id of the notification of the foreground service. */
    const val NOTIFICATION_ID = 1001

    /** The request code of the pending intent that opens the app. */
    private const val REQUEST_OPEN_APP = 1

    /** The request code of the pending intent that stops the sender. */
    private const val REQUEST_STOP = 2

    /**
     * Creates the channel of the notification.
     *
     * The call does nothing below API 26, where the channels do not exist.
     */
    fun createChannel(context: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) {
            return
        }
        val manager = context.getSystemService(NotificationManager::class.java) ?: return
        val channel = NotificationChannel(
            CHANNEL_ID,
            context.getString(R.string.notification_channel_name),
            NotificationManager.IMPORTANCE_LOW
        )
        channel.setShowBadge(false)
        manager.createNotificationChannel(channel)
    }

    /**
     * Builds the ongoing notification of the sender.
     *
     * @param context the context of the application.
     * @param target the target of the packets, as it is shown in the text of the notification.
     */
    fun build(context: Context, target: String): Notification {
        val builder = NotificationCompat.Builder(context, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_notify_sync)
            .setContentTitle(context.getString(R.string.notification_title))
            .setContentText(context.getString(R.string.notification_sending_to, target))
            .setOngoing(true)
            .setShowWhen(false)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setContentIntent(openAppIntent(context))
            .addAction(
                NotificationCompat.Action.Builder(
                    android.R.drawable.ic_menu_close_clear_cancel,
                    context.getString(R.string.notification_action_stop),
                    stopIntent(context)
                ).build()
            )
        return builder.build()
    }

    /**
     * The target of the packets, as it is shown in the notification.
     *
     * It is the word `Broadcast` in the automatic mode and the manual IP address otherwise.
     */
    fun targetDescription(context: Context, settings: Settings): String =
        if (settings.targetMode == TargetMode.MANUAL) {
            settings.manualIp
        } else {
            context.getString(R.string.notification_target_broadcast)
        }

    /** The pending intent that opens the app when the notification is tapped. */
    private fun openAppIntent(context: Context): PendingIntent {
        val intent = Intent(context, MainActivity::class.java)
            .setFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        return PendingIntent.getActivity(
            context,
            REQUEST_OPEN_APP,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
    }

    /**
     * The pending intent of the Stop action.
     *
     * It sends the stop command to the service itself, so that the service can stop itself.
     */
    private fun stopIntent(context: Context): PendingIntent {
        val intent = Intent(context, SenderService::class.java)
            .setAction(SenderService.ACTION_STOP)
        return PendingIntent.getService(
            context,
            REQUEST_STOP,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
    }
}
