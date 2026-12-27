package com.yunget.app.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import com.yunget.ui.render.YunIRNode
import com.yunget.ui.render.decodeYunIR
import com.yunget.ui.theme.YunGetDarkColorScheme
import com.yunget.ui.theme.YunGetLightColorScheme
import org.json.JSONArray
import org.json.JSONObject
import java.util.Locale
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow

@Immutable
data class YunUiPaletteSpec(
    val canvas: Color,
    val surface: Color,
    val surfaceRaised: Color,
    val surfaceSubtle: Color,
    val ink: Color,
    val inkSecondary: Color,
    val border: Color,
    val borderStrong: Color,
    val accent: Color,
    val accentSoft: Color,
    val onAccent: Color,
    val secondary: Color,
    val ok: Color,
    val warn: Color = Color(0xFF9A6000),
    val risk: Color,
    val riskSoft: Color,
)

@Immutable
data class YunUiStyleSpec(
    val cardRadiusDp: Float = 16f,
    val buttonRadiusDp: Float = 12f,
    val borderWidthDp: Float = 0.75f,
    val cardStyle: String = CARD_STYLE_ELEVATED,
    val progressStyle: String = PROGRESS_STYLE_WAVE,
    val navStyle: String = NAV_STYLE_PILL,
    val fontScale: Float = 1.0f,
    val spacingScale: Float = 0.95f,
) {
    fun normalized(): YunUiStyleSpec = copy(
        cardRadiusDp = cardRadiusDp.coerceIn(0f, 28f),
        buttonRadiusDp = buttonRadiusDp.coerceIn(0f, 24f),
        borderWidthDp = borderWidthDp.coerceIn(0f, 2f),
        cardStyle = cardStyle.trim().lowercase(Locale.ROOT).takeIf { it in VALID_CARD_STYLES } ?: CARD_STYLE_ELEVATED,
        progressStyle = progressStyle.trim().lowercase(Locale.ROOT).takeIf { it in VALID_PROGRESS_STYLES } ?: PROGRESS_STYLE_WAVE,
        navStyle = navStyle.trim().lowercase(Locale.ROOT).takeIf { it in VALID_NAV_STYLES } ?: NAV_STYLE_PILL,
        fontScale = fontScale.coerceIn(0.85f, 1.15f),
        spacingScale = spacingScale.coerceIn(0.80f, 1.20f),
    )

    companion object {
        const val CARD_STYLE_ELEVATED = "elevated"
        const val CARD_STYLE_OUTLINED = "outlined"
        const val CARD_STYLE_FLAT = "flat"
        const val CARD_STYLE_TONAL = "tonal"

        const val PROGRESS_STYLE_WAVE = "wave"
        const val PROGRESS_STYLE_LINEAR = "linear"
        const val PROGRESS_STYLE_SEGMENTED = "segmented"

        const val NAV_STYLE_PILL = "pill"
        const val NAV_STYLE_INDICATOR = "indicator"
        const val NAV_STYLE_MINIMAL = "minimal"

        val VALID_CARD_STYLES = setOf(CARD_STYLE_ELEVATED, CARD_STYLE_OUTLINED, CARD_STYLE_FLAT, CARD_STYLE_TONAL)
        val VALID_PROGRESS_STYLES = setOf(PROGRESS_STYLE_WAVE, PROGRESS_STYLE_LINEAR, PROGRESS_STYLE_SEGMENTED)
        val VALID_NAV_STYLES = setOf(NAV_STYLE_PILL, NAV_STYLE_INDICATOR, NAV_STYLE_MINIMAL)
    }
}

val LocalYunUiStyle = staticCompositionLocalOf { YunUiStyleSpec() }
val LocalYunUiPalette = staticCompositionLocalOf { YunUiThemeRegistry.findPreset(YunUiThemeRegistry.DEFAULT_THEME_ID).light }

data class YunUiThemePreset(
    val id: String,
    val name: String,
    val badge: String,
    val description: String,
    val light: YunUiPaletteSpec,
    val dark: YunUiPaletteSpec,
    val style: YunUiStyleSpec = YunUiStyleSpec(),
    val homeLayoutJson: String? = null,
)

/** 可视化 RenderIR 积木模型：与标准 RenderIR JSON 数组双向同步。 */
sealed interface YunLayoutBlock {
    val key: String

    data class CardTitle(
        override val key: String,
        val title: String,
    ) : YunLayoutBlock

    data class TextNote(
        override val key: String,
        val text: String,
    ) : YunLayoutBlock

    data class ActionButtonItem(
        val key: String,
        val label: String,
        val actionId: String,
    )

    data class ActionRow(
        override val key: String,
        val buttons: List<ActionButtonItem>,
    ) : YunLayoutBlock

    data class MetricKv(
        override val key: String,
        val label: String,
        val value: String,
        val detail: String = "",
    ) : YunLayoutBlock

    data class ProgressBar(
        override val key: String,
        val label: String,
        val value: Float,
    ) : YunLayoutBlock

    data class DividerRule(
        override val key: String,
    ) : YunLayoutBlock
}

data class YunLayoutActionOption(
    val actionId: String,
    val label: String,
)

/**
 * YunUI Theme Spec v2 多主题皮肤、智能派生、WCAG 对比度校正与 RenderIR 积木引擎。
 */
object YunUiThemeRegistry {

    const val SCHEMA_VERSION = 2
    const val DEFAULT_THEME_ID = "yunget-3"
    const val CUSTOM_THEME_ID = "custom"

    const val MOOD_NEUTRAL = "neutral"
    const val MOOD_TINTED = "tinted"
    const val MOOD_HIGH_CONTRAST = "high_contrast"
    const val MOOD_WARM = "warm"

    val DEFAULT_LIGHT_WARN = Color(0xFF9A6000)
    val DEFAULT_DARK_WARN = Color(0xFFE5A93C)

    val layoutActionOptions: List<YunLayoutActionOption> = listOf(
        YunLayoutActionOption("paste_resolve", "粘贴并解析"),
        YunLayoutActionOption("open_downloads", "查看下载"),
        YunLayoutActionOption("open_drive", "我的网盘"),
        YunLayoutActionOption("open_accounts", "账号与 Cookie"),
        YunLayoutActionOption("open_bookmarks", "链接收藏"),
        YunLayoutActionOption("open_theme", "主题与外观"),
        YunLayoutActionOption("open_settings", "应用设置"),
        YunLayoutActionOption("toggle_dark", "切换明暗"),
        YunLayoutActionOption("switch_theme:yunget-3", "切换皮肤：YunUI 蓝"),
        YunLayoutActionOption("switch_theme:yunget-neutral", "切换皮肤：极净中性"),
        YunLayoutActionOption("switch_theme:yunget-blue", "切换皮肤：官网蓝"),
        YunLayoutActionOption("switch_theme:rune-obsidian", "切换皮肤：Rune 曜石"),
        YunLayoutActionOption("switch_theme:editorial-ink", "切换皮肤：墨白编辑"),
        YunLayoutActionOption("switch_theme:yunget-paper", "切换皮肤：导视暖纸绿"),
    )

