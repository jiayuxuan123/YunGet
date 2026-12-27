package com.yunget.app.ui.theme

import com.yunget.app.data.account.VideoAccountStore
import com.yunget.app.data.update.UpdateChecker
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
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
    fun yunUiRenderIrPresetsDecodeThroughRealAar() {
        val quick = YunUiThemeRegistry.parseRenderIr(YunUiThemeRegistry.PRESET_QUICK_HUB_IR).getOrThrow()
        val status = YunUiThemeRegistry.parseRenderIr(YunUiThemeRegistry.PRESET_STATUS_CARD_IR).getOrThrow()
        assertTrue(quick.isNotEmpty())
        assertTrue(status.isNotEmpty())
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
