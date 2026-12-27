/*
 * YunX (云析) - A network drive share-link parser and high-speed downloader for Android.
 * Copyright (C) 2026 CYQawa
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package com.yunget.app.ui.theme

import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.yunget.app.data.prefs.SettingsRepository

/**
 * 主题与显示设置控制器（单例）：
 * - 内存中持有主题设置与「列表缩略图」这类纯显示开关（mutableStateOf），修改后 Compose 自动重组；
 * - 读写同时同步 SharedPreferences 持久化；
 * - 由 ComposeEmptyActivityTheme 初始化（幂等），确保任何入口（主界面/崩溃页）都能读到。
 */
object ThemeController {

    var showSettingDescriptions by mutableStateOf(false)
    var anonymousAnalyticsEnabled by mutableStateOf(true)
        private set

    var autoUiDensity by mutableStateOf(true)
        private set
    var uiFontScale by mutableStateOf(1f)
        private set
    var uiSpacingScale by mutableStateOf(0.95f)
        private set

    /** 0 = Expressive, 1 = standard, 2 = no custom motion. */
    var motionLevel by mutableStateOf(0)
        private set

    /** 0=经典界面，1=新版分组界面。 */
    var uiStyleMode by mutableStateOf(1)
        private set

    /** 深色模式：0=跟随系统，1=浅色，2=深色 */
    var darkMode by mutableStateOf(0)
        private set

    /** 主题色模式：0=动态色彩，1=默认蓝色，2=自定义种子色 */
    var colorMode by mutableStateOf(1)
        private set

    /** 自定义主题种子色（ARGB） */
    var seedColor by mutableStateOf(SettingsRepository.DEFAULT_SEED_COLOR)
        private set

    /** YunUI 0.7.0 活动主题 ID（yunget-3 / yunget-neutral / yunget-newyear / yunget-blue / rune-obsidian / editorial-ink / yunget-paper / custom） */
    var yunUiThemeId by mutableStateOf(YunUiThemeRegistry.DEFAULT_THEME_ID)
        private set

    /** 用户导入的自定义 YunUI 主题 JSON（与 YunUI Studio 互通） */
    var customYunUiThemeJson by mutableStateOf("")
        private set

    /** 是否在首页展示用户自定义 YunUI RenderIR 面板 */
    var customHomeSurfaceEnabled by mutableStateOf(false)
        private set

    /** 用户自定义首页 RenderIR JSON（由 yunui-compose-release.aar 原生渲染） */
    var customHomeSurfaceJson by mutableStateOf(YunUiThemeRegistry.PRESET_QUICK_HUB_IR)
        private set

    /**
     * 文件名显示方式：false=单行跑马灯滚动（默认），true=多行折行。
     *
     * ★ 本项由移植上游 `FileNameText`（云盘页/解析页/下载列表共用的文件名组件）而补入：
     *   组件按此开关决定单行跑马灯还是多行折行。
     */
    var fileNameMultiLine by mutableStateOf(false)
        private set

    /**
     * 列表缩略图：网盘/分享文件列表里给图片显示小图（默认开启）。
     * 关掉后列表行退回文件图标，**不发任何取图请求**（见 `ShareFileRow` / `FileThumbnail`）。
     */
    var cloudThumbnails by mutableStateOf(true)
        private set

    /** 自动识别剪贴板分享链接：关闭后不再读取剪贴板（默认开启） */
    var clipboardSuggestEnabled by mutableStateOf(true)
        private set

    /** 接受预发布版更新：检查更新时包含 GitHub Pre-release（默认关闭） */
    var acceptPrereleaseUpdate by mutableStateOf(false)
        private set

    /** 下载调试：开启后下载页长按任务可查看「调试信息」（默认关闭；关闭会清空全部调试日志） */
    var downloadDebug by mutableStateOf(false)
        private set

    private var initialized = false

