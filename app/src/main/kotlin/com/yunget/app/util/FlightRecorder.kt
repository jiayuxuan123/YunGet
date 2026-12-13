/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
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

package com.yunget.app.util

import android.app.Activity
import android.app.Application
import android.content.Context
import android.os.Bundle
import android.os.Debug
import android.os.Handler
import android.os.Looper
import android.os.PowerManager
import android.os.Process
import android.os.SystemClock
import com.yunget.app.data.analytics.AnonymousAnalytics
import com.yunget.app.data.community.CommunityApi
import com.yunget.app.data.network.NetworkAnomalySink
import okhttp3.Interceptor
import okhttp3.Response
import java.io.EOFException
import java.io.File
import java.io.IOException
import java.io.InterruptedIOException
import java.net.ConnectException
import java.net.SocketException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.security.cert.CertificateException
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import javax.net.ssl.SSLException

/** 黑匣子本地环形缓冲事件类别。 */
enum class BlackboxCategory {
    HTTP_ERR,
    HTTP_SLOW,
    ANR_FREEZE,
    TASK_ANOMALY,
    CRASH,
}

/** 结构化脱敏黑匣子记录（绝不含文件名、完整 URL、Cookie 或账号凭据）。 */
data class BlackboxRecord(
    val timestampMs: Long,
    val category: BlackboxCategory,
    val source: String,
    val stage: String,
    val error: String,
    val httpStatus: Int? = null,
    val detail: String = "",
)

/** 防爆仓闸门持久化接口（纯 Kotlin，可单测）。 */
interface BlackboxQuotaStore {
    fun read(): String?
    fun write(value: String)
    fun clear()
}

/**
 * 客户端防爆仓闸门：
 * 1. 同一 `(event, source, stage, error, httpStatus)` 5 分钟内去重合并为 1 次；
 * 2. 单设备 24 小时硬上限 30 条黑匣子匿名事件（按优先级预留高价值配额：`app_crash` > `ui_freeze` > `task_anomaly` > `http_anomaly`）；
 * 3. `http_anomaly` 噪音抑制：同一 `(source, error)` 在 2 分钟内累计出现 >= 3 次才放行 1 次。
 */
class BlackboxQuotaGate(
    private val store: BlackboxQuotaStore,
    private val clock: () -> Long = System::currentTimeMillis,
) {
    private data class DedupKey(
        val event: String,
        val source: String,
        val stage: String,
        val error: String,
        val httpStatus: Int?,
    )

    private val lock = Any()
    private val dedupTimestamps = HashMap<DedupKey, Long>()
    private val httpBurstTimestamps = HashMap<String, MutableList<Long>>()

    fun shouldEmit(
        event: String,
        source: String,
        stage: String,
        error: String,
        httpStatus: Int? = null,
    ): Boolean = synchronized(lock) {
        val now = clock()
        var (windowStartMs, totalCount) = readDailyState(now)

        if (event == EVENT_HTTP_ANOMALY) {
            val burstKey = "$source|$error"
            val timestamps = httpBurstTimestamps.getOrPut(burstKey) { mutableListOf() }
            timestamps.removeAll { ts -> now - ts > HTTP_NOISE_WINDOW_MS || ts > now }
            timestamps.add(now)
            if (timestamps.size < HTTP_NOISE_THRESHOLD) {
                return@synchronized false
            }
            timestamps.clear()
        }

        val dedupKey = DedupKey(event, source, stage, error, httpStatus)
        val lastAt = dedupTimestamps[dedupKey]
        if (lastAt != null && now >= lastAt && now - lastAt < DEDUP_WINDOW_MS) {
            return@synchronized false
        }

        val ceiling = priorityCeiling(event)
        if (totalCount >= DAILY_HARD_LIMIT || totalCount >= ceiling) {
            return@synchronized false
        }

        if (dedupTimestamps.size >= 128) {
            dedupTimestamps.entries.removeIf { (_, ts) -> now < ts || now - ts >= DEDUP_WINDOW_MS }
        }
        dedupTimestamps[dedupKey] = now
        totalCount += 1
        store.write("$windowStartMs|$totalCount")
        true
    }

    fun currentDailyCount(): Int = synchronized(lock) {
        readDailyState(clock()).second
    }

    private fun readDailyState(now: Long): Pair<Long, Int> {
        val raw = runCatching { store.read() }.getOrNull().orEmpty()
        val parts = raw.split('|')
        val savedStart = parts.getOrNull(0)?.toLongOrNull() ?: 0L
        val savedCount = parts.getOrNull(1)?.toIntOrNull()?.coerceAtLeast(0) ?: 0
        if (savedStart <= 0L || now < savedStart || now - savedStart >= DAY_WINDOW_MS) {
            store.write("$now|0")
            return now to 0
        }
        return savedStart to savedCount
    }

    companion object {
        const val EVENT_APP_CRASH = "app_crash"
        const val EVENT_UI_FREEZE = "ui_freeze"
        const val EVENT_TASK_ANOMALY = "task_anomaly"
        const val EVENT_HTTP_ANOMALY = "http_anomaly"

        const val DEDUP_WINDOW_MS = 5 * 60_000L
        const val DAY_WINDOW_MS = 24 * 3600_000L
        const val DAILY_HARD_LIMIT = 30
        const val HTTP_NOISE_WINDOW_MS = 2 * 60_000L
        const val HTTP_NOISE_THRESHOLD = 5

        // 按优先级预留日上限配额，防止低价值网络抖动把高价值崩溃/冻屏配额耗尽
        const val HTTP_ANOMALY_CEILING = 18
        const val TASK_ANOMALY_CEILING = 24
        const val UI_FREEZE_CEILING = 28
        const val APP_CRASH_CEILING = DAILY_HARD_LIMIT

        internal fun priorityCeiling(event: String): Int = when (event) {
            EVENT_APP_CRASH -> APP_CRASH_CEILING
            EVENT_UI_FREEZE -> UI_FREEZE_CEILING
            EVENT_TASK_ANOMALY -> TASK_ANOMALY_CEILING
            EVENT_HTTP_ANOMALY -> HTTP_ANOMALY_CEILING
            else -> HTTP_ANOMALY_CEILING
        }
    }
}

