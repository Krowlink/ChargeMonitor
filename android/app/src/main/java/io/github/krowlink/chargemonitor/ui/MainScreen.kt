package io.github.krowlink.chargemonitor.ui

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.krowlink.chargemonitor.R
import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.TargetMode
import io.github.krowlink.chargemonitor.service.SenderStatus
import io.github.krowlink.chargemonitor.theme.ChargeMonitorTheme

/**
 * The callbacks of the screen (docs/android.md §3).
 *
 * The screen is stateless: it only shows the [MainUiState] and reports the user actions through
 * these callbacks. The [MainViewModel] owns the draft of the form and the validation.
 */
data class MainScreenCallbacks(
    val onNameChanged: (String) -> Unit = {},
    val onTargetModeChanged: (TargetMode) -> Unit = {},
    val onManualIpChanged: (String) -> Unit = {},
    val onPortTextChanged: (String) -> Unit = {},
    val onPublicKeyChanged: (String) -> Unit = {},
    val onSave: () -> Unit = {},
    val onStart: () -> Unit = {},
    val onStop: () -> Unit = {}
)

/**
 * The one screen of the app (docs/android.md §3; docs/architecture.md D21).
 *
 * The layout follows the current orientation: in the portrait it is a single vertically
 * scrollable column, in the landscape two panes side by side, each vertically scrollable:
 * the settings on the left, the status and the buttons on the right.
 *
 * The window insets are handled by the [Scaffold] and by [Modifier.imePadding], so that no
 * content is hidden under the system bars or under the keyboard.
 *
 * @param state the state of the screen, produced by the [MainViewModel].
 * @param callbacks the user actions of the screen.
 * @param storedSettings the settings that are currently stored, or `null` while they are read.
 *   They are used only to show the hint about the unsaved changes.
 */
@Composable
fun MainScreen(
    state: MainUiState,
    callbacks: MainScreenCallbacks,
    storedSettings: Settings? = null,
    modifier: Modifier = Modifier
) {
    val configuration = LocalConfiguration.current
    val landscape = configuration.orientation == Configuration.ORIENTATION_LANDSCAPE

    Scaffold(
        modifier = modifier.fillMaxSize(),
        contentWindowInsets = WindowInsets.safeDrawing
    ) { innerPadding ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .imePadding()
        ) {
            if (landscape) {
                LandscapeLayout(state, callbacks, storedSettings)
            } else {
                PortraitLayout(state, callbacks, storedSettings)
            }
        }
    }
}

/**
 * The portrait layout: one vertically scrollable column (docs/android.md §3).
 *
 * The order of the elements is the same as in the landscape: the settings first, then the
 * buttons, then the status.
 */
@Composable
private fun PortraitLayout(
    state: MainUiState,
    callbacks: MainScreenCallbacks,
    storedSettings: Settings?
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Title()
        SettingsPane(state, callbacks)
        ActionPane(state, callbacks, storedSettings)
        Spacer(modifier = Modifier.height(8.dp))
    }
}

/**
 * The landscape layout: two panes side by side (docs/android.md §3).
 *
 * The settings are on the left, the status and the buttons on the right. Both panes scroll
 * on their own, so that every control stays reachable with the keyboard open.
 */
@Composable
private fun LandscapeLayout(
    state: MainUiState,
    callbacks: MainScreenCallbacks,
    storedSettings: Settings?
) {
    Row(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 16.dp, vertical = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(16.dp)
    ) {
        Column(
            modifier = Modifier
                .weight(1f)
                .fillMaxHeight()
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Title()
            SettingsPane(state, callbacks)
            Spacer(modifier = Modifier.height(8.dp))
        }

        Column(
            modifier = Modifier
                .weight(1f)
                .fillMaxHeight()
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            ActionPane(state, callbacks, storedSettings)
            Spacer(modifier = Modifier.height(8.dp))
        }
    }
}

/** The name of the app, shown at the top of the screen. */
@Composable
private fun Title() {
    Text(
        text = stringResource(R.string.app_name),
        style = MaterialTheme.typography.headlineSmall
    )
}

/** The settings pane: the fields the user fills in (docs/android.md §3). */
@Composable
private fun SettingsPane(state: MainUiState, callbacks: MainScreenCallbacks) {
    DeviceNameField(state, callbacks)
    TargetModeField(state, callbacks)
    ManualIpField(state, callbacks)
    PortField(state, callbacks)
    PublicKeyField(state, callbacks)
}

