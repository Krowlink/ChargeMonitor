package io.github.krowlink.chargemonitor.service

import android.content.Context
import android.content.Intent
import androidx.core.content.ContextCompat

/**
 * The controller that starts and stops the real foreground service
 * (docs/android.md §5 items 1 and 10).
 *
 * The start uses `ContextCompat.startForegroundService()`: on API 26+ the service must call
 * `startForeground()` within five seconds, and the helper starts a normal service on API 21..25.
 *
 * The stop sends the [SenderService.ACTION_STOP] command to the service, so that the service
 * itself clears the `running` flag and stops. The command is sent only when the service is
 * alive, so that a Stop of a stopped sender does not start the service again.
 */
class RealSenderController(
    private val context: Context,
    private val holder: SenderStatusHolder = SenderStatusHolder.global
) : SenderController {

    override fun start() {
        val intent = Intent(context, SenderService::class.java)
        ContextCompat.startForegroundService(context, intent)
    }

    override fun stop() {
        if (!holder.serviceAlive.value) {
            // The service is not alive: there is nothing to stop.
            return
        }
        val intent = Intent(context, SenderService::class.java)
            .setAction(SenderService.ACTION_STOP)
        context.startService(intent)
    }
}
