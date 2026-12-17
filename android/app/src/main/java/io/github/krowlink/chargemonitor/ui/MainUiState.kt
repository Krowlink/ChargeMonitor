package io.github.krowlink.chargemonitor.ui

import io.github.krowlink.chargemonitor.data.TargetMode
import io.github.krowlink.chargemonitor.service.SenderStatus
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * The state of the screen (docs/android.md §3, §3.1).
 *
 * The state holds the form draft with the values the user typed, the validation errors of the
 * fields, the fingerprint of the public key and the text of the status line. It is produced by
 * the [MainViewModel] and read by the Compose screen.
 */
data class MainUiState(

    /** The device name the user typed. */
    val name: String = "",

    /** The selected target mode: broadcast (auto) or a manual IP. */
    val targetMode: TargetMode = TargetMode.AUTO,

    /** The manual IPv4 address the user typed. */
    val manualIp: String = "",

    /** The UDP port the user typed, as it is shown in the field. */
    val portText: String = "8888",

    /** The public key the user typed, in base64. */
    val publicKeyText: String = "",

    /** The error of the name field, or `null` when the name is valid. */
    val nameError: String? = null,

    /** The error of the manual IP field, or `null` when the address is valid. */
    val manualIpError: String? = null,

    /** The error of the port field, or `null` when the port is valid. */
    val portError: String? = null,

    /** The error of the public key field, or `null` when the key is valid. */
    val publicKeyError: String? = null,

    /** The fingerprint of the public key, or `null` when there is no valid key. */
    val fingerprint: String? = null,

    /** The short device id shown for reference. */
    val deviceId: String = "",

    /** The status of the sender, as it is shown in the status line. */
    val senderStatus: SenderStatus = SenderStatus.Stopped,

    /** The text of the status line. */
    val statusText: String = STATUS_STOPPED,

    /**
     * True while the foreground service is alive.
     *
     * The button of the screen and the state of the fields follow this flag and not the type of
     * [senderStatus]: an [SenderStatus.Error] that is published while the service keeps running
     * must not enable the fields and must not turn the Stop button into a Start button.
     */
    val serviceAlive: Boolean = false,

    /**
     * True when the Start button is enabled.
     *
     * The Start button depends on the STORED settings, not on the draft: the user must save the
     * settings first (docs/android.md §3).
     */
    val canStart: Boolean = false
) {

    /** True while the sender runs: the settings fields are then read only. */
    val fieldsEnabled: Boolean
        get() = !serviceAlive

    /** True when the manual IP field is editable: only in the manual mode. */
    val manualIpEnabled: Boolean
        get() = targetMode == TargetMode.MANUAL && fieldsEnabled

    /** True when the entered values are valid and can be stored. */
    val canSave: Boolean
        get() = fieldsEnabled &&
            nameError == null &&
            portError == null &&
            publicKeyError == null &&
            (targetMode != TargetMode.MANUAL || manualIpError == null)

    /** True when the Stop button is enabled: the sender runs. */
    val canStop: Boolean
        get() = serviceAlive

    companion object {

        /** The status line of a stopped sender. */
        const val STATUS_STOPPED = "Stopped"

        /** The status line while the sender waits for Wi-Fi. */
        const val STATUS_WAITING_FOR_WIFI = "Waiting for Wi-Fi"

        /** The prefix of the status line of a failed start. */
        const val STATUS_ERROR_PREFIX = "Error: "

        /** The prefix of the status line of a running sender. */
        const val STATUS_RUNNING = "Running"

        /** The text before the time of the last sent packet. */
        const val STATUS_RUNNING_LAST_SENT = " · last sent "

        /** The separator between the parts of the status line of a running sender. */
        const val STATUS_RUNNING_SEPARATOR = " · "

        /** The suffix of the level of a running sender. */
        const val STATUS_RUNNING_LEVEL_SUFFIX = " %"

        /** The pattern of the time of the last sent packet. */
        const val TIME_PATTERN = "HH:mm"

        /**
         * The text of the status line for a status (docs/android.md §3).
         *
         * The texts are `Stopped`, `Running · last sent 14:02 · 73 %`, `Waiting for Wi-Fi` and
         * `Error: <short reason>`.
         */
        fun statusTextOf(status: SenderStatus): String = when (status) {
            SenderStatus.Stopped -> STATUS_STOPPED
            SenderStatus.WaitingForWifi -> STATUS_WAITING_FOR_WIFI
            is SenderStatus.Error -> STATUS_ERROR_PREFIX + status.message
            is SenderStatus.Running -> runningText(status)
        }

        /**
         * The text of a running sender.
         *
         * The parts that are unknown are left out, so that the line never shows an empty time or
         * an empty level.
         */
        private fun runningText(status: SenderStatus.Running): String {
            var text = STATUS_RUNNING
            status.lastSentTimeMillis?.let { text += STATUS_RUNNING_LAST_SENT + formatTime(it) }
            status.level?.let { text += STATUS_RUNNING_SEPARATOR + "$it$STATUS_RUNNING_LEVEL_SUFFIX" }
            return text
        }

        /** Formats the time of the last sent packet as `HH:mm` in the local time zone. */
        fun formatTime(timeMillis: Long): String =
            SimpleDateFormat(TIME_PATTERN, Locale.getDefault()).format(Date(timeMillis))
    }
}