    val presets: List<YunUiThemePreset> = listOf(
        YunUiThemePreset(
            id = "yunget-3",
            name = "YunUI 蓝",
            badge = "默认",
            description = "云蓝主色、冷灰底色与高对比文字。",
            light = YunUiPaletteSpec(
                canvas = YunGetLightColorScheme.background,
                surface = YunGetLightColorScheme.surfaceVariant,
                surfaceRaised = YunGetLightColorScheme.surface,
                surfaceSubtle = Color(0xFFE5EAF3),
                ink = YunGetLightColorScheme.onBackground,
                inkSecondary = YunGetLightColorScheme.onSurfaceVariant,
                border = YunGetLightColorScheme.outlineVariant,
                borderStrong = YunGetLightColorScheme.outline,
                accent = YunGetLightColorScheme.primary,
                accentSoft = YunGetLightColorScheme.primaryContainer,
                onAccent = YunGetLightColorScheme.onPrimary,
                secondary = YunGetLightColorScheme.secondary,
                ok = Color(0xFF1F6F47),
                warn = Color(0xFF8F6000),
                risk = YunGetLightColorScheme.error,
                riskSoft = YunGetLightColorScheme.errorContainer,
            ),
            dark = YunUiPaletteSpec(
                canvas = YunGetDarkColorScheme.background,
                surface = YunGetDarkColorScheme.surfaceVariant,
                surfaceRaised = YunGetDarkColorScheme.surface,
                surfaceSubtle = Color(0xFF293243),
                ink = YunGetDarkColorScheme.onBackground,
                inkSecondary = YunGetDarkColorScheme.onSurfaceVariant,
                border = YunGetDarkColorScheme.outlineVariant,
                borderStrong = YunGetDarkColorScheme.outline,
                accent = YunGetDarkColorScheme.primary,
                accentSoft = YunGetDarkColorScheme.primaryContainer,
                onAccent = YunGetDarkColorScheme.onPrimary,
                secondary = YunGetDarkColorScheme.secondary,
                ok = Color(0xFF5AB47E),
                warn = Color(0xFFD3A24C),
                risk = YunGetDarkColorScheme.error,
                riskSoft = YunGetDarkColorScheme.errorContainer,
            ),
        ),
        YunUiThemePreset(
            id = "yunget-neutral",
            name = "极净中性",
            badge = "经典",
            description = "纯中性浅灰白与深炭黑底色，高通透亮蓝强调。",
            light = YunUiPaletteSpec(
                canvas = YunUiTokens.LightCanvas,
                surface = YunUiTokens.LightSurface,
                surfaceRaised = YunUiTokens.LightSurfaceRaised,
                surfaceSubtle = YunUiTokens.LightSurfaceSubtle,
                ink = YunUiTokens.LightInk,
                inkSecondary = YunUiTokens.LightInkSecondary,
                border = YunUiTokens.LightBorder,
                borderStrong = YunUiTokens.LightBorderStrong,
                accent = YunUiTokens.LightAccent,
                accentSoft = YunUiTokens.LightAccentSoft,
                onAccent = YunUiTokens.LightOnAccent,
                secondary = Color(0xFF4B5260),
                ok = YunUiTokens.LightOk,
                warn = YunUiTokens.LightWarn,
                risk = YunUiTokens.LightRisk,
                riskSoft = YunUiTokens.LightRiskSoft,
            ),
            dark = YunUiPaletteSpec(
                canvas = YunUiTokens.DarkCanvas,
                surface = YunUiTokens.DarkSurface,
                surfaceRaised = YunUiTokens.DarkSurfaceRaised,
                surfaceSubtle = YunUiTokens.DarkSurfaceSubtle,
                ink = YunUiTokens.DarkInk,
                inkSecondary = YunUiTokens.DarkInkSecondary,
                border = YunUiTokens.DarkBorder,
                borderStrong = YunUiTokens.DarkBorderStrong,
                accent = YunUiTokens.DarkAccent,
                accentSoft = YunUiTokens.DarkAccentSoft,
                onAccent = YunUiTokens.DarkOnAccent,
                secondary = Color(0xFFA0A8B6),
                ok = YunUiTokens.DarkOk,
                warn = YunUiTokens.DarkWarn,
                risk = YunUiTokens.DarkRisk,
                riskSoft = YunUiTokens.DarkRiskSoft,
            ),
        ),
        YunUiThemePreset(
            id = "yunget-blue",
            name = "云取官网蓝",
            badge = "官网",
            description = "纯白画布、克制轮廓与深海蓝主色。",
            light = YunUiPaletteSpec(
                canvas = Color(0xFFFFFFFF),
                surface = Color(0xFFF7F7F7),
                surfaceRaised = Color(0xFFFFFFFF),
                surfaceSubtle = Color(0xFFEFEFEF),
                ink = Color(0xFF171717),
                inkSecondary = Color(0xFF525252),
                border = Color(0xFFE5E5E5),
                borderStrong = Color(0xFFD4D4D4),
                accent = Color(0xFF1D4E89),
                accentSoft = Color(0xFFE8EFF7),
                onAccent = Color(0xFFFFFFFF),
                secondary = Color(0xFF2B7A78),
                ok = Color(0xFF166534),
                warn = Color(0xFF9A5B00),
                risk = Color(0xFFB42318),
                riskSoft = Color(0xFFFDEDEB),
            ),
            dark = YunUiPaletteSpec(
                canvas = Color(0xFF121212),
                surface = Color(0xFF181818),
                surfaceRaised = Color(0xFF1C1C1C),
                surfaceSubtle = Color(0xFF252525),
                ink = Color(0xFFEDEDED),
                inkSecondary = Color(0xFFA3A3A3),
                border = Color(0xFF282828),
                borderStrong = Color(0xFF383838),
                accent = Color(0xFF7AAAE0),
                accentSoft = Color(0xFF1A2736),
                onAccent = Color(0xFF0D1929),
                secondary = Color(0xFF5AB8B0),
                ok = Color(0xFF65C88A),
                warn = Color(0xFFE5B55A),
                risk = Color(0xFFF08A80),
                riskSoft = Color(0xFF311A18),
            ),
        ),
        YunUiThemePreset(
            id = "rune-obsidian",
            name = "Rune 曜石",
            badge = "紧凑",
            description = "炭灰分层、锐利描边与琥珀高亮。",
            light = YunUiPaletteSpec(
                canvas = Color(0xFFFAFAFA),
                surface = Color(0xFFF2F2F3),
                surfaceRaised = Color(0xFFFFFFFF),
                surfaceSubtle = Color(0xFFE8E8EA),
                ink = Color(0xFF18181B),
                inkSecondary = Color(0xFF52525B),
                border = Color(0xFFE2E2E5),
                borderStrong = Color(0xFFCBCBD1),
                accent = Color(0xFFB74C12),
                accentSoft = Color(0xFFFBEEE5),
                onAccent = Color(0xFFFFFFFF),
                secondary = Color(0xFF4B5563),
                ok = Color(0xFF127739),
                warn = Color(0xFF9A5B00),
                risk = Color(0xFFBE123C),
                riskSoft = Color(0xFFFCE8EE),
            ),
            dark = YunUiPaletteSpec(
                canvas = Color(0xFF0F0F11),
                surface = Color(0xFF161618),
                surfaceRaised = Color(0xFF1C1C1F),
                surfaceSubtle = Color(0xFF293243),
                ink = Color(0xFFECECEF),
                inkSecondary = Color(0xFFA1A1AA),
                border = Color(0xFF27272C),
                borderStrong = Color(0xFF393941),
                accent = Color(0xFFEB8B52),
                accentSoft = Color(0xFF2E1E15),
                onAccent = Color(0xFF180D06),
                secondary = Color(0xFF93C5FD),
                ok = Color(0xFF4ADE80),
                warn = Color(0xFFF3B85A),
                risk = Color(0xFFFB7185),
                riskSoft = Color(0xFF30161C),
            ),
        ),
        YunUiThemePreset(
            id = "editorial-ink",
            name = "墨白编辑",
            badge = "极简",
            description = "高对比中性纯墨白，将彩度让位给任务状态。",
            light = YunUiPaletteSpec(
                canvas = Color(0xFFFFFFFF),
                surface = Color(0xFFF5F5F4),
                surfaceRaised = Color(0xFFFFFFFF),
                surfaceSubtle = Color(0xFFE7E5E4),
                ink = Color(0xFF0C0A09),
                inkSecondary = Color(0xFF44403C),
                border = Color(0xFFE5E3DF),
                borderStrong = Color(0xFFC7C4BE),
                accent = Color(0xFF1C1917),
                accentSoft = Color(0xFFECEAE7),
                onAccent = Color(0xFFFAFAF9),
                secondary = Color(0xFF0F766E),
                ok = Color(0xFF166534),
                warn = Color(0xFF92400E),
                risk = Color(0xFF991B1B),
                riskSoft = Color(0xFFFDEDED),
            ),
            dark = YunUiPaletteSpec(
                canvas = Color(0xFF10100F),
                surface = Color(0xFF171715),
                surfaceRaised = Color(0xFF1F1F1C),
                surfaceSubtle = Color(0xFF2A2A26),
                ink = Color(0xFFF5F5F3),
                inkSecondary = Color(0xFFA8A29E),
                border = Color(0xFF292924),
                borderStrong = Color(0xFF3D3C36),
                accent = Color(0xFFF5F5F3),
                accentSoft = Color(0xFF2B2B26),
                onAccent = Color(0xFF10100F),
                secondary = Color(0xFF5EEAD4),
                ok = Color(0xFF6EE7B7),
                warn = Color(0xFFFBBF24),
                risk = Color(0xFFFCA5A5),
                riskSoft = Color(0xFF341616),
            ),
        ),
        YunUiThemePreset(
            id = "yunget-paper",
            name = "导视暖纸绿",
            badge = "暖色",
            description = "暖纸基底与森林路线绿，阅读柔和。",
            light = YunUiPaletteSpec(
                canvas = Color(0xFFF4F0E6),
                surface = Color(0xFFE9E2D3),
                surfaceRaised = Color(0xFFFAF7EF),
                surfaceSubtle = Color(0xFFE2DAC9),
                ink = Color(0xFF17201C),
                inkSecondary = Color(0xFF34433B),
                border = Color(0xFFC7C2B3),
                borderStrong = Color(0xFFA7A190),
                accent = Color(0xFF24745A),
                accentSoft = Color(0xFFCFE3D8),
                onAccent = Color(0xFFFAF7EF),
                secondary = Color(0xFF3A7A88),
                ok = Color(0xFF18523E),
                warn = Color(0xFF8C5A00),
                risk = Color(0xFFB53B1E),
                riskSoft = Color(0xFFF8DFD6),
            ),
            dark = YunUiPaletteSpec(
                canvas = Color(0xFF121815),
                surface = Color(0xFF19211D),
                surfaceRaised = Color(0xFF202A25),
                surfaceSubtle = Color(0xFF29352F),
                ink = Color(0xFFEFEAE0),
                inkSecondary = Color(0xFFB7C1BA),
                border = Color(0xFF2D3A33),
                borderStrong = Color(0xFF3F5148),
                accent = Color(0xFF6CC09E),
                accentSoft = Color(0xFF193529),
                onAccent = Color(0xFF0D1A14),
                secondary = Color(0xFF76B8C4),
                ok = Color(0xFF6CC09E),
                warn = Color(0xFFE2B45C),
                risk = Color(0xFFF08261),
                riskSoft = Color(0xFF381E16),
            ),
        ),
    )

