package io.github.sonarapp

import android.app.Application
import android.os.Build
import mobile.Mobile
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.sync.Mutex
import java.io.File

class SonarApplication : Application() {
    internal val preferences by lazy { getSharedPreferences("sonar", MODE_PRIVATE) }
    internal val documents by lazy { Documents(this) }
    internal val core by lazy { Mobile.newClient(noBackupFilesDir.resolve("core").absolutePath) }
    internal val shareStatus = MutableStateFlow(ShareState())
    internal val shareSession = Mutex()
    internal val stageDir by lazy {
        cacheDir.resolve("transfers").apply {
            mkdirs()
            listFiles()?.filter { it.isFile }?.forEach { it.delete() }
        }
    }
    internal val deviceName get() = Build.MODEL.trim().ifEmpty { "Sonar Android" }
    internal fun temporaryFile(): File = File.createTempFile("sonar-", ".part", stageDir)

    override fun onCreate() {
        super.onCreate()
        SharingService.createChannel(this)
    }
}

internal data class ShareState(
    val running: Boolean = false,
    val state: String = "",
    val error: String = "",
    val url: String = "",
    val expiresAt: Long = 0,
    val needsReset: Boolean = false,
)
