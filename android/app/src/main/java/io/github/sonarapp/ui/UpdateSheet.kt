@file:OptIn(ExperimentalMaterial3Api::class)

package io.github.sonarapp.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.sonarapp.MainViewModel
import io.github.sonarapp.updater.UpdateInstaller
import io.github.sonarapp.updater.UpdatePhase
import io.github.sonarapp.updater.UpdateRelease
import io.github.sonarapp.updater.UpdateState
import io.github.sonarapp.updater.formatByteCount
import io.github.sonarapp.updater.formatUpdateDate
import io.github.sonarapp.updater.formatUpdateSize

internal fun updateRowValue(state: UpdateState): String {
    if (state.checking) return "检查中…"
    if (state.phase == UpdatePhase.DOWNLOADING) return "正在下载更新"
    if (state.phase == UpdatePhase.VERIFYING) return "正在校验安装包"
    if (state.available != null && !state.availableIgnored) {
        return if (state.phase == UpdatePhase.READY_TO_INSTALL) "待安装" else "有新版本"
    }
    if (state.available != null && state.availableIgnored) return "已忽略此版本"
    if (state.checkFailed) return "检查失败"
    if (state.checkMessage.isNotBlank()) return state.checkMessage
    if (state.disabledReason.isNotBlank()) return "开发版本"
    return ""
}

@Composable
internal fun UpdateAvailableCard(state: UpdateState, onClick: () -> Unit) {
    val release = state.available ?: return
    SonarCard(onClick = onClick, contentPadding = PaddingValues(14.dp)) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            IconBadge(icon = SonarIcons.Download, size = 42.dp, iconSize = 20.dp)
            Column(
                Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                Text(
                    if (state.phase == UpdatePhase.READY_TO_INSTALL) "新版本已下载" else "发现新版本",
                    style = MaterialTheme.typography.titleMedium,
                )
                Text(
                    release.version,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    if (state.phase == UpdatePhase.READY_TO_INSTALL) "点击完成安装" else "点击查看更新内容",
                    style = MaterialTheme.typography.bodySmall,
                    color = LocalSonarColors.current.textMuted,
                )
            }
            Icon(
                SonarIcons.ChevronRight,
                contentDescription = null,
                tint = LocalSonarColors.current.textMuted,
                modifier = Modifier.size(20.dp),
            )
        }
    }
}

