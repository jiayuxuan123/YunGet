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
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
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
import androidx.compose.ui.text.style.TextOverflow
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
 * 「冬夜港湾」元旦限定色板（与 Windows 桌面端严格一致）。
 */
object NewYearDayFestiveTokens {
    // 冬日白与海蓝
    val LightCanvas = Color(0xFFF3F6F7)
    val LightSurface = Color(0xFFE9F0F2)
    val LightSurfaceRaised = Color(0xFFFFFFFF)
    val LightSurfaceSubtle = Color(0xFFDCE9EB)
    val LightInk = Color(0xFF132E36)
    val LightInkSecondary = Color(0xFF465F67)
    val LightBorder = Color(0xFFD5E1E4)
    val LightBorderStrong = Color(0xFFB2C7CE)
    val LightCoral = Color(0xFF17617A)
    val LightGoldPill = Color(0xFFD9EDF2)
    val LightGoldInk = Color(0xFF154C60)
    val LightGold = Color(0xFF77582C)
    val LightHeaderStart = Color(0xFF112E42)
    val LightHeaderMid = Color(0xFF1D495F)
    val LightHeaderEnd = Color(0xFF265966)
    val LightHeaderGoldTrim = Color(0xFFF9D59C)

    // 深湾夜色与香槟金
    val DarkCanvas = Color(0xFF0C191F)
    val DarkSurface = Color(0xFF12242C)
    val DarkSurfaceRaised = Color(0xFF182E37)
    val DarkSurfaceSubtle = Color(0xFF213D47)
    val DarkInk = Color(0xFFE9F4F6)
    val DarkInkSecondary = Color(0xFFB4C9CE)
    val DarkBorder = Color(0xFF2B434D)
    val DarkBorderStrong = Color(0xFF405F69)
    val DarkGoldAccent = Color(0xFF90CFDE)
    val DarkGoldPill = Color(0xFF204553)
    val DarkGoldInk = Color(0xFFC6EBF4)
    val DarkCoralSecondary = Color(0xFFEFC58B)
    val DarkHeaderStart = Color(0xFF081922)
    val DarkHeaderMid = Color(0xFF112F3F)
    val DarkHeaderEnd = Color(0xFF1B4250)
    val DarkHeaderGoldTrim = Color(0xFFF9D59C)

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
        onPrimary = Color(0xFF082631),
        primaryContainer = DarkGoldPill,
        onPrimaryContainer = DarkGoldInk,
        secondary = DarkCoralSecondary,
        onSecondary = Color(0xFF33230C),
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

/** Keep the animation in the gap between the title and the actual action row. */
@Composable
fun FestiveNewYearDayAppBar(
    title: String,
    showGreetingBadge: Boolean,
    isDark: Boolean,
    actions: @Composable RowScope.() -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = NewYearDayFestiveTokens
    val stops = if (isDark) {
        listOf(colors.DarkHeaderStart, colors.DarkHeaderMid, colors.DarkHeaderEnd)
    } else {
        listOf(colors.LightHeaderStart, colors.LightHeaderMid, colors.LightHeaderEnd)
    }
    val badge = SeasonalThemeGate.effectiveBadgeText(SeasonalSkin.NEW_YEAR_DAY)
    val gold = if (isDark) colors.DarkHeaderGoldTrim else colors.LightHeaderGoldTrim
    Row(
        modifier = modifier.fillMaxWidth().background(Brush.horizontalGradient(stops))
            .statusBarsPadding().height(64.dp).padding(start = 18.dp, end = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        BoxWithConstraints(Modifier.weight(1f)) {
            val wide = maxWidth >= 256.dp
            val showDate = maxWidth >= 238.dp && androidx.compose.ui.platform.LocalDensity.current.fontScale <= 1.2f
            val showArt = maxWidth >= 136.dp
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = title,
                    modifier = Modifier.weight(1f, fill = false),
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                    color = Color.White,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (showDate && showGreetingBadge && badge.isNotBlank()) {
                    Text(
                        text = badge,
                        modifier = Modifier.padding(start = 10.dp).widthIn(max = 78.dp),
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        color = gold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                if (showArt) {
                    HarborFireworks(wide, gold)
                }
            }
        }
        CompositionLocalProvider(androidx.compose.material3.LocalContentColor provides Color.White) {
            Row(verticalAlignment = Alignment.CenterVertically, content = actions)
        }
    }
}

@Composable
private fun HarborFireworks(wide: Boolean, gold: Color) {
    val cycle = if (ThemeController.motionLevel == 2) null else {
        rememberInfiniteTransition(label = "harbor").animateFloat(
            initialValue = 0f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(tween(6400, easing = LinearEasing)),
            label = "fireworks",
        )
    }
    Canvas(Modifier.padding(horizontal = 8.dp).width(if (wide) 78.dp else 44.dp).height(56.dp)) {
        // Read the clock during drawing so the toolbar does not recompose each frame.
        val time = cycle?.value
        repeat(if (wide) 2 else 1) { index ->
            val t = if (time == null) 0.28f else (time + 0.28f + index * 0.55f) % 1f
            val radius = (if (index == 0) 19.dp else 11.dp).toPx()
            val cx = if (!wide) size.width / 2 else size.width * (if (index == 0) 0.29f else 0.79f)
            val cy = size.height * (if (index == 0) 0.43f else 0.61f)
            val alpha = (t * 9f).coerceAtMost(1f) * ((0.74f - t) * 2.2f).coerceIn(0f, 1f)
            if (alpha <= 0f) return@repeat
            val remaining = 1f - t
            val spread = 1f - remaining * remaining * remaining * remaining
            val color = if (index == 0) gold else Color(0xFFBAE7EC)
            repeat(if (index == 0) 24 else 16) { i ->
                val angle = i * PI / (if (index == 0) 12 else 8)
                val ray = radius * spread * (1f - (i % 3) * 0.13f)
                val dx = cos(angle).toFloat() * ray
                val dy = sin(angle).toFloat() * ray
                val fall = radius * t * t
                val start = Offset(cx + dx * 0.38f, cy + dy * 0.38f + fall * 0.5f)
                val end = Offset(cx + dx, cy + dy + fall)
                drawLine(color.copy(alpha = alpha * 0.72f), start, end, 0.85.dp.toPx(), StrokeCap.Round)
                drawCircle(color.copy(alpha = alpha), 1.dp.toPx(), end)
            }
        }
    }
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
        null
    } else {
        val transition = rememberInfiniteTransition(label = "lanternSway")
        transition.animateFloat(
            initialValue = -2.4f,
            targetValue = 2.4f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 3600, easing = LinearEasing),
                repeatMode = RepeatMode.Reverse,
            ),
            label = "swayDeg",
        )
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
            BoxWithConstraints(Modifier.weight(1f)) {
                val showPair = maxWidth >= 154.dp
                val showBadge = maxWidth >= 258.dp && showGreetingBadge &&
                    badgeLabel.isNotBlank() && androidx.compose.ui.platform.LocalDensity.current.fontScale <= 1.2f
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Text(
                        text = title,
                        modifier = Modifier.weight(1f, fill = false),
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.Bold,
                        color = Color(0xFFFFFAF2),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (showBadge) {
                        Surface(
                            modifier = Modifier.widthIn(max = 86.dp),
                            color = Color(0x33240605),
                            shape = RoundedCornerShape(4.dp),
                            border = BorderStroke(0.8.dp, goldTrim.copy(alpha = 0.72f)),
                        ) {
                            Text(
                                text = badgeLabel,
                                fontSize = 11.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = Color(0xFFFFE5A3),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                            )
                        }
                    }
                    if (showPair) {
                        Canvas(Modifier.width(62.dp).height(68.dp)) {
                            drawPalaceLantern(
                                anchor = Offset(size.width * 0.26f, 0f),
                                cordLength = size.height * 0.20f,
                                bodyWidth = 22.dp.toPx(),
                                bodyHeight = 26.dp.toPx(),
                                swayDegrees = swayAngle?.value ?: 0f,
                                gold = goldTrim,
                                isDark = isDark,
                            )
                            drawPalaceLantern(
                                anchor = Offset(size.width * 0.76f, 0f),
                                cordLength = size.height * 0.34f,
                                bodyWidth = 17.dp.toPx(),
                                bodyHeight = 20.dp.toPx(),
                                swayDegrees = (swayAngle?.value ?: 0f) * -0.8f,
                                gold = goldTrim,
                                isDark = isDark,
                            )
                        }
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
