package io.github.sonarapp.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Immutable
data class SonarColors(
    val canvas: Color,
    val elevated: Color,
    val hover: Color,
    val active: Color,
    val input: Color,
    val borderSubtle: Color,
    val borderDefault: Color,
    val borderStrong: Color,
    val textMuted: Color,
    val success: Color,
    val warning: Color,
    val info: Color,
    val danger: Color,
    val onDanger: Color = Color(0xFF0D0E10),
)

private val DarkSonar = SonarColors(
    canvas = Color(0xFF0D0E10),
    elevated = Color(0xFF1A1B1E),
    hover = Color(0xFF1F2125),
    active = Color(0xFF26282D),
    input = Color(0xFF121316),
    borderSubtle = Color(0xFF1F2125),
    borderDefault = Color(0xFF2A2C32),
    borderStrong = Color(0xFF3B3E46),
    textMuted = Color(0xFF666A73),
    success = Color(0xFF3FB978),
    warning = Color(0xFFD4A72C),
    info = Color(0xFF4C7BF0),
    danger = Color(0xFFE04F5F),
)

private val LightSonar = SonarColors(
    canvas = Color(0xFFFFFFFF),
    elevated = Color(0xFFF6F7F8),
    hover = Color(0xFFF0F1F3),
    active = Color(0xFFE6E8EC),
    input = Color(0xFFF3F4F6),
    borderSubtle = Color(0xFFEBECEF),
    borderDefault = Color(0xFFDCDFE4),
    borderStrong = Color(0xFFC2C6CE),
    textMuted = Color(0xFF8C919C),
    success = Color(0xFF2A9D68),
    warning = Color(0xFFB58412),
    info = Color(0xFF335FD6),
    danger = Color(0xFFD43C4C),
)

private val DarkScheme: ColorScheme = darkColorScheme(
    primary = Color(0xFFECEEF1),
    onPrimary = Color(0xFF0D0E10),
    primaryContainer = Color(0xFF26282D),
    onPrimaryContainer = Color(0xFFECEEF1),
    secondary = Color(0xFF9A9EA8),
    onSecondary = Color(0xFF0D0E10),
    secondaryContainer = Color(0xFF26282D),
    onSecondaryContainer = Color(0xFFECEEF1),
    tertiary = Color(0xFF9A9EA8),
    onTertiary = Color(0xFF0D0E10),
    tertiaryContainer = Color(0xFF26282D),
    onTertiaryContainer = Color(0xFFECEEF1),
    background = Color(0xFF0D0E10),
    onBackground = Color(0xFFECEEF1),
    surface = Color(0xFF0D0E10),
    onSurface = Color(0xFFECEEF1),
    surfaceVariant = Color(0xFF1A1B1E),
    onSurfaceVariant = Color(0xFF9A9EA8),
    surfaceTint = Color(0xFFECEEF1),
    inverseSurface = Color(0xFFECEEF1),
    inverseOnSurface = Color(0xFF0D0E10),
    inversePrimary = Color(0xFF141518),
    surfaceDim = Color(0xFF0D0E10),
    surfaceBright = Color(0xFF26282D),
    surfaceContainerLowest = Color(0xFF0D0E10),
    surfaceContainerLow = Color(0xFF141517),
    surfaceContainer = Color(0xFF1A1B1E),
    surfaceContainerHigh = Color(0xFF1F2125),
    surfaceContainerHighest = Color(0xFF26282D),
    outline = Color(0xFF2A2C32),
    outlineVariant = Color(0xFF1F2125),
    scrim = Color(0xFF000000),
    error = Color(0xFFE04F5F),
    onError = Color(0xFF0D0E10),
    errorContainer = Color(0xFF3A1D22),
    onErrorContainer = Color(0xFFFFB4BC),
)

