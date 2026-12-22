package io.github.sonarapp.updater

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.io.IOException
import java.time.ZoneOffset

class UpdateLogicTest {
    private class FakeFetcher : UpdateFetcher {
        val texts = mutableMapOf<String, String>()
        val failures = mutableMapOf<String, Exception>()
        val downloads = mutableMapOf<String, ByteArray>()
        var redirect: String = ""
        var headSize: Long? = null
        val requested = mutableListOf<String>()

        override fun getText(url: String, maxBytes: Long, headers: Map<String, String>): String {
            requested.add(url)
            failures[url]?.let { throw it }
            return texts[url] ?: throw IOException("no route $url")
        }

        override fun redirectLocation(url: String): String {
            requested.add(url)
            failures[url]?.let { throw it }
            return redirect.ifEmpty { throw IOException("no redirect") }
        }

        override fun headContentLength(url: String): Long? {
            requested.add(url)
            failures[url]?.let { throw it }
            return headSize
        }

        override fun download(
            url: String,
            dest: File,
            onProgress: (downloaded: Long, total: Long) -> Unit,
            isCancelled: () -> Boolean,
        ) {
            val data = downloads[url] ?: throw IOException("no download")
            dest.writeBytes(data)
            onProgress(data.size.toLong(), data.size.toLong())
        }
    }

    private class MemoryStore : KeyValueStore {
        val values = mutableMapOf<String, String>()
        override fun getString(key: String): String? = values[key]
        override fun putString(key: String, value: String?) {
            if (value == null) values.remove(key) else values[key] = value
        }
    }

    private val endpoints = UpdateEndpoints()

    private fun stableJson(
        version: String,
        tag: String = "v$version",
        body: String = "line1\nline2",
        publishedAt: String = "2026-12-22T10:00:00Z",
        draft: Boolean = false,
        prerelease: Boolean = false,
    ): String = """
        {
          "tag_name": "$tag",
          "html_url": "https://github.com/11ucas/Sonar/releases/tag/$tag",
          "published_at": "$publishedAt",
          "body": ${Json.quote(body)},
          "draft": $draft,
          "prerelease": $prerelease,
          "assets": [
            {
              "name": "Sonar-$version-android.apk",
              "size": 12345678,
              "browser_download_url": "https://github.com/11ucas/Sonar/releases/download/$tag/Sonar-$version-android.apk"
            },
            {
              "name": "SHA256SUMS.txt",
              "size": 100,
              "browser_download_url": "https://github.com/11ucas/Sonar/releases/download/$tag/SHA256SUMS.txt"
            }
          ]
        }
    """.trimIndent()

    private fun alphaReleaseJson(
        slug: String,
        sha: String,
        publishedAt: String,
        size: Long,
        baseVersion: String = "0.4.7",
    ): String {
        val version = "$baseVersion-alpha.$slug.$sha"
        val dir = "https://raw.githubusercontent.com/11ucas/Sonar/alpha-builds/builds/$slug/$sha"
        return """
            {
              "tag_name": "v$version",
              "html_url": "https://github.com/11ucas/Sonar/pull/12",
              "published_at": "$publishedAt",
              "assets": [
                {
                  "name": "Sonar-$version-android.apk",
                  "size": $size,
                  "browser_download_url": "$dir/Sonar-$version-android.apk"
                },
                {
                  "name": "SHA256SUMS.txt",
                  "size": 10,
                  "browser_download_url": "$dir/SHA256SUMS.txt"
                }
              ]
            }
        """.trimIndent()
    }

    private fun alphaIndexJson(vararg releases: String): String =
        """{"schema_version":1,"generated_at":"2026-12-22T10:00:00Z","releases":[${releases.joinToString(",")}]}"""

    @Test
    fun classifiesChannelsAndNormalizesVersions() {
        assertEquals("0.4.0", UpdateVersions.normalize(" v0.4.0 "))
        assertEquals(UpdateChannel.Stable, UpdateVersions.classify("0.4.0", false))
        assertEquals(UpdateChannel.Stable, UpdateVersions.classify("v0.4.7-rc.abc1234", false))
        assertEquals(
            UpdateChannel.Alpha("about-switch"),
            UpdateVersions.classify("v0.4.7-alpha.about-switch.abc1234", false),
        )
        assertEquals("about-switch", UpdateVersions.alphaSlug("0.4.7-alpha.about-switch.abc1234"))
        assertNull(UpdateVersions.alphaSlug("0.4.7-alpha.bad.slug.abc1234"))
        assertNull(UpdateVersions.alphaSlug("0.4.7"))
        assertTrue(UpdateVersions.classify("0.4.0", true) is UpdateChannel.Disabled)
        assertTrue(UpdateVersions.classify("0.4.0-dev", false) is UpdateChannel.Disabled)
        assertTrue(UpdateVersions.classify("0.4.7-alpha.demo", false) is UpdateChannel.Disabled)
    }

