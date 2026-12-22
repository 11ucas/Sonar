@file:OptIn(ExperimentalMaterial3Api::class)

package io.github.sonarapp.ui

import android.graphics.Bitmap
import android.widget.Toast
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.google.zxing.BarcodeFormat
import com.google.zxing.qrcode.QRCodeWriter
import io.github.sonarapp.MainViewModel
import io.github.sonarapp.Peer
import io.github.sonarapp.ShareState
import io.github.sonarapp.peerPathLabel
import io.github.sonarapp.SonarApplication
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

internal fun qrBitmap(url: String, size: Int = 512): Bitmap {
    val matrix = QRCodeWriter().encode(url, BarcodeFormat.QR_CODE, size, size)
    val pixels = IntArray(size * size) {
        if (matrix[it % size, it / size]) android.graphics.Color.BLACK else android.graphics.Color.WHITE
    }
    return Bitmap.createBitmap(pixels, size, size, Bitmap.Config.ARGB_8888)
}

internal fun formatPairedDate(epochSeconds: Long): String {
    if (epochSeconds <= 0) return "未知"
    return Instant.ofEpochSecond(epochSeconds)
        .atZone(ZoneId.systemDefault())
        .format(DateTimeFormatter.ofPattern("yyyy-MM-dd"))
}

