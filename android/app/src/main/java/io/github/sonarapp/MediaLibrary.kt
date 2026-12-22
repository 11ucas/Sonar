package io.github.sonarapp

import android.content.ContentUris
import android.content.Context
import android.net.Uri
import android.os.SystemClock
import android.provider.MediaStore
import java.io.IOException

internal enum class MediaKind(val root: String, val rootName: String) {
    Photos("/Photos", "Photos"),
    Videos("/Videos", "Videos"),
    Audio("/Audio", "Audio"),
}

internal val RESERVED_MEDIA_ROOT_NAMES: List<String> = MediaKind.entries.map { it.rootName }

internal fun isReservedMediaRootName(name: String): Boolean =
    RESERVED_MEDIA_ROOT_NAMES.any { it.equals(name.trim(), ignoreCase = true) }

internal fun mediaKindForPath(path: String): MediaKind? =
    MediaKind.entries.firstOrNull { path == it.root || path.startsWith(it.root + "/") }

internal data class MediaRow(
    val id: Long,
    val volume: String,
    val name: String,
    val relativePath: String,
    val size: Long,
    val modifiedMs: Long,
    val mime: String,
)

internal data class MediaRef(val volume: String, val id: Long)

internal data class MediaSnapshot(
    val entriesByDir: Map<String, List<Entry>>,
    val entriesByPath: Map<String, Entry>,
    val files: Map<String, MediaRef>,
)

internal fun mediaRelativeSegments(raw: String): List<String>? {
    val trimmed = raw.trim('/')
    if (trimmed.isEmpty()) return emptyList()
    val parts = trimmed.split('/')
    if (parts.any { it.isEmpty() || !validName(it) }) return null
    return parts
}

internal fun uniqueMediaName(name: String, used: Set<String>): String {
    if (name !in used) return name
    val dot = name.lastIndexOf('.')
    val base = if (dot > 0) name.substring(0, dot) else name
    val ext = if (dot > 0) name.substring(dot) else ""
    var index = 2
    while (true) {
        val candidate = "$base ($index)$ext"
        if (candidate !in used) return candidate
        index++
    }
}

internal fun buildMediaSnapshot(root: String, rows: List<MediaRow>): MediaSnapshot {
    val dirs = mutableMapOf<String, MutableList<Entry>>()
    val byPath = mutableMapOf<String, Entry>()
    val files = mutableMapOf<String, MediaRef>()
    val namesInDir = mutableMapOf<String, MutableSet<String>>()
    val logicalDirs = mutableMapOf("" to root)

    dirs[root] = mutableListOf()
    byPath[root] = Entry(root, root.substringAfterLast('/'), true)

    for (row in rows) {
        val name = row.name
        if (!validName(name)) continue
        val rel = mediaRelativeSegments(row.relativePath) ?: continue

        var logicalParent = ""
        var actualParent = root
        var valid = true
        for (segment in rel) {
            if (!validName(segment)) {
                valid = false
                break
            }
            val logical = if (logicalParent.isEmpty()) segment else "$logicalParent/$segment"
            val existing = logicalDirs[logical]
            if (existing != null) {
                logicalParent = logical
                actualParent = existing
                continue
            }
            val used = namesInDir.getOrPut(actualParent) { mutableSetOf() }
            val unique = uniqueMediaName(segment, used)
            used.add(unique)
            val child = "$actualParent/$unique"
            val entry = Entry(child, unique, true)
            byPath[child] = entry
            dirs[child] = mutableListOf()
            dirs.getOrPut(actualParent) { mutableListOf() }.add(entry)
            logicalDirs[logical] = child
            logicalParent = logical
            actualParent = child
        }
        if (!valid) continue

        val used = namesInDir.getOrPut(actualParent) { mutableSetOf() }
        val unique = uniqueMediaName(name, used)
        used.add(unique)
        val filePath = "$actualParent/$unique"
        val entry = Entry(filePath, unique, false, row.size.coerceAtLeast(0), row.modifiedMs, row.mime)
        byPath[filePath] = entry
        dirs.getOrPut(actualParent) { mutableListOf() }.add(entry)
        files[filePath] = MediaRef(row.volume, row.id)
    }

    val sorted = dirs.mapValues { (_, list) ->
        list.sortedWith(
            compareBy<Entry> { if (it.directory) 0 else 1 }
                .thenBy { it.name.lowercase() }
                .thenBy { it.name },
        )
    }
    return MediaSnapshot(sorted, byPath, files)
}

