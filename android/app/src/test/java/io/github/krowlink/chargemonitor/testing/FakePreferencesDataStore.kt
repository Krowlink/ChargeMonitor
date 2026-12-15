package io.github.krowlink.chargemonitor.testing

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.emptyPreferences
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * An in-memory [DataStore] of preferences for the unit tests.
 *
 * The store keeps the preferences in memory, so that a test can read them back without a file
 * and without the Android framework.
 */
class FakePreferencesDataStore : DataStore<Preferences> {

    private val state = MutableStateFlow<Preferences>(emptyPreferences())

    /** The stored preferences. */
    override val data: Flow<Preferences> = state.asStateFlow()

    /** Applies the change and publishes the new preferences. */
    override suspend fun updateData(transform: suspend (Preferences) -> Preferences): Preferences {
        val updated = transform(state.value)
        state.value = updated
        return updated
    }
}
