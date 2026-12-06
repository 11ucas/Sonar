package io.github.sonarapp

import android.Manifest
import android.app.Activity
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.os.Bundle
import android.os.PersistableBundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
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
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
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
        val share by model.app.shareStatus.collectAsStateWithLifecycle()
        val state = model.location
        BackHandler(model.tab != Tab.Connect && (state.path != "/" || state.host != null)) { model.up() }
        val snack = remember { SnackbarHostState() }
        LaunchedEffect(model.error) {
            if (model.error.isNotEmpty()) {
                val message = model.error
                snack.showSnackbar(message)
                if (model.error == message) model.error = ""
            }
        }
        Scaffold(
            containerColor = MaterialTheme.colorScheme.background,
            snackbarHost = { SnackbarHost(snack) },
            bottomBar = {
                NavigationBar {
                    Tab.entries.forEach { tab ->
                        NavigationBarItem(
                            selected = model.tab == tab,
                            onClick = { model.select(tab) },
                            icon = {
                                when (tab) {
                                    Tab.Local -> EntryIcon(true)
                                    Tab.Devices -> Symbol("▱")
                                    Tab.Connect -> Symbol("◎")
                                }
                            },
                            label = { Text(tab.title, maxLines = 1) },
                        )
                    }
                }
            },
        ) { insets ->
            Column(Modifier.padding(insets).fillMaxSize().padding(horizontal = 20.dp)) {
                if (model.tab != Tab.Devices || state.host == null) {
                    Text(
                        model.tab.title,
                        style = MaterialTheme.typography.headlineMedium,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.padding(top = 18.dp, bottom = 12.dp),
                    )
                }
                model.transfer?.let { transfer ->
                    Surface(
                        shape = RoundedCornerShape(14.dp),
                        color = MaterialTheme.colorScheme.primaryContainer,
                        modifier = Modifier.fillMaxWidth().padding(bottom = 8.dp),
                    ) {
                        Column(Modifier.padding(horizontal = 12.dp, vertical = 6.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(transfer.name, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                                TextButton(onClick = model::cancelTransfer) { Text("取消传输") }
                            }
                            if (transfer.total > 0) {
                                LinearProgressIndicator(
                                    progress = { (transfer.bytes.toFloat() / transfer.total).coerceIn(0f, 1f) },
                                    modifier = Modifier.fillMaxWidth(),
                                )
                            } else LinearProgressIndicator(Modifier.fillMaxWidth())
                        }
                    }
                }
                when (model.tab) {
                    Tab.Local -> Browser(model)
                    Tab.Devices -> if (state.host == null) Devices(model) else Browser(model)
                    Tab.Connect -> Connect(model, share)
                }
            }
        }
    }
}