/** The action pane: the buttons, the status line and the device id (docs/android.md §3). */
@Composable
private fun ActionPane(
    state: MainUiState,
    callbacks: MainScreenCallbacks,
    storedSettings: Settings?
) {
    HorizontalDivider(modifier = Modifier.padding(vertical = 4.dp))

    ActionButtons(state, callbacks)

    if (storedSettings != null && hasUnsavedChanges(storedSettings, state)) {
        Text(
            text = stringResource(R.string.hint_unsaved_changes),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.error
        )
    }

    StatusLine(state)
    DeviceIdLine(state)
}

/** The device name field: required, 1..32 characters (docs/android.md §3). */
@Composable
private fun DeviceNameField(state: MainUiState, callbacks: MainScreenCallbacks) {
    OutlinedTextField(
        value = state.name,
        onValueChange = callbacks.onNameChanged,
        label = { Text(stringResource(R.string.label_device_name)) },
        singleLine = true,
        isError = state.nameError != null,
        enabled = state.fieldsEnabled,
        modifier = Modifier.fillMaxWidth()
    )
    FieldError(state.nameError)
}

/** The target mode radio buttons: broadcast (auto) or manual IP (docs/android.md §3). */
@Composable
private fun TargetModeField(state: MainUiState, callbacks: MainScreenCallbacks) {
    Text(
        text = stringResource(R.string.label_target_mode),
        style = MaterialTheme.typography.labelLarge
    )
    Column(modifier = Modifier.selectableGroup()) {
        TargetModeOption(
            label = stringResource(R.string.target_mode_broadcast),
            selected = state.targetMode == TargetMode.AUTO,
            enabled = state.fieldsEnabled,
            onSelected = { callbacks.onTargetModeChanged(TargetMode.AUTO) }
        )
        TargetModeOption(
            label = stringResource(R.string.target_mode_manual),
            selected = state.targetMode == TargetMode.MANUAL,
            enabled = state.fieldsEnabled,
            onSelected = { callbacks.onTargetModeChanged(TargetMode.MANUAL) }
        )
    }
}

/** One radio button with its label. */
@Composable
private fun TargetModeOption(
    label: String,
    selected: Boolean,
    enabled: Boolean,
    onSelected: () -> Unit
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .selectable(
                selected = selected,
                enabled = enabled,
                role = Role.RadioButton,
                onClick = onSelected
            ),
        verticalAlignment = Alignment.CenterVertically
    ) {
        RadioButton(selected = selected, onClick = null, enabled = enabled)
        Text(
            text = label,
            style = MaterialTheme.typography.bodyLarge,
            modifier = Modifier.padding(start = 8.dp)
        )
    }
}

/** The manual IP field: enabled only in the manual mode (docs/android.md §3). */
@Composable
private fun ManualIpField(state: MainUiState, callbacks: MainScreenCallbacks) {
    OutlinedTextField(
        value = state.manualIp,
        onValueChange = callbacks.onManualIpChanged,
        label = { Text(stringResource(R.string.label_manual_ip)) },
        singleLine = true,
        isError = state.manualIpError != null,
        enabled = state.manualIpEnabled,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Text),
        modifier = Modifier.fillMaxWidth()
    )
    FieldError(state.manualIpError)
}

/** The UDP port field: a number between 1024 and 65535 (docs/android.md §3). */
@Composable
private fun PortField(state: MainUiState, callbacks: MainScreenCallbacks) {
    OutlinedTextField(
        value = state.portText,
        onValueChange = callbacks.onPortTextChanged,
        label = { Text(stringResource(R.string.label_udp_port)) },
        singleLine = true,
        isError = state.portError != null,
        enabled = state.fieldsEnabled,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
        modifier = Modifier.fillMaxWidth()
    )
    FieldError(state.portError)
}

/** The public key field and the fingerprint of a valid key (docs/android.md §3). */
@Composable
private fun PublicKeyField(state: MainUiState, callbacks: MainScreenCallbacks) {
    OutlinedTextField(
        value = state.publicKeyText,
        onValueChange = callbacks.onPublicKeyChanged,
        label = { Text(stringResource(R.string.label_public_key)) },
        minLines = 3,
        isError = state.publicKeyError != null,
        enabled = state.fieldsEnabled,
        textStyle = MaterialTheme.typography.bodyMedium.copy(fontFamily = FontFamily.Monospace),
        modifier = Modifier.fillMaxWidth()
    )
    FieldError(state.publicKeyError)
    state.fingerprint?.let { fingerprint ->
        Text(
            text = stringResource(R.string.fingerprint_of, fingerprint),
            style = MaterialTheme.typography.bodySmall,
            modifier = Modifier.padding(start = 4.dp)
        )
    }
}

