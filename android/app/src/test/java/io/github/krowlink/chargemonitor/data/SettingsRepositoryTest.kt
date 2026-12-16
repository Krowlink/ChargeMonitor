package io.github.krowlink.chargemonitor.data

import androidx.datastore.core.DataStore
import androidx.datastore.core.handlers.ReplaceFileCorruptionHandler
import androidx.datastore.core.okio.OkioStorage
import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.PreferencesSerializer
import androidx.datastore.preferences.core.emptyPreferences
import io.github.krowlink.chargemonitor.protocol.Validation
import java.io.File
import java.nio.file.Files
import kotlin.io.encoding.Base64
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.job
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runTest
import okio.FileSystem
import okio.Path.Companion.toOkioPath
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Tests of the settings storage (docs/android.md §6, docs/architecture.md D4 and D20).
 *
 * The store is created with `PreferenceDataStoreFactory.create` over a temporary file and the
 * Okio storage of the same library: the file storage of DataStore renames the temporary file
 * with `File.renameTo`, which cannot replace an existing file on Windows, so the second write
 * to a store would fail there. On Android the store is created by the `preferencesDataStore`
 * delegate of the library.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class SettingsRepositoryTest {

    private val defaultName = { "Test Model" }

    /** A valid public key: the base64 of 32 bytes. */
    private val validKey = Base64.Default.encode(ByteArray(Validation.PUBLIC_KEY_BYTES))

    /**
     * A repository over a DataStore file.
     *
     * The store gets its own scope, so that it can be closed before another store is opened over
     * the same file.
     */
    private fun newRepository(scope: CoroutineScope, file: File): SettingsRepository {
        val dataStore: DataStore<Preferences> = PreferenceDataStoreFactory.create(
            storage = OkioStorage(FileSystem.SYSTEM, PreferencesSerializer) {
                file.toOkioPath()
            },
            corruptionHandler = ReplaceFileCorruptionHandler { emptyPreferences() },
            scope = scope
        )
        return SettingsRepository(dataStore, defaultName)
    }

    /** A file name the Preferences serializer accepts. */
    private fun newStoreFile(): File =
        Files.createTempDirectory("chargemonitor-settings")
            .resolve("settings.preferences_pb")
            .toFile()

    /** The scope of a DataStore that runs on the scheduler of the test. */
    private fun TestScope.storeScope(): CoroutineScope =
        CoroutineScope(StandardTestDispatcher(testScheduler) + SupervisorJob())

    /** Closes the store, so that another store may be opened over the same file. */
    private suspend fun CoroutineScope.closeStore() {
        val job = coroutineContext.job
        cancel()
        job.join()
    }

    @Test
    fun freshStoreHasTheDocumentedDefaults() = runTest {
        val scope = storeScope()
        val repository = newRepository(scope, newStoreFile())

        val settings = repository.currentSettings()

        assertTrue("a uid must be generated", settings.uid.isNotEmpty())
        assertEquals(defaultName(), settings.name)
        assertEquals(TargetMode.AUTO, settings.targetMode)
        assertEquals("", settings.manualIp)
        assertEquals(8888, settings.udpPort)
        assertEquals("", settings.publicKey)
        assertFalse(settings.running)
        assertEquals(PublicKeyStatus.EMPTY, settings.publicKeyStatus)
        scope.closeStore()
    }

    @Test
    fun uidIsStableAcrossReads() = runTest {
        val scope = storeScope()
        val repository = newRepository(scope, newStoreFile())

        val first = repository.currentSettings().uid
        val second = repository.currentSettings().uid
        val third = repository.settings.first().uid

        assertEquals(first, second)
        assertEquals(first, third)
        scope.closeStore()
    }

    @Test
    fun savedValuesRoundTrip() = runTest {
        val scope = storeScope()
        val repository = newRepository(scope, newStoreFile())

        repository.save(
            name = "  Living room phone  ",
            targetMode = TargetMode.MANUAL,
            manualIp = "192.168.1.42",
            udpPort = 9000,
            publicKey = validKey
        )

        val settings = repository.currentSettings()
        assertEquals("Living room phone", settings.name)
        assertEquals(TargetMode.MANUAL, settings.targetMode)
        assertEquals("192.168.1.42", settings.manualIp)
        assertEquals(9000, settings.udpPort)
        assertEquals(validKey, settings.publicKey)
        assertEquals(PublicKeyStatus.VALID, settings.publicKeyStatus)
        scope.closeStore()
    }

    @Test
    fun invalidPortIsReplacedWithTheDefault() = runTest {
        val scope = storeScope()
        val repository = newRepository(scope, newStoreFile())

        repository.save("Phone", TargetMode.AUTO, "", 70000, "")
        assertEquals(8888, repository.currentSettings().udpPort)

        repository.save("Phone", TargetMode.AUTO, "", 80, "")
        assertEquals(8888, repository.currentSettings().udpPort)
        scope.closeStore()
    }

    @Test
    fun malformedIpIsReplacedWithAnEmptyString() = runTest {
        val scope = storeScope()
        val repository = newRepository(scope, newStoreFile())

        repository.save("Phone", TargetMode.MANUAL, "not-an-ip", 8888, "")
        assertEquals("", repository.currentSettings().manualIp)

        repository.save("Phone", TargetMode.MANUAL, "010.0.0.1", 8888, "")
        assertEquals("", repository.currentSettings().manualIp)
        scope.closeStore()
    }

    @Test
    fun invalidPublicKeyIsKeptAndReportedInvalid() = runTest {
        val scope = storeScope()
        val repository = newRepository(scope, newStoreFile())
        val broken = "not base64!!"

        repository.save("Phone", TargetMode.AUTO, "", 8888, broken)

        val settings = repository.currentSettings()
        assertEquals("the key must never be replaced silently", broken, settings.publicKey)
        assertEquals(PublicKeyStatus.INVALID, settings.publicKeyStatus)
        scope.closeStore()
    }

    @Test
    fun corruptedFileResetsToDefaults() = runTest {
        val file = newStoreFile()
        file.writeBytes(byteArrayOf(1, 2, 3, 4, 5, 6, 7, 8))
        val scope = storeScope()
        val repository = newRepository(scope, file)

        val settings = repository.currentSettings()

        assertTrue("a uid must be generated", settings.uid.isNotEmpty())
        assertEquals(defaultName(), settings.name)
        assertEquals(TargetMode.AUTO, settings.targetMode)
        assertEquals("", settings.manualIp)
        assertEquals(8888, settings.udpPort)
        assertEquals("", settings.publicKey)
        assertFalse(settings.running)
        scope.closeStore()
    }

    @Test
    fun aResetStoreGetsANewUid() = runTest {
        val file = newStoreFile()
        val firstScope = storeScope()
        val first = newRepository(firstScope, file).currentSettings().uid
        firstScope.closeStore()

        // The file is corrupted: the next store over it is reset to the defaults.
        file.writeBytes(byteArrayOf(9, 9, 9, 9))
        val secondScope = storeScope()
        val second = newRepository(secondScope, file).currentSettings().uid
        secondScope.closeStore()

        assertNotEquals("a reset store loses the uid", first, second)
    }

    @Test
    fun runningFlagRoundTrips() = runTest {
        val scope = storeScope()
        val repository = newRepository(scope, newStoreFile())

        assertFalse(repository.currentSettings().running)

        repository.setRunning(true)
        assertTrue(repository.currentSettings().running)

        repository.setRunning(false)
        assertFalse(repository.currentSettings().running)
        scope.closeStore()
    }

    @Test
    fun batteryPromptFlagIsFalseByDefault() = runTest {
        val scope = storeScope()
        val repository = newRepository(scope, newStoreFile())

        assertFalse(repository.batteryPromptShown.first())
        scope.closeStore()
    }

    @Test
    fun batteryPromptFlagRoundTrips() = runTest {
        val scope = storeScope()
        val repository = newRepository(scope, newStoreFile())

        repository.setBatteryPromptShown(true)
        assertTrue(repository.batteryPromptShown.first())

        repository.setBatteryPromptShown(false)
        assertFalse(repository.batteryPromptShown.first())
        scope.closeStore()
    }
}
