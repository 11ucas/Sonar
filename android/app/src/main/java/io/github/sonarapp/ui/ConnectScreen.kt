package io.github.sonarapp.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.sonarapp.MainViewModel
import io.github.sonarapp.Peer
import io.github.sonarapp.ShareState
import io.github.sonarapp.peerPathLabel
import kotlinx.coroutines.delay

@Composable
private fun OpenMediaRow(title: String) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(
            SonarIcons.Folder,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.size(20.dp),
        )
        Spacer(Modifier.width(12.dp))
        Text(
            title,
            modifier = Modifier.weight(1f),
            style = MaterialTheme.typography.bodyLarge,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            "仅可阅读",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
internal fun ConnectScreen(
    model: MainViewModel,
    share: ShareState,
    onScan: () -> Unit,
    onOpenFolders: () -> Unit,
    onStartInviteSharing: () -> Unit,
) {
    var showStopConfirm by remember { mutableStateOf(false) }
    var showResetConfirm by remember { mutableStateOf(false) }
    var inviteOpen by remember { mutableStateOf(false) }
    var detailPeer by remember { mutableStateOf<Peer?>(null) }

    val online = share.running && share.state == "online"
    val reconnecting = share.running && !online && share.state != "error"
    val sharedFolders = model.folders.filter { it.allowed && it.folder.shared }
    val mediaOpenCount = (if (model.mediaState.visualEnabled) 1 else 0) + (if (model.mediaState.audioEnabled) 1 else 0)

    LaunchedEffect(Unit) {
        while (true) {
            model.refreshPeers()
            delay(2000)
        }
    }

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 14.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Text("连接", style = MaterialTheme.typography.headlineLarge, modifier = Modifier.padding(horizontal = 4.dp, vertical = 4.dp))
        }
        if (share.needsReset) {
            item {
                InfoBanner(
                    text = "连接信息已失效，需要重置共享房间",
                    tone = LocalSonarColors.current.warning,
                ) {
                    TextButton(onClick = { showResetConfirm = true }) {
                        Text("重置连接", color = MaterialTheme.colorScheme.onSurface)
                    }
                }
            }
        }
        item {
            if (!share.running) {
                OfflineHero(
                    model = model,
                    share = share,
                    onScan = onScan,
                    onOpenFolders = onOpenFolders,
                    onShowInvite = { inviteOpen = true },
                )
            } else {
                ActiveHero(
                    model = model,
                    share = share,
                    online = online,
                    reconnecting = reconnecting,
                    sharedCount = sharedFolders.size + mediaOpenCount,
                    onScan = onScan,
                    onStop = { showStopConfirm = true },
                    onRetry = { model.restartSharing() },
                    onPeerClick = { detailPeer = it },
                    onShowInvite = { inviteOpen = true },
                )
            }
        }
        if (online && (sharedFolders.isNotEmpty() || mediaOpenCount > 0)) {
            item {
                SectionLabel("已开放目录", modifier = Modifier.padding(top = 4.dp))
            }
            item {
                SonarCard(contentPadding = PaddingValues(vertical = 4.dp)) {
                    sharedFolders.take(4).forEachIndexed { index, item ->
                        Row(
                            Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                SonarIcons.Folder,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(20.dp),
                            )
                            Spacer(Modifier.width(12.dp))
                            Text(
                                item.folder.name,
                                modifier = Modifier.weight(1f),
                                style = MaterialTheme.typography.bodyLarge,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                "电脑可读写",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        if (index < minOf(sharedFolders.size, 4) - 1) {
                            HorizontalDivider(
                                modifier = Modifier.padding(start = 46.dp),
                                color = MaterialTheme.colorScheme.outlineVariant,
                            )
                        }
                    }
                    if (mediaOpenCount > 0) {
                        if (sharedFolders.isNotEmpty()) {
                            HorizontalDivider(modifier = Modifier.padding(start = 46.dp), color = MaterialTheme.colorScheme.outlineVariant)
                        }
                        if (model.mediaState.visualEnabled) OpenMediaRow("照片与视频")
                        if (model.mediaState.visualEnabled && model.mediaState.audioEnabled) {
                            HorizontalDivider(modifier = Modifier.padding(start = 46.dp), color = MaterialTheme.colorScheme.outlineVariant)
                        }
                        if (model.mediaState.audioEnabled) OpenMediaRow("音乐与音频")
                    } else if (sharedFolders.size > 4) {
                        HorizontalDivider(modifier = Modifier.padding(start = 46.dp), color = MaterialTheme.colorScheme.outlineVariant)
                    }
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clickable(role = Role.Button, onClick = onOpenFolders)
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.Center,
                    ) {
                        Text(
                            if (sharedFolders.size > 4) "查看全部 ${sharedFolders.size} 个目录" else "管理目录",
                            style = MaterialTheme.typography.labelLarge,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                    }
                }
            }
        }
    }

    if (inviteOpen) {
        InviteSheet(
            model = model,
            share = share,
            onDismiss = { inviteOpen = false },
            onStartSharing = onStartInviteSharing,
            onOpenFolders = {
                inviteOpen = false
                onOpenFolders()
            },
        )
    }
    detailPeer?.let { peer ->
        PeerDetailSheet(
            peer = peer,
            onDismiss = { detailPeer = null },
            onRevoke = { model.revoke(peer) },
        )
    }
    if (showStopConfirm) {
        ConfirmDialog(
            title = "停止共享？",
            body = "已连接的电脑将立即无法访问。已配对关系和目录授权会保留。",
            confirmLabel = "停止",
            onConfirm = {
                showStopConfirm = false
                model.stopSharing()
            },
            onDismiss = { showStopConfirm = false },
        )
    }
    if (showResetConfirm) {
        ConfirmDialog(
            title = "重置共享房间？",
            body = "所有已配对的电脑都会被断开并需要重新配对。目录授权和共享开关会保留。",
            confirmLabel = "重置",
            onConfirm = {
                showResetConfirm = false
                model.resetShareRoom()
            },
            onDismiss = { showResetConfirm = false },
        )
    }
}

