package io.github.sonarapp

import android.app.Application
import android.content.Intent
import android.net.Uri
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import io.github.sonarapp.updater.UpdateCheckResult
import io.github.sonarapp.updater.UpdatePhase
import org.json.JSONArray
import java.io.IOException

internal data class Peer(
    val id: String,
    val name: String,
    val platform: String = "",
    val pairedAt: Long = 0,
    val path: String = "",
    val address: String = "",
)

internal fun peerPathLabel(path: String): String = when (path) {
    "lan" -> "局域网直连"
    "relay" -> "经中转"
    else -> "未连接"
}

internal data class FolderItem(val folder: Folder, val allowed: Boolean)

internal data class PairingRequest(
    val raw: String,
    val deviceName: String,
    val platform: String,
    val relayUrl: String,
    val sessionId: String,
)

internal enum class PairingPhase { Choosing, Starting, Waiting, Connected, Failed }

internal data class PendingPairing(
    val request: PairingRequest,
    val selected: Set<String>,
    val phase: PairingPhase = PairingPhase.Choosing,
    val error: String = "",
    val expired: Boolean = false,
)

internal data class ScanNotice(val message: String, val transient: Boolean)

internal class MainViewModel(application: Application) : AndroidViewModel(application) {
    val app = application as SonarApplication
    val updateState = app.updater.state

    var updateSheetOpen by mutableStateOf(false)
        private set
    var folders by mutableStateOf(emptyList<FolderItem>())
        private set
    var mediaState by mutableStateOf(MediaAccess(false, "none", false, false))
        private set
    var peers by mutableStateOf(emptyList<Peer>())
        private set
    var pendingPairing by mutableStateOf<PendingPairing?>(null)
        private set
    var pairingNotice by mutableStateOf("")
        private set
    var scanNotice by mutableStateOf<ScanNotice?>(null)
        private set
    var scanBusy by mutableStateOf(false)
        private set
    var message by mutableStateOf<String?>(null)
        private set
    var deviceName by mutableStateOf(app.deviceName)
        private set
    var themeMode by mutableStateOf(app.themeMode)
        private set

    private var pairingJob: Job? = null
    private var startedSharingForPairing = false
    private var updateDownloadJob: Job? = null

    init {
        reload()
        viewModelScope.launch { app.updater.autoCheckIfDue() }
    }

    fun reload() {
        viewModelScope.launch {
            withContext(Dispatchers.IO) { app.documents.refreshMediaAccess() }
            loadFoldersNow()
            loadMediaStateNow()
            refreshDevicesNow()
            resumeSharingIfNeeded()
        }
    }

    private suspend fun loadFoldersNow() {
        folders = withContext(Dispatchers.IO) {
            app.documents.folders().map { FolderItem(it.first, it.second) }
        }
    }

    private suspend fun loadMediaStateNow() {
        mediaState = withContext(Dispatchers.IO) { app.documents.mediaState() }
    }

    fun setMediaVisualEnabled(enabled: Boolean) = setMediaEnabled(audio = false, enabled = enabled)

    fun setMediaAudioEnabled(enabled: Boolean) = setMediaEnabled(audio = true, enabled = enabled)

    private fun setMediaEnabled(audio: Boolean, enabled: Boolean) {
        viewModelScope.launch {
            try {
                withContext(Dispatchers.IO) {
                    if (audio) app.documents.setMediaAudioEnabled(enabled)
                    else app.documents.setMediaVisualEnabled(enabled)
                }
                loadMediaStateNow()
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                showMessage(friendlyFolderError(ex.message ?: "无法更新媒体设置"))
            }
        }
    }

    fun applyMediaPermission(audio: Boolean) {
        viewModelScope.launch {
            try {
                val granted = withContext(Dispatchers.IO) { app.documents.hasMediaPermission(audio) }
                if (!granted) {
                    showMessage(if (audio) "未获得音频读取权限" else "未获得照片和视频读取权限")
                } else {
                    withContext(Dispatchers.IO) {
                        if (audio) app.documents.setMediaAudioEnabled(true)
                        else app.documents.setMediaVisualEnabled(true)
                    }
                }
                loadMediaStateNow()
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                showMessage(friendlyFolderError(ex.message ?: "无法更新媒体设置"))
            }
        }
    }

    fun refreshPeers() {
        viewModelScope.launch { refreshDevicesNow() }
    }

