package io.github.sonarapp

import android.app.Application
import android.content.Intent
import android.net.Uri
import android.provider.OpenableColumns
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import mobile.Mobile
import mobile.Transfer
import org.json.JSONArray
import org.json.JSONObject

internal data class Host(val id: String, val name: String, val home: String, val editable: Boolean)
internal data class Peer(val id: String, val name: String)
internal data class Location(val host: Host?, val path: String)
internal data class TransferStatus(val name: String, val bytes: Long = 0, val total: Long = -1)

internal enum class Tab(val title: String) {
    Local("我的文件"), Devices("设备"), Connect("Sonar Connect"),
}

internal class MainViewModel(application: Application) : AndroidViewModel(application) {
    val app = application as SonarApplication
    var tab by mutableStateOf(Tab.Local)
        private set
    var location by mutableStateOf(Location(null, "/"))
        private set
    var files by mutableStateOf(emptyList<Entry>())
        private set
    var folders by mutableStateOf(emptyList<Pair<Folder, Boolean>>())
        private set
    var hosts by mutableStateOf(emptyList<Host>())
        private set
    var peers by mutableStateOf(emptyList<Peer>())
        private set
    var loading by mutableStateOf(false)
        private set
    var loadError by mutableStateOf("")
        private set
    var pairing by mutableStateOf(false)
        private set
    var error by mutableStateOf("")
    var query by mutableStateOf("")
    var grid by mutableStateOf(app.preferences.getBoolean("grid", false))
        private set
    var relay by mutableStateOf(app.preferences.getString("relay", "").orEmpty())
        private set
    var secret by mutableStateOf("")
        private set
    var transfer by mutableStateOf<TransferStatus?>(null)
        private set

    private var contentJob: Job? = null
    private var contentRequest = 0
    private var activeTransfer: Transfer? = null

    init {
        reload()
        refreshDevices()
    }

    fun select(target: Tab) {
        tab = target
        if (target == Tab.Local && location.host != null) open(Location(null, "/"))
        if (target == Tab.Connect || target == Tab.Devices) refreshDevices()
    }

    fun toggleGrid() {
        grid = !grid
        app.preferences.edit().putBoolean("grid", grid).apply()
    }

    fun open(next: Location) {
        location = next
        query = ""
        reload()
    }

    fun up() {
        if (location.path != "/") open(location.copy(path = parentPath(location.path)))
        else if (location.host != null) {
            tab = Tab.Devices
            open(Location(null, "/"))
        }
    }

    fun reload() {
        val current = location
        val request = ++contentRequest
        contentJob?.cancel()
        loading = true
        loadError = ""
        files = emptyList()
        contentJob = viewModelScope.launch {
            try {
                val result = withContext(Dispatchers.IO) {
                    if (current.host == null) {
                        app.documents.list(current.path) to null
                    } else {
                        val raw = app.core.listDirJSON(current.host.id, current.path)
                        runCatching { app.core.refreshHost(current.host.id) }
                        entries(raw) to readHosts().firstOrNull { it.id == current.host.id }
                    }
                }
                files = result.first.sortedWith(compareByDescending<Entry> { it.directory }.thenBy(String.CASE_INSENSITIVE_ORDER) { it.name })
                result.second?.let { location = location.copy(host = it) }
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                loadError = ex.message ?: "无法打开目录"
            } finally {
                if (contentRequest == request) loading = false
            }
        }
        loadFolders()
    }

    fun refreshDevices() = work({
        readHosts() to JSONArray(app.core.listPeersJSON()).let { array ->
            List(array.length()) {
                val p = array.getJSONObject(it)
                Peer(p.getString("fingerprint"), p.getString("name"))
            }
        }
    }) { (devices, clients) ->
        hosts = devices
        peers = clients
    }

    private fun readHosts(): List<Host> {
        val array = JSONArray(app.core.listHostsJSON())
        return List(array.length()) { array.getJSONObject(it) }
            .filter { it.getString("Kind") == "daemon" }
            .map {
                val caps = it.optJSONObject("Capabilities") ?: JSONObject()
                Host(it.getString("ID"), it.getString("Name"), it.getString("HomeDir").ifEmpty { "/" },
                    caps.optBoolean("safeMutations") && caps.optBoolean("writable"))
            }
    }

    private fun loadFolders() = work({ app.documents.folders() }) { folders = it }