@Composable
private fun OfflineHero(
    model: MainViewModel,
    share: ShareState,
    onScan: () -> Unit,
    onOpenFolders: () -> Unit,
    onShowInvite: () -> Unit,
) {
    val hasFolders = model.folders.isNotEmpty()
    SonarCard(contentPadding = PaddingValues(horizontal = 20.dp, vertical = 22.dp)) {
        Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
            HeroArtwork(active = false)
            Text(
                "扫描电脑二维码",
                style = MaterialTheme.typography.headlineSmall,
                textAlign = TextAlign.Center,
            )
            Spacer(Modifier.height(8.dp))
            Text(
                if (hasFolders) "${model.folders.size} 个目录已授权，扫码后选择开放哪些目录"
                else "在电脑 Sonar 的「添加设备」中选择「用手机扫码」",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(horizontal = 8.dp),
            )
            Spacer(Modifier.height(18.dp))
            PrimaryButton(
                text = "扫描电脑二维码",
                onClick = onScan,
                icon = SonarIcons.QrCodeScanner,
            )
            if (!hasFolders) {
                Spacer(Modifier.height(12.dp))
                Surface(
                    shape = RoundedCornerShape(14.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerHigh,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).clickable(role = Role.Button, onClick = onOpenFolders),
                ) {
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            SonarIcons.Folder,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Spacer(Modifier.width(10.dp))
                        Text(
                            "还没有授权目录",
                            modifier = Modifier.weight(1f),
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            "去添加 ›",
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                    }
                }
            }
            if (share.error.isNotEmpty()) {
                Spacer(Modifier.height(12.dp))
                Text(
                    share.error,
                    style = MaterialTheme.typography.bodySmall,
                    color = LocalSonarColors.current.danger,
                    textAlign = TextAlign.Center,
                )
            }
            Spacer(Modifier.height(6.dp))
            TextButton(onClick = onShowInvite) {
                Text("让电脑连接这台手机", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

@Composable
private fun ActiveHero(
    model: MainViewModel,
    share: ShareState,
    online: Boolean,
    reconnecting: Boolean,
    sharedCount: Int,
    onScan: () -> Unit,
    onStop: () -> Unit,
    onRetry: () -> Unit,
    onPeerClick: (Peer) -> Unit,
    onShowInvite: () -> Unit,
) {
    val colors = LocalSonarColors.current
    val statusColor = when {
        online -> colors.success
        reconnecting -> colors.warning
        else -> colors.danger
    }
    val title = when {
        online -> "正在共享"
        reconnecting -> "连接中断，正在重连…"
        else -> "连接异常"
    }
    SonarCard(contentPadding = PaddingValues(18.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            if (reconnecting) {
                SonarLoadingIndicator(modifier = Modifier.size(18.dp), color = colors.warning)
            } else {
                StatusDot(color = statusColor, size = 9.dp, pulsing = online)
            }
            Text(title, style = MaterialTheme.typography.titleLarge)
        }
        Spacer(Modifier.height(6.dp))
        val summary = when {
            online -> "${model.peers.size} 台电脑已配对 · $sharedCount 个位置已开放"
            reconnecting -> "正在重新连接中转服务，请稍候"
            else -> share.error.ifEmpty { "无法连接中转服务" }
        }
        Text(
            summary,
            style = MaterialTheme.typography.bodyMedium,
            color = if (online) MaterialTheme.colorScheme.onSurfaceVariant else statusColor,
            modifier = Modifier.padding(start = 19.dp),
        )
        if (online) {
            val lanText = if (share.lanAvailable) {
                if (share.lanAddr.isNotEmpty()) "局域网直连已开启 · ${share.lanAddr}" else "局域网直连已开启"
            } else {
                "局域网直连不可用，已配对电脑将经中转连接"
            }
            Text(
                lanText,
                style = MaterialTheme.typography.bodySmall,
                color = if (share.lanAvailable) colors.success else MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(start = 19.dp, top = 2.dp),
            )
            if (model.peers.isEmpty()) {
                Spacer(Modifier.height(10.dp))
                Text(
                    "暂无电脑接入，扫描二维码让电脑连接",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(start = 19.dp),
                )
            } else {
                Spacer(Modifier.height(8.dp))
                model.peers.forEach { peer ->
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .clickable(role = Role.Button) { onPeerClick(peer) }
                            .padding(vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        IconBadge(icon = platformIcon(peer.platform), size = 38.dp, iconSize = 19.dp)
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text(
                                peer.name.ifEmpty { "电脑" },
                                style = MaterialTheme.typography.titleSmall,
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
                                    "lan" -> colors.success
                                    "relay" -> colors.warning
                                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                                },
                                maxLines = 1,
                            )
                        }
                        Icon(
                            SonarIcons.ChevronRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(20.dp),
                        )
                    }
                }
            }
        }
        Spacer(Modifier.height(14.dp))
        when {
            reconnecting -> {
                SecondaryButton(text = "停止共享", onClick = onStop, modifier = Modifier.fillMaxWidth())
            }
            online -> {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    SecondaryButton(text = "停止共享", onClick = onStop, modifier = Modifier.weight(1f))
                    PrimaryButton(
                        text = "扫描新电脑",
                        onClick = onScan,
                        icon = SonarIcons.QrCodeScanner,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
            else -> {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    PrimaryButton(text = "重试", onClick = onRetry, modifier = Modifier.weight(1f))
                    SecondaryButton(text = "停止共享", onClick = onStop, modifier = Modifier.weight(1f))
                }
            }
        }
        Spacer(Modifier.height(4.dp))
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) {
            TextButton(onClick = onShowInvite) {
                Text(
                    "让电脑连接这台手机",
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    style = MaterialTheme.typography.bodyMedium,
                )
            }
        }
    }
}