    private suspend fun refreshDevicesNow() {
        peers = withContext(Dispatchers.IO) {
            runCatching {
                val array = JSONArray(app.core.listPeersJSON())
                List(array.length()) { index ->
                    val peer = array.getJSONObject(index)
                    Peer(
                        id = peer.getString("fingerprint"),
                        name = peer.optString("name"),
                        platform = peer.optString("platform"),
                        pairedAt = peer.optLong("pairedAt"),
                        path = peer.optString("path"),
                        address = peer.optString("address"),
                    )
                }.sortedWith(compareByDescending<Peer> { it.pairedAt }.thenBy { it.name.lowercase() })
            }.getOrDefault(emptyList())
        }
    }

    fun addFolder(uri: Uri, flags: Int, selectForPairing: Boolean = false) {
        viewModelScope.launch {
            try {
                withContext(Dispatchers.IO) { app.documents.add(uri, flags) }
                loadFoldersNow()
                val pending = pendingPairing
                if (selectForPairing && pending != null) {
                    pairingNotice = ""
                    pendingPairing = pending.copy(
                        selected = pending.selected + uri.toString(),
                        phase = PairingPhase.Choosing,
                        error = "",
                    )
                } else {
                    showMessage("已添加目录")
                }
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                val text = friendlyFolderError(ex.message ?: "无法添加目录")
                if (pendingPairing != null) pairingNotice = text else showMessage(text)
            }
        }
    }

    fun removeFolder(folder: Folder) {
        viewModelScope.launch {
            try {
                withContext(Dispatchers.IO) { app.documents.remove(folder) }
                loadFoldersNow()
                val pending = pendingPairing
                if (pending != null) {
                    pendingPairing = pending.copy(selected = pending.selected - folder.uri.toString())
                }
                refreshDevicesNow()
                showMessage("已移除目录「${folder.name}」")
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                showMessage(friendlyFolderError(ex.message ?: "无法移除目录"))
            }
        }
    }

    fun share(folder: Folder, enabled: Boolean) {
        viewModelScope.launch {
            try {
                withContext(Dispatchers.IO) { app.documents.share(folder, enabled) }
                loadFoldersNow()
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                showMessage(friendlyFolderError(ex.message ?: "无法更新目录共享"))
            }
        }
    }

    fun renameFolder(folder: Folder, newName: String) {
        viewModelScope.launch {
            try {
                withContext(Dispatchers.IO) { app.documents.rename(folder, newName) }
                loadFoldersNow()
                showMessage("已重命名为「${newName.trim()}」")
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                showMessage(friendlyFolderError(ex.message ?: "无法重命名目录"))
            }
        }
    }

    fun revoke(peer: Peer) {
        viewModelScope.launch {
            try {
                withContext(Dispatchers.IO) { app.core.revokePeer(peer.id) }
                refreshDevicesNow()
                showMessage("已断开与「${peer.name.ifEmpty { "电脑" }}」的连接")
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                showMessage(friendlyPairingError(ex.message ?: "操作失败"))
            }
        }
    }

    fun resetShareRoom() {
        viewModelScope.launch {
            try {
                withContext(Dispatchers.IO) { app.core.resetShareRoom() }
                refreshDevicesNow()
                showMessage("已重置共享房间")
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                showMessage(friendlyPairingError(ex.message ?: "重置失败"))
            }
        }
    }

    fun createInvite() {
        viewModelScope.launch {
            try {
                withContext(Dispatchers.IO) { app.core.createInvite() }
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                showMessage("无法重新生成邀请，请稍后重试")
            }
        }
    }

    fun startSharing(relay: String = "") {
        if (!SharingService.canNotify(app)) {
            showMessage("请在系统设置中允许 Sonar 显示共享通知")
            return
        }
        if (!hasShareableContent()) {
            showMessage("先在「目录」中开启至少一个共享目录或只读媒体")
            return
        }
        runCatching { SharingService.start(app, relay) }
            .onFailure { showMessage(it.message ?: "无法开启共享") }
    }

    fun stopSharing() {
        SharingService.stop(app)
        app.shareStatus.value = ShareState()
    }

    /**
     * Resumes sharing after the app is reopened while the user still expects
     * paired computers to reach this phone. Only the saved intent decides: the
     * service never outlives the process, so [shareStatus] alone cannot tell
     * "stopped by the user" apart from "stopped by Android".
     */
    fun resumeSharingIfNeeded() {
        val hasContent = hasShareableContent()
        if (app.sharingIntent && !hasContent) {
            // Nothing left to serve; forget the intent so this stops retrying.
            app.sharingIntent = false
        }
        if (!shouldResumeSharing(app.sharingIntent, app.shareStatus.value.running, hasContent)) {
            return
        }
        if (!SharingService.canNotify(app)) {
            // Keep the intent: the user may only need to re-enable
            // notifications, and a later resume should still work.
            return
        }
        runCatching { SharingService.start(app, app.sharingRelay) }
    }