    fun findPreset(id: String): YunUiThemePreset =
        presets.firstOrNull { it.id == id } ?: presets.first()

    fun resolveActivePreset(themeId: String, customThemeJson: String): YunUiThemePreset {
        return if (themeId == CUSTOM_THEME_ID && customThemeJson.isNotBlank()) {
            parseCustomThemeJson(customThemeJson).getOrNull() ?: findPreset(DEFAULT_THEME_ID)
        } else {
            findPreset(themeId)
        }
    }

    fun resolvePalette(themeId: String, customThemeJson: String, dark: Boolean): YunUiPaletteSpec {
        val preset = resolveActivePreset(themeId, customThemeJson)
        return if (dark) preset.dark else preset.light
    }

    /** 从任意 Material 3 [ColorScheme]（如系统动态壁纸取色或种子色方案）同步构建 [YunUiPaletteSpec]，绝不回退硬编码云取蓝。 */
    fun paletteFromColorScheme(scheme: ColorScheme, dark: Boolean): YunUiPaletteSpec = YunUiPaletteSpec(
        canvas = scheme.background,
        surface = scheme.surfaceContainer,
        surfaceRaised = scheme.surface,
        surfaceSubtle = scheme.surfaceContainerHigh,
        ink = scheme.onBackground,
        inkSecondary = scheme.onSurfaceVariant,
        border = scheme.outlineVariant,
        borderStrong = scheme.outline,
        accent = scheme.primary,
        accentSoft = scheme.primaryContainer,
        onAccent = scheme.onPrimary,
        secondary = scheme.secondary,
        ok = scheme.tertiary,
        warn = if (dark) DEFAULT_DARK_WARN else DEFAULT_LIGHT_WARN,
        risk = scheme.error,
        riskSoft = scheme.errorContainer,
    )

    /**
     * 在保留当前皮肤/自定义主题色相的前提下，按对比度档位（0=标准 / 1=中等 / 2=高）增强可读性，
     * 避免中等/高对比度模式下强制回退到硬编码云取蓝。
     */
    fun applyContrastLevel(palette: YunUiPaletteSpec, dark: Boolean, contrastLevel: Int): YunUiPaletteSpec {
        if (contrastLevel <= 0) return palette
        val base = autoFixContrast(palette, dark)
        if (contrastLevel == 1) {
            return base.copy(
                inkSecondary = adjustTowardContrast(
                    fg = base.inkSecondary,
                    backgrounds = listOf(base.canvas, base.surfaceRaised, base.surface),
                    minRatio = 5.5f,
                    preferLighter = dark,
                ),
                border = blendColor(base.border, base.borderStrong, 0.5f),
            )
        }
        // 高对比度（AAA 目标）
        val canvas = if (dark) Color(0xFF060709) else Color(0xFFFFFFFF)
        val raised = if (dark) Color(0xFF12151C) else Color(0xFFFFFFFF)
        val ink = if (dark) Color(0xFFFFFFFF) else Color(0xFF000000)
        val sub = adjustTowardContrast(base.inkSecondary, listOf(canvas, raised, base.surface), 7.0f, dark)
        val onAcc = if (contrastRatio(Color.White, base.accent) >= contrastRatio(Color(0xFF000000), base.accent)) {
            Color.White
        } else {
            Color(0xFF000000)
        }
        val acc = adjustTowardContrast(base.accent, listOf(canvas, raised), 7.0f, dark).let { candidate ->
            if (contrastRatio(onAcc, candidate) >= 4.5f) candidate else base.accent
        }
        val finalOnAcc = if (contrastRatio(Color.White, acc) >= contrastRatio(Color(0xFF000000), acc)) {
            Color.White
        } else {
            Color(0xFF000000)
        }
        return base.copy(
            canvas = canvas,
            surfaceRaised = raised,
            ink = ink,
            inkSecondary = sub,
            border = base.borderStrong,
            borderStrong = blendColor(base.borderStrong, ink, 0.45f),
            accent = acc,
            onAccent = finalOnAcc,
        )
    }

