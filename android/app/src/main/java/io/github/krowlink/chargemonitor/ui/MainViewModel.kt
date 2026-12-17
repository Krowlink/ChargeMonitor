package io.github.krowlink.chargemonitor.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.SettingsRepository
import io.github.krowlink.chargemonitor.data.TargetMode
import io.github.krowlink.chargemonitor.protocol.Fingerprint
import io.github.krowlink.chargemonitor.protocol.Validation
import io.github.krowlink.chargemonitor.protocol.ValidationResult
import io.github.krowlink.chargemonitor.service.SenderController
import io.github.krowlink.chargemonitor.service.SenderStatus
import io.github.krowlink.chargemonitor.service.SenderStatusHolder
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * The ViewModel of the screen (docs/android.md §3, §3.1; docs/architecture.md D21).
 *
 * The ViewModel holds the form draft, so that the input of the user survives a rotation. It
 * reads the stored settings from the [SettingsRepository], validates the draft while the user
 * types, stores the valid settings on Save and starts or stops the service through the
 * [SenderController].
 *
 * The status line comes from the [SenderStatusHolder], which the service updates.
 */
class MainViewModel(
    private val repository: SettingsRepository,
    private val controller: SenderController,
    private val holder: SenderStatusHolder = SenderStatusHolder.global
) : ViewModel() {

    private val _uiState = MutableStateFlow(MainUiState())

    /** The state of the screen, read by the Compose screen. */
    val uiState: StateFlow<MainUiState> = _uiState.asStateFlow()

    /** The stored settings, used to decide whether the sender may start. */
    private var storedSettings: Settings? = null

    /** True once the form draft was filled with the stored settings. */
    private var draftLoaded = false

    /** True once the stored `running` flag was checked against the alive service. */
    private var reconciled = false

    init {
        viewModelScope.launch {
            repository.settings.collect { settings ->
                storedSettings = settings
                if (!draftLoaded) {
                    draftLoaded = true
                    _uiState.update { current ->
                        current.copy(
                            name = settings.name,
                            targetMode = settings.targetMode,
                            manualIp = settings.manualIp,
                            portText = settings.udpPort.toString(),
                            publicKeyText = settings.publicKey,
                            deviceId = settings.uid.take(DEVICE_ID_CHARS)
                        ).validated()
                    }
                }
                reconcileRunningFlag(settings)
                updateCanStart()
            }
        }
        viewModelScope.launch {
            holder.status.collect { status ->
                _uiState.update { current ->
                    current.copy(
                        senderStatus = status,
                        statusText = MainUiState.statusTextOf(status)
                    )
                }
                updateCanStart()
            }
        }
        viewModelScope.launch {
            holder.serviceAlive.collect { alive ->
                _uiState.update { current -> current.copy(serviceAlive = alive) }
                updateCanStart()
            }
        }
    }

    /** The user changed the device name. */
    fun onNameChanged(value: String) {
        updateDraft { it.copy(name = value) }
    }

    /** The user changed the target mode. */
    fun onTargetModeChanged(mode: TargetMode) {
        updateDraft { it.copy(targetMode = mode) }
    }

    /** The user changed the manual IP address. */
    fun onManualIpChanged(value: String) {
        updateDraft { it.copy(manualIp = value) }
    }

    /** The user changed the UDP port. */
    fun onPortTextChanged(value: String) {
        updateDraft { it.copy(portText = value) }
    }

    /** The user changed the public key. */
    fun onPublicKeyTextChanged(value: String) {
        updateDraft { it.copy(publicKeyText = value) }
    }

    /**
     * Stores the settings of the draft.
     *
     * Invalid values are not stored: the errors stay visible in the fields (docs/android.md §3).
     */
    fun onSave() {
        val state = _uiState.value
        if (!state.canSave) {
            return
        }
        val port = state.portText.trim().toIntOrNull() ?: return
        viewModelScope.launch {
            repository.save(
                name = state.name,
                targetMode = state.targetMode,
                manualIp = if (state.targetMode == TargetMode.MANUAL) state.manualIp.trim() else "",
                udpPort = port,
                publicKey = state.publicKeyText.trim()
            )
        }
    }

    /**
     * The user pressed Start.
     *
     * The sender starts only when the stored settings are valid and the sender does not run
     * already (docs/android.md §3).
     */
    fun onStartClicked() {
        if (!_uiState.value.canStart) {
            return
        }
        controller.start()
    }

    /** The user pressed Stop. */
    fun onStopClicked() {
        controller.stop()
    }

    /**
     * Checks the stored `running` flag against the alive service (docs/android.md §5 item 3).
     *
     * When the app is opened and the flag is true while the service is not alive, the flag is
     * cleared and the screen shows `Stopped`: the sender does not run any more and it is not
     * started silently.
     *
     * The check is done only once, when the screen reads the stored settings for the first time.
     */
    private fun reconcileRunningFlag(settings: Settings) {
        if (reconciled) {
            return
        }
        reconciled = true
        if (!Reconciliation.needsFlagClear(settings.running, holder.serviceAlive.value)) {
            return
        }
        viewModelScope.launch {
            repository.setRunning(false)
            holder.setStopped()
        }
    }

    /** Applies a change of the draft and validates it again. */
    private fun updateDraft(change: (MainUiState) -> MainUiState) {
        _uiState.update { current -> change(current).validated() }
    }

    /** Recomputes the flag that enables the Start button. */
    private fun updateCanStart() {
        val valid = storedSettings?.let { isValid(it) } == true
        _uiState.update { current ->
            current.copy(canStart = valid && !current.serviceAlive)
        }
    }

    /** Validates the draft again and refreshes the derived values. */
    private fun MainUiState.validated(): MainUiState {
        val result = validate(name, targetMode, manualIp, portText, publicKeyText)
        return copy(
            nameError = result.nameError,
            manualIpError = result.manualIpError,
            portError = result.portError,
            publicKeyError = result.publicKeyError,
            fingerprint = result.fingerprint
        )
    }

    companion object {

        /** The number of characters of the device id that are shown for reference. */
        const val DEVICE_ID_CHARS = 8

        /** The message of a port that is not a number. */
        const val PORT_NOT_A_NUMBER = "Port must be a number"

        /**
         * The result of the validation of the draft.
         *
         * @param port the parsed port, or `null` when the text is not a number.
         */
        data class ValidationOutcome(
            val nameError: String?,
            val manualIpError: String?,
            val portError: String?,
            val publicKeyError: String?,
            val fingerprint: String?,
            val port: Int?
        )

        /**
         * Validates the draft with the shared validation rules (docs/android.md §3).
         *
         * The manual IP is only checked in the manual mode, because it is unused in the
         * broadcast mode.
         */
        fun validate(
            name: String,
            targetMode: TargetMode,
            manualIp: String,
            portText: String,
            publicKeyText: String
        ): ValidationOutcome {
            val nameError = messageOf(Validation.validateName(name))
            val manualIpError = if (targetMode == TargetMode.MANUAL) {
                messageOf(Validation.validateIpv4(manualIp.trim()))
            } else {
                null
            }
            val port = portText.trim().toIntOrNull()
            val portError = when {
                port == null -> PORT_NOT_A_NUMBER
                else -> messageOf(Validation.validatePort(port))
            }
            val keyError = messageOf(Validation.validatePublicKey(publicKeyText))
            val fingerprint = if (keyError == null && publicKeyText.isNotBlank()) {
                Validation.decodePublicKey(publicKeyText)?.let { Fingerprint.of(it) }
            } else {
                null
            }
            return ValidationOutcome(
                nameError = nameError,
                manualIpError = manualIpError,
                portError = portError,
                publicKeyError = keyError,
                fingerprint = fingerprint,
                port = port
            )
        }

        /** True when the stored settings are good enough to start the sender. */
        fun isValid(settings: Settings): Boolean {
            if (!Validation.validateName(settings.name).isValid) {
                return false
            }
            if (!Validation.validatePort(settings.udpPort).isValid) {
                return false
            }
            if (!Validation.validatePublicKey(settings.publicKey).isValid) {
                return false
            }
            if (settings.targetMode == TargetMode.MANUAL &&
                !Validation.validateIpv4(settings.manualIp).isValid
            ) {
                return false
            }
            return true
        }

        /** The message of an invalid result, or `null` when the value is valid. */
        private fun messageOf(result: ValidationResult): String? =
            (result as? ValidationResult.Invalid)?.message
    }
}

