package io.github.sonarapp

import android.Manifest
import android.app.Activity
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Intent
import android.graphics.Bitmap
import android.os.Bundle
import android.os.PersistableBundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.Button
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.google.zxing.BarcodeFormat
import com.google.zxing.qrcode.QRCodeWriter
import kotlinx.coroutines.delay

class MainActivity : ComponentActivity() {
    private val model by viewModels<MainViewModel>()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent { Sonar(model) }
    }

    override fun onResume() {
        super.onResume()
        model.reload()
    }
}

private val palette = lightColorScheme(
    primary = Color(0xFF245948),
    onPrimary = Color.White,
    primaryContainer = Color(0xFFD9EDE1),
    onPrimaryContainer = Color(0xFF153D30),
    background = Color(0xFFF7F8F3),
    surface = Color(0xFFFDFDF9),
    surfaceVariant = Color(0xFFE7EBE3),
    onSurface = Color(0xFF192720),
    onSurfaceVariant = Color(0xFF46534A),
    outline = Color(0xFF75847A),
)

@Composable
private fun Sonar(model: MainViewModel) {
    MaterialTheme(colorScheme = palette) {
        val context = LocalContext.current
        val share by model.app.shareStatus.collectAsStateWithLifecycle()
        val snack = remember { SnackbarHostState() }
        val notifications = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
            if (granted) model.startSharing() else model.error = "共享需要可见的状态通知"
        }
        val folderPicker = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
            if (result.resultCode == Activity.RESULT_OK) {
                result.data?.data?.let { model.addFolder(it, result.data?.flags ?: 0) }
            }
        }
        var advanced by rememberSaveable { mutableStateOf(false) }
        var revoke by remember { mutableStateOf<Peer?>(null) }
        var reset by remember { mutableStateOf(false) }
        val hasSharedFolder = model.folders.any { (folder, allowed) -> folder.shared && allowed }
        val openFolderPicker = {
            folderPicker.launch(
                Intent(Intent.ACTION_OPEN_DOCUMENT_TREE)
                    .addFlags(
                        Intent.FLAG_GRANT_READ_URI_PERMISSION or
                            Intent.FLAG_GRANT_WRITE_URI_PERMISSION or
                            Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION,
                    )
                    .putExtra(Intent.EXTRA_LOCAL_ONLY, true),
            )
        }

        LaunchedEffect(model.error) {
            if (model.error.isNotEmpty()) {
                val message = model.error
                snack.showSnackbar(message)
                if (model.error == message) model.error = ""
            }
        }
        LaunchedEffect(share.url, share.state) { model.refreshDevices() }

        Scaffold(
            containerColor = MaterialTheme.colorScheme.background,
            snackbarHost = { SnackbarHost(snack) },
        ) { insets ->
            LazyColumn(
                modifier = Modifier.padding(insets).fillMaxSize(),
                contentPadding = PaddingValues(horizontal = 20.dp, vertical = 18.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                item {
                    Text(
                        "Sonar Connect",
                        style = MaterialTheme.typography.headlineMedium,
                        fontWeight = FontWeight.SemiBold,
                    )
                    Text(
                        "让已配对的电脑访问手机上授权的目录。",
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(top = 4.dp),
                    )
                }
                item {
                    ShareCard(
                        state = share,
                        sharedFolders = model.folders.count { (folder, allowed) -> folder.shared && allowed },
                        hasSharedFolder = hasSharedFolder,
                        onStart = {
                            if (SharingService.canNotify(context)) model.startSharing()
                            else notifications.launch(Manifest.permission.POST_NOTIFICATIONS)
                        },
                        onStop = model::stopSharing,
                        onAdvanced = { advanced = true },
                    )
                }
                item {
                    FoldersCard(
                        folders = model.folders,
                        onAuthorize = openFolderPicker,
                        onShare = model::share,
                        onRemove = model::removeFolder,
                    )
                }
                if (share.state == "online") {
                    item { InvitationCard(model, share) }
                }
                item {
                    PeersCard(
                        peers = model.peers,
                        needsReset = share.needsReset,
                        onRevoke = { revoke = it },
                        onReset = { reset = true },
                    )
                }
            }
        }

        if (advanced) {
            var relay by remember { mutableStateOf(model.relay) }
            var secret by remember { mutableStateOf(model.secret) }
            androidx.compose.material3.AlertDialog(
                onDismissRequest = { advanced = false },
                title = { Text("中转设置") },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(
                            relay,
                            { relay = it },
                            label = { Text("自建 HTTPS 地址") },
                            placeholder = { Text("留空使用官方中转") },
                        )
                        OutlinedTextField(
                            secret,
                            { secret = it },
                            label = { Text("部署密码") },
                            visualTransformation = PasswordVisualTransformation(),
                        )
                    }
                },
                confirmButton = {
                    TextButton(onClick = {
                        model.config(relay, secret)
                        advanced = false
                    }) { Text("保存") }
                },
                dismissButton = { TextButton(onClick = { advanced = false }) { Text("取消") } },
            )
        }
        revoke?.let { peer ->
            Confirm("撤销共享访问", "「${peer.name.ifEmpty { "电脑" }}」将无法继续访问手机。", "撤销", { revoke = null }) {
                revoke = null
                model.revoke(peer)
            }
        }
        if (reset) {
            Confirm("重置共享房间", "已配对电脑需要重新配对。", "重置", { reset = false }) {
                reset = false
                model.resetShareRoom()
            }
        }
    }
}