@Composable
internal fun InviteSheet(
    model: MainViewModel,
    share: ShareState,
    onDismiss: () -> Unit,
    onStartSharing: () -> Unit,
    onOpenFolders: () -> Unit,
) {
    val context = LocalContext.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var confirmRegenerate by remember { mutableStateOf(false) }
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Column(
            Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 24.dp).padding(bottom = 28.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text("让电脑连接这台手机", style = MaterialTheme.typography.titleLarge)
            Text(
                "在电脑 Sonar 的「添加设备」中粘贴链接，或扫描二维码。",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            when {
                share.running && share.url.isNotEmpty() -> {
                    val bitmap = remember(share.url) { runCatching { qrBitmap(share.url) }.getOrNull() }
                    Box(
                        Modifier.fillMaxWidth().padding(vertical = 6.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Box(
                            Modifier
                                .size(220.dp)
                                .clip(RoundedCornerShape(20.dp))
                                .background(ColorWhite)
                                .padding(14.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            if (bitmap != null) {
                                Image(
                                    bitmap = bitmap.asImageBitmap(),
                                    contentDescription = "Sonar Connect 配对二维码",
                                    modifier = Modifier.fillMaxWidth().height(192.dp),
                                )
                            }
                        }
                    }
                    Surface(
                        shape = RoundedCornerShape(14.dp),
                        color = MaterialTheme.colorScheme.surfaceContainerHigh,
                        border = androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Row(
                            Modifier.padding(start = 14.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                share.url,
                                modifier = Modifier.weight(1f),
                                style = MaterialTheme.typography.bodySmall,
                                fontFamily = MonoFamily,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            IconButton(onClick = {
                                copyToClipboard(context, "Sonar Connect", share.url)
                                Toast.makeText(context, "链接已复制", Toast.LENGTH_SHORT).show()
                            }) {
                                Icon(SonarIcons.ContentCopy, contentDescription = "复制链接")
                            }
                        }
                    }
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        Button(
                            onClick = {
                                copyToClipboard(context, "Sonar Connect", share.url)
                                Toast.makeText(context, "链接已复制", Toast.LENGTH_SHORT).show()
                            },
                            modifier = Modifier.weight(1f).height(52.dp),
                            shape = CircleShape,
                            colors = ButtonDefaults.buttonColors(
                                containerColor = MaterialTheme.colorScheme.primary,
                                contentColor = MaterialTheme.colorScheme.onPrimary,
                            ),
                        ) {
                            Text("复制链接", style = MaterialTheme.typography.labelLarge)
                        }
                        OutlinedButton(
                            onClick = { confirmRegenerate = true },
                            modifier = Modifier.weight(1f).height(52.dp),
                            shape = CircleShape,
                            border = androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                        ) {
                            Icon(SonarIcons.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("重新生成", style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurface)
                        }
                    }
                    Row(
                        Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.Center,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            SonarIcons.Lock,
                            contentDescription = null,
                            modifier = Modifier.size(12.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Spacer(Modifier.width(5.dp))
                        Text(
                            "端到端加密 · 链接在重新生成前持续有效",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                share.running -> {
                    Row(
                        Modifier.fillMaxWidth().padding(vertical = 28.dp),
                        horizontalArrangement = Arrangement.Center,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        SonarLoadingIndicator(modifier = Modifier.size(24.dp), color = MaterialTheme.colorScheme.onSurface)
                        Spacer(Modifier.width(12.dp))
                        Text("正在连接中转服务…", color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                else -> {
                    val hasSharedFolder = model.folders.any { it.allowed && it.folder.shared } ||
                        model.mediaState.visualEnabled || model.mediaState.audioEnabled
                    if (share.error.isNotEmpty()) {
                        Text(share.error, color = LocalSonarColors.current.danger, style = MaterialTheme.typography.bodyMedium)
                    }
                    if (!hasSharedFolder) {
                        Text(
                            "还没有开启共享的目录或只读媒体，请先在「目录」中添加目录或开启只读媒体。",
                            style = MaterialTheme.typography.bodyMedium,
                            color = LocalSonarColors.current.warning,
                        )
                        PrimaryButton(
                            text = "去目录开启",
                            onClick = {
                                onDismiss()
                                onOpenFolders()
                            },
                        )
                    } else {
                        Text(
                            "开启共享后，手机会生成二维码和链接，供电脑粘贴或扫描。",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        PrimaryButton(text = "开启并显示二维码", onClick = onStartSharing)
                    }
                }
            }
        }
    }
    if (confirmRegenerate) {
        ConfirmDialog(
            title = "重新生成邀请？",
            body = "旧链接会立即失效，已配对的电脑不受影响。",
            confirmLabel = "重新生成",
            onConfirm = {
                confirmRegenerate = false
                model.createInvite()
            },
            onDismiss = { confirmRegenerate = false },
        )
    }
}

@Composable
internal fun PeerDetailSheet(
    peer: Peer,
    onDismiss: () -> Unit,
    onRevoke: () -> Unit,
) {
    val context = LocalContext.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var confirmRevoke by remember { mutableStateOf(false) }
    val displayName = peer.name.ifEmpty { "电脑" }
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Column(
            Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 24.dp).padding(bottom = 28.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                IconBadge(icon = platformIcon(peer.platform), size = 52.dp, iconSize = 24.dp)
                Column(Modifier.weight(1f)) {
                    Text(displayName, style = MaterialTheme.typography.titleLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text(
                        platformLabel(peer.platform),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            SonarCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(14.dp)) {
                InfoRow("平台", platformLabel(peer.platform))
                HorizontalDivider(Modifier.padding(vertical = 10.dp), color = MaterialTheme.colorScheme.outlineVariant)
                InfoRow("配对于", formatPairedDate(peer.pairedAt))
                HorizontalDivider(Modifier.padding(vertical = 10.dp), color = MaterialTheme.colorScheme.outlineVariant)
                InfoRow("连接方式", peerPathLabel(peer.path) + if (peer.path == "lan" && peer.address.isNotEmpty()) " · ${peer.address}" else "")
                HorizontalDivider(Modifier.padding(vertical = 10.dp), color = MaterialTheme.colorScheme.outlineVariant)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text("设备指纹", style = MaterialTheme.typography.bodySmall, color = LocalSonarColors.current.textMuted)
                        Text(
                            peer.id,
                            style = MaterialTheme.typography.bodySmall,
                            fontFamily = MonoFamily,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    IconButton(onClick = {
                        copyToClipboard(context, "Sonar Connect 指纹", peer.id)
                        Toast.makeText(context, "指纹已复制", Toast.LENGTH_SHORT).show()
                    }) {
                        Icon(SonarIcons.ContentCopy, contentDescription = "复制指纹")
                    }
                }
            }
            Button(
                onClick = { confirmRevoke = true },
                modifier = Modifier.fillMaxWidth().height(52.dp),
                shape = CircleShape,
                colors = ButtonDefaults.buttonColors(
                    containerColor = LocalSonarColors.current.danger,
                    contentColor = LocalSonarColors.current.onDanger,
                ),
            ) {
                Text("断开连接", style = MaterialTheme.typography.labelLarge)
            }
            Text(
                "断开后，该电脑需要重新扫码或粘贴链接才能访问这台手机。",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
    if (confirmRevoke) {
        ConfirmDialog(
            title = "断开与「$displayName」的连接？",
            body = "之后该电脑需要重新扫码或粘贴链接才能再次访问。",
            confirmLabel = "断开连接",
            onConfirm = {
                confirmRevoke = false
                onRevoke()
                onDismiss()
            },
            onDismiss = { confirmRevoke = false },
        )
    }
}

@Composable
private fun InfoRow(label: String, value: String) {
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text(label, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.weight(1f))
        Text(value, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurface)
    }
}

@Composable
internal fun DeviceNameSheet(
    currentName: String,
    defaultName: String,
    onSave: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var value by remember { mutableStateOf(currentName) }
    val trimmed = value.trim()
    val valid = trimmed.isNotEmpty() && trimmed.length <= 32
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Column(
            Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 24.dp).padding(bottom = 28.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text("设备名称", style = MaterialTheme.typography.titleLarge)
            OutlinedTextField(
                value = value,
                onValueChange = { if (it.length <= 32) value = it },
                modifier = Modifier.fillMaxWidth(),
                label = { Text("名称") },
                supportingText = { Text("电脑上会显示这个名称 · 默认「$defaultName」") },
                singleLine = true,
                shape = RoundedCornerShape(14.dp),
            )
            PrimaryButton(
                text = "保存",
                onClick = { onSave(trimmed); onDismiss() },
                enabled = valid,
            )
        }
    }
}

@Composable
internal fun ThemeModeSheet(
    currentMode: String,
    onSelect: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val options = listOf(
        SonarApplication.THEME_SYSTEM to "跟随系统",
        SonarApplication.THEME_DARK to "深色",
        SonarApplication.THEME_LIGHT to "浅色",
    )
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Column(
            Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 24.dp).padding(bottom = 28.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Text("外观", style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(bottom = 6.dp))
            options.forEach { (mode, label) ->
                val selected = currentMode == mode
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .clickable(role = Role.RadioButton) { onSelect(mode); onDismiss() }
                        .padding(horizontal = 6.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    RadioButton(selected = selected, onClick = { onSelect(mode); onDismiss() })
                    Text(label, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.weight(1f))
                    if (selected) {
                        Icon(SonarIcons.Check, contentDescription = null, tint = MaterialTheme.colorScheme.onSurface)
                    }
                }
            }
        }
    }
}

internal fun copyToClipboard(context: android.content.Context, label: String, text: String) {
    val manager = context.getSystemService(android.content.ClipboardManager::class.java)
    manager.setPrimaryClip(android.content.ClipData.newPlainText(label, text))
}

private val ColorWhite = androidx.compose.ui.graphics.Color.White
