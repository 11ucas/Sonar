package io.github.sonarapp.updater

import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

internal fun formatByteCount(bytes: Long): String {
    if (bytes <= 0) return "0 B"
    val mb = bytes / 1048576.0
    if (mb >= 1.0) return String.format(Locale.US, "%.1f MB", mb)
    val kb = bytes / 1024.0
    if (kb >= 1.0) return String.format(Locale.US, "%.0f KB", kb)
    return "$bytes B"
}

internal fun formatUpdateSize(bytes: Long): String =
    if (bytes <= 0) "未知" else formatByteCount(bytes)

internal fun formatUpdateDate(epochMillis: Long, zone: ZoneId = ZoneId.systemDefault()): String =
    if (epochMillis <= 0) "未知" else Instant.ofEpochMilli(epochMillis)
        .atZone(zone)
        .format(DateTimeFormatter.ofPattern("yyyy-MM-dd"))
