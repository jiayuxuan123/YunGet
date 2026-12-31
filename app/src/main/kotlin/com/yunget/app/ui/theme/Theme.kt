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

import android.app.Activity
import android.os.Build
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.animation.core.snap
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialExpressiveTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.MotionScheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.lightColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.Typography
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.remember
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.google.android.material.color.utilities.Hct
import com.google.android.material.color.utilities.SchemeNeutral
import com.google.android.material.color.utilities.SchemeTonalSpot

private val mediumContrastLightColorScheme = lightColorScheme(
    primary = primaryLightMediumContrast,
    onPrimary = onPrimaryLightMediumContrast,
    primaryContainer = primaryContainerLightMediumContrast,
    onPrimaryContainer = onPrimaryContainerLightMediumContrast,
    secondary = secondaryLightMediumContrast,
    onSecondary = onSecondaryLightMediumContrast,
    secondaryContainer = secondaryContainerLightMediumContrast,
    onSecondaryContainer = onSecondaryContainerLightMediumContrast,
    tertiary = tertiaryLightMediumContrast,
    onTertiary = onTertiaryLightMediumContrast,
    tertiaryContainer = tertiaryContainerLightMediumContrast,
    onTertiaryContainer = onTertiaryContainerLightMediumContrast,
    error = errorLightMediumContrast,
    onError = onErrorLightMediumContrast,
    errorContainer = errorContainerLightMediumContrast,
    onErrorContainer = onErrorContainerLightMediumContrast,
    background = backgroundLightMediumContrast,
    onBackground = onBackgroundLightMediumContrast,
    surface = surfaceLightMediumContrast,
    onSurface = onSurfaceLightMediumContrast,
    surfaceVariant = surfaceVariantLightMediumContrast,
    onSurfaceVariant = onSurfaceVariantLightMediumContrast,
    outline = outlineLightMediumContrast,
    outlineVariant = outlineVariantLightMediumContrast,
    scrim = scrimLightMediumContrast,
    inverseSurface = inverseSurfaceLightMediumContrast,
    inverseOnSurface = inverseOnSurfaceLightMediumContrast,
    inversePrimary = inversePrimaryLightMediumContrast,
    surfaceDim = surfaceDimLightMediumContrast,
    surfaceBright = surfaceBrightLightMediumContrast,
    surfaceContainerLowest = surfaceContainerLowestLightMediumContrast,
    surfaceContainerLow = surfaceContainerLowLightMediumContrast,
    surfaceContainer = surfaceContainerLightMediumContrast,
    surfaceContainerHigh = surfaceContainerHighLightMediumContrast,
    surfaceContainerHighest = surfaceContainerHighestLightMediumContrast,
)

private val highContrastLightColorScheme = lightColorScheme(
    primary = primaryLightHighContrast,
    onPrimary = onPrimaryLightHighContrast,
    primaryContainer = primaryContainerLightHighContrast,
    onPrimaryContainer = onPrimaryContainerLightHighContrast,
    secondary = secondaryLightHighContrast,
    onSecondary = onSecondaryLightHighContrast,
    secondaryContainer = secondaryContainerLightHighContrast,
    onSecondaryContainer = onSecondaryContainerLightHighContrast,
    tertiary = tertiaryLightHighContrast,
    onTertiary = onTertiaryLightHighContrast,
    tertiaryContainer = tertiaryContainerLightHighContrast,
    onTertiaryContainer = onTertiaryContainerLightHighContrast,
    error = errorLightHighContrast,
    onError = onErrorLightHighContrast,
    errorContainer = errorContainerLightHighContrast,
    onErrorContainer = onErrorContainerLightHighContrast,
    background = backgroundLightHighContrast,
    onBackground = onBackgroundLightHighContrast,
    surface = surfaceLightHighContrast,
    onSurface = onSurfaceLightHighContrast,
    surfaceVariant = surfaceVariantLightHighContrast,
    onSurfaceVariant = onSurfaceVariantLightHighContrast,
    outline = outlineLightHighContrast,
    outlineVariant = outlineVariantLightHighContrast,
    scrim = scrimLightHighContrast,
    inverseSurface = inverseSurfaceLightHighContrast,
    inverseOnSurface = inverseOnSurfaceLightHighContrast,
    inversePrimary = inversePrimaryLightHighContrast,
    surfaceDim = surfaceDimLightHighContrast,
    surfaceBright = surfaceBrightLightHighContrast,
    surfaceContainerLowest = surfaceContainerLowestLightHighContrast,
    surfaceContainerLow = surfaceContainerLowLightHighContrast,
    surfaceContainer = surfaceContainerLightHighContrast,
    surfaceContainerHigh = surfaceContainerHighLightHighContrast,
    surfaceContainerHighest = surfaceContainerHighestLightHighContrast,
)

