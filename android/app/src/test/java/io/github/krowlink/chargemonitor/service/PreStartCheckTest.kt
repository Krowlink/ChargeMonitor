package io.github.krowlink.chargemonitor.service

import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.TargetMode
import io.github.krowlink.chargemonitor.protocol.State
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * Tests of the checks that run before the sender starts (docs/android.md §5 item 2;
 * docs/architecture.md D20).
 *
 * The check is pure, so the tests need no Android device. A stored public key that is invalid
 * always stops the start: the sender never falls back to plaintext.
 */
class PreStartCheckTest {

    /** A valid public key: the base64 of 32 bytes. */
    private val validKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

    /** The stored settings with the given changes. */
    private fun settings(
        targetMode: TargetMode = TargetMode.AUTO,
        manualIp: String = "",
        udpPort: Int = 8888,
        publicKey: String = ""
    ) = Settings(
        uid = "00000000-0000-0000-0000-000000000000",
        name = "Test phone",
        targetMode = targetMode,
        manualIp = manualIp,
        udpPort = udpPort,
        publicKey = publicKey,
        running = false
    )

    @Test
    fun theDefaultSettingsAreGoodEnough() {
        assertEquals(PreStartCheck.Result.Ok, PreStartCheck.check(settings()))
    }

    @Test
    fun aValidKeyIsAccepted() {
        assertEquals(
            PreStartCheck.Result.Ok,
            PreStartCheck.check(settings(publicKey = validKey))
        )
    }

    @Test
    fun anInvalidKeyStopsTheStart() {
        val result = PreStartCheck.check(settings(publicKey = "not base64!!"))

        assertEquals(
            PreStartCheck.Result.Invalid(PreStartCheck.REASON_INVALID_PUBLIC_KEY),
            result
        )
    }

    @Test
    fun aKeyOfTheWrongLengthStopsTheStart() {
        val result = PreStartCheck.check(settings(publicKey = "AAAA"))

        assertEquals(
            PreStartCheck.Result.Invalid(PreStartCheck.REASON_INVALID_PUBLIC_KEY),
            result
        )
    }

    @Test
    fun theKeyIsCheckedBeforeTheOtherValues() {
        val result = PreStartCheck.check(
            settings(targetMode = TargetMode.MANUAL, manualIp = "not-an-ip", publicKey = "!")
        )

        assertEquals(
            PreStartCheck.Result.Invalid(PreStartCheck.REASON_INVALID_PUBLIC_KEY),
            result
        )
    }

    @Test
    fun anInvalidManualIpStopsTheStart() {
        val result = PreStartCheck.check(
            settings(targetMode = TargetMode.MANUAL, manualIp = "not-an-ip")
        )

        assertEquals(
            PreStartCheck.Result.Invalid(PreStartCheck.REASON_INVALID_IP),
            result
        )
    }

    @Test
    fun theManualIpIsNotCheckedInTheBroadcastMode() {
        assertEquals(
            PreStartCheck.Result.Ok,
            PreStartCheck.check(settings(targetMode = TargetMode.AUTO, manualIp = "not-an-ip"))
        )
    }

    @Test
    fun aValidManualIpIsAccepted() {
        assertEquals(
            PreStartCheck.Result.Ok,
            PreStartCheck.check(
                settings(targetMode = TargetMode.MANUAL, manualIp = "192.168.1.42")
            )
        )
    }

    @Test
    fun anInvalidPortStopsTheStart() {
        val result = PreStartCheck.check(settings(udpPort = 80))

        assertEquals(
            PreStartCheck.Result.Invalid(PreStartCheck.REASON_INVALID_PORT),
            result
        )
    }
}

/**
 * Tests of the status of the sender after the service was destroyed.
 *
 * An error that was reported because of a failed start stays visible: the user must see why the
 * sender did not start.
 */
class StatusAfterDestroyTest {

    @Test
    fun anErrorStaysVisible() {
        assertEquals(
            SenderStatus.Error("Invalid public key"),
            statusAfterDestroy(SenderStatus.Error("Invalid public key"))
        )
    }

    @Test
    fun aRunningSenderBecomesStopped() {
        assertEquals(
            SenderStatus.Stopped,
            statusAfterDestroy(SenderStatus.Running(1_000L, 73, State.CHARGING))
        )
    }

    @Test
    fun aStoppedSenderStaysStopped() {
        assertEquals(SenderStatus.Stopped, statusAfterDestroy(SenderStatus.Stopped))
    }

    @Test
    fun aWaitingSenderBecomesStopped() {
        assertEquals(SenderStatus.Stopped, statusAfterDestroy(SenderStatus.WaitingForWifi))
    }
}