    fun addFolder(uri: Uri, flags: Int) = work({ app.documents.add(uri, flags) }) { reload() }
    fun removeFolder(folder: Folder) = work({ app.documents.remove(folder) }) {
        if (location.host == null && (location.path == folder.path || location.path.startsWith(folder.path + "/"))) {
            open(Location(null, "/"))
        } else reload()
    }
    fun share(folder: Folder, enabled: Boolean) = work({ app.documents.share(folder, enabled) }) { loadFolders() }

    fun connect(invite: String) {
        if (pairing) return
        pairing = true
        viewModelScope.launch {
            try {
                val host = withContext(Dispatchers.IO) {
                    val id = app.core.pairConnect(invite.trim(), app.deviceName)
                    readHosts().first { it.id == id }
                }
                refreshDevices()
                tab = Tab.Devices
                open(Location(host, host.home))
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                error = ex.message ?: "无法配对"
            } finally {
                pairing = false
            }
        }
    }

    fun openHost(host: Host) = open(Location(host, host.home))

    fun forget(host: Host) = work({ app.core.forgetHost(host.id) }) {
        if (location.host?.id == host.id) open(Location(null, "/"))
        refreshDevices()
    }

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
            error = "先在「我的文件」中开启至少一个目录的共享"
            return
        }
        runCatching { SharingService.start(app, relay, secret) }
            .onFailure { error = it.message ?: "无法开启共享" }
    }

    fun stopSharing() { app.stopService(Intent(app, SharingService::class.java)) }

    fun modify(action: String, path: String, newPath: String = "") {
        val host = location.host
        work({
            if (host != null) {
                app.core.modifyRemote(host.id, action, path, newPath)
            } else {
                when (action) {
                    "mkdir" -> app.documents.mkdir(path)
                    "rename" -> app.documents.rename(path, newPath)
                    "delete" -> app.documents.delete(path)
                }
            }
        }) { reload() }
    }

    fun uploadName(uri: Uri, result: (String) -> Unit) = work({
        app.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)
            ?.use { if (it.moveToFirst()) it.getString(0) else null }
            ?.takeIf(::validName) ?: "upload"
    }, result)

    fun upload(uri: Uri, name: String) {
        val current = location
        val host = current.host ?: return
        val destination = childPath(current.path, name)
        runTransfer(name) { task ->
            val stage = app.temporaryFile()
            try {
                app.contentResolver.openInputStream(uri)?.use { input ->
                    stage.outputStream().use { output ->
                        val buffer = ByteArray(256 * 1024)
                        while (true) {
                            check(!task.cancelled()) { "传输已取消" }
                            val count = input.read(buffer)
                            if (count < 0) break
                            output.write(buffer, 0, count)
                        }
                    }
                } ?: throw java.io.IOException("无法读取选中的文件")
                app.core.uploadFile(task, host.id, destination, stage.absolutePath)
            } finally {
                stage.delete()
            }
        }
    }

    fun download(entry: Entry, target: String, name: String) {
        val host = location.host ?: return
        val destination = childPath(target, name)
        runTransfer(name) { task ->
            val stage = app.temporaryFile()
            try {
                app.core.downloadFile(task, host.id, entry.path, stage.absolutePath)
                app.documents.save(destination, stage, cancelled = task::cancelled)
            } finally {
                stage.delete()
            }
        }
    }

    private fun runTransfer(name: String, block: (Transfer) -> Unit) {
        if (activeTransfer != null || transfer != null) return
        transfer = TransferStatus(name)
        viewModelScope.launch {
            var task: Transfer? = null
            var ticker: Job? = null
            try {
                task = withContext(Dispatchers.IO) { Mobile.newTransfer() }
                activeTransfer = task
                val current = task
                ticker = launch {
                    while (true) {
                        transfer = TransferStatus(name, current.bytesDone(), current.bytesTotal())
                        delay(200)
                    }
                }
                withContext(Dispatchers.IO) { block(current) }
                reload()
            } catch (ex: CancellationException) {
                throw ex
            } catch (ex: Exception) {
                error = if (task?.cancelled() == true) "传输已取消" else ex.message ?: "传输失败"
            } finally {
                ticker?.cancel()
                task?.cancel()
                activeTransfer = null
                transfer = null
            }
        }
    }

    fun cancelTransfer() { activeTransfer?.cancel() }

    override fun onCleared() {
        cancelTransfer()
        super.onCleared()
    }

    fun localDirs(path: String, result: (List<Entry>) -> Unit) =
        work({ app.documents.list(path).filter { it.directory } }, result)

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