private val mediumContrastDarkColorScheme = darkColorScheme(
    primary = primaryDarkMediumContrast,
    onPrimary = onPrimaryDarkMediumContrast,
    primaryContainer = primaryContainerDarkMediumContrast,
    onPrimaryContainer = onPrimaryContainerDarkMediumContrast,
    secondary = secondaryDarkMediumContrast,
    onSecondary = onSecondaryDarkMediumContrast,
    secondaryContainer = secondaryContainerDarkMediumContrast,
    onSecondaryContainer = onSecondaryContainerDarkMediumContrast,
    tertiary = tertiaryDarkMediumContrast,
    onTertiary = onTertiaryDarkMediumContrast,
    tertiaryContainer = tertiaryContainerDarkMediumContrast,
    onTertiaryContainer = onTertiaryContainerDarkMediumContrast,
    error = errorDarkMediumContrast,
    onError = onErrorDarkMediumContrast,
    errorContainer = errorContainerDarkMediumContrast,
    onErrorContainer = onErrorContainerDarkMediumContrast,
    background = backgroundDarkMediumContrast,
    onBackground = onBackgroundDarkMediumContrast,
    surface = surfaceDarkMediumContrast,
    onSurface = onSurfaceDarkMediumContrast,
    surfaceVariant = surfaceVariantDarkMediumContrast,
    onSurfaceVariant = onSurfaceVariantDarkMediumContrast,
    outline = outlineDarkMediumContrast,
    outlineVariant = outlineVariantDarkMediumContrast,
    scrim = scrimDarkMediumContrast,
    inverseSurface = inverseSurfaceDarkMediumContrast,
    inverseOnSurface = inverseOnSurfaceDarkMediumContrast,
    inversePrimary = inversePrimaryDarkMediumContrast,
    surfaceDim = surfaceDimDarkMediumContrast,
    surfaceBright = surfaceBrightDarkMediumContrast,
    surfaceContainerLowest = surfaceContainerLowestDarkMediumContrast,
    surfaceContainerLow = surfaceContainerLowDarkMediumContrast,
    surfaceContainer = surfaceContainerDarkMediumContrast,
    surfaceContainerHigh = surfaceContainerHighDarkMediumContrast,
    surfaceContainerHighest = surfaceContainerHighestDarkMediumContrast,
)

private val highContrastDarkColorScheme = darkColorScheme(
    primary = primaryDarkHighContrast,
    onPrimary = onPrimaryDarkHighContrast,
    primaryContainer = primaryContainerDarkHighContrast,
    onPrimaryContainer = onPrimaryContainerDarkHighContrast,
    secondary = secondaryDarkHighContrast,
    onSecondary = onSecondaryDarkHighContrast,
    secondaryContainer = secondaryContainerDarkHighContrast,
    onSecondaryContainer = onSecondaryContainerDarkHighContrast,
    tertiary = tertiaryDarkHighContrast,
    onTertiary = onTertiaryDarkHighContrast,
    tertiaryContainer = tertiaryContainerDarkHighContrast,
    onTertiaryContainer = onTertiaryContainerDarkHighContrast,
    error = errorDarkHighContrast,
    onError = onErrorDarkHighContrast,
    errorContainer = errorContainerDarkHighContrast,
    onErrorContainer = onErrorContainerDarkHighContrast,
    background = backgroundDarkHighContrast,
    onBackground = onBackgroundDarkHighContrast,
    surface = surfaceDarkHighContrast,
    onSurface = onSurfaceDarkHighContrast,
    surfaceVariant = surfaceVariantDarkHighContrast,
    onSurfaceVariant = onSurfaceVariantDarkHighContrast,
    outline = outlineDarkHighContrast,
    outlineVariant = outlineVariantDarkHighContrast,
    scrim = scrimDarkHighContrast,
    inverseSurface = inverseSurfaceDarkHighContrast,
    inverseOnSurface = inverseOnSurfaceDarkHighContrast,
    inversePrimary = inversePrimaryDarkHighContrast,
    surfaceDim = surfaceDimDarkHighContrast,
    surfaceBright = surfaceBrightDarkHighContrast,
    surfaceContainerLowest = surfaceContainerLowestDarkHighContrast,
    surfaceContainerLow = surfaceContainerLowDarkHighContrast,
    surfaceContainer = surfaceContainerDarkHighContrast,
    surfaceContainerHigh = surfaceContainerHighDarkHighContrast,
    surfaceContainerHighest = surfaceContainerHighestDarkHighContrast,
)

