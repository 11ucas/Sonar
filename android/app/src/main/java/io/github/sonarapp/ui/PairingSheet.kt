@file:OptIn(ExperimentalMaterial3Api::class)

package io.github.sonarapp.ui

import android.content.Intent
import android.provider.Settings
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.sonarapp.MainViewModel
import io.github.sonarapp.PairingPhase
import io.github.sonarapp.PendingPairing
import kotlinx.coroutines.delay

@Composable
internal fun PairingSheet(
    pending: PendingPairing,
    model: MainViewModel,
    onDismiss: () -> Unit,
    onCompleted: () -> Unit,
    onRescan: () -> Unit,
    onConfirm: () -> Unit,
    onPickFolder: () -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    LaunchedEffect(pending.phase) {
        if (pending.phase == PairingPhase.Connected) {
            delay(1200)
            onCompleted()
        }
    }
    ModalBottomSheet(
        onDismissRequest = {
            if (pending.phase != PairingPhase.Connected) onDismiss()
        },
        sheetState = sheetState,
        containerColor = MaterialTheme.colorScheme.surfaceContainer,
        sheetGesturesEnabled = pending.phase == PairingPhase.Choosing || pending.phase == PairingPhase.Failed,
    ) {
        Column(
            Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 24.dp).padding(bottom = 26.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            when (pending.phase) {
                PairingPhase.Choosing -> ChoosingContent(pending, model, onConfirm, onPickFolder, onDismiss)
                PairingPhase.Starting -> ProgressContent("正在开启共享…", "正在准备可共享的目录", onDismiss)
                PairingPhase.Waiting -> ProgressContent("等待电脑接入…", "邀请已加密发送给电脑", onDismiss)
                PairingPhase.Connected -> ConnectedContent(pending)
                PairingPhase.Failed -> FailedContent(
                    pending = pending,
                    onRetry = onConfirm,
                    onEdit = { model.editPendingPairing() },
                    onRescan = onRescan,
                    onDismiss = onDismiss,
                )
            }
        }
    }
}

