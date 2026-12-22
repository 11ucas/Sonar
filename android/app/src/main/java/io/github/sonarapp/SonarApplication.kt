package io.github.sonarapp

import android.app.Application
import android.os.Build
import io.github.sonarapp.updater.UpdateManager
import mobile.Mobile
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.sync.Mutex
import java.io.File

class SonarApplication : Application() {
    internal val preferences by lazy { getSharedPreferences("sonar", MODE_PRIVATE) }
    internal val documents by lazy { Documents(this) }
    internal val core by lazy { Mobile.newClient(noBackupFilesDir.resolve("core").absolutePath) }
    internal val updater by lazy { UpdateManager(this) }
    internal val shareStatus = MutableStateFlow(ShareState())
    internal val shareSession = Mutex()
    internal val stageDir by lazy {
        cacheDir.resolve("transfers").apply {
            mkdirs()
            listFiles()?.filter { it.isFile }?.forEach { it.delete() }
        }
    }
    internal val defaultDeviceName: String
        get() = Build.MODEL.trim().ifEmpty { "Sonar Android" }
    internal var deviceName: String
        get() = preferences.getString(KEY_DEVICE_NAME, null)?.trim()?.takeIf { it.isNotEmpty() } ?: defaultDeviceName
        set(value) {
            preferences.edit().putString(KEY_DEVICE_NAME, value.trim()).apply()
        }
    internal var themeMode: String
        get() = preferences.getString(KEY_THEME_MODE, THEME_SYSTEM) ?: THEME_SYSTEM
        set(value) {
            preferences.edit().putString(KEY_THEME_MODE, value).apply()
        }
    internal fun temporaryFile(): File = File.createTempFile("sonar-", ".part", stageDir)

    override fun onCreate() {
        super.onCreate()
        SharingService.createChannel(this)
    }

    companion object {
        const val KEY_DEVICE_NAME = "device_name"
        const val KEY_THEME_MODE = "theme_mode"
        const val THEME_SYSTEM = "system"
        const val THEME_DARK = "dark"
        const val THEME_LIGHT = "light"
    }
}

internal data class ShareState(
    val running: Boolean = false,
    val state: String = "",
    val error: String = "",
    val url: String = "",
    val needsReset: Boolean = false,
    val lanAvailable: Boolean = false,
    val lanAddr: String = "",
    val lanError: String = "",
)
