package io.github.sonarapp.updater

import kotlinx.coroutines.CancellationException
import java.net.URI
import java.net.URLDecoder
import java.time.Instant

internal data class UpdateEndpoints(
    val releasesApiUrl: String = "https://api.github.com/repos/11ucas/Sonar/releases/latest",
    val releasesLatestUrl: String = "https://github.com/11ucas/Sonar/releases/latest",
    val releaseDownloadBase: String = "https://github.com/11ucas/Sonar/releases/download",
    val releasePageBase: String = "https://github.com/11ucas/Sonar/releases/tag",
    val alphaIndexUrl: String = "https://raw.githubusercontent.com/11ucas/Sonar/alpha-builds/alphas.json",
    val alphaPageUrl: String = "https://mysonar.app/alpha/",
    val userAgent: String = "Sonar-Android",
)

internal data class UpdateAsset(
    val name: String,
    val size: Long,
    val url: String,
)

internal data class AlphaIndexEntry(
    val tag: String,
    val version: String,
    val slug: String,
    val htmlUrl: String,
    val publishedAt: Long,
    val assets: List<UpdateAsset>,
)

internal object ReleaseParsers {
    fun parseGithubLatestRelease(raw: String): UpdateRelease {
        try {
            val obj = Json.parse(raw).jsonObject()
            if (obj.bool("draft") == true || obj.bool("prerelease") == true) {
                throw UpdateException("最新发布不是正式版本")
            }
            val tag = obj.requiredString("tag_name").trim()
            val version = UpdateVersions.normalize(tag)
            if (version.isEmpty() || parseSemVer(version) == null) {
                throw UpdateException("发布版本格式不正确")
            }
            val assets = parseAssets(obj)
            val apkName = "Sonar-${version}-android.apk"
            val apkAsset = assets.firstOrNull { it.name == apkName }
                ?: throw UpdateException("发布内容缺少 Android 安装包")
            val checksumAsset = assets.firstOrNull { it.name == "SHA256SUMS.txt" }
                ?: throw UpdateException("发布内容缺少校验文件")
            val base = "https://github.com/11ucas/Sonar/releases/tag/$tag"
            return UpdateRelease(
                version = version,
                channel = UpdateChannelKind.STABLE,
                tag = tag,
                publishedAt = parseTimestamp(obj.string("published_at")),
                notes = obj.string("body") ?: "",
                pageUrl = obj.string("html_url")?.takeIf { it.isNotBlank() } ?: base,
                apkUrl = apkAsset.url,
                apkName = apkName,
                apkSize = apkAsset.size,
                checksumUrl = checksumAsset.url,
            )
        } catch (e: UpdateException) {
            throw e
        } catch (e: Exception) {
            throw UpdateException("更新服务返回格式错误", e)
        }
    }

    fun parseAlphaIndex(raw: String): List<AlphaIndexEntry> {
        try {
            val obj = Json.parse(raw).jsonObject()
            if (obj.long("schema_version") != 1L) throw UpdateException("Alpha 索引格式不受支持")
            val releases = obj.array("releases") ?: throw UpdateException("Alpha 索引缺少发布列表")
            val result = ArrayList<AlphaIndexEntry>()
            for (item in releases) {
                val entry = item.jsonObject()
                val tag = entry.string("tag_name")?.trim() ?: continue
                val version = UpdateVersions.normalize(tag)
                val slug = UpdateVersions.alphaSlug(version) ?: continue
                result.add(
                    AlphaIndexEntry(
                        tag = tag,
                        version = version,
                        slug = slug,
                        htmlUrl = entry.string("html_url") ?: "",
                        publishedAt = parseTimestamp(entry.string("published_at")),
                        assets = parseAssets(entry),
                    ),
                )
            }
            return result
        } catch (e: UpdateException) {
            throw e
        } catch (e: Exception) {
            throw UpdateException("Alpha 索引格式不正确", e)
        }
    }

    fun selectLatestAlpha(entries: List<AlphaIndexEntry>, slug: String): AlphaIndexEntry? =
        entries.filter { it.slug == slug }.maxByOrNull { it.publishedAt }

    fun parseBuildNotes(raw: String): String = runCatching {
        Json.parse(raw).jsonObject().string("notes") ?: ""
    }.getOrDefault("")

    fun parseChecksums(raw: String, assetName: String): String? {
        val linePattern = Regex("^([0-9a-fA-F]{64})\\s+\\*?(.+)$")
        for (line in raw.lineSequence()) {
            val trimmed = line.trim()
            if (trimmed.isEmpty()) continue
            val match = linePattern.matchEntire(trimmed) ?: continue
            val name = match.groupValues[2].trim()
            if (name == assetName) return match.groupValues[1].lowercase()
        }
        return null
    }

    private fun parseAssets(obj: Map<String, Any?>): List<UpdateAsset> {
        val array = obj.array("assets") ?: return emptyList()
        return array.map { item ->
            val asset = item.jsonObject()
            UpdateAsset(
                name = asset.requiredString("name"),
                size = asset.long("size") ?: 0L,
                url = asset.requiredString("browser_download_url"),
            )
        }
    }

    private fun parseTimestamp(raw: String?): Long {
        if (raw.isNullOrBlank()) return 0L
        return runCatching { Instant.parse(raw).toEpochMilli() }.getOrDefault(0L)
    }
}

