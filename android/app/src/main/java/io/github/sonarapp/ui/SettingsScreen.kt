package io.github.sonarapp.ui

import android.content.Intent
import android.net.Uri
import android.widget.Toast
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.sonarapp.MainViewModel
import io.github.sonarapp.Peer
import io.github.sonarapp.peerPathLabel
import io.github.sonarapp.SonarApplication

@Composable
internal fun SettingsScreen(model: MainViewModel) {
    val context = LocalContext.current
    var deviceNameOpen by remember { mutableStateOf(false) }
    var themeOpen by remember { mutableStateOf(false) }
    var detailPeer by remember { mutableStateOf<Peer?>(null) }
    var resetConfirm by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { model.refreshPeers() }
    val updateState by model.updateState.collectAsStateWithLifecycle()
    val versionName = remember {
        runCatching {
            context.packageManager.getPackageInfo(context.packageName, 0).versionName
        }.getOrNull() ?: "0.4.0"
    }
    val versionCode = remember {
        runCatching {
            context.packageManager.getPackageInfo(context.packageName, 0).longVersionCode
        }.getOrDefault(1L)
    }
    val themeLabel = when (model.themeMode) {
        SonarApplication.THEME_DARK -> "深色"
        SonarApplication.THEME_LIGHT -> "浅色"
        else -> "跟随系统"
    }

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 14.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Text("设置", style = MaterialTheme.typography.headlineLarge, modifier = Modifier.padding(horizontal = 4.dp, vertical = 4.dp))
        }
        if (updateState.showReminder) {
            item {
                UpdateAvailableCard(
                    state = updateState,
                    onClick = { model.openUpdateSheet() },
                )
            }
        }
        item { SectionLabel("设备") }
        item {
            SonarCard(contentPadding = PaddingValues(0.dp)) {
                SettingRow(title = "设备名称", value = model.deviceName, onClick = { deviceNameOpen = true })
            }
        }
        item { SectionLabel("已配对电脑（${model.peers.size}）") }
        item {
            if (model.peers.isEmpty()) {
                SonarCard {
                    Text(
                        "还没有已配对的电脑。在电脑上添加设备并扫码后，这里会出现它。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            } else {
                SonarCard(contentPadding = PaddingValues(vertical = 4.dp)) {
                    model.peers.forEachIndexed { index, peer ->
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clip(androidx.compose.foundation.shape.RoundedCornerShape(12.dp))
                                .clickable(role = Role.Button) { detailPeer = peer }
                                .padding(horizontal = 14.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            IconBadge(icon = platformIcon(peer.platform), size = 38.dp, iconSize = 19.dp)
                            Spacer(Modifier.width(12.dp))
                            Column(Modifier.weight(1f)) {
                                Text(
                                    peer.name.ifEmpty { "电脑" },
                                    style = MaterialTheme.typography.titleSmall,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    "${platformLabel(peer.platform)} · 配对于 ${formatPairedDate(peer.pairedAt)}",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    peerPathLabel(peer.path),
                                    style = MaterialTheme.typography.bodySmall,
                                    color = when (peer.path) {
                                        "lan" -> LocalSonarColors.current.success
                                        "relay" -> LocalSonarColors.current.warning
                                        else -> MaterialTheme.colorScheme.onSurfaceVariant
                                    },
                                    maxLines = 1,
                                )
                            }
                            Icon(
                                SonarIcons.ChevronRight,
                                contentDescription = null,
                                tint = LocalSonarColors.current.textMuted,
                                modifier = Modifier.size(20.dp),
                            )
                        }
                        if (index < model.peers.lastIndex) {
                            HorizontalDivider(
                                modifier = Modifier.padding(start = 64.dp),
                                color = MaterialTheme.colorScheme.outlineVariant,
                            )
                        }
                    }
                }
            }
        }
        item { SectionLabel("Sonar Connect") }
        item {
            SonarCard(contentPadding = PaddingValues(0.dp)) {
                SettingRow(title = "中转服务", value = "connect.mysonar.app")
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                SettingRow(
                    title = "重置共享房间",
                    titleColor = LocalSonarColors.current.danger,
                    onClick = { resetConfirm = true },
                )
            }
        }
        item {
            Text(
                "重置后所有已配对的电脑都会被断开并需要重新配对，目录授权和共享开关会保留。",
                style = MaterialTheme.typography.bodySmall,
                color = LocalSonarColors.current.textMuted,
                modifier = Modifier.padding(horizontal = 4.dp),
            )
        }
        item { SectionLabel("外观") }
        item {
            SonarCard(contentPadding = PaddingValues(0.dp)) {
                SettingRow(title = "外观", value = themeLabel, onClick = { themeOpen = true })
            }
        }
        item { SectionLabel("关于") }
        item {
            SonarCard(contentPadding = PaddingValues(0.dp)) {
                SettingRow(
                    title = "版本",
                    value = versionName,
                    onClick = {
                        copyToClipboard(context, "Sonar 版本", "Sonar Android $versionName ($versionCode)")
                        Toast.makeText(context, "版本信息已复制", Toast.LENGTH_SHORT).show()
                    },
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                val updateLabel = updateRowValue(updateState)
                SettingRow(
                    title = "检查更新",
                    value = updateLabel.ifBlank { null },
                    onClick = { model.checkForUpdatesManually() },
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                SettingRow(
                    title = "隐私政策",
                    onClick = {
                        val intent = Intent(
                            Intent.ACTION_VIEW,
                            Uri.parse("https://github.com/11ucas/Sonar/blob/main/docs/privacy.md"),
                        ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                        runCatching { context.startActivity(intent) }
                            .onFailure { model.showMessage("无法打开浏览器") }
                    },
                )
            }
        }
    }

    if (deviceNameOpen) {
        DeviceNameSheet(
            currentName = model.deviceName,
            defaultName = model.app.defaultDeviceName,
            onSave = { model.updateDeviceName(it) },
            onDismiss = { deviceNameOpen = false },
        )
    }
    if (themeOpen) {
        ThemeModeSheet(
            currentMode = model.themeMode,
            onSelect = { model.updateThemeMode(it) },
            onDismiss = { themeOpen = false },
        )
    }
    detailPeer?.let { peer ->
        PeerDetailSheet(
            peer = peer,
            onDismiss = { detailPeer = null },
            onRevoke = { model.revoke(peer) },
        )
    }
    val availableUpdate = updateState.available
    if (model.updateSheetOpen && availableUpdate != null) {
        UpdateSheet(
            model = model,
            state = updateState,
            release = availableUpdate,
            onDismiss = { model.closeUpdateSheet() },
        )
    }
    if (resetConfirm) {
        ConfirmDialog(
            title = "重置共享房间？",
            body = "所有已配对的电脑都会被断开并需要重新配对。目录授权和共享开关会保留。",
            confirmLabel = "重置",
            onConfirm = {
                resetConfirm = false
                model.resetShareRoom()
            },
            onDismiss = { resetConfirm = false },
        )
    }
}

@Composable
private fun SettingRow(
    title: String,
    value: String? = null,
    onClick: (() -> Unit)? = null,
    titleColor: androidx.compose.ui.graphics.Color = MaterialTheme.colorScheme.onSurface,
) {
    val base = if (onClick != null) {
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = onClick)
    } else {
        Modifier.fillMaxWidth()
    }
    Row(
        base.padding(horizontal = 16.dp, vertical = 15.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(title, style = MaterialTheme.typography.bodyLarge, color = titleColor, modifier = Modifier.weight(1f))
        if (value != null) {
            Text(
                value,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(start = 8.dp),
            )
        }
        if (onClick != null) {
            Icon(
                SonarIcons.ChevronRight,
                contentDescription = null,
                tint = LocalSonarColors.current.textMuted,
                modifier = Modifier.size(20.dp),
            )
        }
    }
}