    @Test
    fun comparesSemanticVersionsIncludingPrereleases() {
        assertTrue(compareSemVer("0.4.9", "0.4.0")!! > 0)
        assertTrue(compareSemVer("0.5.0", "0.4.9")!! > 0)
        assertEquals(0, compareSemVer("v0.4.7", "0.4.7+build.5"))
        assertTrue(compareSemVer("0.4.7", "0.4.7-rc.abc1234")!! > 0)
        assertTrue(compareSemVer("0.4.7-rc.abc1234", "0.4.6")!! > 0)
        assertTrue(compareSemVer("0.4.7-rc.2", "0.4.7-rc.1")!! > 0)
        assertTrue(compareSemVer("0.4.7-rc.1", "0.4.7-rc.1.1")!! < 0)
        assertNull(compareSemVer("0.4", "0.4.1"))
        assertNull(compareSemVer("0.4.7-", "0.4.6"))
        assertNull(compareSemVer("0.4.7-alpha..bad", "0.4.6"))
    }

    @Test
    fun parsesChecksumFilesAndFindsAsset() {
        val hash = "A".repeat(64)
        val text = """
            ${"b".repeat(64)}  Sonar-0.4.9-darwin-arm64.zip
            $hash  Sonar-0.4.9-android.apk
            ${"c".repeat(64)} *Sonar-0.4.9-android.apk.bak
            garbage line
        """.trimIndent()
        assertEquals(hash.lowercase(), ReleaseParsers.parseChecksums(text, "Sonar-0.4.9-android.apk"))
        val starText = "${"d".repeat(64)} *Sonar-0.4.9-android.apk\n"
        assertEquals("d".repeat(64), ReleaseParsers.parseChecksums(starText, "Sonar-0.4.9-android.apk"))
        assertNull(ReleaseParsers.parseChecksums(text, "Sonar-0.4.9-linux-amd64.tar.gz"))
        assertNull(ReleaseParsers.parseChecksums("not a checksum", "Sonar-0.4.9-android.apk"))
    }

    @Test
    fun parsesGithubLatestRelease() {
        val release = ReleaseParsers.parseGithubLatestRelease(stableJson("0.4.9", body = "修复\n\"引号\""))
        assertEquals("0.4.9", release.version)
        assertEquals(UpdateChannelKind.STABLE, release.channel)
        assertEquals("v0.4.9", release.tag)
        assertEquals("修复\n\"引号\"", release.notes)
        assertEquals(12345678L, release.apkSize)
        assertEquals("Sonar-0.4.9-android.apk", release.apkName)
        assertTrue(release.apkUrl.endsWith("/v0.4.9/Sonar-0.4.9-android.apk"))
        assertTrue(release.checksumUrl.endsWith("/v0.4.9/SHA256SUMS.txt"))
        assertEquals(java.time.Instant.parse("2026-12-22T10:00:00Z").toEpochMilli(), release.publishedAt)

        val failed = runCatching {
            ReleaseParsers.parseGithubLatestRelease(stableJson("0.4.9", prerelease = true))
        }.exceptionOrNull()
        assertTrue(failed is UpdateException)
        val missingAsset = stableJson("0.4.9").replace("Sonar-0.4.9-android.apk", "Sonar-0.4.9-windows.zip")
        assertTrue(
            runCatching { ReleaseParsers.parseGithubLatestRelease(missingAsset) }.exceptionOrNull() is UpdateException,
        )
        assertTrue(
            runCatching { ReleaseParsers.parseGithubLatestRelease("{bad") }.exceptionOrNull() is UpdateException,
        )
    }

    @Test
    fun parsesAlphaIndexAndSelectsLatestMatchingSlug() {
        val demoOld = alphaReleaseJson("demo", "aaaa111", "2026-12-20T10:00:00Z", 100)
        val demoNew = alphaReleaseJson("demo", "bbbb222", "2026-12-21T10:00:00Z", 200)
        val other = alphaReleaseJson("other", "cccc333", "2026-12-22T10:00:00Z", 300)
        val entries = ReleaseParsers.parseAlphaIndex(alphaIndexJson(demoOld, demoNew, other))
        assertEquals(3, entries.size)
        val latest = ReleaseParsers.selectLatestAlpha(entries, "demo")
        assertNotNull(latest)
        assertEquals("bbbb222", latest!!.tag.substringAfterLast('.'))
        assertEquals(200L, latest.assets.first { it.name.endsWith(".apk") }.size)
        assertNull(ReleaseParsers.selectLatestAlpha(entries, "missing"))
        assertEquals("notes", ReleaseParsers.parseBuildNotes("""{"notes":"notes"}"""))
        assertEquals("", ReleaseParsers.parseBuildNotes("not json"))
        assertTrue(
            runCatching { ReleaseParsers.parseAlphaIndex("""{"schema_version":2,"releases":[]}""") }
                .exceptionOrNull() is UpdateException,
        )
    }

