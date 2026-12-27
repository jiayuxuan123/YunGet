package com.yunget.app.ui.theme

import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.LinearWavyProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.NavigationRail
import androidx.compose.material3.NavigationRailItem
import androidx.compose.material3.NavigationRailItemDefaults
import androidx.compose.material3.Shapes
import androidx.compose.material3.Text
import androidx.compose.material3.VerticalDivider
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.yunget.app.ui.navigation.MainTab

/** 根据 [YunUiStyleSpec] 动态构建全局 Material 3 [Shapes]。 */
fun buildYunUiShapes(style: YunUiStyleSpec): Shapes {
    val s = style.normalized()
    val cardR = s.cardRadiusDp
    val btnR = s.buttonRadiusDp
    return Shapes(
        extraSmall = RoundedCornerShape((btnR * 0.33f).coerceIn(0f, 8f).dp),
        small = RoundedCornerShape((btnR * 0.67f).coerceIn(0f, 16f).dp),
        medium = RoundedCornerShape(btnR.dp),
        large = RoundedCornerShape(cardR.dp),
        largeIncreased = RoundedCornerShape((cardR + 4f).coerceIn(0f, 32f).dp),
        extraLarge = RoundedCornerShape((cardR + 8f).coerceIn(0f, 36f).dp),
        extraLargeIncreased = RoundedCornerShape((cardR + 8f).coerceIn(0f, 36f).dp),
        extraExtraLarge = RoundedCornerShape((cardR + 12f).coerceIn(0f, 40f).dp),
    )
}

@Composable
fun yunUiCardShape(style: YunUiStyleSpec = LocalYunUiStyle.current): RoundedCornerShape =
    RoundedCornerShape(style.cardRadiusDp.coerceIn(0f, 28f).dp)

@Composable
fun yunUiButtonShape(style: YunUiStyleSpec = LocalYunUiStyle.current): RoundedCornerShape =
    RoundedCornerShape(style.buttonRadiusDp.coerceIn(0f, 24f).dp)

@Composable
fun yunUiCardContainerColor(
    style: YunUiStyleSpec = LocalYunUiStyle.current,
    colors: ColorScheme = MaterialTheme.colorScheme,
): Color {
    val dark = colors.background.luminance() < 0.5f
    return when (style.cardStyle) {
        YunUiStyleSpec.CARD_STYLE_OUTLINED -> colors.surface
        YunUiStyleSpec.CARD_STYLE_FLAT -> colors.surfaceContainer
        YunUiStyleSpec.CARD_STYLE_TONAL -> lerp(
            colors.surface,
            colors.primaryContainer,
            if (dark) 0.34f else 0.44f,
        )
        else -> if (dark) colors.surfaceContainerLow else colors.surfaceContainerLowest
    }
}

@Composable
fun yunUiCardBorder(
    style: YunUiStyleSpec = LocalYunUiStyle.current,
    colors: ColorScheme = MaterialTheme.colorScheme,
): BorderStroke? {
    val dark = colors.background.luminance() < 0.5f
    val w = style.borderWidthDp.coerceIn(0f, 2f)
    return when (style.cardStyle) {
        YunUiStyleSpec.CARD_STYLE_OUTLINED -> BorderStroke(
            width = maxOf(w, 1f).dp,
            color = colors.outline.copy(alpha = if (dark) 0.78f else 0.65f),
        )
        YunUiStyleSpec.CARD_STYLE_FLAT -> if (w > 0.05f) {
            BorderStroke((w * 0.5f).dp, colors.outlineVariant.copy(alpha = 0.28f))
        } else null
        YunUiStyleSpec.CARD_STYLE_TONAL -> if (w > 0.05f) {
            BorderStroke(w.dp, colors.primary.copy(alpha = if (dark) 0.30f else 0.22f))
        } else null
        else -> if (w > 0.05f) {
            BorderStroke(w.dp, colors.outlineVariant.copy(alpha = if (dark) 0.55f else 0.45f))
        } else null
    }
}

@Composable
fun yunUiCardShadowElevation(
    style: YunUiStyleSpec = LocalYunUiStyle.current,
    colors: ColorScheme = MaterialTheme.colorScheme,
): Dp {
    val dark = colors.background.luminance() < 0.5f
    return when (style.cardStyle) {
        YunUiStyleSpec.CARD_STYLE_ELEVATED -> if (dark) 1.5.dp else 2.5.dp
        else -> 0.dp
    }
}

