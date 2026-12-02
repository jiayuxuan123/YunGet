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

package com.yunget.app.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import java.util.concurrent.atomic.AtomicLong
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.receiveAsFlow

/**
 * 全局 Snackbar 通道：任何位置（Composable / 工具函数）调用 show() 即可显示。
 * 页面层使用 GlobalSnackbarHost() / rememberGlobalSnackbarHostState() 渲染监听。
 *
 * 内部使用 `Channel<Event>(Channel.BUFFERED)` 单消费分发，避免短时间连发丢消息及并发竞争；
 * 当多个宿主（MainScreen / 覆盖层 / 弹窗）同时挂载时，只路由给栈顶（最新挂载）的可见宿主。
 */
object SnackbarController {
    internal data class Event(val seq: Long, val message: String)

    private val _events = Channel<Event>(Channel.BUFFERED)
    private val seq = AtomicLong(0L)
    private val activeHosts = MutableStateFlow<List<SnackbarHostState>>(emptyList())
    private val hostLock = Any()

    internal val events: Flow<Event> = _events.receiveAsFlow()

    fun show(message: String) {
        _events.trySend(Event(seq.incrementAndGet(), message))
    }

    internal fun registerHost(hostState: SnackbarHostState) {
        synchronized(hostLock) {
            activeHosts.value = activeHosts.value.filterNot { it === hostState } + hostState
        }
    }

    internal fun unregisterHost(hostState: SnackbarHostState) {
        synchronized(hostLock) {
            activeHosts.value = activeHosts.value.filterNot { it === hostState }
        }
    }

    internal suspend fun dispatchLoop(owner: SnackbarHostState) {
        for (event in _events) {
            val target = activeHosts.first { it.isNotEmpty() }.last()
            target.showSnackbar(event.message)
        }
    }

    /** 兼容旧调用点（Channel 单消费模型下消息出队即消费） */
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