    @Test
    fun resolvesStableApiAndRedirectFallback() {
        val fetcher = FakeFetcher()
        fetcher.texts[endpoints.releasesApiUrl] = stableJson("0.4.9")
        val available = ReleaseResolver(fetcher).resolve(UpdateChannel.Stable, "0.4.0")
        assertTrue(available is UpdateCheckResult.UpdateAvailable)
        assertEquals("0.4.9", (available as UpdateCheckResult.UpdateAvailable).release.version)

        val upToDate = ReleaseResolver(fetcher).resolve(UpdateChannel.Stable, "0.4.9")
        assertTrue(upToDate is UpdateCheckResult.UpToDate)
        assertEquals("已是最新版本", (upToDate as UpdateCheckResult.UpToDate).message)

        val rcUpgrade = ReleaseResolver(fetcher).resolve(UpdateChannel.Stable, "0.4.9-rc.abc1234")
        assertTrue(rcUpgrade is UpdateCheckResult.UpdateAvailable)

        fetcher.texts[endpoints.releasesApiUrl] = stableJson("0.4.6")
        assertTrue(ReleaseResolver(fetcher).resolve(UpdateChannel.Stable, "0.4.7-rc.abc1234") is UpdateCheckResult.UpToDate)

        val fallbackFetcher = FakeFetcher()
        fallbackFetcher.failures[endpoints.releasesApiUrl] = HttpStatusException(403)
        fallbackFetcher.redirect = "https://github.com/11ucas/Sonar/releases/tag/v0.4.10"
        fallbackFetcher.headSize = 2222L
        val fallback = ReleaseResolver(fallbackFetcher).resolve(UpdateChannel.Stable, "0.4.0")
        assertTrue(fallback is UpdateCheckResult.UpdateAvailable)
        val release = (fallback as UpdateCheckResult.UpdateAvailable).release
        assertEquals("0.4.10", release.version)
        assertEquals(2222L, release.apkSize)
        assertEquals("https://github.com/11ucas/Sonar/releases/download/v0.4.10/Sonar-0.4.10-android.apk", release.apkUrl)
        assertEquals("https://github.com/11ucas/Sonar/releases/download/v0.4.10/SHA256SUMS.txt", release.checksumUrl)
        assertEquals("", release.notes)

        val brokenFetcher = FakeFetcher()
        brokenFetcher.failures[endpoints.releasesApiUrl] = HttpStatusException(403)
        brokenFetcher.failures[endpoints.releasesLatestUrl] = HttpStatusException(429)
        val failed = ReleaseResolver(brokenFetcher).resolve(UpdateChannel.Stable, "0.4.0")
        assertTrue(failed is UpdateCheckResult.Failed)
        assertEquals("请求过于频繁，请稍后重试", (failed as UpdateCheckResult.Failed).message)
    }

    @Test
    fun resolvesAlphaNotesAndUpToDateStates() {
        val old = alphaReleaseJson("demo", "aaaa111", "2026-12-20T10:00:00Z", 100)
        val latest = alphaReleaseJson("demo", "bbbb222", "2026-12-21T10:00:00Z", 200)
        val other = alphaReleaseJson("other", "cccc333", "2026-12-22T10:00:00Z", 300)
        val fetcher = FakeFetcher()
        fetcher.texts[endpoints.alphaIndexUrl] = alphaIndexJson(old, latest, other)
        fetcher.texts["https://raw.githubusercontent.com/11ucas/Sonar/alpha-builds/builds/demo/bbbb222/build.json"] =
            """{"notes":"Alpha 更新说明"}"""
        val resolver = ReleaseResolver(fetcher)
        val result = resolver.resolve(UpdateChannel.Alpha("demo"), "0.4.7-alpha.demo.aaaa111")
        assertTrue(result is UpdateCheckResult.UpdateAvailable)
        val release = (result as UpdateCheckResult.UpdateAvailable).release
        assertEquals("0.4.7-alpha.demo.bbbb222", release.version)
        assertEquals(UpdateChannelKind.ALPHA, release.channel)
        assertEquals("demo", release.slug)
        assertEquals(200L, release.apkSize)
        assertEquals("Alpha 更新说明", release.notes)
        assertEquals("https://github.com/11ucas/Sonar/pull/12", release.pageUrl)

        val upToDate = resolver.resolve(UpdateChannel.Alpha("demo"), "0.4.7-alpha.demo.bbbb222")
        assertTrue(upToDate is UpdateCheckResult.UpToDate)
        assertEquals("已是最新版本", (upToDate as UpdateCheckResult.UpToDate).message)

        val noBuild = resolver.resolve(UpdateChannel.Alpha("missing"), "0.4.7-alpha.missing.abc1234")
        assertTrue(noBuild is UpdateCheckResult.UpToDate)
        assertEquals("没有可用的 Alpha 更新", (noBuild as UpdateCheckResult.UpToDate).message)

        val disabled = resolver.resolve(UpdateChannel.Disabled("开发版本不支持应用内更新"), "0.4.0-dev")
        assertTrue(disabled is UpdateCheckResult.Disabled)
        assertEquals("开发版本不支持应用内更新", (disabled as UpdateCheckResult.Disabled).message)
    }