/** 通用任务状态机巡检输入快照（不含文件名与 URL）。 */
data class TaskInspectionSnapshot(
    val taskId: Long,
    val source: String,
    val stage: String,
    val downloadedBytes: Long,
    val totalBytes: Long,
    val activeSinceMs: Long,
    val lastByteAdvanceAtMs: Long,
    val recentFailureTimestampsMs: List<Long> = emptyList(),
    val isActive: Boolean = true,
)

/** 任务巡检命中项。 */
data class TaskAnomalyHit(
    val taskId: Long,
    val source: String,
    val stage: String,
    val error: String,
    val detail: String,
)

/**
 * 系统级黑匣子（Flight Recorder）：
 * - 固定容量 200 条有界环形脱敏缓冲；
 * - 客户端防爆仓闸门 + 匿名统计直连；
 * - 全局 OkHttp 异常/慢请求拦截；
 * - 主线程卡顿/ANR 看门狗；
 * - 本进程 Warning/Error logcat 兜底采集；
 * - 通用任务状态机不变量巡检；
 * - 未捕获异常 marker 落盘与冷启动自动上报。
 */
object FlightRecorder : NetworkAnomalySink {
    private const val RING_CAPACITY = 200
    private const val SLOW_HTTP_THRESHOLD_MS = 8_000L
    private const val ANR_POLL_INTERVAL_MS = 2_000L
    private const val ANR_FREEZE_THRESHOLD_MS = 3_000L
    private const val STUCK_99_THRESHOLD_MS = 30_000L
    private const val ZERO_PROGRESS_THRESHOLD_MS = 65_000L
    private const val RETRY_LOOP_WINDOW_MS = 60_000L
    private const val RETRY_LOOP_THRESHOLD = 3
    private const val LOGCAT_TIMEOUT_SEC = 2L
    private const val PREFS_NAME = "yunget_flight_recorder"
    private const val KEY_QUOTA_STATE = "blackbox_quota_state"
    private const val CRASH_MARKER_FILE = "blackbox_crash_marker.txt"

    private val ringLock = Any()
    private val ring = arrayOfNulls<BlackboxRecord>(RING_CAPACITY)
    private var ringCursor = 0L

    private val watchdogStarted = AtomicBoolean(false)
    private val lifecycleRegistered = AtomicBoolean(false)
    private val resumedActivities = AtomicInteger(0)
    private val pingSeq = AtomicLong(0L)
    private val ackSeq = AtomicLong(0L)

    @Volatile
    private var appContext: Context? = null

    @Volatile
    private var quotaGate: BlackboxQuotaGate? = null

    private val timeFormatter = object : ThreadLocal<SimpleDateFormat>() {
        override fun initialValue(): SimpleDateFormat =
            SimpleDateFormat("MM-dd HH:mm:ss", Locale.getDefault())
    }

    private val analyticsHost: String? by lazy {
        runCatching { java.net.URI(CommunityApi.analyticsUrl).host?.lowercase(Locale.ROOT) }.getOrNull()
    }

