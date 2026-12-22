package io.github.sonarapp

import android.Manifest
import android.app.Activity
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.semantics.hideFromAccessibility
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.sonarapp.ui.ConnectScreen
import io.github.sonarapp.ui.FoldersScreen
import io.github.sonarapp.ui.PairingSheet
import io.github.sonarapp.ui.QrScannerScreen
import io.github.sonarapp.ui.SettingsScreen
import io.github.sonarapp.ui.SonarIcons
import io.github.sonarapp.ui.SonarTheme
import io.github.sonarapp.ui.decodeQrFromImage
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    private val model by viewModels<MainViewModel>()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            SonarTheme(themeMode = model.themeMode) {
                SonarApp(model)
            }
        }
    }

    override fun onResume() {
        super.onResume()
        model.reload()
        model.onAppResumed()
    }
}

private data class TabItem(
    val label: String,
    val icon: ImageVector,
    val selectedIcon: ImageVector,
)

private val tabs = listOf(
    TabItem("连接", SonarIcons.QrCodeScanner, SonarIcons.QrCodeScanner),
    TabItem("目录", SonarIcons.Folder, SonarIcons.Folder),
    TabItem("设置", SonarIcons.Settings, SonarIcons.Settings),
)

@Composable
private fun SonarApp(model: MainViewModel) {
    val context = LocalContext.current
    val activity = context as? Activity
    val lifecycleOwner = LocalLifecycleOwner.current
    val scope = rememberCoroutineScope()
    val share by model.app.shareStatus.collectAsStateWithLifecycle()
    val updateState by model.updateState.collectAsStateWithLifecycle()
    val showUpdateBadge = updateState.showReminder
    val snackbarHostState = remember { SnackbarHostState() }
    var tabIndex by rememberSaveable { mutableIntStateOf(0) }
    var scannerOpen by rememberSaveable { mutableStateOf(false) }

    // Camera permission state follows the app lifecycle so returning from
    // system settings immediately updates the scanner.
    var cameraGranted by remember {
        mutableStateOf(ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED)
    }
    var cameraAsked by rememberSaveable { mutableStateOf(false) }
    DisposableEffect(lifecycleOwner) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                cameraGranted = ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }
    val cameraLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        cameraAsked = true
        cameraGranted = granted
    }
    val permanentlyDenied = !cameraGranted && cameraAsked &&
        (activity == null || !activity.shouldShowRequestPermissionRationale(Manifest.permission.CAMERA))

    var pendingNotificationAction by remember { mutableStateOf<Pair<() -> Unit, () -> Unit>?>(null) }
    val notificationLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        val pending = pendingNotificationAction
        pendingNotificationAction = null
        if (granted) pending?.first?.invoke() else pending?.second?.invoke()
    }
    val requestNotificationThen: (() -> Unit, () -> Unit) -> Unit = { action, onDenied ->
        if (SharingService.canNotify(context)) {
            action()
        } else {
            pendingNotificationAction = action to onDenied
            notificationLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }

    val folderPicker = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        if (result.resultCode == Activity.RESULT_OK) {
            result.data?.data?.let { uri ->
                model.addFolder(uri, result.data?.flags ?: 0, selectForPairing = model.pendingPairing != null)
            }
        }
    }
    val pickFolder: () -> Unit = {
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

    val imagePicker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri: Uri? ->
        if (uri != null) {
            scope.launch {
                val raw = decodeQrFromImage(context, uri)
                if (raw == null) {
                    model.showMessage("图片中没有找到二维码")
                } else {
                    model.handleScannedQr(raw) { scannerOpen = false }
                }
            }
        }
    }
    val pickImage: () -> Unit = {
        imagePicker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
    }

    LaunchedEffect(model.message) {
        val message = model.message ?: return@LaunchedEffect
        snackbarHostState.showSnackbar(message)
        model.consumeMessage()
    }

    val darkTheme = when (model.themeMode) {
        SonarApplication.THEME_DARK -> true
        SonarApplication.THEME_LIGHT -> false
        else -> isSystemInDarkTheme()
    }
    val view = LocalView.current
    SideEffect {
        if (view.isInEditMode) return@SideEffect
        val window = activity?.window ?: return@SideEffect
        val controller = WindowCompat.getInsetsController(window, view)
        val lightBars = !darkTheme && !scannerOpen
        controller.isAppearanceLightStatusBars = lightBars
        controller.isAppearanceLightNavigationBars = lightBars
    }

    BackHandler(enabled = scannerOpen) {
        scannerOpen = false
    }

    Box(Modifier.fillMaxSize()) {
        Scaffold(
            modifier = if (scannerOpen) {
                Modifier.semantics { hideFromAccessibility() }
            } else {
                Modifier
            },
            containerColor = MaterialTheme.colorScheme.background,
            snackbarHost = { SnackbarHost(snackbarHostState) },
            bottomBar = {
                Column {
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    NavigationBar(
                        containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                        tonalElevation = 0.dp,
                    ) {
                        tabs.forEachIndexed { index, tab ->
                            val selected = tabIndex == index
                            NavigationBarItem(
                                selected = selected,
                                onClick = { tabIndex = index },
                                icon = {
                                    BadgedBox(
                                        badge = {
                                            if (index == 2 && showUpdateBadge) Badge()
                                        },
                                    ) {
                                        Icon(
                                            if (selected) tab.selectedIcon else tab.icon,
                                            contentDescription = null,
                                        )
                                    }
                                },
                                label = { Text(tab.label) },
                                colors = NavigationBarItemDefaults.colors(
                                    selectedIconColor = MaterialTheme.colorScheme.onSurface,
                                    selectedTextColor = MaterialTheme.colorScheme.onSurface,
                                    indicatorColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                                    unselectedIconColor = MaterialTheme.colorScheme.onSurfaceVariant,
                                    unselectedTextColor = MaterialTheme.colorScheme.onSurfaceVariant,
                                ),
                            )
                        }
                    }
                }
            },
        ) { innerPadding ->
            Box(Modifier.fillMaxSize().padding(innerPadding)) {
                when (tabIndex) {
                    0 -> ConnectScreen(
                        model = model,
                        share = share,
                        onScan = {
                            model.clearScanNotice()
                            scannerOpen = true
                        },
                        onOpenFolders = { tabIndex = 1 },
                        onStartInviteSharing = {
                            requestNotificationThen(
                                { model.startSharing() },
                                { model.showMessage("需要通知权限才能保持共享") },
                            )
                        },
                    )
                    1 -> FoldersScreen(model = model, onPickFolder = pickFolder)
                    else -> SettingsScreen(model = model)
                }
            }
        }

        if (scannerOpen) {
            QrScannerScreen(
                hasPermission = cameraGranted,
                permanentlyDenied = permanentlyDenied,
                onRequestPermission = {
                    cameraAsked = true
                    cameraLauncher.launch(Manifest.permission.CAMERA)
                },
                onOpenSettings = {
                    val intent = Intent(android.provider.Settings.ACTION_APPLICATION_DETAILS_SETTINGS)
                        .setData(Uri.fromParts("package", context.packageName, null))
                        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                    runCatching { context.startActivity(intent) }
                },
                scanBusy = model.scanBusy,
                notice = model.scanNotice,
                onClearNotice = { model.clearScanNotice() },
                onDetected = { raw ->
                    model.handleScannedQr(raw) { scannerOpen = false }
                },
                onClose = { scannerOpen = false },
                onPickImage = pickImage,
            )
        }
    }

    model.pendingPairing?.let { pending ->
        PairingSheet(
            pending = pending,
            model = model,
            onDismiss = { model.cancelPendingPairing() },
            onCompleted = { model.dismissPairing() },
            onRescan = {
                model.cancelPendingPairing()
                model.clearScanNotice()
                scannerOpen = true
            },
            onConfirm = {
                requestNotificationThen(
                    { model.confirmPairing() },
                    { model.notifyPairingPermissionDenied() },
                )
            },
            onPickFolder = pickFolder,
        )
    }
}
