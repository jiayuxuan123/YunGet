package com.yunget.app.ui.components

import androidx.activity.BackEventCompat
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.snap
import androidx.compose.animation.core.spring
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import com.yunget.app.ui.theme.ThemeController
import com.yunget.app.ui.theme.effectsDefault
import com.yunget.app.ui.theme.effectsFast
import kotlinx.coroutines.CancellationException

/**
 * 全应用统一的导航级无过冲弹簧（借鉴 Miuix 实测手感：stiffness=322f, damping=0.92f）。
 * 当用户在设置中切到「减少/关闭动效（motionLevel==2）」时自动降级为 snap()，零拖影零延迟。
 */
private fun navSlideSpec() = if (ThemeController.motionLevel == 2) {
    snap<IntOffset>()
} else {
    spring<IntOffset>(
        dampingRatio = 0.92f,
        stiffness = 322f,
    )
}

private fun navScaleSpec() = if (ThemeController.motionLevel == 2) {
    snap<Float>()
} else {
    spring<Float>(
        dampingRatio = 0.92f,
        stiffness = 380f,
    )
}

/**
 * 全应用统一的二级页推入与预测性返回容器：
 * 取代各页面零散的 `if (showX) { ScreenX(); return }` 硬切，保证设置、引擎、插件、网盘登录、
 * 社区、分享详情等全部二级页面拥有完全一致的弹簧进退手感与 Android 14+ 实时边缘跟手返回。
 */
@Composable
fun YunSubpageOverlay(
    visible: Boolean,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    AnimatedVisibility(
        visible = visible,
        enter = fadeIn(effectsDefault()) +
            slideInHorizontally(navSlideSpec()) { fullWidth -> (fullWidth * 0.10f).toInt() } +
            scaleIn(navScaleSpec(), initialScale = 0.985f),
        exit = fadeOut(effectsFast()) +
            slideOutHorizontally(navSlideSpec()) { fullWidth -> (fullWidth * 0.12f).toInt() } +
            scaleOut(navScaleSpec(), targetScale = 0.975f),
        modifier = modifier.fillMaxSize(),
    ) {
        PredictiveBackContainer(
            enabled = visible,
            onBack = onBack,
            content = content,
        )
    }
}

/**
 * Android 14+ 预测性返回容器：
 * - 跟随边缘滑动进度（0..1）在 GPU graphicsLayer 实时缩放（1.0 -> 0.92）、侧移并过渡为连续圆角；
 * - 取消手势时以临界阻尼弹簧平滑复位；提交返回时不回弹闪帧，直接衔接退出转场；
 * - 遵循全局减少动效设置（motionLevel == 2 时禁用位移与缩放）；
 * - 兼容 Android 7–13：物理/导航返回键直接触发 onBack。
 */
@Composable
fun PredictiveBackContainer(
    enabled: Boolean,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    var gestureProgress by remember { mutableFloatStateOf(0f) }
    var swipeEdge by remember { mutableIntStateOf(BackEventCompat.EDGE_LEFT) }

    LaunchedEffect(enabled) {
        if (!enabled) gestureProgress = 0f
    }

    PredictiveBackHandler(enabled = enabled) { progressFlow ->
        try {
            progressFlow.collect { backEvent ->
                gestureProgress = backEvent.progress.coerceIn(0f, 1f)
                swipeEdge = backEvent.swipeEdge
            }
            onBack()
        } catch (_: CancellationException) {
            gestureProgress = 0f
        }
    }

    val reducedMotion = ThemeController.motionLevel == 2
    val targetProgress = if (reducedMotion) 0f else gestureProgress
    val animatedProgress by animateFloatAsState(
        targetValue = targetProgress,
        animationSpec = if (reducedMotion) {
            snap()
        } else {
            spring(
                dampingRatio = Spring.DampingRatioNoBouncy,
                stiffness = 500f,
            )
        },
        label = "predictiveBackProgress",
    )
    val maxShiftPx = with(LocalDensity.current) { 28.dp.toPx() }
    val cornerRadius = (animatedProgress * 22f).dp
    val edgeDir = if (swipeEdge == BackEventCompat.EDGE_RIGHT) -1f else 1f

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(Color.Black.copy(alpha = (animatedProgress * 0.24f).coerceIn(0f, 0.24f)))
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer {
                    val scale = 1f - (animatedProgress * 0.08f)
                    scaleX = scale
                    scaleY = scale
                    translationX = edgeDir * maxShiftPx * animatedProgress
                }
                .clip(RoundedCornerShape(cornerRadius))
        ) {
            content()
        }
    }
}
