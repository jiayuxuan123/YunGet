package com.yunget.app.ui.tour

import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay

/**
 * 为任意控件注册聚光灯引导锚点：
 * 1. 自动上报真实屏幕坐标；
 * 2. 当引导切到本锚点时，自动调用 [BringIntoViewRequester.bringIntoView] 把目标控件平滑滚到屏幕可见区！
 */
@OptIn(ExperimentalFoundationApi::class)
fun Modifier.tourAnchor(controller: TourController?, anchorId: String): Modifier = composed {
    if (controller == null) return@composed this
    val bringIntoView = remember { BringIntoViewRequester() }
    val activeAnchor = controller.currentStep?.anchorId
    LaunchedEffect(activeAnchor, anchorId) {
        if (activeAnchor == anchorId) {
            delay(140)
            runCatching { bringIntoView.bringIntoView() }
        }
    }
    DisposableEffect(controller, anchorId) {
        onDispose { controller.unregisterAnchor(anchorId) }
    }
    this
        .bringIntoViewRequester(bringIntoView)
        .onGloballyPositioned { coords ->
            controller.registerAnchor(anchorId, coords.boundsInRoot())
        }
}

/**
 * 聚光灯交互式引导浮层：
 * - 半透明遮罩 + 目标控件精准挖孔 + 呼吸高亮框
 * - 动态基于真实视口高度避让高亮区（不再写死像素阈值）
 * - 支持「上一步 / 下一步 / 跳过」，让用户真正看懂每一步在哪里、怎么用
 */
@Composable
fun SpotlightTourOverlay(
    controller: TourController,
    onNavigate: (String) -> Unit,
    onStepAction: ((TourController.Step) -> Unit)? = null,
    stepActionLabel: ((TourController.Step) -> String?)? = null,
    stepActionBusy: Boolean = false,
    modifier: Modifier = Modifier,
) {
    val step = controller.currentStep ?: return
    val tourTitle = controller.activeTour?.title.orEmpty()
    val total = controller.totalSteps
    val idx = controller.stepIndex
    val rect: Rect? = controller.anchors[step.anchorId]
    val highlightBorder = MaterialTheme.colorScheme.primary
    val pulseTransition = rememberInfiniteTransition(label = "tour_pulse")
    val pulseAlpha by pulseTransition.animateFloat(
        initialValue = 0.45f,
        targetValue = 1.0f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 900),
            repeatMode = RepeatMode.Reverse,
        ),
        label = "tour_pulse_alpha",
    )

    BoxWithConstraints(
        modifier = modifier
            .fillMaxSize()
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = {},
            ),
    ) {
        val density = LocalDensity.current
        val viewportHeightPx = with(density) { maxHeight.toPx() }
        val hasVisibleAnchor = rect != null && rect.width > 0f && rect.height > 0f &&
            rect.bottom > 0f && rect.top < viewportHeightPx

        // 半透明遮罩 + 真实控件挖孔 + 呼吸高亮外框
        Canvas(
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen },
        ) {
            drawRect(color = Color.Black.copy(alpha = 0.62f))
            if (hasVisibleAnchor && rect != null) {
                val pad = 8.dp.toPx()
                val left = (rect.left - pad).coerceAtLeast(0f)
                val top = (rect.top - pad).coerceAtLeast(0f)
                val width = (rect.width + pad * 2).coerceAtMost(size.width - left)
                val height = (rect.height + pad * 2).coerceAtMost(size.height - top)
                val radius = CornerRadius(14.dp.toPx(), 14.dp.toPx())
                drawRoundRect(
                    color = Color.Transparent,
                    topLeft = Offset(left, top),
                    size = Size(width, height),
                    cornerRadius = radius,
                    blendMode = BlendMode.Clear,
                )
                drawRoundRect(
                    color = highlightBorder.copy(alpha = pulseAlpha),
                    topLeft = Offset(left, top),
                    size = Size(width, height),
                    cornerRadius = radius,
                    style = Stroke(width = 3.dp.toPx()),
                )
            }
        }

        // 基于真实屏幕高度动态决定气泡停靠顶部还是底部，绝不挡住高亮控件
        val placeTop = hasVisibleAnchor && rect != null && rect.center.y > viewportHeightPx * 0.52f
        Surface(
            modifier = Modifier
                .align(if (placeTop) Alignment.TopCenter else Alignment.BottomCenter)
                .statusBarsPadding()
                .navigationBarsPadding()
                .padding(horizontal = 18.dp, vertical = 20.dp)
                .fillMaxWidth(),
            shape = RoundedCornerShape(18.dp),
            tonalElevation = 8.dp,
            shadowElevation = 10.dp,
        ) {
            Column(
                modifier = Modifier.padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    if (tourTitle.isNotBlank()) {
                        Surface(
                            shape = RoundedCornerShape(999.dp),
                            color = MaterialTheme.colorScheme.primaryContainer,
                        ) {
                            Text(
                                text = tourTitle,
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onPrimaryContainer,
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                            )
                        }
                    }
                    Text(
                        text = "第 ${idx + 1} / $total 步",
                        style = MaterialTheme.typography.labelMedium,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Text(
                    text = step.title,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                Text(
                    text = step.description,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                val primaryActLabel = stepActionLabel?.invoke(step)
                if (!primaryActLabel.isNullOrBlank() && onStepAction != null) {
                    Button(
                        onClick = { onStepAction(step) },
                        enabled = !stepActionBusy,
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(12.dp),
                    ) {
                        Text(if (stepActionBusy) "正在通过国内镜像下载并验签安装…" else primaryActLabel)
                    }
                }
                Spacer(Modifier.height(4.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        for (i in 0 until total) {
                            Box(
                                modifier = Modifier
                                    .size(if (i == idx) 8.dp else 6.dp)
                                    .background(
                                        color = if (i == idx) MaterialTheme.colorScheme.primary
                                        else MaterialTheme.colorScheme.outlineVariant,
                                        shape = CircleShape,
                                    )
                            )
                        }
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        TextButton(onClick = { controller.skip() }) {
                            Text("跳过")
                        }
                        if (idx > 0) {
                            OutlinedButton(onClick = { controller.prev(onNavigate) }) {
                                Text("上一步")
                            }
                        }
                        Button(onClick = { controller.next(onNavigate) }) {
                            Text(if (idx + 1 >= total) "完成" else "下一步")
                        }
                    }
                }
            }
        }
    }
}
