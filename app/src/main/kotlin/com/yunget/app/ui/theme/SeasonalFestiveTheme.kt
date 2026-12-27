package com.yunget.app.ui.theme

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.util.Calendar
import java.util.TimeZone

/** 当前生效的节日限定装扮；非节日窗口期恒为 [NONE]，不会向日常用户露出任何未启用按钮。 */
enum class SeasonalSkin {
    NONE,
    NEW_YEAR,
}

val LocalSeasonalSkin = compositionLocalOf { SeasonalSkin.NONE }

/**
 * 节日装扮静默预埋门控：
 * - 日常（非春节时间窗且无远端开启标记）恒返回 [SeasonalSkin.NONE]，界面零露出；
 * - 2027 农历新年窗口（2027-01-25 ~ 2027-02-24，北京时间）或远端公告/策略下发开启时自动解锁；
 * - 用户随时可一键切回常规皮肤，不强迫。
 */
object SeasonalThemeGate {
    @Volatile
    var remoteForcedSkin: SeasonalSkin = SeasonalSkin.NONE

    @Volatile
    var userOptedOutForSession: Boolean = false

    fun isNewYearWindow(nowMillis: Long = System.currentTimeMillis()): Boolean {
        val cal = Calendar.getInstance(TimeZone.getTimeZone("Asia/Shanghai")).apply {
            timeInMillis = nowMillis
        }
        val y = cal.get(Calendar.YEAR)
        val m = cal.get(Calendar.MONTH) + 1 // 1..12
        val d = cal.get(Calendar.DAY_OF_MONTH)
        val ymd = y * 10000 + m * 100 + d
        // 2027 农历丁未年春节（2027-02-06）前后窗口：腊月十八至正月十九
        return ymd in 20270125..20270224
    }

    fun resolveActiveSkin(
        nowMillis: Long = System.currentTimeMillis(),
        override: SeasonalSkin? = null,
    ): SeasonalSkin {
        if (override != null) return override
        if (userOptedOutForSession) return SeasonalSkin.NONE
        if (remoteForcedSkin != SeasonalSkin.NONE) return remoteForcedSkin
        return if (isNewYearWindow(nowMillis)) SeasonalSkin.NEW_YEAR else SeasonalSkin.NONE
    }
}

/**
 * 「故宫朱砂 + 鎏金宣纸」春节限定色板（对标主流大厂春节版规范）：
 * - 正文底色克制干净（浅色暖宣纸白 #FAF7F2 + 纯白卡片 #FFFFFF，深色漆墨玄黑 #110E0D + 抬升卡片 #1A1615），
 *   彻底杜绝血红刺眼感；
 * - 仅在顶部沉浸式丝绸朱砂头图、宫灯/祥云矢量挂件、选中暖杏金胶囊和主按钮上呈现喜庆年味。
 */
object NewYearFestiveTokens {
    // 浅色：暖宣纸白 + 故宫朱砂 + 香槟鎏金
    val LightCanvas = Color(0xFFFAF7F2)
    val LightSurface = Color(0xFFF3ECE2)
    val LightSurfaceRaised = Color(0xFFFFFFFF)
    val LightSurfaceSubtle = Color(0xFFEBE0D1)
    val LightInk = Color(0xFF231814)
    val LightInkSecondary = Color(0xFF665349)
    val LightBorder = Color(0xFFEDE2D2)
    val LightBorderStrong = Color(0xFFD9C5AC)
    val LightCinnabar = Color(0xFFC9362B)
    val LightApricotPill = Color(0xFFFCEFE0)
    val LightApricotInk = Color(0xFF8C2318)
    val LightGold = Color(0xFFC58F32)
    val LightHeaderStart = Color(0xFFB52924)
    val LightHeaderMid = Color(0xFFCE3E2E)
    val LightHeaderEnd = Color(0xFFDE5A37)
    val LightHeaderGoldTrim = Color(0xFFEBC778)

    // 深色：玄金漆黑 + 宫灯暖朱 + 流光鎏金
    val DarkCanvas = Color(0xFF110E0D)
    val DarkSurface = Color(0xFF1E1917)
    val DarkSurfaceRaised = Color(0xFF1A1615)
    val DarkSurfaceSubtle = Color(0xFF2B221E)
    val DarkInk = Color(0xFFF8F1E8)
    val DarkInkSecondary = Color(0xFFC5B3A4)
    val DarkBorder = Color(0xFF322823)
    val DarkBorderStrong = Color(0xFF4A3B33)
    val DarkCinnabar = Color(0xFFE86853)
    val DarkApricotPill = Color(0xFF2D201A)
    val DarkApricotInk = Color(0xFFFCE4C4)
    val DarkGold = Color(0xFFE9C06B)
    val DarkHeaderStart = Color(0xFF4C1210)
    val DarkHeaderMid = Color(0xFF6E1A16)
    val DarkHeaderEnd = Color(0xFF8A251D)
    val DarkHeaderGoldTrim = Color(0xFFD6A856)

