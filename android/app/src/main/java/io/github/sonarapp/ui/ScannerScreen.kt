package io.github.sonarapp.ui

import android.content.Context
import android.net.Uri
import androidx.camera.core.Camera
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.google.mlkit.vision.barcode.BarcodeScannerOptions
import com.google.mlkit.vision.barcode.BarcodeScanning
import com.google.mlkit.vision.barcode.common.Barcode
import com.google.mlkit.vision.common.InputImage
import io.github.sonarapp.ScanNotice
import kotlinx.coroutines.delay
import kotlinx.coroutines.suspendCancellableCoroutine
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicLong
import kotlin.coroutines.resume

@Composable
internal fun QrScannerScreen(
    hasPermission: Boolean,
    permanentlyDenied: Boolean,
    onRequestPermission: () -> Unit,
    onOpenSettings: () -> Unit,
    scanBusy: Boolean,
    notice: ScanNotice?,
    onClearNotice: () -> Unit,
    onDetected: (String) -> Unit,
    onClose: () -> Unit,
    onPickImage: () -> Unit,
) {
    LaunchedEffect(notice) {
        if (notice?.transient == true) {
            delay(1800)
            onClearNotice()
        }
    }
    Box(
        Modifier
            .fillMaxSize()
            .background(Color(0xFF08090A))
            // Consume touches over the whole screen so the occluded main UI
            // cannot receive taps through empty areas of the scanner.
            .pointerInput(Unit) {
                awaitPointerEventScope {
                    while (true) {
                        awaitPointerEvent()
                    }
                }
            },
    ) {
        if (!hasPermission) {
            CameraPermissionContent(
                permanentlyDenied = permanentlyDenied,
                onRequestPermission = onRequestPermission,
                onOpenSettings = onOpenSettings,
                onPickImage = onPickImage,
                onClose = onClose,
            )
        } else {
            var torchOn by remember { mutableStateOf(false) }
            var cameraError by remember { mutableStateOf("") }
            val haptic = LocalHapticFeedback.current
            CameraPreview(
                scanEnabled = !scanBusy && notice == null,
                torchOn = torchOn,
                onDetected = { raw ->
                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                    onDetected(raw)
                },
                onError = { cameraError = it },
                modifier = Modifier.fillMaxSize(),
            )
            ScannerOverlay(
                torchOn = torchOn,
                onToggleTorch = { torchOn = !torchOn },
                onClose = onClose,
                onPickImage = onPickImage,
                scanBusy = scanBusy,
                notice = notice,
                onClearNotice = onClearNotice,
                cameraError = cameraError,
            )
        }
    }
}

