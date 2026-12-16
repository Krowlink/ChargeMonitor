package io.github.krowlink.chargemonitor.ui

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.PowerManager
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.res.stringResource
import androidx.core.content.ContextCompat
import io.github.krowlink.chargemonitor.R

/**
 * The permission flows of the app (docs/android.md §3, §4, §5.1).
 *
 * Two prompts happen on the first Start:
 * - the notification permission on Android 13+ (API 33), asked with the Activity Result API;
 * - the battery optimization, explained by a dialog of the app before the system screen is
 *   opened. The user may decline it.
 *
 * Neither prompt blocks the start: the sender starts in both cases.
 */

/**
 * True when the app may post notifications.
 *
 * Before Android 13 the permission does not exist, so the answer is always yes.
 */
fun Context.hasNotificationPermission(): Boolean =
    Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
        ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) ==
        PackageManager.PERMISSION_GRANTED

/**
 * True when the app is already exempt from the battery optimizations.
 *
 * The exemption exists from Android 6 (API 23) on; on the older versions there is nothing to
 * ask for, so the answer is yes and no prompt is shown.
 */
fun Context.isIgnoringBatteryOptimizations(): Boolean {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.M) {
        return true
    }
    val powerManager = getSystemService(Context.POWER_SERVICE) as? PowerManager ?: return false
    return powerManager.isIgnoringBatteryOptimizations(packageName)
}

/**
 * Opens the system screen that asks for the exemption from the battery optimizations.
 *
 * The direct request (`ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS`) is used first; when the
 * system does not offer it, the list of the apps is opened
 * (`ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS`).
 *
 * @return true when a system screen was opened.
 */
fun Context.openBatteryOptimizationSettings(): Boolean {
    val request = Intent(
        Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
        Uri.parse("package:$packageName")
    )
    if (startActivitySafely(request)) {
        return true
    }
    return startActivitySafely(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS))
}

/**
 * Starts an intent and reports whether the system could show it.
 *
 * The intent is not resolved before it is started, because the package visibility rules of
 * Android 11+ hide the system screens from the queries of an app; the failure is reported by
 * the [ActivityNotFoundException] instead.
 */
private fun Context.startActivitySafely(intent: Intent): Boolean = try {
    startActivity(intent)
    true
} catch (error: ActivityNotFoundException) {
    false
}

/**
 * A launcher that asks for the notification permission with the Activity Result API.
 *
 * The returned function does nothing on Android 12 and older, where the permission does not
 * exist. The answer of the user is not waited for: the sender starts either way
 * (docs/android.md §3).
 *
 * @param onResult called when the system dialog is closed, with or without the permission.
 */
@Composable
fun rememberNotificationPermissionRequest(onResult: () -> Unit = {}): () -> Unit {
    val currentOnResult by rememberUpdatedState(onResult)
    val launcher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { currentOnResult() }
    return remember {
        {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                launcher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }
}

/**
 * The explanation of the battery optimization problem (docs/android.md §5.1).
 *
 * The user may decline: the dialog is then simply closed, and the sender runs anyway.
 *
 * @param onDecline the user closed the dialog without opening the system screen.
 * @param onOpenSettings the user agreed to open the system screen.
 */
@Composable
fun BatteryOptimizationDialog(
    onDecline: () -> Unit,
    onOpenSettings: () -> Unit
) {
    AlertDialog(
        onDismissRequest = onDecline,
        title = { Text(stringResource(R.string.battery_prompt_title)) },
        text = { Text(stringResource(R.string.battery_prompt_message)) },
        confirmButton = {
            TextButton(onClick = onOpenSettings) {
                Text(stringResource(R.string.action_open_battery_settings))
            }
        },
        dismissButton = {
            TextButton(onClick = onDecline) {
                Text(stringResource(R.string.action_dismiss_battery_prompt))
            }
        }
    )
}