    @Test
    fun persistsReleaseAndUpdatePreferences() {
        val release = UpdateRelease(
            version = "0.4.9",
            channel = UpdateChannelKind.STABLE,
            tag = "v0.4.9",
            publishedAt = 123456L,
            notes = "第一行\n第二行 \"quoted\"",
            pageUrl = "https://github.com/11ucas/Sonar/releases/tag/v0.4.9",
            apkUrl = "https://example.com/a.apk",
            apkName = "Sonar-0.4.9-android.apk",
            apkSize = 4242L,
            checksumUrl = "https://example.com/SHA256SUMS.txt",
        )
        val restored = UpdateRelease.fromPersistedJson(release.toPersistedJson())
        assertEquals(release, restored)
        assertNull(UpdateRelease.fromPersistedJson("{broken"))

        val raw = MemoryStore()
        val store = UpdateStore(raw)
        store.saveInstalledVersion("0.4.9")
        store.saveLastAttemptAt(999L)
        store.saveAvailable(release)
        store.saveIgnoredVersion("0.4.9")
        assertEquals("0.4.9", store.installedVersion())
        assertEquals(999L, store.lastAttemptAt())
        assertEquals(release, store.available())
        assertEquals("0.4.9", store.ignoredVersion())
        store.saveAvailable(null)
        store.saveIgnoredVersion(null)
        assertNull(store.available())
        assertNull(store.ignoredVersion())
    }

    @Test
    fun parsesJsonEdgeCases() {
        val parsed = Json.parse("""{"a":[1,true,false,null,-2.5e2],"b":"\u4f60\u597d\n","c":{"d":[]}}""").jsonObject()
        assertEquals(listOf<Any?>(1L, true, false, null, -250.0), parsed.array("a"))
        assertEquals("你好\n", parsed.string("b"))
        assertEquals(emptyList<Any?>(), parsed.jsonObject()["c"].jsonObject().array("d"))
        assertTrue(runCatching { Json.parse("{bad") }.exceptionOrNull() is JsonParseException)
        assertTrue(runCatching { Json.parse("{} trailing") }.exceptionOrNull() is JsonParseException)
        assertTrue(runCatching { Json.parse("\"unterminated") }.exceptionOrNull() is JsonParseException)
    }

    @Test
    fun formatsSizesDatesAndErrors() {
        assertEquals("0 B", formatByteCount(0))
        assertEquals("512 B", formatByteCount(512))
        assertEquals("2 KB", formatByteCount(2048))
        assertEquals("1.5 MB", formatByteCount(1572864))
        assertEquals("未知", formatUpdateSize(0))
        assertEquals(
            "2026-12-22",
            formatUpdateDate(java.time.Instant.parse("2026-12-22T10:00:00Z").toEpochMilli(), ZoneOffset.UTC),
        )
        assertEquals("未知", formatUpdateDate(0))
        assertEquals("仅支持 HTTPS 更新地址", runCatching { requireHttpsUrl("http://example.com/a") }.exceptionOrNull()?.message)
        assertEquals("https://example.com/a", requireHttpsUrl(" https://example.com/a "))
        assertEquals("请求过于频繁，请稍后重试", friendlyUpdateError(HttpStatusException(403)))
        assertEquals("服务器返回 HTTP 500", friendlyUpdateError(HttpStatusException(500)))
        assertEquals("网络连接失败，请检查网络后重试", friendlyUpdateError(IOException("timeout")))
        assertTrue(UpdateState(available = UpdateRelease(version = "1", channel = UpdateChannelKind.STABLE)).showReminder)
        assertFalse(
            UpdateState(
                available = UpdateRelease(version = "1", channel = UpdateChannelKind.STABLE),
                availableIgnored = true,
            ).showReminder,
        )
    }

    @Test
    fun hashesFilesAndBytes() {
        assertEquals(
            "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
            sha256Hex("abc".toByteArray()),
        )
        val file = File.createTempFile("sonar-update-", ".bin")
        try {
            file.writeBytes("abc".toByteArray())
            assertEquals(
                "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
                sha256Hex(file),
            )
        } finally {
            file.delete()
        }
    }
}