    fun paletteToColorScheme(light: YunUiPaletteSpec, dark: YunUiPaletteSpec, isDark: Boolean): ColorScheme {
        val p = if (isDark) dark else light
        return if (isDark) {
            darkColorScheme(
                primary = p.accent,
                onPrimary = p.onAccent,
                primaryContainer = p.accentSoft,
                onPrimaryContainer = p.ink,
                secondary = p.secondary,
                onSecondary = p.onAccent,
                secondaryContainer = p.surfaceSubtle,
                onSecondaryContainer = p.ink,
                tertiary = p.ok,
                onTertiary = p.onAccent,
                tertiaryContainer = p.surfaceSubtle,
                onTertiaryContainer = p.ink,
                error = p.risk,
                onError = p.onAccent,
                errorContainer = p.riskSoft,
                onErrorContainer = p.ink,
                background = p.canvas,
                onBackground = p.ink,
                surface = p.surfaceRaised,
                onSurface = p.ink,
                surfaceVariant = p.surface,
                onSurfaceVariant = p.inkSecondary,
                outline = p.borderStrong,
                outlineVariant = p.border,
                scrim = Color(0xFF000000),
                inverseSurface = light.surfaceRaised,
                inverseOnSurface = light.ink,
                inversePrimary = light.accent,
                surfaceDim = p.canvas,
                surfaceBright = p.surfaceSubtle,
                surfaceContainerLowest = p.canvas,
                surfaceContainerLow = p.surfaceRaised,
                surfaceContainer = p.surface,
                surfaceContainerHigh = p.surfaceSubtle,
                surfaceContainerHighest = p.border,
            )
        } else {
            lightColorScheme(
                primary = p.accent,
                onPrimary = p.onAccent,
                primaryContainer = p.accentSoft,
                onPrimaryContainer = p.ink,
                secondary = p.secondary,
                onSecondary = p.onAccent,
                secondaryContainer = p.surfaceSubtle,
                onSecondaryContainer = p.ink,
                tertiary = p.ok,
                onTertiary = p.onAccent,
                tertiaryContainer = p.accentSoft,
                onTertiaryContainer = p.ink,
                error = p.risk,
                onError = p.onAccent,
                errorContainer = p.riskSoft,
                onErrorContainer = p.risk,
                background = p.canvas,
                onBackground = p.ink,
                surface = p.surfaceRaised,
                onSurface = p.ink,
                surfaceVariant = p.surface,
                onSurfaceVariant = p.inkSecondary,
                outline = p.borderStrong,
                outlineVariant = p.border,
                scrim = Color(0xFF000000),
                inverseSurface = dark.surfaceRaised,
                inverseOnSurface = dark.ink,
                inversePrimary = dark.accent,
                surfaceDim = p.surfaceSubtle,
                surfaceBright = p.surfaceRaised,
                surfaceContainerLowest = p.surfaceRaised,
                surfaceContainerLow = p.surfaceRaised,
                surfaceContainer = p.surface,
                surfaceContainerHigh = p.surfaceSubtle,
                surfaceContainerHighest = p.border,
            )
        }
    }

    /** 将指定 YunUI 主题（含自定义 JSON）解析为 Material 3 [ColorScheme] */
    fun resolveColorScheme(themeId: String, customThemeJson: String, dark: Boolean): ColorScheme {
        val preset = resolveActivePreset(themeId, customThemeJson)
        return paletteToColorScheme(preset.light, preset.dark, isDark = dark)
    }

    // -------------------------------------------------------------------------
    // WCAG 2.1 对比度计算与一键可读性校正（纯 Kotlin 实现，JVM 单测零依赖）
    // -------------------------------------------------------------------------

    private fun linearizeChannel(channel: Float): Double {
        val c = channel.coerceIn(0f, 1f).toDouble()
        return if (c <= 0.04045) c / 12.92 else ((c + 0.055) / 1.055).pow(2.4)
    }

    fun relativeLuminance(color: Color): Float {
        val r = linearizeChannel(color.red)
        val g = linearizeChannel(color.green)
        val b = linearizeChannel(color.blue)
        return (0.2126 * r + 0.7152 * g + 0.0722 * b).toFloat()
    }

    /** WCAG 2.1 对比度（1.0 .. 21.0） */
    fun contrastRatio(fg: Color, bg: Color): Float {
        val l1 = relativeLuminance(fg)
        val l2 = relativeLuminance(bg)
        val lighter = max(l1, l2)
        val darker = min(l1, l2)
        return (lighter + 0.05f) / (darker + 0.05f)
    }

    fun rgbToHsv(color: Color): FloatArray {
        val r = color.red.coerceIn(0f, 1f)
        val g = color.green.coerceIn(0f, 1f)
        val b = color.blue.coerceIn(0f, 1f)
        val cMax = max(r, max(g, b))
        val cMin = min(r, min(g, b))
        val delta = cMax - cMin
        val h = when {
            delta < 1e-6f -> 0f
            cMax == r -> 60f * (((g - b) / delta) % 6f)
            cMax == g -> 60f * (((b - r) / delta) + 2f)
            else -> 60f * (((r - g) / delta) + 4f)
        }.let { if (it < 0f) it + 360f else it }
        val s = if (cMax < 1e-6f) 0f else delta / cMax
        return floatArrayOf(h, s, cMax)
    }

    fun hsvToColor(h: Float, s: Float, v: Float): Color {
        val hue = ((h % 360f) + 360f) % 360f
        val sat = s.coerceIn(0f, 1f)
        val value = v.coerceIn(0f, 1f)
        val c = value * sat
        val x = c * (1f - abs((hue / 60f) % 2f - 1f))
        val m = value - c
        val (r1, g1, b1) = when {
            hue < 60f -> Triple(c, x, 0f)
            hue < 120f -> Triple(x, c, 0f)
            hue < 180f -> Triple(0f, c, x)
            hue < 240f -> Triple(0f, x, c)
            hue < 300f -> Triple(x, 0f, c)
            else -> Triple(c, 0f, x)
        }
        return Color(
            red = (r1 + m).coerceIn(0f, 1f),
            green = (g1 + m).coerceIn(0f, 1f),
            blue = (b1 + m).coerceIn(0f, 1f),
            alpha = 1f,
        )
    }

    private fun adjustTowardContrast(
        fg: Color,
        backgrounds: List<Color>,
        minRatio: Float,
        preferLighter: Boolean,
    ): Color {
        fun worstRatio(c: Color): Float = backgrounds.minOf { contrastRatio(c, it) }
        if (worstRatio(fg) >= minRatio) return fg

        val hsv = rgbToHsv(fg)
        val target = if (preferLighter) Color(0xFFF8FAFC) else Color(0xFF0A0D12)
        // 先沿 HSV 明度/饱和度微调，保留色相
        var best = fg
        var bestRatio = worstRatio(fg)
        for (step in 1..24) {
            val t = step / 24f
            val candidate = if (preferLighter) {
                hsvToColor(hsv[0], (hsv[1] * (1f - t * 0.72f)).coerceIn(0f, 1f), (hsv[2] + (1f - hsv[2]) * t).coerceIn(0f, 1f))
            } else {
                hsvToColor(hsv[0], (hsv[1] * (1f - t * 0.25f)).coerceIn(0f, 1f), (hsv[2] * (1f - t)).coerceIn(0f, 1f))
            }
            val ratio = worstRatio(candidate)
            if (ratio > bestRatio) {
                best = candidate
                bestRatio = ratio
            }
            if (ratio >= minRatio) return candidate
        }
        // 兜底：向纯浅/纯深端插值确保必达标
        for (step in 1..20) {
            val t = step / 20f
            val candidate = blendColor(best, target, t)
            if (worstRatio(candidate) >= minRatio) return candidate
        }
        return if (worstRatio(target) >= bestRatio) target else best
    }

    private fun blendColor(a: Color, b: Color, fraction: Float): Color {
        val t = fraction.coerceIn(0f, 1f)
        return Color(
            red = a.red + (b.red - a.red) * t,
            green = a.green + (b.green - a.green) * t,
            blue = a.blue + (b.blue - a.blue) * t,
            alpha = 1f,
        )
    }

