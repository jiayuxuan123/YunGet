package com.yunget.app.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import com.yunget.ui.render.YunIRNode
import com.yunget.ui.render.decodeYunIR
import com.yunget.ui.theme.YunGetDarkColorScheme
import com.yunget.ui.theme.YunGetLightColorScheme
import org.json.JSONArray
import org.json.JSONObject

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
    val risk: Color,
    val riskSoft: Color,
)

data class YunUiThemePreset(
    val id: String,
    val name: String,
    val badge: String,
    val description: String,
    val light: YunUiPaletteSpec,
    val dark: YunUiPaletteSpec,
)

/**
 * YunUI 0.7.0-alpha.5 多主题皮肤与自定义 UI 引擎（由真实依赖 `yunui-compose-release.aar` 驱动）。
 *
 * - 内置 YunUI 官方 5 套主题 + 云取中性白 + 预埋「新春贺岁」节日皮肤，支持一键无缝换肤；
 * - 开放用户导入/导出标准 YunUI 主题 JSON（兼容 YunUI Studio `yunui-tokens.json` 单主题或主题数组格式）；
 * - 开放用户自定义首页 RenderIR JSON（由 AAR 内的 [decodeYunIR] + `YunGenUISurface` 原生 Compose 零 WebView 渲染）。
 */
object YunUiThemeRegistry {

    const val DEFAULT_THEME_ID = "yunget-3"
    const val CUSTOM_THEME_ID = "custom"