/** The Save button and the Start / Stop toggle button (docs/android.md §3). */
@Composable
private fun ActionButtons(state: MainUiState, callbacks: MainScreenCallbacks) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Button(
            onClick = callbacks.onSave,
            enabled = state.canSave,
            modifier = Modifier.weight(1f)
        ) {
            Text(stringResource(R.string.action_save))
        }
        Button(
            onClick = if (state.serviceAlive) callbacks.onStop else callbacks.onStart,
            enabled = if (state.serviceAlive) state.canStop else state.canStart,
            modifier = Modifier.weight(1f)
        ) {
            Text(
                stringResource(
                    if (state.serviceAlive) R.string.action_stop else R.string.action_start
                )
            )
        }
    }
}

/** The status line (docs/android.md §3). */
@Composable
private fun StatusLine(state: MainUiState) {
    Column(modifier = Modifier.fillMaxWidth()) {
        Text(
            text = stringResource(R.string.label_status),
            style = MaterialTheme.typography.labelLarge
        )
        Text(
            text = statusText(state),
            style = MaterialTheme.typography.bodyLarge
        )
    }
}

/**
 * The text of the status line, built from the resources.
 *
 * The texts are `Stopped`, `Running · last sent 14:02 · 73 %`, `Waiting for Wi-Fi` and
 * `Error: <short reason>` (docs/android.md §3). The parts that are unknown are left out, so that
 * the line never shows an empty time or an empty level.
 */
@Composable
private fun statusText(state: MainUiState): String = when (val status = state.senderStatus) {
    SenderStatus.Stopped -> stringResource(R.string.status_stopped)
    SenderStatus.WaitingForWifi -> stringResource(R.string.status_waiting_for_wifi)
    is SenderStatus.Error -> stringResource(R.string.status_error, status.message)
    is SenderStatus.Running -> {
        var text = stringResource(R.string.status_running)
        status.lastSentTimeMillis?.let {
            text += stringResource(
                R.string.status_running_last_sent,
                MainUiState.formatTime(it)
            )
        }
        status.level?.let {
            text += stringResource(R.string.status_running_level, it)
        }
        text
    }
}

/** The read-only short device id (docs/android.md §3). */
@Composable
private fun DeviceIdLine(state: MainUiState) {
    Column(modifier = Modifier.fillMaxWidth()) {
        Text(
            text = stringResource(R.string.label_device_id),
            style = MaterialTheme.typography.labelLarge
        )
        Text(
            text = state.deviceId,
            style = MaterialTheme.typography.bodyLarge
        )
    }
}

/** The inline error of a field, or nothing when the field is valid. */
@Composable
private fun FieldError(error: String?) {
    if (error != null) {
        Text(
            text = error,
            color = MaterialTheme.colorScheme.error,
            style = MaterialTheme.typography.bodySmall
        )
    }
}

/**
 * True when the draft of the form differs from the stored settings.
 *
 * The hint about the unsaved changes is shown then, so that the user knows that the stored
 * settings, and not the draft, are used when the sender starts.
 */
fun hasUnsavedChanges(stored: Settings, state: MainUiState): Boolean {
    // The manual IP is stored only in the manual mode, exactly as the ViewModel saves it.
    val savedManualIp = if (state.targetMode == TargetMode.MANUAL) state.manualIp.trim() else ""
    return stored.name != state.name.trim() ||
        stored.targetMode != state.targetMode ||
        stored.manualIp != savedManualIp ||
        stored.udpPort != state.portText.trim().toIntOrNull() ||
        stored.publicKey != state.publicKeyText.trim()
}

/** The preview of the screen while the sender is stopped. */
@Preview(showBackground = true)
@Composable
private fun MainScreenStoppedPreview() {
    ChargeMonitorTheme {
        MainScreen(
            state = MainUiState(
                name = "Pixel 7",
                targetMode = TargetMode.AUTO,
                manualIp = "",
                portText = "8888",
                publicKeyText = "",
                deviceId = "A1B2C3D4",
                senderStatus = SenderStatus.Stopped,
                statusText = MainUiState.STATUS_STOPPED,
                serviceAlive = false,
                canStart = true
            ),
            callbacks = MainScreenCallbacks()
        )
    }
}

/** The preview of the screen while the sender runs: the fields are read only. */
@Preview(showBackground = true)
@Composable
private fun MainScreenRunningPreview() {
    ChargeMonitorTheme {
        val status = SenderStatus.Running(
            lastSentTimeMillis = 1700000000000L,
            level = 73,
            state = null
        )
        MainScreen(
            state = MainUiState(
                name = "Pixel 7",
                targetMode = TargetMode.MANUAL,
                manualIp = "192.168.1.20",
                portText = "8888",
                publicKeyText = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
                deviceId = "A1B2C3D4",
                senderStatus = status,
                statusText = MainUiState.statusTextOf(status),
                serviceAlive = true,
                canStart = false
            ),
            callbacks = MainScreenCallbacks()
        )
    }
}