    /**
     * 一键自动校正可读性：保证正文、辅助文字、按钮前景文字及状态提示均达到 WCAG 2.1 AA（≥ 4.5:1）。
     */
    fun autoFixContrast(palette: YunUiPaletteSpec, dark: Boolean): YunUiPaletteSpec {
        val primaryBgs = listOf(palette.canvas, palette.surfaceRaised)
        val allBgs = listOf(palette.canvas, palette.surfaceRaised, palette.surface)

        val fixedInk = adjustTowardContrast(
            fg = palette.ink,
            backgrounds = primaryBgs,
            minRatio = 7.0f,
            preferLighter = dark,
        ).let { candidate ->
            if (primaryBgs.minOf { contrastRatio(candidate, it) } >= 4.5f) candidate
            else if (dark) Color(0xFFF5F7FA) else Color(0xFF0B0E14)
        }

        val fixedInkSecondary = adjustTowardContrast(
            fg = palette.inkSecondary,
            backgrounds = allBgs,
            minRatio = 4.6f,
            preferLighter = dark,
        ).let { candidate ->
            if (allBgs.minOf { contrastRatio(candidate, it) } >= 4.5f) candidate
            else adjustTowardContrast(fixedInk, allBgs, 4.6f, dark)
        }

        // 校正主强调色与主色文字：先选最优黑白前景，若仍不足则轻调主色明度
        var fixedAccent = palette.accent
        val white = Color(0xFFFFFFFF)
        val deepInk = Color(0xFF0A0F1A)
        var fixedOnAccent = if (contrastRatio(palette.onAccent, fixedAccent) >= 4.5f) {
            palette.onAccent
        } else {
            if (contrastRatio(white, fixedAccent) >= contrastRatio(deepInk, fixedAccent)) white else deepInk
        }
        if (contrastRatio(fixedOnAccent, fixedAccent) < 4.5f) {
            val wantLighterBg = contrastRatio(deepInk, fixedAccent) > contrastRatio(white, fixedAccent)
            fixedOnAccent = if (wantLighterBg) deepInk else white
            fixedAccent = adjustTowardContrast(
                fg = fixedAccent,
                backgrounds = listOf(fixedOnAccent),
                minRatio = 4.6f,
                preferLighter = wantLighterBg,
            )
        }

        // 校正 accentSoft 使正文在其上清晰可读
        val fixedAccentSoft = if (contrastRatio(fixedInk, palette.accentSoft) >= 4.5f) {
            palette.accentSoft
        } else {
            val hsv = rgbToHsv(fixedAccent)
            if (dark) hsvToColor(hsv[0], (hsv[1] * 0.45f).coerceIn(0.12f, 0.42f), 0.22f)
            else hsvToColor(hsv[0], (hsv[1] * 0.16f).coerceIn(0.06f, 0.18f), 0.96f)
        }

        val fixedOk = adjustTowardContrast(palette.ok, primaryBgs, 4.5f, dark)
        val fixedWarn = adjustTowardContrast(palette.warn, primaryBgs, 4.5f, dark)
        val fixedRisk = adjustTowardContrast(palette.risk, listOf(palette.canvas, palette.surfaceRaised, palette.riskSoft), 4.5f, dark)

        return palette.copy(
            ink = fixedInk,
            inkSecondary = fixedInkSecondary,
            accent = fixedAccent,
            accentSoft = fixedAccentSoft,
            onAccent = fixedOnAccent,
            ok = fixedOk,
            warn = fixedWarn,
            risk = fixedRisk,
        )
    }

    /**
     * 基于主色一键智能派生整套浅/深色板。
     * @param mood `"neutral"` 中性洁净 / `"tinted"` 轻度染色 / `"high_contrast"` 高对比 / `"warm"` 暖纸
     */
    fun generateSmartPalettes(accent: Color, mood: String = MOOD_NEUTRAL): Pair<YunUiPaletteSpec, YunUiPaletteSpec> {
        val hsv = rgbToHsv(accent)
        val hue = hsv[0]
        val baseSat = hsv[1].coerceIn(0.12f, 0.95f)
        val secondaryHue = (hue + 34f) % 360f
        val cleanMood = mood.trim().lowercase(Locale.ROOT)

        // 浅色主强调色控制明度确保白色文字可读；深色主强调色提高明度降低刺眼饱和度
        val lightAccent = hsvToColor(
            hue,
            when (cleanMood) {
                MOOD_HIGH_CONTRAST -> baseSat.coerceIn(0.45f, 0.92f)
                else -> baseSat.coerceIn(0.35f, 0.85f)
            },
            when (cleanMood) {
                MOOD_HIGH_CONTRAST -> hsv[2].coerceIn(0.28f, 0.56f)
                else -> hsv[2].coerceIn(0.36f, 0.68f)
            },
        )
        val darkAccent = hsvToColor(
            hue,
            (baseSat * 0.62f).coerceIn(0.28f, 0.68f),
            when (cleanMood) {
                MOOD_HIGH_CONTRAST -> 0.94f
                else -> 0.88f
            },
        )

        val lightBase = when (cleanMood) {
            MOOD_TINTED -> YunUiPaletteSpec(
                canvas = hsvToColor(hue, 0.055f, 0.985f),
                surface = hsvToColor(hue, 0.085f, 0.955f),
                surfaceRaised = Color(0xFFFFFFFF),
                surfaceSubtle = hsvToColor(hue, 0.11f, 0.915f),
                ink = hsvToColor(hue, 0.22f, 0.11f),
                inkSecondary = hsvToColor(hue, 0.18f, 0.34f),
                border = hsvToColor(hue, 0.10f, 0.87f),
                borderStrong = hsvToColor(hue, 0.14f, 0.76f),
                accent = lightAccent,
                accentSoft = hsvToColor(hue, 0.14f, 0.96f),
                onAccent = Color(0xFFFFFFFF),
                secondary = hsvToColor(secondaryHue, (baseSat * 0.65f).coerceIn(0.25f, 0.65f), 0.46f),
                ok = Color(0xFF157A4F),
                warn = Color(0xFF9A6000),
                risk = Color(0xFFC62828),
                riskSoft = Color(0xFFFDEDED),
            )
            MOOD_HIGH_CONTRAST -> YunUiPaletteSpec(
                canvas = Color(0xFFFFFFFF),
                surface = Color(0xFFF3F4F6),
                surfaceRaised = Color(0xFFFFFFFF),
                surfaceSubtle = Color(0xFFE5E7EB),
                ink = Color(0xFF090B0E),
                inkSecondary = Color(0xFF323842),
                border = Color(0xFFCBD2DC),
                borderStrong = Color(0xFF8C96A6),
                accent = lightAccent,
                accentSoft = hsvToColor(hue, 0.15f, 0.94f),
                onAccent = Color(0xFFFFFFFF),
                secondary = hsvToColor(secondaryHue, 0.60f, 0.36f),
                ok = Color(0xFF0F633E),
                warn = Color(0xFF7D4B00),
                risk = Color(0xFFA61B1B),
                riskSoft = Color(0xFFFDE8E8),
            )
            MOOD_WARM -> YunUiPaletteSpec(
                canvas = Color(0xFFF5F1E8),
                surface = Color(0xFFEBE4D6),
                surfaceRaised = Color(0xFFFBF8F1),
                surfaceSubtle = Color(0xFFE2D9C8),
                ink = Color(0xFF1B1915),
                inkSecondary = Color(0xFF474139),
                border = Color(0xFFD2C9B8),
                borderStrong = Color(0xFFB3A894),
                accent = lightAccent,
                accentSoft = blendColor(Color(0xFFFBF8F1), lightAccent, 0.15f),
                onAccent = Color(0xFFFBF8F1),
                secondary = hsvToColor(secondaryHue, 0.48f, 0.46f),
                ok = Color(0xFF185E42),
                warn = Color(0xFF8C5600),
                risk = Color(0xFFB5361E),
                riskSoft = Color(0xFFF9E2DB),
            )
            else -> YunUiPaletteSpec(
                canvas = Color(0xFFF5F6F8),
                surface = Color(0xFFEDEFF3),
                surfaceRaised = Color(0xFFFFFFFF),
                surfaceSubtle = Color(0xFFE3E6EC),
                ink = Color(0xFF111318),
                inkSecondary = Color(0xFF4B5260),
                border = Color(0xFFE2E6EC),
                borderStrong = Color(0xFFC5CBD6),
                accent = lightAccent,
                accentSoft = hsvToColor(hue, 0.12f, 0.96f),
                onAccent = Color(0xFFFFFFFF),
                secondary = hsvToColor(secondaryHue, (baseSat * 0.55f).coerceIn(0.22f, 0.62f), 0.46f),
                ok = Color(0xFF157A4F),
                warn = Color(0xFF9A6000),
                risk = Color(0xFFC62828),
                riskSoft = Color(0xFFFDEDED),
            )
        }

        val darkBase = when (cleanMood) {
            MOOD_TINTED -> YunUiPaletteSpec(
                canvas = hsvToColor(hue, 0.24f, 0.08f),
                surface = hsvToColor(hue, 0.24f, 0.13f),
                surfaceRaised = hsvToColor(hue, 0.22f, 0.11f),
                surfaceSubtle = hsvToColor(hue, 0.22f, 0.18f),
                ink = hsvToColor(hue, 0.05f, 0.95f),
                inkSecondary = hsvToColor(hue, 0.10f, 0.72f),
                border = hsvToColor(hue, 0.18f, 0.22f),
                borderStrong = hsvToColor(hue, 0.18f, 0.34f),
                accent = darkAccent,
                accentSoft = hsvToColor(hue, 0.45f, 0.24f),
                onAccent = hsvToColor(hue, 0.55f, 0.12f),
                secondary = hsvToColor(secondaryHue, 0.45f, 0.80f),
                ok = Color(0xFF4CC38A),
                warn = Color(0xFFE5A93C),
                risk = Color(0xFFF07178),
                riskSoft = Color(0xFF2E1719),
            )
            MOOD_HIGH_CONTRAST -> YunUiPaletteSpec(
                canvas = Color(0xFF060709),
                surface = Color(0xFF12151B),
                surfaceRaised = Color(0xFF161A22),
                surfaceSubtle = Color(0xFF202632),
                ink = Color(0xFFFFFFFF),
                inkSecondary = Color(0xFFC2C9D6),
                border = Color(0xFF333B4A),
                borderStrong = Color(0xFF5A657A),
                accent = darkAccent,
                accentSoft = hsvToColor(hue, 0.48f, 0.22f),
                onAccent = Color(0xFF060A12),
                secondary = hsvToColor(secondaryHue, 0.52f, 0.86f),
                ok = Color(0xFF66E0A3),
                warn = Color(0xFFF5C156),
                risk = Color(0xFFFF8A90),
                riskSoft = Color(0xFF381619),
            )
            MOOD_WARM -> YunUiPaletteSpec(
                canvas = Color(0xFF13120F),
                surface = Color(0xFF1C1A16),
                surfaceRaised = Color(0xFF22201B),
                surfaceSubtle = Color(0xFF2B2822),
                ink = Color(0xFFF2ECE2),
                inkSecondary = Color(0xFFB8B0A2),
                border = Color(0xFF332F28),
                borderStrong = Color(0xFF4B453B),
                accent = darkAccent,
                accentSoft = blendColor(Color(0xFF22201B), darkAccent, 0.22f),
                onAccent = Color(0xFF14110C),
                secondary = hsvToColor(secondaryHue, 0.42f, 0.80f),
                ok = Color(0xFF66C798),
                warn = Color(0xFFE6B55A),
                risk = Color(0xFFF08261),
                riskSoft = Color(0xFF361D15),
            )
            else -> YunUiPaletteSpec(
                canvas = Color(0xFF0B0C0E),
                surface = Color(0xFF1A1D24),
                surfaceRaised = Color(0xFF14161B),
                surfaceSubtle = Color(0xFF242832),
                ink = Color(0xFFF3F5F8),
                inkSecondary = Color(0xFFA4ABB8),
                border = Color(0xFF262A33),
                borderStrong = Color(0xFF3E4452),
                accent = darkAccent,
                accentSoft = hsvToColor(hue, 0.42f, 0.24f),
                onAccent = Color(0xFF071326),
                secondary = hsvToColor(secondaryHue, 0.42f, 0.78f),
                ok = Color(0xFF4CC38A),
                warn = Color(0xFFE5A93C),
                risk = Color(0xFFF07178),
                riskSoft = Color(0xFF2E1719),
            )
        }

        return autoFixContrast(lightBase, dark = false) to autoFixContrast(darkBase, dark = true)
    }