/**
 * 列表组外圈圆角：与下面 Shapes.large 共用同一个值，避免两处各写一份走样。
 */
private val CornerLarge = 16.dp

/**
 * M3 Expressive 圆角刻度。
 * 比经典 M3 多出 largeIncreased / extraLargeIncreased / extraExtraLarge 三档（20 / 32 / 48dp）：
 * Expressive 组件（工具栏、FAB 菜单、底部面板、按钮组…）默认取这三档，容器越大圆角越明显。
 * 本项目此前完全没定制过 Shapes，这里直接把整套刻度按 Expressive 规范钉死，避免各组件回落到经典刻度。
 */
private val ExpressiveShapes = Shapes(
    extraSmall = RoundedCornerShape(4.dp),
    small = RoundedCornerShape(8.dp),
    medium = RoundedCornerShape(12.dp),
    large = RoundedCornerShape(CornerLarge),
    largeIncreased = RoundedCornerShape(20.dp),
    extraLarge = RoundedCornerShape(24.dp),
    extraLargeIncreased = RoundedCornerShape(24.dp),
    extraExtraLarge = RoundedCornerShape(28.dp)
)

private val ClassicShapes = Shapes(
    extraSmall = RoundedCornerShape(4.dp),
    small = RoundedCornerShape(8.dp),
    medium = RoundedCornerShape(12.dp),
    large = RoundedCornerShape(16.dp),
    extraLarge = RoundedCornerShape(24.dp),
)

/** 列表组内的位置：决定这一项该用分段圆角里的哪一档 */
internal enum class ListGroupPos { FIRST, MIDDLE, LAST, SINGLE }

/** 组内衔接处的内圆角：刻意很小，相邻两项拼在一起时不会出现明显缺口 */
private val ListGroupInnerCorner = 2.dp

/**
 * 列表组内相邻两项之间的间距（发丝缝）。
 * 太小（1dp）会连成一片、看不出行与行的分界；太大就不像"一组"了 —— 想调组内间距只改这一处。
 */
internal val ListGroupGap = 3.dp

/**
 * 列表组分段圆角：让一组首尾相接的列表项看起来是「一整块」。
 *
 * 规则：首项只圆上两角、末项只圆下两角（都用 16dp 外圈圆角），中间项只留 2dp 内圆角。
 * 调用方需保证组内各项之间几乎没有间距（约定留 1dp 发丝缝）——留大间距的话
 * 中间项的小圆角会各自露出来，看着像一堆没对齐的卡片而不是一个列表组。
 */
internal fun listGroupShape(pos: ListGroupPos): RoundedCornerShape {
    val outer = ThemeController.yunUiStyle.cardRadiusDp.coerceIn(0f, 28f).dp
    val top = if (pos == ListGroupPos.FIRST || pos == ListGroupPos.SINGLE) outer else ListGroupInnerCorner
    val bottom = if (pos == ListGroupPos.LAST || pos == ListGroupPos.SINGLE) outer else ListGroupInnerCorner
    return RoundedCornerShape(topStart = top, topEnd = top, bottomEnd = bottom, bottomStart = bottom)
}

/** 按下标取列表组圆角：LazyColumn（itemsIndexed）等能拿到 index/count 的列表直接调用 */
internal fun listGroupShape(index: Int, count: Int): RoundedCornerShape = listGroupShape(
    when {
        count <= 1 -> ListGroupPos.SINGLE
        index <= 0 -> ListGroupPos.FIRST
        index >= count - 1 -> ListGroupPos.LAST
        else -> ListGroupPos.MIDDLE
    }
)

