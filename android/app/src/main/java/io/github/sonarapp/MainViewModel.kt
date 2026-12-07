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
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray

internal data class Peer(val id: String, val name: String)

internal class MainViewModel(application: Application) : AndroidViewModel(application) {
    val app = application as SonarApplication
    var folders by mutableStateOf(emptyList<Pair<Folder, Boolean>>())
        private set
    var peers by mutableStateOf(emptyList<Peer>())
        private set
    var error by mutableStateOf("")
    var relay by mutableStateOf(app.preferences.getString("relay", "").orEmpty())
        private set
    var secret by mutableStateOf("")
        private set

    init {
        reload()
    }

    fun reload() {
        loadFolders()
        refreshDevices()
    }

    private fun loadFolders() = work({ app.documents.folders() }) { folders = it }

    fun addFolder(uri: Uri, flags: Int) = work({ app.documents.add(uri, flags) }) { loadFolders() }

    fun removeFolder(folder: Folder) = work({ app.documents.remove(folder) }) {
        loadFolders()
        refreshDevices()
    }

    fun share(folder: Folder, enabled: Boolean) = work({ app.documents.share(folder, enabled) }) {
        loadFolders()
    }

    fun refreshDevices() = work({
        JSONArray(app.core.listPeersJSON()).let { array ->
            List(array.length()) {
                val peer = array.getJSONObject(it)
                Peer(peer.getString("fingerprint"), peer.getString("name"))
            }
        }
    }) { peers = it }

    fun createInvite() = work({ app.core.createInvite() }) {}

    fun resetShareRoom() = work({ app.core.resetShareRoom() }) { refreshDevices() }

    fun revoke(peer: Peer) = work({ app.core.revokePeer(peer.id) }) { refreshDevices() }

    fun config(relay: String, secret: String) {
        this.relay = relay.trim()
        this.secret = secret
        app.preferences.edit().putString("relay", this.relay).apply()
    }

    fun startSharing() {
        if (!SharingService.canNotify(app)) {
            error = "请在系统设置中允许 Sonar 显示共享通知"
            return
        }
        if (folders.none { (folder, allowed) -> folder.shared && allowed }) {
            error = "先在「授权目录」中开启至少一个目录的共享"
            return
        }
        runCatching { SharingService.start(app, relay, secret) }
            .onFailure { error = it.message ?: "无法开启共享" }
    }

    fun stopSharing() {
        app.stopService(Intent(app, SharingService::class.java))
    }

    private fun <T> work(block: () -> T, done: (T) -> Unit): Job = viewModelScope.launch {
        try {
            val result = withContext(Dispatchers.IO) { block() }
            done(result)
        } catch (ex: CancellationException) {
            throw ex
        } catch (ex: Exception) {
            error = ex.message ?: "操作失败"
        }
    }
}
