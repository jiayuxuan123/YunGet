package com.yunget.app.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp

/**
 * YunUI 0.7.0 统一设计令牌，与 Windows yunui_tokens.go / desktop_shell.go 同源。
 *
 * 设计原则（实测校色，严格 WCAG AA+）：
 * - 彻底去除旧版 MD3 灰蓝雾气与厚重淡蓝胶囊，浅色采用纯中性浅灰底（#F5F6F8）托起纯白无框卡片（#FFFFFF）；
 * - 深色采用极净深炭黑底（#0B0C0E）与清晰抬升卡片（#16181D），杜绝深蓝灰泥泞感；
 * - 主/次按钮与背景保持明确明度差（正文 >= 16:1，辅助文字 >= 6:1，主操作 >= 4.9:1）。
 */
object YunUiTokens {
    val LightCanvas = Color(0xFFF5F6F8)
    val LightSurface = Color(0xFFEDEFF3)
    val LightSurfaceRaised = Color(0xFFFFFFFF)
    val LightSurfaceSubtle = Color(0xFFE3E6EC)
    val LightInk = Color(0xFF111318)
    val LightInkSecondary = Color(0xFF505662)
    val LightInkMuted = Color(0xFF666D7B)
    val LightBorder = Color(0xFFE4E7EC)
    val LightBorderStrong = Color(0xFFC8CDD6)
    val LightAccent = Color(0xFF1668E8)
    val LightAccentSoft = Color(0xFFE5F0FF)
    val LightOnAccent = Color(0xFFFFFFFF)
    val LightOk = Color(0xFF157A4F)
    val LightWarn = Color(0xFF9A6000)
    val LightRisk = Color(0xFFC62828)
    val LightRiskSoft = Color(0xFFFDEDED)

    val DarkCanvas = Color(0xFF0B0C0E)
    val DarkSurface = Color(0xFF1E2128)
    val DarkSurfaceRaised = Color(0xFF16181D)
    val DarkSurfaceSubtle = Color(0xFF272B34)
    val DarkInk = Color(0xFFF3F5F8)
    val DarkInkSecondary = Color(0xFFA4ABB8)
    val DarkInkMuted = Color(0xFF8A92A0)
    val DarkBorder = Color(0xFF262A33)
    val DarkBorderStrong = Color(0xFF3E4452)
    val DarkAccent = Color(0xFF5896FF)
    val DarkAccentSoft = Color(0xFF1B2D4F)
    val DarkOnAccent = Color(0xFF071633)
    val DarkOk = Color(0xFF4CC38A)
    val DarkWarn = Color(0xFFE5A93C)
    val DarkRisk = Color(0xFFF07178)
    val DarkRiskSoft = Color(0xFF2E1719)

    val RadiusSm = 8.dp
    val RadiusMd = 12.dp
    val RadiusLg = 16.dp
    val MinTouchTarget = 48.dp

    val LightColorScheme: ColorScheme = lightColorScheme(
        primary = LightAccent,
        onPrimary = LightOnAccent,
        primaryContainer = LightAccentSoft,
        onPrimaryContainer = Color(0xFF0B46B0),
        secondary = Color(0xFF4B5260),
        onSecondary = Color(0xFFFFFFFF),
        secondaryContainer = Color(0xFFE9ECF2),
        onSecondaryContainer = Color(0xFF191D24),
        tertiary = LightOk,
        onTertiary = Color(0xFFFFFFFF),
        tertiaryContainer = Color(0xFFDCF2E7),
        onTertiaryContainer = Color(0xFF0D4D31),
        error = LightRisk,
        onError = Color(0xFFFFFFFF),
        errorContainer = LightRiskSoft,
        onErrorContainer = Color(0xFF8C1D18),
        background = LightCanvas,
        onBackground = LightInk,
        surface = LightSurfaceRaised,
        onSurface = LightInk,
        surfaceVariant = LightSurface,
        onSurfaceVariant = LightInkSecondary,
        outline = LightBorderStrong,
        outlineVariant = LightBorder,
        scrim = Color(0xFF000000),
        inverseSurface = Color(0xFF191C22),
        inverseOnSurface = Color(0xFFF3F5F8),
        inversePrimary = DarkAccent,
        surfaceDim = Color(0xFFE5E8EE),
        surfaceBright = LightSurfaceRaised,
        surfaceContainerLowest = LightSurfaceRaised,
        surfaceContainerLow = LightSurfaceRaised,
        surfaceContainer = LightSurface,
        surfaceContainerHigh = LightSurfaceSubtle,
        surfaceContainerHighest = Color(0xFFD8DCE4),
    )

    val DarkColorScheme: ColorScheme = darkColorScheme(
        primary = DarkAccent,
        onPrimary = DarkOnAccent,
        primaryContainer = DarkAccentSoft,
        onPrimaryContainer = Color(0xFFCFE2FF),
        secondary = Color(0xFFA0A8B6),
        onSecondary = Color(0xFF14171E),
        secondaryContainer = Color(0xFF242832),
        onSecondaryContainer = Color(0xFFE6EAF0),
        tertiary = DarkOk,
        onTertiary = Color(0xFF092517),
        tertiaryContainer = Color(0xFF142E22),
        onTertiaryContainer = Color(0xFFBAEBD1),
        error = DarkRisk,
        onError = Color(0xFF3A0B0E),
        errorContainer = DarkRiskSoft,
        onErrorContainer = Color(0xFFFFC2C6),
        background = DarkCanvas,
        onBackground = DarkInk,
        surface = DarkSurfaceRaised,
        onSurface = DarkInk,
        surfaceVariant = DarkSurface,
        onSurfaceVariant = DarkInkSecondary,
        outline = DarkBorderStrong,
        outlineVariant = DarkBorder,
        scrim = Color(0xFF000000),
        inverseSurface = Color(0xFFECEFF4),
        inverseOnSurface = Color(0xFF16181D),
        inversePrimary = LightAccent,
        surfaceDim = DarkCanvas,
        surfaceBright = Color(0xFF2C313C),
        surfaceContainerLowest = Color(0xFF07080A),
        surfaceContainerLow = DarkSurfaceRaised,
        surfaceContainer = DarkSurface,
        surfaceContainerHigh = DarkSurfaceSubtle,
        surfaceContainerHighest = Color(0xFF323742),
    )
}