    /** 从持久化存储加载（幂等；首次调用有效） */
    fun init(context: Context) {
        if (initialized) return
        val s = SettingsRepository(context)
        showSettingDescriptions = s.showSettingDescriptions
        anonymousAnalyticsEnabled = s.anonymousAnalyticsEnabled
        darkMode = s.darkMode
        colorMode = s.themeColorMode
        seedColor = s.themeSeedColor
        fileNameMultiLine = s.fileNameMultiLine
        cloudThumbnails = s.cloudThumbnails
        clipboardSuggestEnabled = s.clipboardSuggestEnabled
        acceptPrereleaseUpdate = s.acceptPrereleaseUpdate
        downloadDebug = s.downloadDebug
        contrastLevel = s.contrastLevel
        uiStyleMode = s.uiStyleMode.coerceIn(0, 1)
        motionLevel = context.getSharedPreferences("yunget_prefs", Context.MODE_PRIVATE)
            .getInt("ui_motion_level", 0).coerceIn(0, 2)
        val prefs = context.getSharedPreferences("yunget_prefs", Context.MODE_PRIVATE)
        autoUiDensity = prefs.getBoolean("ui_density_auto", true)
        uiFontScale = prefs.getFloat("ui_font_scale", 1f).coerceIn(0.85f, 1.10f)
        uiSpacingScale = prefs.getFloat("ui_spacing_scale", 0.95f).coerceIn(0.85f, 1.15f)
        yunUiThemeId = prefs.getString("yunui_theme_id", YunUiThemeRegistry.DEFAULT_THEME_ID)
            ?.takeIf { it.isNotBlank() } ?: YunUiThemeRegistry.DEFAULT_THEME_ID
        customYunUiThemeJson = prefs.getString("yunui_custom_theme_json", "").orEmpty()
        customHomeSurfaceEnabled = prefs.getBoolean("yunui_custom_home_enabled", false)
        customHomeSurfaceJson = prefs.getString("yunui_custom_home_ir_json", YunUiThemeRegistry.PRESET_QUICK_HUB_IR)
            ?.takeIf { it.isNotBlank() } ?: YunUiThemeRegistry.PRESET_QUICK_HUB_IR
        initialized = true
    }

    /** 设置深色模式并持久化 */
    fun setDarkMode(context: Context, value: Int) {
        darkMode = value.coerceIn(0, 2)
        SettingsRepository(context).darkMode = darkMode
        com.yunget.app.data.analytics.AnonymousAnalytics.track(
            "theme_changed",
            mapOf("theme" to when (darkMode) { 1 -> "light"; 2 -> "dark"; else -> "system" }),
        )
    }

    fun setUiStyleMode(context: Context, value: Int) {
        uiStyleMode = value.coerceIn(0, 1)
        SettingsRepository(context).uiStyleMode = uiStyleMode
        com.yunget.app.data.analytics.AnonymousAnalytics.track(
            "theme_changed",
            mapOf("ui_style" to if (uiStyleMode == 0) "classic" else "modern"),
        )
    }

    fun setShowSettingDescriptions(context: Context, value: Boolean) {
        showSettingDescriptions = value
        SettingsRepository(context).showSettingDescriptions = value
    }

    fun setAnonymousAnalyticsEnabled(context: Context, value: Boolean) {
        anonymousAnalyticsEnabled = value
        SettingsRepository(context).anonymousAnalyticsEnabled = value
        com.yunget.app.data.analytics.AnonymousAnalytics.setEnabled(context, value)
    }

    fun syncAnonymousAnalyticsState(value: Boolean) {
        anonymousAnalyticsEnabled = value
    }

    /** 设置主题色模式并持久化（0=动态 / 1=默认 / 2=自定义） */
    fun setColorMode(context: Context, value: Int) {
        colorMode = value.coerceIn(0, 2)
        SettingsRepository(context).themeColorMode = colorMode
    }

    /** 设置自定义种子色（自动切到自定义模式）并持久化 */
    fun setSeedColor(context: Context, argb: Long) {
        seedColor = argb
        colorMode = 2
        SettingsRepository(context).apply {
            themeSeedColor = argb
            themeColorMode = 2
        }
    }

    /** 设置文件名显示方式（false=跑马灯 / true=多行）并持久化 */
    fun setFileNameMultiLine(context: Context, value: Boolean) {
        fileNameMultiLine = value
        SettingsRepository(context).fileNameMultiLine = value
    }

    /** 设置列表缩略图开关并持久化（关掉后列表立刻退回文件图标） */
    fun setCloudThumbnails(context: Context, value: Boolean) {
        cloudThumbnails = value
        SettingsRepository(context).cloudThumbnails = value
    }

