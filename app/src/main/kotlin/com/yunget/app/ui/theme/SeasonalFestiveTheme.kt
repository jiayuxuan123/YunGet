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
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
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
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin

/** 当前生效的节日限定装扮；非节日窗口期恒为 [NONE]，不会向日常用户露出任何未启用按钮。 */
enum class SeasonalSkin {
    NONE,
    NEW_YEAR_DAY,
    NEW_YEAR,
}

val LocalSeasonalSkin = compositionLocalOf { SeasonalSkin.NONE }

/**
 * 节日装扮静默预埋门控（使用 Compose Snapshot 状态，云控同步或用户退出后 UI 自动重组）：
 * - 2027 元旦窗口：2026-12-31 ~ 2027-01-03（北京时间）
 * - 2027 春节窗口：2027-01-25 ~ 2027-02-24（北京时间）
 * - 亦支持服务端云控模式（auto / force_off / force_newyear_day / force_newyear）与自定义日期范围。
 */
object SeasonalThemeGate {
    var remoteForcedSkin: SeasonalSkin by mutableStateOf(SeasonalSkin.NONE)
    var remoteMode: String by mutableStateOf("auto")
    var remoteBadgeText: String by mutableStateOf("")
    var remoteStartYmd: Int by mutableIntStateOf(0)
    var remoteEndYmd: Int by mutableIntStateOf(0)
    var userOptedOutForSession: Boolean by mutableStateOf(false)

    private fun cstYmd(nowMillis: Long): Int {
        val cal = Calendar.getInstance(TimeZone.getTimeZone("Asia/Shanghai")).apply {
            timeInMillis = nowMillis
        }
        return cal.get(Calendar.YEAR) * 10000 + (cal.get(Calendar.MONTH) + 1) * 100 + cal.get(Calendar.DAY_OF_MONTH)
    }

    fun isNewYearDayWindow(nowMillis: Long = System.currentTimeMillis()): Boolean {
        val ymd = cstYmd(nowMillis)
        return ymd in 20261231..20270103
    }

    fun isNewYearWindow(nowMillis: Long = System.currentTimeMillis()): Boolean {
        val ymd = cstYmd(nowMillis)
        return ymd in 20270125..20270224
    }

    fun applyRemoteFestive(mode: String, startYmd: Int, endYmd: Int, badgeText: String) {
        remoteMode = mode.trim().lowercase().ifBlank { "auto" }
        remoteStartYmd = startYmd
        remoteEndYmd = endYmd
        remoteBadgeText = badgeText.trim()
    }

    fun resetRemoteOverrides() {
        remoteForcedSkin = SeasonalSkin.NONE
        remoteMode = "auto"
        remoteBadgeText = ""
        remoteStartYmd = 0
        remoteEndYmd = 0
    }

    fun effectiveBadgeText(skin: SeasonalSkin): String {
        if (remoteBadgeText.isNotBlank()) return remoteBadgeText
        return when (skin) {
            SeasonalSkin.NEW_YEAR_DAY -> "2027 元旦"
            SeasonalSkin.NEW_YEAR -> "岁启新春"
            SeasonalSkin.NONE -> ""
        }
    }

    fun resolveActiveSkin(
        nowMillis: Long = System.currentTimeMillis(),
        override: SeasonalSkin? = null,
        ignoreUserOptOut: Boolean = false,
    ): SeasonalSkin {
        if (override != null) return override
        if (!ignoreUserOptOut && userOptedOutForSession) return SeasonalSkin.NONE
        when (remoteMode) {
            "force_off" -> return SeasonalSkin.NONE
            "force_newyear_day" -> return SeasonalSkin.NEW_YEAR_DAY
            "force_newyear" -> return SeasonalSkin.NEW_YEAR
            "auto" -> {
                if (remoteStartYmd > 0 && remoteEndYmd > 0) {
                    val ymd = cstYmd(nowMillis)
                    if (ymd in remoteStartYmd..remoteEndYmd) return SeasonalSkin.NEW_YEAR_DAY
                }
            }
        }
        if (remoteForcedSkin != SeasonalSkin.NONE) return remoteForcedSkin
        if (isNewYearDayWindow(nowMillis)) return SeasonalSkin.NEW_YEAR_DAY
        if (isNewYearWindow(nowMillis)) return SeasonalSkin.NEW_YEAR
        return SeasonalSkin.NONE
    }
}

