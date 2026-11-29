/*
 * YunGet (云取) - A network drive share-link parser and high-speed downloader for Android.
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

package com.yunget.app.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import com.yunget.app.ui.theme.effectsDefault
import com.yunget.app.ui.theme.effectsFast
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

/**
 * 可拖动竖向快速滚动滑块（Material 3）：
 * - 仅在列表内容超出视口、确实可滚动时显示；
 * - 静止时以低透明度常驻右侧，便于随时发现与抓取；滑动或拖动时高亮并微微加宽；
 * - 支持按住或点击滑轨快速跳转至对应列表位置，解决长解析列表翻页费力的问题。
 */
@Composable
internal fun LazyColumnFastScrollbar(
    listState: LazyListState,
    modifier: Modifier = Modifier,
    topPadding: Dp = 8.dp,
    bottomPadding: Dp = 8.dp,
    minThumbHeight: Dp = 44.dp
) {
    val scope = rememberCoroutineScope()
    val density = LocalDensity.current
    var trackHeightPx by remember { mutableIntStateOf(0) }
    var isDragging by remember { mutableStateOf(false) }

    val canScroll by remember(listState) {
        derivedStateOf {
            listState.layoutInfo.totalItemsCount > 0 &&
                (listState.canScrollForward || listState.canScrollBackward)
        }
    }
    if (!canScroll) return

    val metrics by remember(listState) {
        derivedStateOf {
            val info = listState.layoutInfo
            val total = info.totalItemsCount
            val visibleItems = info.visibleItemsInfo
            if (total <= 0 || visibleItems.isEmpty()) {
                0f to 0.25f
            } else {
                val visibleCount = visibleItems.size.coerceAtLeast(1)
                val thumbFraction = (visibleCount.toFloat() / total.toFloat()).coerceIn(0.10f, 0.45f)
                val first = visibleItems.first()
                val itemFraction = if (first.size > 0) {
                    (listState.firstVisibleItemScrollOffset.toFloat() / first.size.toFloat()).coerceIn(0f, 1f)
                } else {
                    0f
                }
                val maxStart = (total - visibleCount).coerceAtLeast(1).toFloat()
                val progress = if (!listState.canScrollForward) {
                    1f
                } else if (!listState.canScrollBackward) {
                    0f
                } else {
                    ((listState.firstVisibleItemIndex + itemFraction) / maxStart).coerceIn(0f, 1f)
                }
                progress to thumbFraction
            }
        }
    }

    val isActive = isDragging || listState.isScrollInProgress
    val thumbAlpha by animateFloatAsState(
        targetValue = if (isActive) 0.92f else 0.40f,
        animationSpec = if (isActive) effectsFast() else effectsDefault(),
        label = "fastScrollbarAlpha"
    )
    val thumbWidth by animateDpAsState(
        targetValue = if (isDragging) 7.dp else 4.dp,
        animationSpec = effectsFast(),
        label = "fastScrollbarWidth"
    )
    val thumbColor by animateColorAsState(
        targetValue = if (isDragging) {
            MaterialTheme.colorScheme.primary
        } else {
            MaterialTheme.colorScheme.onSurfaceVariant
        },
        animationSpec = effectsFast(),
        label = "fastScrollbarColor"
    )

    val topPadPx = with(density) { topPadding.toPx() }
    val bottomPadPx = with(density) { bottomPadding.toPx() }
    val minThumbPx = with(density) { minThumbHeight.toPx() }
    val availableTrackPx = (trackHeightPx - topPadPx - bottomPadPx).coerceAtLeast(0f)
    val thumbHeightPx = if (availableTrackPx > 0f) {
        (availableTrackPx * metrics.second).coerceIn(minThumbPx.coerceAtMost(availableTrackPx), availableTrackPx)
    } else {
        minThumbPx
    }
    val travelPx = (availableTrackPx - thumbHeightPx).coerceAtLeast(0f)
    val thumbOffsetPx = topPadPx + travelPx * metrics.first

    fun scrubToY(y: Float) {
        val info = listState.layoutInfo
        val total = info.totalItemsCount
        if (total <= 1 || availableTrackPx <= 0f) return
        val usable = travelPx.coerceAtLeast(1f)
        val fraction = ((y - topPadPx - thumbHeightPx / 2f) / usable).coerceIn(0f, 1f)
        val visibleCount = info.visibleItemsInfo.size.coerceAtLeast(1)
        val maxStart = (total - visibleCount).coerceAtLeast(1)
        val targetIndex = if (fraction >= 0.995f) {
            total - 1
        } else {
            (fraction * maxStart).roundToInt().coerceIn(0, total - 1)
        }
        scope.launch {
            listState.scrollToItem(targetIndex)
        }
    }

    Box(
        modifier = modifier
            .fillMaxHeight()
            .width(24.dp)
            .onSizeChanged { trackHeightPx = it.height }
            .pointerInput(listState, availableTrackPx, thumbHeightPx) {
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    isDragging = true
                    try {
                        scrubToY(down.position.y)
                        down.consume()
                        val pointerId = down.id
                        while (true) {
                            val event = awaitPointerEvent()
                            val change = event.changes.firstOrNull { it.id == pointerId } ?: break
                            if (!change.pressed) {
                                change.consume()
                                break
                            }
                            scrubToY(change.position.y)
                            change.consume()
                        }
                    } finally {
                        isDragging = false
                    }
                }
            }
    ) {
        if (availableTrackPx > 0f) {
            Box(
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(end = 3.dp)
                    .offset { IntOffset(0, thumbOffsetPx.roundToInt()) }
                    .width(thumbWidth)
                    .height(with(density) { thumbHeightPx.toDp() })
                    .alpha(thumbAlpha)
                    .background(color = thumbColor, shape = CircleShape)
            )
        }
    }
}