    /** 设置是否自动识别剪贴板分享链接并持久化 */
    fun setClipboardSuggestEnabled(context: Context, value: Boolean) {
        clipboardSuggestEnabled = value
        SettingsRepository(context).clipboardSuggestEnabled = value
    }

    /** 设置是否接受预发布版更新并持久化 */
    fun setAcceptPrereleaseUpdate(context: Context, value: Boolean) {
        acceptPrereleaseUpdate = value
        SettingsRepository(context).acceptPrereleaseUpdate = value
    }

    var contrastLevel by mutableStateOf(0)
        private set

    fun setContrastLevel(context: Context, value: Int) {
        contrastLevel = value.coerceIn(0, 2)
        SettingsRepository(context).contrastLevel = contrastLevel
    }

    fun setMotionLevel(context: Context, value: Int) {
        motionLevel = value.coerceIn(0, 2)
        context.getSharedPreferences("yunget_prefs", Context.MODE_PRIVATE)
            .edit().putInt("ui_motion_level", motionLevel).apply()
    }

    fun setAutoUiDensity(context: Context, value: Boolean) {
        autoUiDensity = value
        context.getSharedPreferences("yunget_prefs", Context.MODE_PRIVATE)
            .edit().putBoolean("ui_density_auto", value).apply()
    }

    fun setUiFontScale(context: Context, value: Float) {
        uiFontScale = value.coerceIn(0.85f, 1.10f)
        context.getSharedPreferences("yunget_prefs", Context.MODE_PRIVATE)
            .edit().putFloat("ui_font_scale", uiFontScale).apply()
    }

    fun setUiSpacingScale(context: Context, value: Float) {
        uiSpacingScale = value.coerceIn(0.85f, 1.15f)
        context.getSharedPreferences("yunget_prefs", Context.MODE_PRIVATE)
            .edit().putFloat("ui_spacing_scale", uiSpacingScale).apply()
    }

    /** 切换 YunUI 皮肤（自动切回预设主题色模式使其立即生效） */
    fun setYunUiTheme(context: Context, themeId: String) {
        val clean = themeId.trim().ifBlank { YunUiThemeRegistry.DEFAULT_THEME_ID }
        yunUiThemeId = clean
        colorMode = 1
        SettingsRepository(context).themeColorMode = 1
        context.getSharedPreferences("yunget_prefs", Context.MODE_PRIVATE)
            .edit().putString("yunui_theme_id", clean).apply()
        com.yunget.app.data.analytics.AnonymousAnalytics.track(
            "theme_changed",
            mapOf("yunui_theme" to clean),
        )
    }

    /** 校验并应用用户自定义 YunUI 主题 JSON */
    fun importCustomYunUiThemeJson(context: Context, rawJson: String): Result<YunUiThemePreset> {
        val parsed = YunUiThemeRegistry.parseCustomThemeJson(rawJson)
        if (parsed.isSuccess) {
            customYunUiThemeJson = rawJson.trim()
            yunUiThemeId = YunUiThemeRegistry.CUSTOM_THEME_ID
            colorMode = 1
            SettingsRepository(context).themeColorMode = 1
            context.getSharedPreferences("yunget_prefs", Context.MODE_PRIVATE)
                .edit()
                .putString("yunui_custom_theme_json", customYunUiThemeJson)
                .putString("yunui_theme_id", yunUiThemeId)
                .apply()
        }
        return parsed
    }

    fun setCustomHomeSurfaceEnabled(context: Context, enabled: Boolean) {
        customHomeSurfaceEnabled = enabled
        context.getSharedPreferences("yunget_prefs", Context.MODE_PRIVATE)
            .edit().putBoolean("yunui_custom_home_enabled", enabled).apply()
    }

    fun setCustomHomeSurfaceJson(context: Context, rawJson: String): Result<Int> {
        val parsed = YunUiThemeRegistry.parseRenderIr(rawJson)
        return parsed.map { nodes ->
            customHomeSurfaceJson = rawJson.trim()
            customHomeSurfaceEnabled = true
            context.getSharedPreferences("yunget_prefs", Context.MODE_PRIVATE)
                .edit()
                .putString("yunui_custom_home_ir_json", customHomeSurfaceJson)
                .putBoolean("yunui_custom_home_enabled", true)
                .apply()
            nodes.size
        }
    }
}