/**
 * 「朝日绯霞 · 晨曦鎏金 / 跨年夜空 · 星耀流金」2027 元旦限定色板（与 Windows 桌面端严格一致）。
 */
object NewYearDayFestiveTokens {
    // 浅色：清透晨曦象牙白 + 朝日珊瑚绯 + 晨曦香槟金
    val LightCanvas = Color(0xFFFCF9F4)
    val LightSurface = Color(0xFFF5EFE4)
    val LightSurfaceRaised = Color(0xFFFFFFFF)
    val LightSurfaceSubtle = Color(0xFFECE2D2)
    val LightInk = Color(0xFF261914)
    val LightInkSecondary = Color(0xFF6B584C)
    val LightBorder = Color(0xFFEAE0CE)
    val LightBorderStrong = Color(0xFFD8C5A6)
    val LightCoral = Color(0xFFD94E34)
    val LightGoldPill = Color(0xFFFFF1DC)
    val LightGoldInk = Color(0xFF9A5D12)
    val LightGold = Color(0xFFC68B2C)
    val LightHeaderStart = Color(0xFFC83F30)
    val LightHeaderMid = Color(0xFFD96332)
    val LightHeaderEnd = Color(0xFFE28B34)
    val LightHeaderGoldTrim = Color(0xFFF5D07E)

    // 深色：午夜星空靛蓝 + 璀璨香槟鎏金 + 礼花暖绯点缀
    val DarkCanvas = Color(0xFF111524)
    val DarkSurface = Color(0xFF181E33)
    val DarkSurfaceRaised = Color(0xFF1E2640)
    val DarkSurfaceSubtle = Color(0xFF283354)
    val DarkInk = Color(0xFFF6F3EC)
    val DarkInkSecondary = Color(0xFFB8C1D9)
    val DarkBorder = Color(0xFF2A3554)
    val DarkBorderStrong = Color(0xFF3F4E78)
    val DarkGoldAccent = Color(0xFFEAB854)
    val DarkGoldPill = Color(0xFF2F2920)
    val DarkGoldInk = Color(0xFFFCE7B8)
    val DarkCoralSecondary = Color(0xFFF27D66)
    val DarkHeaderStart = Color(0xFF15224E)
    val DarkHeaderMid = Color(0xFF2C2B56)
    val DarkHeaderEnd = Color(0xFF4B2E52)
    val DarkHeaderGoldTrim = Color(0xFFEAB854)

    val LightColorScheme: ColorScheme = lightColorScheme(
        primary = LightCoral,
        onPrimary = Color(0xFFFFFFFF),
        primaryContainer = LightGoldPill,
        onPrimaryContainer = LightGoldInk,
        secondary = LightGold,
        onSecondary = Color(0xFFFFFFFF),
        secondaryContainer = LightSurfaceSubtle,
        onSecondaryContainer = LightInk,
        tertiary = Color(0xFF1E7A50),
        onTertiary = Color(0xFFFFFFFF),
        tertiaryContainer = Color(0xFFE5F4EC),
        onTertiaryContainer = Color(0xFF145235),
        error = Color(0xFFC9362B),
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
        inversePrimary = DarkGoldAccent,
        surfaceDim = LightSurfaceSubtle,
        surfaceBright = LightSurfaceRaised,
        surfaceContainerLowest = LightSurfaceRaised,
        surfaceContainerLow = LightSurfaceRaised,
        surfaceContainer = LightSurface,
        surfaceContainerHigh = LightSurfaceSubtle,
        surfaceContainerHighest = LightBorderStrong,
    )

