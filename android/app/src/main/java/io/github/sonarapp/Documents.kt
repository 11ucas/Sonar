package io.github.sonarapp

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.DocumentsContract
import android.provider.DocumentsContract.Document
import android.system.Os
import android.system.OsConstants
import android.webkit.MimeTypeMap
import androidx.core.content.ContextCompat
import mobile.ShareAccess
import mobile.SharedDocuments
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.IOException
import java.time.Instant

private const val STORAGE_AUTHORITY = "com.android.externalstorage.documents"
private const val FOLDERS = "folders"
private const val PENDING = "pending-documents"
private const val MEDIA_VISUAL = "media-visual"
private const val MEDIA_AUDIO = "media-audio"

internal data class MediaAccess(
    val visualEnabled: Boolean,
    val visualPermission: String,
    val audioEnabled: Boolean,
    val audioPermission: Boolean,
)

internal data class Entry(
    val path: String,
    val name: String,
    val directory: Boolean,
    val size: Long = 0,
    val modified: Long = 0,
    val mime: String = Document.MIME_TYPE_DIR,
) {
    fun json() = JSONObject()
        .put("path", path)
        .put("name", name)
        .put("isDir", directory)
        .put("isHidden", name.startsWith("."))
        .put("size", size)
        .put("mimeType", mime)
        .put("modTime", Instant.ofEpochMilli(modified).toString())
        .put("ext", if (directory) "" else name.substringAfterLast('.', "").let { if (it.isEmpty()) "" else ".$it" })

    companion object {
        fun parse(json: JSONObject) = Entry(
            path = json.getString("path"),
            name = json.getString("name"),
            directory = json.getBoolean("isDir"),
            size = json.optLong("size"),
        )
    }
}

internal fun entries(raw: String): List<Entry> = JSONArray(raw).let { array ->
    List(array.length()) { Entry.parse(array.getJSONObject(it)) }
}

internal fun validName(name: String) =
    name.isNotEmpty() && name != "." && name != ".." && name.none { it == '/' || it == '\\' || it == '\u0000' }

internal fun childPath(parent: String, name: String): String {
    require(validName(name)) { "请输入有效的文件名" }
    return parent.trimEnd('/') + "/" + name
}

internal fun parentPath(path: String): String = path.substringBeforeLast('/').ifEmpty { "/" }

internal fun overlappingTrees(first: String, second: String): Boolean {
    val a = first.trimEnd('/')
    val b = second.trimEnd('/')
    return a.equals(b, true) || a.startsWith("$b/", true) || b.startsWith("$a/", true)
}

internal fun storageLocation(treeId: String): String {
    val volume = treeId.substringBefore(':', treeId)
    val relative = treeId.substringAfter(':', "").trim('/')
    val volumeName = if (volume.equals("primary", ignoreCase = true)) "内部存储" else volume
    return if (relative.isEmpty()) volumeName else "$volumeName/$relative"
}

internal data class Folder(
    val name: String,
    val uri: Uri,
    val shared: Boolean,
    val version: Long,
) {
    val path get() = "/$name"
    val treeId get() = DocumentsContract.getTreeDocumentId(uri)
    val document get() = DocumentsContract.buildDocumentUriUsingTree(uri, treeId)
    val location get() = storageLocation(treeId)
}

internal class Documents(context: Context) {
    private val appContext = context.applicationContext ?: context
    private val resolver = context.contentResolver
    private val prefs = context.getSharedPreferences("sonar-documents", Context.MODE_PRIVATE)
    private val lock = Any()
    private var sequence = 0L
    private var roots = load()
    private val inProgress = mutableSetOf<String>()
    private val activeDocuments = mutableSetOf<String>()
    private val deferredReleases = mutableMapOf<Uri, String>()
    private val media = MediaLibrary(context)
    @Volatile
    private var mediaEpoch = 1L
    private var mediaSignature = ""
    private val columns = arrayOf(
        Document.COLUMN_DOCUMENT_ID, Document.COLUMN_DISPLAY_NAME, Document.COLUMN_MIME_TYPE,
        Document.COLUMN_SIZE, Document.COLUMN_LAST_MODIFIED,
    )
    val shared: SharedDocuments = ShareBridge()