@Composable
private fun ChoosingContent(
    pending: PendingPairing,
    model: MainViewModel,
    onConfirm: () -> Unit,
    onPickFolder: () -> Unit,
    onDismiss: () -> Unit,
) {
    val selectedCount = pending.selected.size
    val allowedFolders = model.folders.filter { it.allowed }
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        IconBadge(icon = platformIcon(pending.request.platform), size = 48.dp, iconSize = 24.dp)
        Column(Modifier.weight(1f)) {
            Text(
                "允许「${pending.request.deviceName}」访问这台手机？",
                style = MaterialTheme.typography.titleLarge,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                Icon(
                    Icons.Outlined.Lock,
                    contentDescription = null,
                    modifier = Modifier.size(12.dp),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Text(
                    "${platformLabel(pending.request.platform)} · 端到端加密",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(top = 4.dp)) {
        SectionLabel("允许访问的目录")
        Spacer(Modifier.weight(1f))
        Text(
            "$selectedCount 个已选",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 4.dp),
        )
    }
    Surface(
        shape = RoundedCornerShape(18.dp),
        color = MaterialTheme.colorScheme.surfaceContainerHigh,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(Modifier.fillMaxWidth()) {
            if (allowedFolders.isEmpty()) {
                Column(
                    Modifier.fillMaxWidth().padding(20.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Text(
                        "还没有可共享的目录",
                        style = MaterialTheme.typography.titleSmall,
                        color = MaterialTheme.colorScheme.onSurface,
                    )
                    Text(
                        "选择手机上的文件夹，授权后再允许电脑访问。",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                }
            } else {
                allowedFolders.forEachIndexed { index, item ->
                    val key = item.folder.uri.toString()
                    val checked = key in pending.selected
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            Icons.Outlined.Folder,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(22.dp),
                        )
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text(
                                item.folder.name,
                                style = MaterialTheme.typography.bodyLarge,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                item.folder.location,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Switch(
                            checked = checked,
                            onCheckedChange = { model.togglePairingFolder(item.folder, it) },
                            modifier = Modifier.semantics {
                                contentDescription = "允许电脑访问 ${item.folder.name}"
                            },
                        )
                    }
                    if (index < allowedFolders.lastIndex) {
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 48.dp),
                            color = MaterialTheme.colorScheme.outlineVariant,
                        )
                    }
                }
            }
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Row(
                Modifier
                    .fillMaxWidth()
                    .clickable(role = Role.Button, onClick = onPickFolder)
                    .padding(horizontal = 14.dp, vertical = 13.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(
                    Icons.Outlined.Add,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.size(22.dp),
                )
                Spacer(Modifier.width(12.dp))
                Text(
                    if (allowedFolders.isEmpty()) "选择手机目录" else "添加其他目录",
                    style = MaterialTheme.typography.bodyLarge,
                    color = MaterialTheme.colorScheme.onSurface,
                )
            }
        }
    }
    Text(
        "电脑只能访问此处开启的目录，可随时在设置中断开。",
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(horizontal = 4.dp),
    )
    val notice = model.pairingNotice.ifEmpty { pending.error }
    if (notice.isNotEmpty()) {
        val context = LocalContext.current
        Column(Modifier.padding(horizontal = 4.dp)) {
            Text(
                notice,
                style = MaterialTheme.typography.bodyMedium,
                color = LocalSonarColors.current.danger,
            )
            if (model.pairingNotice.contains("通知权限")) {
                TextButton(onClick = {
                    val intent = Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                        .putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
                    runCatching { context.startActivity(intent) }
                }) {
                    Text("去系统设置开启", color = MaterialTheme.colorScheme.onSurface)
                }
            }
        }
    }
    PrimaryButton(
        text = "允许访问",
        onClick = onConfirm,
        enabled = selectedCount > 0,
    )
    TextAction("取消", onClick = onDismiss, modifier = Modifier.align(Alignment.CenterHorizontally))
    }
}

@Composable
private fun ProgressContent(title: String, subtitle: String, onCancel: () -> Unit) {
    Column(
        Modifier.fillMaxWidth().padding(vertical = 18.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        SonarLoadingIndicator(modifier = Modifier.size(48.dp), color = MaterialTheme.colorScheme.onSurface)
        Text(title, style = MaterialTheme.typography.titleMedium, textAlign = TextAlign.Center)
        Text(
            subtitle,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(4.dp))
        TextAction("取消", onClick = onCancel)
    }
}

@Composable
private fun ConnectedContent(pending: PendingPairing) {
    val success = LocalSonarColors.current.success
    Column(
        Modifier.fillMaxWidth().padding(vertical = 22.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Box(
            Modifier.size(64.dp).clip(CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Box(
                Modifier.size(64.dp).clip(CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                androidx.compose.foundation.layout.Box(
                    Modifier.size(64.dp).clip(CircleShape),
                    contentAlignment = Alignment.Center,
                ) {
                    androidx.compose.material3.Surface(
                        shape = CircleShape,
                        color = success.copy(alpha = 0.16f),
                        modifier = Modifier.size(64.dp),
                    ) {}
                    Icon(
                        Icons.Outlined.Check,
                        contentDescription = null,
                        tint = success,
                        modifier = Modifier.size(32.dp),
                    )
                }
            }
        }
        Text(
            "已连接「${pending.request.deviceName}」",
            style = MaterialTheme.typography.titleLarge,
            textAlign = TextAlign.Center,
        )
        Text(
            "电脑现在可以访问 ${pending.selectedLabel}",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
    }
}

private val PendingPairing.selectedLabel: String
    get() {
        val count = selected.size
        return if (count == 1) "1 个目录" else "$count 个目录"
    }

@Composable
private fun FailedContent(
    pending: PendingPairing,
    onRetry: () -> Unit,
    onEdit: () -> Unit,
    onRescan: () -> Unit,
    onDismiss: () -> Unit,
) {
    val danger = LocalSonarColors.current.danger
    Column(
        Modifier.fillMaxWidth().padding(vertical = 8.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Box(
            Modifier.size(56.dp).clip(CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Surface(
                shape = CircleShape,
                color = danger.copy(alpha = 0.16f),
                modifier = Modifier.size(56.dp),
            ) {}
            Icon(
                Icons.Outlined.ErrorOutline,
                contentDescription = null,
                tint = danger,
                modifier = Modifier.size(28.dp),
            )
        }
        Text(
            if (pending.expired) "二维码已过期" else "连接失败",
            style = MaterialTheme.typography.titleLarge,
            textAlign = TextAlign.Center,
        )
        Text(
            pending.error.ifEmpty { "请稍后重试" },
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(horizontal = 6.dp),
        )
        Spacer(Modifier.height(2.dp))
        if (pending.expired) {
            PrimaryButton(text = "重新扫描", onClick = onRescan)
            TextAction("取消", onClick = onDismiss, modifier = Modifier.align(Alignment.CenterHorizontally))
        } else {
            PrimaryButton(text = "重试", onClick = onRetry)
            TextAction("返回修改", onClick = onEdit, modifier = Modifier.align(Alignment.CenterHorizontally))
            TextAction("取消", onClick = onDismiss, modifier = Modifier.align(Alignment.CenterHorizontally))
        }
    }
}
