/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 */

package com.yunget.app.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.zIndex
import java.util.concurrent.atomic.AtomicLong
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first

/**
 * 全局 Snackbar 通道：任何位置（Composable / 工具函数）调用 [show] 即可显示。
 *
 * 显式生命周期契约（防止永久死锁）：
 * 1. 每个挂载的宿主仅通过自身的 [dispatchLoop] 消费并调用 `owner.showSnackbar(...)`，
 *    绝不从宿主 A 的协程里挂起等待宿主 B 的 `showSnackbar(...)`；
 * 2. 仅当 `activeHosts.lastOrNull() === owner` 时，该宿主才会从有界队列（上限 32）出队展示；
 * 3. 宿主注销时立即调用 `hostState.currentSnackbarData?.dismiss()`，确保离开组合的弹窗/子页不会卡住任何协程。
 */
object SnackbarController {
    internal data class Event(val seq: Long, val message: String)

    private const val MAX_QUEUED_EVENTS = 32
    private val seq = AtomicLong(0L)
    private val lock = Any()
    private val queue = ArrayDeque<Event>()
    private val queueRevision = MutableStateFlow(0L)
    private val activeHosts = MutableStateFlow<List<SnackbarHostState>>(emptyList())

    fun show(message: String) {
        if (message.isBlank()) return
        synchronized(lock) {
            if (queue.size >= MAX_QUEUED_EVENTS) {
                queue.removeFirst()
            }
            queue.addLast(Event(seq.incrementAndGet(), message))
            queueRevision.value = queueRevision.value + 1L
        }
    }

    internal fun registerHost(hostState: SnackbarHostState) {
        synchronized(lock) {
            activeHosts.value = activeHosts.value.filterNot { it === hostState } + hostState
        }
    }

    internal fun unregisterHost(hostState: SnackbarHostState) {
        synchronized(lock) {
            activeHosts.value = activeHosts.value.filterNot { it === hostState }
        }
        // 立刻结束残留展示，防止任何挂起在该宿主上的协程被孤立卡死
        runCatching { hostState.currentSnackbarData?.dismiss() }
    }

    internal fun pollNextFor(owner: SnackbarHostState): Event? {
        synchronized(lock) {
            if (activeHosts.value.lastOrNull() !== owner) return null
            if (queue.isEmpty()) return null
            return queue.removeFirst()
        }
    }

    internal fun pendingCount(): Int = synchronized(lock) { queue.size }

    internal fun resetForTest() {
        synchronized(lock) {
            queue.clear()
            activeHosts.value = emptyList()
            queueRevision.value = queueRevision.value + 1L
        }
    }

    internal suspend fun dispatchLoop(owner: SnackbarHostState) {
        while (true) {
            val event = pollNextFor(owner)
            if (event == null) {
                combine(activeHosts, queueRevision) { hosts, _ ->
                    hosts.lastOrNull() === owner && pendingCount() > 0
                }.first { it }
                continue
            }
            try {
                // 若已有前一条未消退的提示（如“正在检查更新…”），新提示立刻顶掉旧提示，不再硬等 4 秒
                owner.currentSnackbarData?.dismiss()
                owner.showSnackbar(event.message)
            } catch (ce: CancellationException) {
                throw ce
            } catch (_: Throwable) {
                // 单个宿主异常不影响后续提示分发
            }
        }
    }

    /** 兼容旧调用点 */
    fun consume(@Suppress("UNUSED_PARAMETER") shownSeq: Long) {}
}

/** 渲染 SnackbarHost 并监听全局事件（放在页面最外层 Box 内即可，位于内容之上、不拦截点击） */
@Composable
fun GlobalSnackbarHost(modifier: Modifier = Modifier) {
    val hostState = rememberGlobalSnackbarHostState()
    Box(modifier = modifier.fillMaxSize()) {
        SnackbarHost(hostState = hostState, modifier = Modifier.align(Alignment.BottomCenter))
    }
}

/**
 * 模态抽屉专用的提示宿主。
 *
 * ModalBottomSheet 位于独立的 DialogWindow，主页面上的 GlobalSnackbarHost
 * 不在这个窗口里。这里为当前抽屉注册并绘制自己的宿主，SnackbarController
 * 以最后注册的宿主为最上层，因此提示不会再被抽屉遮住。
 */
@Composable
fun ModalSnackbarBox(
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    val hostState = rememberGlobalSnackbarHostState()
    Box(modifier = modifier.fillMaxWidth()) {
        Column(modifier = Modifier.fillMaxWidth(), content = content)
        SnackbarHost(
            hostState = hostState,
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .zIndex(2f),
        )
    }
}

/** 供 Scaffold(snackbarHost = { SnackbarHost(state) }) 或页面 Box 使用的宿主状态（自动监听全局事件） */
@Composable
fun rememberGlobalSnackbarHostState(): SnackbarHostState {
    val hostState = remember { SnackbarHostState() }
    DisposableEffect(hostState) {
        SnackbarController.registerHost(hostState)
        onDispose { SnackbarController.unregisterHost(hostState) }
    }
    LaunchedEffect(hostState) {
        SnackbarController.dispatchLoop(hostState)
    }
    return hostState
}
