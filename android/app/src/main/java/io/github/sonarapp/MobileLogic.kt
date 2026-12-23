package io.github.sonarapp

import java.net.URI

internal enum class QrKind { Pairing, ComputerInvite, Other }

internal fun qrKindFor(raw: String): QrKind {
    val uri = runCatching { URI(raw.trim()) }.getOrNull() ?: return QrKind.Other
    val scheme = uri.scheme?.lowercase()
    if (scheme != "https" && scheme != "http") return QrKind.Other
    if (scheme == "http") {
        val host = uri.host?.lowercase().orEmpty()
        if (host != "localhost" && host != "127.0.0.1" && host != "::1" && !host.endsWith(".localhost")) {
            return QrKind.Other
        }
    }
    val parts = uri.path.orEmpty().trim('/').split('/')
    if (parts.size != 2) return QrKind.Other
    return when (parts[0]) {
        "p" -> QrKind.Pairing
        "c" -> QrKind.ComputerInvite
        else -> QrKind.Other
    }
}

/**
 * Decides whether reopening the app should bring foreground sharing back.
 *
 * Sharing only lives inside a foreground service, so it ends whenever the app
 * is closed or its process is reclaimed. The paired computers keep their
 * credentials and stay offline until the phone serves again, which is why the
 * saved intent has to be replayed here instead of waiting for a new QR scan.
 */
internal fun shouldResumeSharing(intent: Boolean, running: Boolean, hasShareableContent: Boolean): Boolean =
    intent && !running && hasShareableContent

internal data class FolderChoice(val key: String, val allowed: Boolean, val shared: Boolean)

internal fun defaultFolderSelection(items: List<FolderChoice>): Set<String> {
    val allowed = items.filter { it.allowed }
    val shared = allowed.filter { it.shared }
    return (if (shared.isNotEmpty()) shared else allowed).map { it.key }.toSet()
}

internal data class PairingDetails(
    val relayUrl: String,
    val sessionId: String,
    val deviceName: String,
    val platform: String,
)

internal fun parsePairingDetails(json: String): PairingDetails {
    val obj = org.json.JSONObject(json)
    return PairingDetails(
        relayUrl = obj.optString("relayUrl"),
        sessionId = obj.optString("sessionId"),
        deviceName = obj.optString("deviceName"),
        platform = obj.optString("platform"),
    )
}

internal fun friendlyPairingError(raw: String): String {
    val message = raw.trim()
    val lower = message.lowercase()
    return when {
        "expired" in lower || "410" in lower || "过期" in message ->
            "二维码已过期，请在电脑上重新生成二维码后再试"
        "invalid claim token" in lower || "403" in lower || "not found" in lower || "404" in lower || "失效" in message ->
            "二维码已失效，请在电脑上重新生成二维码后再试"
        "timeout" in lower || "deadline" in lower || "超时" in message ->
            "无法连接中转服务，请检查网络后重试"
        "connect" in lower || "network" in lower || "dial" in lower || "refused" in lower || "no such host" in lower ->
            "无法连接中转服务，请检查网络后重试"
        message.isEmpty() -> "连接失败，请重试"
        message.any { it.code > 127 } -> message
        else -> "连接失败：$message"
    }
}

internal data class FolderAliasValidation(
    val trimmed: String,
    val valid: Boolean,
    val message: String?,
)

internal fun validateFolderAlias(input: String, currentName: String): FolderAliasValidation {
    val trimmed = input.trim()
    val message = when {
        trimmed.isEmpty() -> "名称不能为空"
        trimmed.length > 32 -> "名称不能超过 32 个字符"
        trimmed.any { it == '/' || it == '\\' } -> "名称不能包含 / 或 \\"
        isReservedMediaRootName(trimmed) -> "此名称为系统保留"
        else -> null
    }
    return FolderAliasValidation(
        trimmed = trimmed,
        valid = message == null && trimmed != currentName,
        message = message,
    )
}

internal fun friendlyFolderError(raw: String): String {
    val message = raw.trim()
    return when {
        message.isEmpty() -> "操作失败，请重试"
        message.contains("storage root", ignoreCase = true) || message.contains("子目录") -> "请选择内部存储下的子目录"
        message.contains("tree uri", ignoreCase = true) || message.contains("本地子目录") -> "请选择设备存储中的本地目录"
        message.contains("读写授权") -> "需要读写权限才能共享此目录"
        message.any { it.code > 127 } -> message
        else -> message
    }
}