/**
 * 全局动效方案（弹簧物理：位移/尺寸用 spatial，透明度/颜色用 effects）。
 * 低端机掉帧或想更克制时，换成 MotionScheme.standard() 即可，这是全局唯一开关。
 *
 * ★ 刻意声明为 internal 顶层属性（而非私有）：`ui/theme/Motion.kt` 里的
 *   spatialDefault/effectsDefault 等顶层函数也用它，从而保证「组件内部动效」与
 *   「页面自定义动效」用的是同一个 scheme；只有一处可改。
 */
private val yunUiMotion = object : MotionScheme {
    override fun <T> defaultSpatialSpec(): FiniteAnimationSpec<T> = com.yunget.ui.theme.YunGetSprings.snappy()
    override fun <T> fastSpatialSpec(): FiniteAnimationSpec<T> = com.yunget.ui.theme.YunGetSprings.tactile()
    override fun <T> slowSpatialSpec(): FiniteAnimationSpec<T> = com.yunget.ui.theme.YunGetSprings.smooth()
    override fun <T> defaultEffectsSpec(): FiniteAnimationSpec<T> = com.yunget.ui.theme.YunGetSprings.smooth()
    override fun <T> fastEffectsSpec(): FiniteAnimationSpec<T> = com.yunget.ui.theme.YunGetSprings.snappy()
    override fun <T> slowEffectsSpec(): FiniteAnimationSpec<T> = com.yunget.ui.theme.YunGetSprings.gentle()
}
private val standardMotion = MotionScheme.standard()
private val instantMotion = object : MotionScheme {
    override fun <T> defaultSpatialSpec(): FiniteAnimationSpec<T> = snap()
    override fun <T> fastSpatialSpec(): FiniteAnimationSpec<T> = snap()
    override fun <T> slowSpatialSpec(): FiniteAnimationSpec<T> = snap()
    override fun <T> defaultEffectsSpec(): FiniteAnimationSpec<T> = snap()
    override fun <T> fastEffectsSpec(): FiniteAnimationSpec<T> = snap()
    override fun <T> slowEffectsSpec(): FiniteAnimationSpec<T> = snap()
}
internal val AppMotionScheme: MotionScheme
    get() = when (ThemeController.motionLevel) {
        1 -> standardMotion
        2 -> instantMotion
        else -> yunUiMotion
    }

