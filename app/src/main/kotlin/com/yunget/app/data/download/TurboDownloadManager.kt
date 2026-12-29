package com.yunget.app.data.download

import android.content.Context
import android.util.Log
import com.yunget.app.BuildConfig
import com.yunget.app.data.db.AppDatabase
import com.yunget.app.data.plugin.CloudProviderRegistry
import com.yunget.app.data.db.DownloadTaskDao
import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.gopeed.GopeedEngine
import com.yunget.app.data.network.GuangYaApi
import com.yunget.app.data.network.Pan115Api
import com.yunget.app.data.network.QuarkApi
import com.yunget.app.data.prefs.SettingsRepository
import com.yunget.app.data.repository.GuangYaAccountRepository
import com.yunget.app.data.repository.GuangYaResolveRepository
import com.yunget.app.data.repository.Pan115ResolveRepository
import com.yunget.app.data.repository.QuarkAccountRepository
import android.os.Environment
import com.yunget.app.data.repository.QuarkResolveRepository
import com.yunget.app.data.network.XunleiApi
import com.yunget.app.data.repository.XunleiAccountRepository
import com.yunget.app.data.repository.XunleiResolveRepository
import dev.turbodl.core.DownloadRequest
import dev.turbodl.core.DnsMode
import dev.turbodl.core.ProxyMode
import dev.turbodl.core.HttpVersionPolicy
import dev.turbodl.core.AdaptiveConcurrencyMode
import dev.turbodl.core.TaskState
import dev.turbodl.core.TurboConfig
import dev.turbodl.core.TurboDiagnostics
import dev.turbodl.core.TurboEvent
import dev.turbodl.plugin.bootstrap.TurboBootstrap
import dev.turbodl.plugin.parser.PlatformParserPlugin
import dev.turbodl.plugin.runtime.ext.ExtensionPoints
import org.json.JSONObject
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import com.yunget.app.data.analytics.analyticsRefinedErrorCategory
import com.yunget.app.data.analytics.analyticsSource
import com.yunget.app.data.plugin.sharedPluginRuntime
import com.yunget.app.util.DiagLog
import com.yunget.app.util.FlightRecorder
import com.yunget.app.util.TaskInspectionSnapshot
import dev.turbodl.plugin.runtime.ext.StrategyContext
import dev.turbodl.plugin.runtime.ext.StrategyPhase

/** 实时下载统计（用于 UI 展示速度/剩余时间/线程数） */
data class DownloadStats(
    val speed: Long = 0L,        // 字节/秒
    val remainMillis: Long = -1L, // 剩余时间（毫秒），未知为 -1
    /** 当前实际活动连接数；0 表示未知或尚未建立连接，不是虚拟出来的一路。 */
    val chunkCount: Int = 0,
    /** 当前配置的连接上限；0 表示该引擎没有提供可展示的上限。 */
    val connectionLimit: Int = 0,
    val diagnostics: DownloadDiagnostics? = null,
    val liveRecording: Boolean = false,
    val stageLabel: String = "",
    val stageCopiedBytes: Long = 0L,
    val stageTotalBytes: Long = 0L,
    val stageSpeedBytesPerSec: Long = 0L,
) {
    fun connectionSummary(): String = when {
        chunkCount > 0 && connectionLimit > 0 -> "$chunkCount/$connectionLimit 连接"
        chunkCount > 0 -> "$chunkCount 连接"
        connectionLimit > 0 -> "连接 --/$connectionLimit"
        else -> "连接 --"
    }
}

private const val TAG = "YunGet-DL"

/**
 * 诊断最多探活多少个候选任务。
 *
 * 每次探活只是一次 1 字节 Range 请求（几十毫秒），但任务多时逐个探完没意义 ——
 * 挑大的前几个即可，反正真正测的是"链接可用"这件事。
 */
private const val DIAG_PROBE_MAX_CANDIDATES = 8

/**
 * 「自动 DNS」的哨兵值（与设置页 `AUTO_DOH` 必须一致）。
 *
 * 设置里只存字符串，这里把它翻译成引擎的 `DnsMode.Auto`。
 * 用哨兵而非空串：空串已被「不使用 DoH」占用，两者语义不同。
 */
private const val AUTO_DOH_SENTINEL = "auto://best"

/**
 * 下载任务管理器（TurboDL 内核版）。
 *
 * 对 UI / ViewModel 暴露与旧 [LegacyDownloadManager] 完全一致的公开 API
 * （enqueue / start / pause / remove / stats / tasks / storagePermissionProvider），
 * 但把「协议层多线程下载」整体委托给 TurboDL 引擎（[TurboBootstrap] + [dev.turbodl.core.TurboClient]）。
 *
 * YunGet 侧仍自持：
 *  - Room 任务持久化与断点续传状态；
 *  - [DownloadService] 前台服务 + 通知节流 + 锁屏 WakeLock；
 *  - [DownloadSaver] 保存到 MediaStore / SAF（含存储权限动态申请）；
 *  - 网盘临时转存清理回调。
 *
 * TurboDL 侧负责：Range 分片并发 / 动态分段 / 分片级重试 / 全局限速 / 断点续传 /
 * HLS（经 turbo-plugin-hls 插件路由）/ 合并与字节级完整性校验。
 *
 * 任务 id 以 Room 自增 id 为准（UI 唯一标识）；内部维护 roomId → TurboDL taskId 映射。
 */
