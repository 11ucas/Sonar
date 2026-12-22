package io.github.sonarapp.updater

import android.content.Context
import android.content.pm.PackageManager
import java.io.File
import java.security.MessageDigest

internal interface ApkVerifier {
    fun verify(apkFile: File)
}

internal class AndroidApkVerifier(private val context: Context) : ApkVerifier {
    @Suppress("DEPRECATION")
    override fun verify(apkFile: File) {
        val manager = context.packageManager
        val flags = PackageManager.GET_SIGNING_CERTIFICATES
        val current = runCatching { manager.getPackageInfo(context.packageName, flags) }
            .getOrElse { throw UpdateException("无法读取当前应用信息") }
        val archive = runCatching { manager.getPackageArchiveInfo(apkFile.absolutePath, flags) }
            .getOrNull() ?: throw UpdateException("安装包无法解析")
        if (archive.packageName != context.packageName) {
            throw UpdateException("安装包包名与当前应用不一致")
        }
        if (archive.longVersionCode < current.longVersionCode) {
            throw UpdateException("安装包版本低于当前版本，无法覆盖安装")
        }
        val currentSigners = current.signingInfo?.apkContentsSigners
            ?.map { sha256Hex(it.toByteArray()) }
            ?.toSet()
            .orEmpty()
        val archiveSigners = archive.signingInfo?.apkContentsSigners
            ?.map { sha256Hex(it.toByteArray()) }
            ?.toSet()
            .orEmpty()
        if (currentSigners.isEmpty() || archiveSigners.isEmpty() || currentSigners != archiveSigners) {
            throw UpdateException("安装包签名与当前应用不一致")
        }
    }
}

internal fun sha256Hex(bytes: ByteArray): String {
    val digest = MessageDigest.getInstance("SHA-256").digest(bytes)
    return digest.joinToString("") { "%02x".format(it) }
}

internal fun sha256Hex(file: File): String {
    val digest = MessageDigest.getInstance("SHA-256")
    file.inputStream().use { input ->
        val buffer = ByteArray(64 * 1024)
        while (true) {
            val read = input.read(buffer)
            if (read < 0) break
            digest.update(buffer, 0, read)
        }
    }
    return digest.digest().joinToString("") { "%02x".format(it) }
}