@Composable
internal fun UpdateSheet(
    model: MainViewModel,
    state: UpdateState,
    release: UpdateRelease,
    onDismiss: () -> Unit,
) {
    val context = LocalContext.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var confirmMetered by remember { mutableStateOf(false) }
    val launchStartInstall: () -> Unit = { model.installUpdate() }
    val openDownloadInBrowser: () -> Unit = {
        UpdateInstaller.openExternal(context, release.apkUrl)
            .onFailure { model.showMessage("无法打开浏览器") }
    }
    val openPageInBrowser: () -> Unit = {
        UpdateInstaller.openExternal(context, release.pageUrl)
            .onFailure { model.showMessage("无法打开浏览器") }
    }
    val startDownload: () -> Unit = {
        if (UpdateInstaller.isMeteredNetwork(context)) {
            confirmMetered = true
        } else {
            model.downloadUpdate()
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 24.dp)
                .padding(bottom = 28.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                IconBadge(icon = SonarIcons.Download, size = 48.dp, iconSize = 22.dp)
                Column(Modifier.weight(1f)) {
                    Text("发现新版本", style = MaterialTheme.typography.titleLarge)
                    Text(
                        release.version,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }

            SonarCard(contentPadding = PaddingValues(14.dp)) {
                UpdateInfoLine("当前版本", state.currentVersion)
                HorizontalDivider(Modifier.padding(vertical = 10.dp), color = MaterialTheme.colorScheme.outlineVariant)
                UpdateInfoLine("新版本", release.version)
                HorizontalDivider(Modifier.padding(vertical = 10.dp), color = MaterialTheme.colorScheme.outlineVariant)
                UpdateInfoLine("安装包大小", formatUpdateSize(release.apkSize))
                HorizontalDivider(Modifier.padding(vertical = 10.dp), color = MaterialTheme.colorScheme.outlineVariant)
                UpdateInfoLine("发布时间", formatUpdateDate(release.publishedAt))
            }

            Text("更新说明", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Medium)
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(14.dp),
                color = MaterialTheme.colorScheme.surfaceContainerHigh,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
            ) {
                Text(
                    release.notes.trim().ifEmpty { "暂无更新说明" },
                    modifier = Modifier.padding(14.dp),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            if (release.pageUrl.isNotBlank()) {
                TextAction(
                    text = "在浏览器查看完整页面",
                    onClick = openPageInBrowser,
                    modifier = Modifier.fillMaxWidth(),
                )
            }

            when (state.phase) {
                UpdatePhase.DOWNLOADING -> {
                    val total = state.totalBytes
                    val downloaded = state.downloadedBytes
                    val fraction = if (total > 0) {
                        (downloaded.toFloat() / total.toFloat()).coerceIn(0f, 1f)
                    } else {
                        null
                    }
                    Row(
                        Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text("正在下载更新…", style = MaterialTheme.typography.bodyMedium)
                        if (fraction != null) {
                            Text(
                                "${(fraction * 100).toInt()}%",
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    if (fraction != null) {
                        LinearProgressIndicator(
                            progress = { fraction },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    } else {
                        LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                    }
                    Text(
                        if (total > 0) {
                            "已下载 ${formatByteCount(downloaded)} / ${formatByteCount(total)}"
                        } else {
                            "已下载 ${formatByteCount(downloaded)}"
                        },
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    SecondaryButton(
                        text = "取消下载",
                        onClick = { model.cancelUpdateDownload() },
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                UpdatePhase.VERIFYING -> {
                    Row(
                        Modifier.fillMaxWidth().padding(vertical = 8.dp),
                        horizontalArrangement = Arrangement.Center,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        SonarLoadingIndicator(
                            modifier = Modifier.size(20.dp),
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                        Spacer(Modifier.padding(start = 10.dp))
                        Text(
                            "正在校验安装包…",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                UpdatePhase.READY_TO_INSTALL -> {
                    val canInstall = UpdateInstaller.canInstall(context)
                    val needsPermission = !canInstall && state.awaitingPermission
                    if (state.installError.isNotBlank()) {
                        Text(
                            state.installError,
                            style = MaterialTheme.typography.bodyMedium,
                            color = LocalSonarColors.current.danger,
                        )
                    }
                    if (needsPermission) {
                        Text(
                            "需要允许 Sonar 安装未知应用；返回后会自动继续安装。",
                            style = MaterialTheme.typography.bodyMedium,
                            color = LocalSonarColors.current.warning,
                        )
                    }
                    PrimaryButton(
                        text = when {
                            needsPermission -> "去授权重试"
                            state.installerLaunched -> "重新安装"
                            else -> "安装更新"
                        },
                        onClick = launchStartInstall,
                    )
                    if (state.installError.isNotBlank() || needsPermission) {
                        TextAction(
                            text = "用浏览器打开下载链接",
                            onClick = openDownloadInBrowser,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                    Row(
                        Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.Center,
                    ) {
                        TextAction(text = "稍后", onClick = onDismiss)
                    }
                }
                UpdatePhase.IDLE -> {
                    if (state.downloadError.isNotBlank()) {
                        Text(
                            state.downloadError,
                            style = MaterialTheme.typography.bodyMedium,
                            color = LocalSonarColors.current.danger,
                        )
                    }
                    PrimaryButton(
                        text = if (state.downloadError.isNotBlank()) "重试下载" else "下载并安装",
                        onClick = startDownload,
                    )
                    if (state.downloadError.isNotBlank() && !state.verificationFailed) {
                        TextAction(
                            text = "用浏览器打开下载链接",
                            onClick = openDownloadInBrowser,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                    Row(
                        Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.Center,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        TextAction(text = "稍后", onClick = onDismiss)
                        if (!state.availableIgnored) {
                            TextAction(
                                text = "忽略此版本",
                                onClick = { model.ignoreUpdate() },
                                color = LocalSonarColors.current.textMuted,
                            )
                        }
                    }
                }
            }

            if (state.availableIgnored) {
                Text(
                    "已忽略此版本的自动提醒，手动检查时仍可安装。",
                    style = MaterialTheme.typography.bodySmall,
                    color = LocalSonarColors.current.textMuted,
                )
            }
        }
    }

    if (confirmMetered) {
        val body = if (release.apkSize > 0) {
            "当前正在使用移动网络，安装包大小 ${formatUpdateSize(release.apkSize)}。继续下载？"
        } else {
            "当前正在使用移动网络，继续下载安装包？"
        }
        ConfirmDialog(
            title = "使用移动网络下载？",
            body = body,
            confirmLabel = "继续下载",
            destructive = false,
            onConfirm = {
                confirmMetered = false
                model.downloadUpdate()
            },
            onDismiss = { confirmMetered = false },
        )
    }
}

@Composable
private fun UpdateInfoLine(label: String, value: String) {
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text(
            label,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Spacer(Modifier.weight(1f))
        Text(
            value,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