/**
 * 全局统一进度条：真实响应 [LocalYunUiStyle] 的 `progressStyle`（wave / linear / segmented）。
 */
@Composable
fun YunUiProgressBar(
    progress: () -> Float,
    modifier: Modifier = Modifier,
    color: Color = MaterialTheme.colorScheme.primary,
    trackColor: Color = MaterialTheme.colorScheme.surfaceContainerHighest,
    waving: Boolean = true,
    styleOverride: String? = null,
) {
    val style = styleOverride ?: LocalYunUiStyle.current.progressStyle
    when (style) {
        YunUiStyleSpec.PROGRESS_STYLE_SEGMENTED -> {
            SegmentedProgressBar(
                progress = progress,
                modifier = modifier,
                color = color,
                trackColor = trackColor,
            )
        }
        YunUiStyleSpec.PROGRESS_STYLE_LINEAR -> {
            LinearProgressIndicator(
                progress = { progress().coerceIn(0f, 1f) },
                modifier = modifier.height(6.dp),
                color = color,
                trackColor = trackColor,
                strokeCap = StrokeCap.Round,
                gapSize = 0.dp,
                drawStopIndicator = {},
            )
        }
        else -> {
            LinearWavyProgressIndicator(
                progress = { progress().coerceIn(0f, 1f) },
                modifier = modifier,
                color = color,
                trackColor = trackColor,
                amplitude = { if (waving && ThemeController.motionLevel == 0) 1f else 0f },
            )
        }
    }
}

@Composable
private fun SegmentedProgressBar(
    progress: () -> Float,
    modifier: Modifier = Modifier,
    color: Color,
    trackColor: Color,
    segmentCount: Int = 16,
) {
    Canvas(
        modifier = modifier
            .fillMaxWidth()
            .height(8.dp),
    ) {
        val p = progress().coerceIn(0f, 1f)
        val count = segmentCount.coerceAtLeast(4)
        val gap = 3.dp.toPx()
        val totalGaps = gap * (count - 1)
        val segWidth = ((size.width - totalGaps) / count).coerceAtLeast(2f)
        val radius = CornerRadius(size.height / 2f, size.height / 2f)
        val filledFloat = p * count

        for (i in 0 until count) {
            val left = i * (segWidth + gap)
            drawRoundRect(
                color = trackColor,
                topLeft = Offset(left, 0f),
                size = Size(segWidth, size.height),
                cornerRadius = radius,
            )
            val segFill = (filledFloat - i).coerceIn(0f, 1f)
            if (segFill > 0.01f) {
                drawRoundRect(
                    color = color,
                    topLeft = Offset(left, 0f),
                    size = Size(segWidth * segFill, size.height),
                    cornerRadius = radius,
                )
            }
        }
    }
}

/**
 * 全局底部导航栏：真实响应 [LocalYunUiStyle] 的 `navStyle`（pill / indicator / minimal）与 `borderWidthDp`。
 */
