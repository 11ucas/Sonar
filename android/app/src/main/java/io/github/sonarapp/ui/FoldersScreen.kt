package io.github.sonarapp.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.sonarapp.Folder
import io.github.sonarapp.FolderItem
import io.github.sonarapp.MainViewModel
import io.github.sonarapp.MediaAccess
import io.github.sonarapp.validateFolderAlias

@Composable
internal fun FoldersScreen(
    model: MainViewModel,
    onPickFolder: () -> Unit,
) {
    var renameTarget by remember { mutableStateOf<Folder?>(null) }
    var removeTarget by remember { mutableStateOf<Folder?>(null) }
    val allowedCount = model.folders.count { it.allowed }
    val sharedCount = model.folders.count { it.allowed && it.folder.shared }
    val visualPermissionLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {
        model.applyMediaPermission(audio = false)
    }
    val audioPermissionLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {
        model.applyMediaPermission(audio = true)
    }

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 14.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(Modifier.weight(1f)) {
                    Text("目录", style = MaterialTheme.typography.headlineLarge)
                    Text(
                        "已授权 $allowedCount 个 · 已共享 $sharedCount 个",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(top = 2.dp),
                    )
                }
                IconButton(onClick = onPickFolder) {
                    Icon(SonarIcons.Add, contentDescription = "添加目录")
                }
            }
        }
        item { SectionLabel("只读媒体", modifier = Modifier.padding(top = 4.dp)) }
        item {
            MediaCard(
                state = model.mediaState,
                onVisualToggle = { enabled ->
                    if (enabled) {
                        visualPermissionLauncher.launch(model.app.documents.mediaPermissionRequest(audio = false))
                    } else {
                        model.setMediaVisualEnabled(false)
                    }
                },
                onAudioToggle = { enabled ->
                    if (enabled) {
                        audioPermissionLauncher.launch(model.app.documents.mediaPermissionRequest(audio = true))
                    } else {
                        model.setMediaAudioEnabled(false)
                    }
                },
                onReselectVisual = {
                    visualPermissionLauncher.launch(model.app.documents.mediaPermissionRequest(audio = false))
                },
            )
        }
        if (model.folders.isEmpty()) {
            item {
                SonarCard(contentPadding = PaddingValues(0.dp)) {
                    EmptyState(
                        icon = SonarIcons.FolderOpen,
                        title = "还没有授权目录",
                        description = "选择手机上的文件夹，授权后可按需共享给已连接的电脑。",
                    ) {
                        Button(
                            onClick = onPickFolder,
                            shape = RoundedCornerShape(50),
                            colors = ButtonDefaults.buttonColors(
                                containerColor = MaterialTheme.colorScheme.primary,
                                contentColor = MaterialTheme.colorScheme.onPrimary,
                            ),
                            contentPadding = PaddingValues(horizontal = 24.dp, vertical = 10.dp),
                        ) {
                            Text("选择目录", style = MaterialTheme.typography.labelLarge)
                        }
                    }
                }
            }
        } else {
            items(model.folders, key = { it.folder.uri.toString() }) { item ->
                FolderCard(
                    item = item,
                    onShareChange = { enabled -> model.share(item.folder, enabled) },
                    onReauthorize = onPickFolder,
                    onRename = { renameTarget = item.folder },
                    onRemove = { removeTarget = item.folder },
                )
            }
        }
    }

    renameTarget?.let { folder ->
        RenameFolderDialog(
            folder = folder,
            onDismiss = { renameTarget = null },
            onConfirm = { newName ->
                model.renameFolder(folder, newName)
                renameTarget = null
            },
        )
    }
    removeTarget?.let { folder ->
        ConfirmDialog(
            title = "移除「${folder.name}」？",
            body = "电脑将立即无法访问该目录，系统授权会一并释放。",
            confirmLabel = "移除",
            onConfirm = {
                model.removeFolder(folder)
                removeTarget = null
            },
            onDismiss = { removeTarget = null },
        )
    }
}

