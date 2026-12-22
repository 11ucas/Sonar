package io.github.sonarapp.updater

internal object UpdateVersions {
    private val slugPattern = Regex("^[a-z0-9-]+$")

    fun normalize(raw: String): String {
        var value = raw.trim()
        if (value.startsWith("v") || value.startsWith("V")) value = value.substring(1)
        return value
    }

    /** Parses the feature slug from versions such as 0.4.7-alpha.about-switch.abc1234. */
    fun alphaSlug(raw: String): String? {
        val value = normalize(raw)
        val marker = value.indexOf("-alpha.")
        if (marker <= 0) return null
        val rest = value.substring(marker + "-alpha.".length)
        val dot = rest.lastIndexOf('.')
        if (dot <= 0 || dot >= rest.length - 1) return null
        val slug = rest.substring(0, dot)
        val sha = rest.substring(dot + 1)
        if (!slugPattern.matches(slug)) return null
        if (sha.isEmpty() || sha.contains('.') || !sha.all { it.isLetterOrDigit() }) return null
        return slug
    }

    fun classify(versionName: String, debuggable: Boolean): UpdateChannel {
        val value = normalize(versionName)
        if (debuggable) return UpdateChannel.Disabled("开发版本不支持应用内更新")
        if (value.isEmpty()) return UpdateChannel.Disabled("无法识别当前版本")
        if (value == "dev" || value.endsWith("-dev") || value.contains("-dev.") || value.startsWith("dev.")) {
            return UpdateChannel.Disabled("开发版本不支持应用内更新")
        }
        if (value.contains("-alpha.")) {
            val slug = alphaSlug(value) ?: return UpdateChannel.Disabled("无法识别 Alpha 版本")
            return UpdateChannel.Alpha(slug)
        }
        return UpdateChannel.Stable
    }
}

internal data class SemVer(
    val major: Long,
    val minor: Long,
    val patch: Long,
    val prerelease: List<String>,
)

internal fun parseSemVer(raw: String): SemVer? {
    val value = UpdateVersions.normalize(raw)
    if (value.isEmpty()) return null
    val coreAndPre = value.substringBefore('+')
    val dash = coreAndPre.indexOf('-')
    val core = if (dash >= 0) coreAndPre.substring(0, dash) else coreAndPre
    val pre = if (dash >= 0) coreAndPre.substring(dash + 1) else ""
    val parts = core.split('.')
    if (parts.size != 3) return null
    if (parts.any { part -> part.isEmpty() || part.any { !it.isDigit() } }) return null
    val numbers = parts.map { it.toLongOrNull() ?: return null }
    if (dash >= 0) {
        if (pre.isEmpty()) return null
        val identifiers = pre.split('.')
        if (identifiers.any { it.isEmpty() || it.any { ch -> !(ch.isLetterOrDigit() || ch == '-') } }) return null
    }
    val identifiers = if (pre.isEmpty()) emptyList() else pre.split('.')
    return SemVer(numbers[0], numbers[1], numbers[2], identifiers)
}

internal fun compareSemVer(a: String, b: String): Int? {
    val left = parseSemVer(a) ?: return null
    val right = parseSemVer(b) ?: return null
    if (left.major != right.major) return left.major.compareTo(right.major)
    if (left.minor != right.minor) return left.minor.compareTo(right.minor)
    if (left.patch != right.patch) return left.patch.compareTo(right.patch)
    if (left.prerelease.isEmpty() && right.prerelease.isEmpty()) return 0
    if (left.prerelease.isEmpty()) return 1
    if (right.prerelease.isEmpty()) return -1
    val count = maxOf(left.prerelease.size, right.prerelease.size)
    for (i in 0 until count) {
        val l = left.prerelease.getOrNull(i) ?: return -1
        val r = right.prerelease.getOrNull(i) ?: return 1
        val lNum = l.length > 0 && l.all { it.isDigit() }
        val rNum = r.length > 0 && r.all { it.isDigit() }
        when {
            lNum && rNum -> {
                val cmp = l.toLongOrNull()?.compareTo(r.toLongOrNull() ?: 0L) ?: l.compareTo(r)
                if (cmp != 0) return cmp
            }
            lNum && !rNum -> return -1
            !lNum && rNum -> return 1
            else -> {
                val cmp = l.compareTo(r)
                if (cmp != 0) return cmp
            }
        }
    }
    return 0
}
