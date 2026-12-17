package io.github.krowlink.chargemonitor.ui

import io.github.krowlink.chargemonitor.data.SettingsRepository
import io.github.krowlink.chargemonitor.data.TargetMode
import io.github.krowlink.chargemonitor.protocol.State
import io.github.krowlink.chargemonitor.service.SenderStatus
import io.github.krowlink.chargemonitor.service.SenderStatusHolder
import io.github.krowlink.chargemonitor.testing.FakePreferencesDataStore
import io.github.krowlink.chargemonitor.testing.RecordingSenderController
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Tests of the ViewModel of the screen (docs/android.md §3, §3.1).
 *
 * The tests use a fake DataStore for the settings, a recording controller for the service and
 * the real status holder, so that the whole state of the screen can be checked without an
 * Android device.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class MainViewModelTest {

    /** A valid public key: the base64 of 32 bytes. */
    private val validKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

    /** The fingerprint of the key above. */
    private val validKeyFingerprint = "6668-7AAD-F862"

    @After
    fun tearDown() {
        Dispatchers.resetMain()
    }

    /** A repository over the in-memory store. */
    private fun newRepository(): SettingsRepository =
        SettingsRepository(FakePreferencesDataStore(), { "Test Model" })

    /**
     * A ViewModel with the fake store, the recording controller and a fresh holder.
     *
     * The main dispatcher is the scheduler of the test, so that the coroutines of the ViewModel
     * run inside the test.
     */
    private fun TestScope.newViewModel(
        repository: SettingsRepository,
        controller: RecordingSenderController,
        holder: SenderStatusHolder
    ): MainViewModel {
        Dispatchers.setMain(StandardTestDispatcher(testScheduler))
        return MainViewModel(repository, controller, holder)
    }

    @Test
    fun theStoredSettingsFillTheDraft() = runTest {
        val repository = newRepository()
        repository.save(
            name = "Living room phone",
            targetMode = TargetMode.MANUAL,
            manualIp = "192.168.1.42",
            udpPort = 9000,
            publicKey = validKey
        )
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)

        advanceUntilIdle()
        val state = viewModel.uiState.value

        assertEquals("Living room phone", state.name)
        assertEquals(TargetMode.MANUAL, state.targetMode)
        assertEquals("192.168.1.42", state.manualIp)
        assertEquals("9000", state.portText)
        assertEquals(validKey, state.publicKeyText)
        assertEquals(validKeyFingerprint, state.fingerprint)
        assertEquals(8, state.deviceId.length)
    }

    @Test
    fun aValidationErrorAppearsAndClears() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        viewModel.onNameChanged("")
        assertNotNull("an empty name is invalid", viewModel.uiState.value.nameError)

        viewModel.onNameChanged("Phone")
        assertNull("the error disappears", viewModel.uiState.value.nameError)
    }

    @Test
    fun thePortIsValidated() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        viewModel.onPortTextChanged("not a number")
        assertEquals(MainViewModel.PORT_NOT_A_NUMBER, viewModel.uiState.value.portError)

        viewModel.onPortTextChanged("80")
        assertNotNull("a port below the range is invalid", viewModel.uiState.value.portError)

        viewModel.onPortTextChanged("8888")
        assertNull(viewModel.uiState.value.portError)
    }

    @Test
    fun theManualIpIsOnlyValidatedInTheManualMode() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        viewModel.onManualIpChanged("010.0.0.1")
        assertNull(
            "the address is unused in the broadcast mode",
            viewModel.uiState.value.manualIpError
        )

        viewModel.onTargetModeChanged(TargetMode.MANUAL)
        assertNotNull(
            "the address is checked in the manual mode",
            viewModel.uiState.value.manualIpError
        )

        viewModel.onManualIpChanged("192.168.1.42")
        assertNull(viewModel.uiState.value.manualIpError)
    }

    @Test
    fun theFingerprintIsShownOnlyForAValidKey() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        viewModel.onPublicKeyTextChanged("not base64!!")
        assertNotNull("the invalid key is reported", viewModel.uiState.value.publicKeyError)
        assertNull("no fingerprint for an invalid key", viewModel.uiState.value.fingerprint)

        viewModel.onPublicKeyTextChanged(validKey)
        assertNull(viewModel.uiState.value.publicKeyError)
        assertEquals(validKeyFingerprint, viewModel.uiState.value.fingerprint)

        viewModel.onPublicKeyTextChanged("")
        assertNull("an empty key means plaintext", viewModel.uiState.value.publicKeyError)
        assertNull("no fingerprint without a key", viewModel.uiState.value.fingerprint)
    }

    @Test
    fun saveStoresTheValidSettings() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        viewModel.onNameChanged("  Kitchen tablet  ")
        viewModel.onPortTextChanged("9000")
        viewModel.onSave()
        advanceUntilIdle()

        val settings = repository.currentSettings()
        assertEquals("Kitchen tablet", settings.name)
        assertEquals(9000, settings.udpPort)
    }

    @Test
    fun saveDoesNotStoreInvalidSettings() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        viewModel.onNameChanged("")
        viewModel.onSave()
        advanceUntilIdle()

        assertEquals("the default name is kept", "Test Model", repository.currentSettings().name)
    }

    @Test
    fun canStartNeedsValidStoredSettings() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        assertTrue("the stored defaults are valid", viewModel.uiState.value.canStart)

        // An invalid draft does not matter: the Start button uses the stored settings.
        viewModel.onNameChanged("")
        assertTrue("the stored settings are still valid", viewModel.uiState.value.canStart)

        // An invalid stored key prevents the start: it is never ignored (docs/android.md §6).
        repository.save("Phone", TargetMode.AUTO, "", 8888, "not base64!!")
        advanceUntilIdle()

        assertFalse("the stored settings are invalid", viewModel.uiState.value.canStart)
    }

    @Test
    fun canStartIsFalseWhileTheSenderRuns() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        holder.setServiceAlive(true)
        holder.setRunning(1_000L, 73, State.CHARGING)
        advanceUntilIdle()

        assertFalse("the sender runs", viewModel.uiState.value.canStart)
    }

    @Test
    fun anErrorWhileTheServiceRunsKeepsTheServiceRunning() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        holder.setServiceAlive(true)
        holder.setRunning(1_000L, 73, State.CHARGING)
        advanceUntilIdle()

        // An error is published while the service keeps running.
        holder.setError("invalid public key")
        advanceUntilIdle()

        val state = viewModel.uiState.value
        assertEquals("Error: invalid public key", state.statusText)
        assertTrue("the service still runs", state.serviceAlive)
        assertFalse("the fields stay read only", state.fieldsEnabled)
        assertTrue("the button stays a Stop button", state.canStop)
        assertFalse("the Start button is not shown", state.canStart)
    }

    @Test
    fun theStartButtonCallsTheController() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        viewModel.onStartClicked()

        assertEquals(1, controller.startCount)
        assertEquals(0, controller.stopCount)
    }

    @Test
    fun theStartButtonDoesNothingWithoutValidStoredSettings() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()
        repository.save("Phone", TargetMode.AUTO, "", 8888, "not base64!!")
        advanceUntilIdle()

        viewModel.onStartClicked()

        assertEquals("the sender must not start", 0, controller.startCount)
    }

    @Test
    fun theStopButtonCallsTheController() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        viewModel.onStopClicked()

        assertEquals(0, controller.startCount)
        assertEquals(1, controller.stopCount)
    }

    @Test
    fun theFieldsAreDisabledWhileTheSenderRuns() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        assertTrue(
            "the fields are editable while the sender is stopped",
            viewModel.uiState.value.fieldsEnabled
        )

        holder.setServiceAlive(true)
        holder.setRunning(1_000L, 73, State.CHARGING)
        advanceUntilIdle()

        assertFalse(
            "the fields are read only while the sender runs",
            viewModel.uiState.value.fieldsEnabled
        )
        assertFalse("the manual field too", viewModel.uiState.value.manualIpEnabled)
        assertFalse("the settings cannot be saved", viewModel.uiState.value.canSave)
    }

    @Test
    fun theStoredFlagIsClearedWhenTheServiceIsNotAlive() = runTest {
        val repository = newRepository()
        repository.setRunning(true)
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        // The app is opened while the flag is true, but no service is alive.
        assertFalse(
            "the flag is cleared",
            repository.currentSettings().running
        )
        assertEquals(MainUiState.STATUS_STOPPED, viewModel.uiState.value.statusText)
    }

    @Test
    fun theStoredFlagIsKeptWhenTheServiceIsAlive() = runTest {
        val repository = newRepository()
        repository.setRunning(true)
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        holder.setServiceAlive(true)
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        assertTrue(
            "the service is alive: the flag stays",
            repository.currentSettings().running
        )
    }

    @Test
    fun theStatusTextFollowsTheStatus() = runTest {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val viewModel = newViewModel(repository, controller, holder)
        advanceUntilIdle()

        assertEquals(MainUiState.STATUS_STOPPED, viewModel.uiState.value.statusText)

        holder.setWaitingForWifi()
        advanceUntilIdle()
        assertEquals(MainUiState.STATUS_WAITING_FOR_WIFI, viewModel.uiState.value.statusText)

        holder.setError("invalid public key")
        advanceUntilIdle()
        assertEquals("Error: invalid public key", viewModel.uiState.value.statusText)

        holder.setRunning(1_000L, 73, State.CHARGING)
        advanceUntilIdle()
        assertTrue(
            "the running line shows the time and the level: ${viewModel.uiState.value.statusText}",
            viewModel.uiState.value.statusText.matches(Regex("^Running · last sent \\d{2}:\\d{2} · 73 %$"))
        )
    }

    @Test
    fun theFactoryBuildsTheViewModel() {
        val repository = newRepository()
        val controller = RecordingSenderController()
        val holder = SenderStatusHolder()
        val factory = MainViewModelFactory(repository, controller, holder)

        val viewModel = factory.create(MainViewModel::class.java)

        assertEquals(MainViewModel::class.java, viewModel.javaClass)
    }
}