    private val controlChars = Regex("[\\u0000-\\u0008\\u000B\\u000C\\u000E-\\u001F]")
    private val logcatTsPrefix = Regex("""^\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}(?:\.\d{3})?\s+(.*)$""")
    private val noisyLogcatTags = listOf(
        "chatty", "Choreographer", "OpenGLRenderer", "Adreno", "vulkan", "gralloc",
        "SurfaceSyncer", "SurfaceControl", "BufferQueueProducer", "InputMethodManager",
        "ViewRootImpl", "ImeTracker", "libEGL", "BLASTBufferQueue", "HardwareRenderer",
        "RenderThread", "hwui", "InsetsController", "CompatibilityChangeReporter",
        "ziparchive", "ResourcesManager", "ActivityThread", "WindowManager",
        "GraphicBuffer", "Parcel", "Mali", "RenderEngine",
    )

    fun init(context: Context) {
        val app = context.applicationContext
        appContext = app
        if (app is Application && lifecycleRegistered.compareAndSet(false, true)) {
            app.registerActivityLifecycleCallbacks(object : Application.ActivityLifecycleCallbacks {
                override fun onActivityResumed(activity: Activity) {
                    resumedActivities.incrementAndGet()
                }
                override fun onActivityPaused(activity: Activity) {
                    resumedActivities.updateAndGet { (it - 1).coerceAtLeast(0) }
                }
                override fun onActivityCreated(activity: Activity, savedInstanceState: Bundle?) {}
                override fun onActivityStarted(activity: Activity) {}
                override fun onActivityStopped(activity: Activity) {}
                override fun onActivitySaveInstanceState(activity: Activity, outState: Bundle) {}
                override fun onActivityDestroyed(activity: Activity) {}
            })
        }
        if (quotaGate == null) {
            synchronized(this) {
                if (quotaGate == null) {
                    val prefs = app.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                    quotaGate = BlackboxQuotaGate(object : BlackboxQuotaStore {
                        override fun read(): String? = prefs.getString(KEY_QUOTA_STATE, null)
                        override fun write(value: String) {
                            prefs.edit().putString(KEY_QUOTA_STATE, value).apply()
                        }
                        override fun clear() {
                            prefs.edit().remove(KEY_QUOTA_STATE).apply()
                        }
                    })
                }
            }
        }
    }

    // ---------------------------------------------------------------- 环形缓冲

    fun record(
        category: BlackboxCategory,
        source: String,
        stage: String,
        error: String,
        httpStatus: Int? = null,
        detail: String = "",
        timestampMs: Long = System.currentTimeMillis(),
    ) {
        val safeSource = sanitizeSource(source)
        val safeStage = sanitizeStage(stage)
        val safeError = sanitizeErrorCode(error)
        val safeDetail = sanitizeDetail(detail)
        val item = BlackboxRecord(
            timestampMs = timestampMs,
            category = category,
            source = safeSource,
            stage = safeStage,
            error = safeError,
            httpStatus = httpStatus?.takeIf { it in 400..699 },
            detail = safeDetail,
        )
        synchronized(ringLock) {
            val idx = (ringCursor % RING_CAPACITY).toInt()
            ring[idx] = item
            ringCursor += 1L
        }
    }

    fun snapshot(limit: Int = RING_CAPACITY): List<BlackboxRecord> = synchronized(ringLock) {
        val count = minOf(ringCursor, RING_CAPACITY.toLong()).toInt()
        if (count == 0 || limit <= 0) return emptyList()
        val takeCount = minOf(count, limit)
        val start = ringCursor - takeCount
        val out = ArrayList<BlackboxRecord>(takeCount)
        for (pos in start until ringCursor) {
            ring[(pos % RING_CAPACITY).toInt()]?.let { out.add(it) }
        }
        out
    }

    /** 格式化近期高价值黑匣子告警（供诊断摘要附带，已脱敏且严格限长）。 */
    fun formatRecentAlerts(limit: Int = 6, maxChars: Int = 380): String {
        if (limit <= 0 || maxChars <= 0) return ""
        val records = snapshot(RING_CAPACITY)
        if (records.isEmpty()) return ""
        val selected = records.asReversed()
            .distinctBy { Triple(it.category, it.source, it.error) }
            .take(limit)
            .asReversed()
        val sb = StringBuilder()
        for (item in selected) {
            val ts = timeFormatter.get()?.format(Date(item.timestampMs)).orEmpty()
            val statusPart = item.httpStatus?.let { " http=$it" }.orEmpty()
            val detailPart = item.detail.takeIf { it.isNotBlank() }?.let { " (${it.take(64)})" }.orEmpty()
            val line = sanitizeDetail("$ts [${item.category.name}] src=${item.source} stg=${item.stage} err=${item.error}$statusPart$detailPart")
            val needed = line.length + if (sb.isEmpty()) 0 else 1
            if (sb.length + needed > maxChars) {
                if (sb.isEmpty()) sb.append(line.take(maxChars))
                break
            }
            if (sb.isNotEmpty()) sb.append('\n')
            sb.append(line)
        }
        return sb.toString()
    }