    val DarkColorScheme: ColorScheme = darkColorScheme(
        primary = DarkGoldAccent,
        onPrimary = Color(0xFF1D1507),
        primaryContainer = DarkGoldPill,
        onPrimaryContainer = DarkGoldInk,
        secondary = DarkCoralSecondary,
        onSecondary = Color(0xFF2B0E08),
        secondaryContainer = DarkSurfaceSubtle,
        onSecondaryContainer = DarkInk,
        tertiary = Color(0xFF4CC38A),
        onTertiary = Color(0xFF0A2417),
        tertiaryContainer = Color(0xFF172C24),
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
        inversePrimary = LightCoral,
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
 * 「故宫朱砂 + 鎏金宣纸」春节限定色板（对标主流大厂春节版规范）。
 */
object NewYearFestiveTokens {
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
 * 沉浸式 2027 元旦限定顶栏（与春节顶栏同水准）：
 * - 浅色「朝日珊瑚绯 → 晨曦鎏金」，深色「跨年星空靛蓝 → 暮霞星云」；
 * - 原生 Canvas 矢量晨曦彩带弧线 + 双簇抗锯齿绽放礼花（带柔和微光呼吸，遵循减弱动效）+ 四芒星芒；
 * - 左侧主标题 + 磨砂香槟金「2027 元旦」胶囊（支持云控覆写）。
 */
@Composable
fun FestiveNewYearDayAppBar(
    title: String,
    showGreetingBadge: Boolean,
    isDark: Boolean,
    actions: @Composable RowScope.() -> Unit,
    modifier: Modifier = Modifier,
) {
    val reduceMotion = ThemeController.motionLevel == 2
    val shimmerAlpha = if (reduceMotion) {
        0.92f
    } else {
        val transition = rememberInfiniteTransition(label = "nydShimmer")
        val anim by transition.animateFloat(
            initialValue = 0.68f,
            targetValue = 1.0f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 2400, easing = LinearEasing),
                repeatMode = RepeatMode.Reverse,
            ),
            label = "sparkAlpha",
        )
        anim
    }

    val headerBrush = Brush.horizontalGradient(
        colors = if (isDark) {
            listOf(
                NewYearDayFestiveTokens.DarkHeaderStart,
                NewYearDayFestiveTokens.DarkHeaderMid,
                NewYearDayFestiveTokens.DarkHeaderEnd,
            )
        } else {
            listOf(
                NewYearDayFestiveTokens.LightHeaderStart,
                NewYearDayFestiveTokens.LightHeaderMid,
                NewYearDayFestiveTokens.LightHeaderEnd,
            )
        }
    )
    val goldTrim = if (isDark) NewYearDayFestiveTokens.DarkHeaderGoldTrim else NewYearDayFestiveTokens.LightHeaderGoldTrim
    val badgeLabel = SeasonalThemeGate.effectiveBadgeText(SeasonalSkin.NEW_YEAR_DAY)

    Box(
        modifier = modifier
            .fillMaxWidth()
            .background(headerBrush)
            .statusBarsPadding(),
    ) {
        Canvas(
            modifier = Modifier
                .fillMaxWidth()
                .height(68.dp),
        ) {
            drawNewYearConfettiRibbons(goldTrim.copy(alpha = if (isDark) 0.24f else 0.30f))
            drawRadialFirework(
                center = Offset(size.width * 0.59f, size.height * 0.42f),
                outerRadius = 22.dp.toPx(),
                rays = 16,
                rayColor = goldTrim.copy(alpha = 0.90f * shimmerAlpha),
                tipColor = Color(0xFFFFF8E4).copy(alpha = shimmerAlpha),
            )
            drawRadialFirework(
                center = Offset(size.width * 0.72f, size.height * 0.60f),
                outerRadius = 15.dp.toPx(),
                rays = 12,
                rayColor = Color(0xFFFFBC94).copy(alpha = 0.86f),
                tipColor = Color(0xFFFFEAC0),
            )
            drawGoldSparkles(Color(0xFFFFF1C6).copy(alpha = 0.80f * shimmerAlpha))
            drawLine(
                color = goldTrim.copy(alpha = 0.80f),
                start = Offset(0f, size.height - 1f),
                end = Offset(size.width, size.height - 1f),
                strokeWidth = 1.6f,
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
                    color = Color(0xFFFFFDF7),
                )
                if (showGreetingBadge && badgeLabel.isNotBlank()) {
                    Surface(
                        color = Color(0x381A1008),
                        shape = RoundedCornerShape(999.dp),
                        border = BorderStroke(0.9.dp, goldTrim.copy(alpha = 0.82f)),
                    ) {
                        Text(
                            text = badgeLabel,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = Color(0xFFFFEAB0),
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

private fun DrawScope.drawNewYearConfettiRibbons(color: Color) {
    val stroke = Stroke(width = 1.5.dp.toPx(), cap = StrokeCap.Round)
    val leftRibbon = Path().apply {
        moveTo(-10f, size.height * 0.78f)
        cubicTo(
            size.width * 0.12f, size.height * 0.42f,
            size.width * 0.24f, size.height * 0.94f,
            size.width * 0.40f, size.height * 0.64f,
        )
    }
    drawPath(leftRibbon, color = color, style = stroke)
    val rightRibbon = Path().apply {
        moveTo(size.width * 0.48f, size.height * 0.22f)
        cubicTo(
            size.width * 0.60f, size.height * 0.72f,
            size.width * 0.76f, size.height * 0.16f,
            size.width + 8f, size.height * 0.56f,
        )
    }
    drawPath(rightRibbon, color = color.copy(alpha = color.alpha * 0.85f), style = stroke)
    // 点缀金箔小圆点
    drawCircle(color = color.copy(alpha = 0.65f), radius = 2.2.dp.toPx(), center = Offset(size.width * 0.44f, size.height * 0.26f))
    drawCircle(color = color.copy(alpha = 0.55f), radius = 1.8.dp.toPx(), center = Offset(size.width * 0.50f, size.height * 0.72f))
    drawCircle(color = color.copy(alpha = 0.62f), radius = 2.0.dp.toPx(), center = Offset(size.width * 0.80f, size.height * 0.28f))
}

private fun DrawScope.drawRadialFirework(
    center: Offset,
    outerRadius: Float,
    rays: Int,
    rayColor: Color,
    tipColor: Color,
) {
    drawCircle(color = rayColor.copy(alpha = 0.16f), radius = outerRadius * 0.46f, center = center)
    for (i in 0 until rays) {
        val angle = i * (2.0 * PI / rays)
        val inner = if (i % 2 == 0) outerRadius * 0.22f else outerRadius * 0.16f
        val reach = if (i % 2 == 0) outerRadius else outerRadius * 0.64f
        val cosA = cos(angle).toFloat()
        val sinA = sin(angle).toFloat()
        val start = Offset(center.x + cosA * inner, center.y + sinA * inner)
        val end = Offset(center.x + cosA * reach, center.y + sinA * reach)
        drawLine(
            color = if (i % 2 == 0) rayColor else tipColor.copy(alpha = tipColor.alpha * 0.8f),
            start = start,
            end = end,
            strokeWidth = if (i % 2 == 0) 1.3.dp.toPx() else 0.9.dp.toPx(),
            cap = StrokeCap.Round,
        )
        drawCircle(
            color = tipColor,
            radius = if (i % 2 == 0) 1.7.dp.toPx() else 1.1.dp.toPx(),
            center = end,
        )
    }
    drawCircle(color = Color.White, radius = 2.0.dp.toPx(), center = center)
}

/**
 * 沉浸式新春顶栏（与元旦顶栏同规格）：
 * - 丝绸朱砂鎏金渐变底 + 原生矢量祥云纹 + 双红金宫灯挂件（遵循减弱动效设置）+ 底部香槟金细线；
 * - 左侧主标题与「岁启新春」鎏金徽章（支持云控覆写）。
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
    val badgeLabel = SeasonalThemeGate.effectiveBadgeText(SeasonalSkin.NEW_YEAR)

    Box(
        modifier = modifier
            .fillMaxWidth()
            .background(headerBrush)
            .statusBarsPadding(),
    ) {
        Canvas(
            modifier = Modifier
                .fillMaxWidth()
                .height(68.dp),
        ) {
            drawAuspiciousClouds(goldTrim.copy(alpha = if (isDark) 0.16f else 0.22f))
            drawGoldSparkles(goldTrim.copy(alpha = if (isDark) 0.55f else 0.70f))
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
                if (showGreetingBadge && badgeLabel.isNotBlank()) {
                    Surface(
                        color = Color(0x33240605),
                        shape = RoundedCornerShape(999.dp),
                        border = BorderStroke(0.8.dp, goldTrim.copy(alpha = 0.72f)),
                    ) {
                        Text(
                            text = badgeLabel,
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
    drawStar(size.width * 0.76f, size.height * 0.28f, 3.6.dp.toPx())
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
        drawLine(
            color = gold.copy(alpha = 0.85f),
            start = anchor,
            end = Offset(anchor.x, anchor.y + cordLength),
            strokeWidth = 1.2.dp.toPx(),
        )
        val topY = anchor.y + cordLength
        val capW = bodyWidth * 0.52f
        val capH = 2.6.dp.toPx()
        drawRoundRect(
            color = gold,
            topLeft = Offset(anchor.x - capW / 2f, topY),
            size = Size(capW, capH),
            cornerRadius = CornerRadius(capH / 2f, capH / 2f),
        )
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
        val bottomCapY = bodyTop + bodyHeight - capH * 0.4f
        drawRoundRect(
            color = gold,
            topLeft = Offset(anchor.x - capW / 2f, bottomCapY),
            size = Size(capW, capH),
            cornerRadius = CornerRadius(capH / 2f, capH / 2f),
        )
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