private val LightScheme: ColorScheme = lightColorScheme(
    primary = Color(0xFF141518),
    onPrimary = Color(0xFFFFFFFF),
    primaryContainer = Color(0xFFE6E8EC),
    onPrimaryContainer = Color(0xFF141518),
    secondary = Color(0xFF5A5E68),
    onSecondary = Color(0xFFFFFFFF),
    secondaryContainer = Color(0xFFE6E8EC),
    onSecondaryContainer = Color(0xFF141518),
    tertiary = Color(0xFF5A5E68),
    onTertiary = Color(0xFFFFFFFF),
    tertiaryContainer = Color(0xFFE6E8EC),
    onTertiaryContainer = Color(0xFF141518),
    background = Color(0xFFFFFFFF),
    onBackground = Color(0xFF141518),
    surface = Color(0xFFFFFFFF),
    onSurface = Color(0xFF141518),
    surfaceVariant = Color(0xFFF0F1F3),
    onSurfaceVariant = Color(0xFF5A5E68),
    surfaceTint = Color(0xFF141518),
    inverseSurface = Color(0xFF141518),
    inverseOnSurface = Color(0xFFECEEF1),
    inversePrimary = Color(0xFFECEEF1),
    surfaceDim = Color(0xFFF6F7F8),
    surfaceBright = Color(0xFFFFFFFF),
    surfaceContainerLowest = Color(0xFFFFFFFF),
    surfaceContainerLow = Color(0xFFF6F7F8),
    surfaceContainer = Color(0xFFF6F7F8),
    surfaceContainerHigh = Color(0xFFF0F1F3),
    surfaceContainerHighest = Color(0xFFE6E8EC),
    outline = Color(0xFFDCDFE4),
    outlineVariant = Color(0xFFEBECEF),
    scrim = Color(0xFF000000),
    error = Color(0xFFD43C4C),
    onError = Color(0xFFFFFFFF),
    errorContainer = Color(0xFFFDE7E9),
    onErrorContainer = Color(0xFF8C1D2B),
)

val LocalSonarColors = staticCompositionLocalOf { DarkSonar }

private val SonarShapes = Shapes(
    extraSmall = RoundedCornerShape(8.dp),
    small = RoundedCornerShape(12.dp),
    medium = RoundedCornerShape(16.dp),
    large = RoundedCornerShape(20.dp),
    extraLarge = RoundedCornerShape(28.dp),
)

private val SonarTypography: Typography = Typography().let { base ->
    base.copy(
        headlineLarge = base.headlineLarge.copy(
            fontSize = 32.sp,
            lineHeight = 38.sp,
            fontWeight = FontWeight.SemiBold,
            letterSpacing = (-0.4).sp,
        ),
        headlineMedium = base.headlineMedium.copy(
            fontSize = 26.sp,
            lineHeight = 32.sp,
            fontWeight = FontWeight.SemiBold,
            letterSpacing = (-0.3).sp,
        ),
        headlineSmall = base.headlineSmall.copy(
            fontSize = 24.sp,
            lineHeight = 30.sp,
            fontWeight = FontWeight.SemiBold,
            letterSpacing = (-0.2).sp,
        ),
        titleLarge = base.titleLarge.copy(fontSize = 20.sp, lineHeight = 26.sp, fontWeight = FontWeight.SemiBold),
        titleMedium = base.titleMedium.copy(fontSize = 16.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold),
        titleSmall = base.titleSmall.copy(fontSize = 14.sp, lineHeight = 20.sp, fontWeight = FontWeight.Medium),
        bodyLarge = base.bodyLarge.copy(fontSize = 16.sp, lineHeight = 24.sp),
        bodyMedium = base.bodyMedium.copy(fontSize = 14.sp, lineHeight = 20.sp),
        bodySmall = base.bodySmall.copy(fontSize = 12.sp, lineHeight = 16.sp),
        labelLarge = base.labelLarge.copy(fontSize = 15.sp, lineHeight = 20.sp, fontWeight = FontWeight.SemiBold),
        labelMedium = base.labelMedium.copy(fontSize = 12.sp, lineHeight = 16.sp, fontWeight = FontWeight.Medium),
        labelSmall = base.labelSmall.copy(fontSize = 11.sp, lineHeight = 14.sp, fontWeight = FontWeight.Medium),
    )
}

val MonoFamily = FontFamily.Monospace

@Composable
fun SonarTheme(themeMode: String, content: @Composable () -> Unit) {
    val dark = when (themeMode) {
        SonarApplicationConstants.THEME_DARK -> true
        SonarApplicationConstants.THEME_LIGHT -> false
        else -> isSystemInDarkTheme()
    }
    val colors = if (dark) DarkScheme else LightScheme
    val extras = if (dark) DarkSonar else LightSonar
    CompositionLocalProvider(LocalSonarColors provides extras) {
        MaterialTheme(
            colorScheme = colors,
            shapes = SonarShapes,
            typography = SonarTypography,
            content = content,
        )
    }
}

private object SonarApplicationConstants {
    const val THEME_SYSTEM = "system"
    const val THEME_DARK = "dark"
    const val THEME_LIGHT = "light"
}
