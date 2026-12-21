package com.yunget.app.data.analytics

import android.content.Context
import android.os.Build
import com.yunget.app.data.community.CommunityApi
import com.yunget.app.data.prefs.SettingsRepository
import java.util.UUID
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineExceptionHandler
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONObject

/**
 * Privacy-first, self-hosted anonymous telemetry.
 *
 * Events never contain URLs, file names, account IDs, cookies or QR payloads. The
 * server stores only an HMAC of a random installation UUID, so the dashboard can
 * count distinct installs without retaining the raw identifier.
 */
object AnonymousAnalytics {
    const val DISCLOSURE_VERSION = 1
    internal const val FLUSH_DEBOUNCE_MS = 60_000L
    internal const val URGENT_FLUSH_DELAY_MS = 1_500L
    internal const val FLUSH_BATCH_THRESHOLD = 20
    internal const val RETRY_BACKOFF_MS = 120_000L
    internal const val COALESCE_WINDOW_MS = 300_000L
    private const val PREFS = "anonymous_analytics"
    private const val KEY_INSTALL_ID = "install_id"
    private const val KEY_PENDING = "pending"
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO + CoroutineExceptionHandler { _, _ ->
        // Telemetry failure must never interrupt parsing or downloading.
    })
    private val wake = Channel<Unit>(Channel.CONFLATED)
    private val urgentWake = Channel<Unit>(Channel.CONFLATED)
    private var worker: Job? = null
    private var queue: AnalyticsQueue? = null
    private var uploader: AnalyticsUpload? = null
    private var appContext: Context? = null
    private var appVersion = ""

    @Synchronized fun initialize(context: Context) {
        if (appContext != null) return
        val app = context.applicationContext
        val preferences = app.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val pending = AnalyticsQueue(object : AnalyticsQueueStore {
            override fun read() = preferences.getString(KEY_PENDING, null)
            override fun write(value: String) { preferences.edit().putString(KEY_PENDING, value).commit() }
            override fun clear() { preferences.edit().clear().commit() }
        })
        appVersion = runCatching {
            app.packageManager.getPackageInfo(app.packageName, 0).versionName.orEmpty()
        }.getOrDefault("")
        queue = pending
        appContext = app
        val settings = SettingsRepository(app)
        changeEnabled(analyticsConsentAllowsSending(settings.anonymousAnalyticsEnabled, settings.anonymousAnalyticsNoticeVersion))
    }

    @Synchronized fun setEnabled(context: Context, value: Boolean) {
        initialize(context)
        val settings = SettingsRepository(context)
        changeEnabled(analyticsConsentAllowsSending(value, settings.anonymousAnalyticsNoticeVersion))
    }

    private fun changeEnabled(enabled: Boolean) {
        worker?.cancel()
        uploader?.cancel()
        queue?.setEnabled(enabled)
        if (!enabled) {
            worker = null
            uploader = null
            return
        }
        worker = scope.launch {
            for (signal in wake) {
                // 等待 60 秒攒批合并，降低 Worker 请求与 AE 数据点消耗；退后台/崩溃/满阈值时通过 urgentWake 提前唤醒。
                val urgent = withTimeoutOrNull(FLUSH_DEBOUNCE_MS) {
                    urgentWake.receive()
                    true
                } == true
                if (urgent) delay(URGENT_FLUSH_DELAY_MS)
                while (wake.tryReceive().isSuccess) {}
                while (urgentWake.tryReceive().isSuccess) {}
                while (isActive) {
                    val batch = queue?.peek() ?: break
                    val sender = synchronized(this@AnonymousAnalytics) {
                        uploader ?: AnalyticsUpload(
                            checkNotNull(queue),
                            AnalyticsUpload.client(),
                            CommunityApi.analyticsUrl,
                        )
                            .also { uploader = it }
                    }
                    val identity = synchronized(this@AnonymousAnalytics) {
                        if (queue?.isCurrent(batch) == true) installId() else null
                    } ?: break
                    if (!sender.send(batch, identity)) delay(RETRY_BACKOFF_MS)
                }
            }
        }
        wake.trySend(Unit)
    }

    /** 退后台时触发提前刷盘，避免短会话事件在 60 秒防抖窗口内丢失。 */
    fun flushNow() {
        val pending = queue ?: return
        if (pending.size() <= 0) return
        wake.trySend(Unit)
        urgentWake.trySend(Unit)
    }

    fun needsDisclosure(context: Context) = SettingsRepository(context).anonymousAnalyticsNoticeVersion < DISCLOSURE_VERSION

    fun completeDisclosure(context: Context, allowed: Boolean) {
        val settings = SettingsRepository(context)
        settings.anonymousAnalyticsNoticeVersion = DISCLOSURE_VERSION
        settings.anonymousAnalyticsEnabled = allowed
        setEnabled(context, allowed)
        if (allowed) track("app_open")
    }

    fun track(event: String, properties: Map<String, Any> = emptyMap()) {
        if (event !in ALLOWED_EVENTS) return
        val pending = queue ?: return
        val ticket = pending.ticket() ?: return
        scope.launch {
            val payload = JSONObject().put("event_id", UUID.randomUUID().toString())
                .put("event", event).put("product", "yunget").put("app_version", appVersion)
                .put("platform", "android")
                .put("time_bucket", System.currentTimeMillis() / COALESCE_WINDOW_MS)
                .put("properties", JSONObject().apply {
                    put("schema_version", 2)
                    put("api", Build.VERSION.SDK_INT)
                    put("abi", Build.SUPPORTED_ABIS.firstOrNull() ?: "unknown")
                    properties.forEach { (key, value) -> if (value is String || value is Number || value is Boolean) put(key, value) }
                })
            if (pending.enqueue(ticket, payload)) {
                wake.trySend(Unit)
                if (event == "app_crash" || pending.size() >= FLUSH_BATCH_THRESHOLD) {
                    urgentWake.trySend(Unit)
                }
            }
        }
    }

    /** 记录黑匣子匿名事件（严格校验低基数白名单，与服务端 analytics-data.mjs 完全对齐）。 */
    fun recordBlackboxEvent(
        event: String,
        source: String = "unknown",
        stage: String = "watchdog",
        error: String = "other",
        httpStatus: Int? = null,
        engine: String = "unknown",
        occurrences: Int = 1,
    ) {
        if (event !in BLACKBOX_EVENTS) return
        val safeSource = source.trim().lowercase(java.util.Locale.ROOT).let {
            if (it in ALLOWED_SOURCES) it else "other"
        }
        val safeStage = stage.trim().lowercase(java.util.Locale.ROOT).let {
            if (it in ALLOWED_STAGES) it else "unknown"
        }
        val safeError = error.trim().lowercase(java.util.Locale.ROOT).let {
            if (isAllowedErrorCode(it)) it else "other"
        }
        val safeEngine = engine.trim().lowercase(java.util.Locale.ROOT).let {
            if (it in ALLOWED_ENGINES) it else "unknown"
        }
        val props = buildMap<String, Any> {
            put("source", safeSource)
            put("stage", safeStage)
            put("error", safeError)
            put("engine", safeEngine)
            if (httpStatus != null && httpStatus in 400..699) {
                put("http_status", httpStatus)
            }
            if (occurrences > 1) {
                put("occurrences", occurrences.coerceIn(1, 1000))
            }
        }
        track(event, props)
    }

    internal val BLACKBOX_EVENTS = setOf(
        "app_crash", "ui_freeze", "task_anomaly", "http_anomaly",
    )

    internal val ALLOWED_EVENTS = setOf(
        "app_open", "resolve_start", "resolve_success", "resolve_fail",
        "download_queued", "download_started", "download_resumed", "download_completed",
        "download_failed", "download_cancelled", "save_failed", "processing_failed",
        "qr_scan_success", "theme_changed",
    ) + BLACKBOX_EVENTS

    internal val ALLOWED_SOURCES = setOf(
        "unknown", "other", "direct", "quark", "uc", "xunlei", "baidu", "pan123", "c139", "pan115",
        "guangya", "ilanzou", "lanzou", "feijipan", "ctfile", "aliyun", "tianyi", "weiyun", "wopan",
        "pikpak", "github", "douyin", "weibo", "xiaohongshu", "xhs", "bilibili", "kuaishou", "acfun",
        "pixiv", "magnet", "community", "update", "webdav", "plugin",
    )

    internal val ALLOWED_ENGINES = setOf(
        "turbodl", "turbodl-native", "mygo-fallback", "legacy", "aria2", "gopeed", "other", "unknown",
    )

    internal val ALLOWED_STAGES = setOf(
        "unknown", "queued", "probing", "transferring", "verifying", "finalizing",
        "network", "processing", "saving", "save_failed", "saved", "watchdog", "startup", "ui", "http_wire",
    )

    internal val ALLOWED_ERRORS = setOf(
        "unknown", "auth", "gone", "rate_limited", "checksum", "storage", "timeout", "cancelled",
        "network", "other", "tls", "range", "short_read", "html", "permission", "processing",
        "dns", "eof", "reset", "enospc", "policy_302", "stuck_99", "zero_progress", "retry_loop",
        "verifying_stall", "saving_stall", "anr_freeze", "oom", "crash_npe", "crash_other",
        "slow_http", "http_401", "http_403", "http_404", "http_405", "http_407", "http_410",
        "http_429", "http_502", "http_503", "http_5xx",
    )

    private val DYNAMIC_HTTP_ERROR_REGEX = Regex("""^http_[45]\d{2}$""")

    internal fun isAllowedErrorCode(code: String): Boolean =
        code in ALLOWED_ERRORS || DYNAMIC_HTTP_ERROR_REGEX.matches(code)

    @Synchronized private fun installId(): String {
        val prefs = checkNotNull(appContext).getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        prefs.getString(KEY_INSTALL_ID, null)?.let { return it }
        return UUID.randomUUID().toString().also { prefs.edit().putString(KEY_INSTALL_ID, it).commit() }
    }
}
