package com.yunget.app.ui.components

import androidx.activity.BackEventCompat
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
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
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CancellationException

/**
 * Android 14+ Material 3 Expressive 预测性返回容器：
 * - 跟随边缘滑动进度（0..1）在 GPU graphicsLayer 实时缩放（1.0 -> 0.90）、微偏移并过渡为圆角卡片；
 * - 用户中途拖回取消时，通过无回弹弹簧平滑恢复，绝不卡在半缩放态；
 * - 兼容 Android 7–13：手势/物理返回键直接触发 onBack。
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

    PredictiveBackHandler(enabled = enabled) { progressFlow ->
        try {
            progressFlow.collect { backEvent ->
                gestureProgress = backEvent.progress.coerceIn(0f, 1f)
                swipeEdge = backEvent.swipeEdge
            }
            gestureProgress = 0f
            onBack()
        } catch (_: CancellationException) {
            gestureProgress = 0f
        }
    }

    val animatedProgress by animateFloatAsState(
        targetValue = gestureProgress,
        animationSpec = spring(
            dampingRatio = Spring.DampingRatioNoBouncy,
            stiffness = Spring.StiffnessMediumLow,
        ),
        label = "predictiveBackProgress",
    )
    val maxShiftPx = with(LocalDensity.current) { 22.dp.toPx() }
    val cornerRadius = (animatedProgress * 28f).dp
    val edgeDir = if (swipeEdge == BackEventCompat.EDGE_RIGHT) -1f else 1f

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(Color.Black.copy(alpha = (animatedProgress * 0.22f).coerceIn(0f, 0.22f)))
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer {
                    val scale = 1f - (animatedProgress * 0.10f)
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