@Composable
private fun ColumnScope.Browser(model: MainViewModel) {
    val location = model.location
    val localRoot = location.host == null && location.path == "/"
    val canWrite = location.host?.editable ?: !localRoot
    var selected by remember(location) { mutableStateOf<Entry?>(null) }
    var deleting by remember(location) { mutableStateOf<Entry?>(null) }
    var naming by remember(location) { mutableStateOf<NameRequest?>(null) }
    var download by remember(location) { mutableStateOf<Entry?>(null) }
    var manage by rememberSaveable { mutableStateOf(false) }
    val folderPicker = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        if (result.resultCode == Activity.RESULT_OK) {
            result.data?.let { data -> data.data?.let { model.addFolder(it, data.flags) } }
        }
    }
    val uploadPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) model.uploadName(uri) { original ->
            naming = NameRequest("上传文件", original) { name -> model.upload(uri, name) }
        }
    }
    val openFolderPicker = {
        folderPicker.launch(
            Intent(Intent.ACTION_OPEN_DOCUMENT_TREE)
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION or Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION)
                .putExtra(Intent.EXTRA_LOCAL_ONLY, true),
        )
    }

    if (!localRoot) {
        Row(Modifier.fillMaxWidth().padding(top = 6.dp), verticalAlignment = Alignment.CenterVertically) {
            TextButton(onClick = model::up) { Text("上一级") }
            if (location.host != null) {
                TextButton(onClick = { model.open(Location(null, "/")) }) { Text("设备列表") }
            }
        }
        Text(
            location.host?.name ?: location.path.substringAfterLast('/'),
            style = MaterialTheme.typography.titleLarge,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(location.path, style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
    }

    OutlinedTextField(
        value = model.query,
        onValueChange = { model.query = it },
        modifier = Modifier.fillMaxWidth().padding(top = 12.dp),
        placeholder = { Text("筛选当前目录") },
        singleLine = true,
    )
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        TextButton(onClick = model::toggleGrid) { Text(if (model.grid) "列表视图" else "网格视图") }
        TextButton(onClick = model::reload) { Text("刷新") }
        Spacer(Modifier.weight(1f))
        if (localRoot) {
            TextButton(onClick = { manage = true }) { Text("管理目录") }
        } else if (canWrite) {
            TextButton(onClick = {
                naming = NameRequest("新建文件夹") { model.modify("mkdir", childPath(location.path, it)) }
            }) { Text("新建") }
            if (location.host != null) TextButton(
                onClick = { uploadPicker.launch(arrayOf("*/*")) },
                enabled = model.transfer == null,
            ) { Text("上传") }
        }
    }
    if (localRoot) Button(onClick = openFolderPicker, modifier = Modifier.padding(bottom = 10.dp)) { Text("授权目录") }
    if (location.host != null && !canWrite && !model.loading && model.loadError.isEmpty()) {
        Text("更新桌面端 Sonar 后可修改文件。", style = MaterialTheme.typography.bodySmall, modifier = Modifier.padding(bottom = 8.dp))
    }
    if (model.loading) LinearProgressIndicator(Modifier.fillMaxWidth())
    if (model.loadError.isNotEmpty()) {
        StatusMessage("无法读取目录", model.loadError)
        return
    }
    val files = model.files.filter { it.name.contains(model.query.trim(), ignoreCase = true) }
    if (files.isEmpty() && !model.loading) {
        StatusMessage(
            if (model.query.isBlank()) "这里还没有文件" else "没有匹配项",
            if (localRoot && model.query.isBlank()) "授权一个本地目录后即可浏览。" else "",
        )
    }

    val action: (Entry) -> Unit = { entry ->
        if (entry.directory) model.open(location.copy(path = entry.path))
        else selected = entry
    }
    if (model.grid) {
        LazyVerticalGrid(
            columns = GridCells.Adaptive(128.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.weight(1f),
            contentPadding = PaddingValues(bottom = 12.dp),
        ) {
            items(files, key = Entry::path) { entry ->
                ElevatedCard(onClick = { action(entry) }) {
                    Column(Modifier.padding(10.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            EntryIcon(entry.directory, 26)
                            Spacer(Modifier.weight(1f))
                            if (!localRoot && (canWrite || !entry.directory)) {
                                More(entry) { selected = entry }
                            }
                        }
                        Text(entry.name, maxLines = 2, overflow = TextOverflow.Ellipsis)
                        if (!entry.directory) Text(sizeLabel(entry.size), style = MaterialTheme.typography.labelSmall)
                    }
                }
            }
        }
    } else {
        LazyColumn(Modifier.weight(1f), contentPadding = PaddingValues(bottom = 12.dp)) {
            items(files, key = Entry::path) { entry ->
                ListItem(
                    modifier = Modifier.clickable { action(entry) },
                    leadingContent = { EntryIcon(entry.directory) },
                    headlineContent = { Text(entry.name, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                    supportingContent = if (entry.directory) null else ({ Text(sizeLabel(entry.size)) }),
                    trailingContent = if (!localRoot && (canWrite || !entry.directory)) {
                        { More(entry) { selected = entry } }
                    } else null,
                    colors = ListItemDefaults.colors(containerColor = MaterialTheme.colorScheme.background),
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.surfaceVariant)
            }
        }
    }

    if (manage) ManageFolders(model) { manage = false }
    selected?.let { entry ->
        val mutable = canWrite && !localRoot
        AlertDialog(
            onDismissRequest = { selected = null },
            title = { Text(entry.name) },
            text = {
                Column {
                    if (location.host != null && !entry.directory) TextButton(
                        onClick = { selected = null; download = entry },
                        enabled = model.transfer == null,
                    ) { Text("下载") }
                    if (mutable) TextButton(onClick = {
                        selected = null
                        naming = NameRequest("重命名", entry.name) { name ->
                            if (name != entry.name) model.modify("rename", entry.path, childPath(parentPath(entry.path), name))
                        }
                    }) { Text("重命名") }
                    if (mutable && (!entry.directory || location.host != null)) TextButton(
                        onClick = { selected = null; deleting = entry },
                    ) { Text("删除", color = MaterialTheme.colorScheme.error) }
                    if (!entry.directory) Text(sizeLabel(entry.size), style = MaterialTheme.typography.bodySmall)
                }
            },
            confirmButton = { TextButton(onClick = { selected = null }) { Text("关闭") } },
        )
    }
    deleting?.let { entry ->
        Confirm(
            if (entry.directory) "删除空文件夹" else "永久删除文件",
            "删除「${entry.name}」后无法撤销。",
            "删除",
            onCancel = { deleting = null },
        ) { deleting = null; model.modify("delete", entry.path) }
    }
    naming?.let { request ->
        NameDialog(request, onCancel = { naming = null }) { result -> naming = null; request.action(result) }
    }
    download?.let { entry ->
        DownloadDialog(model, entry, onCancel = { download = null }) { folder, name ->
            download = null
            model.download(entry, folder, name)
        }
    }
}

private data class NameRequest(val title: String, val initial: String = "", val action: (String) -> Unit)

@Composable
private fun NameDialog(request: NameRequest, onCancel: () -> Unit, save: (String) -> Unit) {
    var text by rememberSaveable(request.title, request.initial) { mutableStateOf(request.initial) }
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text(request.title) },
        text = { OutlinedTextField(text, { text = it }, label = { Text("名称") }, singleLine = true) },
        confirmButton = { TextButton(onClick = { save(text.trim()) }, enabled = validName(text.trim())) { Text("确定") } },
        dismissButton = { TextButton(onClick = onCancel) { Text("取消") } },
    )
}

@Composable
private fun DownloadDialog(model: MainViewModel, entry: Entry, onCancel: () -> Unit, save: (String, String) -> Unit) {
    var path by rememberSaveable { mutableStateOf("/") }
    var name by rememberSaveable { mutableStateOf(entry.name) }
    var dirs by remember { mutableStateOf(emptyList<Entry>()) }
    LaunchedEffect(path) {
        dirs = emptyList()
        val current = path
        model.localDirs(path) { if (path == current) dirs = it }
    }
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text("保存文件") },
        text = {
            Column {
                OutlinedTextField(name, { name = it }, label = { Text("名称") }, singleLine = true)
                Text(path, style = MaterialTheme.typography.labelMedium, modifier = Modifier.padding(top = 10.dp))
                if (path != "/") TextButton(onClick = { path = parentPath(path) }) { Text("上一级") }
                LazyColumn(Modifier.heightIn(max = 200.dp)) {
                    items(dirs, key = Entry::path) { dir ->
                        TextButton(onClick = { path = dir.path }) { Text(dir.name) }
                    }
                }
                if (path == "/" && dirs.isEmpty()) Text("请先在「我的文件」授权下载目录。")
            }
        },
        confirmButton = { TextButton(onClick = { save(path, name.trim()) }, enabled = path != "/" && validName(name.trim())) { Text("保存") } },
        dismissButton = { TextButton(onClick = onCancel) { Text("取消") } },
    )
}