    val presets: List<YunUiThemePreset> = listOf(
        YunUiThemePreset(
            id = "yunget-3",
            name = "YunUI 蓝",
            badge = "默认",
            description = "YunUI 0.7.0-alpha.5 官方默认主题：云蓝主色、冷灰底色与高对比文字。",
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
                risk = YunUiTokens.DarkRisk,
                riskSoft = YunUiTokens.DarkRiskSoft,
            ),
        ),
        YunUiThemePreset(
            id = "yunget-blue",
            name = "云取 2.x 官网蓝",
            badge = "官网",
            description = "对齐 YunUI 官网蓝：纯白画布、克制轮廓与深海蓝主色。",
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
                risk = Color(0xFFF08A80),
                riskSoft = Color(0xFF311A18),
            ),
        ),
        YunUiThemePreset(
            id = "rune-obsidian",
            name = "Rune 曜石",
            badge = "紧凑",
            description = "低对比炭灰分层、锐利 1px 轮廓与琥珀高亮。",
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
                risk = Color(0xFFFB7185),
                riskSoft = Color(0xFF30161C),
            ),
        ),
        YunUiThemePreset(
            id = "editorial-ink",
            name = "墨白编辑",
            badge = "极简",
            description = "高对比中性纯墨白，将彩度让位给任务状态与数据。",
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
                risk = Color(0xFFF08261),
                riskSoft = Color(0xFF381E16),
            ),
        ),
    )

    fun findPreset(id: String): YunUiThemePreset =
        presets.firstOrNull { it.id == id } ?: presets.first()

    /** 将指定 YunUI 主题（含自定义 JSON）解析为 Material 3 [ColorScheme] */
    fun resolveColorScheme(themeId: String, customThemeJson: String, dark: Boolean): ColorScheme {
        val preset = if (themeId == CUSTOM_THEME_ID && customThemeJson.isNotBlank()) {
            parseCustomThemeJson(customThemeJson).getOrNull() ?: findPreset(DEFAULT_THEME_ID)
        } else {
            findPreset(themeId)
        }
        val p = if (dark) preset.dark else preset.light
        return if (dark) {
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
                inverseSurface = preset.light.surfaceRaised,
                inverseOnSurface = preset.light.ink,
                inversePrimary = preset.light.accent,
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
                inverseSurface = preset.dark.surfaceRaised,
                inverseOnSurface = preset.dark.ink,
                inversePrimary = preset.dark.accent,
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

    /**
     * 解析用户从 YunUI Studio 导出的主题 JSON：
     * - 支持单个主题对象 `{ id, name, palettes: { light: {...}, dark: {...} } }`
     * - 也支持完整 `yunui-tokens.json`（自动取 `themes[0]`）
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

        fun decodePalette(obj: JSONObject, base: YunUiPaletteSpec): YunUiPaletteSpec = YunUiPaletteSpec(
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
            risk = parseHexColor(obj.optString("risk")) ?: base.risk,
            riskSoft = parseHexColor(obj.optString("riskSoft")) ?: base.riskSoft,
        )

        YunUiThemePreset(
            id = CUSTOM_THEME_ID,
            name = themeObj.optString("name").trim().ifBlank { "自定义 YunUI 主题" },
            badge = "自定义",
            description = themeObj.optString("description").trim().ifBlank { "用户导入的 YunUI 主题 JSON" },
            light = decodePalette(lightObj, fallback.light),
            dark = decodePalette(darkObj, fallback.dark),
        )
    }

    /** 导出标准 YunUI 主题 JSON（可直接粘贴到 YunUI Studio 或桌面端互导） */
    fun exportThemeJson(themeId: String, customThemeJson: String): String {
        val preset = if (themeId == CUSTOM_THEME_ID && customThemeJson.isNotBlank()) {
            parseCustomThemeJson(customThemeJson).getOrNull() ?: findPreset(DEFAULT_THEME_ID)
        } else {
            findPreset(themeId)
        }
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
            put("risk", colorToHexRgb(p.risk))
            put("riskSoft", colorToHexRgb(p.riskSoft))
        }
        return JSONObject().apply {
            put("id", preset.id)
            put("name", preset.name)
            put("description", preset.description)
            put("palettes", JSONObject().apply {
                put("light", encodePalette(preset.light))
                put("dark", encodePalette(preset.dark))
            })
        }.toString(2)
    }

    /** 解析并校验用户自定义 RenderIR JSON（真实调用 yunui-compose-release.aar 的 [decodeYunIR]） */
    fun parseRenderIr(raw: String): Result<List<YunIRNode>> = runCatching {
        val trimmed = raw.trim()
        require(trimmed.isNotEmpty()) { "RenderIR JSON 不能为空" }
        // 校验为合法 JSON 数组，避免异常格式落盘
        val arr = JSONArray(trimmed)
        require(arr.length() > 0) { "至少需要 1 个 YunUI 节点" }
        val nodes = decodeYunIR(trimmed)
        require(nodes.isNotEmpty()) { "未解析出可渲染的 YunUI 节点" }
        nodes
    }

    /** 官方预置 RenderIR 模板 1：首页极速控制面板 */
    val PRESET_QUICK_HUB_IR: String = """
[
  {
    "key": "quick-hub-card",
    "kind": "card",
    "props": { "title": "YunUI 自定义快捷面板" },
    "children": [
      {
        "key": "quick-hub-tip",
        "kind": "text",
        "props": { "text": "由 YunUI 0.7.0 原生 RenderIR 渲染，可在「主题与外观 → 自定义 UI」自由改写布局与动作。" }
      },
      {
        "key": "quick-hub-actions",
        "kind": "row",
        "children": [
          { "key": "act-paste", "kind": "button", "props": { "label": "粘贴并解析", "actionId": "paste_resolve" } },
          { "key": "act-downloads", "kind": "button", "props": { "label": "查看下载", "actionId": "open_downloads" } },
          { "key": "act-accounts", "kind": "button", "props": { "label": "账号与Cookie", "actionId": "open_accounts" } },
          { "key": "act-theme", "kind": "button", "props": { "label": "切换皮肤", "actionId": "open_theme" } }
        ]
      }
    ]
  }
]
    """.trimIndent()

    /** 官方预置 RenderIR 示例 2：多列信息与状态卡片 */
    val PRESET_STATUS_CARD_IR: String = """
[
  {
    "key": "status-card",
    "kind": "card",
    "props": { "title": "工作台快捷入口" },
    "children": [
      {
        "key": "status-tip",
        "kind": "text",
        "props": { "text": "支持使用 YunUI RenderIR JSON 自定义首页卡片、按钮与快捷动作，完整规范见 docs/CUSTOM_UI.md。" }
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

    private fun parseHexColor(raw: String?): Color? {
        val s = raw?.trim()?.removePrefix("#").orEmpty()
        return when (s.length) {
            6 -> s.toLongOrNull(16)?.let { Color((0xFF000000L or it).toInt()) }
            8 -> s.toLongOrNull(16)?.let { Color(it.toInt()) }
            else -> null
        }
    }

    private fun colorToHexRgb(color: Color): String {
        val r = (color.red * 255f + 0.5f).toInt().coerceIn(0, 255)
        val g = (color.green * 255f + 0.5f).toInt().coerceIn(0, 255)
        val b = (color.blue * 255f + 0.5f).toInt().coerceIn(0, 255)
        return String.format("#%02x%02x%02x", r, g, b)
    }
}