    // -------------------------------------------------------------------------
    // 跨端 YunUI Theme Spec v2 解析与导出（100% 兼容 v1 与 themes[]）
    // -------------------------------------------------------------------------

    fun encodeStyleJson(style: YunUiStyleSpec): JSONObject {
        val s = style.normalized()
        return JSONObject().apply {
            put("cardRadius", s.cardRadiusDp.toDouble())
            put("buttonRadius", s.buttonRadiusDp.toDouble())
            put("borderWidth", s.borderWidthDp.toDouble())
            put("cardStyle", s.cardStyle)
            put("progressStyle", s.progressStyle)
            put("navStyle", s.navStyle)
            put("fontScale", s.fontScale.toDouble())
            put("spacingScale", s.spacingScale.toDouble())
        }
    }

    fun decodeStyleJson(obj: JSONObject?, fallback: YunUiStyleSpec = YunUiStyleSpec()): YunUiStyleSpec {
        if (obj == null) return fallback.normalized()
        return YunUiStyleSpec(
            cardRadiusDp = obj.optDouble("cardRadius", fallback.cardRadiusDp.toDouble()).toFloat(),
            buttonRadiusDp = obj.optDouble("buttonRadius", fallback.buttonRadiusDp.toDouble()).toFloat(),
            borderWidthDp = obj.optDouble("borderWidth", fallback.borderWidthDp.toDouble()).toFloat(),
            cardStyle = obj.optString("cardStyle", fallback.cardStyle),
            progressStyle = obj.optString("progressStyle", fallback.progressStyle),
            navStyle = obj.optString("navStyle", fallback.navStyle),
            fontScale = obj.optDouble("fontScale", fallback.fontScale.toDouble()).toFloat(),
            spacingScale = obj.optDouble("spacingScale", fallback.spacingScale.toDouble()).toFloat(),
        ).normalized()
    }

    fun parseStyleJsonString(raw: String?): YunUiStyleSpec {
        if (raw.isNullOrBlank()) return YunUiStyleSpec()
        return runCatching { decodeStyleJson(JSONObject(raw)) }.getOrDefault(YunUiStyleSpec())
    }

