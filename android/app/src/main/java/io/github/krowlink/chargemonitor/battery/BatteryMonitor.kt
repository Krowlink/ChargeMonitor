package io.github.krowlink.chargemonitor.battery

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.BatteryManager
import androidx.core.content.ContextCompat
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow

/**
 * Watches the battery of the device (docs/android.md §5 item 5; docs/architecture.md D1).
 *
 * The monitor registers a receiver for `ACTION_BATTERY_CHANGED` at runtime. The action cannot
 * be declared in the manifest, so the receiver is registered while the flow is collected and
 * unregistered when the collection stops.
 *
 * The initial value comes from the sticky intent of the action: `registerReceiver()` returns it
 * together with the registration, so the first reading is available without waiting for a change.
 *
 * The flow is cold: every collector registers its own receiver and every collector gets the
 * current value of the battery.
 */
class BatteryMonitor(context: Context) {

    /** The application context, so that the monitor does not keep an Activity alive. */
    private val appContext = context.applicationContext

    /**
     * The readings of the battery.
     *
     * The flow emits the current reading first (from the sticky intent) and then one reading
     * for every battery broadcast. Broadcasts that carry unusable values are ignored.
     */
    fun readings(): Flow<BatteryReading> = callbackFlow {
        val receiver = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) {
                readingOf(intent)?.let { trySend(it) }
            }
        }

        // The sticky intent of ACTION_BATTERY_CHANGED is returned by registerReceiver() and
        // holds the current state of the battery.
        val sticky = ContextCompat.registerReceiver(
            appContext,
            receiver,
            IntentFilter(Intent.ACTION_BATTERY_CHANGED),
            ContextCompat.RECEIVER_NOT_EXPORTED
        )
        sticky?.let { intent -> readingOf(intent)?.let { trySend(it) } }

        awaitClose {
            appContext.unregisterReceiver(receiver)
        }
    }

    /**
     * Builds the reading of a battery broadcast.
     *
     * The level is `EXTRA_LEVEL * 100 / EXTRA_SCALE`; invalid values are ignored
     * (docs/android.md §5 item 5). The state comes from `EXTRA_STATUS`
     * (docs/protocol.md §3.1).
     */
    private fun readingOf(intent: Intent): BatteryReading? {
        val rawLevel = intent.getIntExtra(BatteryManager.EXTRA_LEVEL, -1)
        val scale = intent.getIntExtra(BatteryManager.EXTRA_SCALE, -1)
        val status = intent.getIntExtra(BatteryManager.EXTRA_STATUS, BatteryManager.BATTERY_STATUS_UNKNOWN)
        return BatteryReading.of(rawLevel, scale, status)
    }
}
