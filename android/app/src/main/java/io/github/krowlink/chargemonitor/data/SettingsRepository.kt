package io.github.krowlink.chargemonitor.data

import android.content.Context
import android.os.Build
import androidx.datastore.core.DataStore
import androidx.datastore.core.handlers.ReplaceFileCorruptionHandler
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.emptyPreferences
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import io.github.krowlink.chargemonitor.protocol.Validation
import java.io.IOException
import java.util.UUID
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.catch
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * Reads and writes the sender settings in a Preferences DataStore (docs/android.md §6,
 * docs/architecture.md D4 and D20).
 *
 * The store holds the keys `uid`, `name`, `target_mode`, `manual_ip`, `udp_port`, `public_key`,
 * `running` and `battery_prompt_shown`.
 *
 * Failure handling:
 * - a missing store yields the defaults and a newly generated `uid`;
 * - a corrupted store is reset to the defaults by the `ReplaceFileCorruptionHandler` of the
 *   DataStore, so the `uid` is lost and the PC sees the device as a new one;
 * - an out-of-range port is read as [DEFAULT_PORT] and a malformed manual IP as an empty string;
 * - an invalid public key is kept as it is and reported through [Settings.publicKeyStatus]; it is
 *   never replaced silently.
 */
class SettingsRepository(
    private val dataStore: DataStore<Preferences>,
    private val defaultName: () -> String
) {

    /** Guards the generation of the `uid`, so that two readers cannot create two ids. */
    private val uidMutex = Mutex()

    /**
     * The stored settings.
     *
     * The `uid` is generated on the first access and persisted immediately; it stays stable until
     * the store is reset.
     */
    val settings: Flow<Settings> = flow {
        // The uid is created before the store is read, so that the store is never written from
        // inside its own data flow.
        val uid = ensureUid()
        emitAll(
            dataStore.data
                .catch { throwable ->
                    // A read error that is not a corruption must not hide the defaults.
                    if (throwable is IOException) {
                        emit(emptyPreferences())
                    } else {
                        throw throwable
                    }
                }
                .map { preferences ->
                    // The stored uid wins: after a reset of the store the id changes.
                    val currentUid = preferences[KEY_UID]?.takeIf { it.isNotEmpty() } ?: uid
                    preferences.toSettings(currentUid)
                }
        )
    }

    /**
     * Saves the settings entered by the user.
     *
     * The values are stored as they are given; the UI validates them before the call, and an
     * invalid port or IP is replaced by its default when the settings are read again.
     */
    suspend fun save(
        name: String,
        targetMode: TargetMode,
        manualIp: String,
        udpPort: Int,
        publicKey: String
    ) {
        dataStore.edit { preferences ->
            preferences[KEY_NAME] = Validation.trimmedName(name)
            preferences[KEY_TARGET_MODE] = targetMode.name
            preferences[KEY_MANUAL_IP] = manualIp
            preferences[KEY_UDP_PORT] = udpPort
            preferences[KEY_PUBLIC_KEY] = publicKey
        }
    }

    /** Writes the `running` flag; the service sets it to true at Start and to false at Stop. */
    suspend fun setRunning(running: Boolean) {
        dataStore.edit { preferences -> preferences[KEY_RUNNING] = running }
    }

    /**
     * The flag that remembers that the battery optimization prompt was shown (docs/android.md §5.1).
     *
     * The prompt is shown only once, so the flag is written when the dialog appears, and not
     * only when the user agrees to open the system screen.
     */
    val batteryPromptShown: Flow<Boolean> = dataStore.data
        .catch { throwable ->
            if (throwable is IOException) {
                emit(emptyPreferences())
            } else {
                throw throwable
            }
        }
        .map { preferences -> preferences[KEY_BATTERY_PROMPT_SHOWN] ?: false }

    /** Writes the flag of the battery optimization prompt. */
    suspend fun setBatteryPromptShown(shown: Boolean) {
        dataStore.edit { preferences -> preferences[KEY_BATTERY_PROMPT_SHOWN] = shown }
    }

    /** The current settings, read once. */
    suspend fun currentSettings(): Settings = settings.first()

    /**
     * Returns the persisted `uid`, generating and storing it when the store has none yet.
     *
     * The id is only lost when the store is reset, which is the documented behaviour for a
     * corrupted file.
     */
    private suspend fun ensureUid(): String = uidMutex.withLock {
        var result = ""
        dataStore.edit { preferences ->
            val existing = preferences[KEY_UID]
            if (existing.isNullOrEmpty()) {
                result = UUID.randomUUID().toString()
                preferences[KEY_UID] = result
            } else {
                result = existing
            }
        }
        result
    }

    /** Converts the raw preferences into [Settings], applying the documented read rules. */
    private fun Preferences.toSettings(uid: String): Settings {
        val storedPort = this[KEY_UDP_PORT] ?: DEFAULT_PORT
        val port = if (Validation.validatePort(storedPort).isValid) storedPort else DEFAULT_PORT
        val storedIp = this[KEY_MANUAL_IP] ?: ""
        val ip = if (storedIp.isEmpty() || Validation.validateIpv4(storedIp).isValid) {
            storedIp
        } else {
            ""
        }
        return Settings(
            uid = uid,
            name = this[KEY_NAME]?.takeIf { it.isNotEmpty() } ?: defaultName(),
            targetMode = TargetMode.fromWireName(this[KEY_TARGET_MODE]),
            manualIp = ip,
            udpPort = port,
            publicKey = this[KEY_PUBLIC_KEY] ?: "",
            running = this[KEY_RUNNING] ?: false
        )
    }

    companion object {

        /** Name of the DataStore file (docs/android.md §6). */
        const val FILE_NAME = "settings"

        /** The default UDP port. */
        const val DEFAULT_PORT = 8888

        /** The default device name is the device model. */
        val DEFAULT_NAME: () -> String = { Build.MODEL }

        /**
         * The DataStore of the application: one instance for the whole process.
         *
         * A corrupted file is reset to the defaults, as required by docs/android.md §6.
         */
        private val Context.settingsDataStore: DataStore<Preferences> by preferencesDataStore(
            name = FILE_NAME,
            corruptionHandler = ReplaceFileCorruptionHandler { emptyPreferences() }
        )

        /**
         * Builds the repository of the application.
         *
         * The device name defaults to `Build.MODEL`, as documented; the unit tests use the
         * constructor with their own `defaultName` instead.
         */
        fun create(context: Context): SettingsRepository =
            SettingsRepository(context.applicationContext.settingsDataStore, DEFAULT_NAME)

        /** The keys of the store (docs/android.md §6). */
        val KEY_UID = stringPreferencesKey("uid")
        val KEY_NAME = stringPreferencesKey("name")
        val KEY_TARGET_MODE = stringPreferencesKey("target_mode")
        val KEY_MANUAL_IP = stringPreferencesKey("manual_ip")
        val KEY_UDP_PORT = intPreferencesKey("udp_port")
        val KEY_PUBLIC_KEY = stringPreferencesKey("public_key")
        val KEY_RUNNING = booleanPreferencesKey("running")
        val KEY_BATTERY_PROMPT_SHOWN = booleanPreferencesKey("battery_prompt_shown")
    }
}