    /**
     * 解析 YunUI Theme Spec v2 / v1 / `yunui-tokens.json` (`themes[]`)。
     * - 完整解析 `palettes.light` / `palettes.dark`（缺省 `warn` 自动补默认琥珀色）；
     * - 解析可选 `style` 块；
     * - 解析可选 `homeLayout` RenderIR 节点数组。
     */
    fun parseCustomThemeJson(raw: String): Result<YunUiThemePreset> = runCatching {
        val root = JSONObject(raw.trim())
        val themeObj = root.optJSONArray("themes")?.optJSONObject(0) ?: root
        val palettes = themeObj.optJSONObject("palettes")
            ?: throw IllegalArgumentException("缺少 palettes 字段（需包含 light / dark 色板）")
        val lightObj = palettes.optJSONObject("light")
            ?: throw IllegalArgumentException("缺少 palettes.light 色板")
        val darkObj = palettes.optJSONObject("dark") ?: lightObj
        val fallback = findPreset(DEFAULT_THEME_ID)

        fun decodePalette(obj: JSONObject, base: YunUiPaletteSpec, dark: Boolean): YunUiPaletteSpec = YunUiPaletteSpec(
            canvas = parseHexColor(obj.optString("canvas")) ?: base.canvas,
            surface = parseHexColor(obj.optString("surface")) ?: base.surface,
            surfaceRaised = parseHexColor(obj.optString("surfaceRaised")) ?: base.surfaceRaised,
            surfaceSubtle = parseHexColor(obj.optString("surfaceSubtle")) ?: base.surfaceSubtle,
            ink = parseHexColor(obj.optString("ink")) ?: base.ink,
            inkSecondary = parseHexColor(obj.optString("inkSecondary")) ?: base.inkSecondary,
            border = parseHexColor(obj.optString("border")) ?: base.border,
            borderStrong = parseHexColor(obj.optString("borderStrong")) ?: base.borderStrong,
            accent = parseHexColor(obj.optString("accent")) ?: base.accent,
            accentSoft = parseHexColor(obj.optString("accentSoft")) ?: base.accentSoft,
            onAccent = parseHexColor(obj.optString("onAccent")) ?: base.onAccent,
            secondary = parseHexColor(obj.optString("secondary")) ?: base.secondary,
            ok = parseHexColor(obj.optString("ok")) ?: base.ok,
            warn = parseHexColor(obj.optString("warn")) ?: if (dark) DEFAULT_DARK_WARN else DEFAULT_LIGHT_WARN,
            risk = parseHexColor(obj.optString("risk")) ?: base.risk,
            riskSoft = parseHexColor(obj.optString("riskSoft")) ?: base.riskSoft,
        )

        val styleObj = themeObj.optJSONObject("style") ?: root.optJSONObject("style")
        val parsedStyle = decodeStyleJson(styleObj)
        val homeLayoutArr = themeObj.optJSONArray("homeLayout") ?: root.optJSONArray("homeLayout")
        val homeLayoutJson = homeLayoutArr?.takeIf { it.length() > 0 }?.toString(2)

        YunUiThemePreset(
            id = CUSTOM_THEME_ID,
            name = themeObj.optString("name").trim().ifBlank { "自定义 YunUI 主题" },
            badge = "自定义",
            description = themeObj.optString("description").trim(),
            light = decodePalette(lightObj, fallback.light, dark = false),
            dark = decodePalette(darkObj, fallback.dark, dark = true),
            style = parsedStyle,
            homeLayoutJson = homeLayoutJson,
        )
    }

    /** 导出跨端 YunUI Theme Spec v2 JSON（兼容 v1 读取端与桌面端 100% 互通） */
    fun exportThemeJson(
        preset: YunUiThemePreset,
        style: YunUiStyleSpec = preset.style,
        homeLayoutJson: String? = preset.homeLayoutJson,
    ): String {
        fun encodePalette(p: YunUiPaletteSpec) = JSONObject().apply {
            put("canvas", colorToHexRgb(p.canvas))
            put("surface", colorToHexRgb(p.surface))
            put("surfaceRaised", colorToHexRgb(p.surfaceRaised))
            put("surfaceSubtle", colorToHexRgb(p.surfaceSubtle))
            put("ink", colorToHexRgb(p.ink))
            put("inkSecondary", colorToHexRgb(p.inkSecondary))
            put("border", colorToHexRgb(p.border))
            put("borderStrong", colorToHexRgb(p.borderStrong))
            put("accent", colorToHexRgb(p.accent))
            put("accentSoft", colorToHexRgb(p.accentSoft))
            put("onAccent", colorToHexRgb(p.onAccent))
            put("secondary", colorToHexRgb(p.secondary))
            put("ok", colorToHexRgb(p.ok))
            put("warn", colorToHexRgb(p.warn))
            put("risk", colorToHexRgb(p.risk))
            put("riskSoft", colorToHexRgb(p.riskSoft))
        }
        return JSONObject().apply {
            put("version", SCHEMA_VERSION)
            put("id", preset.id)
            put("name", preset.name)
            put("description", preset.description)
            put("palettes", JSONObject().apply {
                put("light", encodePalette(preset.light))
                put("dark", encodePalette(preset.dark))
            })
            put("style", encodeStyleJson(style))
            if (!homeLayoutJson.isNullOrBlank()) {
                val arr = runCatching { JSONArray(homeLayoutJson.trim()) }.getOrNull()
                if (arr != null && arr.length() > 0) {
                    put("homeLayout", arr)
                }
            }
        }.toString(2)
    }

    /** 向后兼容导出接口 */
    fun exportThemeJson(
        themeId: String,
        customThemeJson: String,
        styleOverride: YunUiStyleSpec? = null,
        homeLayoutJson: String? = null,
    ): String {
        val preset = resolveActivePreset(themeId, customThemeJson)
        return exportThemeJson(
            preset = preset,
            style = styleOverride ?: preset.style,
            homeLayoutJson = homeLayoutJson ?: preset.homeLayoutJson,
        )
    }

    // -------------------------------------------------------------------------
    // RenderIR 解析与可视化积木双向序列化
    // -------------------------------------------------------------------------

    /** 解析并校验用户自定义 RenderIR JSON（真实调用 yunui-compose-release.aar 的 [decodeYunIR]） */
    fun parseRenderIr(raw: String): Result<List<YunIRNode>> = runCatching {
        val trimmed = raw.trim()
        require(trimmed.isNotEmpty()) { "RenderIR JSON 不能为空" }
        val arr = JSONArray(trimmed)
        require(arr.length() > 0) { "至少需要 1 个 YunUI 节点" }
        val nodes = decodeYunIR(trimmed)
        require(nodes.isNotEmpty()) { "未解析出可渲染的 YunUI 节点" }
        nodes
    }

    /** 将可视化积木列表序列化为标准 RenderIR JSON（保证同级 key 唯一） */
    fun serializeLayoutBlocks(blocks: List<YunLayoutBlock>, cardTitle: String = ""): String {
        val usedKeys = mutableSetOf<String>()
        fun uniqueKey(preferred: String, prefix: String): String {
            val clean = preferred.trim().ifBlank { prefix }
            if (usedKeys.add(clean)) return clean
            var idx = 2
            while (!usedKeys.add("${clean}_$idx")) idx++
            return "${clean}_$idx"
        }

        val children = JSONArray()
        blocks.forEachIndexed { index, block ->
            val node = when (block) {
                is YunLayoutBlock.CardTitle -> JSONObject().apply {
                    put("key", uniqueKey(block.key, "title_$index"))
                    put("kind", "title")
                    put("props", JSONObject().apply { put("text", block.title) })
                }
                is YunLayoutBlock.TextNote -> JSONObject().apply {
                    put("key", uniqueKey(block.key, "text_$index"))
                    put("kind", "text")
                    put("props", JSONObject().apply { put("text", block.text) })
                }
                is YunLayoutBlock.ActionRow -> JSONObject().apply {
                    put("key", uniqueKey(block.key, "row_$index"))
                    put("kind", "row")
                    val btnKeys = mutableSetOf<String>()
                    val btnArr = JSONArray()
                    block.buttons.forEachIndexed { bIdx, btn ->
                        var bKey = btn.key.trim().ifBlank { "btn_${index}_$bIdx" }
                        var suffix = 2
                        while (!btnKeys.add(bKey)) {
                            bKey = "${btn.key.ifBlank { "btn" }}_$suffix"
                            suffix++
                        }
                        btnArr.put(JSONObject().apply {
                            put("key", bKey)
                            put("kind", "button")
                            put("props", JSONObject().apply {
                                put("label", btn.label.ifBlank { "操作" })
                                put("actionId", btn.actionId.ifBlank { "open_downloads" })
                            })
                        })
                    }
                    put("children", btnArr)
                }
                is YunLayoutBlock.MetricKv -> JSONObject().apply {
                    put("key", uniqueKey(block.key, "kv_$index"))
                    put("kind", "kv")
                    put("props", JSONObject().apply {
                        put("label", block.label)
                        put("value", block.value)
                        if (block.detail.isNotBlank()) put("detail", block.detail)
                    })
                }
                is YunLayoutBlock.ProgressBar -> JSONObject().apply {
                    put("key", uniqueKey(block.key, "progress_$index"))
                    put("kind", "progress")
                    put("props", JSONObject().apply {
                        put("label", block.label)
                        put("value", block.value.coerceIn(0f, 1f).toDouble())
                    })
                }
                is YunLayoutBlock.DividerRule -> JSONObject().apply {
                    put("key", uniqueKey(block.key, "rule_$index"))
                    put("kind", "rule")
                }
            }
            children.put(node)
        }

        val rootCard = JSONObject().apply {
            put("key", "studio-home-card")
            put("kind", "card")
            if (cardTitle.isNotBlank()) {
                put("props", JSONObject().apply { put("title", cardTitle.trim()) })
            }
            put("children", children)
        }
        return JSONArray().put(rootCard).toString(2)
    }

