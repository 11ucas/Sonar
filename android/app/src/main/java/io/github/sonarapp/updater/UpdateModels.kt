package io.github.sonarapp.updater

internal enum class UpdateChannelKind { STABLE, ALPHA }

internal data class UpdateRelease(
    val version: String,
    val channel: UpdateChannelKind,
    val slug: String = "",
    val tag: String = "",
    val publishedAt: Long = 0L,
    val notes: String = "",
    val pageUrl: String = "",
    val apkUrl: String = "",
    val apkName: String = "",
    val apkSize: Long = 0L,
    val checksumUrl: String = "",
) {
    fun toPersistedJson(): String = Json.stringify(
        mapOf(
            "version" to version,
            "channel" to channel.name,
            "slug" to slug,
            "tag" to tag,
            "published_at" to publishedAt,
            "notes" to notes,
            "page_url" to pageUrl,
            "apk_url" to apkUrl,
            "apk_name" to apkName,
            "apk_size" to apkSize,
            "checksum_url" to checksumUrl,
        ),
    )

    companion object {
        fun fromPersistedJson(raw: String): UpdateRelease? = runCatching {
            val obj = Json.parse(raw).jsonObject()
            UpdateRelease(
                version = obj.requiredString("version"),
                channel = UpdateChannelKind.valueOf(obj.requiredString("channel")),
                slug = obj.string("slug") ?: "",
                tag = obj.string("tag") ?: "",
                publishedAt = obj.long("published_at") ?: 0L,
                notes = obj.string("notes") ?: "",
                pageUrl = obj.string("page_url") ?: "",
                apkUrl = obj.requiredString("apk_url"),
                apkName = obj.requiredString("apk_name"),
                apkSize = obj.long("apk_size") ?: 0L,
                checksumUrl = obj.requiredString("checksum_url"),
            )
        }.getOrNull()
    }
}

internal sealed interface UpdateChannel {
    data object Stable : UpdateChannel
    data class Alpha(val slug: String) : UpdateChannel
    data class Disabled(val reason: String) : UpdateChannel
}

internal sealed interface UpdateCheckResult {
    data class UpdateAvailable(val release: UpdateRelease) : UpdateCheckResult
    data class UpToDate(val message: String) : UpdateCheckResult
    data class Disabled(val message: String) : UpdateCheckResult
    data class Failed(val message: String) : UpdateCheckResult
}

internal enum class UpdatePhase { IDLE, DOWNLOADING, VERIFYING, READY_TO_INSTALL }

internal data class UpdateState(
    val currentVersion: String = "",
    val channelLabel: String = "",
    val disabledReason: String = "",
    val checking: Boolean = false,
    val available: UpdateRelease? = null,
    val availableIgnored: Boolean = false,
    val checkMessage: String = "",
    val checkFailed: Boolean = false,
    val phase: UpdatePhase = UpdatePhase.IDLE,
    val downloadedBytes: Long = 0L,
    val totalBytes: Long = 0L,
    val downloadError: String = "",
    val verificationFailed: Boolean = false,
    val readyPath: String = "",
    val awaitingPermission: Boolean = false,
    val installerLaunched: Boolean = false,
    val installError: String = "",
) {
    val showReminder: Boolean get() = available != null && !availableIgnored
}

internal data class InstalledAppInfo(
    val versionName: String,
    val versionCode: Long,
    val debuggable: Boolean,
)

internal class UpdateException(message: String, cause: Throwable? = null) : Exception(message, cause)

internal class HttpStatusException(val status: Int) : Exception("HTTP $status")