    // ---------------------------------------------------------------- 全局 OkHttp 拦截器

    fun httpInterceptor(): Interceptor = httpInterceptor(System::nanoTime)

    internal fun httpInterceptor(nanoClock: () -> Long): Interceptor = Interceptor { chain ->
        val request = chain.request()
        val url = request.url
        if (isSelfAnalyticsRequest(url.host, url.encodedPath)) {
            return@Interceptor chain.proceed(request)
        }
        val host = url.host
        val method = request.method
        val startedNs = nanoClock()
        try {
            val response: Response = chain.proceed(request)
            val durationMs = ((nanoClock() - startedNs) / 1_000_000L).coerceAtLeast(0L)
            if (response.code >= 400) {
                onHttpStatus(host, method, response.code, durationMs)
            } else if (durationMs > SLOW_HTTP_THRESHOLD_MS) {
                onSlowHttp(host, method, response.code, durationMs)
            }
            response
        } catch (e: IOException) {
            val durationMs = ((nanoClock() - startedNs) / 1_000_000L).coerceAtLeast(0L)
            onHttpFailure(host, method, e, durationMs)
            throw e
        }
    }

    internal fun clearForTest() = synchronized(ringLock) {
        ring.fill(null)
        ringCursor = 0L
    }

    override fun onHttpStatus(host: String, method: String, status: Int, durationMs: Long) {
        if (status < 400) return
        val source = mapHostToSource(host)
        val errCode = classifyHttpStatus(status)
        val detail = "${method.uppercase(Locale.ROOT)} host=${sanitizeHost(host)} code=$status ${durationMs}ms"
        record(
            category = BlackboxCategory.HTTP_ERR,
            source = source,
            stage = "http_wire",
            error = errCode,
            httpStatus = status,
            detail = detail,
        )
        if (!isNoisyRemoteHttpError(errCode)) {
            emitThroughGate(
                event = BlackboxQuotaGate.EVENT_HTTP_ANOMALY,
                source = source,
                stage = "http_wire",
                error = errCode,
                httpStatus = status,
            )
        }
    }

    override fun onSlowHttp(host: String, method: String, status: Int, durationMs: Long) {
        if (durationMs <= SLOW_HTTP_THRESHOLD_MS) return
        val source = mapHostToSource(host)
        val detail = "${method.uppercase(Locale.ROOT)} host=${sanitizeHost(host)} code=$status slow=${durationMs}ms"
        record(
            category = BlackboxCategory.HTTP_SLOW,
            source = source,
            stage = "http_wire",
            error = "slow_http",
            httpStatus = null,
            detail = detail,
        )
        // 慢请求仅保留在本地黑匣子环形缓冲（供导出诊断日志），不上报远端匿名统计避免弱网噪声刷屏。
    }

    override fun onHttpFailure(host: String, method: String, error: Throwable, durationMs: Long) {
        val source = mapHostToSource(host)
        val errCode = classifyHttpException(error)
        val detail = "${method.uppercase(Locale.ROOT)} host=${sanitizeHost(host)} ${error.javaClass.simpleName} ${durationMs}ms"
        record(
            category = BlackboxCategory.HTTP_ERR,
            source = source,
            stage = "http_wire",
            error = errCode,
            httpStatus = null,
            detail = detail,
        )
        if (!isNoisyRemoteHttpError(errCode)) {
            emitThroughGate(
                event = BlackboxQuotaGate.EVENT_HTTP_ANOMALY,
                source = source,
                stage = "http_wire",
                error = errCode,
                httpStatus = null,
            )
        }
    }

    private fun isNoisyRemoteHttpError(errCode: String): Boolean =
        errCode in REMOTE_NOISY_HTTP_ERRORS

    private val REMOTE_NOISY_HTTP_ERRORS = setOf(
        "slow_http", "dns", "timeout", "reset", "eof", "network", "http_404", "http_410",
    )

    private fun isSelfAnalyticsRequest(host: String, encodedPath: String): Boolean {
        val targetHost = analyticsHost ?: return false
        return host.equals(targetHost, ignoreCase = true) && encodedPath.startsWith("/api/analytics")
    }

    // ---------------------------------------------------------------- 主线程 ANR 看门狗

