package com.yunget.app.ui.theme

import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import com.yunget.app.data.account.VideoAccountStore
import com.yunget.app.data.update.UpdateChecker
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class YunUiAndRateLimitTest {

    @Test
    fun parseAtomLatestTagRespectsPrereleaseChannel() {
        val xml = """
            <feed>
              <entry><link href="https://github.com/jiayuxuan123/YunGet/releases/tag/v2.9.0-rc1"/></entry>
              <entry><link href="https://github.com/jiayuxuan123/YunGet/releases/tag/v2.8.21"/></entry>
              <entry><link href="https://github.com/jiayuxuan123/YunGet/releases/tag/v2.8.20"/></entry>
            </feed>
        """.trimIndent()
        assertEquals("v2.8.21", UpdateChecker.parseAtomLatestTag(xml, includePrerelease = false))
        assertEquals("v2.9.0-rc1", UpdateChecker.parseAtomLatestTag(xml, includePrerelease = true))
    }

    @Test
    fun yunUiThemeRegistryExportsAndRoundTripsCustomJson() {
        val exported = YunUiThemeRegistry.exportThemeJson("rune-obsidian", "")
        val parsed = YunUiThemeRegistry.parseCustomThemeJson(exported).getOrThrow()
        assertEquals("Rune 曜石", parsed.name)
        val lightScheme = YunUiThemeRegistry.resolveColorScheme(YunUiThemeRegistry.CUSTOM_THEME_ID, exported, dark = false)
        assertEquals(YunUiThemeRegistry.findPreset("rune-obsidian").light.accent, lightScheme.primary)
    }

    @Test
    fun yunUiSpecV2RoundTripAndV1BackwardCompatibility() {
        val customStyle = YunUiStyleSpec(
            cardRadiusDp = 22f,
            buttonRadiusDp = 18f,
            borderWidthDp = 1.25f,
            cardStyle = YunUiStyleSpec.CARD_STYLE_OUTLINED,
            progressStyle = YunUiStyleSpec.PROGRESS_STYLE_SEGMENTED,
            navStyle = YunUiStyleSpec.NAV_STYLE_INDICATOR,
            fontScale = 1.05f,
            spacingScale = 0.90f,
        )
        val preset = YunUiThemeRegistry.findPreset("yunget-paper")
        val exported = YunUiThemeRegistry.exportThemeJson(
            preset = preset,
            style = customStyle,
            homeLayoutJson = YunUiThemeRegistry.PRESET_MINIMAL_BAR_IR,
        )
        val root = JSONObject(exported)
        assertEquals(2, root.getInt("version"))
        assertTrue(root.getJSONObject("palettes").getJSONObject("light").has("warn"))
        assertEquals("segmented", root.getJSONObject("style").getString("progressStyle"))
        assertTrue(root.getJSONArray("homeLayout").length() > 0)

        val parsedV2 = YunUiThemeRegistry.parseCustomThemeJson(exported).getOrThrow()
        assertEquals(22f, parsedV2.style.cardRadiusDp, 0.01f)
        assertEquals(18f, parsedV2.style.buttonRadiusDp, 0.01f)
        assertEquals(YunUiStyleSpec.CARD_STYLE_OUTLINED, parsedV2.style.cardStyle)
        assertEquals(YunUiStyleSpec.PROGRESS_STYLE_SEGMENTED, parsedV2.style.progressStyle)
        assertEquals(YunUiStyleSpec.NAV_STYLE_INDICATOR, parsedV2.style.navStyle)
        assertNotNull(parsedV2.homeLayoutJson)

        // 向后兼容缺少 version / warn / style / homeLayout 的 v1 JSON
        val legacyV1 = """
            {
              "id": "legacy",
              "name": "旧版皮肤",
              "palettes": {
                "light": { "canvas": "#ffffff", "accent": "#0f766e" },
                "dark": { "canvas": "#101010", "accent": "#5eead4" }
              }
            }
        """.trimIndent()
        val parsedV1 = YunUiThemeRegistry.parseCustomThemeJson(legacyV1).getOrThrow()
        assertEquals("旧版皮肤", parsedV1.name)
        assertEquals(YunUiThemeRegistry.DEFAULT_LIGHT_WARN, parsedV1.light.warn)
        assertEquals(YunUiThemeRegistry.DEFAULT_DARK_WARN, parsedV1.dark.warn)
        assertEquals(YunUiStyleSpec.PROGRESS_STYLE_WAVE, parsedV1.style.progressStyle)
    }

    @Test
    fun smartPalettesAndAutoFixContrastMeetWcagAa() {
        val moods = listOf(
            YunUiThemeRegistry.MOOD_NEUTRAL,
            YunUiThemeRegistry.MOOD_TINTED,
            YunUiThemeRegistry.MOOD_HIGH_CONTRAST,
            YunUiThemeRegistry.MOOD_WARM,
        )
        for (mood in moods) {
            val (light, dark) = YunUiThemeRegistry.generateSmartPalettes(Color(0xFFE91E63), mood)
            assertTrue("light body $mood", YunUiThemeRegistry.contrastRatio(light.ink, light.surfaceRaised) >= 4.5f)
            assertTrue("light sub $mood", YunUiThemeRegistry.contrastRatio(light.inkSecondary, light.surfaceRaised) >= 4.5f)
            assertTrue("light btn $mood", YunUiThemeRegistry.contrastRatio(light.onAccent, light.accent) >= 4.5f)
            assertTrue("dark body $mood", YunUiThemeRegistry.contrastRatio(dark.ink, dark.surfaceRaised) >= 4.5f)
            assertTrue("dark sub $mood", YunUiThemeRegistry.contrastRatio(dark.inkSecondary, dark.surfaceRaised) >= 4.5f)
            assertTrue("dark btn $mood", YunUiThemeRegistry.contrastRatio(dark.onAccent, dark.accent) >= 4.5f)
        }

        // 极端低对比度（白底浅灰字 + 浅黄按钮白字）经 autoFixContrast 后必须达标
        val brokenLight = YunUiThemeRegistry.findPreset("yunget-3").light.copy(
            canvas = Color(0xFFFFFFFF),
            surfaceRaised = Color(0xFFFFFFFF),
            ink = Color(0xFFCCCCCC),
            inkSecondary = Color(0xFFDDDDDD),
            accent = Color(0xFFFFEE58),
            onAccent = Color(0xFFFFFFFF),
        )
        val fixed = YunUiThemeRegistry.autoFixContrast(brokenLight, dark = false)
        assertTrue(YunUiThemeRegistry.contrastRatio(fixed.ink, fixed.surfaceRaised) >= 4.5f)
        assertTrue(YunUiThemeRegistry.contrastRatio(fixed.inkSecondary, fixed.surfaceRaised) >= 4.5f)
        assertTrue(YunUiThemeRegistry.contrastRatio(fixed.onAccent, fixed.accent) >= 4.5f)
    }

    @Test
    fun layoutBlocksRoundTripThroughRealRenderIrAar() {
        val blocks = listOf(
            YunLayoutBlock.CardTitle("t1", "工作流总览"),
            YunLayoutBlock.TextNote("n1", "一键执行常用操作"),
            YunLayoutBlock.MetricKv("k1", "引擎", "TurboDL", "16 连接"),
            YunLayoutBlock.ProgressBar("p1", "完成率", 0.75f),
            YunLayoutBlock.DividerRule("r1"),
            YunLayoutBlock.ActionRow(
                key = "row1",
                buttons = listOf(
                    YunLayoutBlock.ActionButtonItem("b1", "粘贴解析", "paste_resolve"),
                    YunLayoutBlock.ActionButtonItem("b2", "下载列表", "open_downloads"),
                ),
            ),
        )
        val serialized = YunUiThemeRegistry.serializeLayoutBlocks(blocks, cardTitle = "我的面板")
        val decodedNodes = YunUiThemeRegistry.parseRenderIr(serialized).getOrThrow()
        assertEquals(1, decodedNodes.size)

        val (title, reparsed) = YunUiThemeRegistry.parseLayoutBlocks(serialized)
        assertEquals("我的面板", title)
        assertEquals(blocks.size, reparsed.size)
        assertTrue(reparsed[2] is YunLayoutBlock.MetricKv)
        assertEquals(2, (reparsed[5] as YunLayoutBlock.ActionRow).buttons.size)
    }

    @Test
    fun dynamicColorBranchNeverFallsBackToHardcodedYunGetBlue() {
        val wallpaperPink = Color(0xFFC2185B)
        val dynamicScheme = lightColorScheme(primary = wallpaperPink)
        val defaultBlue = YunUiThemeRegistry.findPreset(YunUiThemeRegistry.DEFAULT_THEME_ID).light.accent

        // 动态色彩开启 + 标准对比度：必须直接使用系统壁纸动态方案，绝不回落云取蓝
        val resolvedStd = resolveAppColorScheme(
            colorMode = 0,
            dynamicColorEnabled = true,
            sdkInt = 34,
            contrastLevel = 0,
            isDark = false,
            uiStyle = AppUiStyle.MODERN,
            yunUiThemeId = YunUiThemeRegistry.DEFAULT_THEME_ID,
            customThemeJson = "",
            yunUiThemeOverride = null,
            seasonalSkin = SeasonalSkin.NONE,
            seedColor = 0xFF1E63E9L,
            dynamicSchemeProvider = { dynamicScheme },
            dynamicSeedProvider = { 0xFFC2185BL },
            seedSchemeBuilder = { seed, _, _ -> lightColorScheme(primary = Color(seed.toInt())) },
        )
        assertEquals(wallpaperPink, resolvedStd.primary)
        assertNotEquals(defaultBlue, resolvedStd.primary)

        // 动态色彩开启 + 中/高对比度：仍必须沿用动态壁纸种子色，不回落云取蓝
        val resolvedHighContrast = resolveAppColorScheme(
            colorMode = 0,
            dynamicColorEnabled = true,
            sdkInt = 34,
            contrastLevel = 2,
            isDark = false,
            uiStyle = AppUiStyle.CLASSIC,
            yunUiThemeId = YunUiThemeRegistry.CUSTOM_THEME_ID,
            customThemeJson = "",
            yunUiThemeOverride = null,
            seasonalSkin = SeasonalSkin.NONE,
            seedColor = 0xFF1E63E9L,
            dynamicSchemeProvider = { dynamicScheme },
            dynamicSeedProvider = { 0xFFC2185BL },
            seedSchemeBuilder = { seed, _, _ -> lightColorScheme(primary = Color(seed.toInt())) },
        )
        assertEquals(wallpaperPink, resolvedHighContrast.primary)
        assertNotEquals(defaultBlue, resolvedHighContrast.primary)

        // 静态皮肤 + 高对比度：保留所选皮肤色相，不再被硬编码云取蓝覆写
        val obsidianHigh = resolveAppColorScheme(
            colorMode = 1,
            dynamicColorEnabled = true,
            sdkInt = 34,
            contrastLevel = 2,
            isDark = false,
            uiStyle = AppUiStyle.MODERN,
            yunUiThemeId = "rune-obsidian",
            customThemeJson = "",
            yunUiThemeOverride = null,
            seasonalSkin = SeasonalSkin.NONE,
            seedColor = 0xFF1E63E9L,
            dynamicSchemeProvider = { dynamicScheme },
            dynamicSeedProvider = { 0xFFC2185BL },
            seedSchemeBuilder = { seed, _, _ -> lightColorScheme(primary = Color(seed.toInt())) },
        )
        assertNotEquals(primaryLightHighContrast, obsidianHigh.primary)
        assertTrue(obsidianHigh.primary.red > obsidianHigh.primary.blue)
    }

    @Test
    fun yunUiRenderIrPresetsDecodeThroughRealAar() {
        val quick = YunUiThemeRegistry.parseRenderIr(YunUiThemeRegistry.PRESET_QUICK_HUB_IR).getOrThrow()
        val status = YunUiThemeRegistry.parseRenderIr(YunUiThemeRegistry.PRESET_STATUS_CARD_IR).getOrThrow()
        val minimal = YunUiThemeRegistry.parseRenderIr(YunUiThemeRegistry.PRESET_MINIMAL_BAR_IR).getOrThrow()
        assertTrue(quick.isNotEmpty())
        assertTrue(status.isNotEmpty())
        assertTrue(minimal.isNotEmpty())
        assertTrue(YunUiThemeRegistry.parseRenderIr("not-json").isFailure)
    }

    @Test
    fun videoAccountStoreNormalizesAndMergesCookies() {
        val normalized = VideoAccountStore.normalizeCookie("Cookie: ttwid=abc;\nsessionid=xyz; ttwid=new_val")
        assertEquals("ttwid=new_val; sessionid=xyz", normalized)
        val merged = VideoAccountStore.mergeCookies("a=1; b=2", "b=3; c=4")
        assertEquals("a=1; b=3; c=4", merged)
        assertNotNull(VideoAccountStore.fromStorageKey("douyin"))
        assertNotNull(VideoAccountStore.fromStorageKey("xhs"))
        assertFalse(VideoAccountStore.webLoginUrl(com.yunget.app.data.network.video.VideoPlatform.DOUYIN).isBlank())
        assertTrue(VideoAccountStore.webLoginUrl(com.yunget.app.data.network.video.VideoPlatform.PIXIV).isBlank())
    }
}