@Composable
fun ComposeEmptyActivityTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    dynamicColor: Boolean = true,
    uiStyleOverride: AppUiStyle? = null,
    showDescriptionsOverride: Boolean? = null,
    yunUiThemeOverride: String? = null,
    seasonalSkinOverride: SeasonalSkin? = null,
    content: @Composable () -> Unit
) {
    val context = LocalContext.current
    val configuration = LocalConfiguration.current
    // 主题设置由 ThemeController 内存状态驱动（首次从 SharedPreferences 加载）
    val inspecting = LocalInspectionMode.current
    if (!inspecting) ThemeController.init(context)
    // 深色模式：0=跟随系统，1=浅色，2=深色
    val isDark = if (inspecting) darkTheme else when (ThemeController.darkMode) {
        1 -> false
        2 -> true
        else -> darkTheme
    }
    val uiStyle = uiStyleOverride ?: if (ThemeController.uiStyleMode == 0) {
        AppUiStyle.CLASSIC
    } else {
        AppUiStyle.MODERN
    }
    val activeSeasonalSkin = if (com.yunget.app.StartupRecoveryPolicy.ISOLATE_SEASONAL_THEME) {
        SeasonalSkin.NONE
    } else {
        SeasonalThemeGate.resolveActiveSkin(override = seasonalSkinOverride)
    }
    // 实时采样系统动态取色种子，确保系统壁纸 / Monet 主题切换时立即刷新缓存而不停留在旧色或云取蓝
    val dynamicAccentKey = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S && !inspecting) {
        runCatching { context.getColor(android.R.color.system_accent1_500) }.getOrDefault(0)
    } else 0
    val dynamicActive = dynamicColor && !inspecting &&
        ThemeController.colorMode == 0 && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S
    val resolvedDynamicScheme = if (dynamicActive && ThemeController.contrastLevel == 0) {
        remember(context, configuration, dynamicAccentKey, isDark) {
            if (isDark) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
        }
    } else null
    val resolvedSeedScheme = when {
        ThemeController.colorMode == 2 -> seedColorScheme(
            seedArgb = ThemeController.seedColor,
            dark = isDark,
            contrast = ThemeController.contrastLevel,
        )
        dynamicActive && ThemeController.contrastLevel != 0 -> {
            val seed = if (dynamicAccentKey != 0) {
                dynamicAccentKey.toLong() and 0xFFFFFFFFL
            } else {
                val dyn = if (isDark) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
                dyn.primary.toArgb().toLong() and 0xFFFFFFFFL
            }
            seedColorScheme(seed, isDark, ThemeController.contrastLevel)
        }
        else -> null
    }
    val colorScheme = resolveAppColorScheme(
        colorMode = ThemeController.colorMode,
        dynamicColorEnabled = dynamicColor && !inspecting,
        sdkInt = Build.VERSION.SDK_INT,
        contrastLevel = ThemeController.contrastLevel,
        isDark = isDark,
        uiStyle = uiStyle,
        yunUiThemeId = ThemeController.yunUiThemeId,
        customThemeJson = ThemeController.customYunUiThemeJson,
        yunUiThemeOverride = yunUiThemeOverride,
        seasonalSkin = activeSeasonalSkin,
        seedColor = ThemeController.seedColor,
        dynamicSchemeProvider = { dark ->
            resolvedDynamicScheme ?: if (dark) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
        },
        dynamicSeedProvider = { dark ->
            if (dynamicAccentKey != 0) {
                dynamicAccentKey.toLong() and 0xFFFFFFFFL
            } else {
                val dyn = if (dark) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
                dyn.primary.toArgb().toLong() and 0xFFFFFFFFL
            }
        },
        seedSchemeBuilder = { seed, dark, contrast ->
            resolvedSeedScheme ?: buildSeedColorScheme(seed, dark, contrast)
        },
    )


    // Material 3 Expressive 主题入口：一次性注入 colorScheme / motionScheme / shapes / typography，
    // 并置 LocalUsingExpressiveTheme=true —— 所有 M3 组件据此切换到 Expressive 形态
    // （尺寸、圆角、形变、弹簧动效），无需逐个组件改造。
    // 颜色部分完全遵循动态取色 / 种子色 / YunUI 皮肤 / 对比度方案，绝不回落云取蓝。
    val activeYunUiStyle = ThemeController.yunUiStyle.normalized()
    val activePalette = remember(
        colorScheme,
        dynamicActive,
        ThemeController.colorMode,
        yunUiThemeOverride,
        ThemeController.yunUiThemeId,
        ThemeController.customYunUiThemeJson,
        activeSeasonalSkin,
        isDark,
    ) {
        if (activeSeasonalSkin != SeasonalSkin.NONE || dynamicActive || ThemeController.colorMode == 2) {
            YunUiThemeRegistry.paletteFromColorScheme(colorScheme, isDark)
        } else {
            val base = YunUiThemeRegistry.resolvePalette(
                themeId = yunUiThemeOverride ?: ThemeController.yunUiThemeId,
                customThemeJson = ThemeController.customYunUiThemeJson,
                dark = isDark,
            )
            YunUiThemeRegistry.applyContrastLevel(base, isDark, ThemeController.contrastLevel)
        }
    }
    val dynamicShapes = remember(activeYunUiStyle.cardRadiusDp, activeYunUiStyle.buttonRadiusDp) {
        buildYunUiShapes(activeYunUiStyle)
    }
    val autoDensity = remember(configuration.screenWidthDp, configuration.screenHeightDp) {
        autoUiDensity(configuration.screenWidthDp, configuration.screenHeightDp)
    }
    val fontScale = when {
        uiStyle == AppUiStyle.CLASSIC -> 1f
        ThemeController.autoUiDensity -> autoDensity.fontScale
        else -> ThemeController.uiFontScale
    }
    val spacingScale = when {
        uiStyle == AppUiStyle.CLASSIC -> 1f
        ThemeController.autoUiDensity -> autoDensity.spacingScale
        else -> ThemeController.uiSpacingScale
    }
    val appTypography = remember(uiStyle, fontScale) {
        if (uiStyle == AppUiStyle.CLASSIC) buildClassicTypography()
        else buildAppTypography(fontScale)
    }
    CompositionLocalProvider(
        LocalUiMetrics provides UiMetrics(fontScale, spacingScale),
        LocalAppUiStyle provides uiStyle,
        LocalSeasonalSkin provides activeSeasonalSkin,
        LocalShowSettingDescriptions provides (showDescriptionsOverride ?: ThemeController.showSettingDescriptions),
        LocalYunUiStyle provides activeYunUiStyle,
        LocalYunUiPalette provides activePalette,
    ) {
        if (uiStyle == AppUiStyle.CLASSIC) {
            MaterialTheme(
                colorScheme = colorScheme,
                shapes = ClassicShapes,
                typography = appTypography,
                content = content,
            )
        } else {
            MaterialExpressiveTheme(
                colorScheme = colorScheme,
                motionScheme = AppMotionScheme,
                shapes = dynamicShapes,
                typography = appTypography,
                content = content
            )
        }
    }
}

