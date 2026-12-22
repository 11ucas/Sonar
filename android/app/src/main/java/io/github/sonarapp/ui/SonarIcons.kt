package io.github.sonarapp.ui

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.unit.dp

private fun strokeIcon(name: String, vararg paths: String, strokeWidth: Float = 1.6f): ImageVector {
    val builder = ImageVector.Builder(
        name = name,
        defaultWidth = 24.dp,
        defaultHeight = 24.dp,
        viewportWidth = 24f,
        viewportHeight = 24f,
    )
    for (pathData in paths) {
        builder.addPath(
            pathData = PathParser().parsePathString(pathData).toNodes(),
            stroke = SolidColor(Color.Black),
            strokeLineWidth = strokeWidth,
            strokeLineCap = StrokeCap.Round,
            strokeLineJoin = StrokeJoin.Round,
        )
    }
    return builder.build()
}

/** Lightweight stroke icon set matching Sonar's 1.5–1.6px monochrome line style. */
internal object SonarIcons {
    val QrCodeScanner = strokeIcon(
        "QrCodeScanner",
        "M3 7V5a2 2 0 0 1 2-2h2",
        "M17 3h2a2 2 0 0 1 2 2v2",
        "M21 17v2a2 2 0 0 1-2 2h-2",
        "M7 21H5a2 2 0 0 1-2-2v-2",
        "M7 7h10v10H7z",
        "M9.5 9.5h1.5v1.5H9.5z",
        "M13 9.5h1.5v1.5H13z",
        "M9.5 13h1.5v1.5H9.5z",
        "M13 13h1.5v1.5H13z",
    )
    val Folder = strokeIcon(
        "Folder",
        "M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z",
    )
    val FolderOpen = strokeIcon(
        "FolderOpen",
        "M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v2H3V7z",
        "M3 11h18l-2 7.5a2 2 0 0 1-2 1.5H6.8a2 2 0 0 1-1.95-1.55L3 11z",
    )
    val Devices = strokeIcon(
        "Devices",
        "M2 6h13v9H2z",
        "M1 18h13",
        "M16 6h5v15h-5z",
        "M18 18.5h1",
    )
    val Computer = strokeIcon(
        "Computer",
        "M3 4h18v12H3z",
        "M8 20h8",
        "M12 16v4",
    )
    val DesktopWindows = strokeIcon(
        "DesktopWindows",
        "M3 4h18v12H3z",
        "M12 4v12",
        "M3 10h18",
        "M8 20h8",
        "M12 16v4",
    )
    val Laptop = strokeIcon(
        "Laptop",
        "M4 5h16v10H4z",
        "M2 19h20",
    )
    val PhoneAndroid = strokeIcon(
        "PhoneAndroid",
        "M7 2h10v20H7z",
        "M11 18h2",
    )
    val ChevronRight = strokeIcon("ChevronRight", "M9 6l6 6-6 6")
    val Add = strokeIcon("Add", "M12 5v14", "M5 12h14")
    val MoreVert = strokeIcon("MoreVert", "M12 6v.1", "M12 12v.1", "M12 18v.1", strokeWidth = 2.4f)
    val Close = strokeIcon("Close", "M6 6l12 12", "M18 6L6 18")
    val Check = strokeIcon("Check", "M5 12l4.5 4.5L19 7")
    val Lock = strokeIcon("Lock", "M6 11h12v9H6z", "M8 11V8a4 4 0 0 1 8 0v3")
    val Refresh = strokeIcon(
        "Refresh",
        "M20 6v5h-5",
        "M4 18v-5h5",
        "M19.5 11a8 8 0 0 0-14-3",
        "M4.5 13a8 8 0 0 0 14 3",
    )
    val Settings = strokeIcon(
        "Settings",
        "M4 6h16",
        "M4 12h16",
        "M4 18h16",
        "M9 4v4",
        "M15 10v4",
        "M8 16v4",
    )
    val ErrorOutline = strokeIcon(
        "ErrorOutline",
        "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z",
        "M12 8v5",
        "M12 16v.5",
    )
    val CameraAlt = strokeIcon(
        "CameraAlt",
        "M4 8h3l2-3h6l2 3h3a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V9a1 1 0 0 1 1-1z",
        "M12 10a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7z",
    )
    val FlashOn = strokeIcon("FlashOn", "M13 2L5 13h6l-1 9 8-11h-6l1-9z")
    val FlashOff = strokeIcon("FlashOff", "M13 2L5 13h6l-1 9 8-11h-6l1-9z", "M3 3l18 18")
    val Image = strokeIcon(
        "Image",
        "M3 4h18v16H3z",
        "M4 17l5-5 4 4 3-3 4 4",
        "M8.5 8.5a1 1 0 1 0 0 2 1 1 0 0 0 0-2z",
    )
    val ContentCopy = strokeIcon(
        "ContentCopy",
        "M8 8h11v12H8z",
        "M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3",
    )
    val Download = strokeIcon(
        "Download",
        "M12 4v11",
        "M7.5 10.5L12 15l4.5-4.5",
        "M5 19h14",
    )
}