@Composable
private fun CameraPreview(
    scanEnabled: Boolean,
    torchOn: Boolean,
    onDetected: (String) -> Unit,
    onError: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val enabledState = rememberUpdatedState(scanEnabled)
    val detectedState = rememberUpdatedState(onDetected)
    val errorState = rememberUpdatedState(onError)
    val previewView = remember {
        PreviewView(context).apply {
            implementationMode = PreviewView.ImplementationMode.COMPATIBLE
            scaleType = PreviewView.ScaleType.FILL_CENTER
        }
    }
    var camera by remember { mutableStateOf<Camera?>(null) }

    AndroidView(factory = { previewView }, modifier = modifier)

    DisposableEffect(lifecycleOwner) {
        val mainExecutor = androidx.core.content.ContextCompat.getMainExecutor(context)
        val analysisExecutor = Executors.newSingleThreadExecutor()
        val scanner = BarcodeScanning.getClient(
            BarcodeScannerOptions.Builder()
                .setBarcodeFormats(Barcode.FORMAT_QR_CODE)
                .build(),
        )
        val lastDetection = AtomicLong(0L)
        var provider: ProcessCameraProvider? = null
        var disposed = false
        val future = ProcessCameraProvider.getInstance(context)
        future.addListener({
            if (disposed) return@addListener
            try {
                val cameraProvider = future.get()
                provider = cameraProvider
                val preview = Preview.Builder().build().also {
                    it.setSurfaceProvider(previewView.surfaceProvider)
                }
                val analysis = ImageAnalysis.Builder()
                    .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                    .build()
                analysis.setAnalyzer(analysisExecutor) { imageProxy ->
                    val mediaImage = imageProxy.image
                    if (mediaImage == null || !enabledState.value) {
                        imageProxy.close()
                        return@setAnalyzer
                    }
                    val input = InputImage.fromMediaImage(mediaImage, imageProxy.imageInfo.rotationDegrees)
                    scanner.process(input)
                        .addOnSuccessListener { barcodes ->
                            if (!enabledState.value) return@addOnSuccessListener
                            val raw = barcodes.firstNotNullOfOrNull { it.rawValue } ?: return@addOnSuccessListener
                            val now = System.currentTimeMillis()
                            val previous = lastDetection.get()
                            if (now - previous > 1200 && lastDetection.compareAndSet(previous, now)) {
                                detectedState.value(raw)
                            }
                        }
                        .addOnCompleteListener { imageProxy.close() }
                }
                cameraProvider.unbindAll()
                val selector = if (cameraProvider.hasCamera(CameraSelector.DEFAULT_BACK_CAMERA)) {
                    CameraSelector.DEFAULT_BACK_CAMERA
                } else if (cameraProvider.hasCamera(CameraSelector.DEFAULT_FRONT_CAMERA)) {
                    CameraSelector.DEFAULT_FRONT_CAMERA
                } else {
                    throw IllegalStateException("未找到可用相机")
                }
                camera = cameraProvider.bindToLifecycle(lifecycleOwner, selector, preview, analysis)
            } catch (ex: Exception) {
                errorState.value(ex.message ?: "无法打开相机")
            }
        }, mainExecutor)
        onDispose {
            disposed = true
            camera = null
            provider?.unbindAll()
            scanner.close()
            analysisExecutor.shutdown()
        }
    }

    LaunchedEffect(camera, torchOn) {
        runCatching { camera?.cameraControl?.enableTorch(torchOn) }
    }
}