@Composable
private fun ShareCard(
    state: ShareState,
    sharedFolders: Int,
    hasSharedFolder: Boolean,
    onStart: () -> Unit,
    onStop: () -> Unit,
    onAdvanced: () -> Unit,
) {
    ElevatedCard {
        Column(
            Modifier.fillMaxWidth().padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text(
                when {
                    !state.running -> "共享已关闭"
                    state.state == "online" -> "共享已开启"
                    state.state == "error" -> "连接异常"
                    else -> "正在连接"
                },
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Medium,
            )
            Text("已共享 $sharedFolders 个本地目录")
            if (!state.running && !hasSharedFolder) {
                Text(
                    "先在下方授权目录，并打开「允许电脑访问」。",
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            if (state.error.isNotEmpty()) {
                Text(state.error, color = MaterialTheme.colorScheme.error)
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                if (state.running) {
                    OutlinedButton(onClick = onStop) { Text("停止共享") }
                } else {
                    Button(onClick = onStart, enabled = hasSharedFolder) { Text("开启共享") }
                }
                TextButton(onClick = onAdvanced, enabled = !state.running) { Text("高级设置") }
            }
        }
    }
}

@Composable
private fun FoldersCard(
    folders: List<Pair<Folder, Boolean>>,
    onAuthorize: () -> Unit,
    onShare: (Folder, Boolean) -> Unit,
    onRemove: (Folder) -> Unit,
) {
    ElevatedCard {
        Column(
            Modifier.fillMaxWidth().padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    "授权目录",
                    style = MaterialTheme.typography.titleMedium,
                    modifier = Modifier.weight(1f),
                )
                Button(onClick = onAuthorize) { Text("授权目录") }
            }
            Text(
                "授权后，还要打开目录开关，电脑才能访问。",
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (folders.isEmpty()) {
                Text(
                    "尚未授权目录。",
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(vertical = 12.dp),
                )
            }
            folders.forEach { (folder, allowed) ->
                HorizontalDivider(color = MaterialTheme.colorScheme.surfaceVariant)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(folder.name, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text(
                            if (allowed) {
                                if (folder.shared) "电脑可读写" else "尚未共享"
                            } else {
                                "授权已失效，请重新授权"
                            },
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Switch(
                        checked = allowed && folder.shared,
                        onCheckedChange = { onShare(folder, it) },
                        enabled = allowed,
                        modifier = Modifier.semantics { contentDescription = "允许电脑访问 ${folder.name}" },
                    )
                }
                TextButton(
                    onClick = { onRemove(folder) },
                    modifier = Modifier.align(Alignment.End),
                ) { Text("移除授权目录") }
            }
        }
    }
}

@Composable
private fun InvitationCard(model: MainViewModel, state: ShareState) {
    val context = LocalContext.current
    var now by remember(state.expiresAt) { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(state.expiresAt) {
        while (state.expiresAt > now) {
            delay(1000)
            now = System.currentTimeMillis()
        }
    }
    val valid = state.url.isNotEmpty() && state.expiresAt > now

    ElevatedCard {
        Column(
            Modifier.fillMaxWidth().padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text("电脑邀请", style = MaterialTheme.typography.titleMedium)
            if (valid) {
                val code = remember(state.url) { runCatching { qrCode(state.url) }.getOrNull() }
                code?.let {
                    Image(
                        bitmap = it.asImageBitmap(),
                        contentDescription = "Sonar Connect 配对二维码",
                        modifier = Modifier.size(196.dp).background(Color.White).align(Alignment.CenterHorizontally),
                    )
                }
                val seconds = (state.expiresAt - now).coerceAtLeast(0) / 1000
                Text("剩余 %d:%02d · 在电脑的「添加远程主机」中粘贴链接".format(seconds / 60, seconds % 60))
            } else {
                Text("在电脑连接前，生成一次性邀请。", color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(onClick = model::createInvite) { Text(if (valid) "重新生成邀请" else "生成邀请") }
                if (valid) {
                    OutlinedButton(onClick = {
                        val clip = ClipData.newPlainText("Sonar Connect", state.url)
                        clip.description.extras = PersistableBundle().apply {
                            putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true)
                        }
                        context.getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
                    }) { Text("复制链接") }
                }
            }
        }
    }
}

@Composable
private fun PeersCard(
    peers: List<Peer>,
    needsReset: Boolean,
    onRevoke: (Peer) -> Unit,
    onReset: () -> Unit,
) {
    ElevatedCard {
        Column(
            Modifier.fillMaxWidth().padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text("已配对电脑", style = MaterialTheme.typography.titleMedium)
            if (peers.isEmpty()) {
                Text("暂无已配对电脑。", color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            peers.forEach { peer ->
                ListItem(
                    headlineContent = { Text(peer.name.ifEmpty { "电脑" }, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                    supportingContent = { Text(peer.id.take(12)) },
                    trailingContent = { TextButton(onClick = { onRevoke(peer) }) { Text("撤销") } },
                )
            }
            if (needsReset) {
                OutlinedButton(onClick = onReset) { Text("重置共享房间") }
            }
        }
    }
}

private fun qrCode(url: String): Bitmap {
    val size = 512
    val matrix = QRCodeWriter().encode(url, BarcodeFormat.QR_CODE, size, size)
    val pixels = IntArray(size * size) {
        if (matrix[it % size, it / size]) android.graphics.Color.BLACK else android.graphics.Color.WHITE
    }
    return Bitmap.createBitmap(pixels, size, size, Bitmap.Config.ARGB_8888)
}

@Composable
private fun Confirm(title: String, body: String, action: String, onCancel: () -> Unit, confirm: () -> Unit) {
    androidx.compose.material3.AlertDialog(
        onDismissRequest = onCancel,
        title = { Text(title) },
        text = { Text(body) },
        confirmButton = {
            TextButton(onClick = confirm) {
                Text(action, color = MaterialTheme.colorScheme.error)
            }
        },
        dismissButton = { TextButton(onClick = onCancel) { Text("取消") } },
    )
}