class TurboDownloadManager(
    private val context: Context,
    private val dao: DownloadTaskDao,
    /** 下载线程数提供者（设置页动态生效），默认 16 */
    private val threadProvider: () -> Int = { 16 },
    /** 自定义下载保存目录提供者（SAF tree Uri，可空）；null 时保存到系统默认 Download */
    private val saveDirProvider: () -> String? = { null },
    /** 最大同时下载任务数提供者（默认 3） */
    private val concurrencyProvider: () -> Int = { 3 },
    /** 全局下载速度限制提供者（字节/秒；0 = 不限速） */
    private val speedLimitProvider: () -> Long = { 0L },
    /** 下载失败后自动重试次数提供者（默认 3，上限 50） */
    private val retryCountProvider: () -> Int = { 3 },
    /** 锁屏后保持下载开关 */
    private val keepWhenLockedProvider: () -> Boolean = { true },
    /** 通知栏显示下载速度开关 */
    private val showSpeedProvider: () -> Boolean = { true },
    /** 通知栏显示百分比进度开关 */
    private val showPercentProvider: () -> Boolean = { true },
    /** 忽略 TLS 证书校验（抓包调试；隐藏菜单）*/
    private val ignoreSslProvider: () -> Boolean = { false },
    /** 自定义 DoH 服务器 URL 提供者（空/null = 系统 DNS） */
    private val dohUrlProvider: () -> String? = { null },
    /** 连接预热开关提供者（默认开） */
    private val warmUpProvider: () -> Boolean = { true },
    /** 慢启动开关提供者（默认关：云盘/直链大文件先按用户线程数起跑，自适应仍开启） */
    private val slowStartProvider: () -> Boolean = { false },
    /**
     * 引擎高级参数（全部可选，默认 null = 保持原有硬编码行为）。
     *
     * 这些旋钮以前直接写死在 [buildConfig] 里，界面上没有任何入口。
     * 用 provider 而不是一次性传值：改设置后 [refreshConfigIfChanged] 能立刻重建配置，
     * 不需要重启 App。
     */
    private val forceHttp1Provider: () -> Boolean = { true },
    private val dynamicSegmentationProvider: () -> Boolean = { true },
    private val segmentsPerConnectionProvider: () -> Int = { 4 },
    private val tailAssistProvider: () -> Boolean = { true },
    private val adaptiveConcurrencyProvider: () -> Boolean = { true },
    private val overlapMergeProvider: () -> Boolean = { false },
    private val bufferedSegmentWriteProvider: () -> Boolean = { false },
    private val backpressureFailuresProvider: () -> Int = { 0 },
    private val maxConnectionsPerHostProvider: () -> Int = { 0 },
    private val stallTimeoutMsProvider: () -> Long = { 45_000L },
    private val trustWeakValidatorProvider: () -> Boolean = { false },
    private val skipProbeWhenSizeKnownProvider: () -> Boolean = { true },

    // ---- 第二批：分片粒度 / 超时 / UA / HTTP 策略 ----
    // 默认值与 TurboConfig 的默认逐项一致，所以不传时行为与之前完全相同。
    private val blockSizeProvider: () -> Long = { 16L * 1024 * 1024 },
    private val minSegmentSizeProvider: () -> Long = { EngineDefaults.MIN_SEGMENT_SIZE },
    private val maxSegmentsPerTaskProvider: () -> Int = { 0 },
    private val maxSplitsPerSegmentProvider: () -> Int = { EngineDefaults.MAX_SPLITS_PER_SEGMENT },
    private val connectTimeoutMsProvider: () -> Long = { 15_000L },
    private val readTimeoutMsProvider: () -> Long = { 30_000L },
    private val probeTimeoutMsProvider: () -> Long = { 6_000L },
    private val probeRetriesProvider: () -> Int = { 1 },
    private val slowStartInitialProvider: () -> Int = { 0 },
    private val userAgentProvider: () -> String = { "" },
    private val httpVersionPolicyProvider: () -> Int = { 0 },
) : DownloadManager {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val pipelinePermits = PipelinePermits(concurrencyProvider)
    private val pipelineLeases = ConcurrentHashMap<Long, PipelinePermits.Lease>()
    private val sdkGenerations = ConcurrentHashMap<Long, Long>()
    private val turboGenerations = ConcurrentHashMap<Long, Long>()
    private val submittedRequests = ConcurrentHashMap<Long, DownloadRequest>()
    private val startJobs = ConcurrentHashMap<Long, kotlinx.coroutines.Job>()
    private val stoppingJobs = ConcurrentHashMap<Long, kotlinx.coroutines.Job>()
    private val pauseSerials = ConcurrentHashMap<Long, Long>()
    private val saveJobs = ConcurrentHashMap<Long, kotlinx.coroutines.Job>()
    private val controlLocks = ConcurrentHashMap<Long, Mutex>()
    private val pendingRemovals = ConcurrentHashMap.newKeySet<Long>()
    private val removalLock = Mutex()
    private val saveLock = Mutex()
    private val sourceRefreshAttempts = ConcurrentHashMap<Long, Int>()
    private val refreshCoordinator = SourceRefreshCoordinator()
    private val refreshTerminalStop = ConcurrentHashMap.newKeySet<Long>()
    private val stallRecoveryAttempts = ConcurrentHashMap<Long, Int>()
    private val rateLimitUntil = ConcurrentHashMap<Long, Long>()
    private val rateLimitFailures = ConcurrentHashMap<Long, Int>()
    private val sourceRateLimitUntil = ConcurrentHashMap<String, Long>()
    private val refreshJobs = ConcurrentHashMap<Long, kotlinx.coroutines.Job>()
    private val resumeResetAttempts = ConcurrentHashMap<Long, Int>()
    private val diagThrottleAt = ConcurrentHashMap<String, Long>()
    private val verifyingGenerations = ConcurrentHashMap<Long, Long>()
    private val lastProgressSample = ConcurrentHashMap<Long, Pair<Long, Long>>()
    private val taskActiveSinceMs = ConcurrentHashMap<Long, Long>()
    private val taskSources = ConcurrentHashMap<Long, String>()
    private val taskRecentFailuresMs = ConcurrentHashMap<Long, MutableList<Long>>()
    private val lastBlackboxInspectAtMs = java.util.concurrent.atomic.AtomicLong(0L)
    private var stallWatchdogJob: Job? = null
    private val sourceRefresher by lazy { CloudTaskRefresher(context) }
    private val networkReconnectMonitor by lazy {
        NetworkReconnectMonitor(context) { taskIds ->
            scope.launch {
                kotlinx.coroutines.delay(1_500L)
                for (taskId in taskIds) {
                    val task = dao.get(taskId) ?: continue
                    if (task.status == DownloadTaskEntity.STATUS_FAILED) {
                        DiagLog.i(context, DiagLog.Category.DOWNLOAD, "网络恢复，自动续传被中断的任务：id=$taskId")
                        start(taskId)
                    }
                }
            }
        }
    }
    private val nativePreview by lazy {
        NativePreview(
            context = context,
            speedLimit = speedLimitProvider,
            httpVersionPreference = httpVersionPolicyProvider,
            sftpConfig = {
                NativeSftpConfig(
                    username = settings.sftpUsername,
                    password = settings.sftpPassword,
                    knownHosts = settings.sftpKnownHosts,
                    publicKey = settings.sftpPublicKey,
                    privateKey = settings.sftpPrivateKey,
                )
            },
            sourceRefresher = { roomId, currentUrl, httpStatus, message ->
                handleNativeInPlaceRefresh(roomId, currentUrl, httpStatus, message)
            },
        )
    }

    /** Path A: 原生任务在内存里触发 401/403/410 时，经单飞协调器刷新后先落库再原位换源。 */
    private suspend fun handleNativeInPlaceRefresh(
        roomId: Long,
        currentUrl: String,
        httpStatus: Int,
        message: String,
    ): NativePreview.RefreshedNativeSource? {
        if (refreshTerminalStop.contains(roomId)) return null
        val capturedPauseSerial = pauseSerials[roomId] ?: 0L
        val task = dao.get(roomId) ?: return null
        val generation = task.attemptGeneration
        val headers = taskHeaders[roomId] ?: parseHeadersJson(task.requestHeadersJson)
        val outcome = refreshCoordinator.refreshSingleflight(
            taskId = roomId,
            previousUrl = currentUrl.ifBlank { task.url },
            previousHeaders = headers,
            httpStatus = httpStatus,
            reason = message,
        ) {
            sourceRefresher.refreshOutcome(task, headers, httpStatus, message)
        }
        return when (outcome) {
            is RefreshOutcome.Success -> {
                if ((pauseSerials[roomId] ?: 0L) != capturedPauseSerial || roomId in pendingRemovals || isShutdown) {
                    return null
                }
                val updated = dao.replaceSource(
                    roomId,
                    generation,
                    outcome.url,
                    JSONObject(outcome.headers as Map<*, *>).toString(),
                )
                if (updated <= 0) return null
                refreshCoordinator.markSourceReplaced(roomId)
                taskHeaders[roomId] = outcome.headers
                DiagLog.i(
                    context,
                    DiagLog.Category.DOWNLOAD,
                    formatStructuredDiag(
                        roomId = roomId,
                        task = task,
                        stage = "refresh_inplace_ok",
                        httpStatus = httpStatus,
                        detail = "source=${outcome.source} attempt=${refreshCoordinator.refreshAttempts(roomId)}",
                    ),
                )
                NativePreview.RefreshedNativeSource(outcome.url, outcome.headers)
            }
            is RefreshOutcome.PermanentReject,
            is RefreshOutcome.MissingContext,
            is RefreshOutcome.DuplicateUrl,
            is RefreshOutcome.PluginUnavailable,
            is RefreshOutcome.AuthRequired,
            is RefreshOutcome.BudgetExhausted,
            is RefreshOutcome.RateLimited -> {
                refreshTerminalStop.add(roomId)
                null
            }
            is RefreshOutcome.Failed -> null
        }
    }

    private fun sdkStarted(id: Long, generation: Long) {
        val now = System.currentTimeMillis()
        if (sdkGenerations.put(id, generation) == null) onTaskStarted(id)
        lastProgressSample.putIfAbsent(id, 0L to now)
        taskActiveSinceMs.putIfAbsent(id, now)
        ensureStallWatchdog()
    }

    private fun sdkFinished(id: Long, generation: Long? = sdkGenerations[id]) {
        if (generation != null && sdkGenerations.remove(id, generation)) {
            submittedRequests.remove(id)
            pipelineLeases.remove(id)?.release()
            verifyingGenerations.remove(id, generation)
            lastProgressSample.remove(id)
            taskActiveSinceMs.remove(id)
            onTaskFinished()
        }
    }

    private fun diagWarnThrottled(
        roomId: Long,
        reasonKey: String,
        category: DiagLog.Category,
        message: String,
        minIntervalMs: Long = 30_000L,
    ) {
        val key = "$roomId:$reasonKey"
        val now = System.currentTimeMillis()
        val prev = diagThrottleAt[key]
        if (prev != null && now - prev < minIntervalMs) return
        diagThrottleAt[key] = now
        DiagLog.w(context, category, message)
    }

    private fun sourceLabelOf(task: DownloadTaskEntity?): String {
        if (task == null) return "-"
        return RateLimitCooldown.sourceKey(task.platform, task.url)
            ?: task.platform.takeIf { it.isNotBlank() }
            ?: "-"
    }

    private fun summarizeError(detail: String?): String =
        detail.orEmpty().replace('\n', ' ').replace('\r', ' ').trim().take(160).ifBlank { "-" }

    private fun formatStructuredDiag(
        roomId: Long,
        task: DownloadTaskEntity?,
        stage: String,
        errorCode: Int = 0,
        httpStatus: Int? = null,
        conns: String = "-",
        detail: String? = null,
    ): String {
        val dl = lastSeenBytes[roomId] ?: task?.downloadedSize ?: 0L
        val total = taskSizes[roomId] ?: task?.totalSize ?: 0L
        return "id=$roomId source=${sourceLabelOf(task)} stage=$stage err=$errorCode " +
            "http=${httpStatus ?: 0} dl=$dl/$total conns=$conns msg=${summarizeError(detail)}"
    }

    private fun watchdogNetworkStage(roomId: Long): String? {
        if (roomId in pendingRemovals || verifyingGenerations.containsKey(roomId) || saveJobs.containsKey(roomId)) return null
        val engineId = turboIds[roomId] ?: return null
        val request = submittedRequests[roomId] ?: return null
        val native = nativePreview.diagnostics(engineId)
        if (native?.liveNetworkActive == true) return if (native.failureStage == "probing") "probing" else "network"
        if (native != null || (nativePreview.available && request.tags[NativePreviewRouting.TAG] == NativePreviewRouting.NATIVE)) {
            return null
        }
        return "network"
    }

    private fun ensureStallWatchdog() {
        if (stallWatchdogJob?.isActive == true) return
        stallWatchdogJob = scope.launch {
            while (isActive) {
                delay(5_000L)
                val activeIds = sdkGenerations.keys.toList()
                if (activeIds.isEmpty()) break
                val now = System.currentTimeMillis()
                for (roomId in activeIds) {
                    if (watchdogNetworkStage(roomId) == null) continue
                    val sample = lastProgressSample[roomId] ?: continue
                    val statsNow = _stats.value[roomId]
                    val speed = statsNow?.speed ?: 0L
                    if (now - sample.second > 20_000L && speed <= 0L) {
                        val task = runCatching { dao.get(roomId) }.getOrNull()
                        if (task != null && task.status == DownloadTaskEntity.STATUS_DOWNLOADING &&
                            task.pipelineStage == "NETWORK"
                        ) {
                            val elapsedSec = (now - sample.second) / 1000L
                            diagWarnThrottled(
                                roomId = roomId,
                                reasonKey = "stall",
                                category = DiagLog.Category.DOWNLOAD,
                                message = formatStructuredDiag(
                                    roomId = roomId,
                                    task = task,
                                    stage = "stalled",
                                    conns = statsNow?.connectionSummary() ?: "-",
                                    detail = "no byte growth for ${elapsedSec}s",
                                ),
                            )
                            if (now - sample.second >= 45_000L &&
                                (stallRecoveryAttempts[roomId] ?: 0) < 2 &&
                                refreshJobs[roomId]?.isActive != true
                            ) {
                                triggerStallRecovery(roomId, task, elapsedSec)
                            }
                        }
                    }
                }
                inspectActiveTasksThrottled(now)
            }
            stallWatchdogJob = null
        }
    }

    /**
     * 零进度停滞自愈：连续 >=45s 字节零增长且速率为 0 时（最多 2 次/停滞周期），
     * 暂停挂死的引擎句柄（保留断点），若支持换链则优先换取新直链，随后从断点自动续传。
     */
    private fun triggerStallRecovery(roomId: Long, task: DownloadTaskEntity, elapsedSec: Long) {
        val generation = sdkGenerations[roomId] ?: return
        val activeTurboId = turboIds[roomId] ?: return
        val pauseSerial = pauseSerials[roomId] ?: 0L
        val attempt = stallRecoveryAttempts.compute(roomId) { _, prev ->
            val next = (prev ?: 0) + 1
            if (next <= 2) next else prev
        } ?: return
        if (attempt > 2) return
        lastProgressSample[roomId] = (lastProgressSample[roomId]?.first ?: task.downloadedSize) to System.currentTimeMillis()
        val job = scope.launch(start = kotlinx.coroutines.CoroutineStart.LAZY) {
            if ((pauseSerials[roomId] ?: 0L) != pauseSerial || sdkGenerations[roomId] != generation) return@launch
            DiagLog.w(
                context,
                DiagLog.Category.DOWNLOAD,
                formatStructuredDiag(
                    roomId = roomId,
                    task = task,
                    stage = "stall_recover",
                    detail = "auto recovering stalled task (${elapsedSec}s, attempt=$attempt)",
                ),
            )
            val handoffHeld = sdkGenerations[roomId] == generation
            if (handoffHeld) onTaskStarted(roomId)
            try {
                client.pause(activeTurboId)
                client.awaitSettled(activeTurboId)
                clearSdkMapping(roomId, generation)
                sdkFinished(roomId, generation)
                if ((pauseSerials[roomId] ?: 0L) != pauseSerial) {
                    if (handoffHeld) onTaskFinished()
                    return@launch
                }
                val headers = taskHeaders[roomId] ?: parseHeadersJson(task.requestHeadersJson)
                val refreshed = runCatching { sourceRefresher.refresh(task, headers) }.getOrNull()
                val nextHeaders = if (refreshed != null &&
                    dao.replaceSource(
                        roomId,
                        generation,
                        refreshed.link.downloadUrl,
                        JSONObject(refreshed.headers as Map<*, *>).toString(),
                    ) > 0
                ) {
                    taskHeaders[roomId] = refreshed.headers
                    refreshed.headers
                } else {
                    headers
                }
                startTransfer(
                    roomId,
                    nextHeaders,
                    requiredPauseSerial = pauseSerial,
                    handoffKeepAliveHeld = handoffHeld,
                )
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                if (handoffHeld) onTaskFinished()
                throw cancelled
            } catch (err: Exception) {
                if (handoffHeld) onTaskFinished()
                DiagLog.w(context, DiagLog.Category.DOWNLOAD, "停滞自愈失败：id=$roomId ${err.message}")
            }
        }
        if (refreshJobs.putIfAbsent(roomId, job) == null) {
            job.invokeOnCompletion { refreshJobs.remove(roomId, job) }
            job.start()
        } else {
            job.cancel()
        }
    }

    private fun inspectActiveTasksThrottled(nowMs: Long, force: Boolean = false) {
        val prev = lastBlackboxInspectAtMs.get()
        if (!force && nowMs - prev < 5_000L) return
        if (!force && !lastBlackboxInspectAtMs.compareAndSet(prev, nowMs)) return
        if (force) lastBlackboxInspectAtMs.set(nowMs)

        val activeIds = sdkGenerations.keys.toList()
        if (activeIds.isEmpty()) return
        val snapshots = activeIds.mapNotNull { roomId ->
            val sample = lastProgressSample[roomId] ?: return@mapNotNull null
            val networkStage = watchdogNetworkStage(roomId)
            val stage = when {
                saveJobs.containsKey(roomId) -> "saving"
                verifyingGenerations.containsKey(roomId) -> "verifying"
                else -> networkStage
            }
            if (networkStage == null) {
                // 排队、退避与校验时间不能计入下一次有请求时的停滞时长。
                lastProgressSample.computeIfPresent(roomId) { _, previous -> previous.first to maxOf(previous.second, nowMs) }
            }
            if (stage == null) return@mapNotNull null
            val recentFailures = taskRecentFailuresMs[roomId]?.let { list ->
                synchronized(list) { list.toList() }
            }.orEmpty()
            TaskInspectionSnapshot(
                taskId = roomId,
                source = taskSources[roomId] ?: "unknown",
                stage = stage,
                downloadedBytes = lastSeenBytes[roomId] ?: sample.first,
                totalBytes = taskSizes[roomId] ?: 0L,
                activeSinceMs = taskActiveSinceMs[roomId] ?: sample.second,
                lastByteAdvanceAtMs = sample.second,
                recentFailureTimestampsMs = recentFailures,
                isActive = networkStage != null,
            )
        }
        if (snapshots.isEmpty()) return
        val freeCache = runCatching { turboCacheDir().usableSpace }.getOrDefault(0L)
        val freeExt = runCatching { Environment.getExternalStorageDirectory().usableSpace }.getOrDefault(0L)
        val hits = FlightRecorder.inspectActiveTasks(snapshots, freeCache, freeExt, nowMs)
        for (hit in hits) {
            diagWarnThrottled(
                roomId = hit.taskId,
                reasonKey = "bb_${hit.error}",
                category = DiagLog.Category.DOWNLOAD,
                message = "blackbox_anomaly id=${hit.taskId} src=${hit.source} stg=${hit.stage} err=${hit.error} ${hit.detail}",
            )
        }
    }

    private fun recordFailureTimestamp(roomId: Long, nowMs: Long): List<Long> {
        val list = taskRecentFailuresMs.getOrPut(roomId) { mutableListOf() }
        return synchronized(list) {
            list.removeAll { ts -> nowMs < ts || nowMs - ts > 60_000L }
            list.add(nowMs)
            list.toList()
        }
    }

    private fun isSameVolumeTarget(saveDirUri: String?): Boolean =
        saveDirUri.isNullOrBlank() || saveDirUri.contains("primary", ignoreCase = true)

    private fun effectiveUsableSpace(saveDirUri: String?): Long {
        val cacheUsable = runCatching {
            turboCacheDir().apply { mkdirs() }.usableSpace
        }.getOrDefault(0L)
        val sharedUsable = if (saveDirUri.isNullOrBlank()) {
            runCatching { Environment.getExternalStorageDirectory().usableSpace }.getOrDefault(0L)
        } else 0L
        return listOf(cacheUsable, sharedUsable).filter { it > 0L }.minOrNull() ?: 0L
    }

    private fun checkSpaceForTask(task: DownloadTaskEntity, knownSize: Long): String? {
        if (knownSize <= 0L) return null
        val saveDirUri = saveDirProvider()
        val usable = effectiveUsableSpace(saveDirUri)
        if (usable <= 0L) return null
        val remaining = (knownSize - task.downloadedSize.coerceAtLeast(0L)).coerceAtLeast(0L)
        if (isSameVolumeTarget(saveDirUri)) {
            val neededBytes = remaining + knownSize
            if (neededBytes + StoragePreflight.SAFETY_MARGIN_BYTES > usable) {
                return "存储空间不足：大文件下载及落盘需要约 ${StoragePreflight.formatSize(neededBytes)} 可用空间，" +
                    "当前可用 ${StoragePreflight.formatSize(usable)}，请清理空间后重试"
            }
            return null
        }
        return StoragePreflight.check(
            totalSize = knownSize,
            alreadyDownloaded = task.downloadedSize,
            usableBytes = usable,
        )
    }

    private fun checkSpaceBeforeSaving(payloadSize: Long): String? {
        if (payloadSize <= 0L) return null
        val saveDirUri = saveDirProvider()
        if (!isSameVolumeTarget(saveDirUri)) return null
        val usable = effectiveUsableSpace(saveDirUri)
        if (usable <= 0L) return null
        if (payloadSize + StoragePreflight.SAFETY_MARGIN_BYTES > usable) {
            return "存储空间不足：大文件落盘需要约 ${StoragePreflight.formatSize(payloadSize)} 可用空间，" +
                "当前可用 ${StoragePreflight.formatSize(usable)}，请清理空间后重试"
        }
        return null
    }

    private fun clearSdkMapping(id: Long, generation: Long) {
        val turboId = turboIds[id] ?: return
        if (turboGenerations[turboId] != generation) return
        if (turboIds.remove(id, turboId)) {
            turboIdToRoomId.remove(turboId, id)
            turboGenerations.remove(turboId)
        }
    }

    private fun completedCache(task: DownloadTaskEntity): File? =
        CompletedDownloadCache.resolve(task, turboCacheDir(), File(context.cacheDir, "media-processing"))


    /**
     * TurboDL 引导：装配 PluginHost + TurboClient + 基础插件。
     *
     * 额外装两个**引擎级原生插件**（都是可选模块，core 不认识它们）：
     *  - [HlsPlugin]：把 `.m3u8` 路由到 HLS 分片装配后端；
     *  - [PlatformParserPlugin]：注册微博/小红书/Pixiv 的链接解析器。
     *
     * 后者是本版本新加的：三个平台原先各自有一份宿主内置的 Kotlin 解析器，
     * 平台一改版就要发新版 App。改成插件后，引擎内核不认识任何平台，
     * 失效的解析器跟着引擎一起升级，不再绑 App 发版节奏。
     */
    private val bootstrap: TurboBootstrap = TurboBootstrap.create(
        config = buildConfig(),
        extraPlugins = listOf(PlatformParserPlugin()),
    )
    private val client get() = bootstrap.client

    init {
        networkReconnectMonitor.start()
        // 把应用侧插件宿主注册的下载后端接进引擎路由。引擎的 backendResolver 已被
        // TurboBootstrap 指向**引擎宿主**的注册表（HLS 后端在那里）；而 L2 插件装在
        // **应用侧**宿主（sharedPluginRuntime）—— 两个注册表互相独立，不做这一步，
        // 插件注册的后端对引擎永远是不可见的（P16"机制完整、接线缺失"的另一半）。
        // 组合解析器：引擎宿主优先，应用侧宿主兜底；两边都不认领 → 引擎内置后端。
        runCatching {
            val engineResolver = bootstrap.client.backendResolver
            bootstrap.client.backendResolver = dev.turbodl.core.BackendResolver { request ->
                if (request.tags[NativePreviewRouting.TAG] == NativePreviewRouting.NATIVE) {
                    nativePreview.backend
                } else engineResolver?.resolve(request)
                    ?: com.yunget.app.data.plugin.sharedPluginRuntime(context)
                        .host?.extensions
                        ?.let { dev.turbodl.plugin.runtime.ext.BackendRegistry(it) }
                        ?.resolve(request)
            }
            DiagLog.i(context, DiagLog.Category.PLUGIN, "已接上插件后端路由（引擎宿主 + 应用插件宿主）")
        }.onFailure {
            DiagLog.w(context, DiagLog.Category.PLUGIN, "插件后端路由接线失败（不影响内置下载）：${it.message}")
        }
    }

    /** 分片临时目录根（应用专属缓存，避免被系统 tmpdir 清理）。 */
    private fun chunkWorkDir(): File =
        File(context.externalCacheDir ?: context.cacheDir, "turbodl_chunks")

    /** 实时统计（UI）*/
    private val _stats = MutableStateFlow<Map<Long, DownloadStats>>(emptyMap())
    override val stats: StateFlow<Map<Long, DownloadStats>> = _stats.asStateFlow()
    private val terminalDetails = object : LinkedHashMap<Long, DownloadDiagnostics>() {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<Long, DownloadDiagnostics>?) = size > 128
    }

    override fun terminalDiagnostics(id: Long): DownloadDiagnostics? = synchronized(terminalDetails) {
        terminalDetails[id]
    }

    override suspend fun finishRecording(id: Long): Boolean =
        turboIds[id]?.let { nativePreview.finishRecording(it) } ?: false

    /** 任务列表（Room Flow 直通）*/
    override val tasks: Flow<List<DownloadTaskEntity>> = dao.observeAll()

    /** 存储权限检查（UI 注入）；Android 10+ 或已授权返回 true。 */
    override var storagePermissionProvider: suspend () -> Boolean = { true }

    /** roomId → TurboDL taskId */
    private val turboIds = ConcurrentHashMap<Long, Long>()
    /** TurboDL taskId → roomId（反向映射，避免每个进度回调 O(n) 遍历）*/
    private val turboIdToRoomId = ConcurrentHashMap<Long, Long>()
    /** roomId → 请求头（暂停/恢复复用）*/
    private val taskHeaders = ConcurrentHashMap<Long, Map<String, String>>()
    /** roomId → 已知大小 */
    private val taskSizes = ConcurrentHashMap<Long, Long>()
    /** roomId → 文件名缓存（事件回调/通知里避免再走 suspend DAO）*/
    private val taskNames = ConcurrentHashMap<Long, String>()
    /** roomId → 完成回调（成功/删除时清理网盘临时转存）*/
    private val taskCallbacks = ConcurrentHashMap<Long, suspend () -> Unit>()
    /** roomId → TurboDL 下载到的临时文件 */
    private val turboOutputs = ConcurrentHashMap<Long, File>()
    /** roomId → 命中「Server ignored requested Range」后已降级单连接整文件流重试一次 */
    private val singleConnFallback = ConcurrentHashMap<Long, Boolean>()

    // ---------- 外部下载引擎（Gopeed）路由状态 ----------
    //
    // 为什么要有这一套：设置页的 `downloadEngine` 选了 Gopeed 时，「执行」这一层交给 Gopeed 内核
    // （进程内 gomobile 核心），TurboDL 完全不参与；但任务登记/落库/进度/前台服务/清理回调
    // 与内置路径**完全一致**，所以这里只加路由与同步，不改动既有的 TurboDL 路径。

    /** 下载设置（引擎选择等）；管理器是长生命周期对象，懒读一次即可 */
    private val settings by lazy { SettingsRepository(context) }

    /**
     * roomId → Gopeed 引擎任务 ID 的内存索引。
     *
     * DB 的 `engineTaskId` 才是持久化真源（进程重启后靠它找回任务），这里只给
     * pause/remove 这类**同步**入口做判断，避免在主线程上查库。
     */
    private val taskEngineIds = ConcurrentHashMap<Long, String>()

    /**
     * roomId → 引擎任务的落盘目录（建任务时确定）。
     *
     * 完成时要拼「真实保存路径」，而 [GopeedEngine.resolveDownloadDir] 可能因为用户中途改设置
     * 或权限变化而返回**另一个**目录 —— 引擎产物在哪个目录是建任务那一刻定下的，必须记住。
     */
    private val taskEngineDirs = ConcurrentHashMap<Long, File>()

    /**
     * 已经计入「前台服务保活」的引擎任务。
     *
     * 引擎任务不走 TurboDL 的事件回调路径，保活必须自己配对：**加入时**才拉起前台服务 + WakeLock，
     * **移除时**才允许释放。用集合的 add/remove 返回值去重，保证无论从哪条路径终结
     * （完成 / 失败 / 用户暂停 / 用户删除 / 引擎侧自己变 pause）都只扣一次。
     */
    private val engineKeepAliveIds = java.util.concurrent.ConcurrentHashMap.newKeySet<Long>()

    /** 引擎任务进度同步协程（同一时刻只跑一个；没有可同步任务时自己退出） */
    private var engineSyncJob: Job? = null

    /**
     * roomId → 引擎侧最近一次被处理的状态（"running"/"pause"/"wait"…）。
     *
     * 只用于「状态没变就不写库」：引擎的 pause/wait 会持续多轮，每轮都写库等于每 700ms
     * 触发一次全表 Flow 重发 → 主线程重组整个下载列表。
     */
    private val engineLastEngineStatus = ConcurrentHashMap<Long, String>()

    /** roomId → 恢复引擎任务过渡截止时间戳（防止继续刚发起时旧 `"pause"` 轮询误撤保活） */
    private val engineResumingUntil = ConcurrentHashMap<Long, Long>()

    /** 引擎任务同步间隔（毫秒）：调用是本进程内分发、不走网络，可以问得勤一点 */
    private val engineSyncIntervalMs = 700L

    /**
     * 引擎「启动 + 建任务」的串行锁。
     *
     * [GopeedEngine.start] 的幂等判断是「先读状态、再启动」，不是原子的：并发进入会重复加载 .so、
     * 重复启动（Go 侧直接报错）。整目录批量入队时多条任务会并发走到这里，必须有这道闸。
     */
    private val engineLock = Mutex()

    /** 前台服务任务计数 */
    private val activeTaskCount = java.util.concurrent.atomic.AtomicInteger(0)
    /** 通知节流：按 roomId 分别记录上次通知时间，避免多任务互相干扰 */
    private val notifyThrottleMs = 1000L
    private val lastNotifyTsByTask = ConcurrentHashMap<Long, Long>()
    /** 进度写库节流：按 roomId 记录上次写入时间/字节，避免高频 DB 竞争 */
    private val lastDbWriteTs = ConcurrentHashMap<Long, Long>()
    private val lastDbWriteBytes = ConcurrentHashMap<Long, Long>()

    /**
     * 每条任务**最近一次**由引擎上报的字节数（不节流，只在内存里记一个数）。
     *
     * 为什么需要它：列表上的「已下载」读的是**库里的值**，而库是靠上面那套时间节流写的
     * （正常下载时它落后真实进度若干秒的传输量，这在下载中无害 —— 下一个节拍就补上了）。
     * 但任务一旦暂停就再也不会收到进度事件，那个落后值会被**永久冻在列表上**：
     * 界面上写着「已暂停 · 9.2 MB」，磁盘上其实已经有 24.8 MB。用户点继续，引擎从磁盘真实
     * 字节起步上报，数字当场跳到 24.8 MB —— 看起来就像"进度倒退/断点续传没生效"。
     * （2026-10-09 实测：暂停显示 9.2 MB，日志里引擎恢复时的首个上报是 24767785。）
     *
     * 所以暂停/失败/删除这些**状态切换点**要把此刻的值补写一次，不能只靠节流。
     */
    private val lastSeenBytes = ConcurrentHashMap<Long, Long>()

    companion object {
        /**
         * 进度落盘的时间间隔（毫秒）。**这是唯一节流条件**。
         *
         * 每次写库都会触发 `observeAll()` 的 Flow 重发 → 主线程重组整个下载列表。
         * 取 800ms：既让「杀掉进程后重进」看到的进度足够新，又把列表重组频率
         * 压到人眼无感的水平（约 1.25 次/秒，与下载速度无关）。
         */
        private const val DB_WRITE_INTERVAL_MS = 800L
        private const val MAX_AUTO_SOURCE_REFRESHES = 2

        /**
         * 判"这是视频"用的扩展名。
         *
         * 插件按约定应该在 `tags.kind` 里声明媒体类型，但**没写**时这里要有个判据 ——
         * 猜成视频的代价（走预览合轨那条重路径）比猜成图片大，所以列表刻意保守：
         * 只认确定是视频容器的后缀，其余一律当图片。
         */
        private val VIDEO_EXTENSIONS = listOf(
            ".mp4", ".mkv", ".webm", ".mov", ".flv", ".ts", ".m4v", ".m3u8", ".avi",
        )
    }

    /** 启动阶段诊断：Metadata(探测完成)时刻，用于在首个 Progress 时算出「首字节耗时」。任务结束即清。 */
    private val metadataAtMs = ConcurrentHashMap<Long, Long>()

    @Volatile
    private var lastConfigSignature: String = ""

    init {
        // 监听 TurboDL 事件流：桥接进度到 UI stats、驱动持久化与完成保存。
        scope.launch {
            client.events.collect { ev -> onTurboEvent(ev) }
        }
        // 引擎任务也接上进度同步：应用重启后引擎里未完成的任务（引擎自己持久化在它的 store 里）
        // 必须继续回写本地记录，否则界面上的进度会永远停在重启前那一刻。
        startEngineSync()
    }

    // ---------- 配置映射 ----------

    private fun buildConfig(): TurboConfig = TurboConfig(
        maxConnectionsPerTask = threadProvider().coerceIn(1, SettingsRepository.COMPAT_DOWNLOAD_THREADS),
        maxConcurrentTasks = concurrencyProvider().coerceIn(1, 64),
        globalSpeedLimitBytesPerSec = speedLimitProvider().coerceAtLeast(0L),
        maxRetries = retryCountProvider().coerceIn(0, 50),
        dynamicSegmentation = dynamicSegmentationProvider(),
        // 每连接几块：保证设定的线程数全部有活干（块数 = 线程数×4），
        // 且多余块供快连接工作窃取，消除慢连接长尾。
        segmentsPerConnection = segmentsPerConnectionProvider().coerceIn(1, 16),
        // 强制 HTTP/1.1（默认开）：HTTP/2 会把所有分片多路复用到单条 TCP 连接，
        // 共享单个拥塞窗口 → 开几十线程也只有单连接速度（GitHub / 多数 CDN 均启用 h2）。
        forceHttp1 = forceHttp1Provider(),
        // 背压降并发（默认 0 = 关闭）：网盘 CDN 频繁 502/503，开启后线程只降难升，
        // 是"下到后面速度暴跌"的主因；改为仅靠分片重试处理暂时错误，不动并发。
        backpressureConsecutiveFailures = backpressureFailuresProvider().coerceIn(0, 16),
        // 默认不设 per-host 上限：单个下载的所有分片都是同一 host，若在此设小值（如 16）
        // 会把每个下载直接限死到该值（表现为"设 64 只跑 16、速度暴跌"）。
        maxConnectionsPerHost = maxConnectionsPerHostProvider().coerceIn(0, 256),
        // 分片临时目录放应用专属缓存，避免系统 tmpdir 被清理导致断点丢失。
        workDir = chunkWorkDir(),
        proxy = ProxyMode.System,
        // DNS：
        //  - 设置为「自动」哨兵 → DnsMode.Auto（并发探测最快的公共 DoH，失败回退系统 DNS）
        //  - 配了具体 DoH 地址 → DnsMode.DoH（用户显式指定）
        //  - 未配置 → DnsMode.System
        dns = when (val d = dohUrlProvider()?.takeIf { it.isNotBlank() }) {
            null -> DnsMode.System
            AUTO_DOH_SENTINEL -> DnsMode.Auto()
            else -> DnsMode.DoH(d)
        },
        warmUpConnections = warmUpProvider(),
        slowStart = slowStartProvider(),
        trustAllCerts = ignoreSslProvider(),
        tailAssist = tailAssistProvider(),
        adaptiveConcurrency = adaptiveConcurrencyProvider(),
        // 云取的主要负载是网盘/直链大文件：自适应保持开启，但必须先从
        // 用户设定的线程数起跑，再在聚合限速时向下收敛。
        adaptiveConcurrencyMode = AdaptiveConcurrencyMode.DOWNWARD,
        overlapMerge = overlapMergeProvider(),
        bufferedSegmentWrite = bufferedSegmentWriteProvider(),
        stallTimeoutMs = stallTimeoutMsProvider().coerceIn(0L, 300_000L),
        skipProbeWhenSizeKnown = skipProbeWhenSizeKnownProvider(),
        // 弱校验器续传策略（TurboDL 0.2.0-rc12 新增，默认 false）。
        // 服务器只回 Content-Length、无 ETag/Last-Modified 时，续传令牌退化为 len=N。
        // 此时「服务器换了同样大小的新文件」检测不到 → 旧分片被复用 → 合并出静默损坏的文件，
        // 而最终长度校验恰好通过。false = 丢弃旧分片重下（正确性优先）。
        //
        // 代价：弱校验器来源的下载在**被中断后恢复**时会重下（分片目录已在完成后清理，
        // 因此正常完成的任务不受影响）。若你的来源普遍不提供 ETag/Last-Modified
        // 且更在意省流量，可显式改为 true 并自行承担损坏风险。
        trustWeakValidator = trustWeakValidatorProvider(),

        // ---- 第二批：此前完全没传给引擎，一直跑的是引擎默认值 ----
        // 分片粒度：blockSize 是"单块别太大"的上限，minSegmentSize 是"别切太碎"的下限，
        // maxSegmentsPerTask=0 表示不限总数（由 blockSize 间接约束）。
        blockSize = blockSizeProvider().coerceAtLeast(4096L),
        minSegmentSize = minSegmentSizeProvider().coerceAtLeast(4096L),
        maxSegmentsPerTask = maxSegmentsPerTaskProvider().coerceAtLeast(0),
        maxSplitsPerSegment = maxSplitsPerSegmentProvider().coerceIn(0, 16),
        // 超时：connect 决定"连不上"多快暴露，read 决定"接了不发"多久放弃，
        // probe 决定首字节探测等多久（引擎要求 >=1000ms）。
        connectTimeoutMs = connectTimeoutMsProvider().coerceIn(1_000L, 120_000L),
        readTimeoutMs = readTimeoutMsProvider().coerceIn(5_000L, 600_000L),
        probeTimeoutMs = probeTimeoutMsProvider().coerceAtLeast(1_000L),
        probeRetries = probeRetriesProvider().coerceAtLeast(0),
        // 慢启动的起点并发：0 = 引擎自行决定。不设它，「慢启动」开关只有半截效果。
        slowStartInitial = slowStartInitialProvider().coerceAtLeast(0),
        // UA：空串表示沿用引擎默认的桌面 Chrome UA。
        // 引擎 0.2.3.0 的 UA 协商以此为起点，被 403 时自动降级到 curl/aria2。
        userAgent = userAgentProvider().takeIf { it.isNotBlank() }
            ?: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
                "(KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36",
        // HTTP 版本策略（三态）。
        //
        // 引擎 0.2.3.1 起用 UNSET 区分"没设置"，只有 UNSET 才会被 forceHttp1 推导。
        // App 侧用户看到的是明确的三个选项，所以这里**永远传显式值**，
        // 不再让 forceHttp1 参与 —— 否则"选 AUTO"会被那个布尔开关悄悄改写成
        // FORCE_HTTP2（这正是用户实际遇到的问题）。
        //
        // 0 = AUTO          ：分片并发走 h1，探测与单流回退允许 h2
        // 1 = FORCE_HTTP1   ：全部强制 h1
        // 2 = FORCE_HTTP2   ：全部允许 h2
        httpVersionPolicy = when (httpVersionPolicyProvider()) {
            1 -> HttpVersionPolicy.FORCE_HTTP1
            2 -> HttpVersionPolicy.FORCE_HTTP2
            else -> HttpVersionPolicy.AUTO
        },
    )

    /**
     * 【开发诊断】状态与结果都**挂在管理器上**（而不是界面的 remember 里）——
     * 否则用户一切页面/退出设置页，状态就丢了，"跑没跑完"无从判断。
     */
    @Volatile
    override var diagnoseStatus: String? = null
        private set

    @Volatile
    override var diagnoseLastResult: String? = null
        private set

    /** 诊断目标：任务的链接、请求头与已知大小。 */
    private data class DiagTarget(
        val id: Long,
        val fileName: String,
        val url: String,
        val headers: Map<String, String>,
        val knownSize: Long,
    )

    /** 文件太小的话，固定时长窗口内会下完 → 速率不可比（见 [pickDiagTarget] 注释）。 */
    private fun sizeWarning(knownSize: Long): String =
        if (knownSize in 1..(64L * 1024 * 1024)) {
            "⚠ 该文件仅 ${knownSize / 1048576} MB，可能在窗口内下完导致数据不可比；" +
                "建议改用 ≥200MB 的任务复测。\n\n"
        } else ""

    /**
     * 【开发诊断】按"最可能成功"的顺序尝试任务，返回第一个**链接仍然可用**的目标。
     *
     * 【为什么必须探活】任务表存的是**取链时刻的签名直链**：夸克 `__puus` 约 3 小时过期，
     * 且分享转存类任务在下载完成后会**删掉云端临时目录** —— 那条直链永久失效。
     * 实测事故：诊断拿这种死链连跑 4 档 × 15 秒，最后只给出"四档全 0 + 样本不足"，
     * 用户白等 1 分钟还看不出是链接的问题。
     *
     * 【为什么要重新取链】仅探活还不够：用户的旧任务**迟早全部过期**
     * （网盘直链本就是短时的），那时诊断会一律报"没有链接可用的任务"——
     * 表面看就是"功能用不了"。故先按任务里存的 URL 探活，
     * 失败时通过 [freshUrlProvider] 用**当前登录态**重新取一次直链再探。
     *
     * 取到新链后**只用于本次诊断**，不回写任务表：任务的 URL 属于该任务自身的取链时刻，
     * 擅自改写会让"暂停/续传"等操作落到用户没预期的地址上。
     */
    private suspend fun pickAliveDiagTarget(
        freshUrlProvider: suspend (taskId: Long) -> String? = { null },
    ): DiagTarget? {
        val tasks = dao.getAllOnce()
        fun sizeOf(t: DownloadTaskEntity) = taskSizes[t.id] ?: t.totalSize.takeIf { it > 0 } ?: -1L
        // 排序：先按"最新创建"（直链有时效，越新越可能还有效），再按大小降序
        // （太小的文件在窗口内会下完，速率不可比）。
        val pool = tasks.filter { it.status != DownloadTaskEntity.STATUS_COMPLETED }
            .ifEmpty { tasks }
            .sortedWith(compareByDescending<DownloadTaskEntity> { it.createTime }
                .thenByDescending { sizeOf(it) })
        if (pool.isEmpty()) return null

        var lastReason: String? = null
        var refreshTried = 0
        var refreshSucceeded = 0
        for (t in pool.take(DIAG_PROBE_MAX_CANDIDATES)) {
            val headers = taskHeaders[t.id] ?: parseHeadersJson(t.requestHeadersJson)
            val stored = TurboDiagnostics.checkReachableAsync(t.url, headers)
            if (stored == null) {
                return DiagTarget(t.id, t.fileName, t.url, headers, sizeOf(t))
            }
            lastReason = stored
            Log.i(TAG, "诊断候选不可用（存库直链）task=${t.id} ${t.fileName.take(40)} 原因=$stored")

            // 存库直链失效 → 用当前登录态重新取一次（这正是修复"功能用不了"的关键）
            refreshTried++
            val fresh = runCatching { freshUrlProvider(t.id) }.getOrNull()
            if (fresh.isNullOrBlank()) continue
            val freshBad = TurboDiagnostics.checkReachableAsync(fresh, headers)
            if (freshBad == null) {
                refreshSucceeded++
                Log.i(TAG, "诊断候选已重新取链 task=${t.id} ${t.fileName.take(40)}")
                return DiagTarget(t.id, t.fileName, fresh, headers, sizeOf(t))
            }
            lastReason = freshBad
            Log.i(TAG, "诊断候选重新取链后仍不可用 task=${t.id} 原因=$freshBad")
        }

        diagnoseStatus = "❌ 没有链接可用的任务（试了 ${minOf(pool.size, DIAG_PROBE_MAX_CANDIDATES)} 个" +
            if (refreshTried > 0) "，其中 $refreshTried 个尝试重新取链、成功 $refreshSucceeded 个" else "" +
            "）：${lastReason ?: "未知原因"}\n。若刚解析过链接仍失败，可能是该网盘登录态已过期 —— " +
            "请到「网盘」页确认登录状态，或换一个较大的分享文件新建下载任务后再诊断。"
        return null
    }

    /**
     * 【开发诊断】并发任务扫描：固定每任务连接数，只改**同时下载的任务数**（1/2/3）。
     *
     * 回答连接数扫描回答不了的问题：这个固定速率是**单文件上限**（多任务可叠加 → 想更快就并行多任务）
     * 还是 **IP/账户总量上限**（多任务无用 → 任何客户端手段都突破不了）。
     */
    override suspend fun diagnoseConcurrentTasks(
        taskCounts: List<Int>,
        connectionsPerTask: Int,
        windowMs: Long,
        freshUrlProvider: suspend (taskId: Long) -> String?,
    ): String {
        val target = pickAliveDiagTarget(freshUrlProvider) ?: run {
            if (diagnoseStatus == null) {
                diagnoseStatus = "❌ 没有可用的任务：先添加一个下载任务，再跑诊断。"
            }
            return diagnoseStatus!!
        }
        diagnoseLastResult = null
        diagnoseStatus = "运行中（并发任务）0/${taskCounts.size}：准备…"
        Log.i(
            TAG,
            "=== 并发任务诊断开始 task=${target.id} url=${target.url.take(100)} " +
                "任务数=$taskCounts 每任务连接=$connectionsPerTask 每档=${windowMs}ms ==="
        )
        var done = 0
        val results = runCatching {
            TurboDiagnostics.sweepConcurrentTasks(
                url = target.url,
                headers = target.headers,
                knownSize = target.knownSize,
                taskCounts = taskCounts,
                connectionsPerTask = connectionsPerTask,
                windowMs = windowMs,
                workDir = chunkWorkDir(),
            ) { r ->
                done += 1
                diagnoseStatus = "运行中（并发任务）$done/${taskCounts.size}：${r.axisLabel} → %.2f MB/s"
                    .format(r.mbPerSec)
                Log.i(TAG, "并发任务诊断: $r")
            }
        }.getOrElse { e ->
            Log.w(TAG, "并发任务诊断失败: ${e.message}")
            diagnoseStatus = "❌ 诊断失败：${e.message}"
            return diagnoseStatus!!
        }
        val verdict = TurboDiagnostics.interpretConcurrent(results)
        Log.i(TAG, "并发任务诊断判读: $verdict")

        val text = buildString {
            appendLine("云取 · 并发任务诊断（每任务 $connectionsPerTask 连接）")
            appendLine("时间：${java.text.SimpleDateFormat("yyyy-MM-dd HH:mm:ss", java.util.Locale.CHINA).format(java.util.Date())}")
            appendLine("任务：${target.fileName.ifBlank { target.url.take(60) }}")
            appendLine("文件大小：${if (target.knownSize > 0) "${target.knownSize / 1048576} MB" else "未知"}")
            appendLine("档位：${taskCounts.joinToString(" / ")} 个任务并行（每档 ${windowMs / 1000}s）")
            appendLine()
            append(sizeWarning(target.knownSize))
            results.forEach { appendLine(it.toString()) }
            appendLine()
            append(verdict)
        }
        diagnoseLastResult = text
        // 【必须切 IO】调用方（设置页 scope.launch）在主线程，这里 mkdirs + writeText 是磁盘 I/O。
        val savedPath = runCatching {
            withContext(Dispatchers.IO) {
                val dir = File(context.getExternalFilesDir(null), "diagnostics").apply { mkdirs() }
                val f = File(dir, "concurrent-sweep-${System.currentTimeMillis()}.txt")
                f.writeText(text)
                f.absolutePath
            }
        }.getOrNull()
        Log.i(TAG, "并发任务诊断结果已写入：${savedPath ?: "(落盘失败)"}")
        diagnoseStatus = "✅ 已完成（并发任务 ${results.size} 档）" +
            if (savedPath != null) " · 结果文件：$savedPath" else " · 结果见日志"
        return text
    }

    /**
     * 【开发诊断】用最近一个任务（优先未完成的）的**真实链接**做连接数扫描，返回可读报告。
     *
     * 为什么必须在手机上跑：夸克等网盘的直链带签名/Cookie，且限速行为与出口 IP 相关 ——
     * 只有在真实设备 + 真实链接上测，曲线才有意义（回环或代理都测不出真实模型）。
     *
     * 只改连接数、其他配置不变，每档跑固定窗口后取消（**不会**下完整个文件）。
     * 曲线形状的判读见 `TurboDiagnostics.interpret`：
     * 线性上升=每连接限速；持平=按 IP 聚合限速；先升后降=对并发有惩罚。
     *
     * 结果会：① 写入应用外部目录的文件（可直接取走）② 写进日志（可随"导出日志"回传）
     * ③ 保留在 [diagnoseLastResult] 供界面随时查看/分享。
     */
    override suspend fun diagnoseConnections(
        // 档位上限压到 64：连接数拉满容易触发网盘风控（用户 2026-09-17 明确要求）。
        // 8/16/32/64 四点已足够看出单调性/平坦/拐点三种形状。
        tiers: List<Int>,
        windowMs: Long,
        urlOverride: String?,
        freshUrlProvider: suspend (taskId: Long) -> String?,
    ): String {
        // 指定了链接：直接探活并使用（用于"任务直链都已过期"时的兜底）
        val overridden = urlOverride?.takeIf { it.isNotBlank() }?.let { url ->
            val bad = TurboDiagnostics.checkReachableAsync(url)
            if (bad == null) {
                DiagTarget(0L, "（指定链接）", url, emptyMap(), -1L)
            } else {
                diagnoseStatus = "❌ 指定的链接不可用：$bad"
                return diagnoseStatus!!
            }
        }
        val target = overridden ?: pickAliveDiagTarget(freshUrlProvider) ?: run {
            if (diagnoseStatus == null) {
                diagnoseStatus = "❌ 没有可用的任务：先添加一个下载任务，再用它的链接做诊断。"
            }
            return diagnoseStatus!!
        }
        val headers = target.headers
        val known = target.knownSize

        diagnoseLastResult = null
        diagnoseStatus = "运行中 0/${tiers.size}：准备…"
        Log.i(
            TAG,
            "=== 连接数诊断开始 task=${target.id} url=${target.url.take(100)} " +
                "knownSize=$known 档位=$tiers 每档=${windowMs}ms ==="
        )
        var done = 0
        val results = runCatching {
            TurboDiagnostics.sweepConnections(
                url = target.url,
                headers = headers,
                knownSize = known,
                tiers = tiers,
                windowMs = windowMs,
                workDir = chunkWorkDir(),
            ) { r ->
                done += 1
                diagnoseStatus = if (r.error != null) {
                    "运行中 $done/${tiers.size}：连接=${r.connections} ❌ ${r.error}"
                } else {
                    "运行中 $done/${tiers.size}：连接=${r.connections} → %.2f MB/s".format(r.mbPerSec)
                }
                Log.i(TAG, "连接数诊断: $r")
            }
        }.getOrElse { e ->
            Log.w(TAG, "连接数诊断失败: ${e.message}")
            diagnoseStatus = "❌ 诊断失败：${e.message}"
            return diagnoseStatus!!
        }
        val verdict = TurboDiagnostics.interpret(results)
        Log.i(TAG, "连接数诊断判读: $verdict")

        val text = buildString {
            appendLine("云取 · 连接数诊断")
            appendLine("时间：${java.text.SimpleDateFormat("yyyy-MM-dd HH:mm:ss", java.util.Locale.CHINA).format(java.util.Date())}")
            appendLine("任务：${target.fileName.ifBlank { target.url.take(60) }}")
            appendLine("文件大小：${if (target.knownSize > 0) "${target.knownSize / 1048576} MB" else "未知"}")
            appendLine("档位：${tiers.joinToString(" / ")}（每档 ${windowMs / 1000}s）")
            appendLine()
            append(sizeWarning(target.knownSize))
            results.forEach { appendLine(it.toString()) }
            appendLine()
            append(verdict)
        }
        diagnoseLastResult = text

        // 落盘：结果文件放在应用外部目录，文件管理器可直接取走（通知里会给路径）。
        // 【必须切 IO】调用方（设置页 scope.launch）在主线程，这里 mkdirs + writeText 是磁盘 I/O。
        val savedPath = runCatching {
            withContext(Dispatchers.IO) {
                val dir = File(context.getExternalFilesDir(null), "diagnostics").apply { mkdirs() }
                val f = File(dir, "conn-sweep-${System.currentTimeMillis()}.txt")
                f.writeText(text)
                f.absolutePath
            }
        }.getOrNull()
        Log.i(TAG, "连接数诊断结果已写入：${savedPath ?: "(落盘失败)"}")

        diagnoseStatus = "✅ 已完成（${results.size} 档）" +
            if (savedPath != null) " · 结果文件：$savedPath" else " · 结果见日志"
        return text
    }

    /** 每次入队/开始前按当前设置热更新引擎配置（限速/并发/线程/忽略SSL 即时生效）。 */
    private fun refreshConfigIfChanged() {
        val cfg = buildConfig()
        // 签名覆盖所有会影响下载行为的字段（原先只有 5 个，forceHttp1/segmentsPerConnection 等改了不生效）。
        // 新增的高级旋钮也必须进签名，否则"改了没反应"会再犯一次。
        val sig = listOf(
            cfg.maxConnectionsPerTask, cfg.maxConcurrentTasks, cfg.globalSpeedLimitBytesPerSec,
            cfg.maxRetries, cfg.trustAllCerts, cfg.forceHttp1, cfg.segmentsPerConnection,
            cfg.dynamicSegmentation, cfg.backpressureConsecutiveFailures, cfg.maxConnectionsPerHost,
            (cfg.dns as? DnsMode.DoH)?.dohUrl ?: "system",
            cfg.warmUpConnections, cfg.slowStart,
            cfg.tailAssist, cfg.adaptiveConcurrency, cfg.overlapMerge, cfg.bufferedSegmentWrite,
            cfg.stallTimeoutMs, cfg.skipProbeWhenSizeKnown, cfg.trustWeakValidator,
            // 第二批旋钮：漏进签名就等于"改了没反应"（这个坑已经踩过一次）
            cfg.blockSize, cfg.minSegmentSize, cfg.maxSegmentsPerTask, cfg.maxSplitsPerSegment,
            cfg.connectTimeoutMs, cfg.readTimeoutMs, cfg.probeTimeoutMs, cfg.probeRetries,
            cfg.slowStartInitial, cfg.userAgent, cfg.httpVersionPolicy,
        ).joinToString("|")
        if (sig != lastConfigSignature) {
            lastConfigSignature = sig
            client.updateConfig(cfg)
        }
    }

    // ---------- 公开 API（与 LegacyDownloadManager 一致）----------

    /**
     * 释放本管理器持有的全部资源（引擎、OkHttp 连接池与线程、事件收集协程、WakeLock）。
     *
     * 【为什么必须有】管理器在 `MainScreen` 里用 `remember {}` 创建，而 `remember` 无 key：
     * Activity 每次重建（旋转屏幕、改主题/图标、系统回收重建）都会 new 一个新实例。
     * 旧实例若不被释放，它的 TurboClient（含两个 OkHttpClient 的 Dispatcher 线程池与连接池）
     * 与 `client.events.collect` 协程会**永久残留**——长跑下来就是无界增长。
     *
     * 幂等：重复调用安全（内部各步都做了容错；[TurboBootstrap.shutdown] 自身可重复进入）。
     */
    /**
     * 用**插件注册的链接解析器**解析一条分享链接。
     *
     * ## 为什么走引擎扩展点
     *
     * 微博/小红书/Pixiv 的解析是 `turbo-plugin-parser`（引擎级原生插件）在做，
     * 与 HLS 后端同一套机制 —— 宿主不实现任何平台逻辑，只把链接交给
     * [ExtensionPoints.LINK_PARSER] 上的注册者，再把结果摆到界面上。
     * 平台改版时换插件即可，不必发新版 App。
     *
     * ## 与内置解析器的关系
     *
     * 内置的 `VideoParsers`（抖音/快手/B站/AcFun）仍然保留：它们各自有平台特有的
     * 签名算法与 WebView 交互，短期内不适合外置。插件解析器覆盖的是
     * "纯 HTTP、无加密"的那一批（微博/小红书/Pixiv）。
     *
     * 调用方的顺序约定：**先问插件**（用户装的插件应当能覆盖内置行为），
     * 插件不认领（返回 null）时回退到内置解析器。
     */
    override suspend fun parseByPlugins(raw: String): PluginParseResult? = withContext(Dispatchers.IO) {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return@withContext null

        // 0. 优先匹配已安装的 JS CloudProvider 网盘插件（支持纯净宿主模式 YUNGET_PURE_HOST）
        val matchedCloud = runCatching { CloudProviderRegistry(context).matchByUrl(trimmed) }.getOrNull()
        if (matchedCloud != null && matchedCloud.fromPlugin && matchedCloud.pluginAdapter != null) {
            val resolved = runCatching {
                matchedCloud.pluginAdapter.invokeOperation("resolveShare", mapOf("url" to trimmed, "input" to trimmed))
            }.getOrNull()
            val rawItems = (resolved?.get("items") as? List<*>) ?: (resolved?.get("files") as? List<*>)
            if (!rawItems.isNullOrEmpty()) {
                val reqs = rawItems.mapNotNull { entry ->
                    val m = entry as? Map<*, *> ?: return@mapNotNull null
                    val u = (m["url"] as? String)?.trim().orEmpty()
                        .ifEmpty { (m["downloadUrl"] as? String)?.trim().orEmpty() }
                    if (u.isEmpty()) return@mapNotNull null
                    val fn = (m["name"] as? String)?.trim().orEmpty()
                        .ifEmpty { (m["fileName"] as? String)?.trim().orEmpty() }
                    val hdrs = (m["headers"] as? Map<*, *>)?.entries?.mapNotNull { (k, v) ->
                        if (k != null && v != null) k.toString() to v.toString() else null
                    }?.toMap().orEmpty()
                    DownloadRequest(
                        url = u,
                        destination = java.io.File(fn.ifEmpty { "download.bin" }),
                        headers = hdrs,
                        tags = mapOf(
                            "platform" to matchedCloud.id,
                            "title" to ((resolved?.get("title") as? String)?.trim().orEmpty().ifEmpty { fn }),
                            "pluginSource" to matchedCloud.name,
                        ),
                    )
                }
                if (reqs.isNotEmpty()) {
                    DiagLog.i(context, DiagLog.Category.PLUGIN, "链接由网盘插件 ${matchedCloud.name} 解析：${reqs.size} 项")
                    return@withContext toResult(reqs)
                }
            }
        }

        // 用户已安装的 JS 插件优先于内置 bootstrap 原生插件；纯净宿主模式（YUNGET_PURE_HOST=true）跳过内置解析器
        val userParsers = runCatching { sharedPluginRuntime(context).linkParsers() }.getOrDefault(emptyList())
        val builtinParsers = if (BuildConfig.YUNGET_PURE_HOST) {
            emptyList()
        } else {
            runCatching {
                bootstrap.host.extensions.registrations(ExtensionPoints.LINK_PARSER)
            }.getOrNull().orEmpty()
        }
        val parsers = if (userParsers.isEmpty()) builtinParsers else userParsers + builtinParsers
        if (parsers.isEmpty()) return@withContext null

        for (registration in parsers) {
            val parser = registration.instance
            // 单个插件出错不能影响其它插件，更不能影响内置解析
            val requests = runCatching { parser.parse(trimmed) }.getOrElse { e ->
                DiagLog.w(
                    context, DiagLog.Category.PLUGIN,
                    "链接解析插件 ${registration.ownerPluginId} 出错，已跳过：${e.message}",
                )
                continue
            }
            if (requests.isNullOrEmpty()) continue

            DiagLog.i(
                context, DiagLog.Category.PLUGIN,
                "链接由插件 ${registration.ownerPluginId} 解析：${requests.size} 项媒体",
            )
            return@withContext toResult(requests)
        }
        null
    }

    /**
     * `DownloadRequest` → 界面用的 [PluginParseResult]。
     *
     * 引擎的请求自带 `tags`（插件按约定写入 `platform`/`title`/`author`/`cover`/`text`/
     * `pageUrl`/`quality`/`kind`），这里把它摊平成界面直接可用的形状。
     * 字段缺失一律留空，**不猜**。
     */
    private fun toResult(requests: List<dev.turbodl.core.DownloadRequest>): PluginParseResult {
        // 约定：第一条的 tags 是整批作品的元信息（见 turbo-plugin-parser 的说明）
        val meta = requests.first().tags
        val medias = requests.map { request ->
            val fileName = request.destination.name
            PluginMedia(
                url = request.url,
                fileName = fileName,
                headers = request.headers,
                quality = request.tags["quality"].orEmpty(),
                kind = when (request.tags["kind"]?.lowercase()) {
                    "video" -> PluginMediaKind.VIDEO
                    "audio" -> PluginMediaKind.AUDIO
                    "image" -> PluginMediaKind.IMAGE
                    // 没写就按后缀推：视频后缀是硬事实，推不出来时当图片
                    else -> if (VIDEO_EXTENSIONS.any { fileName.endsWith(it, ignoreCase = true) }) {
                        PluginMediaKind.VIDEO
                    } else {
                        PluginMediaKind.IMAGE
                    }
                },
            )
        }
        return PluginParseResult(
            platform = meta["platform"].orEmpty(),
            title = meta["title"].orEmpty(),
            author = meta["author"].orEmpty(),
            cover = meta["cover"].orEmpty(),
            text = meta["text"].orEmpty(),
            pageUrl = meta["pageUrl"].orEmpty(),
            medias = medias,
        )
    }

    override fun shutdown() {
        if (!shutdownFlag.compareAndSet(false, true)) return
        runCatching { networkReconnectMonitor.stop() }
        runCatching { scope.cancel() }
        runCatching { bootstrap.shutdown() }
        runCatching { nativePreview.close() }
        runCatching { releaseWakeLock() }
        // 保活引用要**归还**而不是直接 stopService：引用计数是跨来源共享的
        // （Gopeed 内核包下载 KernelProvisioner 也在用同一条前台服务），直接停会把别人的保活一起关掉。
        // getAndSet(0) 的旧值 > 0 说明本管理器确实持有一份（acquire 只在 0→1 时真正拉起服务）。
        if (activeTaskCount.getAndSet(0) > 0) runCatching { DownloadService.release(context) }
        activeNotifyRows.clear()
        turboIds.clear()
        turboIdToRoomId.clear()
        taskHeaders.clear()
        taskSizes.clear()
        rateLimitUntil.clear()
        rateLimitFailures.clear()
        sourceRateLimitUntil.clear()
        taskNames.clear()
        taskCallbacks.clear()
        turboOutputs.clear()
        pipelineLeases.values.forEach { it.release() }
        pipelineLeases.clear()
        sdkGenerations.clear()
        turboGenerations.clear()
        submittedRequests.clear()
        startJobs.clear()
        saveJobs.clear()
        refreshJobs.clear()
        stoppingJobs.clear()
        metadataAtMs.clear()
        lastNotifyTsByTask.clear()
        lastDbWriteTs.clear()
        lastDbWriteBytes.clear()
        lastSeenBytes.clear()
        taskActiveSinceMs.clear()
        taskSources.clear()
        taskRecentFailuresMs.clear()
        engineKeepAliveIds.clear()
        engineResumingUntil.clear()
        controlLocks.clear()
        Log.i(TAG, "manager shutdown 完成（引擎与连接池已释放）")
    }

    /** 是否已释放（释放后再调用 start/enqueue 会被忽略，避免用已关闭的 client 提交任务）。 */
    val isShutdown: Boolean get() = shutdownFlag.get()

    private val shutdownFlag = java.util.concurrent.atomic.AtomicBoolean(false)

    /** 入队并立即开始下载。返回 Room 任务 id。 */
    override suspend fun enqueue(
        url: String,
        fileName: String,
        headers: Map<String, String>,
        size: Long,
        platform: String,
        fallbackUrl: String,
        altSources: List<DownloadSource>,
        mergeAudioUrl: String,
        mergeAudioHeaders: Map<String, String>,
        motionUrl: String,
        audioOnly: Boolean,
        submission: DownloadSubmissionContext,
        onComplete: suspend () -> Unit,
    ): Long {
        val safeName = fileName.ifBlank {
            url.substringAfterLast('/').substringBefore('?')
                .ifBlank { "download_${System.currentTimeMillis()}" }
        }
        Log.d(TAG, "enqueue: platform=$platform size=$size headers=${headers.keys}")
        // 请求头持久化到 DB：进程重启后恢复下载仍能带上 Cookie/Referer，否则必定 403。
        val headersJson = if (headers.isNotEmpty()) JSONObject(headers as Map<*, *>).toString() else "{}"
        val nativeMediaKind = NativePreviewRouting.mediaKind(url, safeName)
            ?.takeIf(nativePreview::supportsMedia)
        val nativeTorrent = nativePreview.supportsTorrent() && (NativePreviewRouting.isMagnet(url) ||
            NativePreviewRouting.isTorrentFile(url, safeName))
        val nativeMetalink = nativePreview.supportsMetalink() &&
            NativePreviewRouting.isMetalinkFile(url, safeName)
        val nativeSftp = nativePreview.supportsSftp() && NativePreviewRouting.isSftp(url)
        val encodedAltSources = DownloadPostProcessor.encodeSources(altSources)
        val useNative = settings.downloadEngine != SettingsRepository.ENGINE_GOPEED &&
            nativePreview.available &&
            (nativeTorrent || nativeMetalink || nativeSftp || nativeMediaKind != null ||
                NativePreviewRouting.isFtp(url) ||
                NativePreviewRouting.supportsDirectLink(url, safeName))
        val extension = safeName.substringAfterLast('.', "").lowercase()
        val outputName = when {
            useNative && nativeTorrent && extension == "torrent" -> safeName.substringBeforeLast('.').ifBlank { "BT下载" }
            useNative && nativeMetalink && extension in setOf("metalink", "meta4") ->
                safeName.substringBeforeLast('.').ifBlank { "Metalink下载" }
            useNative && nativeMediaKind != null && extension in setOf("m3u", "m3u8", "mpd", "dash") ->
                safeName.substringBeforeLast('.') + ".mp4"
            else -> safeName
        }
        val cleanupId = extractCleanupId(submission)
        val id = dao.insert(
            DownloadTaskEntity(
                url = url,
                fileName = outputName,
                platform = platform,
                fallbackUrl = fallbackUrl,
                altSourcesJson = encodedAltSources,
                mergeAudioUrl = mergeAudioUrl,
                mergeAudioHeadersJson = org.json.JSONObject(mergeAudioHeaders as Map<*, *>).toString(),
                motionUrl = motionUrl,
                audioOnly = audioOnly,
                cleanupId = cleanupId,
                sourceAccountId = submission.sourceAccountId,
                refreshReferenceJson = submission.refreshReferenceJson,
                transferPolicyJson = submission.transferPolicyJson.ifBlank { "{}" }.let { stored ->
                    val policy = if (stored == "{}") {
                        val config = buildConfig()
                        val connections = if (useNative && NativePreviewRouting.supportsDirectLink(url, safeName)) {
                            threadProvider().coerceIn(1, SettingsRepository.MAX_DOWNLOAD_THREADS)
                        } else config.maxConnectionsPerTask
                        TaskTransferPolicies.encode(config, platform, submission.sourceAccountId, connections)
                    } else stored
                    val pinnedAlt = buildList {
                        if (fallbackUrl.isNotBlank()) add(DownloadSource(fallbackUrl, headers))
                        addAll(altSources)
                    }.takeIf { it.isNotEmpty() }?.let(DownloadPostProcessor::encodeSources)
                    val pinned = NativePreviewRouting.pin(
                        policy = policy,
                        useNative = useNative,
                        mediaKind = nativeMediaKind
                            ?: NativePreviewRouting.TORRENT_FILE.takeIf { nativeTorrent }
                            ?: NativePreviewRouting.METALINK_FILE.takeIf { nativeMetalink },
                        altSourcesJson = pinnedAlt,
                    )
                    TaskTransferPolicies.withExpectedSha256(pinned, submission.expectedSha256)
                },

                requestHeadersJson = headersJson,
                totalSize = if (size > 0) size else 0L,
            )
        )
        if (headers.isNotEmpty()) taskHeaders[id] = headers
        if (size > 0) taskSizes[id] = size
        taskNames[id] = outputName
        taskCallbacks[id] = onComplete
        // 引擎路由：选了 Gopeed 且内核已导入 → 「执行」交给引擎，任务登记/写库/回调与内置路径一致；
        // 否则一行不改地走原来的 TurboDL 路径。
        if (shouldUseEngine() && altSources.isEmpty() && fallbackUrl.isBlank() &&
            mergeAudioUrl.isBlank() && motionUrl.isBlank() && !audioOnly
        ) {
            startViaEngine(id, url, safeName, headers)
        } else {
            start(id, headers)
        }
        return id
    }

    /** 开始/恢复下载（断点续传）。 */
    override fun start(id: Long, headers: Map<String, String>) {
        if (id in pendingRemovals) return
        val serialAtStart = pauseSerials[id] ?: 0L
        scope.launch {
            val task = dao.get(id) ?: return@launch
            // YG-2.8.14-016: 严格保护已完成任务，绝不被重试/恢复覆盖或重下
            if (task.status == DownloadTaskEntity.STATUS_COMPLETED) return@launch
            if ((pauseSerials[id] ?: 0L) != serialAtStart) return@launch
            val now = System.currentTimeMillis()
            val until = rateLimitUntil[id]
            val sourceKey = RateLimitCooldown.sourceKey(task.platform, task.url)
            val sourceUntil = sourceKey?.let { sourceRateLimitUntil[it] }
            if ((until != null && until > now) || (sourceUntil != null && sourceUntil > now)) {
                val status = terminalDetails[id]?.lastHttpStatus
                val activeUntil = listOfNotNull(
                    until?.takeIf { it > now },
                    sourceUntil?.takeIf { it > now },
                ).maxOrNull() ?: now
                val failure = RateLimitCooldown.message(status, activeUntil)
                if (task.status == DownloadTaskEntity.STATUS_PENDING) {
                    dao.failGeneration(id, task.attemptGeneration, failure)
                } else {
                    dao.updateError(id, failure)
                }
                Log.w(TAG, "start blocked by source cooldown: id=$id source=${sourceKey ?: "-"}")
                diagWarnThrottled(
                    roomId = id,
                    reasonKey = "cooldown_block",
                    category = DiagLog.Category.DOWNLOAD,
                    message = formatStructuredDiag(
                        roomId = id,
                        task = task,
                        stage = "rate_limit_cooldown",
                        httpStatus = status,
                        detail = "start blocked until=$activeUntil",
                    ),
                )
                return@launch
            }
            if (until != null) rateLimitUntil.remove(id, until)
            if (sourceKey != null && sourceUntil != null) sourceRateLimitUntil.remove(sourceKey, sourceUntil)
            sourceRefreshAttempts.remove(id)
            refreshCoordinator.clearTask(id)
            refreshTerminalStop.remove(id)
            startTransfer(id, headers, requiredPauseSerial = serialAtStart)
        }
    }

    override fun retryCooldownUntil(id: Long): Long? {
        val now = System.currentTimeMillis()
        val taskUntil = rateLimitUntil[id]?.takeIf { it > now }
        return taskUntil
    }

    override fun cancelWaitAndRetry(id: Long) {
        rateLimitUntil.remove(id)
        scope.launch {
            val task = dao.get(id) ?: return@launch
            if (task.status == DownloadTaskEntity.STATUS_COMPLETED) return@launch
            RateLimitCooldown.sourceKey(task.platform, task.url)?.let { sourceRateLimitUntil.remove(it) }
            start(id)
        }
    }

    override suspend fun replaceTaskUrlInPlace(id: Long, newUrl: String): Result<Unit> {
        val clean = newUrl.trim()
        if (!clean.startsWith("http://", ignoreCase = true) && !clean.startsWith("https://", ignoreCase = true)) {
            return Result.failure(IllegalArgumentException("请输入有效的 http:// 或 https:// 下载直链"))
        }
        val task = dao.get(id) ?: return Result.failure(IllegalStateException("未找到目标任务"))
        if (task.status == DownloadTaskEntity.STATUS_COMPLETED) {
            return Result.failure(IllegalStateException("已完成任务无需换链"))
        }
        dao.replaceSource(id, task.attemptGeneration, clean, task.requestHeadersJson)
        rateLimitUntil.remove(id)
        sourceRefreshAttempts.remove(id)
        start(id)
        return Result.success(Unit)
    }

    override fun stopTasksForRevokedAccount(platform: String) {
        val norm = platform.trim().lowercase(java.util.Locale.ROOT)
        if (norm.isEmpty()) return
        scope.launch {
            val all = dao.getAllOnce()
            for (t in all) {
                if (t.platform.lowercase(java.util.Locale.ROOT) != norm) continue
                if (t.status == DownloadTaskEntity.STATUS_COMPLETED) continue
                if (t.status == DownloadTaskEntity.STATUS_DOWNLOADING || t.status == DownloadTaskEntity.STATUS_PENDING || rateLimitUntil.containsKey(t.id)) {
                    pause(t.id)
                    rateLimitUntil.remove(t.id)
                    networkReconnectMonitor.clearTask(t.id)
                    dao.failGeneration(t.id, t.attemptGeneration, "原账号已退出或撤权，已立即停止请求；重新登录后可自动恢复")
                }
            }
        }
    }

    override fun autoResumeTasksForAccount(platform: String): Int {
        val norm = platform.trim().lowercase(java.util.Locale.ROOT)
        if (norm.isEmpty()) return 0
        var count = 0
        scope.launch {
            val all = dao.getAllOnce()
            for (t in all) {
                if (t.platform.lowercase(java.util.Locale.ROOT) != norm) continue
                if (t.status != DownloadTaskEntity.STATUS_FAILED) continue
                val info = DownloadFailureClassifier.classify(t, terminalDetails[t.id], rateLimitUntil[t.id])
                if (info.category == FailureCategory.AUTH_EXPIRED || info.category == FailureCategory.EXPIRED_LINK) {
                    rateLimitUntil.remove(t.id)
                    start(t.id)
                    count++
                }
            }
        }
        return count
    }

    private fun startTransfer(
        id: Long,
        headers: Map<String, String>,
        requiredPauseSerial: Long? = null,
        handoffKeepAliveHeld: Boolean = false,
    ) {
        val handoffPending = java.util.concurrent.atomic.AtomicBoolean(handoffKeepAliveHeld)
        fun releaseHandoff() {
            if (handoffPending.compareAndSet(true, false)) onTaskFinished()
        }
        val expectedPauseSerial = requiredPauseSerial ?: (pauseSerials[id] ?: 0L)
        if (isShutdown || id in pendingRemovals || (pauseSerials[id] ?: 0L) != expectedPauseSerial) {
            releaseHandoff()
            return
        }
        val effectiveHeaders = headers.ifEmpty { taskHeaders[id] ?: emptyMap() }
        Log.d(TAG, "start: id=$id headers=${effectiveHeaders.keys}")
        // 已在运行：忽略重复启动
        if (turboIds.containsKey(id) || startJobs[id]?.isActive == true) {
            releaseHandoff()
            return
        }
        refreshConfigIfChanged()
        val startJob = scope.launch(start = kotlinx.coroutines.CoroutineStart.LAZY) {
          var admitted: PipelinePermits.Lease? = null
          var generation: Long? = null
          var submitted = false
          try {
            stoppingJobs[id]?.join()
           controlLocks.getOrPut(id) { Mutex() }.withLock {
            kotlin.coroutines.coroutineContext.ensureActive()
            if ((pauseSerials[id] ?: 0L) != expectedPauseSerial) return@withLock
            if (turboIds.containsKey(id)) return@withLock
            saveJobs[id]?.let { old -> old.cancel(); old.join() }
            var task = dao.get(id) ?: return@withLock
            // 引擎任务分流：DB 里的 engineTaskId 非空说明这条任务由 Gopeed 引擎执行。
            // ★ 绝不能落到下面的 TurboDL 路径 —— 同一个 URL 会被两套引擎重复下载。
            // 走 DB 而不是内存索引：进程重启后索引是空的，而库里的记录还在。
            if (task.engineTaskId.isNotBlank()) {
                taskNames[id] = task.fileName
                resumeEngineTask(id, task.engineTaskId)
                return@withLock
            }
            pipelineLeases.remove(id)?.release()
            admitted = pipelinePermits.acquire()
            pipelineLeases[id] = requireNotNull(admitted)
            dao.advanceGeneration(id)
            task = dao.get(id) ?: return@withLock
            generation = task.attemptGeneration
             dao.updateStatus(id, DownloadTaskEntity.STATUS_DOWNLOADING)
            taskNames[id] = task.fileName
            // A retry starts a new attempt; keeping the previous failure text makes
            // the UI show "downloading" and an old error at the same time.
            dao.updateError(id, "")
            // 请求头：优先用传入的，其次内存缓存，最后从 DB 恢复（进程重启后）。
            val restoredHeaders = effectiveHeaders.ifEmpty {
                taskHeaders[id] ?: parseHeadersJson(task.requestHeadersJson)
            }
            if (restoredHeaders.isNotEmpty()) taskHeaders[id] = restoredHeaders
            // 已知大小：优先内存缓存，其次 DB（避免重启后重复 probe）。
            val knownSize = taskSizes[id] ?: task.totalSize.takeIf { it > 0 } ?: -1L
            sdkStarted(id, task.attemptGeneration)
            val cached = completedCache(task)
            if (cached != null) {
                dao.updateStatus(id, DownloadTaskEntity.STATUS_DOWNLOADING)
                onTurboCompleted(id, cached, task.totalSize,
                    alreadyProcessed = task.pipelineStage != "PROCESSING")
                return@withLock
            }
            // YG-2.8.14-017: 禁止同一目标文件名并发重复写入
            val activeConflict = dao.getAllOnce().firstOrNull { other ->
                other.id != id &&
                    other.status == DownloadTaskEntity.STATUS_DOWNLOADING &&
                    other.fileName.equals(task.fileName, ignoreCase = true) &&
                    turboIds.containsKey(other.id)
            }
            if (activeConflict != null) {
                dao.failGeneration(id, task.attemptGeneration, "禁止重复写入：另一活跃任务正在写入同名文件，请等待完成或切换保存位置")
                return@withLock
            }
            // 下载前剩余空间预检：中转目录 + 目标落盘同盘时按 2× 峰值空间（remaining + knownSize）预检。
            taskSources[id] = analyticsSource(task.platform, task.url)
            val spaceError = checkSpaceForTask(task, knownSize)
            if (spaceError != null) {
                synchronized(terminalDetails) {
                    terminalDetails[id] = DownloadDiagnostics(
                        firstByteMillis = null,
                        probeMillis = 0L,
                        transferMillis = 0L,
                        lastHttpStatus = null,
                        failureStage = "probing",
                        refinedError = "enospc",
                    )
                }
                dao.failGeneration(id, task.attemptGeneration, spaceError)
                DiagLog.e(
                    context,
                    DiagLog.Category.DOWNLOAD,
                    formatStructuredDiag(id, task, "preflight", detail = spaceError),
                )
                return@withLock
            }
            networkReconnectMonitor.clearTask(id)
            dao.updatePipelineStage(id, "NETWORK", "", 0)
            // TurboDL 下到应用缓存，完成后再交 DownloadSaver 保存到公共目录。
            val out = File(turboCacheDir().apply { mkdirs() }, "task_${id}.part")
            turboOutputs[id] = out
            val tags = NativePreviewRouting.tags(task.transferPolicyJson)
            val isNativeHttp = tags[NativePreviewRouting.TAG] == NativePreviewRouting.NATIVE &&
                tags[NativePreviewRouting.MEDIA_TAG] == null &&
                NativePreviewRouting.supportsDirectLink(task.url, task.fileName)
            val expectedSha256 = TaskTransferPolicies.expectedSha256(task.transferPolicyJson)
                ?.takeIf { tags[NativePreviewRouting.MEDIA_TAG] == null }
            val baseConns = run {
                if (singleConnFallback[id] == true) return@run 1
                val failCount = rateLimitFailures[id] ?: 0
                val policyCap = RateLimitCooldown.connectionLimit(
                    platform = task.platform,
                    url = task.url,
                    configured = threadProvider().coerceIn(
                        1,
                        if (isNativeHttp) SettingsRepository.MAX_DOWNLOAD_THREADS else SettingsRepository.COMPAT_DOWNLOAD_THREADS,
                    ),
                    failures = failCount,
                    safeCapEnabled = settings.providerSafeCapEnabled,
                    providerOverrides = settings.providerThreadOverrides,
                    maxAllowed = if (isNativeHttp) SettingsRepository.MAX_DOWNLOAD_THREADS else SettingsRepository.COMPAT_DOWNLOAD_THREADS,
                )
                val srcKey = RateLimitCooldown.sourceKey(task.platform, task.url)
                val isStrict = srcKey != null && ProviderDownloadPolicy.managedProviders.firstOrNull { it.key == srcKey }?.strictThrottle == true
                if (failCount > 0 && !isStrict) (policyCap shr failCount.coerceIn(0, 3)).coerceAtLeast(1) else policyCap
            }
            val prepared = EngineLayerPipeline.prepareBeforeSubmit(
                context = context,
                taskId = id,
                rawUrl = task.url,
                rawHeaders = restoredHeaders,
                currentConnections = baseConns,
                knownSize = knownSize,
            )
            val effectiveConns = prepared.maxConnectionsOverride?.coerceIn(
                1,
                if (isNativeHttp) SettingsRepository.MAX_DOWNLOAD_THREADS else SettingsRepository.COMPAT_DOWNLOAD_THREADS,
            ) ?: baseConns
            val baseMirrors = if (NativePreviewRouting.selected(task.transferPolicyJson)) {
                emptyList()
            } else {
                DownloadPostProcessor.mirrors(task, prepared.headers)
            }
            val request = DownloadRequest(
                url = prepared.url,
                destination = out,
                headers = prepared.headers,
                knownSize = knownSize,
                expectedSha256 = expectedSha256,
                connectionsOverride = effectiveConns,
                // 稳定键 = Room 任务 id：使同一任务多次 submit 复用同一分片目录，
                // 真正实现断点续传（暂停恢复 / 进程重启都从断点继续，而非从头下）。
                stableKey = "room-$id",
                tags = tags,
                mirrors = (baseMirrors + prepared.extraMirrors).distinct(),
            )
            kotlin.coroutines.coroutineContext.ensureActive()
            if ((pauseSerials[id] ?: 0L) != expectedPauseSerial) return@withLock
            dao.updateStatus(id, DownloadTaskEntity.STATUS_DOWNLOADING)
            submittedRequests[id] = request
            val policy = TaskTransferPolicies.decode(task.transferPolicyJson)
            val turboId = if (policy == null) client.submit(request) else client.submitWithPolicy(request, policy)
            submitted = true
            turboGenerations[turboId] = task.attemptGeneration
            turboIds.putIfAbsent(id, turboId)
            turboIdToRoomId.putIfAbsent(turboId, id)
            val stateAfterSubmit = client.progress.value[turboId]?.state
            if ((stateAfterSubmit == TaskState.COMPLETED ||
                stateAfterSubmit == TaskState.FAILED ||
                stateAfterSubmit == TaskState.CANCELED) && !sdkGenerations.containsKey(id)
            ) {
                turboIds.remove(id, turboId)
                turboIdToRoomId.remove(turboId, id)
            }
           }
          } catch (cancelled: kotlinx.coroutines.CancellationException) {
            throw cancelled
          } catch (error: Exception) {
            DiagLog.e(
                context,
                DiagLog.Category.DOWNLOAD,
                formatStructuredDiag(id, null, "starting", detail = "${error.javaClass.simpleName}: ${error.message}"),
                error,
            )
            val refined = analyticsRefinedErrorCategory(
                "${error.javaClass.simpleName}: ${error.message.orEmpty()}",
                taskSources[id],
            )
            synchronized(terminalDetails) {
                terminalDetails[id] = DownloadDiagnostics(
                    firstByteMillis = null,
                    probeMillis = 0L,
                    transferMillis = 0L,
                    lastHttpStatus = null,
                    failureStage = "probing",
                    refinedError = refined,
                )
            }
            generation?.let { dao.failGeneration(id, it, "启动下载失败") }
            sdkFinished(id, generation)
          } finally {
            if (!submitted) {
                sdkFinished(id, generation)
                admitted?.let { lease -> pipelineLeases.remove(id, lease); lease.release() }
            }
            releaseHandoff()
            startJobs.remove(id, kotlin.coroutines.coroutineContext[kotlinx.coroutines.Job])
          }
        }
        startJobs[id] = startJob
        startJob.start()
    }

    /** 暂停下载（保留断点）。 */
    override fun pause(id: Long) {
        if (id in pendingRemovals) return
        Log.d(TAG, "pause: id=$id")
        // 引擎任务分流：内存索引命中说明该任务由 Gopeed 引擎执行 —— 转发引擎暂停后直接返回。
        // 引擎任务没有分片/临时文件，也不在 turboIds 里，下面的 TurboDL 清理对它全是无操作，
        // 但会多扣一次保活计数（把还在下载的其它任务的前台服务一起关掉），所以必须分流。
        taskEngineIds[id]?.let { engineId ->
            pauseEngineTask(id, engineId)
            return
        }
        pauseSerials.merge(id, 1L, Long::plus)
        stallRecoveryAttempts.remove(id)
        networkReconnectMonitor.clearTask(id)
        submittedRequests.remove(id)
        val oldStartJob = startJobs.remove(id)?.also { it.cancel() }
        refreshJobs.remove(id)?.cancel()
        val oldSaveJob = saveJobs.remove(id)?.also { it.cancel() }
        val prevStoppingJob = stoppingJobs.remove(id)
        val pausedGeneration = sdkGenerations[id]
        val turboId = turboIds.remove(id)
        if (turboId != null) turboIdToRoomId.remove(turboId)
        _stats.update { it - id }
        // 暂停是状态切换点：库里的值来自每 800ms 的节流写，会落后真实进度若干 MB；
        // 暂停后不再有进度事件，这个落后值就冻在列表上了（用户点继续时看到数字前后跳）。
        // 取值优先级：引擎**当前计数器**（逐块更新，最新）→ 最近一次上报事件 → 上次写库值。
        val pauseAt = turboId?.let { client.progress.value[it]?.downloadedBytes }
            ?: lastSeenBytes[id] ?: lastDbWriteBytes[id]
        val stoppingJob = scope.launch(start = kotlinx.coroutines.CoroutineStart.LAZY) {
            prevStoppingJob?.join()
            oldStartJob?.join()
            oldSaveJob?.join()
            controlLocks.getOrPut(id) { Mutex() }.withLock {
                val lateTurboId = turboIds.remove(id)?.also { turboIdToRoomId.remove(it) }
                val activeTurboId = turboId ?: lateTurboId
                if (activeTurboId != null) {
                    client.pause(activeTurboId)
                    client.awaitSettled(activeTurboId)
                }
                val finalPauseAt = pauseAt
                    ?: activeTurboId?.let { client.progress.value[it]?.downloadedBytes }
                    ?: lastSeenBytes[id]
                    ?: lastDbWriteBytes[id]
                if (finalPauseAt != null) {
                    // 总大小不能写成 0：那会让列表上的「/ 221.1 MB」变成「/ 0 B」。
                    // 内存里没有就回读一次库里的原值。
                    val current = dao.get(id)
                    val total = taskSizes[id]?.takeIf { it > 0 } ?: current?.totalSize ?: 0L
                    if (current != null && current.status != DownloadTaskEntity.STATUS_COMPLETED) {
                        dao.pauseWithProgressAndAdvance(id, finalPauseAt, total)
                    }
                } else {
                    dao.pauseTaskAndAdvance(id)
                }
                sdkFinished(id, pausedGeneration ?: sdkGenerations[id])
            }
        }
        stoppingJobs[id] = stoppingJob
        stoppingJob.invokeOnCompletion { stoppingJobs.remove(id, stoppingJob) }
        stoppingJob.start()
    }

    /** 删除任务（可选删除本地文件），并触发清理回调。 */
    override suspend fun renameCompletedTask(id: Long, newFileName: String): Result<String> =
        withContext(Dispatchers.IO) {
            val task = dao.get(id) ?: return@withContext Result.failure(IllegalStateException("任务不存在"))
            if (task.status != DownloadTaskEntity.STATUS_COMPLETED || task.savePath.isBlank()) {
                return@withContext Result.failure(IllegalStateException("仅支持重命名已下载完成的文件"))
            }
            val safeName = DownloadPathPolicy.sanitizeName(newFileName)
                .takeUnless { it == "." || it == ".." || it.contains('/') || it.contains('\\') }
                .orEmpty()
            if (safeName.isBlank()) {
                return@withContext Result.failure(IllegalArgumentException("文件名不能为空或包含非法字符"))
            }
            val renamed = DownloadSaver.rename(context, task.savePath, safeName)
            renamed.map { newPath ->
                val relDir = task.fileName.substringBeforeLast('/', "").takeIf { task.fileName.contains('/') }
                val updatedDisplayName = if (!relDir.isNullOrBlank()) "$relDir/$safeName" else safeName
                dao.updateFileNameAndPath(id, updatedDisplayName, newPath)
                taskNames[id] = updatedDisplayName
                updatedDisplayName
            }
        }

    override fun remove(id: Long, deleteLocal: Boolean) = removeBatch(listOf(id), deleteLocal)

    override fun removeBatch(ids: Collection<Long>, deleteLocal: Boolean) {
        val removals = ids.distinct().filter(pendingRemovals::add).associateWith { prepareRemoval(it, deleteLocal) }
        if (removals.isEmpty()) return
        scope.launch {
            try {
                val postCleanups = ArrayList<suspend () -> Unit>()
                removalLock.withLock {
                    val readyToDelete = ArrayList<Long>(removals.size)
                    for ((id, finishRemoval) in removals) {
                        try {
                            finishRemoval()?.let { postCleanups.add(it) }
                            readyToDelete.add(id)
                        } catch (cancelled: kotlinx.coroutines.CancellationException) {
                            throw cancelled
                        } catch (failure: Exception) {
                            DiagLog.e(context, DiagLog.Category.DOWNLOAD, "删除任务清理失败：id=$id", failure)
                            readyToDelete.add(id)
                        }
                    }
                    if (readyToDelete.isNotEmpty()) {
                        dao.deleteBatchChunked(readyToDelete)
                    }
                }
                for (postCleanup in postCleanups) {
                    runCatching { postCleanup() }
                }
            } finally {
                pendingRemovals.removeAll(removals.keys)
            }
        }
    }

    private fun prepareRemoval(id: Long, deleteLocal: Boolean): suspend () -> (suspend () -> Unit)? {
        Log.d(TAG, "remove: id=$id deleteLocal=$deleteLocal")
        // 引擎任务分流（只做「额外」的事）：通知引擎把任务删掉；本地清理（DB 记录、已下载文件、
        // 清理回调）继续走下面的原逻辑 —— 语义与内置路径完全一致。
        val engineId = taskEngineIds.remove(id)
        engineResumingUntil.remove(id)
        if (engineId != null) {
            releaseEngineTaskMemory(id)
            // 保活按集合精确配对：可能从未计入（进程重启后才发现的历史任务），那时不扣。
            if (engineKeepAliveIds.remove(id)) onTaskFinished()
        }
        pauseSerials.merge(id, 1L, Long::plus)
        stallRecoveryAttempts.remove(id)
        networkReconnectMonitor.clearTask(id)
        submittedRequests.remove(id)
        val refreshJob = refreshJobs.remove(id)?.also { it.cancel() }
        val startJob = startJobs.remove(id)?.also { it.cancel() }
        val saveJob = saveJobs.remove(id)?.also { it.cancel() }
        val stoppingJob = stoppingJobs.remove(id)?.also { it.cancel() }
        val removedGeneration = sdkGenerations[id]
        val turboId = turboIds.remove(id)
        if (turboId != null) turboIdToRoomId.remove(turboId)
        _stats.update { it - id }
        taskHeaders.remove(id)
        taskSizes.remove(id)
        taskNames.remove(id)
        rateLimitUntil.remove(id)
        rateLimitFailures.remove(id)
        verifyingGenerations.remove(id)
        lastProgressSample.remove(id)
        taskActiveSinceMs.remove(id)
        taskSources.remove(id)
        taskRecentFailuresMs.remove(id)
        metadataAtMs.remove(id)
        lastSeenBytes.remove(id)
        lastNotifyTsByTask.remove(id)
        lastDbWriteTs.remove(id)
        lastDbWriteBytes.remove(id)
        activeNotifyRows.remove(id)
        val cleanup = taskCallbacks.remove(id)
        return {
            if (engineId == null) {
                refreshJob?.cancelAndJoin()
                startJob?.cancelAndJoin()
                saveJob?.cancelAndJoin()
                stoppingJob?.cancelAndJoin()
                controlLocks.getOrPut(id) { Mutex() }.withLock {
                    refreshJobs.remove(id)?.cancelAndJoin()
                    startJobs.remove(id)?.cancelAndJoin()
                    saveJobs.remove(id)?.cancelAndJoin()
                    stoppingJobs.remove(id)?.cancelAndJoin()
                    val lateTurboId = turboIds.remove(id)?.also { turboIdToRoomId.remove(it) }
                    val activeTurboId = turboId ?: lateTurboId
                    if (activeTurboId != null) {
                        client.cancel(activeTurboId, deleteOutput = true)
                        client.awaitSettled(activeTurboId)
                    }
                    sdkFinished(id, sdkGenerations[id] ?: removedGeneration)
                    pipelineLeases.remove(id)?.release()
                }
            }
            val task = dao.get(id)
            val targetEngineId = engineId ?: task?.engineTaskId?.takeIf { it.isNotBlank() }
            if (targetEngineId != null) {
                if (engineId == null && engineKeepAliveIds.remove(id)) onTaskFinished()
                runCatching { withContext(Dispatchers.IO) { GopeedEngine.deleteTask(targetEngineId) } }
                    .onFailure { Log.e(TAG, "引擎任务删除失败：id=$id ${it.message}", it) }
            }
            val output = turboOutputs.remove(id) ?: File(turboCacheDir(), "task_${id}.part")
            withContext(Dispatchers.IO) {
                if (output.isDirectory) output.deleteRecursively() else output.delete()
                NativePreviewRouting.torrentMetadataFile(output).delete()
                NativePreviewRouting.partialTorrentMetadataFile(output).delete()
                NativePreviewRouting.metalinkMetadataFile(output).delete()
                NativePreviewRouting.partialMetalinkMetadataFile(output).delete()
                task?.let(::completedCache)?.takeIf { it != output }?.delete()
            }
            if (deleteLocal) {
                task?.savePath?.takeIf { it.isNotBlank() }?.let {
                    val ok = DownloadSaver.delete(context, it)
                    Log.d(TAG, "remove: id=$id 删除本地文件 ${if (ok) "成功" else "失败/未找到"} ($it)")
                }
            }
            when {
                cleanup != null -> ({ cleanup() })
                task != null && task.cleanupId.isNotBlank() && task.status != DownloadTaskEntity.STATUS_COMPLETED ->
                    ({ cleanupStoredCloudDir(task) })
                else -> null
            }
        }
    }

    /**
     * 进程启动时调用：把上次被杀遗留的「下载中/等待中」任务标为已暂停。
     *
     * 不调用的话，进程被杀后任务状态永远停在“下载中”，UI 上既不跑也无法恢复。
     * 标为暂停后用户可手动点击恢复（因分片目录用 stableKey 保留，恢复从断点继续）。
     */
    override fun recoverInterruptedTasks() {
        scope.launch {
            runCatching { dao.markInterruptedAsPaused() }
                .onFailure { Log.e(TAG, "recoverInterruptedTasks failed: ${it.message}") }
        }
    }

    private fun parseHeadersJson(json: String): Map<String, String> =
        runCatching {
            if (json.isBlank() || json == "{}") return emptyMap()
            val obj = JSONObject(json)
            buildMap { obj.keys().forEach { k -> put(k, obj.optString(k)) } }
        }.getOrDefault(emptyMap())

    // ---------- 外部下载引擎（Gopeed）路由 ----------

    /**
     * 是否把任务交给 Gopeed 引擎：设置里选了引擎 + 内核已导入。
     *
     * 内核不存在时这里**不静默改设置**（自愈在应用启动时做一次，见 `YunGetApp.autoStartGopeedIfSelected`），
     * 只让这条任务按内置路径走 —— 「内核被删了」不该让下载功能整个失效。
     */
    private fun shouldUseEngine(): Boolean =
        settings.downloadEngine == SettingsRepository.ENGINE_GOPEED && GopeedEngine.isInstalled(context)

    /**
     * 用 Gopeed 引擎开始下载：确保引擎在跑 → 建任务 → 引擎任务 ID 写回本地记录 → 拉起进度同步。
     *
     * 建任务失败按普通失败任务落库（errorMsg 写引擎原文），**不做静默回退到内置下载器** ——
     * 用户明确选了引擎，悄悄换下载器比报错更难排查。
     */
    private suspend fun startViaEngine(
        id: Long,
        url: String,
        fileName: String,
        headers: Map<String, String>,
    ) {
        val created = try {
            engineLock.withLock {
                withContext(Dispatchers.IO) {
                    val dir = GopeedEngine.resolveDownloadDir(context)
                    if (GopeedEngine.state.value != GopeedEngine.State.RUNNING) {
                        GopeedEngine.start(context, dir)
                    }
                    val engineTaskId = GopeedEngine.createTask(
                        url = url,
                        saveDir = dir,
                        headers = headers,
                        // 连接数用与内置路径同一个设置值（同一个「下载线程数」口径，避免两套设置各说各话）
                        connections = threadProvider().coerceIn(1, SettingsRepository.COMPAT_DOWNLOAD_THREADS),
                        name = fileName,
                        // 任务侧 id 塞进标签：出了问题时能在引擎侧直接反查是本地哪条任务
                        labels = mapOf("yungetTaskId" to id.toString()),
                    )
                    dir to engineTaskId
                }
            }
        } catch (e: Throwable) {
            Log.e(TAG, "引擎建任务失败：id=$id ${e.message}", e)
            // 落盘（日志系统升级）：这一步失败意味着下载根本没开始，
            // 而它是"用户点了下载但什么都没发生"最常见的成因 —— 必须有证据。
            DiagLog.e(
                context,
                DiagLog.Category.DOWNLOAD,
                "id=$id source=- stage=engine_create err=0 http=0 dl=0/0 conns=- msg=${summarizeError(e.message ?: e.javaClass.simpleName)}",
                e,
            )
            dao.updateStatus(id, DownloadTaskEntity.STATUS_FAILED)
            dao.updateError(id, e.message ?: e.toString())
            return
        }
        val dir = created.first
        val engineTaskId = created.second
        Log.d(TAG, "引擎任务已创建：roomId=$id engineId=$engineTaskId dir=${dir.absolutePath}")
        taskEngineIds[id] = engineTaskId
        taskEngineDirs[id] = dir
        // 保活：第一个引擎任务拉起前台服务 + WakeLock，锁屏/退后台引擎才不会被系统收掉
        if (engineKeepAliveIds.add(id)) onTaskStarted(id)
        dao.updateEngineTaskId(id, engineTaskId)
        dao.updateStatus(id, DownloadTaskEntity.STATUS_DOWNLOADING)
        startEngineSync()
    }

    /**
     * 引擎任务进度同步：把引擎侧状态回写到本地记录（下载页读的是 Room，所以必须回写），
     * 完成时触发 onComplete 清理回调。没有可同步任务就自动退出，下次建引擎任务时再拉起。
     *
     * 每轮先确保引擎在运行：进程重启后引擎里可能还有未完成任务（引擎自己持久化在它的 store 里），
     * 引擎重启后这些任务一般是 pause，会被回写成本地「已暂停」，由用户决定是否继续。
     */
    private fun startEngineSync() {
        if (engineSyncJob?.isActive == true) return
        engineSyncJob = scope.launch {
            while (isActive) {
                val pending = runCatching { dao.listSyncableEngineTasks() }.getOrDefault(emptyList())
                pending.forEach { task ->
                    taskEngineIds[task.id] = task.engineTaskId
                    taskNames[task.id] = task.fileName
                }
                val activeTasks = pending.filter {
                    it.status == DownloadTaskEntity.STATUS_PENDING ||
                        it.status == DownloadTaskEntity.STATUS_DOWNLOADING
                }
                // App 重启或仅剩暂停任务时不再自动拉起 Gopeed 内核，避免无意义加载 .so 与常驻轮询
                if (activeTasks.isEmpty()) return@launch
                if (GopeedEngine.state.value != GopeedEngine.State.RUNNING && GopeedEngine.isInstalled(context)) {
                    runCatching {
                        engineLock.withLock {
                            withContext(Dispatchers.IO) {
                                GopeedEngine.start(context, GopeedEngine.resolveDownloadDir(context))
                            }
                        }
                    }.onFailure { Log.e(TAG, "引擎同步时启动引擎失败：${it.message}", it) }
                }
                for (task in activeTasks) {
                    val status = runCatching {
                        withContext(Dispatchers.IO) { GopeedEngine.taskStatus(task.engineTaskId) }
                    }.getOrNull() ?: continue
                    when (status.status) {
                        "done" -> {
                            engineResumingUntil.remove(task.id)
                            completeEngineTask(task, status.total)
                        }
                        "error" -> {
                            engineResumingUntil.remove(task.id)
                            val engineError = status.error.takeIf { it.isNotBlank() }
                                ?: runCatching { withContext(Dispatchers.IO) { GopeedEngine.taskError(task.engineTaskId) } }.getOrNull()
                                ?: "Gopeed 引擎下载失败"
                            Log.e(TAG, "引擎任务失败：roomId=${task.id} engineId=${task.engineTaskId} err=$engineError")
                            DiagLog.e(
                                context,
                                DiagLog.Category.DOWNLOAD,
                                formatStructuredDiag(task.id, task, "engine_transfer", detail = engineError),
                            )
                            dao.updateStatus(task.id, DownloadTaskEntity.STATUS_FAILED)
                            dao.updateError(task.id, engineError)
                            _stats.update { it - task.id }
                            taskEngineIds.remove(task.id)
                            releaseEngineTaskMemory(task.id)
                            if (engineKeepAliveIds.remove(task.id)) onTaskFinished()
                        }
                        "pause" -> {
                            val resumingUntil = engineResumingUntil[task.id]
                            if (resumingUntil != null && System.currentTimeMillis() < resumingUntil) {
                                continue
                            }
                            engineResumingUntil.remove(task.id)
                            // 引擎侧自己变暂停（进程重启后未续传等）：保活到此为止，用户点继续时会重新拉起。
                            // ★ 状态没变就不写库：暂停中的任务每轮都会读回 "pause"，不加这道闸就是
                            //   每 700ms 一次全表 Flow 重发 → 下载列表整表重组。
                            if (engineStatusChanged(task.id, "pause")) {
                                dao.updateStatus(task.id, DownloadTaskEntity.STATUS_PAUSED)
                            }
                            _stats.update { it - task.id }
                            if (engineKeepAliveIds.remove(task.id)) onTaskFinished()
                        }
                        "wait" -> {
                            engineResumingUntil.remove(task.id)
                            // 超出「最大同时下载任务数」，被引擎排进 waitTasks 等空位
                            // （上限见 GopeedEngine.applyRuntimeConfig）→ 本地记成「等待中」。
                            // ★ 不能落到下面的 else：那会显示成 0% 的「下载中」，看着像卡死；
                            //   进度一律不动，任务重新上车时库里的进度还是上次那份。
                            if (engineStatusChanged(task.id, "wait")) {
                                dao.updateStatus(task.id, DownloadTaskEntity.STATUS_PENDING)
                            }
                            _stats.update { it - task.id }
                        }
                        else -> {
                            engineResumingUntil.remove(task.id)
                            // 其余（running/ready…）按「正在下载」处理；记一次基准供上面的状态比较使用
                            engineStatusChanged(task.id, "running")
                            val total = if (status.total > 0L) status.total else task.totalSize
                            // 复用 TurboDL 那条写库节流（纯时间节流）：引擎每 700ms 报一次，
                            // 不节流的话每次写库都会让 observeAll() 重发整表、主线程重组下载列表
                            if (shouldWriteDb(task.id, status.downloaded)) {
                                dao.updateProgress(
                                    task.id,
                                    DownloadTaskEntity.STATUS_DOWNLOADING,
                                    status.downloaded,
                                    total,
                                )
                            }
                            // 实时速度直接取引擎给的，剩余时间自己算
                            _stats.update {
                                it + (task.id to DownloadStats(
                                    speed = status.speed,
                                    remainMillis = if (status.speed > 0L && total > status.downloaded) {
                                        (total - status.downloaded) * 1000L / status.speed
                                    } else {
                                        -1L
                                    },
                                    chunkCount = 0,
                                    connectionLimit = 0,
                                ))
                            }
                            // 前台通知：与内置路径共用同一条节流与速度来源（_stats），故写在 _stats 之后
                            notifyProgress(task.id, task.fileName, status.downloaded, total)
                        }
                    }
                }
                delay(engineSyncIntervalMs)
            }
        }
    }

    /**
     * 引擎状态变化判定（原子）。引擎任务的「暂停/排队」会持续多轮，状态没变就不该写库。
     *
     * 返回值被忽略的调用点（"running" 分支）只是把基准刷新成当下状态，
     * 这样「运行 → 暂停」在下一次真实变化时仍能触发写入。
     */
    private fun engineStatusChanged(id: Long, status: String): Boolean =
        engineLastEngineStatus.put(id, status) != status

    /**
     * 引擎任务完成：读一次任务详情拿**真实文件名**（BT/磁力的名字要等引擎解析完元数据才有），
     * 把保存路径与真实落盘大小落库，再走与内置路径一致的收尾（清理回调 / 保活 / 统计）。
     *
     * 与内置路径的区别：引擎**直接写进最终目录**（不经过应用缓存再交 DownloadSaver），
     * 所以这里没有「保存到 MediaStore」这一步，savePath 就是引擎产物路径。
     */
    private suspend fun completeEngineTask(task: DownloadTaskEntity, size: Long) {
        // 建任务时记下的目录优先（引擎产物就在那儿）；索引没有（进程重启后）才重新解析
        val dir = taskEngineDirs.remove(task.id)
            ?: runCatching { GopeedEngine.resolveDownloadDir(context) }
                .getOrElse { File(context.getExternalFilesDir(null) ?: context.filesDir, "gopeed") }
        val detail = runCatching { withContext(Dispatchers.IO) { GopeedEngine.taskDetail(task.engineTaskId) } }
            .onFailure { Log.w(TAG, "读取引擎任务详情失败，用本地文件名兜底：id=${task.id} ${it.message}") }
            .getOrNull()
        val realName = detail?.name?.takeIf { it.isNotBlank() } ?: task.fileName
        val savedPath = File(dir, realName).absolutePath
        // 完成时用**实际落盘大小**修正进度（与内置路径同一口径）：进度是节流写库的，
        // 只写 status 会让界面停在「已完成 · 99%」。多文件种子（folder=true）落盘是目录，
        // length() 没有意义，此时退回引擎给出的总大小。
        val landed = File(savedPath)
        val actualSize = if (landed.isFile) landed.length() else size
        val finalTotal = maxOf(if (size > 0) size else 0L, actualSize)
        dao.complete(task.id, DownloadTaskEntity.STATUS_COMPLETED, savedPath, actualSize, finalTotal)
        Log.d(
            TAG,
            "引擎任务完成：roomId=${task.id} engineId=${task.engineTaskId} path=$savedPath " +
                "size=$actualSize total=$finalTotal files=${detail?.fileCount ?: -1} folder=${detail?.folder ?: false}"
        )
        _stats.update { it - task.id }
        if (realName != task.fileName) {
            // 引擎命名与本地占位名不同（BT 种子名 / 服务器建议名）：回写，失败只记日志、不影响已完成状态
            runCatching { dao.updateFileName(task.id, realName) }
                .onFailure { Log.w(TAG, "回写引擎文件名失败：id=${task.id} ${it.message}") }
        }
        taskEngineIds.remove(task.id)
        releaseEngineTaskMemory(task.id)
        // 处理器插件：引擎路径与内置路径同一语义（落盘后交付，失败不影响完成状态）
        dispatchToFileHandlers(task.copy(fileName = realName), savedPath, actualSize)
        // 保活收尾（可能从未计入，见 engineKeepAliveIds 注释）
        if (engineKeepAliveIds.remove(task.id)) onTaskFinished()
        // 保存成功才触发清理回调（如删除网盘临时转存文件），语义与内置路径一致
        val cb = taskCallbacks.remove(task.id)
        if (cb != null) {
            runCatching { cb() }
        } else if (task.cleanupId.isNotBlank()) {
            runCatching { cleanupStoredCloudDir(task) }
        }
        if (task.cleanupId.isNotBlank()) {
            runCatching { dao.updateCleanupId(task.id, "") }
        }
    }

    /** 清掉只服务于某个引擎任务的内存数据（请求头/大小来自入队，引擎侧不用它们） */
    private fun releaseEngineTaskMemory(id: Long) {
        taskHeaders.remove(id)
        taskSizes.remove(id)
        taskEngineDirs.remove(id)
        engineLastEngineStatus.remove(id)
        engineResumingUntil.remove(id)
    }

    /**
     * 引擎任务暂停（用户点击）：转发给引擎，并把本地状态写成「已暂停」。
     *
     * 保活在**这里**配对收尾，且下面的 TurboDL 收尾不会执行（见 [pause] 的分流），
     * 因此每个引擎任务的 保活 +1 恰好对应一次 -1。
     */
    private fun pauseEngineTask(id: Long, engineId: String) {
        Log.d(TAG, "引擎任务暂停：id=$id engineId=$engineId")
        engineResumingUntil.remove(id)
        _stats.update { it - id }
        if (engineKeepAliveIds.remove(id)) onTaskFinished()
        scope.launch {
            runCatching { withContext(Dispatchers.IO) { GopeedEngine.pauseTask(engineId) } }
                .onFailure { Log.e(TAG, "引擎暂停失败：id=$id ${it.message}", it) }
            dao.updateStatus(id, DownloadTaskEntity.STATUS_PAUSED)
        }
    }

    /** 引擎任务继续：确保引擎启动、标记过渡态防旧 `"pause"` 误撤保活、转发 continue 并拉起同步循环 */
    private fun resumeEngineTask(id: Long, engineId: String) {
        Log.d(TAG, "引擎任务继续：id=$id engineId=$engineId")
        taskEngineIds[id] = engineId
        engineLastEngineStatus.remove(id)
        engineResumingUntil[id] = Long.MAX_VALUE
        // 继续下载：重新拉起前台服务保活（暂停/完成时刚收尾过）
        if (engineKeepAliveIds.add(id)) onTaskStarted(id)
        scope.launch {
            val resumed = runCatching {
                engineLock.withLock {
                    withContext(Dispatchers.IO) {
                        if (GopeedEngine.state.value != GopeedEngine.State.RUNNING) {
                            GopeedEngine.start(context, GopeedEngine.resolveDownloadDir(context))
                        }
                        GopeedEngine.continueTask(engineId)
                    }
                }
            }
            resumed.onSuccess {
                engineResumingUntil[id] = System.currentTimeMillis() + 3_000L
                dao.updateError(id, "")
                dao.updateStatus(id, DownloadTaskEntity.STATUS_DOWNLOADING)
                startEngineSync()
            }.onFailure { error ->
                engineResumingUntil.remove(id)
                Log.e(TAG, "引擎继续失败：id=$id ${error.message}", error)
                DiagLog.e(context, DiagLog.Category.DOWNLOAD, "引擎继续失败：id=$id", error)
                if (engineKeepAliveIds.remove(id)) onTaskFinished()
                dao.updateStatus(id, DownloadTaskEntity.STATUS_FAILED)
                dao.updateError(id, error.message ?: "Gopeed 引擎恢复失败")
            }
        }
    }

    // ---------- TurboDL 事件桥接 ----------

    private fun onTurboEvent(ev: TurboEvent) {
        val roomId = turboIdToRoomId[ev.taskId]
            ?: recoverRoomIdFromCreatedEvent(ev)
            ?: return
        if (turboIds[roomId]?.let { it != ev.taskId } == true) return
        val generation = turboGenerations[ev.taskId] ?: sdkGenerations[roomId] ?: return
        turboGenerations.putIfAbsent(ev.taskId, generation)
        when (ev) {
            is TurboEvent.Created -> synchronized(terminalDetails) { terminalDetails.remove(roomId); Unit }
            is TurboEvent.Progress -> {
                val p = ev.progress
                val details = client.taskDetails(ev.taskId)
                val nativeDiag = nativePreview.diagnostics(ev.taskId)
                val diag = nativeDiag ?: DownloadDiagnostics.from(details)
                val isVerifying = nativeDiag?.failureStage == "verifying"
                val nowMs = System.currentTimeMillis()
                // 【诊断】首字节耗时 = 从探测完成到第一批字节。若它很大而探测(见 Metadata 日志)很小，
                // 说明慢在**首连接**（DNS / IPv6 路由 / TLS），而不是解析。
                val metaAt = if (p.downloadedBytes > 0) metadataAtMs.remove(roomId) else null
                metaAt?.let { t0 ->
                    Log.i(TAG, "首字节: id=$roomId 距探测完成 ${nowMs - t0}ms downloaded=${p.downloadedBytes}")
                }
                val prevSample = lastProgressSample[roomId]
                if (prevSample == null || p.downloadedBytes > prevSample.first || p.speedBytesPerSec > 0L) {
                    if (prevSample != null && p.downloadedBytes - prevSample.first >= 65_536L) {
                        stallRecoveryAttempts.remove(roomId)
                    }
                    lastProgressSample[roomId] = p.downloadedBytes to nowMs
                } else if (!isVerifying && watchdogNetworkStage(roomId) != null && nowMs - prevSample.second > 20_000L) {
                    val elapsedSec = (nowMs - prevSample.second) / 1000L
                    diagWarnThrottled(
                        roomId = roomId,
                        reasonKey = "stall",
                        category = DiagLog.Category.DOWNLOAD,
                        message = "id=$roomId source=- stage=stalled err=0 http=${diag?.lastHttpStatus ?: 0} " +
                            "dl=${p.downloadedBytes}/${p.totalBytes} conns=${p.activeConnections} msg=no byte growth for ${elapsedSec}s",
                    )
                }
                if (isVerifying && verifyingGenerations.put(roomId, generation) != generation) {
                    diagWarnThrottled(
                        roomId = roomId,
                        reasonKey = "verifying",
                        category = DiagLog.Category.DOWNLOAD,
                        message = "id=$roomId source=- stage=verifying err=0 http=0 dl=${p.downloadedBytes}/${p.totalBytes} conns=0 msg=entering file verification",
                    )
                    scope.launch {
                        dao.updateProgressGeneration(
                            roomId,
                            generation,
                            p.downloadedBytes,
                            if (p.totalBytes > 0) p.totalBytes else 0L,
                        )
                        dao.updatePipelineGeneration(roomId, generation, "VERIFYING", "", 0)
                    }
                } else if (!isVerifying) {
                    verifyingGenerations.remove(roomId, generation)
                }
                val conns = (details?.takeIf { it.requestMetricsAvailable }?.activeRequests?.takeIf { it > 0 }
                    ?: p.activeConnections).coerceAtLeast(0)
                _stats.update {
                    it + (roomId to DownloadStats(
                        speed = if (isVerifying) 0L else p.speedBytesPerSec,
                        remainMillis = if (isVerifying) -1L else p.etaMillis,
                        chunkCount = if (isVerifying) 0 else conns,
                        connectionLimit = details?.configuredConnections ?: threadProvider().coerceAtLeast(1),
                        diagnostics = diag,
                        liveRecording = nativePreview.isRecording(ev.taskId),
                        stageLabel = if (isVerifying) "VERIFYING" else "",
                    ))
                }
                // 进度写库节流：每任务至多每 800ms 写一次，避免高频 launch+DB 竞争拖慢吞吐。
                lastSeenBytes[roomId] = p.downloadedBytes
                if (p.totalBytes > 0L) taskSizes[roomId] = p.totalBytes
                inspectActiveTasksThrottled(nowMs)
                if (!isVerifying && shouldWriteDb(roomId, p.downloadedBytes)) {
                    scope.launch {
                        dao.updateProgressGeneration(roomId, generation, p.downloadedBytes,
                            if (p.totalBytes > 0) p.totalBytes else 0L)
                    }
                }
                taskNames[roomId]?.let { name ->
                    notifyProgress(roomId, name, p.downloadedBytes, p.totalBytes)
                }
            }
            is TurboEvent.Completed -> {
                rateLimitUntil.remove(roomId)
                rateLimitFailures.remove(roomId)
                singleConnFallback.remove(roomId)
                verifyingGenerations.remove(roomId)
                lastProgressSample.remove(roomId)
                val diagnostics = nativePreview.takeDiagnostics(ev.taskId)
                    ?: DownloadDiagnostics.from(client.taskDetails(ev.taskId))
                if (diagnostics != null) synchronized(terminalDetails) {
                    terminalDetails[roomId] = diagnostics
                }
                _stats.update { stats ->
                    stats[roomId]?.let { stats + (roomId to it.copy(speed = 0, chunkCount = 0, diagnostics = diagnostics)) } ?: stats
                }
                val job = scope.launch(start = kotlinx.coroutines.CoroutineStart.LAZY) {
                    onTurboCompleted(roomId, ev.file, ev.totalBytes, generation = generation)
                }
                saveJobs[roomId] = job
                job.invokeOnCompletion { saveJobs.remove(roomId, job) }
                job.start()
            }
            is TurboEvent.Failed -> {
                val job = scope.launch(start = kotlinx.coroutines.CoroutineStart.LAZY) { onSdkFailure(roomId, ev, generation) }
                refreshJobs[roomId] = job
                job.invokeOnCompletion { refreshJobs.remove(roomId, job) }
                job.start()
            }
            is TurboEvent.StateChanged -> {
                if (ev.state == TaskState.PAUSED || ev.state == TaskState.CANCELED) {
                    _stats.update { it - roomId }
                }
            }
            is TurboEvent.Metadata -> {
                // 【诊断】解析(探测)耗时 + 续传判定：
                //  - probe 大 → 探测/服务器慢；probe≈0 而首字节慢 → 慢在首连接。
                //  - resume=… → 定位"断点续传为什么不生效"（没找到旧分片 / 校验器变了 / 指纹不通过）。
                metadataAtMs[roomId] = System.currentTimeMillis()
                // 【必须落盘，不能只打 logcat】实测（OnePlus/ColorOS/Android 16）系统日志缓冲
                // 只保留几秒，用户"点下载→导出日志"时这行早被冲掉，导出文件里一行本应用日志都没有。
                // 走 DiagLog：同时进 logcat 与 filesDir/diag/diag.log，导出时整份附加。
                DiagLog.i(
                    context,
                    "启动阶段",
                    "id=$roomId probe=${ev.probeMs}ms total=${ev.totalBytes} " +
                        "range=${ev.supportsRange} resume=[${ev.resumeNote}]"
                )
                // 静默利用探测到的服务器建议文件名：仅当现名看起来是无意义的
                // （UUID / 无扩展名 / download_ 占位）且服务器给了带扩展名的名字时才替换，
                // 避免覆盖网盘解析得到的准确文件名。失败不影响下载。
                val suggested = ev.suggestedFileName?.trim()
                if (!suggested.isNullOrBlank() && suggested.contains('.')) {
                    val cur = taskNames[roomId]
                    val curStem = cur?.substringBeforeLast('.')?.trim()?.lowercase().orEmpty()
                    val curLooksPoor = cur == null || !cur.contains('.') ||
                        cur.startsWith("download_") ||
                        curStem in setOf("文件", "文件下载", "file", "unnamed", "index") ||
                        Regex("^[0-9a-fA-F-]{16,}$").matches(curStem)
                    if (curLooksPoor) {
                        taskNames[roomId] = suggested
                        scope.launch { runCatching { dao.updateFileName(roomId, suggested) } }
                        Log.d(TAG, "metadata: id=$roomId 文件名修正 '$cur' -> '$suggested'")
                    }
                }
            }
        }
    }

    /**
     * `TurboClient.submit()` emits Created synchronously, before it can return the
     * engine id to this manager. A tiny task may consequently complete before the
     * normal post-submit mapping is installed. The request's stable key is the
     * authoritative bridge back to the Room task id.
     */
    private fun recoverRoomIdFromCreatedEvent(ev: TurboEvent): Long? {
        if (ev !is TurboEvent.Created) return null
        val roomId = TurboTaskMapping.roomIdFromStableKey(ev.request.stableKey) ?: return null
        if (submittedRequests[roomId] !== ev.request) return null
        turboIdToRoomId.putIfAbsent(ev.taskId, roomId)
        turboIds.putIfAbsent(roomId, ev.taskId)
        return roomId
    }

    /**
     * 进度落盘节流判定（原子）。**纯时间节流**；完成/暂停由各自分支强制写。
     *
     * 【为什么必须原子】多个 worker 的进度回调可能**并发**进入这里。
     * 原先的「读 map → 判断 → 写 map」不是原子操作：两个线程可以同时读到过期的
     * lastTs、同时通过判断、同时写库（重复 UPDATE + 两次全表 Flow 重发）。
     *
     * 【为什么首次要用 putIfAbsent】`ConcurrentHashMap.replace(k, old, new)` 在**键不存在**时
     * 返回 false。若首次调用也走 replace 分支（以 `?: 0L` 作 old），CAS 必然失败 →
     * 该任务**永远不写库**，进度永不落盘。（由 `ProgressPersistThrottleTest` 抓出。）
     *
     * 【为什么不能加"字节阈值"】曾用「800ms 或增长 1MB」双条件。但高速下载（50MB/s）下
     * 1MB 阈值先于时间触发 → 每秒写库约 50 次 → 每次写库都让 `observeAll()` 重发整表 →
     * 主线程反复重组下载列表 → **ANR**。这正是上游 #64 报告的问题。
     * 故改为纯时间节流：无论多快，写库频率恒定为每秒约 1.25 次。
     * 进度条由内存 `_stats` 高频刷新，数据库只是持久化（重启最多回退几百毫秒进度）。
     */
    private fun shouldWriteDb(roomId: Long, downloaded: Long): Boolean {
        val now = System.currentTimeMillis()
        val prev = lastDbWriteTs[roomId]
        // 首次：原子占位，成功者负责写库
        if (prev == null) {
            if (lastDbWriteTs.putIfAbsent(roomId, now) != null) return false
            lastDbWriteBytes[roomId] = downloaded
            return true
        }
        if (now - prev < DB_WRITE_INTERVAL_MS) return false
        // CAS 占位：并发下只有一个线程能把 prev 换成 now
        if (!lastDbWriteTs.replace(roomId, prev, now)) return false
        lastDbWriteBytes[roomId] = downloaded
        return true
    }

    // ---------- 前台服务 / 通知 / WakeLock ----------

    private fun onTaskStarted(id: Long) {
        if (activeTaskCount.getAndIncrement() == 0) {
            val name = taskNames[id] ?: "下载任务"
            // 走引用计数版：Gopeed 内核包下载（KernelProvisioner）也在用同一条前台服务，
            // 谁都不能直接把服务停掉（详见 DownloadService.acquire/release）
            DownloadService.acquire(context, name)
        }
        acquireWakeLockIfNeeded()
    }

    private data class ActiveNotifyRow(val name: String, val percent: Int, val speed: Long, val updatedAt: Long)
    private val activeNotifyRows = java.util.concurrent.ConcurrentHashMap<Long, ActiveNotifyRow>()

    private fun onTaskFinished() {
        if (activeTaskCount.decrementAndGet() <= 0) {
            activeTaskCount.set(0)
            activeNotifyRows.clear()
            DownloadService.release(context)
            releaseWakeLock()
        }
    }

    private fun notifyProgress(id: Long, fileName: String, new: Long, total: Long) {
        val now = System.currentTimeMillis()
        val percent = if (total > 0) ((new * 100 / total).toInt().coerceIn(0, 100)) else -1
        val speed = _stats.value[id]?.speed ?: 0L
        activeNotifyRows[id] = ActiveNotifyRow(fileName, percent, speed, now)
        // 清理超过 6 秒未活跃或已不在 running 中的旧项
        activeNotifyRows.entries.removeIf { (tid, row) ->
            tid != id && (now - row.updatedAt > 6_000L || !_stats.value.containsKey(tid))
        }
        val last = lastNotifyTsByTask[id] ?: 0L
        if (now - last >= notifyThrottleMs) {
            lastNotifyTsByTask[id] = now
            val showSpeed = showSpeedProvider()
            val showPercent = showPercentProvider()
            val snapshot = activeNotifyRows.values.toList()
            if (snapshot.size >= 2) {
                val totalSpeed = snapshot.sumOf { it.speed.coerceAtLeast(0L) }
                val avgPercent = snapshot.mapNotNull { it.percent.takeIf { p -> p in 0..100 } }
                    .takeIf { it.isNotEmpty() }?.average()?.toInt() ?: -1
                val lines = snapshot.map { row ->
                    val shortName = if (row.name.length > 26) row.name.take(23) + "…" else row.name
                    buildString {
                        append(shortName)
                        if (showPercent && row.percent in 0..100) append(" · ${row.percent}%")
                        if (showSpeed && row.speed > 0L) append(" · ${formatSpeed(row.speed)}")
                    }
                }
                val header = "正在下载 ${snapshot.size} 个任务"
                val speedText = if (totalSpeed > 0L) formatSpeed(totalSpeed) else ""
                DownloadService.update(context, header, avgPercent, speedText, showSpeed, lines, showPercent = showPercent)
            } else {
                val speedText = if (speed > 0) formatSpeed(speed) else ""
                DownloadService.update(context, fileName, percent, speedText, showSpeed, showPercent = showPercent)
            }
        }
    }

    /**
     * 下载完成后把文件交给处理器插件（P16 的 FileHandler 挂载点）。
     *
     * 处理器注册在**应用侧**插件宿主里，而下载跑在引擎宿主上 —— 两个注册表互相独立，
     * 所以这里显式取应用侧的注册表，经 [com.yunget.app.data.plugin.PluginMountPoints]
     * 分发。失败语义在那一侧约定：处理器出错只记日志，**不影响"下载已完成"**。
     */
    private fun dispatchToFileHandlers(task: DownloadTaskEntity, savedPath: String, sizeBytes: Long) {
        val extensions = runCatching {
            com.yunget.app.data.plugin.sharedPluginRuntime(context).host?.extensions
        }.getOrNull() ?: return   // 插件宿主还没起来：没有处理器，直接返回
        val ext = task.fileName.substringAfterLast('.', "").lowercase()
        val mime = android.webkit.MimeTypeMap.getSingleton()
            .getMimeTypeFromExtension(ext).orEmpty()
        val handled = dev.turbodl.plugin.runtime.ext.HandledFile(
            taskId = task.id,
            absolutePath = savedPath,
            fileName = task.fileName,
            sizeBytes = sizeBytes,
            // 平台 MIME 表查不到就是空串 —— 契约写明"不要猜"，猜错会让处理器选错
            mimeType = mime,
            extension = ext,
            sourceUrl = task.url,
        )
        val handledCount = runCatching {
            com.yunget.app.data.plugin.PluginMountPoints.dispatchToHandlers(context, extensions, handled)
        }.getOrElse {
            DiagLog.w(context, DiagLog.Category.PLUGIN, "文件处理器分发失败（不影响下载结果）：${it.message}")
            0
        }
        if (handledCount > 0) {
            DiagLog.i(context, DiagLog.Category.PLUGIN, "已把完成的文件交给 $handledCount 个处理器插件：${task.fileName}")
        }
    }

    /** TurboDL 下载完成：保存到公共目录（MediaStore/SAF）→ 更新状态 → 完成回调 → 清理。 */
    private suspend fun onTurboCompleted(
        roomId: Long,
        downloadedFile: File,
        total: Long,
        alreadyProcessed: Boolean = false,
        generation: Long? = null,
    ) {
        val task = dao.get(roomId) ?: return
        val expectedGeneration = generation ?: task.attemptGeneration
        if (task.status != DownloadTaskEntity.STATUS_DOWNLOADING || task.attemptGeneration != expectedGeneration) return
        val operation = kotlin.coroutines.coroutineContext
        var committedPath: String? = null
        var unregisteredProcessed: File? = null
        try {
          val inputSize = if (downloadedFile.isDirectory) {
              downloadedFile.walkTopDown().filter { it.isFile }.sumOf { it.length() }
          } else downloadedFile.length()
          if (!alreadyProcessed && dao.markDownloadedGeneration(roomId, expectedGeneration,
              downloadedFile.canonicalPath, inputSize, maxOf(total, inputSize)) == 0) return
          kotlinx.coroutines.currentCoroutineContext().ensureActive()
          val file = if (alreadyProcessed || downloadedFile.isDirectory) {
              downloadedFile
          } else {
              DownloadPostProcessor.process(context, task, downloadedFile)
          }
          // 4) PostProcessLayer：失败不影响已完成任务的保存与入库
          EngineLayerPipeline.runPostProcess(
              context = context,
              taskId = roomId,
              url = task.url,
              file = file,
          )
          unregisteredProcessed = file.takeIf { it != downloadedFile }
          kotlinx.coroutines.currentCoroutineContext().ensureActive()
          val latest = dao.get(roomId) ?: return
          if (latest.status != DownloadTaskEntity.STATUS_DOWNLOADING || latest.attemptGeneration != expectedGeneration) return
          val processedSize = if (file.isDirectory) {
              file.walkTopDown().filter { it.isFile }.sumOf { it.length() }
          } else file.length()
          if (dao.updatePipelineGeneration(roomId, expectedGeneration, "SAVING", file.canonicalPath, processedSize) == 0) return
          unregisteredProcessed = null
          diagWarnThrottled(
              roomId = roomId,
              reasonKey = "saving",
              category = DiagLog.Category.STORAGE,
              message = formatStructuredDiag(
                  roomId = roomId,
                  task = latest,
                  stage = "saving",
                  conns = "0",
                  detail = "start saving size=$processedSize",
              ),
          )
          _stats.update { map ->
              val prev = map[roomId] ?: DownloadStats()
              map + (roomId to prev.copy(
                  speed = 0L,
                  remainMillis = -1L,
                  chunkCount = 0,
                  stageLabel = "SAVING",
                  stageCopiedBytes = 0L,
                  stageTotalBytes = processedSize,
                  stageSpeedBytesPerSec = 0L,
              ))
          }
          checkSpaceBeforeSaving(processedSize)?.let { spaceErr ->
              throw java.io.IOException(spaceErr)
          }
          if (!storagePermissionProvider()) throw IllegalStateException("未授予存储权限")
          var savedName = task.fileName
          val savedPath = if (file.isDirectory) {
              val entries = withContext(Dispatchers.IO) {
                  file.walkTopDown().filter { it.isFile }.take(2).toList()
              }
              val single = entries.singleOrNull()
              if (single != null) {
                  savedName = single.name
                  saveSingleToDestination(roomId, savedName, single, operation) { committedPath = it }
              } else {
                  saveLock.withLock {
                      kotlinx.coroutines.currentCoroutineContext().ensureActive()
                      withContext(Dispatchers.IO) {
                          DownloadSaver.saveDirectory(context, task.fileName, file, saveDirProvider()) { operation.isActive }
                      }?.also { committedPath = it } ?: throw IllegalStateException("保存失败")
                  }
              }
          } else {
              saveSingleToDestination(roomId, task.fileName, file, operation) { committedPath = it }
          }
          kotlinx.coroutines.currentCoroutineContext().ensureActive()
          val actualSize = if (file.isDirectory) {
              file.walkTopDown().filter { it.isFile }.sumOf { it.length() }
          } else file.length()
          val finalTotal = actualSize
          if (dao.completeGeneration(roomId, expectedGeneration, savedPath, actualSize, finalTotal) == 0) {
              withContext(Dispatchers.IO) { DownloadSaver.delete(context, savedPath) }
              committedPath = null
              return
          }
          committedPath = null
          if (savedName != task.fileName) dao.updateFileName(roomId, savedName)
          clearSdkMapping(roomId, expectedGeneration)
          _stats.update { it - roomId }
          metadataAtMs.remove(roomId)
          val transferOutput = turboOutputs.remove(roomId) ?: File(turboCacheDir(), "task_${roomId}.part")
          withContext(Dispatchers.IO) {
              for (output in setOf(transferOutput, downloadedFile, file)) {
                  if (output.isDirectory) output.deleteRecursively() else output.delete()
              }
          }
          sourceRefreshAttempts.remove(roomId)
          refreshCoordinator.clearTask(roomId)
          refreshTerminalStop.remove(roomId)
          stallRecoveryAttempts.remove(roomId)
          rateLimitUntil.remove(roomId)
          rateLimitFailures.remove(roomId)
          dispatchToFileHandlers(task.copy(fileName = savedName), savedPath, actualSize)
          if (savedName.endsWith(".apk", ignoreCase = true) &&
              com.yunget.app.data.prefs.SettingsRepository(context).autoInstallApk
          ) {
              runCatching {
                  val uri = if (savedPath.startsWith("content://", ignoreCase = true)) {
                      android.net.Uri.parse(savedPath)
                  } else {
                      androidx.core.content.FileProvider.getUriForFile(
                          context,
                          "${context.packageName}.fileprovider",
                          File(savedPath),
                      )
                  }
                  val installIntent = android.content.Intent(android.content.Intent.ACTION_VIEW).apply {
                      setDataAndType(uri, "application/vnd.android.package-archive")
                      addFlags(android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION)
                      addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)
                  }
                  context.startActivity(installIntent)
              }.onFailure { err ->
                  DiagLog.w(context, DiagLog.Category.DOWNLOAD, "自动拉起 APK 安装失败：${err.message}")
              }
          }
          val callback = taskCallbacks.remove(roomId)
          if (callback != null) {
              runCatching { callback() }
          } else if (latest.cleanupId.isNotBlank()) {
              runCatching { cleanupStoredCloudDir(latest) }
          }
          if (latest.cleanupId.isNotBlank()) {
              runCatching { dao.updateCleanupId(roomId, "") }
          }
          DiagLog.i(context, DiagLog.Category.DOWNLOAD, "下载完成：id=$roomId 实际=$actualSize")
        } catch (cancelled: kotlinx.coroutines.CancellationException) {
            committedPath?.let { path -> withContext(kotlinx.coroutines.NonCancellable + Dispatchers.IO) { DownloadSaver.delete(context, path) } }
            throw cancelled
        } catch (error: Exception) {
            committedPath?.let { path -> withContext(kotlinx.coroutines.NonCancellable + Dispatchers.IO) { DownloadSaver.delete(context, path) } }
            if (!operation.isActive) throw kotlinx.coroutines.CancellationException("保存已取消", error)
            val latest = dao.get(roomId)
            if (latest != null && latest.attemptGeneration == expectedGeneration && latest.status == DownloadTaskEntity.STATUS_DOWNLOADING) {
                val saveFailed = latest.pipelineStage == "SAVING" || latest.pipelineStage == "SAVE_FAILED"
                val refined = analyticsRefinedErrorCategory(
                    "${error.javaClass.simpleName}: ${error.message.orEmpty()}",
                    analyticsSource(latest.platform, latest.url),
                )
                synchronized(terminalDetails) {
                    val prev = terminalDetails[roomId]
                    terminalDetails[roomId] = (prev ?: DownloadDiagnostics(
                        firstByteMillis = null,
                        probeMillis = 0L,
                        transferMillis = 0L,
                        failureStage = if (saveFailed) "finalizing" else "verifying",
                    )).copy(refinedError = refined)
                }
                dao.failGeneration(roomId, expectedGeneration,
                    DownloadRecoveryPolicy.processingFailure(error, saveFailed),
                    if (saveFailed) "SAVE_FAILED" else null)
                // YG-2.8.14-018: SAF 存储权限撤权或保存失败后立即清掉自动重连/重试，杜绝 save_failed 刷屏
                networkReconnectMonitor.clearTask(roomId)
                rateLimitUntil.remove(roomId)
            }
            clearSdkMapping(roomId, expectedGeneration)
            _stats.update { it - roomId }
            DiagLog.e(
                context,
                DiagLog.Category.STORAGE,
                formatStructuredDiag(
                    roomId = roomId,
                    task = latest ?: task,
                    stage = if (latest?.pipelineStage == "SAVING" || latest?.pipelineStage == "SAVE_FAILED") "saving" else "processing",
                    conns = "0",
                    detail = "${error.javaClass.simpleName}: ${error.message}",
                ),
                error,
            )
        } finally {
            unregisteredProcessed?.let { file ->
                withContext(kotlinx.coroutines.NonCancellable + Dispatchers.IO) {
                    if (file.isDirectory) file.deleteRecursively() else file.delete()
                }
            }
            sdkFinished(roomId, expectedGeneration)
        }
    }

    private suspend fun onSdkFailure(roomId: Long, event: TurboEvent.Failed, generation: Long) {
        val pauseSerial = pauseSerials[roomId] ?: 0L
        val nativeFailure = nativePreview.takeDiagnostics(event.taskId)
        try {
            client.awaitSettled(event.taskId)
            val task = dao.get(roomId) ?: return
            if (task.attemptGeneration != generation || task.status != DownloadTaskEntity.STATUS_DOWNLOADING ||
                turboIds[roomId] != event.taskId) return
            val failedDetails = client.taskDetails(event.taskId)
            val status = nativeFailure?.lastHttpStatus ?: failedDetails?.lastHttpStatus
            val strategyDirective = EngineLayerPipeline.evaluateStrategy(
                context = context,
                strategyContext = StrategyContext(
                    taskId = roomId.toString(),
                    url = task.url,
                    host = runCatching { java.net.URI(task.url).host.orEmpty() }.getOrDefault(""),
                    phase = StrategyPhase.HTTP_ERROR,
                    httpStatus = status ?: 0,
                    activeConnections = _stats.value[roomId]?.chunkCount ?: 0,
                    downloadedBytes = lastSeenBytes[roomId] ?: task.downloadedSize,
                    totalBytes = taskSizes[roomId] ?: task.totalSize,
                    errorCode = event.reason,
                ),
            )
            if (strategyDirective != null) {
                if (strategyDirective.maxConnections == 1 || strategyDirective.downgradeSingleConn == true) {
                    singleConnFallback[roomId] = true
                }
                val delayMs = strategyDirective.retryDelayMs
                if (delayMs != null && delayMs > 0) {
                    rateLimitUntil[roomId] = System.currentTimeMillis() + delayMs.toLong().coerceAtMost(60_000L)
                }
            }
            val diagStage = nativeFailure?.failureStage
                ?: failedDetails?.failureStage?.name?.lowercase()
                ?: "transferring"
            val connsSummary = _stats.value[roomId]?.connectionSummary() ?: "-"
            val failureNow = System.currentTimeMillis()
            val recentFailures = recordFailureTimestamp(roomId, failureNow)
            if (recentFailures.size >= 3) {
                val freeCache = runCatching { turboCacheDir().usableSpace }.getOrDefault(0L)
                val freeExt = runCatching { Environment.getExternalStorageDirectory().usableSpace }.getOrDefault(0L)
                FlightRecorder.inspectActiveTasks(
                    snapshots = listOf(
                        TaskInspectionSnapshot(
                            taskId = roomId,
                            source = analyticsSource(task.platform, task.url),
                            stage = diagStage,
                            downloadedBytes = lastSeenBytes[roomId] ?: task.downloadedSize,
                            totalBytes = taskSizes[roomId] ?: task.totalSize,
                            activeSinceMs = taskActiveSinceMs[roomId] ?: failureNow,
                            lastByteAdvanceAtMs = lastProgressSample[roomId]?.second ?: failureNow,
                            recentFailureTimestampsMs = recentFailures,
                            isActive = false,
                        )
                    ),
                    freeCacheBytes = freeCache,
                    freeExtBytes = freeExt,
                    nowMs = failureNow,
                )
            }
            val refinedError = analyticsRefinedErrorCategory(
                event.reason,
                analyticsSource(task.platform, task.url),
                status,
            )
            val sourceKey = ProviderDownloadPolicy.sourceKey(task.platform, task.url)
            val expired = ProviderDownloadPolicy.isExpiredSourceFailure(status, event.reason, sourceKey)
            val refreshRef = CloudTaskRefresher.decodeReference(task.refreshReferenceJson)
            val attemptCount = refreshCoordinator.refreshAttempts(roomId)
            val canAttemptRefresh = expired &&
                !refreshTerminalStop.contains(roomId) &&
                attemptCount < SourceRefreshCoordinator.MAX_REFRESHES && (
                    refreshRef != null ||
                        task.sourceAccountId.isNotBlank() ||
                        task.platform.equals("baidu", ignoreCase = true)
                    )
            if (canAttemptRefresh) {
                diagWarnThrottled(
                    roomId = roomId,
                    reasonKey = "refresh_403",
                    category = DiagLog.Category.DOWNLOAD,
                    message = formatStructuredDiag(
                        roomId = roomId,
                        task = task,
                        stage = "refreshing",
                        httpStatus = status,
                        conns = connsSummary,
                        detail = "attempt=${attemptCount + 1} reason=${event.reason}",
                    ),
                )
                val headers = taskHeaders[roomId] ?: parseHeadersJson(task.requestHeadersJson)
                val outcome = refreshCoordinator.refreshSingleflight(
                    taskId = roomId,
                    previousUrl = task.url,
                    previousHeaders = headers,
                    httpStatus = status ?: 0,
                    reason = event.reason,
                ) {
                    sourceRefresher.refreshOutcome(task, headers, status ?: 0, event.reason)
                }
                if (outcome is RefreshOutcome.Success &&
                    (pauseSerials[roomId] ?: 0L) == pauseSerial &&
                    turboIds[roomId] == event.taskId &&
                    dao.replaceSource(
                        roomId,
                        generation,
                        outcome.url,
                        JSONObject(outcome.headers as Map<*, *>).toString(),
                    ) > 0
                ) {
                    refreshCoordinator.markSourceReplaced(roomId)
                    taskHeaders[roomId] = outcome.headers
                    clearSdkMapping(roomId, generation)
                    // 换链重提期间先持有临时保活，避免计数短暂归零停服后又在后台触发 startForegroundService()
                    val handoffHeld = sdkGenerations[roomId] == generation
                    if (handoffHeld) onTaskStarted(roomId)
                    sdkFinished(roomId, generation)
                    DiagLog.i(
                        context,
                        DiagLog.Category.DOWNLOAD,
                        formatStructuredDiag(
                            roomId = roomId,
                            task = task,
                            stage = "refresh_ok",
                            httpStatus = status,
                            conns = connsSummary,
                            detail = "auto refreshed source=${outcome.source} attempt=${refreshCoordinator.refreshAttempts(roomId)}",
                        ),
                    )
                    val backoffMs = (refreshCoordinator.refreshAttempts(roomId) * 1_500L).coerceAtMost(6_000L)
                    kotlinx.coroutines.delay(backoffMs)
                    if ((pauseSerials[roomId] ?: 0L) != pauseSerial) {
                        if (handoffHeld) onTaskFinished()
                        return
                    }
                    startTransfer(roomId, outcome.headers, requiredPauseSerial = pauseSerial, handoffKeepAliveHeld = handoffHeld)
                    return
                }
                if (outcome !is RefreshOutcome.Success) {
                    val stopDetail = when (outcome) {
                        is RefreshOutcome.PermanentReject -> { refreshTerminalStop.add(roomId); "permanent_reject: ${outcome.reason}" }
                        is RefreshOutcome.MissingContext -> { refreshTerminalStop.add(roomId); "missing_context: ${outcome.reason}" }
                        is RefreshOutcome.DuplicateUrl -> { refreshTerminalStop.add(roomId); "duplicate_url: ${outcome.url}" }
                        is RefreshOutcome.PluginUnavailable -> { refreshTerminalStop.add(roomId); "plugin_unavailable: ${outcome.reason}" }
                        is RefreshOutcome.AuthRequired -> { refreshTerminalStop.add(roomId); "auth_required: ${outcome.reason}" }
                        is RefreshOutcome.BudgetExhausted -> { refreshTerminalStop.add(roomId); "budget_exhausted: ${outcome.reason}" }
                        is RefreshOutcome.RateLimited -> { refreshTerminalStop.add(roomId); "rate_limited: ${outcome.reason}" }
                        is RefreshOutcome.Failed -> "failed: ${outcome.reason}"
                        is RefreshOutcome.Success -> ""
                    }
                    diagWarnThrottled(
                        roomId,
                        "refresh_missing_source",
                        DiagLog.Category.DOWNLOAD,
                        formatStructuredDiag(roomId, task, "refresh_failed", httpStatus = status, detail = stopDetail),
                    )
                }
            }
            if (turboIds[roomId] != event.taskId) return
            val isResumeIdentityErr = event.reason.contains("Resume identity cannot be verified", ignoreCase = true) ||
                event.reason.contains("Source validator changed", ignoreCase = true) ||
                event.reason.contains("Replaced source content mismatch", ignoreCase = true) ||
                event.reason.contains("无法校验原生断点")
            val currentBytes = lastSeenBytes[roomId] ?: task.downloadedSize
            // P1 硬红线：已发生换源（无论 < / = / > 10 MiB）或已有已落盘字节 > 0 时，严禁删文件旧兜底！
            if (isResumeIdentityErr &&
                refreshCoordinator.canDeletePartialForFallback(roomId, currentBytes) &&
                currentBytes <= 10L * 1024L * 1024L &&
                (resumeResetAttempts.putIfAbsent(roomId, 1) == null) &&
                (pauseSerials[roomId] ?: 0L) == pauseSerial
            ) {
                val retryHeaders = taskHeaders[roomId] ?: parseHeadersJson(task.requestHeadersJson)
                diagWarnThrottled(
                    roomId = roomId,
                    reasonKey = "resume_identity_reset",
                    category = DiagLog.Category.DOWNLOAD,
                    message = formatStructuredDiag(
                        roomId = roomId,
                        task = task,
                        stage = "resume_reset",
                        httpStatus = status,
                        conns = connsSummary,
                        detail = "clearing empty unreplaced resume sidecar (bytes=$currentBytes) and restarting once",
                    ),
                )
                val output = turboOutputs[roomId] ?: File(turboCacheDir(), "task_${roomId}.part")
                withContext(Dispatchers.IO) {
                    runCatching { output.delete() }
                    output.parentFile?.listFiles { f -> f.name.startsWith("${output.name}.") }?.forEach {
                        runCatching { it.delete() }
                    }
                }
                lastSeenBytes[roomId] = 0L
                runCatching { dao.updateProgressGeneration(roomId, generation, 0L, task.totalSize) }
                clearSdkMapping(roomId, generation)
                val handoffHeld = sdkGenerations[roomId] == generation
                if (handoffHeld) onTaskStarted(roomId)
                sdkFinished(roomId, generation)
                startTransfer(roomId, retryHeaders, requiredPauseSerial = pauseSerial, handoffKeepAliveHeld = handoffHeld)
                return
            }
            val isRangeIgnoredErr = event.reason.contains("Server ignored requested Range", ignoreCase = true) ||
                event.reason.contains("Invalid Content-Range", ignoreCase = true)
            // P1 硬红线：已换源或已有已落盘字节 > 0 时遇到 Range 200 / 错误 206，严禁删文件或覆盖断点！
            if (isRangeIgnoredErr &&
                refreshCoordinator.canDeletePartialForFallback(roomId, currentBytes) &&
                singleConnFallback.putIfAbsent(roomId, true) == null &&
                (pauseSerials[roomId] ?: 0L) == pauseSerial
            ) {
                val retryHeaders = taskHeaders[roomId] ?: parseHeadersJson(task.requestHeadersJson)
                diagWarnThrottled(
                    roomId = roomId,
                    reasonKey = "range_ignored_single_conn",
                    category = DiagLog.Category.DOWNLOAD,
                    message = formatStructuredDiag(
                        roomId = roomId,
                        task = task,
                        stage = "range_fallback",
                        httpStatus = status,
                        conns = connsSummary,
                        detail = "fresh 0-byte task: server ignored Range; retrying with 1 connection",
                    ),
                )
                val output = turboOutputs[roomId] ?: File(turboCacheDir(), "task_${roomId}.part")
                withContext(Dispatchers.IO) {
                    runCatching { output.delete() }
                    output.parentFile?.listFiles { f -> f.name.startsWith("${output.name}.") }?.forEach {
                        runCatching { it.delete() }
                    }
                }
                lastSeenBytes[roomId] = 0L
                runCatching { dao.updateProgressGeneration(roomId, generation, 0L, task.totalSize) }
                clearSdkMapping(roomId, generation)
                val handoffHeld = sdkGenerations[roomId] == generation
                if (handoffHeld) onTaskStarted(roomId)
                sdkFinished(roomId, generation)
                startTransfer(roomId, retryHeaders, requiredPauseSerial = pauseSerial, handoffKeepAliveHeld = handoffHeld)
                return
            }
            if (RateLimitCooldown.applies(event.reason, status)) {
                val failures = rateLimitFailures.compute(roomId) { _, previous -> ((previous ?: 0) + 1).coerceAtMost(5) } ?: 1
                val parsedRetryMs = DownloadFailureClassifier.parseRetryAfterMs(event.reason)
                if (parsedRetryMs > 0L) {
                    refreshCoordinator.recordRetryAfter(roomId, parsedRetryMs)
                }
                if (refreshCoordinator.shouldFastRetryRateLimit(parsedRetryMs, failures) &&
                    (pauseSerials[roomId] ?: 0L) == pauseSerial
                ) {
                    val retryHeaders = taskHeaders[roomId] ?: parseHeadersJson(task.requestHeadersJson)
                    diagWarnThrottled(
                        roomId = roomId,
                        reasonKey = "ratelimit_retry",
                        category = DiagLog.Category.DOWNLOAD,
                        message = formatStructuredDiag(
                            roomId = roomId,
                            task = task,
                            stage = "rate_limit_retry",
                            httpStatus = status,
                            conns = connsSummary,
                            detail = "first rate-limit (no Retry-After): halving connections and retrying once",
                        ),
                    )
                    clearSdkMapping(roomId, generation)
                    val handoffHeld = sdkGenerations[roomId] == generation
                    if (handoffHeld) onTaskStarted(roomId)
                    sdkFinished(roomId, generation)
                    delay(1_500L)
                    if ((pauseSerials[roomId] ?: 0L) == pauseSerial) {
                        startTransfer(roomId, retryHeaders, requiredPauseSerial = pauseSerial, handoffKeepAliveHeld = handoffHeld)
                    } else if (handoffHeld) {
                        onTaskFinished()
                    }
                    return
                }
                clearSdkMapping(roomId, generation)
                _stats.update { it - roomId }
                metadataAtMs.remove(roomId)
                lastSeenBytes.remove(roomId)
                (nativeFailure ?: DownloadDiagnostics.from(failedDetails)
                    ?: DownloadDiagnostics(null, 0L, 0L, status, diagStage)).let { details ->
                    synchronized(terminalDetails) { terminalDetails[roomId] = details.copy(refinedError = refinedError) }
                }
                val delayMs = maxOf(RateLimitCooldown.delayMs((failures - 1).coerceAtLeast(1)), parsedRetryMs)
                val until = System.currentTimeMillis() + delayMs
                rateLimitUntil[roomId] = until
                val sourceKey = RateLimitCooldown.sourceKey(task.platform, task.url)
                val sharedUntil = sourceKey?.let { key ->
                    sourceRateLimitUntil.compute(key) { _, previous -> maxOf(previous ?: 0L, until) }
                }
                val failureText = RateLimitCooldown.message(status, sharedUntil ?: until)
                diagWarnThrottled(
                    roomId = roomId,
                    reasonKey = "cooldown",
                    category = DiagLog.Category.DOWNLOAD,
                    message = formatStructuredDiag(
                        roomId = roomId,
                        task = task,
                        stage = "rate_limit_cooldown",
                        httpStatus = status,
                        conns = connsSummary,
                        detail = "consecutive=$failures cooldown=${delayMs / 1000}s ${event.reason}",
                    ),
                )
                dao.failGeneration(roomId, generation, failureText)
                networkReconnectMonitor.recordFailure(roomId, status, event.reason)
                DiagLog.e(
                    context,
                    DiagLog.Category.DOWNLOAD,
                    formatStructuredDiag(
                        roomId = roomId,
                        task = task,
                        stage = diagStage,
                        httpStatus = status,
                        conns = connsSummary,
                        detail = failureText,
                    ),
                )
                return
            }
            clearSdkMapping(roomId, generation)
            _stats.update { it - roomId }
            metadataAtMs.remove(roomId)
            lastSeenBytes.remove(roomId)
            (nativeFailure ?: DownloadDiagnostics.from(failedDetails)
                ?: DownloadDiagnostics(null, 0L, 0L, status, diagStage)).let { details ->
                synchronized(terminalDetails) { terminalDetails[roomId] = details.copy(refinedError = refinedError) }
            }
            rateLimitUntil.remove(roomId)
            rateLimitFailures.remove(roomId)
            val failureText = DownloadRecoveryPolicy.displayFailure(event.reason)
            dao.failGeneration(roomId, generation, failureText)
            networkReconnectMonitor.recordFailure(roomId, status, event.reason)
            if (DownloadRecoveryPolicy.shouldDiscardPartial(event.reason)) turboOutputs.remove(roomId)?.delete()
            DiagLog.e(
                context,
                DiagLog.Category.DOWNLOAD,
                formatStructuredDiag(
                    roomId = roomId,
                    task = task,
                    stage = diagStage,
                    httpStatus = status,
                    conns = connsSummary,
                    detail = event.reason,
                ),
            )
        } finally {
            sdkFinished(roomId, generation)
        }
    }

    private fun formatSpeed(bytesPerSec: Long): String {
        if (bytesPerSec <= 0) return ""
        val units = arrayOf("B/s", "KB/s", "MB/s", "GB/s")
        var value = bytesPerSec.toDouble()
        var i = 0
        while (value >= 1024 && i < units.size - 1) {
            value /= 1024
            i++
        }
        return String.format("%.1f %s", value, units[i])
    }

    @Volatile
    private var wakeLock: android.os.PowerManager.WakeLock? = null

    private fun acquireWakeLockIfNeeded() {
        if (!keepWhenLockedProvider()) return
        val pm = context.getSystemService(Context.POWER_SERVICE) as? android.os.PowerManager ?: return
        if (wakeLock == null) {
            wakeLock = pm.newWakeLock(
                android.os.PowerManager.PARTIAL_WAKE_LOCK, "yunget:download"
            ).apply { setReferenceCounted(false) }
        }
        wakeLock?.let { if (!it.isHeld) it.acquire() }
    }

    private fun releaseWakeLock() {
        wakeLock?.let { if (it.isHeld) it.release() }
    }

    private suspend fun saveSingleToDestination(
        roomId: Long,
        fileName: String,
        source: File,
        operation: kotlin.coroutines.CoroutineContext,
        onCommitted: (String) -> Unit,
    ): String {
        val settings = com.yunget.app.data.prefs.SettingsRepository(context)
        val conflictPolicy = FileConflictPolicy.fromKey(settings.fileConflictPolicy)
        val categorySubDir = DownloadCategoryRules
            .resolveSubDirectory(fileName, settings.autoCategorizeDownloads)
            .ifBlank { null }
        val destination = saveLock.withLock {
            kotlinx.coroutines.currentCoroutineContext().ensureActive()
            withContext(Dispatchers.IO) {
                DownloadSaver.openDestinationOrThrow(
                    context = context,
                    fileName = fileName,
                    targetDirUri = saveDirProvider(),
                    conflictPolicy = conflictPolicy,
                    categorySubDir = categorySubDir,
                )
            }
        }
        var saveError: Exception? = null
        var enteredSave = false
        val copyStartNs = System.nanoTime()
        return try {
            val savedPath = withContext(Dispatchers.IO) {
                enteredSave = true
                DownloadSaver.saveToDestination(
                    destination = destination,
                    source = source,
                    shouldContinue = { operation.isActive },
                    onProgress = { copied, total ->
                        val elapsedNs = (System.nanoTime() - copyStartNs).coerceAtLeast(1L)
                        val copySpeed = if (copied > 0L) (copied * 1_000_000_000.0 / elapsedNs).toLong() else 0L
                        val remain = if (copySpeed > 0L && total > copied) (total - copied) * 1000L / copySpeed else -1L
                        _stats.update { map ->
                            val prev = map[roomId] ?: DownloadStats()
                            map + (roomId to prev.copy(
                                speed = copySpeed,
                                remainMillis = remain,
                                chunkCount = 0,
                                stageLabel = "SAVING",
                                stageCopiedBytes = copied,
                                stageTotalBytes = total,
                                stageSpeedBytesPerSec = copySpeed,
                            ))
                        }
                    },
                ) { err ->
                    saveError = err
                    Log.e(TAG, "保存异常（$fileName）: ${err.message}")
                }
            }
            if (savedPath != null) {
                onCommitted(savedPath)
                savedPath
            } else {
                throw saveError ?: IllegalStateException("保存失败")
            }
        } catch (t: Throwable) {
            if (!enteredSave) destination.abort()
            throw t
        }
    }

    private fun extractCleanupId(submission: DownloadSubmissionContext): String {
        fun findInJson(raw: String): String {
            if (raw.isBlank() || raw == "{}") return ""
            val obj = runCatching { JSONObject(raw) }.getOrNull() ?: return ""
            val direct = obj.optString("cleanupId").takeIf { !obj.isNull("cleanupId") && it.isNotBlank() }
                ?: obj.optString("cleanupDirFid").takeIf { !obj.isNull("cleanupDirFid") && it.isNotBlank() }
            if (!direct.isNullOrBlank()) return direct.trim()
            val extra = obj.optJSONObject("extra") ?: return ""
            val inExtra = extra.optString("cleanupId").takeIf { !extra.isNull("cleanupId") && it.isNotBlank() }
                ?: extra.optString("cleanupDirFid").takeIf { !extra.isNull("cleanupDirFid") && it.isNotBlank() }
            return inExtra?.trim().orEmpty()
        }
        return findInJson(submission.refreshReferenceJson).ifBlank { findInJson(submission.transferPolicyJson) }
    }

    private suspend fun cleanupStoredCloudDir(task: DownloadTaskEntity) {
        val cleanupId = task.cleanupId.trim()
        if (cleanupId.isBlank()) return
        val headers = taskHeaders[task.id] ?: parseHeadersJson(task.requestHeadersJson)
        val refPlatform = TaskRefreshReference.decode(task.refreshReferenceJson)?.platform
        val platform = task.platform.trim().lowercase().ifBlank { refPlatform.orEmpty() }
        val db = AppDatabase.get(context)
        when (platform) {
            DownloadPlatform.QUARK, "quark", "夸克", "夸克网盘" -> {
                val api = QuarkApi()
                val repo = QuarkAccountRepository(db.quarkAccountDao(), api)
                val cookie = if (task.sourceAccountId.isNotBlank()) {
                    repo.getFreshCookie(task.sourceAccountId) ?: db.quarkAccountDao().getById(task.sourceAccountId)?.cookie
                } else {
                    headers["Cookie"]?.takeIf { it.isNotBlank() } ?: repo.getFreshCookie() ?: db.quarkAccountDao().getAccount()?.cookie
                }.orEmpty()
                if (cookie.isNotBlank()) QuarkResolveRepository(api).cleanupTempDir(cleanupId, cookie)
            }
            DownloadPlatform.PAN115, "pan115", "115", "115网盘" -> {
                val dao = db.pan115AccountDao()
                val cookie = (if (task.sourceAccountId.isNotBlank()) dao.getById(task.sourceAccountId)?.cookie else null)
                    ?: headers["Cookie"]?.takeIf { it.isNotBlank() }
                    ?: dao.getAccount()?.cookie.orEmpty()
                if (cookie.isNotBlank()) Pan115ResolveRepository(Pan115Api()).cleanupTempDir(cleanupId, cookie)
            }
            DownloadPlatform.GUANGYA, "guangya", "光鸭", "光鸭云盘" -> {
                val dao = db.guangYaAccountDao()
                val api = GuangYaApi()
                val token = (if (task.sourceAccountId.isNotBlank()) dao.getById(task.sourceAccountId)?.accessToken else null)
                    ?: GuangYaAccountRepository(dao, api).ensureAccessToken()
                    ?: dao.getAccount()?.accessToken.orEmpty()
                if (token.isNotBlank()) GuangYaResolveRepository(api) { token }.cleanupTempDir(cleanupId, token)
            }
            DownloadPlatform.XUNLEI, "xunlei", "迅雷", "迅雷网盘" -> {
                val dao = db.xunleiAccountDao()
                val owner = if (task.sourceAccountId.isNotBlank()) dao.getById(task.sourceAccountId) else dao.getAccount()
                val token = owner?.accessToken.orEmpty()
                if (token.isNotBlank()) {
                    val api = XunleiApi()
                    val repo = XunleiAccountRepository(dao, api).also { r ->
                        api.refreshTokenProvider = { devId, tok -> r.refreshSession(tok, devId) }
                    }
                    val deviceId = owner?.deviceId?.ifBlank { XunleiApi.newDeviceId() } ?: XunleiApi.newDeviceId()
                    XunleiResolveRepository(
                        api = api,
                        accountProvider = { (if (task.sourceAccountId.isNotBlank()) dao.getById(task.sourceAccountId) else dao.getAccount())?.accessToken },
                        deviceIdProvider = { deviceId },
                        captchaProvider = { owner?.captchaToken.orEmpty() },
                        refreshProvider = { tok -> repo.refreshSession(tok, deviceId) },
                    ).cleanupTempDir(cleanupId, token)
                }
            }
        }
    }

    private fun turboCacheDir(): File =
        File(context.externalCacheDir ?: context.cacheDir, "turbodl_tmp")
}
