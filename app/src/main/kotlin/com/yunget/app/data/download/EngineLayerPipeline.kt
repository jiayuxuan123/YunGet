package com.yunget.app.data.download

import android.content.Context
import com.yunget.app.data.plugin.sharedPluginRuntime
import com.yunget.app.util.DiagLog
import dev.turbodl.plugin.runtime.ext.PostProcessContext
import dev.turbodl.plugin.runtime.ext.PostProcessDirective
import dev.turbodl.plugin.runtime.ext.RequestLayerContext
import dev.turbodl.plugin.runtime.ext.ResolverRefreshContext
import dev.turbodl.plugin.runtime.ext.StrategyContext
import dev.turbodl.plugin.runtime.ext.StrategyDirective
import dev.turbodl.plugin.runtime.ext.StrategyPhase
import java.io.File
import java.net.URI

/**
 * Android 四层可替换引擎组件管线（Resolver / Request / Strategy / PostProcess）。
 *
 * ## 生命周期硬解耦护栏
 * - 所有扩展调用都经 `runCatching` 严格隔离，单插件报错、超时、被禁用或卸载绝不阻断或取消正在进行的 TurboDL 下载任务。
 * - 插件仅参与低频控制面（启动前重写 URL/Header、HTTP 报错或卡死时下发策略指令、落盘后处理），绝不进入数据面拷贝字节。
 * - 当无插件或插件失效时自动退化为直通（pass-through），已接管的大文件任务可照常暂停、恢复与完成。
 */
object EngineLayerPipeline {

    data class PreparedDownload(
        val url: String,
        val headers: Map<String, String>,
        val maxConnectionsOverride: Int? = null,
        val speedLimitBytesPerSec: Long? = null,
        val forceHttp1: Boolean? = null,
        val extraMirrors: List<String> = emptyList(),
    )

    /**
     * 在提交 TurboDL 下载前依次穿过 ResolverLayer → RequestLayer → StrategyLayer(INIT)。
     * 任何插件异常都被安全吞并并记入诊断日志，返回原始参数。
     */
    fun prepareBeforeSubmit(
        context: Context,
        taskId: Long,
        rawUrl: String,
        rawHeaders: Map<String, String>,
        currentConnections: Int,
        knownSize: Long,
    ): PreparedDownload {
        val runtime = runCatching { sharedPluginRuntime(context) }.getOrNull()
            ?: return PreparedDownload(url = rawUrl, headers = rawHeaders)

        var url = rawUrl
        val headers = LinkedHashMap(rawHeaders)
        val mirrors = ArrayList<String>()

        // 1) ResolverLayer
        for (reg in runtime.resolverLayers()) {
            val res = runCatching {
                reg.instance.refreshUrl(
                    ResolverRefreshContext(
                        url = url,
                        stableKey = "room-$taskId",
                        headers = headers.toMap(),
                    )
                )
            }.onFailure { e ->
                DiagLog.w(context, DiagLog.Category.PLUGIN, "ResolverLayer ${reg.ownerPluginId} 异常已隔离：${e.message}")
            }.getOrNull() ?: continue
            val nextUrl = res.url.trim()
            if (nextUrl.isNotEmpty() && isAllowedHttpUrl(nextUrl)) {
                url = nextUrl
            }
            if (res.headers.isNotEmpty()) {
                headers.putAll(res.headers)
            }
            res.mirrors.forEach { m ->
                val trimmed = m.trim()
                if (trimmed.isNotEmpty() && isAllowedHttpUrl(trimmed)) mirrors.add(trimmed)
            }
        }

        // 2) RequestLayer
        var forceHttp1: Boolean? = null
        val host = extractHost(url)
        for (reg in runtime.requestLayers()) {
            val domains = reg.instance.matchDomains
            if (domains.isNotEmpty() && domains.none { d -> host.equals(d, ignoreCase = true) || host.endsWith(".$d", ignoreCase = true) }) {
                continue
            }
            val res = runCatching {
                reg.instance.beforeRequest(RequestLayerContext(url = url, headers = headers.toMap()))
            }.onFailure { e ->
                DiagLog.w(context, DiagLog.Category.PLUGIN, "RequestLayer ${reg.ownerPluginId} 异常已隔离：${e.message}")
            }.getOrNull() ?: continue
            val nextUrl = res.url?.trim()
            if (!nextUrl.isNullOrEmpty() && isAllowedHttpUrl(nextUrl)) {
                url = nextUrl
            }
            res.headers?.let { if (it.isNotEmpty()) headers.putAll(it) }
            if (res.forceHttp1 != null) forceHttp1 = res.forceHttp1
        }

        // 3) StrategyLayer (INIT)
        val directive = evaluateStrategy(
            context = context,
            strategyContext = StrategyContext(
                taskId = taskId.toString(),
                url = url,
                host = extractHost(url),
                phase = StrategyPhase.INIT,
                configuredConnections = currentConnections,
                totalBytes = knownSize,
            ),
        )

        return PreparedDownload(
            url = url,
            headers = headers,
            maxConnectionsOverride = directive?.maxConnections?.takeIf { it > 0 },
            speedLimitBytesPerSec = directive?.speedLimitBytesPerSec?.takeIf { it >= 0L },
            forceHttp1 = directive?.forceHttp1 ?: forceHttp1,
            extraMirrors = mirrors.distinct(),
        )
    }