@Composable
private fun ManageFolders(model: MainViewModel, close: () -> Unit) {
    AlertDialog(
        onDismissRequest = close,
        title = { Text("管理目录") },
        text = {
            LazyColumn(Modifier.heightIn(max = 360.dp)) {
                items(model.folders, key = { it.first.uri.toString() }) { (folder, allowed) ->
                    ListItem(
                        headlineContent = { Text(folder.name) },
                        supportingContent = { Text(if (allowed) "允许电脑访问" else "授权已失效，请重新授权") },
                        trailingContent = {
                            Switch(
                                checked = allowed && folder.shared,
                                onCheckedChange = { model.share(folder, it) },
                                enabled = allowed,
                                modifier = Modifier.semantics { contentDescription = "共享 ${folder.name}" },
                            )
                        },
                    )
                    TextButton(onClick = { model.removeFolder(folder) }) { Text("移除授权目录") }
                }
                if (model.folders.isEmpty()) item { Text("尚无已授权目录。") }
            }
        },
        confirmButton = { TextButton(onClick = close) { Text("完成") } },
    )
}

@Composable
private fun Devices(model: MainViewModel) {
    var input by remember { mutableStateOf("") }
    var paste by rememberSaveable { mutableStateOf(false) }
    var remove by remember { mutableStateOf<Host?>(null) }
    val scanner = rememberLauncherForActivityResult(ScanContract()) { result ->
        result.contents?.let(model::connect)
    }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Button(
            onClick = {
                scanner.launch(ScanOptions().setDesiredBarcodeFormats(ScanOptions.QR_CODE).setPrompt("扫描电脑上的 Sonar Connect 二维码"))
            },
            enabled = !model.pairing,
        ) { Text("扫码连接") }
        OutlinedButton(onClick = { paste = true }, enabled = !model.pairing) { Text("粘贴链接") }
    }
    if (model.pairing) LinearProgressIndicator(Modifier.fillMaxWidth().padding(top = 12.dp))
    if (model.hosts.isEmpty()) StatusMessage("还没有已连接设备", "在电脑端开启 Sonar Connect 并生成邀请。")
    LazyColumn(Modifier.padding(top = 10.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        items(model.hosts, key = Host::id) { host ->
            ElevatedCard(onClick = { model.openHost(host) }) {
                ListItem(
                    headlineContent = { Text(host.name) },
                    leadingContent = { Symbol("▱") },
                    trailingContent = { TextButton(onClick = { remove = host }) { Text("移除") } },
                )
            }
        }
    }
    if (paste) AlertDialog(
        onDismissRequest = { paste = false; input = "" },
        title = { Text("连接电脑") },
        text = { OutlinedTextField(input, { input = it }, label = { Text("Sonar Connect 邀请链接") }) },
        confirmButton = {
            TextButton(onClick = {
                val url = input
                paste = false
                input = ""
                model.connect(url)
            }, enabled = input.isNotBlank()) { Text("连接") }
        },
        dismissButton = { TextButton(onClick = { paste = false; input = "" }) { Text("取消") } },
    )
    remove?.let { host ->
        Confirm("移除设备", "再次访问「${host.name}」需要新的邀请。", "移除", { remove = null }) {
            remove = null
            model.forget(host)
        }
    }
}