    val LightColorScheme: ColorScheme = lightColorScheme(
        primary = LightCinnabar,
        onPrimary = Color(0xFFFFFFFF),
        primaryContainer = LightApricotPill,
        onPrimaryContainer = LightApricotInk,
        secondary = LightGold,
        onSecondary = Color(0xFFFFFFFF),
        secondaryContainer = LightSurfaceSubtle,
        onSecondaryContainer = LightInk,
        tertiary = Color(0xFF1F6F47),
        onTertiary = Color(0xFFFFFFFF),
        tertiaryContainer = Color(0xFFE5F3EC),
        onTertiaryContainer = Color(0xFF144B30),
        error = Color(0xFFB3261E),
        onError = Color(0xFFFFFFFF),
        errorContainer = Color(0xFFFAEEEE),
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
        inverseSurface = DarkSurfaceRaised,
        inverseOnSurface = DarkInk,
        inversePrimary = DarkCinnabar,
        surfaceDim = LightSurfaceSubtle,
        surfaceBright = LightSurfaceRaised,
        surfaceContainerLowest = LightSurfaceRaised,
        surfaceContainerLow = LightSurfaceRaised,
        surfaceContainer = LightSurface,
        surfaceContainerHigh = LightSurfaceSubtle,
        surfaceContainerHighest = LightBorderStrong,
    )

    val DarkColorScheme: ColorScheme = darkColorScheme(
        primary = DarkCinnabar,
        onPrimary = Color(0xFF260A07),
        primaryContainer = DarkApricotPill,
        onPrimaryContainer = DarkApricotInk,
        secondary = DarkGold,
        onSecondary = Color(0xFF241A08),
        secondaryContainer = DarkSurfaceSubtle,
        onSecondaryContainer = DarkInk,
        tertiary = Color(0xFF5AB47E),
        onTertiary = Color(0xFF0B2416),
        tertiaryContainer = Color(0xFF172C21),
        onTertiaryContainer = Color(0xFFC2EED4),
        error = Color(0xFFFF8A80),
        onError = Color(0xFF330A08),
        errorContainer = Color(0xFF3A1A18),
        onErrorContainer = Color(0xFFFFCFCB),
        background = DarkCanvas,
        onBackground = DarkInk,
        surface = DarkSurfaceRaised,
        onSurface = DarkInk,
        surfaceVariant = DarkSurface,
        onSurfaceVariant = DarkInkSecondary,
        outline = DarkBorderStrong,
        outlineVariant = DarkBorder,
        scrim = Color(0xFF000000),
        inverseSurface = LightSurfaceRaised,
        inverseOnSurface = LightInk,
        inversePrimary = LightCinnabar,
        surfaceDim = DarkCanvas,
        surfaceBright = DarkSurfaceSubtle,
        surfaceContainerLowest = DarkCanvas,
        surfaceContainerLow = DarkSurfaceRaised,
        surfaceContainer = DarkSurface,
        surfaceContainerHigh = DarkSurfaceSubtle,
        surfaceContainerHighest = DarkBorderStrong,
    )
}

/**
 * 沉浸式新春顶栏（大厂头部氛围范式）：
 * - 丝绸朱砂鎏金渐变底 + 原生矢量祥云纹 + 双红金宫灯挂件（遵循减弱动效设置）+ 底部香槟金细线；
 * - 左侧主标题与「新春贺岁」鎏金徽章清晰留白，右侧原有操作按钮自动反白高对比。
 */