/**
 * 全局 ColorScheme 统一路由（纯函数，可直接 JVM 单测验证）：
 * 1. 节日限定皮肤优先；
 * 2. 动态色彩（`colorMode == 0` 且 Android 12+）真实读取系统壁纸色板，绝不回落硬编码云取蓝；
 * 3. 自定义种子色（`colorMode == 2`）按种子色 + 对比度生成；
 * 4. 静态 YunUI 皮肤 / 自定义主题（含中等/高对比度）在保留当前皮肤色相的前提下提升对比度。
 */
internal fun resolveAppColorScheme(
    colorMode: Int,
    dynamicColorEnabled: Boolean,
    sdkInt: Int,
    contrastLevel: Int,
    isDark: Boolean,
    uiStyle: AppUiStyle,
    yunUiThemeId: String,
    customThemeJson: String,
    yunUiThemeOverride: String?,
    seasonalSkin: SeasonalSkin,
    seedColor: Long,
    dynamicSchemeProvider: (Boolean) -> androidx.compose.material3.ColorScheme,
    dynamicSeedProvider: (Boolean) -> Long,
    seedSchemeBuilder: (Long, Boolean, Int) -> androidx.compose.material3.ColorScheme = ::buildSeedColorScheme,
): androidx.compose.material3.ColorScheme {
    if (seasonalSkin == SeasonalSkin.NEW_YEAR_DAY) {
        return if (isDark) NewYearDayFestiveTokens.DarkColorScheme else NewYearDayFestiveTokens.LightColorScheme
    }
    if (seasonalSkin == SeasonalSkin.NEW_YEAR) {
        return if (isDark) NewYearFestiveTokens.DarkColorScheme else NewYearFestiveTokens.LightColorScheme
    }
    if (yunUiThemeOverride != null) {
        val preset = YunUiThemeRegistry.resolveActivePreset(yunUiThemeOverride, customThemeJson)
        val light = YunUiThemeRegistry.applyContrastLevel(preset.light, dark = false, contrastLevel = contrastLevel)
        val dark = YunUiThemeRegistry.applyContrastLevel(preset.dark, dark = true, contrastLevel = contrastLevel)
        return YunUiThemeRegistry.paletteToColorScheme(light, dark, isDark = isDark)
    }
    if (dynamicColorEnabled && colorMode == 0 && sdkInt >= Build.VERSION_CODES.S) {
        return if (contrastLevel == 0) {
            dynamicSchemeProvider(isDark)
        } else {
            seedSchemeBuilder(dynamicSeedProvider(isDark), isDark, contrastLevel)
        }
    }
    if (colorMode == 2) {
        return seedSchemeBuilder(seedColor, isDark, contrastLevel)
    }
    if (uiStyle == AppUiStyle.CLASSIC && yunUiThemeId == YunUiThemeRegistry.DEFAULT_THEME_ID) {
        return com.yunget.app.ui.classic.classicColorScheme(isDark, contrastLevel)
    }
    val preset = YunUiThemeRegistry.resolveActivePreset(yunUiThemeId, customThemeJson)
    val light = YunUiThemeRegistry.applyContrastLevel(preset.light, dark = false, contrastLevel = contrastLevel)
    val dark = YunUiThemeRegistry.applyContrastLevel(preset.dark, dark = true, contrastLevel = contrastLevel)
    return YunUiThemeRegistry.paletteToColorScheme(light, dark, isDark = isDark)
}