@Composable
private fun Connect(model: MainViewModel, state: ShareState) {
    val context = LocalContext.current
    var advanced by rememberSaveable { mutableStateOf(false) }
    var revoke by remember { mutableStateOf<Peer?>(null) }
    var reset by remember { mutableStateOf(false) }
    val notifications = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) model.startSharing() else model.error = "共享需要可见的状态通知"
    }
    var now by remember(state.expiresAt) { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(state.expiresAt) {
        while (state.expiresAt > now) {
            delay(1000)
            now = System.currentTimeMillis()
        }
    }
    LaunchedEffect(state.url, state.state) { model.refreshDevices() }

    Column(Modifier.verticalScroll(rememberScrollState()).padding(bottom = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        ElevatedCard {
            Column(Modifier.fillMaxWidth().padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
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
                Text("已共享 ${model.folders.count { it.first.shared && it.second }} 个本地目录")
                if (state.error.isNotEmpty()) Text(state.error, color = MaterialTheme.colorScheme.error)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (state.running) OutlinedButton(onClick = model::stopSharing) { Text("停止共享") }
                    else Button(onClick = {
                        if (SharingService.canNotify(context)) model.startSharing()
                        else notifications.launch(Manifest.permission.POST_NOTIFICATIONS)
                    }) { Text("开启共享") }
                    TextButton(onClick = { advanced = true }, enabled = !state.running) { Text("高级设置") }
                }
            }
        }
        if (state.state == "online") {
            val valid = state.url.isNotEmpty() && state.expiresAt > now
            Text("电脑邀请", style = MaterialTheme.typography.titleMedium)
            if (valid) {
                val code = remember(state.url) { runCatching { qrCode(state.url) }.getOrNull() }
                code?.let {
                    Image(
                        it.asImageBitmap(), "Sonar Connect 配对二维码",
                        Modifier.size(196.dp).background(Color.White).align(Alignment.CenterHorizontally),
                    )
                }
                val seconds = (state.expiresAt - now).coerceAtLeast(0) / 1000
                Text("剩余 %d:%02d · 在电脑的「添加远程主机」中粘贴链接".format(seconds / 60, seconds % 60))
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(onClick = { model.createInvite() }) { Text(if (valid) "重新生成邀请" else "生成邀请") }
                if (valid) OutlinedButton(onClick = {
                    val clip = ClipData.newPlainText("Sonar Connect", state.url)
                    clip.description.extras = PersistableBundle().apply {
                        putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true)
                    }
                    context.getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
                }) { Text("复制链接") }
            }
        }
        if (state.needsReset) OutlinedButton(onClick = { reset = true }) { Text("重置共享房间") }
        Text("已配对电脑", style = MaterialTheme.typography.titleMedium)
        if (model.peers.isEmpty()) Text("暂无已配对电脑。", color = MaterialTheme.colorScheme.onSurfaceVariant)
        model.peers.forEach { peer ->
            ListItem(
                headlineContent = { Text(peer.name.ifEmpty { "电脑" }) },
                supportingContent = { Text(peer.id.take(12)) },
                trailingContent = { TextButton(onClick = { revoke = peer }) { Text("撤销") } },
            )
        }
    }

    if (advanced) {
        var relay by remember { mutableStateOf(model.relay) }
        var secret by remember { mutableStateOf(model.secret) }
        AlertDialog(
            onDismissRequest = { advanced = false },
            title = { Text("中转设置") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(relay, { relay = it }, label = { Text("自建 HTTPS 地址") }, placeholder = { Text("留空使用官方中转") })
                    OutlinedTextField(secret, { secret = it }, label = { Text("部署密码") }, visualTransformation = PasswordVisualTransformation())
                }
            },
            confirmButton = { TextButton(onClick = { model.config(relay, secret); advanced = false }) { Text("保存") } },
            dismissButton = { TextButton(onClick = { advanced = false }) { Text("取消") } },
        )
    }
    revoke?.let { peer ->
        Confirm("撤销共享访问", "「${peer.name}」将无法继续访问手机。", "撤销", { revoke = null }) {
            revoke = null
            model.revoke(peer)
        }
    }
    if (reset) Confirm("重置共享房间", "已配对电脑需要重新配对。", "重置", { reset = false }) {
        reset = false
        model.resetShareRoom()
    }
}

