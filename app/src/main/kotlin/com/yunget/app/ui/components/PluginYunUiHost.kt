package com.yunget.app.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import com.yunget.app.ui.SnackbarController
import com.yunget.ui.render.YunAndroidHardwareProbe
import com.yunget.ui.render.YunGenUISurface
import com.yunget.ui.render.YunIRNode
import com.yunget.ui.render.decodeYunIR
import dev.turbodl.plugin.runtime.ext.UiPanelContribution
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * 基于 YunUI 0.7.0 `RenderIR` + `YunGenUISurface` 的插件声明式原生 UI 宿主（零 WebView）。
 *
 * 插件通过 ABI v2 `plugin.registerUiPanel({ id, slot, title, render, onAction })` 输出 RenderIR JSON，
 * 本组件直接解码并交给 `YunGenUISurface` 渲染原生 Material 3 控件，点击/输入事件回传 `onAction` 并自动刷新状态。
 */
@Composable
fun PluginYunUiPanelHost(
    panel: UiPanelContribution,
    modifier: Modifier = Modifier,
    initialState: Map<String, Any?> = emptyMap(),
) {
    val context = LocalContext.current
    val policy = remember(context) { YunAndroidHardwareProbe.resolvePolicy(context) }
    val scope = rememberCoroutineScope()

    var stateMap by remember(panel.id) { mutableStateOf(initialState) }
    var nodes by remember(panel.id) { mutableStateOf<List<YunIRNode>>(emptyList()) }
    var errorText by remember(panel.id) { mutableStateOf<String?>(null) }
    var refreshTick by remember(panel.id) { mutableIntStateOf(0) }

    LaunchedEffect(panel.id, refreshTick) {
        val result = withContext(Dispatchers.IO) {
            runCatching {
                val json = panel.render(stateMap) ?: "[]"
                decodeYunIR(json)
            }
        }
        result.onSuccess {
            nodes = it
            errorText = null
        }.onFailure { err ->
            errorText = err.message ?: "面板渲染失败"
        }
    }

    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.medium,
        tonalElevation = 1.dp,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            val hasLeadingHeading = nodes.firstOrNull()?.type?.let {
                it.equals("heading", ignoreCase = true) || it.equals("title", ignoreCase = true)
            } == true
            if (!hasLeadingHeading && panel.title.isNotBlank()) {
                Text(
                    text = panel.title,
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                )
            }
            if (errorText != null) {
                Text(
                    text = errorText.orEmpty(),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                )
            } else if (nodes.isNotEmpty()) {
                YunGenUISurface(
                    nodes = nodes,
                    policy = policy,
                    onAction = { nodeKey, action, payload ->
                        val effectiveId = resolveEffectiveEventId(nodes, nodeKey)
                        scope.launch {
                            val eventPayload = LinkedHashMap<String, Any?>().apply {
                                put("eventId", effectiveId)
                                put("actionId", effectiveId)
                                put("fieldId", effectiveId)
                                put("action", action)
                                put("value", payload)
                                put("payload", payload)
                                if (payload is Boolean) {
                                    put("checked", payload)
                                }
                            }
                            val result = withContext(Dispatchers.IO) {
                                runCatching {
                                    panel.onAction(eventPayload)
                                }
                            }
                            result.onSuccess { reply ->
                                errorText = null
                                if (reply != null && reply["reset"] == true) {
                                    stateMap = emptyMap()
                                } else {
                                    val next = LinkedHashMap(stateMap)
                                    if (payload is Boolean || payload is String || payload is Number) {
                                        next[effectiveId] = payload
                                    }
                                    if (reply != null) {
                                        next.putAll(reply)
                                    }
                                    stateMap = next
                                }
                                refreshTick++
                            }.onFailure { err ->
                                val msg = "面板操作失败：${err.message ?: err.javaClass.simpleName}"
                                errorText = msg
                                SnackbarController.show(msg)
                            }
                        }
                    },
                )
            }
        }
    }
}

private fun resolveEffectiveEventId(nodes: List<YunIRNode>, rawKey: String): String {
    fun search(list: List<YunIRNode>): String? {
        for (n in list) {
            if (n.key == rawKey || n.eventId == rawKey) {
                val fieldId = n.props["fieldId"] as? String
                val actionId = n.props["actionId"] as? String
                val picked = if (n.type.equals("button", ignoreCase = true)) {
                    actionId?.takeIf { it.isNotEmpty() } ?: fieldId?.takeIf { it.isNotEmpty() }
                } else {
                    fieldId?.takeIf { it.isNotEmpty() } ?: actionId?.takeIf { it.isNotEmpty() }
                }
                if (picked != null) return picked
            }
            if (n.children.isNotEmpty()) {
                search(n.children)?.let { return it }
            }
        }
        return null
    }
    return search(nodes) ?: rawKey
}
