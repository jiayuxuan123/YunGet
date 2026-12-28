package com.yunget.app.data.plugin

import android.content.Context
import dev.turbodl.plugin.runtime.ext.WebViewScriptContribution
import org.json.JSONObject
import java.net.URI
import java.util.concurrent.atomic.AtomicBoolean

/**
 * 受控 WebView UserScript 注入桥（类油猴 / LinkSwift 能力）。
 *
 * 安全护栏：
 * 1. 仅支持 `http://` / `https://` 公开地址，拒绝回环/内网地址。
 * 2. 必须命中脚本声明的 `@match` 规则（[CloudProviderRegistry.globMatch]）。
 * 3. 提供全局总开关 [globalKillSwitch]，用户在 WebView 顶栏可一键紧急停用全部脚本注入。
 * 4. 网页只能通过受限 `window.yungetBridge.postMessage(scriptId, payloadJson)` 向对应插件通信，
 *    不能直接访问宿主凭证或任意原生接口。
 */
class WebViewUserScriptBridge(
    private val scriptsProvider: () -> List<WebViewScriptContribution>,
) {
    constructor(context: Context) : this(
        scriptsProvider = {
            sharedPluginRuntime(context).webViewScripts().map { it.instance }
        },
    )

    companion object {
        private val globalEnabled = AtomicBoolean(true)

        fun isGlobalEnabled(): Boolean = globalEnabled.get()

        fun setGlobalEnabled(enabled: Boolean) {
            globalEnabled.set(enabled)
        }

        fun isSafeWebUrl(rawUrl: String): Boolean {
            val uri = runCatching { URI(rawUrl.trim()) }.getOrNull() ?: return false
            val scheme = uri.scheme?.lowercase() ?: return false
            if (scheme != "http" && scheme != "https") return false
            val host = uri.host?.lowercase() ?: return false
            if (host.isEmpty() || host == "localhost" || host == "127.0.0.1" || host == "::1" ||
                host.startsWith("10.") || host.startsWith("192.168.") || host.startsWith("169.254.") ||
                host.endsWith(".local")
            ) {
                return false
            }
            if (host.startsWith("172.")) {
                val second = host.removePrefix("172.").substringBefore('.').toIntOrNull()
                if (second != null && second in 16..31) return false
            }
            return true
        }
    }

    /** 找出对当前页面 URL 和生命周期阶段匹配的所有脚本；总开关关闭或非公开 URL 时返回空列表。 */
    fun matchingScripts(pageUrl: String, runAt: String? = null): List<WebViewScriptContribution> {
        if (!isGlobalEnabled()) return emptyList()
        if (!isSafeWebUrl(pageUrl)) return emptyList()
        return scriptsProvider().filter { ext ->
            val phaseMatch = runAt == null || ext.runAt.equals(runAt, ignoreCase = true)
            phaseMatch && ext.matches.any { CloudProviderRegistry.globMatch(it, pageUrl) }
        }
    }

    /** 将匹配的 UserScript 包装为独立 IIFE 供 WebView.evaluateJavascript 注入。 */
    fun buildInjectionBundle(pageUrl: String, runAt: String? = null): String {
        val matched = matchingScripts(pageUrl, runAt)
        if (matched.isEmpty()) return ""
        return buildString {
            append("(function(){\n")
            append("if (!window.yungetBridge) {\n")
            append("  window.yungetBridge = { postMessage: function(scriptId, payload) {\n")
            append("    if (window.__yungetNativeBridge && window.__yungetNativeBridge.postMessage) {\n")
            append("      return window.__yungetNativeBridge.postMessage(String(scriptId), JSON.stringify(payload || {}));\n")
            append("    }\n")
            append("    return null;\n")
            append("  }};\n")
            append("}\n")
            for (ext in matched) {
                val safeId = JSONObject.quote(ext.id)
                append("try { (function(YUNGET_SCRIPT_ID){\n")
                append(ext.script)
                append("\n})(").append(safeId).append("); } catch(e) { console.warn('[YunGet UserScript ' + ")
                append(safeId).append(" + ']', e); }\n")
            }
            append("})();")
        }
    }

    /** 将网页回传消息安全路由给对应 `scriptId` 的 `onBridgeMessage`。 */
    fun dispatchBridgeMessage(scriptId: String, payloadJson: String): Map<String, Any?>? {
        if (!isGlobalEnabled()) return null
        val ext = scriptsProvider().firstOrNull { it.id == scriptId } ?: return null
        val payload = runCatching {
            val obj = JSONObject(payloadJson.ifBlank { "{}" })
            obj.keys().asSequence().associateWith { k ->
                val v = obj.opt(k)
                if (v == JSONObject.NULL) null else v
            }
        }.getOrDefault(emptyMap())
        return runCatching { ext.onBridgeMessage(payload) }.getOrNull()
    }
}
