package io.github.krowlink.chargemonitor

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.SettingsRepository
import io.github.krowlink.chargemonitor.service.RealSenderController
import io.github.krowlink.chargemonitor.theme.ChargeMonitorTheme
import io.github.krowlink.chargemonitor.ui.BatteryOptimizationDialog
import io.github.krowlink.chargemonitor.ui.MainScreen
import io.github.krowlink.chargemonitor.ui.MainScreenCallbacks
import io.github.krowlink.chargemonitor.ui.MainViewModel
import io.github.krowlink.chargemonitor.ui.MainViewModelFactory
import io.github.krowlink.chargemonitor.ui.hasNotificationPermission
import io.github.krowlink.chargemonitor.ui.isIgnoringBatteryOptimizations
import io.github.krowlink.chargemonitor.ui.openBatteryOptimizationSettings
import io.github.krowlink.chargemonitor.ui.rememberNotificationPermissionRequest
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

/**
 * The only activity of the app (docs/android.md §3).
 *
 * The activity does not declare `configChanges`: the system recreates it on a rotation, and the
 * [MainViewModel] keeps the draft of the form (docs/architecture.md D21).
 *
 * The activity also owns the two permission flows of the first Start (docs/android.md §4, §5.1):
 * the notification permission of Android 13+ and the battery optimization prompt. Both are shown
 * before the sender starts, and neither of them blocks the start.
 */
class MainActivity : ComponentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            ChargeMonitorTheme {
                val repository = remember { SettingsRepository.create(applicationContext) }

                // The controller starts and stops the foreground service of the sender.
                val controller = remember { RealSenderController(applicationContext) }

                val viewModel: MainViewModel = viewModel(
                    factory = MainViewModelFactory(repository, controller)
                )
                val state by viewModel.uiState.collectAsStateWithLifecycle()

                // The stored settings are read separately: they are needed only to show the hint
                // about the unsaved changes.
                val storedSettings by repository.settings.collectAsStateWithLifecycle(
                    initialValue = null as Settings?
                )

                // The context of the activity, used by the permission flows.
                val context = LocalContext.current

                val scope = rememberCoroutineScope()

                // True while the system dialog of the notification permission is open.
                var notificationDialogOpen by remember { mutableStateOf(false) }

                // True when the notification permission was already asked in this session.
                var notificationRequested by remember { mutableStateOf(false) }

                // True when the battery prompt must be shown: it is decided on the first Start.
                var batteryPromptNeeded by remember { mutableStateOf(false) }

                // True when the battery prompt was already decided in this session, so that it
                // is shown only once.
                var batteryPromptHandled by remember { mutableStateOf(false) }

                // True while the dialog of the battery optimization is shown.
                var batteryDialogVisible by remember { mutableStateOf(false) }

                /**
                 * Shows the battery dialog when the prompt is needed and no other dialog is open.
                 *
                 * The two system dialogs must never overlap, so the battery dialog waits for the
                 * notification permission dialog to be closed.
                 */
                fun showBatteryDialogIfReady() {
                    if (batteryPromptNeeded && !notificationDialogOpen) {
                        batteryDialogVisible = true
                    }
                }

                // The launcher of the notification permission of Android 13+ (docs/android.md §3).
                val requestNotificationPermission = rememberNotificationPermissionRequest {
                    notificationDialogOpen = false
                    showBatteryDialogIfReady()
                }

                if (batteryDialogVisible) {
                    BatteryOptimizationDialog(
                        onDecline = { batteryDialogVisible = false },
                        onOpenSettings = {
                            batteryDialogVisible = false
                            context.openBatteryOptimizationSettings()
                        }
                    )
                }

                MainScreen(
                    state = state,
                    storedSettings = storedSettings,
                    callbacks = MainScreenCallbacks(
                        onNameChanged = viewModel::onNameChanged,
                        onTargetModeChanged = viewModel::onTargetModeChanged,
                        onManualIpChanged = viewModel::onManualIpChanged,
                        onPortTextChanged = viewModel::onPortTextChanged,
                        onPublicKeyChanged = viewModel::onPublicKeyTextChanged,
                        onSave = viewModel::onSave,
                        onStart = {
                            // The notification permission is asked on Android 13+ only, with the
                            // Activity Result API, and only on the first Start of the session.
                            // The answer does not change the behaviour of the app: the sender
                            // runs either way.
                            if (!notificationRequested &&
                                !context.hasNotificationPermission()
                            ) {
                                notificationRequested = true
                                notificationDialogOpen = true
                                requestNotificationPermission()
                            }

                            // The battery optimization is explained on the first Start, unless
                            // the app is already exempt or the prompt was shown before
                            // (docs/android.md §5.1). The flag is written before the dialog
                            // appears, so that the prompt is shown only once, even after a
                            // rotation of the screen.
                            //
                            // The decision is taken synchronously, so that two fast presses of
                            // Start cannot start two prompts.
                            val firstStart = !batteryPromptHandled
                            batteryPromptHandled = true
                            scope.launch {
                                val alreadyShown = repository.batteryPromptShown.first()
                                if (firstStart && !alreadyShown &&
                                    !context.isIgnoringBatteryOptimizations()
                                ) {
                                    batteryPromptNeeded = true
                                    repository.setBatteryPromptShown(true)
                                    showBatteryDialogIfReady()
                                }

                                // The sender starts right away: the prompts are shown before it,
                                // but they do not block it (docs/android.md §3, §5.1).
                                viewModel.onStartClicked()
                            }
                        },
                        onStop = viewModel::onStopClicked
                    )
                )
            }
        }
    }
}
