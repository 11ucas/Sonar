package io.github.sonarapp.updater

import android.content.Context
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.withContext
import java.io.File
import kotlin.coroutines.coroutineContext

internal class UpdateManager(
    private val context: Context,
    private val fetcher: UpdateFetcher = HttpUrlConnectionFetcher(),
    endpoints: UpdateEndpoints = UpdateEndpoints(),
    private val store: UpdateStore = UpdateStore(
        SharedPreferencesKeyValueStore(
            context.getSharedPreferences("sonar_updates", Context.MODE_PRIVATE),
        ),
    ),
    private val clock: () -> Long = System::currentTimeMillis,
    installedInfo: () -> InstalledAppInfo = { readInstalledAppInfo(context) },
    private val apkVerifier: ApkVerifier = AndroidApkVerifier(context),
) {
    private val resolver = ReleaseResolver(fetcher, endpoints)
    private val installed = installedInfo()
    private val channel = UpdateVersions.classify(installed.versionName, installed.debuggable)
    private val updatesDir = File(context.filesDir, "updates")

    private val _state = MutableStateFlow(UpdateState())
    val state: StateFlow<UpdateState> = _state.asStateFlow()

    init {
        initialize()
    }

    private fun initialize() {
        val normalized = UpdateVersions.normalize(installed.versionName)
        val seen = store.installedVersion()
        if (seen != null && seen != normalized) {
            store.saveIgnoredVersion(null)
            store.saveAvailable(null)
            store.saveLastAttemptAt(0L)
            deleteAllUpdateFiles()
        }
        store.saveInstalledVersion(normalized)
        cleanupPartFiles()

        var available = store.available()
        if (available != null && !isStillRelevant(available, normalized)) {
            available = null
            store.saveAvailable(null)
        }
        if (available == null) {
            deleteAllUpdateFiles()
        } else {
            cleanupFilesFor(available.version)
        }

        var phase = UpdatePhase.IDLE
        var readyPath = ""
        var downloaded = 0L
        if (available != null) {
            val file = apkFile(available.version)
            if (file.isFile && file.length() > 0) {
                phase = UpdatePhase.READY_TO_INSTALL
                readyPath = file.absolutePath
                downloaded = file.length()
            } else if (file.exists()) {
                file.delete()
            }
        }
        val ignoredVersion = store.ignoredVersion()
        _state.value = UpdateState(
            currentVersion = normalized,
            channelLabel = channelLabel(channel),
            disabledReason = (channel as? UpdateChannel.Disabled)?.reason ?: "",
            available = available,
            availableIgnored = available != null && available.version == ignoredVersion,
            phase = phase,
            downloadedBytes = downloaded,
            totalBytes = available?.apkSize ?: 0L,
            readyPath = readyPath,
        )
    }

    suspend fun autoCheckIfDue() {
        if (channel is UpdateChannel.Disabled) return
        val now = clock()
        val last = store.lastAttemptAt()
        if (last > 0 && now >= last && now - last < AUTO_CHECK_INTERVAL_MS) return
        try {
            check(manual = false)
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (_: Exception) {
            // Background checks stay silent; manual checks report failures.
        }
    }

    suspend fun check(manual: Boolean): UpdateCheckResult {
        val currentChannel = channel
        if (currentChannel is UpdateChannel.Disabled) {
            if (manual) {
                _state.update { it.copy(checkMessage = currentChannel.reason, checkFailed = false) }
            }
            return UpdateCheckResult.Disabled(currentChannel.reason)
        }
        val snapshot = _state.value
        if (snapshot.checking) return UpdateCheckResult.Failed("正在检查更新，请稍候")
        if (snapshot.phase == UpdatePhase.DOWNLOADING || snapshot.phase == UpdatePhase.VERIFYING) {
            return if (manual) {
                UpdateCheckResult.Failed("正在下载更新，请稍候")
            } else {
                UpdateCheckResult.UpToDate("")
            }
        }
        store.saveLastAttemptAt(clock())
        _state.update {
            it.copy(
                checking = true,
                checkFailed = false,
                checkMessage = if (manual) "" else it.checkMessage,
            )
        }
        val result = try {
            withContext(Dispatchers.IO) {
                resolver.resolve(currentChannel, installed.versionName)
            }
        } catch (cancelled: CancellationException) {
            _state.update { it.copy(checking = false) }
            throw cancelled
        } catch (e: Exception) {
            UpdateCheckResult.Failed(friendlyUpdateError(e))
        }
        return applyCheckResult(result, manual)
    }

    private fun applyCheckResult(result: UpdateCheckResult, manual: Boolean): UpdateCheckResult {
        when (result) {
            is UpdateCheckResult.UpdateAvailable -> {
                val release = result.release
                val existing = _state.value.available
                val sameVersion = existing != null &&
                    existing.version == release.version &&
                    existing.channel == release.channel &&
                    existing.slug == release.slug
                val ignored = store.ignoredVersion() == release.version
                if (!sameVersion) {
                    deleteAllUpdateFiles()
                    _state.update {
                        it.copy(
                            checking = false,
                            available = release,
                            availableIgnored = ignored,
                            checkFailed = false,
                            checkMessage = "",
                            phase = UpdatePhase.IDLE,
                            downloadedBytes = 0L,
                            totalBytes = release.apkSize,
                            downloadError = "",
                            verificationFailed = false,
                            readyPath = "",
                            awaitingPermission = false,
                            installerLaunched = false,
                            installError = "",
                        )
                    }
                } else {
                    _state.update {
                        it.copy(
                            checking = false,
                            available = release,
                            availableIgnored = ignored,
                            checkFailed = false,
                            checkMessage = "",
                            totalBytes = if (it.phase == UpdatePhase.READY_TO_INSTALL && it.totalBytes > 0) {
                                it.totalBytes
                            } else {
                                release.apkSize
                            },
                        )
                    }
                }
                store.saveAvailable(release)
            }
            is UpdateCheckResult.UpToDate -> {
                deleteAllUpdateFiles()
                store.saveAvailable(null)
                _state.update {
                    it.copy(
                        checking = false,
                        available = null,
                        availableIgnored = false,
                        checkFailed = false,
                        checkMessage = result.message,
                        phase = UpdatePhase.IDLE,
                        downloadedBytes = 0L,
                        totalBytes = 0L,
                        downloadError = "",
                        verificationFailed = false,
                        readyPath = "",
                        awaitingPermission = false,
                        installerLaunched = false,
                        installError = "",
                    )
                }
            }
            is UpdateCheckResult.Disabled -> {
                _state.update {
                    it.copy(checking = false, checkFailed = false, checkMessage = result.message)
                }
            }
            is UpdateCheckResult.Failed -> {
                _state.update {
                    if (manual) {
                        it.copy(checking = false, checkFailed = true, checkMessage = "")
                    } else {
                        it.copy(checking = false)
                    }
                }
            }
        }
        return result
    }

    suspend fun downloadAndVerify() {
        val release = _state.value.available ?: return
        if (_state.value.phase == UpdatePhase.READY_TO_INSTALL && File(_state.value.readyPath).isFile) return
        withContext(Dispatchers.IO) {
            updatesDir.mkdirs()
            deleteAllUpdateFiles()
            val finalFile = apkFile(release.version)
            val partFile = File(updatesDir, "${finalFile.name}.part")
            store.saveIgnoredVersion(null)
            _state.update {
                it.copy(
                    availableIgnored = false,
                    phase = UpdatePhase.DOWNLOADING,
                    downloadedBytes = 0L,
                    totalBytes = release.apkSize,
                    downloadError = "",
                    verificationFailed = false,
                    installError = "",
                    readyPath = "",
                    awaitingPermission = false,
                    installerLaunched = false,
                )
            }
            var promoted = false
            var verificationStage = false
            try {
                val checksums = fetcher.getText(release.checksumUrl, MAX_CHECKSUM_BYTES)
                val expected = ReleaseParsers.parseChecksums(checksums, release.apkName)
                    ?: throw UpdateException("发布方校验文件中缺少该安装包")
                val job = coroutineContext[Job]
                var lastEmit = 0L
                fetcher.download(
                    url = release.apkUrl,
                    dest = partFile,
                    onProgress = { downloaded, total ->
                        val now = System.nanoTime() / 1_000_000
                        if (downloaded == total || now - lastEmit >= 100) {
                            lastEmit = now
                            _state.update { state ->
                                if (state.phase == UpdatePhase.DOWNLOADING) {
                                    state.copy(
                                        downloadedBytes = downloaded,
                                        totalBytes = if (total > 0) total else state.totalBytes,
                                    )
                                } else {
                                    state
                                }
                            }
                        }
                    },
                    isCancelled = { job?.isActive == false },
                )
                _state.update { state ->
                    if (state.phase == UpdatePhase.DOWNLOADING) {
                        state.copy(
                            phase = UpdatePhase.VERIFYING,
                            downloadedBytes = partFile.length(),
                            totalBytes = if (state.totalBytes > 0) state.totalBytes else partFile.length(),
                        )
                    } else {
                        state
                    }
                }
                verificationStage = true
                val actual = sha256Hex(partFile)
                if (!actual.equals(expected, ignoreCase = true)) {
                    throw UpdateException("安装包校验失败（SHA-256 不一致）")
                }
                if (finalFile.exists()) finalFile.delete()
                if (!partFile.renameTo(finalFile)) throw UpdateException("无法保存安装包")
                promoted = true
                apkVerifier.verify(finalFile)
                verificationStage = false
                cleanupFilesFor(finalFile.name)
                _state.update {
                    it.copy(
                        phase = UpdatePhase.READY_TO_INSTALL,
                        readyPath = finalFile.absolutePath,
                        downloadedBytes = finalFile.length(),
                        totalBytes = if (release.apkSize > 0) release.apkSize else finalFile.length(),
                        downloadError = "",
                        installError = "",
                        awaitingPermission = false,
                        installerLaunched = false,
                    )
                }
            } catch (cancelled: CancellationException) {
                partFile.delete()
                if (promoted) finalFile.delete()
                _state.update {
                    it.copy(
                        phase = UpdatePhase.IDLE,
                        downloadedBytes = 0L,
                        totalBytes = it.available?.apkSize ?: 0L,
                        downloadError = "",
                        verificationFailed = false,
                        installError = "",
                        readyPath = "",
                        awaitingPermission = false,
                        installerLaunched = false,
                    )
                }
                throw cancelled
            } catch (e: Exception) {
                partFile.delete()
                if (promoted) finalFile.delete()
                _state.update {
                    it.copy(
                        phase = UpdatePhase.IDLE,
                        downloadedBytes = 0L,
                        totalBytes = it.available?.apkSize ?: 0L,
                        downloadError = friendlyUpdateError(e),
                        verificationFailed = verificationStage,
                        installError = "",
                        readyPath = "",
                        awaitingPermission = false,
                        installerLaunched = false,
                    )
                }
            }
        }
        if (_state.value.phase == UpdatePhase.READY_TO_INSTALL) {
            installReadyUpdate()
        }
    }

    fun ignoreAvailable() {
        val release = _state.value.available ?: return
        store.saveIgnoredVersion(release.version)
        deleteAllUpdateFiles()
        _state.update {
            it.copy(
                availableIgnored = true,
                phase = UpdatePhase.IDLE,
                downloadedBytes = 0L,
                totalBytes = it.available?.apkSize ?: 0L,
                downloadError = "",
                verificationFailed = false,
                readyPath = "",
                awaitingPermission = false,
                installerLaunched = false,
                installError = "",
            )
        }
    }

    fun onAppResumed() {
        val snapshot = _state.value
        if (snapshot.phase == UpdatePhase.READY_TO_INSTALL &&
            snapshot.awaitingPermission &&
            UpdateInstaller.canInstall(context)
        ) {
            _state.update { it.copy(awaitingPermission = false) }
            installReadyUpdate()
        }
    }

    fun installReadyUpdate(): Boolean {
        val snapshot = _state.value
        val file = snapshot.readyPath.takeIf { it.isNotBlank() }?.let(::File)
        if (snapshot.phase != UpdatePhase.READY_TO_INSTALL || file == null || !file.isFile) {
            _state.update {
                it.copy(
                    phase = UpdatePhase.IDLE,
                    readyPath = "",
                    awaitingPermission = false,
                    downloadedBytes = 0L,
                    totalBytes = it.available?.apkSize ?: 0L,
                    verificationFailed = false,
                    installError = "安装包不存在，请重新下载",
                )
            }
            return false
        }
        if (!UpdateInstaller.canInstall(context)) {
            _state.update { it.copy(awaitingPermission = true, installError = "") }
            val opened = UpdateInstaller.openUnknownSourcesSettings(context)
            if (opened.isFailure) {
                _state.update { it.copy(installError = "无法打开安装权限设置") }
            }
            return false
        }
        val result = UpdateInstaller.launchInstaller(context, file)
        return if (result.isSuccess) {
            _state.update {
                it.copy(
                    awaitingPermission = false,
                    installerLaunched = true,
                    installError = "",
                )
            }
            true
        } else {
            val detail = friendlyUpdateError(result.exceptionOrNull())
            _state.update { it.copy(installError = "无法启动系统安装器：$detail") }
            false
        }
    }

    fun reportInstallError(message: String) {
        if (message.isNotBlank()) {
            _state.update { it.copy(installError = message) }
        }
    }

    private fun isStillRelevant(release: UpdateRelease, normalizedCurrent: String): Boolean =
        when (val currentChannel = channel) {
            is UpdateChannel.Disabled -> false
            is UpdateChannel.Alpha -> release.channel == UpdateChannelKind.ALPHA &&
                release.slug == currentChannel.slug &&
                UpdateVersions.normalize(release.version) != normalizedCurrent
            UpdateChannel.Stable -> release.channel == UpdateChannelKind.STABLE &&
                (compareSemVer(release.version, normalizedCurrent) ?: 0) > 0
        }

    private fun channelLabel(channel: UpdateChannel): String = when (channel) {
        UpdateChannel.Stable -> "正式版"
        is UpdateChannel.Alpha -> "Alpha"
        is UpdateChannel.Disabled -> ""
    }

    private fun apkFile(version: String): File {
        val safe = UpdateVersions.normalize(version).replace(Regex("[^A-Za-z0-9._-]"), "_")
        return File(updatesDir, "Sonar-$safe-android.apk")
    }

    private fun deleteAllUpdateFiles() {
        updatesDir.listFiles()?.forEach { if (it.isFile) it.delete() }
    }

    private fun cleanupPartFiles() {
        updatesDir.listFiles()?.forEach { if (it.isFile && it.name.endsWith(".part")) it.delete() }
    }

    private fun cleanupFilesFor(version: String) {
        val keep = apkFile(version).name
        updatesDir.listFiles()?.forEach { file ->
            if (file.isFile && file.name != keep) file.delete()
        }
    }

    private companion object {
        const val AUTO_CHECK_INTERVAL_MS = 24L * 60L * 60L * 1000L
        const val MAX_CHECKSUM_BYTES = 1L * 1024L * 1024L
    }
}

private class SharedPreferencesKeyValueStore(
    private val preferences: android.content.SharedPreferences,
) : KeyValueStore {
    override fun getString(key: String): String? = preferences.getString(key, null)

    override fun putString(key: String, value: String?) {
        val editor = preferences.edit()
        if (value == null) editor.remove(key) else editor.putString(key, value)
        editor.apply()
    }
}

internal fun readInstalledAppInfo(context: Context): InstalledAppInfo {
    val manager = context.packageManager
    val info = manager.getPackageInfo(context.packageName, PackageManager.PackageInfoFlags.of(0))
    val debuggable = (context.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE) != 0
    return InstalledAppInfo(
        versionName = info.versionName ?: "0.0.0",
        versionCode = info.longVersionCode,
        debuggable = debuggable,
    )
}