@Composable
private fun FolderCard(
    item: FolderItem,
    onShareChange: (Boolean) -> Unit,
    onReauthorize: () -> Unit,
    onRename: () -> Unit,
    onRemove: () -> Unit,
) {
    val folder = item.folder
    val allowed = item.allowed
    val colors = LocalSonarColors.current
    var menuOpen by remember { mutableStateOf(false) }
    val statusColor = when {
        !allowed -> colors.warning
        folder.shared -> colors.success
        else -> colors.textMuted
    }
    val statusText = when {
        !allowed -> "授权已失效 · 点此重新授权"
        folder.shared -> "电脑可读写"
        else -> "未共享"
    }
    SonarCard(
        onClick = if (!allowed) onReauthorize else null,
        contentPadding = PaddingValues(start = 14.dp, end = 4.dp, top = 10.dp, bottom = 10.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconBadge(
                icon = SonarIcons.Folder,
                size = 42.dp,
                iconSize = 20.dp,
                tint = if (allowed) MaterialTheme.colorScheme.onSurface else colors.textMuted,
            )
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    folder.name,
                    style = MaterialTheme.typography.bodyLarge,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                    modifier = Modifier.padding(top = 2.dp),
                ) {
                    StatusDot(color = statusColor, size = 6.dp)
                    Text(
                        statusText,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Text(
                    folder.location,
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (allowed) {
                Switch(
                    checked = folder.shared,
                    onCheckedChange = onShareChange,
                    modifier = Modifier.semantics {
                        contentDescription = "允许电脑访问 ${folder.name}"
                    },
                )
            }
            Box {
                IconButton(onClick = { menuOpen = true }) {
                    Icon(SonarIcons.MoreVert, contentDescription = "更多操作")
                }
                DropdownMenu(
                    expanded = menuOpen,
                    onDismissRequest = { menuOpen = false },
                    containerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
                ) {
                    DropdownMenuItem(
                        text = { Text("重命名") },
                        onClick = {
                            menuOpen = false
                            onRename()
                        },
                    )
                    DropdownMenuItem(
                        text = { Text("移除目录", color = colors.danger) },
                        onClick = {
                            menuOpen = false
                            onRemove()
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun RenameFolderDialog(
    folder: Folder,
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit,
) {
    var value by remember(folder.name) { mutableStateOf(folder.name) }
    val validation = validateFolderAlias(value, folder.name)
    val valid = validation.valid
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
        title = { Text("重命名目录", style = MaterialTheme.typography.titleLarge) },
        text = {
            Column {
                OutlinedTextField(
                    value = value,
                    onValueChange = { if (it.length <= 32) value = it },
                    modifier = Modifier.fillMaxWidth(),
                    singleLine = true,
                    label = { Text("目录名称") },
                    shape = RoundedCornerShape(14.dp),
                )
                validation.message?.let { message ->
                    Text(
                        message,
                        style = MaterialTheme.typography.bodySmall,
                        color = LocalSonarColors.current.danger,
                        modifier = Modifier.padding(top = 6.dp),
                    )
                }
            }
        },
        confirmButton = {
            TextButton(onClick = { onConfirm(validation.trimmed) }, enabled = valid) {
                Text("保存", color = if (valid) MaterialTheme.colorScheme.onSurface else LocalSonarColors.current.textMuted)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("取消", color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        },
    )
}

@Composable
private fun MediaCard(
    state: MediaAccess,
    onVisualToggle: (Boolean) -> Unit,
    onAudioToggle: (Boolean) -> Unit,
    onReselectVisual: () -> Unit,
) {
    val colors = LocalSonarColors.current
    SonarCard(contentPadding = PaddingValues(horizontal = 14.dp, vertical = 12.dp)) {
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            MediaRow(
                title = "照片与视频",
                subtitle = when {
                    state.visualEnabled && state.visualPermission == "partial" -> "已开启 · 仅可访问所选项目（可能过期）"
                    state.visualEnabled -> "已开启 · 电脑可只读浏览"
                    state.visualPermission != "none" -> "未共享"
                    else -> "默认关闭，开启时请求系统权限"
                },
                checked = state.visualEnabled,
                onCheckedChange = onVisualToggle,
                description = "允许电脑只读浏览照片和视频",
            )
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            MediaRow(
                title = "音乐与音频",
                subtitle = when {
                    state.audioEnabled -> "已开启 · 电脑可只读浏览"
                    state.audioPermission -> "未共享"
                    else -> "默认关闭，开启时请求系统权限"
                },
                checked = state.audioEnabled,
                onCheckedChange = onAudioToggle,
                description = "允许电脑只读浏览音乐和音频",
            )
            if (state.visualEnabled && state.visualPermission == "partial") {
                TextButton(onClick = onReselectVisual, modifier = Modifier.align(Alignment.End)) {
                    Text("重新选择照片和视频")
                }
            }
            Text(
                "开启后所有已配对电脑可在「常用位置」只读浏览，不能修改或删除；文档、下载和应用数据仍需通过授权目录共享。",
                style = MaterialTheme.typography.bodySmall,
                color = colors.textMuted,
            )
        }
    }
}

@Composable
private fun MediaRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    description: String,
) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(
                title,
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = FontWeight.Medium,
            )
            Text(
                subtitle,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(top = 2.dp),
            )
        }
        Switch(
            checked = checked,
            onCheckedChange = onCheckedChange,
            modifier = Modifier.semantics {
                contentDescription = description
            },
        )
    }
}
