package com.yunget.app.data.network

import okhttp3.Interceptor
import okhttp3.Response
import java.io.IOException

/**
 * 纯 JVM 网络异常观测桥接接口（供 `:core` 模块向宿主黑匣子汇报 HTTP 异常与慢请求）。
 */
interface NetworkAnomalySink {
    fun onHttpStatus(host: String, method: String, status: Int, durationMs: Long)
    fun onHttpFailure(host: String, method: String, error: Throwable, durationMs: Long)
    fun onSlowHttp(host: String, method: String, status: Int, durationMs: Long)
}

object NetworkAnomalyObserver {
    private const val SLOW_THRESHOLD_MS = 8_000L

    @Volatile
    private var sink: NetworkAnomalySink? = null

    fun install(sink: NetworkAnomalySink?) {
        this.sink = sink
    }

    fun interceptor(): Interceptor = Interceptor { chain ->
        val request = chain.request()
        val host = request.url.host
        val method = request.method
        val startNs = System.nanoTime()
        try {
            val response: Response = chain.proceed(request)
            val durationMs = ((System.nanoTime() - startNs) / 1_000_000L).coerceAtLeast(0L)
            if (response.code >= 400) {
                sink?.onHttpStatus(host, method, response.code, durationMs)
            } else if (durationMs > SLOW_THRESHOLD_MS) {
                sink?.onSlowHttp(host, method, response.code, durationMs)
            }
            response
        } catch (e: IOException) {
            val durationMs = ((System.nanoTime() - startNs) / 1_000_000L).coerceAtLeast(0L)
            sink?.onHttpFailure(host, method, e, durationMs)
            throw e
        }
    }
}