    init {
        for (pending in prefs.getStringSet(PENDING, emptySet()).orEmpty().toList()) {
            cleanIncomplete(pending)
        }
        sanitizeReservedRoots()
        refreshMediaAccess()
    }

    private fun load(): List<Folder> {
        val array = JSONArray(prefs.getString(FOLDERS, "[]"))
        return List(array.length()) {
            val record = array.getJSONObject(it)
            Folder(record.getString("name"), Uri.parse(record.getString("uri")), record.getBoolean("shared"), ++sequence)
        }
    }

    private fun store(value: List<Folder>) {
        val json = JSONArray(value.map {
            JSONObject().put("name", it.name).put("uri", it.uri.toString()).put("shared", it.shared)
        })
        check(prefs.edit().putString(FOLDERS, json.toString()).commit()) { "无法保存目录设置" }
        roots = value
    }

    private fun sanitizeReservedRoots() {
        if (roots.none { isReservedMediaRootName(it.name) }) return
        val used = roots.map { it.name.lowercase() }.toMutableSet()
        val fixed = roots.map { root ->
            if (!isReservedMediaRootName(root.name)) {
                root
            } else {
                var index = 2
                var candidate: String
                do {
                    candidate = "${root.name} ($index)"
                    index++
                } while (candidate.lowercase() in used)
                used.add(candidate.lowercase())
                root.copy(name = candidate, version = ++sequence)
            }
        }
        store(fixed)
    }

    private fun granted(permission: String): Boolean =
        ContextCompat.checkSelfPermission(appContext, permission) == PackageManager.PERMISSION_GRANTED

    private fun visualPermission(): String {
        if (granted(Manifest.permission.READ_MEDIA_IMAGES) || granted(Manifest.permission.READ_MEDIA_VIDEO)) {
            return "full"
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE &&
            granted(Manifest.permission.READ_MEDIA_VISUAL_USER_SELECTED)
        ) {
            return "partial"
        }
        return "none"
    }

    private fun hasAudioPermission(): Boolean = granted(Manifest.permission.READ_MEDIA_AUDIO)

    private fun visualEnabled(): Boolean =
        prefs.getBoolean(MEDIA_VISUAL, false) && visualPermission() != "none"

    private fun audioEnabled(): Boolean =
        prefs.getBoolean(MEDIA_AUDIO, false) && hasAudioPermission()

    private fun mediaEnabled(kind: MediaKind): Boolean = when (kind) {
        MediaKind.Photos, MediaKind.Videos -> visualEnabled()
        MediaKind.Audio -> audioEnabled()
    }

    fun mediaState(): MediaAccess = MediaAccess(
        visualEnabled = visualEnabled(),
        visualPermission = visualPermission(),
        audioEnabled = audioEnabled(),
        audioPermission = hasAudioPermission(),
    )