    private fun hasShareableContent(): Boolean {
        val media = app.documents.mediaState()
        return folders.any { it.allowed && it.folder.shared } || media.visualEnabled || media.audioEnabled
    }

    fun restartSharing() {
        if (!SharingService.canNotify(app)) {
            showMessage("请在系统设置中允许 Sonar 显示共享通知")
            return
        }
        viewModelScope.launch {
            app.stopService(Intent(app, SharingService::class.java))
            app.shareStatus.value = ShareState()
            delay(350)
            val media = withContext(Dispatchers.IO) { app.documents.mediaState() }
            if (folders.none { it.allowed && it.folder.shared } && !media.visualEnabled && !media.audioEnabled) {
                showMessage("先在「目录」中开启至少一个共享目录或只读媒体")
                return@launch
            }
            runCatching { SharingService.start(app, app.sharingRelay) }
                .onFailure { showMessage(it.message ?: "无法开启共享") }
        }
    }

    fun updateDeviceName(value: String) {
        val trimmed = value.trim()
        if (trimmed.isEmpty()) {
            showMessage("设备名称不能为空")
            return
        }
        if (trimmed.length > 32) {
            showMessage("设备名称不能超过 32 个字符")
            return
        }
        app.deviceName = trimmed
        deviceName = trimmed
        showMessage(if (app.shareStatus.value.running) "设备名称已保存，重新连接后生效" else "设备名称已保存")
    }

    fun updateThemeMode(mode: String) {
        app.themeMode = mode
        themeMode = mode
    }

    fun onAppResumed() {
        app.updater.onAppResumed()
    }

    fun openUpdateSheet() {
        if (app.updater.state.value.available != null) updateSheetOpen = true
    }

    fun closeUpdateSheet() {
        updateSheetOpen = false
    }

    fun checkForUpdatesManually() {
        val snapshot = app.updater.state.value
        if (snapshot.checking) return
        if (snapshot.phase == UpdatePhase.DOWNLOADING || snapshot.phase == UpdatePhase.VERIFYING) {
            updateSheetOpen = true
            return
        }
        viewModelScope.launch {
            when (val result = app.updater.check(manual = true)) {
                is UpdateCheckResult.UpdateAvailable -> updateSheetOpen = true
                is UpdateCheckResult.UpToDate -> showMessage(result.message)
                is UpdateCheckResult.Disabled -> showMessage(result.message)
                is UpdateCheckResult.Failed -> showMessage(result.message)
            }
        }
    }

    fun downloadUpdate() {
        if (updateDownloadJob?.isActive == true) return
        updateDownloadJob = viewModelScope.launch { app.updater.downloadAndVerify() }
    }

    fun cancelUpdateDownload() {
        updateDownloadJob?.cancel()
        updateDownloadJob = null
    }

    fun ignoreUpdate() {
        cancelUpdateDownload()
        app.updater.ignoreAvailable()
        updateSheetOpen = false
    }

    fun installUpdate() {
        app.updater.installReadyUpdate()
    }

    fun reportUpdateInstallError(message: String) {
        app.updater.reportInstallError(message)
    }

    fun handleScannedQr(raw: String, onAccepted: () -> Unit) {
        if (scanBusy) return
        val trimmed = raw.trim()
        scanNotice = null
        when (qrKindFor(trimmed)) {
            QrKind.ComputerInvite -> {
                scanNotice = ScanNotice(
                    "这是 Sonar 电脑端的连接码。请在电脑的「添加设备」中选择「用手机扫码」。",
                    transient = false,
                )
                return
            }
            QrKind.Other -> {
                scanNotice = ScanNotice("这不是 Sonar 的配对二维码", transient = true)
                return
            }
            QrKind.Pairing -> Unit
        }
        scanBusy = true
        viewModelScope.launch {
            try {
                val details = withContext(Dispatchers.IO) {
                    parsePairingDetails(app.core.parsePairingQR(trimmed))
                }
                val selection = defaultFolderSelection(
                    folders.map { FolderChoice(it.folder.uri.toString(), it.allowed, it.folder.shared) },
                )
                pendingPairing = PendingPairing(
                    request = PairingRequest(
                        raw = trimmed,
                        deviceName = details.deviceName.trim().ifEmpty { "电脑" },
                        platform = details.platform.trim(),
                        relayUrl = details.relayUrl,
                        sessionId = details.sessionId,
                    ),
                    selected = selection,
                )
                pairingNotice = ""
                scanNotice = null
                onAccepted()
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                scanNotice = ScanNotice("不是有效的 Sonar 配对二维码，请重新扫描", transient = true)
            } finally {
                scanBusy = false
            }
        }
    }

