package com.yunget.app.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp

/**
 * YunUI 0.6.0 (yunget-3) 统一设计令牌，与官网 yunui-tokens.css、Windows yunui_tokens.go 同源。
 * 保持克制中性灰底、清晰层级与 AA 对比度，不影响经典模式、壁纸动态取色及扩展名彩色文件徽标。
 */
object YunUiTokens {
    val LightCanvas = Color(0xFFF6F8FC)
    val LightSurface = Color(0xFFEEF2F8)
    val LightSurfaceRaised = Color(0xFFFFFFFF)
    val LightSurfaceSubtle = Color(0xFFE5EAF3)
    val LightInk = Color(0xFF141C2E)
    val LightInkSecondary = Color(0xFF46536B)
    val LightInkMuted = Color(0xFF57657D)
    val LightBorder = Color(0xFFDFE5EF)
    val LightBorderStrong = Color(0xFFCBD4E2)
    val LightAccent = Color(0xFF2D65A7)
    val LightAccentSoft = Color(0xFFEAF1FA)
    val LightOnAccent = Color(0xFFFFFFFF)
    val LightOk = Color(0xFF1F6F47)
    val LightWarn = Color(0xFF8F6000)
    val LightRisk = Color(0xFFB3261E)
    val LightRiskSoft = Color(0xFFFAEEEE)

    val DarkCanvas = Color(0xFF111620)
    val DarkSurface = Color(0xFF141C2E)
    val DarkSurfaceRaised = Color(0xFF191E29)
    val DarkSurfaceSubtle = Color(0xFF293243)
    val DarkInk = Color(0xFFF0F0F2)
    val DarkInkSecondary = Color(0xFFA6A6AE)
    val DarkInkMuted = Color(0xFFA1ACC1)
    val DarkBorder = Color(0xFF30394B)
    val DarkBorderStrong = Color(0xFF435067)
    val DarkAccent = Color(0xFF78A6E3)
    val DarkAccentSoft = Color(0xFF1D2735)
    val DarkOnAccent = Color(0xFF0D1522)
    val DarkOk = Color(0xFF5AB47E)
    val DarkWarn = Color(0xFFD3A24C)
    val DarkRisk = Color(0xFFE0726B)
    val DarkRiskSoft = Color(0xFF2A1A19)

    val RadiusSm = 8.dp
    val RadiusMd = 10.dp
    val RadiusLg = 14.dp
    val MinTouchTarget = 48.dp

    val LightColorScheme: ColorScheme = lightColorScheme(
        primary = LightAccent,
        onPrimary = LightOnAccent,
        primaryContainer = LightAccentSoft,
        onPrimaryContainer = Color(0xFF1B4578),
        secondary = Color(0xFF4D5F78),
        onSecondary = Color(0xFFFFFFFF),
        secondaryContainer = Color(0xFFE3EBF6),
        onSecondaryContainer = Color(0xFF223247),
        tertiary = LightOk,
        onTertiary = Color(0xFFFFFFFF),
        tertiaryContainer = Color(0xFFDCEEE5),
        onTertiaryContainer = Color(0xFF11442B),
        error = LightRisk,
        onError = Color(0xFFFFFFFF),
        errorContainer = LightRiskSoft,
        onErrorContainer = Color(0xFF7B1A14),
        background = LightCanvas,
        onBackground = LightInk,
        surface = LightCanvas,
        onSurface = LightInk,
        surfaceVariant = LightSurface,
        onSurfaceVariant = LightInkSecondary,
        outline = LightBorderStrong,
        outlineVariant = LightBorder,
        scrim = Color(0xFF000000),
        inverseSurface = Color(0xFF1E2430),
        inverseOnSurface = Color(0xFFF0F2F7),
        inversePrimary = DarkAccent,
        surfaceDim = Color(0xFFDCE3EE),
        surfaceBright = LightSurfaceRaised,
        surfaceContainerLowest = LightSurfaceRaised,
        surfaceContainerLow = LightSurfaceRaised,
        surfaceContainer = LightSurface,
        surfaceContainerHigh = LightSurfaceSubtle,
        surfaceContainerHighest = Color(0xFFDCE3EE),
    )

    val DarkColorScheme: ColorScheme = darkColorScheme(
        primary = DarkAccent,
        onPrimary = DarkOnAccent,
        primaryContainer = DarkAccentSoft,
        onPrimaryContainer = Color(0xFFCDE0FA),
        secondary = Color(0xFF9EB0CA),
        onSecondary = Color(0xFF152031),
        secondaryContainer = Color(0xFF232E40),
        onSecondaryContainer = Color(0xFFD2DEEF),
        tertiary = DarkOk,
        onTertiary = Color(0xFF0C2618),
        tertiaryContainer = Color(0xFF172D21),
        onTertiaryContainer = Color(0xFFBDE6CC),
        error = DarkRisk,
        onError = Color(0xFF3A0C0A),
        errorContainer = DarkRiskSoft,
        onErrorContainer = Color(0xFFF5B7B3),
        background = DarkCanvas,
        onBackground = DarkInk,
        surface = DarkCanvas,
        onSurface = DarkInk,
        surfaceVariant = DarkSurface,
        onSurfaceVariant = DarkInkMuted,
        outline = DarkBorderStrong,
        outlineVariant = DarkBorder,
        scrim = Color(0xFF000000),
        inverseSurface = Color(0xFFE7ECF5),
        inverseOnSurface = Color(0xFF191E29),
        inversePrimary = LightAccent,
        surfaceDim = DarkCanvas,
        surfaceBright = Color(0xFF262F3F),
        surfaceContainerLowest = Color(0xFF0D1119),
        surfaceContainerLow = DarkSurfaceRaised,
        surfaceContainer = Color(0xFF1E2533),
        surfaceContainerHigh = DarkSurfaceSubtle,
        surfaceContainerHighest = Color(0xFF323D51),
    )
}