@Composable
fun FestiveNewYearAppBar(
    title: String,
    showGreetingBadge: Boolean,
    isDark: Boolean,
    actions: @Composable RowScope.() -> Unit,
    modifier: Modifier = Modifier,
) {
    val reduceMotion = ThemeController.motionLevel == 2
    val swayAngle = if (reduceMotion) {
        0f
    } else {
        val transition = rememberInfiniteTransition(label = "lanternSway")
        val anim by transition.animateFloat(
            initialValue = -2.4f,
            targetValue = 2.4f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 3600, easing = LinearEasing),
                repeatMode = RepeatMode.Reverse,
            ),
            label = "swayDeg",
        )
        anim
    }

    val headerBrush = Brush.horizontalGradient(
        colors = if (isDark) {
            listOf(
                NewYearFestiveTokens.DarkHeaderStart,
                NewYearFestiveTokens.DarkHeaderMid,
                NewYearFestiveTokens.DarkHeaderEnd,
            )
        } else {
            listOf(
                NewYearFestiveTokens.LightHeaderStart,
                NewYearFestiveTokens.LightHeaderMid,
                NewYearFestiveTokens.LightHeaderEnd,
            )
        }
    )
    val goldTrim = if (isDark) NewYearFestiveTokens.DarkHeaderGoldTrim else NewYearFestiveTokens.LightHeaderGoldTrim

    Box(
        modifier = modifier
            .fillMaxWidth()
            .background(headerBrush)
            .statusBarsPadding(),
    ) {
        // 底层矢量氛围：祥云暗纹 + 金箔星点 + 右侧双红金宫灯
        Canvas(
            modifier = Modifier
                .fillMaxWidth()
                .height(68.dp),
        ) {
            drawAuspiciousClouds(goldTrim.copy(alpha = if (isDark) 0.16f else 0.22f))
            drawGoldSparkles(goldTrim.copy(alpha = if (isDark) 0.55f else 0.70f))
            // 在右侧按钮左侧空档处错落挂两盏宫灯（不遮挡标题也不遮挡操作图标）
            drawPalaceLantern(
                anchor = Offset(size.width * 0.58f, 0f),
                cordLength = size.height * 0.20f,
                bodyWidth = 22.dp.toPx(),
                bodyHeight = 26.dp.toPx(),
                swayDegrees = swayAngle,
                gold = goldTrim,
                isDark = isDark,
            )
            drawPalaceLantern(
                anchor = Offset(size.width * 0.67f, 0f),
                cordLength = size.height * 0.34f,
                bodyWidth = 17.dp.toPx(),
                bodyHeight = 20.dp.toPx(),
                swayDegrees = -swayAngle * 0.8f,
                gold = goldTrim,
                isDark = isDark,
            )
            // 底部 1dp 鎏金装饰细边
            drawLine(
                color = goldTrim.copy(alpha = 0.65f),
                start = Offset(0f, size.height - 1f),
                end = Offset(size.width, size.height - 1f),
                strokeWidth = 1.5f,
            )
        }

        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(68.dp)
                .padding(start = 18.dp, end = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.weight(1f),
            ) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                    color = Color(0xFFFFFAF2),
                )
                if (showGreetingBadge) {
                    Surface(
                        color = Color(0x33240605),
                        shape = RoundedCornerShape(999.dp),
                        border = BorderStroke(0.8.dp, goldTrim.copy(alpha = 0.72f)),
                    ) {
                        Text(
                            text = "岁启新春",
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = Color(0xFFFFE5A3),
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                }
            }
            CompositionLocalProvider(
                androidx.compose.material3.LocalContentColor provides Color(0xFFFFF8EE),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    content = actions,
                )
            }
        }
    }
}

private fun DrawScope.drawAuspiciousClouds(color: Color) {
    val stroke = Stroke(width = 1.6.dp.toPx(), cap = StrokeCap.Round)
    // 左下柔和祥云弧
    val leftCloud = Path().apply {
        moveTo(-12f, size.height * 0.82f)
        cubicTo(
            size.width * 0.08f, size.height * 0.45f,
            size.width * 0.16f, size.height * 0.95f,
            size.width * 0.28f, size.height * 0.72f,
        )
        cubicTo(
            size.width * 0.34f, size.height * 0.60f,
            size.width * 0.40f, size.height * 0.90f,
            size.width * 0.48f, size.height * 0.82f,
        )
    }
    drawPath(leftCloud, color = color, style = stroke)

    // 右侧连绵祥云卷草
    val rightCloud = Path().apply {
        moveTo(size.width * 0.52f, size.height * 0.90f)
        cubicTo(
            size.width * 0.62f, size.height * 0.56f,
            size.width * 0.72f, size.height * 0.96f,
            size.width * 0.84f, size.height * 0.66f,
        )
        cubicTo(
            size.width * 0.90f, size.height * 0.52f,
            size.width * 0.96f, size.height * 0.76f,
            size.width + 12f, size.height * 0.64f,
        )
    }
    drawPath(rightCloud, color = color, style = stroke)
}