@Composable
private fun ScannerOverlay(
    torchOn: Boolean,
    onToggleTorch: () -> Unit,
    onClose: () -> Unit,
    onPickImage: () -> Unit,
    scanBusy: Boolean,
    notice: ScanNotice?,
    onClearNotice: () -> Unit,
    cameraError: String,
) {
    val density = LocalDensity.current
    val holePx = with(density) { 260.dp.toPx() }
    val offsetPx = with(density) { 34.dp.toPx() }
    val progress by rememberInfiniteTransition(label = "scan-line").animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(2000, easing = LinearEasing), RepeatMode.Reverse),
        label = "scan-progress",
    )
    Box(Modifier.fillMaxSize()) {
        Canvas(Modifier.fillMaxSize()) {
            val hole = holePx
            val left = (size.width - hole) / 2f
            val top = size.height / 2f - offsetPx - hole / 2f
            val path = Path().apply {
                fillType = PathFillType.EvenOdd
                addRect(Rect(0f, 0f, size.width, size.height))
                addRoundRect(RoundRect(Rect(left, top, left + hole, top + hole), CornerRadius(24.dp.toPx())))
            }
            drawPath(path, Color.Black.copy(alpha = 0.58f))
        }

        Box(Modifier.fillMaxSize()) {
            Row(
                Modifier.align(Alignment.TopStart).fillMaxWidth().statusBarsPadding().padding(horizontal = 16.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                ScannerRoundButton(onClick = onClose, contentDescription = "关闭扫码") {
                    Icon(SonarIcons.Close, contentDescription = null, tint = Color.White)
                }
                Spacer(Modifier.weight(1f))
                ScannerRoundButton(onClick = onToggleTorch, contentDescription = if (torchOn) "关闭手电筒" else "打开手电筒") {
                    Icon(
                        if (torchOn) SonarIcons.FlashOn else SonarIcons.FlashOff,
                        contentDescription = null,
                        tint = if (torchOn) Color(0xFFFFD166) else Color.White,
                    )
                }
            }
            Box(
                Modifier.align(Alignment.Center).offset(y = (-34).dp).size(260.dp),
                contentAlignment = Alignment.Center,
            ) {
                ViewfinderFrame(progress = progress)
                if (scanBusy) {
                    CircularProgressIndicator(color = Color.White, strokeWidth = 2.dp, modifier = Modifier.size(28.dp))
                }
            }
            Column(
                Modifier.align(Alignment.BottomCenter).fillMaxWidth().navigationBarsPadding().padding(horizontal = 24.dp, vertical = 22.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                notice?.let {
                    ScannerNoticeCard(notice = it, onDismiss = onClearNotice)
                }
                if (cameraError.isNotEmpty()) {
                    Text(
                        cameraError,
                        color = Color(0xFFFFB4BC),
                        fontSize = 13.sp,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth().padding(bottom = 6.dp),
                    )
                }
                Text("扫描电脑上的二维码", color = Color.White, fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
                Text(
                    "在电脑「添加设备」中选择「用手机扫码」",
                    color = Color.White.copy(alpha = 0.68f),
                    fontSize = 13.sp,
                    textAlign = TextAlign.Center,
                )
                Spacer(Modifier.height(6.dp))
                Surface(
                    onClick = onPickImage,
                    shape = CircleShape,
                    color = Color.White.copy(alpha = 0.14f),
                    contentColor = Color.White,
                    border = BorderStroke(1.dp, Color.White.copy(alpha = 0.24f)),
                ) {
                    Row(
                        Modifier.padding(horizontal = 20.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Icon(SonarIcons.Image, contentDescription = null, modifier = Modifier.size(18.dp))
                        Text("从相册选择", fontSize = 14.sp, fontWeight = FontWeight.Medium)
                    }
                }
            }
        }
    }
}

@Composable
private fun ScannerNoticeCard(notice: ScanNotice, onDismiss: () -> Unit) {
    Surface(
        shape = RoundedCornerShape(16.dp),
        color = Color(0xFF1A1B1E),
        border = BorderStroke(1.dp, Color(0xFF3B3E46)),
        modifier = Modifier.fillMaxWidth().padding(bottom = 6.dp),
    ) {
        Column(Modifier.padding(horizontal = 14.dp, vertical = 10.dp)) {
            Text(notice.message, color = Color(0xFFECEEF1), fontSize = 13.sp, lineHeight = 18.sp)
            if (!notice.transient) {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                    TextButton(onClick = onDismiss) {
                        Text("知道了", color = Color(0xFFECEEF1))
                    }
                }
            }
        }
    }
}

@Composable
private fun ViewfinderFrame(progress: Float) {
    Canvas(Modifier.fillMaxSize()) {
        val length = 26.dp.toPx()
        val stroke = 3.5.dp.toPx()
        val color = Color.White
        // Four rounded corner brackets drawn as short arcs from each corner.
        val cornerRadius = 24.dp.toPx()
        val w = size.width
        val h = size.height
        val path = Path()
        path.moveTo(cornerRadius, 0f)
        path.lineTo(length, 0f)
        path.moveTo(cornerRadius, 0f)
        path.quadraticTo(0f, 0f, 0f, cornerRadius)
        path.lineTo(0f, length)
        path.moveTo(w - cornerRadius, 0f)
        path.lineTo(w - length, 0f)
        path.moveTo(w - cornerRadius, 0f)
        path.quadraticTo(w, 0f, w, cornerRadius)
        path.lineTo(w, length)
        path.moveTo(cornerRadius, h)
        path.lineTo(length, h)
        path.moveTo(cornerRadius, h)
        path.quadraticTo(0f, h, 0f, h - cornerRadius)
        path.lineTo(0f, h - length)
        path.moveTo(w - cornerRadius, h)
        path.lineTo(w - length, h)
        path.moveTo(w - cornerRadius, h)
        path.quadraticTo(w, h, w, h - cornerRadius)
        path.lineTo(w, h - length)
        drawPath(path, color, style = Stroke(width = stroke, cap = StrokeCap.Round))
        val padding = 18.dp.toPx()
        val y = padding + (h - padding * 2) * progress
        drawLine(
            color = color.copy(alpha = 0.85f),
            start = Offset(padding, y),
            end = Offset(w - padding, y),
            strokeWidth = 1.5.dp.toPx(),
            cap = StrokeCap.Round,
        )
    }
}

@Composable
private fun ScannerRoundButton(
    onClick: () -> Unit,
    contentDescription: String,
    content: @Composable () -> Unit,
) {
    Surface(
        onClick = onClick,
        shape = CircleShape,
        color = Color.Black.copy(alpha = 0.42f),
        contentColor = Color.White,
        border = BorderStroke(1.dp, Color.White.copy(alpha = 0.16f)),
    ) {
        Box(Modifier.size(44.dp), contentAlignment = Alignment.Center) {
            Box(Modifier.size(24.dp), contentAlignment = Alignment.Center) { content() }
        }
    }
}

@Composable
private fun CameraPermissionContent(
    permanentlyDenied: Boolean,
    onRequestPermission: () -> Unit,
    onOpenSettings: () -> Unit,
    onPickImage: () -> Unit,
    onClose: () -> Unit,
) {
    Box(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth().statusBarsPadding().padding(16.dp)) {
            ScannerRoundButton(onClick = onClose, contentDescription = "关闭扫码") {
                Icon(SonarIcons.Close, contentDescription = null, tint = Color.White)
            }
        }
        Column(
            Modifier.fillMaxSize().padding(horizontal = 32.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            Box(
                Modifier.size(72.dp).background(Color(0xFF1A1B1E), RoundedCornerShape(24.dp)),
                contentAlignment = Alignment.Center,
            ) {
                Icon(SonarIcons.CameraAlt, contentDescription = null, tint = Color(0xFFECEEF1), modifier = Modifier.size(30.dp))
            }
            Spacer(Modifier.height(20.dp))
            Text("需要相机权限", color = Color(0xFFECEEF1), fontSize = 20.sp, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.height(8.dp))
            Text(
                "只用于扫描电脑上的配对二维码，不会上传或保存照片。",
                color = Color(0xFF9A9EA8),
                fontSize = 14.sp,
                lineHeight = 20.sp,
                textAlign = TextAlign.Center,
            )
            Spacer(Modifier.height(24.dp))
            Surface(
                onClick = if (permanentlyDenied) onOpenSettings else onRequestPermission,
                shape = CircleShape,
                color = Color(0xFFECEEF1),
                contentColor = Color(0xFF0D0E10),
                modifier = Modifier.fillMaxWidth().height(54.dp),
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Text(
                        if (permanentlyDenied) "去系统设置开启" else "允许使用相机",
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }
            Spacer(Modifier.height(10.dp))
            Surface(
                onClick = onPickImage,
                shape = CircleShape,
                color = Color.Transparent,
                contentColor = Color(0xFFECEEF1),
                border = BorderStroke(1.dp, Color(0xFF3B3E46)),
                modifier = Modifier.fillMaxWidth().height(52.dp),
            ) {
                Row(
                    Modifier.fillMaxSize(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.Center,
                ) {
                    Icon(SonarIcons.Image, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text("从相册选择", fontSize = 15.sp, fontWeight = FontWeight.Medium)
                }
            }
        }
    }
}

internal suspend fun decodeQrFromImage(context: Context, uri: Uri): String? = suspendCancellableCoroutine { continuation ->
    val scanner = BarcodeScanning.getClient(
        BarcodeScannerOptions.Builder().setBarcodeFormats(Barcode.FORMAT_QR_CODE).build(),
    )
    try {
        val input = InputImage.fromFilePath(context, uri)
        scanner.process(input)
            .addOnSuccessListener { barcodes ->
                if (continuation.isActive) {
                    continuation.resume(barcodes.firstNotNullOfOrNull { it.rawValue })
                }
            }
            .addOnFailureListener {
                if (continuation.isActive) continuation.resume(null)
            }
            .addOnCompleteListener {
                scanner.close()
            }
    } catch (ex: Exception) {
        scanner.close()
        if (continuation.isActive) continuation.resume(null)
    }
}