/**
 * The reconciliation of the stored `running` flag when the app is opened
 * (docs/android.md §5 item 3).
 *
 * The rule is pure, so that it can be unit tested without an Android device.
 */
object Reconciliation {

    /**
     * True when the stored `running` flag must be cleared.
     *
     * The flag is cleared when it is true while the service is not alive: the sender was
     * stopped, or the process was killed and the service was not restarted.
     */
    fun needsFlagClear(storedRunning: Boolean, serviceAlive: Boolean): Boolean =
        storedRunning && !serviceAlive
}

/**
 * The factory of the [MainViewModel] (docs/android.md §3.1).
 *
 * The ViewModel needs the settings repository and the sender controller, so it cannot be
 * created by the default factory of the framework.
 */
class MainViewModelFactory(
    private val repository: SettingsRepository,
    private val controller: SenderController,
    private val holder: SenderStatusHolder = SenderStatusHolder.global
) : ViewModelProvider.Factory {

    override fun <T : ViewModel> create(modelClass: Class<T>): T {
        if (modelClass.isAssignableFrom(MainViewModel::class.java)) {
            @Suppress("UNCHECKED_CAST")
            return MainViewModel(repository, controller, holder) as T
        }
        throw IllegalArgumentException("Unknown ViewModel class: ${modelClass.name}")
    }
}
