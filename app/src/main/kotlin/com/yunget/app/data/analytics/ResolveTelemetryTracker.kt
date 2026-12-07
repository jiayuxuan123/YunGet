package com.yunget.app.data.analytics

/** Records transitions directly; Compose snapshot coalescing must not drop results. */
internal class ResolveTelemetryTracker(private val emit: (String, Map<String, Any>) -> Unit) {
    private var active = false
    private var kind = "unknown"
    private var source = "unknown"

    fun begin(kind: String, source: String) {
        this.kind = kind
        this.source = analyticsSource(source)
        active = true
        emit("resolve_start", mapOf("kind" to kind, "source" to this.source))
    }

    fun finish(success: Boolean, error: String = "", sourceOverride: String? = null) {
        if (!active) return
        active = false
        val effectiveSource = sourceOverride?.let { analyticsSource(it) } ?: source
        val category = analyticsErrorCategory(error, effectiveSource)
        if (!success) {
            // 过滤用户取消、链接已失效、以及粘贴非分享文本导致的无法识别噪声
            if (category == "cancelled" || category == "gone") return
            if (effectiveSource == "unknown" &&
                (error.contains("无法识别") || error.contains("没有对应的网盘分享"))
            ) return
        }
        emit(if (success) "resolve_success" else "resolve_fail", buildMap {
            put("kind", kind)
            put("source", effectiveSource)
            if (!success) {
                put("error", category)
                analyticsHttpStatus(error)?.takeIf { it >= 400 }?.let { put("http_status", it) }
            }
        })
    }

    fun inputReady() { if (kind == "direct" || kind == "github") finish(true) }
    fun cancel() { active = false }
}