    /**
     * 低频策略评估（INIT / HTTP_ERROR / SLOW_TAIL）。
     * 多个策略插件时按注册顺序返回第一条有效指令；单插件异常绝不影响任务恢复。
     */
    fun evaluateStrategy(
        context: Context,
        strategyContext: StrategyContext,
    ): StrategyDirective? {
        val runtime = runCatching { sharedPluginRuntime(context) }.getOrNull() ?: return null
        val host = strategyContext.host
        for (reg in runtime.strategyLayers()) {
            val domains = reg.instance.matchDomains
            if (domains.isNotEmpty() && domains.none { d -> host.equals(d, ignoreCase = true) || host.endsWith(".$d", ignoreCase = true) }) {
                continue
            }
            val dir = runCatching {
                reg.instance.evaluate(strategyContext)
            }.onFailure { e ->
                DiagLog.w(context, DiagLog.Category.PLUGIN, "StrategyLayer ${reg.ownerPluginId} 异常已隔离：${e.message}")
            }.getOrNull()
            if (dir != null) return dir
        }
        return null
    }

    /**
     * 4) PostProcessLayer：下载落盘完成后运行（重命名建议/校验/归档元数据等）。
     * 失败绝不把已完成任务标为失败。
     */
    fun runPostProcess(
        context: Context,
        taskId: Long,
        url: String,
        file: File,
        tags: Map<String, String> = emptyMap(),
    ): List<PostProcessDirective> {
        val runtime = runCatching { sharedPluginRuntime(context) }.getOrNull() ?: return emptyList()
        val layers = runtime.postProcessLayers()
        if (layers.isEmpty()) return emptyList()

        val ext = file.extension.lowercase()
        val ctx = PostProcessContext(
            taskId = taskId.toString(),
            filePath = file.absolutePath,
            fileName = file.name,
            totalBytes = file.length(),
            url = url,
            tags = tags,
        )
        val results = ArrayList<PostProcessDirective>(layers.size)
        for (reg in layers) {
            val exts = reg.instance.matchExtensions
            if (exts.isNotEmpty() && exts.none { it.trimStart('.').equals(ext, ignoreCase = true) }) {
                continue
            }
            val res = runCatching {
                reg.instance.afterDownload(ctx)
            }.onFailure { e ->
                DiagLog.w(context, DiagLog.Category.PLUGIN, "PostProcessLayer ${reg.ownerPluginId} 异常已隔离：${e.message}")
            }.getOrNull()
            if (res != null) results.add(res)
        }
        return results
    }

    internal fun isAllowedHttpUrl(raw: String): Boolean {
        val uri = runCatching { URI(raw) }.getOrNull() ?: return false
        val scheme = uri.scheme?.lowercase() ?: return false
        if (scheme != "http" && scheme != "https") return false
        val host = uri.host?.lowercase()?.trim() ?: return false
        if (host.isEmpty()) return false
        if (host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "0.0.0.0" ||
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

    private fun extractHost(raw: String): String =
        runCatching { URI(raw).host.orEmpty() }.getOrDefault("")
}