private fun qrCode(url: String): Bitmap {
    val size = 512
    val matrix = QRCodeWriter().encode(url, BarcodeFormat.QR_CODE, size, size)
    val pixels = IntArray(size * size) { if (matrix[it % size, it / size]) android.graphics.Color.BLACK else android.graphics.Color.WHITE }
    return Bitmap.createBitmap(pixels, size, size, Bitmap.Config.ARGB_8888)
}

@Composable
private fun Confirm(title: String, body: String, action: String, onCancel: () -> Unit, confirm: () -> Unit) {
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text(title) },
        text = { Text(body) },
        confirmButton = { TextButton(onClick = confirm) { Text(action, color = MaterialTheme.colorScheme.error) } },
        dismissButton = { TextButton(onClick = onCancel) { Text("取消") } },
    )
}

@Composable
private fun More(entry: Entry, click: () -> Unit) {
    IconButton(onClick = click, modifier = Modifier.semantics { contentDescription = "${entry.name}的操作" }) {
        Symbol("⋯")
    }
}

@Composable
private fun StatusMessage(title: String, text: String) {
    Column(Modifier.fillMaxWidth().padding(vertical = 24.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(title, style = MaterialTheme.typography.titleMedium)
        if (text.isNotEmpty()) Text(text, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun Symbol(text: String) = Text(text, style = MaterialTheme.typography.titleLarge)

@Composable
private fun EntryIcon(directory: Boolean, iconSize: Int = 22) {
    val color = MaterialTheme.colorScheme.primary
    Canvas(Modifier.size(iconSize.dp)) {
        val u = size.width / 24f
        val outline = Path().apply {
            if (directory) {
                moveTo(2 * u, 6 * u); lineTo(10 * u, 6 * u); lineTo(13 * u, 9 * u)
                lineTo(22 * u, 9 * u); lineTo(22 * u, 19 * u); lineTo(2 * u, 19 * u); close()
            } else {
                moveTo(5 * u, 2 * u); lineTo(14 * u, 2 * u); lineTo(19 * u, 7 * u)
                lineTo(19 * u, 22 * u); lineTo(5 * u, 22 * u); close()
                moveTo(14 * u, 2 * u); lineTo(14 * u, 7 * u); lineTo(19 * u, 7 * u)
            }
        }
        drawPath(outline, color, style = Stroke(width = 1.5f * u))
    }
}

private fun sizeLabel(bytes: Long): String = when {
    bytes >= (1L shl 30) -> "%.1f GB".format(bytes / (1L shl 30).toDouble())
    bytes >= (1L shl 20) -> "%.1f MB".format(bytes / (1L shl 20).toDouble())
    bytes >= (1L shl 10) -> "%.1f KB".format(bytes / (1L shl 10).toDouble())
    else -> "$bytes B"
}