private fun DrawScope.drawGoldSparkles(color: Color) {
    fun drawStar(cx: Float, cy: Float, r: Float) {
        val p = Path().apply {
            moveTo(cx, cy - r)
            quadraticTo(cx, cy, cx + r, cy)
            quadraticTo(cx, cy, cx, cy + r)
            quadraticTo(cx, cy, cx - r, cy)
            quadraticTo(cx, cy, cx, cy - r)
            close()
        }
        drawPath(p, color = color)
    }
    drawStar(size.width * 0.45f, size.height * 0.28f, 4.5.dp.toPx())
    drawStar(size.width * 0.51f, size.height * 0.62f, 2.8.dp.toPx())
    drawStar(size.width * 0.74f, size.height * 0.30f, 3.6.dp.toPx())
}

private fun DrawScope.drawPalaceLantern(
    anchor: Offset,
    cordLength: Float,
    bodyWidth: Float,
    bodyHeight: Float,
    swayDegrees: Float,
    gold: Color,
    isDark: Boolean,
) {
    rotate(degrees = swayDegrees, pivot = anchor) {
        // 挂绳
        drawLine(
            color = gold.copy(alpha = 0.85f),
            start = anchor,
            end = Offset(anchor.x, anchor.y + cordLength),
            strokeWidth = 1.2.dp.toPx(),
        )
        val topY = anchor.y + cordLength
        val capW = bodyWidth * 0.52f
        val capH = 2.6.dp.toPx()
        // 上金盖
        drawRoundRect(
            color = gold,
            topLeft = Offset(anchor.x - capW / 2f, topY),
            size = Size(capW, capH),
            cornerRadius = CornerRadius(capH / 2f, capH / 2f),
        )
        // 灯笼主体（暖红-橙金渐变 + 细金骨线）
        val bodyTop = topY + capH * 0.75f
        val bodyBrush = Brush.radialGradient(
            colors = if (isDark) {
                listOf(Color(0xFFFFAE52), Color(0xFFD93B2B), Color(0xFF8C1D18))
            } else {
                listOf(Color(0xFFFFC168), Color(0xFFE04531), Color(0xFFA62019))
            },
            center = Offset(anchor.x, bodyTop + bodyHeight * 0.45f),
            radius = bodyWidth * 0.78f,
        )
        drawOval(
            brush = bodyBrush,
            topLeft = Offset(anchor.x - bodyWidth / 2f, bodyTop),
            size = Size(bodyWidth, bodyHeight),
        )
        drawOval(
            color = gold.copy(alpha = 0.65f),
            topLeft = Offset(anchor.x - bodyWidth * 0.24f, bodyTop),
            size = Size(bodyWidth * 0.48f, bodyHeight),
            style = Stroke(width = 0.8.dp.toPx()),
        )
        drawOval(
            color = gold.copy(alpha = 0.8f),
            topLeft = Offset(anchor.x - bodyWidth / 2f, bodyTop),
            size = Size(bodyWidth, bodyHeight),
            style = Stroke(width = 0.9.dp.toPx()),
        )
        // 下金座
        val bottomCapY = bodyTop + bodyHeight - capH * 0.4f
        drawRoundRect(
            color = gold,
            topLeft = Offset(anchor.x - capW / 2f, bottomCapY),
            size = Size(capW, capH),
            cornerRadius = CornerRadius(capH / 2f, capH / 2f),
        )
        // 金红双穗
        val tasselTop = bottomCapY + capH
        val tasselLen = bodyHeight * 0.34f
        drawLine(
            color = gold,
            start = Offset(anchor.x, tasselTop),
            end = Offset(anchor.x, tasselTop + tasselLen),
            strokeWidth = 1.4.dp.toPx(),
            cap = StrokeCap.Round,
        )
        drawLine(
            color = Color(0xFFFFE096),
            start = Offset(anchor.x - 2.dp.toPx(), tasselTop + 1.dp.toPx()),
            end = Offset(anchor.x - 3.dp.toPx(), tasselTop + tasselLen * 0.82f),
            strokeWidth = 0.9.dp.toPx(),
            cap = StrokeCap.Round,
        )
        drawLine(
            color = Color(0xFFFFE096),
            start = Offset(anchor.x + 2.dp.toPx(), tasselTop + 1.dp.toPx()),
            end = Offset(anchor.x + 3.dp.toPx(), tasselTop + tasselLen * 0.82f),
            strokeWidth = 0.9.dp.toPx(),
            cap = StrokeCap.Round,
        )
    }
}