@Composable
fun YunUiBottomBar(
    currentTab: MainTab,
    onTabSelected: (MainTab) -> Unit,
    selectionAnimation: FiniteAnimationSpec<Float> = spring(),
    styleOverride: YunUiStyleSpec? = null,
) {
    val style = styleOverride ?: LocalYunUiStyle.current
    val navStyle = style.navStyle
    val dividerThickness = style.borderWidthDp.coerceIn(0.5f, 1.5f).dp
    Column(Modifier.fillMaxWidth()) {
        HorizontalDivider(
            thickness = dividerThickness,
            color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.72f),
        )
        NavigationBar(
            containerColor = MaterialTheme.colorScheme.surface,
            tonalElevation = 0.dp,
        ) {
            MainTab.values().forEach { tab ->
                val selected = currentTab == tab
                val iconScale by animateFloatAsState(
                    targetValue = if (selected) 1.08f else 1f,
                    animationSpec = selectionAnimation,
                    label = "yunUiBottomNavScale",
                )
                NavigationBarItem(
                    selected = selected,
                    onClick = { onTabSelected(tab) },
                    icon = {
                        Column(
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(3.dp),
                        ) {
                            Icon(
                                imageVector = if (selected) tab.selectedIcon else tab.unselectedIcon,
                                contentDescription = tab.title,
                                modifier = Modifier.graphicsLayer { scaleX = iconScale; scaleY = iconScale },
                            )
                            if (navStyle == YunUiStyleSpec.NAV_STYLE_INDICATOR) {
                                Box(
                                    modifier = Modifier
                                        .width(if (selected) 22.dp else 0.dp)
                                        .height(3.dp)
                                        .background(
                                            color = if (selected) MaterialTheme.colorScheme.primary else Color.Transparent,
                                            shape = RoundedCornerShape(99.dp),
                                        ),
                                )
                            }
                        }
                    },
                    label = {
                        Text(
                            text = tab.title,
                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                        )
                    },
                    colors = NavigationBarItemDefaults.colors(
                        selectedIconColor = MaterialTheme.colorScheme.primary,
                        selectedTextColor = MaterialTheme.colorScheme.primary,
                        indicatorColor = if (navStyle == YunUiStyleSpec.NAV_STYLE_PILL) {
                            MaterialTheme.colorScheme.primaryContainer
                        } else {
                            Color.Transparent
                        },
                        unselectedIconColor = MaterialTheme.colorScheme.onSurfaceVariant,
                        unselectedTextColor = MaterialTheme.colorScheme.onSurfaceVariant,
                    ),
                )
            }
        }
    }
}

/**
 * 全局侧边导航栏（横屏/平板）：同样真实响应 `navStyle`（pill / indicator / minimal）。
 */
@Composable
fun YunUiNavigationRail(
    currentTab: MainTab,
    onTabSelected: (MainTab) -> Unit,
    selectionAnimation: FiniteAnimationSpec<Float> = spring(),
    styleOverride: YunUiStyleSpec? = null,
) {
    val style = styleOverride ?: LocalYunUiStyle.current
    val navStyle = style.navStyle
    Row(modifier = Modifier.fillMaxHeight()) {
        NavigationRail(
            containerColor = MaterialTheme.colorScheme.surface,
            modifier = Modifier.fillMaxHeight(),
        ) {
            MainTab.values().forEach { tab ->
                val selected = currentTab == tab
                val iconScale by animateFloatAsState(
                    targetValue = if (selected) 1.08f else 1f,
                    animationSpec = selectionAnimation,
                    label = "yunUiRailNavScale",
                )
                NavigationRailItem(
                    selected = selected,
                    onClick = { onTabSelected(tab) },
                    icon = {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            if (navStyle == YunUiStyleSpec.NAV_STYLE_INDICATOR) {
                                Box(
                                    modifier = Modifier
                                        .width(3.dp)
                                        .height(if (selected) 20.dp else 0.dp)
                                        .background(
                                            color = if (selected) MaterialTheme.colorScheme.primary else Color.Transparent,
                                            shape = RoundedCornerShape(99.dp),
                                        ),
                                )
                            }
                            Icon(
                                imageVector = if (selected) tab.selectedIcon else tab.unselectedIcon,
                                contentDescription = tab.title,
                                modifier = Modifier.graphicsLayer { scaleX = iconScale; scaleY = iconScale },
                            )
                        }
                    },
                    label = {
                        Text(
                            text = tab.title,
                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                        )
                    },
                    alwaysShowLabel = true,
                    colors = NavigationRailItemDefaults.colors(
                        selectedIconColor = MaterialTheme.colorScheme.primary,
                        selectedTextColor = MaterialTheme.colorScheme.primary,
                        indicatorColor = if (navStyle == YunUiStyleSpec.NAV_STYLE_PILL) {
                            MaterialTheme.colorScheme.primaryContainer
                        } else {
                            Color.Transparent
                        },
                        unselectedIconColor = MaterialTheme.colorScheme.onSurfaceVariant,
                        unselectedTextColor = MaterialTheme.colorScheme.onSurfaceVariant,
                    ),
                )
            }
        }
        VerticalDivider(
            thickness = style.borderWidthDp.coerceIn(0.5f, 1.5f).dp,
            color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.72f),
        )
    }
}