internal class ReleaseResolver(
    private val fetcher: UpdateFetcher,
    private val endpoints: UpdateEndpoints = UpdateEndpoints(),
) {
    fun resolve(channel: UpdateChannel, currentVersion: String): UpdateCheckResult =
        when (channel) {
            is UpdateChannel.Disabled -> UpdateCheckResult.Disabled(channel.reason)
            is UpdateChannel.Alpha -> resolveAlpha(channel.slug, currentVersion)
            UpdateChannel.Stable -> resolveStable(currentVersion)
        }

    private fun resolveStable(currentVersion: String): UpdateCheckResult {
        val normalized = UpdateVersions.normalize(currentVersion)
        if (parseSemVer(normalized) == null) return UpdateCheckResult.Failed("无法识别当前版本")
        val release = try {
            fetchStableFromApi()
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (apiError: Exception) {
            if (apiError is UpdateException && apiError.message?.contains("缺少") == true) {
                return UpdateCheckResult.Failed(apiError.message ?: "发布内容不完整")
            }
            try {
                fetchStableFromRedirect()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (fallbackError: Exception) {
                return UpdateCheckResult.Failed(friendlyUpdateError(fallbackError))
            }
        }
        val comparison = compareSemVer(release.version, normalized)
            ?: return UpdateCheckResult.Failed("无法比较版本")
        return if (comparison > 0) {
            UpdateCheckResult.UpdateAvailable(release)
        } else {
            UpdateCheckResult.UpToDate("已是最新版本")
        }
    }

    private fun fetchStableFromApi(): UpdateRelease {
        val headers = mapOf(
            "Accept" to "application/vnd.github+json",
            "User-Agent" to endpoints.userAgent,
            "X-GitHub-Api-Version" to "2022-11-28",
        )
        val text = fetcher.getText(endpoints.releasesApiUrl, MAX_METADATA_BYTES, headers)
        return ReleaseParsers.parseGithubLatestRelease(text)
    }

    private fun fetchStableFromRedirect(): UpdateRelease {
        val location = fetcher.redirectLocation(endpoints.releasesLatestUrl)
        val tag = parseTagFromLocation(location) ?: throw UpdateException("无法解析最新版本")
        val version = UpdateVersions.normalize(tag)
        if (version.isEmpty() || parseSemVer(version) == null) {
            throw UpdateException("最新版本格式不正确")
        }
        val apkName = "Sonar-${version}-android.apk"
        val base = endpoints.releaseDownloadBase.trimEnd('/')
        val pageBase = endpoints.releasePageBase.trimEnd('/')
        val apkUrl = "$base/$tag/$apkName"
        val checksumUrl = "$base/$tag/SHA256SUMS.txt"
        val size = runCatching { fetcher.headContentLength(apkUrl) }.getOrNull() ?: 0L
        return UpdateRelease(
            version = version,
            channel = UpdateChannelKind.STABLE,
            tag = tag,
            publishedAt = 0L,
            notes = "",
            pageUrl = "$pageBase/$tag",
            apkUrl = apkUrl,
            apkName = apkName,
            apkSize = size,
            checksumUrl = checksumUrl,
        )
    }

    private fun resolveAlpha(slug: String, currentVersion: String): UpdateCheckResult {
        return try {
            val indexText = fetcher.getText(endpoints.alphaIndexUrl, MAX_METADATA_BYTES)
            val entries = ReleaseParsers.parseAlphaIndex(indexText)
            val entry = ReleaseParsers.selectLatestAlpha(entries, slug)
                ?: return UpdateCheckResult.UpToDate("没有可用的 Alpha 更新")
            val version = entry.version
            if (UpdateVersions.normalize(currentVersion) == version) {
                return UpdateCheckResult.UpToDate("已是最新版本")
            }
            val apkName = "Sonar-${version}-android.apk"
            val apkAsset = entry.assets.firstOrNull { it.name == apkName }
                ?: throw UpdateException("Alpha 构建缺少 Android 安装包")
            val checksumAsset = entry.assets.firstOrNull { it.name == "SHA256SUMS.txt" }
                ?: throw UpdateException("Alpha 构建缺少校验文件")
            val base = UpdateRelease(
                version = version,
                channel = UpdateChannelKind.ALPHA,
                slug = slug,
                tag = entry.tag,
                publishedAt = entry.publishedAt,
                notes = "",
                pageUrl = entry.htmlUrl.ifBlank { endpoints.alphaPageUrl },
                apkUrl = apkAsset.url,
                apkName = apkName,
                apkSize = apkAsset.size,
                checksumUrl = checksumAsset.url,
            )
            val notesUrl = buildJsonUrl(apkAsset.url)
            val notes = if (notesUrl != null) {
                runCatching { ReleaseParsers.parseBuildNotes(fetcher.getText(notesUrl, MAX_METADATA_BYTES)) }
                    .getOrDefault("")
            } else {
                ""
            }
            UpdateCheckResult.UpdateAvailable(base.copy(notes = notes))
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (e: Exception) {
            UpdateCheckResult.Failed(friendlyUpdateError(e))
        }
    }

    private fun buildJsonUrl(assetUrl: String): String? {
        val dir = assetUrl.substringBeforeLast('/', "")
        if (dir.isEmpty()) return null
        val url = "$dir/build.json"
        return runCatching { requireHttpsUrl(url) }.getOrNull()
    }

    private fun parseTagFromLocation(location: String): String? {
        val path = runCatching { URI(location).path }.getOrNull() ?: return null
        val marker = "/releases/tag/"
        val index = path.lastIndexOf(marker)
        if (index < 0) return null
        val raw = path.substring(index + marker.length).substringBefore('/')
        if (raw.isEmpty()) return null
        return runCatching { URLDecoder.decode(raw, "UTF-8") }.getOrNull()
    }

    private companion object {
        const val MAX_METADATA_BYTES = 2L * 1024 * 1024
    }
}
