package io.github.krowlink.chargemonitor

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.SettingsRepository
import io.github.krowlink.chargemonitor.service.StubSenderController
import io.github.krowlink.chargemonitor.theme.ChargeMonitorTheme
import io.github.krowlink.chargemonitor.ui.MainScreen
import io.github.krowlink.chargemonitor.ui.MainScreenCallbacks
import io.github.krowlink.chargemonitor.ui.MainViewModel
import io.github.krowlink.chargemonitor.ui.MainViewModelFactory

/**
 * The only activity of the app (docs/android.md §3).
 *
 * The activity does not declare `configChanges`: the system recreates it on a rotation, and the
 * [MainViewModel] keeps the draft of the form (docs/architecture.md D21).
 */
class MainActivity : ComponentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            ChargeMonitorTheme {
                val repository = remember { SettingsRepository.create(applicationContext) }

                // The real controller starts the foreground service and arrives in a later step.
                val controller = remember { StubSenderController() }

                val viewModel: MainViewModel = viewModel(
                    factory = MainViewModelFactory(repository, controller)
                )
                val state by viewModel.uiState.collectAsStateWithLifecycle()

                // The stored settings are read separately: they are needed only to show the hint
                // about the unsaved changes.
                val storedSettings by repository.settings.collectAsStateWithLifecycle(
                    initialValue = null as Settings?
                )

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
                        onStart = viewModel::onStartClicked,
                        onStop = viewModel::onStopClicked
                    )
                )
            }
        }
    }
}