    fun mediaPermissionRequest(audio: Boolean): Array<String> {
        if (audio) return arrayOf(Manifest.permission.READ_MEDIA_AUDIO)
        return buildList {
            add(Manifest.permission.READ_MEDIA_IMAGES)
            add(Manifest.permission.READ_MEDIA_VIDEO)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                add(Manifest.permission.READ_MEDIA_VISUAL_USER_SELECTED)
            }
        }.toTypedArray()
    }

    fun hasMediaPermission(audio: Boolean): Boolean =
        if (audio) hasAudioPermission() else visualPermission() != "none"

    fun setMediaVisualEnabled(enabled: Boolean) {
        check(prefs.edit().putBoolean(MEDIA_VISUAL, enabled).commit()) { "无法保存媒体设置" }
        refreshMediaAccess()
    }

    fun setMediaAudioEnabled(enabled: Boolean) {
        check(prefs.edit().putBoolean(MEDIA_AUDIO, enabled).commit()) { "无法保存媒体设置" }
        refreshMediaAccess()
    }

    @Synchronized
    fun refreshMediaAccess() {
        val visualPerm = visualPermission()
        val audioPerm = hasAudioPermission()
        if (prefs.getBoolean(MEDIA_VISUAL, false) && visualPerm == "none") {
            prefs.edit().putBoolean(MEDIA_VISUAL, false).commit()
        }
        if (prefs.getBoolean(MEDIA_AUDIO, false) && !audioPerm) {
            prefs.edit().putBoolean(MEDIA_AUDIO, false).commit()
        }
        val signature = listOf(
            prefs.getBoolean(MEDIA_VISUAL, false).toString(),
            prefs.getBoolean(MEDIA_AUDIO, false).toString(),
            visualPerm,
            audioPerm.toString(),
        ).joinToString("|")
        if (signature != mediaSignature) {
            mediaSignature = signature
            mediaEpoch++
            media.invalidate()
        }
    }

    private fun mediaRootEntries(): List<Entry> = buildList {
        if (visualEnabled()) {
            add(Entry(MediaKind.Photos.root, MediaKind.Photos.rootName, true))
            add(Entry(MediaKind.Videos.root, MediaKind.Videos.rootName, true))
        }
        if (audioEnabled()) {
            add(Entry(MediaKind.Audio.root, MediaKind.Audio.rootName, true))
        }
    }

    private fun mediaTarget(path: String): MediaKind? {
        val kind = mediaKindForPath(path) ?: return null
        if (!mediaEnabled(kind)) throw IOException("目录不可用或授权已撤销")
        return kind
    }

    private fun rejectMediaWrite(path: String) {
        if (mediaKindForPath(path) != null) throw IOException("此位置仅可阅读")
    }

    fun favoritesJson(): String {
        refreshMediaAccess()
        val items = JSONArray()
        items.put(JSONObject().put("kind", "home").put("path", "/"))
        if (visualEnabled()) {
            items.put(JSONObject().put("kind", "photos").put("path", MediaKind.Photos.root).put("readOnly", true))
            items.put(JSONObject().put("kind", "videos").put("path", MediaKind.Videos.root).put("readOnly", true))
        }
        if (audioEnabled()) {
            items.put(JSONObject().put("kind", "audio").put("path", MediaKind.Audio.root).put("readOnly", true))
        }
        return items.toString()
    }

    private fun allowed(uri: Uri) = resolver.persistedUriPermissions.any {
        it.uri == uri && it.isReadPermission && it.isWritePermission
    }

    fun folders(): List<Pair<Folder, Boolean>> = synchronized(lock) {
        roots.map { it to allowed(it.uri) }
    }

    fun add(uri: Uri, flags: Int) = synchronized(lock) {
        require(uri.authority == STORAGE_AUTHORITY && DocumentsContract.isTreeUri(uri)) {
            "请选择设备存储中的本地子目录"
        }
        val id = DocumentsContract.getTreeDocumentId(uri)
        val relative = id.substringAfter(':', "")
        require(relative.isNotEmpty()) { "请选择设备存储中的子目录" }
        val storageFlags = Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION
        require(flags and storageFlags == storageFlags) { "此目录需要读写授权" }
        val alreadyAllowed = allowed(uri)
        resolver.takePersistableUriPermission(uri, storageFlags)
        deferredReleases.remove(uri)
        for (pending in prefs.getStringSet(PENDING, emptySet()).orEmpty().toList()) {
            val document = Uri.parse(pending.substringAfter('|'))
            if (DocumentsContract.isTreeUri(document) && DocumentsContract.getTreeDocumentId(document) == id) {
                if (pending !in activeDocuments) cleanIncomplete(pending)
            }
        }
        val existing = roots.firstOrNull { it.uri == uri }
        if (existing != null) {
            store(roots.map { if (it == existing) it.copy(shared = it.shared && alreadyAllowed, version = ++sequence) else it })
        } else {
            val name = relative.substringAfterLast('/').takeIf(::validName) ?: "Folder"
            val alias = generateSequence(1) { it + 1 }.map { if (it == 1) name else "$name ($it)" }
                .first { candidate -> roots.none { it.name == candidate } && !isReservedMediaRootName(candidate) }
            store(roots + Folder(alias, uri, false, ++sequence))
        }
    }

    fun remove(folder: Folder) = synchronized(lock) {
        store(roots.filterNot { it.uri == folder.uri })
        if (inProgress.any { it.startsWith(folder.path + "/") }) {
            deferredReleases[folder.uri] = folder.path
        } else {
            release(folder.uri)
        }
    }

    private fun release(uri: Uri) {
        if (allowed(uri)) {
            resolver.releasePersistableUriPermission(
                uri,
                Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION,
            )
        }
    }

    fun rename(folder: Folder, newName: String) = synchronized(lock) {
        val name = newName.trim()
        require(name.length in 1..32) { "目录名称需为 1–32 个字符" }
        require(validName(name)) { "目录名称包含不支持的字符" }
        require(!isReservedMediaRootName(name)) { "目录名称为系统保留" }
        val root = roots.firstOrNull { it.uri == folder.uri } ?: throw IOException("找不到该目录")
        require(roots.none { it != root && it.name == name }) { "已存在同名目录" }
        store(roots.map { if (it == root) it.copy(name = name, version = ++sequence) else it })
    }

    fun share(folder: Folder, enabled: Boolean) = synchronized(lock) {
        val root = roots.first { it.uri == folder.uri }
        if (enabled) {
            require(allowed(root.uri)) { "请重新授权此目录" }
            require(roots.none {
                it != root && it.shared && allowed(it.uri) && overlappingTrees(root.treeId, it.treeId)
            }) { "请先关闭与此目录重叠的共享" }
        }
        store(roots.map { if (it == root) it.copy(shared = enabled, version = ++sequence) else it })
    }

    private fun segments(path: String): List<String> {
        require(path.startsWith('/')) { "无效目录" }
        if (path == "/") return emptyList()
        return path.drop(1).split('/').also { require(it.all(::validName)) { "无效目录" } }
    }

    private fun root(path: String, sharedOnly: Boolean): Folder {
        val name = segments(path).firstOrNull()
        return roots.firstOrNull { it.name == name && (!sharedOnly || it.shared) && allowed(it.uri) }
            ?: throw IOException("目录不可用或授权已撤销")
    }

    private data class DocumentEntry(val uri: Uri, val entry: Entry)

    private fun children(tree: Folder, parent: Uri, path: String): List<DocumentEntry> {
        val children = DocumentsContract.buildChildDocumentsUriUsingTree(tree.uri, DocumentsContract.getDocumentId(parent))
        return resolver.query(children, columns, null, null, null)?.use { query ->
            buildList {
                while (query.moveToNext()) {
                    val name = query.getString(1) ?: continue
                    if (!validName(name)) continue
                    val child = childPath(path, name)
                    if (child in inProgress) continue
                    val mime = query.getString(2) ?: "application/octet-stream"
                    add(
                        DocumentEntry(
                            DocumentsContract.buildDocumentUriUsingTree(tree.uri, query.getString(0)),
                            Entry(child, name, mime == Document.MIME_TYPE_DIR, query.getLong(3), query.getLong(4), mime),
                        ),
                    )
                }
            }
        } ?: throw IOException("无法读取目录")
    }

    private fun document(tree: Folder, path: String): DocumentEntry {
        var current = DocumentEntry(tree.document, Entry(tree.path, tree.name, true))
        for (name in segments(path).drop(1)) {
            check(current.entry.directory) { "此项目不是目录" }
            current = children(tree, current.uri, current.entry.path).firstOrNull { it.entry.name == name }
                ?: throw IOException("找不到 $name")
        }
        return current
    }

    fun list(path: String, sharedOnly: Boolean = false): List<Entry> = synchronized(lock) {
        if (path == "/") {
            roots.filter { (!sharedOnly || it.shared) && allowed(it.uri) }
                .map { Entry(it.path, it.name, true) } + mediaRootEntries()
        } else {
            val tree = root(path, sharedOnly)
            val parent = document(tree, path)
            check(parent.entry.directory) { "此项目不是目录" }
            children(tree, parent.uri, path).map { it.entry }
        }
    }

    private fun target(path: String, sharedOnly: Boolean): Pair<Folder, DocumentEntry> {
        require(segments(path).size >= 2) { "请在已授权目录内操作" }
        val tree = root(path, sharedOnly)
        val parent = document(tree, parentPath(path))
        check(parent.entry.directory) { "此项目不是目录" }
        val name = path.substringAfterLast('/')
        check(path !in inProgress && children(tree, parent.uri, parent.entry.path).none { it.entry.name == name }) {
            "已存在同名项目，请更换名称"
        }
        return tree to parent
    }

    private fun displayName(uri: Uri): String {
        return resolver.query(uri, arrayOf(Document.COLUMN_DISPLAY_NAME), null, null, null)?.use {
            if (it.moveToFirst()) it.getString(0) else null
        } ?: throw IOException("无法读取文件名")
    }

    fun mkdir(path: String, sharedOnly: Boolean = false) = synchronized(lock) {
        rejectMediaWrite(path)
        val (_, parent) = target(path, sharedOnly)
        val name = path.substringAfterLast('/')
        val uri = DocumentsContract.createDocument(resolver, parent.uri, Document.MIME_TYPE_DIR, name)
            ?: throw IOException("无法新建文件夹")
        check(displayName(uri) == name) { "文件夹已用其他名称创建，请刷新" }
    }

    fun rename(oldPath: String, newPath: String, sharedOnly: Boolean = false) = synchronized(lock) {
        rejectMediaWrite(oldPath)
        rejectMediaWrite(newPath)
        require(parentPath(oldPath) == parentPath(newPath)) { "只能在同一目录中重命名" }
        if (oldPath == newPath) return@synchronized
        val (tree, _) = target(newPath, sharedOnly)
        val name = newPath.substringAfterLast('/')
        val source = document(tree, oldPath)
        val renamed = DocumentsContract.renameDocument(resolver, source.uri, name) ?: source.uri
        check(displayName(renamed) == name) { "系统使用了不同的名称，请刷新" }
    }

    fun delete(path: String, sharedOnly: Boolean = false) = synchronized(lock) {
        rejectMediaWrite(path)
        val source = document(root(path, sharedOnly), path)
        require(!source.entry.directory) { "手机共享区只能删除文件" }
        check(DocumentsContract.deleteDocument(resolver, source.uri)) { "删除失败" }
    }

    private fun documentIdentity(uri: Uri): String {
        val fd = resolver.openFileDescriptor(uri, "r") ?: throw IOException("无法打开新文件")
        return fd.use {
            val stat = Os.fstat(it.fileDescriptor)
            check(OsConstants.S_ISREG(stat.st_mode)) { "请选择文件" }
            "${stat.st_dev}:${stat.st_ino}"
        }
    }

    private fun journal(record: String, add: Boolean) {
        val value = prefs.getStringSet(PENDING, emptySet()).orEmpty().toMutableSet()
        if (add) value.add(record) else value.remove(record)
        check(prefs.edit().putStringSet(PENDING, value).commit()) { "无法记录文件传输" }
    }

    private fun cleanIncomplete(record: String) = synchronized(lock) {
        val uri = Uri.parse(record.substringAfter('|'))
        if (uri.authority == STORAGE_AUTHORITY) {
            runCatching {
                if (documentIdentity(uri) == record.substringBefore('|')) {
                    check(DocumentsContract.deleteDocument(resolver, uri)) { "无法清理未传完的文件" }
                }
                journal(record, false)
            }
        }
    }

    fun save(
        path: String,
        stagingFile: File,
        sharedOnly: Boolean = false,
        cancelled: () -> Boolean,
        expectedVersion: Long? = null,
    ) {
        rejectMediaWrite(path)
        val name = path.substringAfterLast('/')
        val mime = MimeTypeMap.getSingleton().getMimeTypeFromExtension(name.substringAfterLast('.', "").lowercase())
            ?: "application/octet-stream"
        val (created, version, pending) = synchronized(lock) {
            val (folder, parent) = target(path, sharedOnly)
            check(expectedVersion == null || expectedVersion == folder.version) { "目录授权已变更" }
            val uri = DocumentsContract.createDocument(resolver, parent.uri, mime, name)
                ?: throw IOException("无法创建文件")
            val record = try {
                val record = "${documentIdentity(uri)}|$uri"
                check(displayName(uri) == name) { "已存在同名文件或系统无法保留原文件名" }
                journal(record, true)
                record
            } catch (error: Exception) {
                runCatching { DocumentsContract.deleteDocument(resolver, uri) }
                throw error
            }
            inProgress.add(path)
            activeDocuments.add(record)
            Triple(uri, folder.version, record)
        }
        var complete = false
        try {
            val stream = resolver.openOutputStream(created, "w") ?: throw IOException("无法打开新文件")
            stream.use { output ->
                stagingFile.inputStream().use { input ->
                    val buffer = ByteArray(256 * 1024)
                    while (true) {
                        check(!cancelled() && synchronized(lock) { root(path, sharedOnly).version == version }) {
                            "传输已取消或目录授权已变更"
                        }
                        val count = input.read(buffer)
                        if (count < 0) break
                        output.write(buffer, 0, count)
                    }
                }
            }
            check(!cancelled()) { "传输已取消" }
            synchronized(lock) {
                check(root(path, sharedOnly).version == version) { "目录授权已变更" }
                journal(pending, false)
                complete = true
            }
        } finally {
            synchronized(lock) {
                if (!complete) cleanIncomplete(pending)
                inProgress.remove(path)
                activeDocuments.remove(pending)
                val releases = deferredReleases.filterValues { folder ->
                    inProgress.none { it.startsWith(folder + "/") }
                }
                for (uri in releases.keys) {
                    runCatching { release(uri) }
                    deferredReleases.remove(uri)
                }
            }
        }
    }

    private inner class ShareBridge : SharedDocuments {
        override fun listJSON(path: String): String {
            mediaTarget(path)?.let { kind ->
                return JSONArray(media.list(kind, path).map(Entry::json)).toString()
            }
            return synchronized(lock) { JSONArray(list(path, true).map(Entry::json)).toString() }
        }

        override fun statJSON(path: String): String {
            mediaTarget(path)?.let { kind ->
                val entry = media.stat(kind, path) ?: throw IOException("找不到 ${path.substringAfterLast('/')}")
                return entry.json().toString()
            }
            return synchronized(lock) {
                val entry = if (path == "/") Entry("/", "Android", true) else document(root(path, true), path).entry
                entry.json().toString()
            }
        }

        override fun accessVersion(path: String): Long {
            mediaTarget(path)?.let { return mediaEpoch }
            return synchronized(lock) { root(path, true).version }
        }

        override fun openReadFD(path: String): Long {
            mediaTarget(path)?.let { kind ->
                return media.openReadFD(kind, path)
            }
            return synchronized(lock) {
                val source = document(root(path, true), path)
                check(!source.entry.directory) { "请选择文件" }
                val fd = resolver.openFileDescriptor(source.uri, "r") ?: throw IOException("无法打开文件")
                fd.use { it.detachFd().toLong() }
            }
        }

        override fun favoritesJSON(): String = favoritesJson()

        override fun saveNewFile(path: String, stagingFile: String, access: ShareAccess) {
            rejectMediaWrite(path)
            val version = accessVersion(path)
            check(!access.cancelled()) { "目录授权已变更" }
            save(path, File(stagingFile), true, access::cancelled, version)
        }

        override fun makeDirectory(path: String) {
            rejectMediaWrite(path)
            mkdir(path, true)
        }

        override fun renameDocument(oldPath: String, newPath: String) {
            rejectMediaWrite(oldPath)
            rejectMediaWrite(newPath)
            rename(oldPath, newPath, true)
        }

        override fun deleteFile(path: String) {
            rejectMediaWrite(path)
            delete(path, true)
        }
    }
}