    /** 从 RenderIR JSON 解析为可视化积木列表 + 根卡片标题 */
    fun parseLayoutBlocks(rawJson: String): Pair<String, List<YunLayoutBlock>> {
        val arr = runCatching { JSONArray(rawJson.trim()) }.getOrNull() ?: return "" to emptyList()
        if (arr.length() == 0) return "" to emptyList()
        val first = arr.optJSONObject(0) ?: return "" to emptyList()
        val firstKind = first.optString("kind").lowercase(Locale.ROOT)
        val (cardTitle, sourceArray) = if (firstKind in setOf("card", "box", "callout")) {
            val props = first.optJSONObject("props")
            val title = props?.optString("title").orEmpty().ifBlank { props?.optString("label").orEmpty() }
            title to (first.optJSONArray("children") ?: JSONArray())
        } else {
            "" to arr
        }

        val blocks = mutableListOf<YunLayoutBlock>()
        for (i in 0 until sourceArray.length()) {
            val obj = sourceArray.optJSONObject(i) ?: continue
            val key = obj.optString("key").ifBlank { "node_$i" }
            val kind = obj.optString("kind").lowercase(Locale.ROOT)
            val props = obj.optJSONObject("props") ?: JSONObject()
            when (kind) {
                "title", "heading" -> blocks += YunLayoutBlock.CardTitle(
                    key = key,
                    title = props.optString("text").ifBlank { props.optString("label") },
                )
                "text" -> blocks += YunLayoutBlock.TextNote(
                    key = key,
                    text = props.optString("text").ifBlank { props.optString("label") },
                )
                "row", "grid" -> {
                    val children = obj.optJSONArray("children") ?: JSONArray()
                    val btns = mutableListOf<YunLayoutBlock.ActionButtonItem>()
                    for (j in 0 until children.length()) {
                        val b = children.optJSONObject(j) ?: continue
                        if (b.optString("kind").lowercase(Locale.ROOT) == "button") {
                            val bp = b.optJSONObject("props") ?: JSONObject()
                            btns += YunLayoutBlock.ActionButtonItem(
                                key = b.optString("key").ifBlank { "btn_${i}_$j" },
                                label = bp.optString("label").ifBlank { bp.optString("text").ifBlank { "按钮" } },
                                actionId = bp.optString("actionId").ifBlank { "open_downloads" },
                            )
                        }
                    }
                    blocks += YunLayoutBlock.ActionRow(key = key, buttons = btns)
                }
                "kv", "item" -> blocks += YunLayoutBlock.MetricKv(
                    key = key,
                    label = props.optString("label"),
                    value = props.optString("value"),
                    detail = props.optString("detail"),
                )
                "progress", "meter" -> {
                    val v = when {
                        props.has("value") -> props.optDouble("value", 0.5).toFloat()
                        props.has("numValue") -> (props.optDouble("numValue", 50.0) / 100.0).toFloat()
                        else -> 0.5f
                    }
                    blocks += YunLayoutBlock.ProgressBar(
                        key = key,
                        label = props.optString("label").ifBlank { "进度" },
                        value = v.coerceIn(0f, 1f),
                    )
                }
                "rule" -> blocks += YunLayoutBlock.DividerRule(key = key)
                "button" -> blocks += YunLayoutBlock.ActionRow(
                    key = "row_$key",
                    buttons = listOf(
                        YunLayoutBlock.ActionButtonItem(
                            key = key,
                            label = props.optString("label").ifBlank { "操作" },
                            actionId = props.optString("actionId").ifBlank { "open_downloads" },
                        ),
                    ),
                )
            }
        }
        return cardTitle to blocks
    }

    /** 预置 RenderIR 模板 1：首页极速控制面板 */
    val PRESET_QUICK_HUB_IR: String = """
[
  {
    "key": "quick-hub-card",
    "kind": "card",
    "props": { "title": "极速控制面板" },
    "children": [
      {
        "key": "quick-hub-tip",
        "kind": "text",
        "props": { "text": "常用高频操作一键直达" }
      },
      {
        "key": "quick-hub-actions",
        "kind": "row",
        "children": [
          { "key": "act-paste", "kind": "button", "props": { "label": "粘贴解析", "actionId": "paste_resolve" } },
          { "key": "act-downloads", "kind": "button", "props": { "label": "下载列表", "actionId": "open_downloads" } },
          { "key": "act-accounts", "kind": "button", "props": { "label": "账号管理", "actionId": "open_accounts" } },
          { "key": "act-theme", "kind": "button", "props": { "label": "主题外观", "actionId": "open_theme" } }
        ]
      }
    ]
  }
]
    """.trimIndent()

    /** 预置 RenderIR 模板 2：工作台状态卡 */
    val PRESET_STATUS_CARD_IR: String = """
[
  {
    "key": "status-card",
    "kind": "card",
    "props": { "title": "工作台状态卡" },
    "children": [
      {
        "key": "status-kv",
        "kind": "kv",
        "props": { "label": "渲染引擎", "value": "YunUI Native", "detail": "原生 Compose 渲染" }
      },
      {
        "key": "status-progress",
        "kind": "progress",
        "props": { "label": "今日工作流就绪度", "value": 0.82 }
      },
      {
        "key": "status-rule",
        "kind": "rule"
      },
      {
        "key": "status-row",
        "kind": "row",
        "children": [
          { "key": "act-drive", "kind": "button", "props": { "label": "我的网盘", "actionId": "open_drive" } },
          { "key": "act-bookmarks", "kind": "button", "props": { "label": "链接收藏", "actionId": "open_bookmarks" } },
          { "key": "act-dark", "kind": "button", "props": { "label": "切换明暗", "actionId": "toggle_dark" } }
        ]
      }
    ]
  }
]
    """.trimIndent()

    /** 预置 RenderIR 模板 3：极简工具条 */
    val PRESET_MINIMAL_BAR_IR: String = """
[
  {
    "key": "minimal-bar-card",
    "kind": "card",
    "props": { "title": "快捷工具条" },
    "children": [
      {
        "key": "minimal-bar-row",
        "kind": "row",
        "children": [
          { "key": "min-paste", "kind": "button", "props": { "label": "剪贴板解析", "actionId": "paste_resolve" } },
          { "key": "min-dl", "kind": "button", "props": { "label": "下载", "actionId": "open_downloads" } },
          { "key": "min-set", "kind": "button", "props": { "label": "设置", "actionId": "open_settings" } }
        ]
      }
    ]
  }
]
    """.trimIndent()

    fun parseHexColor(raw: String?): Color? {
        val s = raw?.trim()?.removePrefix("#").orEmpty()
        return when (s.length) {
            6 -> s.toLongOrNull(16)?.let { Color((0xFF000000L or it).toInt()) }
            8 -> s.toLongOrNull(16)?.let { Color(it.toInt()) }
            else -> null
        }
    }

    fun colorToHexRgb(color: Color): String {
        val r = (color.red * 255f + 0.5f).toInt().coerceIn(0, 255)
        val g = (color.green * 255f + 0.5f).toInt().coerceIn(0, 255)
        val b = (color.blue * 255f + 0.5f).toInt().coerceIn(0, 255)
        return String.format(Locale.ROOT, "#%02x%02x%02x", r, g, b)
    }
}