    fun startAnrWatchdog(context: Context) {
        init(context)
        if (!watchdogStarted.compareAndSet(false, true)) return
        val app = context.applicationContext
        val mainHandler = Handler(Looper.getMainLooper())
        Thread({
            while (!Thread.currentThread().isInterrupted) {
                try {
                    val ticket = pingSeq.incrementAndGet()
                    val postedAt = SystemClock.uptimeMillis()
                    mainHandler.post { ackSeq.set(ticket) }
                    Thread.sleep(ANR_POLL_INTERVAL_MS)
                    if (ackSeq.get() >= ticket) continue

                    val remaining = (ANR_FREEZE_THRESHOLD_MS - (SystemClock.uptimeMillis() - postedAt))
                        .coerceAtLeast(1_000L)
                    Thread.sleep(remaining)
                    if (ackSeq.get() < ticket && !Debug.isDebuggerConnected()) {
                        val blockedMs = (SystemClock.uptimeMillis() - postedAt).coerceAtLeast(ANR_FREEZE_THRESHOLD_MS)
                        val interactive = runCatching {
                            (app.getSystemService(Context.POWER_SERVICE) as? PowerManager)?.isInteractive != false
                        }.getOrDefault(true)
                        // 熄屏/Doze、应用处于后台（如 Android 12+ Cached App Freezer 冻结）或 >60s 跳变
                        // 均不算前台主线程卡顿，避免误报 anr_freeze
                        val inForeground = !lifecycleRegistered.get() || resumedActivities.get() > 0
                        if (!interactive || !inForeground || blockedMs > 60_000L) {
                            while (ackSeq.get() < ticket && !Thread.currentThread().isInterrupted) {
                                Thread.sleep(1_000L)
                            }
                            continue
                        }
                        val traceSummary = captureMainThreadTrace(Looper.getMainLooper().thread.stackTrace)
                        val msg = "主线程卡顿 ${blockedMs}ms | $traceSummary"
                        runCatching { DiagLog.w(app, DiagLog.Category.UI, msg) }
                        record(
                            category = BlackboxCategory.ANR_FREEZE,
                            source = "unknown",
                            stage = "ui",
                            error = "anr_freeze",
                            detail = msg,
                        )
                        emitThroughGate(
                            event = BlackboxQuotaGate.EVENT_UI_FREEZE,
                            source = "unknown",
                            stage = "ui",
                            error = "anr_freeze",
                        )
                        // 等待本次卡顿解除，避免同一次长阻塞重复刷屏
                        while (ackSeq.get() < ticket && !Thread.currentThread().isInterrupted) {
                            Thread.sleep(1_000L)
                        }
                    }
                } catch (_: InterruptedException) {
                    break
                } catch (_: Throwable) {
                    // 看门狗自身绝不能崩溃主进程
                }
            }
        }, "yunget-anr-watchdog").apply { isDaemon = true }.start()
    }

    internal fun captureMainThreadTrace(stack: Array<StackTraceElement>): String {
        if (stack.isEmpty()) return "<empty-stack>"
        val appFrames = ArrayList<String>(8)
        val otherFrames = ArrayList<String>(8)
        for (frame in stack) {
            val formatted = "${frame.className}.${frame.methodName}(${frame.lineNumber})"
            if (frame.className.startsWith("com.yunget")) {
                if (appFrames.size < 8) appFrames += formatted
            } else {
                if (otherFrames.size < 8) otherFrames += formatted
            }
        }
        val combined = ArrayList<String>(8)
        combined.addAll(appFrames)
        for (other in otherFrames) {
            if (combined.size >= 8) break
            combined.add(other)
        }
        return combined.joinToString(" <- ")
    }

    // ---------------------------------------------------------------- 本进程 logcat 错误兜底

    fun captureOwnProcessLogcat(maxLines: Int = 30): List<String> {
        if (maxLines <= 0) return emptyList()
        return runCatching {
            val pid = Process.myPid()
            val process = ProcessBuilder("logcat", "-d", "-v", "time", "--pid=$pid", "*:W")
                .redirectErrorStream(true)
                .start()
            val rawLines = mutableListOf<String>()
            val readerThread = Thread {
                runCatching {
                    process.inputStream.bufferedReader().useLines { seq ->
                        seq.forEach { line ->
                            if (rawLines.size < 400) rawLines += line
                        }
                    }
                }
            }.apply { isDaemon = true; start() }

            val finished = process.waitFor(LOGCAT_TIMEOUT_SEC, TimeUnit.SECONDS)
            if (!finished) {
                process.destroyForcibly()
            }
            readerThread.join(300L)
            filterAndFoldLogcatLines(rawLines, maxLines = maxLines)
        }.getOrDefault(emptyList())
    }

    internal fun filterAndFoldLogcatLines(rawLines: List<String>, maxLines: Int = 30): List<String> {
        if (rawLines.isEmpty() || maxLines <= 0) return emptyList()
        val kept = mutableListOf<String>()
        for (raw in rawLines) {
            val trimmed = raw.trim()
            if (trimmed.isBlank()) continue
            if (trimmed.startsWith("--------- beginning of ")) continue
            if (isNoisySystemLogcatLine(trimmed)) continue
            val redacted = sanitizeDetail(trimmed)
            if (redacted.isNotBlank()) {
                kept += redacted
            }
        }
        if (kept.isEmpty()) return emptyList()

        val folded = mutableListOf<String>()
        var i = 0
        while (i < kept.size) {
            val head = kept[i]
            val headBody = normalizeLogcatBody(head)
            var j = i + 1
            while (j < kept.size && normalizeLogcatBody(kept[j]) == headBody) {
                j++
            }
            val count = j - i
            val latest = kept[j - 1]
            folded += if (count > 1) "$latest [×$count]" else latest
            i = j
        }
        return if (folded.size > maxLines) folded.takeLast(maxLines) else folded
    }