internal class MediaLibrary(context: Context) {
    private val appContext = context.applicationContext ?: context
    private val resolver = appContext.contentResolver
    private val lock = Any()
    private val cache = mutableMapOf<MediaKind, Cached>()
    private data class Cached(val snapshot: MediaSnapshot, val builtAt: Long)

    fun list(kind: MediaKind, path: String): List<Entry> {
        val snapshot = snapshot(kind)
        val entry = snapshot.entriesByPath[path] ?: throw IOException("找不到媒体目录")
        if (!entry.directory) throw IOException("此项目不是目录")
        return snapshot.entriesByDir[path].orEmpty()
    }

    fun stat(kind: MediaKind, path: String): Entry? = snapshot(kind).entriesByPath[path]

    fun openReadFD(kind: MediaKind, path: String): Long {
        val ref = snapshot(kind).files[path] ?: throw IOException("找不到媒体文件")
        val uri = ContentUris.withAppendedId(collectionFor(kind, ref.volume), ref.id)
        val fd = resolver.openFileDescriptor(uri, "r") ?: throw IOException("无法打开媒体文件")
        return fd.use { it.detachFd().toLong() }
    }

    fun invalidate() {
        synchronized(lock) { cache.clear() }
    }

    private fun snapshot(kind: MediaKind): MediaSnapshot {
        val now = SystemClock.elapsedRealtime()
        synchronized(lock) {
            cache[kind]?.let { if (now - it.builtAt < CACHE_TTL_MS) return it.snapshot }
        }
        val rows = query(kind)
        val built = buildMediaSnapshot(kind.root, rows)
        synchronized(lock) { cache[kind] = Cached(built, SystemClock.elapsedRealtime()) }
        return built
    }

    private fun collectionFor(kind: MediaKind, volume: String): Uri = when (kind) {
        MediaKind.Photos -> MediaStore.Images.Media.getContentUri(volume)
        MediaKind.Videos -> MediaStore.Video.Media.getContentUri(volume)
        MediaKind.Audio -> MediaStore.Audio.Media.getContentUri(volume)
    }

    private fun defaultMime(kind: MediaKind): String = when (kind) {
        MediaKind.Photos -> "image/*"
        MediaKind.Videos -> "video/*"
        MediaKind.Audio -> "audio/*"
    }

    private fun query(kind: MediaKind): List<MediaRow> {
        val projection = arrayOf(
            MediaStore.MediaColumns._ID,
            MediaStore.MediaColumns.DISPLAY_NAME,
            MediaStore.MediaColumns.SIZE,
            MediaStore.MediaColumns.DATE_MODIFIED,
            MediaStore.MediaColumns.MIME_TYPE,
            MediaStore.MediaColumns.RELATIVE_PATH,
        )
        val out = mutableListOf<MediaRow>()
        val volumes = runCatching { MediaStore.getExternalVolumeNames(appContext) }
            .getOrDefault(emptySet())
            .ifEmpty { setOf(MediaStore.VOLUME_EXTERNAL_PRIMARY) }
        for (volume in volumes) {
            val collection = collectionFor(kind, volume)
            try {
                resolver.query(collection, projection, null, null, null)?.use { cursor ->
                    val idIndex = cursor.getColumnIndexOrThrow(MediaStore.MediaColumns._ID)
                    val nameIndex = cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.DISPLAY_NAME)
                    val sizeIndex = cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.SIZE)
                    val modifiedIndex = cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.DATE_MODIFIED)
                    val mimeIndex = cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.MIME_TYPE)
                    val pathIndex = cursor.getColumnIndexOrThrow(MediaStore.MediaColumns.RELATIVE_PATH)
                    while (cursor.moveToNext()) {
                        val id = cursor.getLong(idIndex)
                        val name = cursor.getString(nameIndex)?.trim().orEmpty()
                        if (id <= 0 || name.isEmpty()) continue
                        val mime = cursor.getString(mimeIndex)?.takeIf { it.isNotBlank() } ?: defaultMime(kind)
                        out += MediaRow(
                            id = id,
                            volume = volume,
                            name = name,
                            relativePath = cursor.getString(pathIndex).orEmpty(),
                            size = cursor.getLong(sizeIndex).coerceAtLeast(0L),
                            modifiedMs = cursor.getLong(modifiedIndex).coerceAtLeast(0L) * 1000L,
                            mime = mime,
                        )
                    }
                }
            } catch (_: SecurityException) {
                return emptyList()
            } catch (_: Exception) {
                // Skip an unreadable volume and keep other volumes available.
            }
        }
        return out
    }

    private companion object {
        const val CACHE_TTL_MS = 15_000L
    }
}
