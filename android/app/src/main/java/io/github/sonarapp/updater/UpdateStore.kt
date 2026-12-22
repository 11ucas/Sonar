package io.github.sonarapp.updater

internal interface KeyValueStore {
    fun getString(key: String): String?
    fun putString(key: String, value: String?)
}

internal class UpdateStore(private val store: KeyValueStore) {
    fun installedVersion(): String? = store.getString(KEY_INSTALLED_VERSION)

    fun saveInstalledVersion(version: String) {
        store.putString(KEY_INSTALLED_VERSION, version)
    }

    fun lastAttemptAt(): Long = store.getString(KEY_LAST_ATTEMPT_AT)?.toLongOrNull() ?: 0L

    fun saveLastAttemptAt(epochMs: Long) {
        store.putString(KEY_LAST_ATTEMPT_AT, epochMs.toString())
    }

    fun available(): UpdateRelease? = store.getString(KEY_AVAILABLE)?.let(UpdateRelease::fromPersistedJson)

    fun saveAvailable(release: UpdateRelease?) {
        store.putString(KEY_AVAILABLE, release?.toPersistedJson())
    }

    fun ignoredVersion(): String? = store.getString(KEY_IGNORED_VERSION)

    fun saveIgnoredVersion(version: String?) {
        store.putString(KEY_IGNORED_VERSION, version)
    }

    private companion object {
        const val KEY_INSTALLED_VERSION = "update_installed_version"
        const val KEY_LAST_ATTEMPT_AT = "update_last_attempt_at"
        const val KEY_AVAILABLE = "update_available"
        const val KEY_IGNORED_VERSION = "update_ignored_version"
    }
}