    private fun isNoisySystemLogcatLine(line: String): Boolean {
        val highSignal = line.contains("com.yunget", ignoreCase = true) ||
            line.contains("Exception") ||
            line.contains("Error") ||
            line.contains("FATAL") ||
            line.contains("ANR") ||
            line.contains("SIGSEGV") ||
            line.contains("SIGABRT")
        if (highSignal) return false
        return noisyLogcatTags.any { tag ->
            line.contains("/$tag(") || line.contains("/$tag:") || line.contains(" $tag:")
        }
    }

    private fun normalizeLogcatBody(line: String): String {
        val m = logcatTsPrefix.matchEntire(line)
        return (m?.groupValues?.get(1) ?: line).trim()
    }

    // ---------------------------------------------------------------- 通用任务状态机不变量巡检

    fun inspectActiveTasks(
        snapshots: List<TaskInspectionSnapshot>,
        freeCacheBytes: Long,
        freeExtBytes: Long,
        nowMs: Long = System.currentTimeMillis(),
    ): List<TaskAnomalyHit> {
        if (snapshots.isEmpty()) return emptyList()
        val minFreeBytes = listOf(freeCacheBytes, freeExtBytes).filter { it > 0L }.minOrNull()
        val hits = mutableListOf<TaskAnomalyHit>()

        for (snap in snapshots) {
            val safeSource = sanitizeSource(snap.source)
            val safeStage = sanitizeTaskStage(snap.stage)
            var caughtBlocking = false

            if (snap.totalBytes > 0L && minFreeBytes != null) {
                val remaining = (snap.totalBytes - snap.downloadedBytes).coerceAtLeast(0L)
                if (remaining > minFreeBytes) {
                    val hit = TaskAnomalyHit(
                        taskId = snap.taskId,
                        source = safeSource,
                        stage = safeStage,
                        error = "enospc",
                        detail = "task=#${snap.taskId} rem=$remaining free=$minFreeBytes",
                    )
                    hits += hit
                    recordAndEmitTaskAnomaly(hit, nowMs)
                    caughtBlocking = true
                }
            }

            val recentFailures = snap.recentFailureTimestampsMs.count { ts ->
                nowMs >= ts && nowMs - ts <= RETRY_LOOP_WINDOW_MS
            }
            if (recentFailures >= RETRY_LOOP_THRESHOLD) {
                val hit = TaskAnomalyHit(
                    taskId = snap.taskId,
                    source = safeSource,
                    stage = safeStage,
                    error = "retry_loop",
                    detail = "task=#${snap.taskId} retries=$recentFailures/60s",
                )
                hits += hit
                recordAndEmitTaskAnomaly(hit, nowMs)
            }

            if (snap.isActive) {
                val noAdvanceMs = (nowMs - snap.lastByteAdvanceAtMs).coerceAtLeast(0L)
                val activeMs = (nowMs - snap.activeSinceMs).coerceAtLeast(0L)
                val atLeast99 = snap.totalBytes > 0L &&
                    snap.downloadedBytes.toDouble() / snap.totalBytes.toDouble() >= 0.99
                if (atLeast99 && noAdvanceMs >= STUCK_99_THRESHOLD_MS) {
                    val hit = TaskAnomalyHit(
                        taskId = snap.taskId,
                        source = safeSource,
                        stage = safeStage,
                        error = "stuck_99",
                        detail = "task=#${snap.taskId} dl=${snap.downloadedBytes}/${snap.totalBytes} stall=${noAdvanceMs / 1000}s",
                    )
                    hits += hit
                    recordAndEmitTaskAnomaly(hit, nowMs)
                    caughtBlocking = true
                } else if (!caughtBlocking && noAdvanceMs >= ZERO_PROGRESS_THRESHOLD_MS && activeMs >= ZERO_PROGRESS_THRESHOLD_MS) {
                    val hit = TaskAnomalyHit(
                        taskId = snap.taskId,
                        source = safeSource,
                        stage = safeStage,
                        error = "zero_progress",
                        detail = "task=#${snap.taskId} dl=${snap.downloadedBytes}/${snap.totalBytes} zero=${noAdvanceMs / 1000}s",
                    )
                    hits += hit
                    recordAndEmitTaskAnomaly(hit, nowMs)
                }
            }
        }
        return hits
    }