internal fun buildSeedColorScheme(seedArgb: Long, dark: Boolean, contrast: Int = 0): androidx.compose.material3.ColorScheme {
    val contrastValue = when (contrast) {
        1 -> 0.5
        2 -> 1.0
        else -> 0.0
    }
    val scheme = SchemeTonalSpot(Hct.fromInt(seedArgb.toInt()), dark, contrastValue)
    val neutral = SchemeNeutral(Hct.fromInt(seedArgb.toInt()), dark, contrastValue)
    return if (dark) darkColorScheme(
        primary = Color(scheme.primary),
        onPrimary = Color(scheme.onPrimary),
        primaryContainer = Color(scheme.primaryContainer),
        onPrimaryContainer = Color(scheme.onPrimaryContainer),
        secondary = Color(scheme.secondary),
        onSecondary = Color(scheme.onSecondary),
        secondaryContainer = Color(scheme.secondaryContainer),
        onSecondaryContainer = Color(scheme.onSecondaryContainer),
        tertiary = Color(scheme.tertiary),
        onTertiary = Color(scheme.onTertiary),
        tertiaryContainer = Color(scheme.tertiaryContainer),
        onTertiaryContainer = Color(scheme.onTertiaryContainer),
        error = Color(scheme.error),
        onError = Color(scheme.onError),
        errorContainer = Color(scheme.errorContainer),
        onErrorContainer = Color(scheme.onErrorContainer),
        background = Color(neutral.background),
        onBackground = Color(neutral.onBackground),
        surface = Color(neutral.surface),
        onSurface = Color(neutral.onSurface),
        surfaceVariant = Color(neutral.surfaceVariant),
        onSurfaceVariant = Color(neutral.onSurfaceVariant),
        outline = Color(neutral.outline),
        outlineVariant = Color(neutral.outlineVariant),
        scrim = Color(neutral.scrim),
        inverseSurface = Color(neutral.inverseSurface),
        inverseOnSurface = Color(neutral.inverseOnSurface),
        inversePrimary = Color(scheme.inversePrimary),
        surfaceDim = Color(neutral.surfaceDim),
        surfaceBright = Color(neutral.surfaceBright),
        surfaceContainerLowest = Color(neutral.surfaceContainerLowest),
        surfaceContainerLow = Color(neutral.surfaceContainerLow),
        surfaceContainer = Color(neutral.surfaceContainer),
        surfaceContainerHigh = Color(neutral.surfaceContainerHigh),
        surfaceContainerHighest = Color(neutral.surfaceContainerHighest),
    ) else lightColorScheme(
        primary = Color(scheme.primary),
        onPrimary = Color(scheme.onPrimary),
        primaryContainer = Color(scheme.primaryContainer),
        onPrimaryContainer = Color(scheme.onPrimaryContainer),
        secondary = Color(scheme.secondary),
        onSecondary = Color(scheme.onSecondary),
        secondaryContainer = Color(scheme.secondaryContainer),
        onSecondaryContainer = Color(scheme.onSecondaryContainer),
        tertiary = Color(scheme.tertiary),
        onTertiary = Color(scheme.onTertiary),
        tertiaryContainer = Color(scheme.tertiaryContainer),
        onTertiaryContainer = Color(scheme.onTertiaryContainer),
        error = Color(scheme.error),
        onError = Color(scheme.onError),
        errorContainer = Color(scheme.errorContainer),
        onErrorContainer = Color(scheme.onErrorContainer),
        background = Color(neutral.background),
        onBackground = Color(neutral.onBackground),
        surface = Color(neutral.surface),
        onSurface = Color(neutral.onSurface),
        surfaceVariant = Color(neutral.surfaceVariant),
        onSurfaceVariant = Color(neutral.onSurfaceVariant),
        outline = Color(neutral.outline),
        outlineVariant = Color(neutral.outlineVariant),
        scrim = Color(neutral.scrim),
        inverseSurface = Color(neutral.inverseSurface),
        inverseOnSurface = Color(neutral.inverseOnSurface),
        inversePrimary = Color(scheme.inversePrimary),
        surfaceDim = Color(neutral.surfaceDim),
        surfaceBright = Color(neutral.surfaceBright),
        surfaceContainerLowest = Color(neutral.surfaceContainerLowest),
        surfaceContainerLow = Color(neutral.surfaceContainerLow),
        surfaceContainer = Color(neutral.surfaceContainer),
        surfaceContainerHigh = Color(neutral.surfaceContainerHigh),
        surfaceContainerHighest = Color(neutral.surfaceContainerHighest),
    )
}

@Composable
private fun seedColorScheme(seedArgb: Long, dark: Boolean, contrast: Int = 0): androidx.compose.material3.ColorScheme =
    remember(seedArgb, dark, contrast) { buildSeedColorScheme(seedArgb, dark, contrast) }
