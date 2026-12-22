package io.github.sonarapp.updater

import android.content.ClipData
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.Uri
import android.provider.Settings
import androidx.core.content.FileProvider
import java.io.File

internal object UpdateInstaller {
    fun canInstall(context: Context): Boolean =
        runCatching { context.packageManager.canRequestPackageInstalls() }.getOrDefault(false)

    fun unknownSourcesSettingsIntent(context: Context): Intent =
        Intent(
            Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
            Uri.parse("package:${context.packageName}"),
        )

    fun openUnknownSourcesSettings(context: Context): Result<Unit> = runCatching {
        context.startActivity(
            unknownSourcesSettingsIntent(context).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
        )
    }

    fun launchInstaller(context: Context, apkFile: File): Result<Unit> = runCatching {
        if (!apkFile.isFile) throw UpdateException("安装包不存在，请重新下载")
        val uri = FileProvider.getUriForFile(
            context,
            "${context.packageName}.updates",
            apkFile,
        )
        val intent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, "application/vnd.android.package-archive")
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_GRANT_READ_URI_PERMISSION)
            clipData = ClipData.newRawUri("Sonar 更新", uri)
        }
        context.startActivity(intent)
    }

    fun openExternal(context: Context, url: String): Result<Unit> = runCatching {
        val checked = requireHttpsUrl(url)
        val intent = Intent(Intent.ACTION_VIEW, Uri.parse(checked))
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        context.startActivity(intent)
    }

    fun isMeteredNetwork(context: Context): Boolean = runCatching {
        val manager = context.getSystemService(ConnectivityManager::class.java) ?: return false
        val network = manager.activeNetwork ?: return false
        val capabilities = manager.getNetworkCapabilities(network) ?: return false
        capabilities.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) || manager.isActiveNetworkMetered
    }.getOrDefault(false)
}