    // 单任务首次错误锁定集合：同一任务已报过首次失败（412/403/probing 等）后，后续伴生的 zero_progress/retry_loop 仅留本地缓冲，不重复远端打点
    private val lockedTaskErrors = java.util.Collections.synchronizedSet(LinkedHashSet<Long>())

    fun lockTaskError(taskId: Long) {
        if (taskId <= 0L) return
        synchronized(lockedTaskErrors) {
            if (lockedTaskErrors.size >= 256) {
                val it = lockedTaskErrors.iterator()
                if (it.hasNext()) {
                    it.next()
                    it.remove()
                }
            }
            lockedTaskErrors.add(taskId)
        }
    }

    fun clearTaskErrorLock(taskId: Long) {
        lockedTaskErrors.remove(taskId)
    }

    fun isTaskErrorLocked(taskId: Long): Boolean = lockedTaskErrors.contains(taskId)

    private fun recordAndEmitTaskAnomaly(hit: TaskAnomalyHit, nowMs: Long) {
        record(
            category = BlackboxCategory.TASK_ANOMALY,
            source = hit.source,
            stage = hit.stage,
            error = hit.error,
            detail = hit.detail,
            timestampMs = nowMs,
        )
        // 用户设备存储空间不足属于本机环境问题，或该任务已触发过首次错误锁定：仅记本地诊断缓冲，不上报远端匿名统计。
        if (hit.error == "enospc" || isTaskErrorLocked(hit.taskId)) return
        emitThroughGate(
            event = BlackboxQuotaGate.EVENT_TASK_ANOMALY,
            source = hit.source,
            stage = hit.stage,
            error = hit.error,
        )
    }

    // ---------------------------------------------------------------- 崩溃标记与冷启动上报

    fun recordCrashMarker(context: Context, throwable: Throwable) {
        val errorCode = classifyCrashThrowable(throwable)
        val detail = "${throwable.javaClass.simpleName}: ${throwable.message.orEmpty().take(96)}"
        record(
            category = BlackboxCategory.CRASH,
            source = "unknown",
            stage = "startup",
            error = errorCode,
            detail = detail,
        )
        runCatching {
            val marker = File(context.applicationContext.filesDir, CRASH_MARKER_FILE)
            marker.writeText("$errorCode\n${System.currentTimeMillis()}\n${sanitizeDetail(detail)}")
        }
    }

    fun reportPendingCrash(context: Context) {
        init(context)
        runCatching {
            val marker = File(context.applicationContext.filesDir, CRASH_MARKER_FILE)
            if (!marker.isFile) return
            val lines = marker.readLines()
            marker.delete()
            val errorCode = sanitizeErrorCode(lines.getOrNull(0).orEmpty().ifBlank { "crash_other" })
            val ts = lines.getOrNull(1)?.toLongOrNull() ?: System.currentTimeMillis()
            val detail = lines.getOrNull(2).orEmpty()
            record(
                category = BlackboxCategory.CRASH,
                source = "unknown",
                stage = "startup",
                error = errorCode,
                detail = detail,
                timestampMs = ts,
            )
            emitThroughGate(
                event = BlackboxQuotaGate.EVENT_APP_CRASH,
                source = "unknown",
                stage = "startup",
                error = errorCode,
            )
        }
    }

    internal fun classifyCrashThrowable(throwable: Throwable): String {
        val chain = generateSequence(throwable) { it.cause }.take(8).toList()
        return when {
            chain.any { it is OutOfMemoryError } -> "oom"
            chain.any { it is NullPointerException } -> "crash_npe"
            else -> "crash_other"
        }
    }

    // ---------------------------------------------------------------- 分类与脱敏辅助

    internal fun classifyHttpException(error: Throwable): String {
        val chain = generateSequence(error) { it.cause }.take(8).toList()
        val msg = chain.joinToString(" ") { it.message.orEmpty() }.lowercase(Locale.ROOT)
        return when {
            chain.any { it is SocketTimeoutException } ||
                (chain.any { it is InterruptedIOException } && ("timeout" in msg || "timed out" in msg)) ||
                "timeout" in msg || "timed out" in msg -> "timeout"
            chain.any { it is UnknownHostException } ||
                "unknownhost" in msg || "unable to resolve host" in msg || "dns" in msg -> "dns"
            chain.any { it is SSLException || it is CertificateException } ||
                "ssl" in msg || "tls" in msg || "handshake" in msg || "certificate" in msg -> "tls"
            chain.any { it is EOFException } ||
                "unexpected end of stream" in msg || "eof" in msg -> "eof"
            (chain.any { it is SocketException } && ("reset" in msg || "broken pipe" in msg || "aborted" in msg)) ||
                "connection reset" in msg || "broken pipe" in msg || "econnreset" in msg -> "reset"
            chain.any { it is ConnectException } -> "network"
            else -> "network"
        }
    }

