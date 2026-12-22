package io.github.sonarapp.updater

import kotlinx.coroutines.CancellationException
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL

internal fun requireHttpsUrl(raw: String): String {
    val url = raw.trim()
    val uri = try {
        URI(url)
    } catch (e: Exception) {
        throw UpdateException("无效的更新地址", e)
    }
    if (!uri.scheme.equals("https", ignoreCase = true)) {
        throw UpdateException("仅支持 HTTPS 更新地址")
    }
    if (uri.host.isNullOrBlank()) throw UpdateException("无效的更新地址")
    return url
}

internal interface UpdateFetcher {
    fun getText(url: String, maxBytes: Long, headers: Map<String, String> = emptyMap()): String
    fun redirectLocation(url: String): String
    fun headContentLength(url: String): Long?
    fun download(
        url: String,
        dest: File,
        onProgress: (downloaded: Long, total: Long) -> Unit,
        isCancelled: () -> Boolean,
    )
}

internal class HttpUrlConnectionFetcher(private val userAgent: String = "Sonar-Android") : UpdateFetcher {
    override fun getText(url: String, maxBytes: Long, headers: Map<String, String>): String {
        val conn = followRedirects(url, "GET", headers)
        try {
            val code = conn.responseCode
            if (code !in 200..299) throw HttpStatusException(code)
            val bytes = conn.inputStream.use { input ->
                val out = java.io.ByteArrayOutputStream()
                val buffer = ByteArray(16 * 1024)
                var total = 0L
                while (true) {
                    val read = input.read(buffer)
                    if (read < 0) break
                    total += read
                    if (total > maxBytes) throw UpdateException("更新信息内容过大")
                    out.write(buffer, 0, read)
                }
                out.toByteArray()
            }
            return bytes.toString(Charsets.UTF_8)
        } finally {
            conn.disconnect()
        }
    }

    override fun redirectLocation(url: String): String {
        val conn = open(url, "GET", emptyMap())
        try {
            val code = conn.responseCode
            if (code !in REDIRECT_CODES) throw HttpStatusException(code)
            val location = conn.getHeaderField("Location")?.trim().orEmpty()
            if (location.isEmpty()) throw UpdateException("服务器未返回重定向地址")
            return location
        } finally {
            conn.disconnect()
        }
    }

    override fun headContentLength(url: String): Long? {
        val conn = followRedirects(url, "HEAD", emptyMap())
        try {
            val code = conn.responseCode
            if (code !in 200..299) throw HttpStatusException(code)
            return conn.contentLengthLong.takeIf { it > 0 }
        } finally {
            conn.disconnect()
        }
    }

    override fun download(
        url: String,
        dest: File,
        onProgress: (downloaded: Long, total: Long) -> Unit,
        isCancelled: () -> Boolean,
    ) {
        val conn = followRedirects(url, "GET", emptyMap())
        try {
            val code = conn.responseCode
            if (code !in 200..299) throw HttpStatusException(code)
            val expected = conn.contentLengthLong.takeIf { it > 0 } ?: 0L
            dest.parentFile?.mkdirs()
            var total = 0L
            conn.inputStream.use { input ->
                FileOutputStream(dest).use { output ->
                    val buffer = ByteArray(64 * 1024)
                    while (true) {
                        if (isCancelled()) throw CancellationException("下载已取消")
                        val read = input.read(buffer)
                        if (read < 0) break
                        output.write(buffer, 0, read)
                        total += read
                        onProgress(total, expected)
                    }
                }
            }
            if (expected > 0 && total != expected) throw UpdateException("下载不完整，请重试")
        } finally {
            conn.disconnect()
        }
    }

    private fun followRedirects(url: String, method: String, headers: Map<String, String>): HttpURLConnection {
        var current = url
        repeat(MAX_REDIRECTS + 1) {
            val conn = open(current, method, headers)
            val code = conn.responseCode
            if (code in REDIRECT_CODES) {
                val location = conn.getHeaderField("Location")?.trim().orEmpty()
                conn.disconnect()
                if (location.isEmpty()) throw UpdateException("服务器重定向缺少地址")
                current = URL(URL(current), location).toString()
                return@repeat
            }
            return conn
        }
        throw UpdateException("重定向次数过多")
    }

    private fun open(url: String, method: String, headers: Map<String, String>): HttpURLConnection {
        val checked = requireHttpsUrl(url)
        val connection = (URL(checked).openConnection() as? HttpURLConnection)
            ?: throw UpdateException("不支持的更新连接")
        connection.requestMethod = method
        connection.instanceFollowRedirects = false
        connection.connectTimeout = CONNECT_TIMEOUT_MS
        connection.readTimeout = READ_TIMEOUT_MS
        connection.useCaches = false
        if (connection.getRequestProperty("User-Agent") == null) {
            connection.setRequestProperty("User-Agent", userAgent)
        }
        for ((name, value) in headers) connection.setRequestProperty(name, value)
        return connection
    }

    private companion object {
        const val CONNECT_TIMEOUT_MS = 15_000
        const val READ_TIMEOUT_MS = 30_000
        const val MAX_REDIRECTS = 5
        val REDIRECT_CODES = setOf(301, 302, 303, 307, 308)
    }
}

internal fun friendlyUpdateError(error: Throwable?): String = when (error) {
    null -> "操作失败，请稍后重试"
    is UpdateException -> error.message ?: "操作失败，请稍后重试"
    is HttpStatusException -> when (error.status) {
        403, 429 -> "请求过于频繁，请稍后重试"
        else -> "服务器返回 HTTP ${error.status}"
    }
    is java.net.UnknownHostException, is java.net.ConnectException, is java.net.SocketTimeoutException, is IOException ->
        "网络连接失败，请检查网络后重试"
    else -> error.message?.takeIf { it.isNotBlank() } ?: "操作失败，请稍后重试"
}