    fun clearScanNotice() {
        scanNotice = null
    }

    fun togglePairingFolder(folder: Folder, selected: Boolean) {
        val pending = pendingPairing ?: return
        val key = folder.uri.toString()
        pairingNotice = ""
        pendingPairing = pending.copy(
            selected = if (selected) pending.selected + key else pending.selected - key,
            error = "",
        )
    }

    fun editPendingPairing() {
        val pending = pendingPairing ?: return
        pairingJob?.cancel()
        pairingJob = null
        pairingNotice = ""
        pendingPairing = pending.copy(phase = PairingPhase.Choosing, error = "", expired = false)
    }

    fun clearPairingNotice() {
        pairingNotice = ""
    }

    fun notifyPairingPermissionDenied() {
        pairingNotice = "需要通知权限才能保持共享，请允许 Sonar 发送通知后重试"
    }

    private fun updatePending(transform: (PendingPairing) -> PendingPairing) {
        val current = pendingPairing ?: return
        pendingPairing = transform(current)
    }

    fun confirmPairing() {
        val pending = pendingPairing ?: return
        if (pending.phase == PairingPhase.Starting || pending.phase == PairingPhase.Waiting) return
        val media = app.documents.mediaState()
        if (pending.selected.isEmpty() && !media.visualEnabled && !media.audioEnabled) {
            pairingNotice = "至少选择一个目录，或在「目录」中开启只读媒体"
            return
        }
        pairingNotice = ""
        pairingJob?.cancel()
        pairingJob = viewModelScope.launch {
            val request = pending.request
            try {
                withContext(Dispatchers.IO) {
                    folders.forEach { item ->
                        val want = item.allowed && item.folder.uri.toString() in pending.selected
                        if (item.allowed && item.folder.shared != want) {
                            app.documents.share(item.folder, want)
                        }
                    }
                }
                loadFoldersNow()
                updatePending { it.copy(phase = PairingPhase.Starting, error = "", expired = false) }
                if (!SharingService.canNotify(app)) {
                    notifyPairingPermissionDenied()
                    updatePending { it.copy(phase = PairingPhase.Choosing) }
                    return@launch
                }
                val currentShare = app.shareStatus.value
                if (!currentShare.running) {
                    startedSharingForPairing = true
                    SharingService.start(app, request.relayUrl)
                }
                updatePending { it.copy(phase = PairingPhase.Waiting) }
                val share = withTimeoutOrNull(20_000) {
                    app.shareStatus.filter {
                        it.running && (it.url.isNotEmpty() || it.state == "error" || it.needsReset)
                    }.first()
                } ?: throw IOException("等待中转连接超时")
                if (share.state == "error" || share.needsReset) {
                    throw IOException(share.error.ifEmpty { "中转服务暂时不可用" })
                }
                withContext(Dispatchers.IO) { app.core.claimPairing(request.raw, share.url) }
                startedSharingForPairing = false
                updatePending { it.copy(phase = PairingPhase.Connected, error = "") }
                refreshDevicesNow()
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                val text = friendlyPairingError(ex.message ?: "连接失败")
                updatePending {
                    it.copy(
                        phase = PairingPhase.Failed,
                        error = text,
                        expired = text.contains("过期") || text.contains("失效"),
                    )
                }
                if (startedSharingForPairing) {
                    stopSharingForPairing()
                }
            }
        }
    }

    fun cancelPendingPairing() {
        pairingJob?.cancel()
        pairingJob = null
        if (startedSharingForPairing) {
            stopSharingForPairing()
        }
        pendingPairing = null
        pairingNotice = ""
    }

    fun dismissPairing() {
        pairingJob = null
        startedSharingForPairing = false
        pendingPairing = null
        pairingNotice = ""
    }

    // A pairing attempt may have started sharing just to hand out an invitation.
    // Rolling it back also clears the saved intent so the next launch stays idle.
    private fun stopSharingForPairing() {
        SharingService.stop(app)
        app.shareStatus.value = ShareState()
        startedSharingForPairing = false
    }

    fun showMessage(text: String) {
        message = text
    }

    fun consumeMessage() {
        message = null
    }
}