    internal fun classifyHttpStatus(code: Int): String = when (code) {
        401 -> "http_401"
        403 -> "http_403"
        404 -> "http_404"
        405 -> "http_405"
        407 -> "http_407"
        410 -> "http_410"
        429 -> "http_429"
        502 -> "http_502"
        503 -> "http_503"
        in 500..599 -> "http_5xx"
        in 400..499 -> "http_$code"
        else -> "other"
    }

    internal fun mapHostToSource(rawHost: String?): String {
        val host = rawHost?.trim()?.lowercase(Locale.ROOT).orEmpty()
        if (host.isBlank()) return "other"
        fun under(domain: String) = host == domain || host.endsWith(".$domain")
        return when {
            under("community.yunget.yunl.us.ci") -> "community"
            under("yunget.yunl.us.ci") || under("turbodl.yunl.us.ci") -> "update"
            under("quark.cn") -> "quark"
            under("uc.cn") || under("ucweb.com") -> "uc"
            under("xunlei.com") || under("sandai.net") -> "xunlei"
            under("baidu.com") || under("baidupcs.com") -> "baidu"
            under("123pan.com") || under("123pan.cn") || under("123684.com") ||
                under("123865.com") || under("123912.com") -> "pan123"
            under("139.com") || under("mcloud.139.com") || under("mail.10086.cn") -> "c139"
            under("115.com") || under("115cdn.com") || under("anxia.com") -> "pan115"
            under("guangyapan.com") -> "guangya"
            under("ilanzou.com") -> "ilanzou"
            under("lanzou.com") || under("lanzoui.com") || under("lanzoux.com") ||
                under("lanzouv.com") || under("lanzouy.com") || under("woozooo.com") -> "lanzou"
            under("feijipan.com") || under("feijix.com") -> "feijipan"
            under("ctfile.com") || under("tv002.com") -> "ctfile"
            under("alipan.com") || under("aliyundrive.com") -> "aliyun"
            under("189.cn") -> "tianyi"
            under("weiyun.com") -> "weiyun"
            under("wo.cn") -> "wopan"
            under("mypikpak.com") || under("pikpak.com") -> "pikpak"
            under("github.com") || under("githubusercontent.com") -> "github"
            under("douyin.com") || under("iesdouyin.com") -> "douyin"
            under("weibo.com") || under("weibo.cn") || under("weibocdn.com") -> "weibo"
            under("xiaohongshu.com") || under("xhscdn.com") -> "xiaohongshu"
            under("bilibili.com") || under("b23.tv") || under("bilivideo.com") -> "bilibili"
            under("kuaishou.com") -> "kuaishou"
            under("acfun.cn") -> "acfun"
            under("pixiv.net") || under("pximg.net") -> "pixiv"
            else -> "other"
        }
    }

    private fun emitThroughGate(
        event: String,
        source: String,
        stage: String,
        error: String,
        httpStatus: Int? = null,
    ) {
        val gate = quotaGate ?: return
        if (!gate.shouldEmit(event, source, stage, error, httpStatus)) return
        runCatching {
            AnonymousAnalytics.recordBlackboxEvent(
                event = event,
                source = source,
                stage = stage,
                error = error,
                httpStatus = httpStatus,
            )
        }
    }

    private fun sanitizeHost(host: String): String {
        val clean = host.trim().lowercase(Locale.ROOT)
        return if (clean.length > 48) clean.take(48) else clean
    }

    private fun sanitizeSource(raw: String): String {
        val norm = raw.trim().lowercase(Locale.ROOT)
        return if (norm in AnonymousAnalytics.ALLOWED_SOURCES) norm else "other"
    }

    private fun sanitizeStage(raw: String): String {
        val norm = raw.trim().lowercase(Locale.ROOT)
        return if (norm in AnonymousAnalytics.ALLOWED_STAGES) norm else "watchdog"
    }

    private fun sanitizeTaskStage(raw: String): String {
        val norm = raw.trim().lowercase(Locale.ROOT)
        return when (norm) {
            "queued", "probing", "transferring", "verifying", "finalizing",
            "network", "processing", "saving", "save_failed", "saved", "watchdog" -> norm
            else -> "watchdog"
        }
    }

    private fun sanitizeErrorCode(raw: String): String {
        val norm = raw.trim().lowercase(Locale.ROOT)
        return if (AnonymousAnalytics.isAllowedErrorCode(norm)) norm else "other"
    }

    private fun sanitizeDetail(raw: String): String {
        val stripped = controlChars.replace(raw, " ").trim()
        return DiagLog.redact(LogRedactor.line(stripped)).take(200)
    }
}
