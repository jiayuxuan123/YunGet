package com.yunget.app.data.download

import androidx.compose.runtime.Immutable
import com.yunget.app.data.db.DownloadTaskEntity
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.StateFlow
import java.io.File

/**
 * 下载管理器公共接口 —— 让「下载引擎」成为可替换的实现细节。
 *
 * ## 为什么需要它
 *
 * 原先只有一个 `typealias DownloadManager = TurboDownloadManager`，于是全 App
 * （7 个 ViewModel + MainScreen + SettingsScreen）都**静态绑定到 TurboDL 内核版**：
 * 想换引擎就得改所有调用点，等于「引擎不可替换」。旧实现 [LegacyDownloadManager]
 * 虽然逻辑完整，却因为这条 typealias 而成为死代码。
 *
 * ## 设计原则
 *
 * - **接口只放两边都真正具备的能力**（下载控制、任务列表、统计、存储权限），
 *   这些方法的签名在两个实现里本来就完全一致 —— 抽出来是零成本的；
 * - **引擎专有能力给默认实现**，不强迫 [LegacyDownloadManager] 实现：
 *   - `diagnose*`（现场诊断）只有 TurboDL 内核提供，默认返回"当前引擎不支持"；
 *   - `recoverInterruptedTasks` / `shutdown` 默认空实现（Legacy 没有引擎级资源要释放）。
 *
 * 这样接口是"可替换引擎"的真实边界，而不是把 TurboDL 的特有能力强加给所有实现。
 */
@Immutable
interface DownloadManager {

    /** 实时下载统计：任务 id → 速度/剩余时间/分片数 */
    val stats: StateFlow<Map<Long, DownloadStats>>

    /** 任务列表（Room Flow 直通，UI 直接 collect） */
    val tasks: Flow<List<DownloadTaskEntity>>

    /** 存储权限检查（UI 注入）；Android 10+ 或已授权返回 true */
    var storagePermissionProvider: suspend () -> Boolean

    /**
     * 入队并立即开始下载，返回 Room 任务 id。
     *
     * @param headers 请求头（Cookie/Referer/UA 等）；会被持久化，供进程重启后恢复下载使用
     * @param size 已知文件大小（字节）；-1 表示未知
     * @param submission 来源账号、刷新引用与传输策略等非敏感上下文
     * @param onComplete 成功完成后的清理回调（如删除网盘临时转存文件）；失败/取消不触发
     */
    suspend fun enqueue(
        url: String,
        fileName: String,
        headers: Map<String, String> = emptyMap(),
        size: Long = -1L,
        platform: String = "",
        fallbackUrl: String = "",
        altSources: List<DownloadSource> = emptyList(),
        mergeAudioUrl: String = "",
        mergeAudioHeaders: Map<String, String> = emptyMap(),
        motionUrl: String = "",
        audioOnly: Boolean = false,
        submission: DownloadSubmissionContext = DownloadSubmissionContext(),
        onComplete: suspend () -> Unit = {},
    ): Long

    /** 开始/恢复下载（断点续传） */
    fun start(id: Long, headers: Map<String, String> = emptyMap())

    /** 暂停下载（保留断点分片） */
    fun pause(id: Long)

    /** 重命名已完成任务的本地文件并同步更新数据库记录。 */
    suspend fun renameCompletedTask(id: Long, newFileName: String): Result<String> =
        Result.failure(UnsupportedOperationException("当前引擎暂不支持重命名"))

    /** 删除任务；[deleteLocal] 同时删除已保存的文件 */
    fun remove(id: Long, deleteLocal: Boolean = false)

    /** 删除一组选中的下载任务。 */
    fun removeBatch(ids: Collection<Long>, deleteLocal: Boolean = false) {
        ids.forEach { remove(it, deleteLocal) }
    }

    /**
     * 释放引擎持有的资源（连接池、线程池、常驻协程、WakeLock）。
     *
     * 默认空实现：不是所有引擎都有需要显式释放的资源。
     * 由持有方（ViewModel 的 `onCleared`）在生命周期结束时调用，且应幂等。
     */
    fun shutdown() { /* 默认无操作 */ }

    /** Only coarse terminal diagnostics; implementations without HTTP metrics return null. */
    fun terminalDiagnostics(id: Long): DownloadDiagnostics? = null

    /** 返回任务的限流/重试等待截止时间戳（毫秒），无等待返回 null（YG-2.8.14-002）。 */
    fun retryCooldownUntil(id: Long): Long? = null

    /** 取消当前限流等待并立即重试（YG-2.8.14-009）。 */
    fun cancelWaitAndRetry(id: Long) = start(id)

    /** 原位替换任务下载直链并保留原任务与已下载断点（YG-2.8.14-003）。 */
    suspend fun replaceTaskUrlInPlace(id: Long, newUrl: String): Result<Unit> =
        Result.failure(UnsupportedOperationException("当前引擎暂不支持原位换链"))

    /** 账号撤权/注销后立即停止该平台关联的活跃与等待任务请求（YG-2.8.14-018）。 */
    fun stopTasksForRevokedAccount(platform: String) {}

    /** 重新登录后按平台自动恢复因登录失效挂起的关联任务（YG-2.8.14-006 / 014）。 */
    fun autoResumeTasksForAccount(platform: String): Int = 0

    suspend fun finishRecording(id: Long): Boolean = false

    // ---------- 引擎专有：链接解析（默认不支持）----------

    /**
     * 用**插件注册的链接解析器**解析一条分享链接。
     *
     * 为什么要走引擎而不是宿主内置：微博/小红书/Pixiv 这类平台的解析是
     * **引擎级原生插件**（`turbo-plugin-parser`）在做，与 HLS 后端同一套机制。
     * 宿主只负责"把用户粘的链接交给插件、把结果摆到界面上"，
     * 平台改版时换插件即可，不必发新版 App。
     *
     * @return 解析结果；没有插件认领 / 引擎不支持时返回 null（调用方回退到内置路径）
     */
    suspend fun parseByPlugins(raw: String): PluginParseResult? = null

    /**
     * 进程启动时，把上次被杀遗留的"下载中/等待中"任务标为已暂停。
     *
     * 默认空实现。不这么做的后果：状态永远卡在"下载中"，用户无法点恢复。
     */
    fun recoverInterruptedTasks() { /* 默认无操作 */ }

    // ---------- 引擎专有：现场诊断（默认不支持）----------

    /**
     * 上一次诊断的运行状态（null = 从未运行）。
     * 仅 TurboDL 内核提供；其他引擎返回 null。
     */
    val diagnoseStatus: String? get() = null

    /** 上一次诊断的结果全文（供界面查看/分享）；其他引擎返回 null */
    val diagnoseLastResult: String? get() = null

    /**
     * 连接数扫描：用任务的真实链接测「吞吐随连接数的变化」，判定服务端限速模型。
     *
     * 【为什么需要 [freshUrlProvider]】任务表里存的 URL 是**取链时刻的签名直链**：
     * 网盘直链按设计短时有效（如夸克 `__puus` 约 3 小时），且分享转存类任务在下载完成后
     * 会删除云端临时目录 —— 那条直链**永久失效**。
     * 若不重新取链，诊断会在「所有任务都已过期」时直接报「没有链接可用的任务」，
     * 用户看到的就是一片"用不了"。
     *
     * 宿主（App）通过该回调用**当前登录态**重新取一次直链；返回 null 表示无法取链
     * （未登录 / 平台不支持），此时回退为直接使用任务里存的 URL。
     *
     * @param tiers 连接数档位（默认 8/16/32/64；上限刻意压到 64 —— 连接数拉满容易触发网盘风控）
     * @param windowMs 每档测量窗口
     * @return 可读报告；引擎不支持时返回说明文本
     */
    suspend fun diagnoseConnections(
        tiers: List<Int> = listOf(8, 16, 32, 64),
        windowMs: Long = 15_000,
        /**
         * 直接指定要测的链接（跳过"从任务里挑"）。
         *
         * 用途：当所有任务的直链都已过期时（网盘直链本就短时有效），
         * 用户可粘贴一条**当前有效**的直链继续做诊断，而不必重新解析整个分享。
         */
        urlOverride: String? = null,
        freshUrlProvider: suspend (taskId: Long) -> String? = { null },
    ): String = "当前下载引擎不支持连接数诊断（该功能需要 TurboDL 内核）。"

    /**
     * 并发任务扫描：固定每任务连接数，测「多任务并行能否叠加速度」。
     *
     * @param taskCounts 并行任务数档位
     * @param connectionsPerTask 每任务连接数（固定，只让任务数变化）
     * @param windowMs 每档测量窗口
     * @param freshUrlProvider 同 [diagnoseConnections]：把过期直链换成新取的
     * @return 可读报告；引擎不支持时返回说明文本
     */
    suspend fun diagnoseConcurrentTasks(
        taskCounts: List<Int> = listOf(1, 2, 3),
        connectionsPerTask: Int = 16,
        windowMs: Long = 15_000,
        freshUrlProvider: suspend (taskId: Long) -> String? = { null },
    ): String = "当前下载引擎不支持并发任务诊断（该功能需要 TurboDL 内核）。"
}

/**
 * 引擎可选实现清单 —— 供设置页展示与切换。
 *
 * 新增引擎时在此登记，UI 自动出现选项（避免"加了实现但忘了接 UI"）。
 */
enum class DownloadEngine(
    val id: String,
    val displayName: String,
    val description: String,
) {
    TURBODL(
        id = "turbodl",
        displayName = "TurboDL 原生引擎（统一内核）",
        description = "C++20 原生高速核心：动态分块、慢尾替换、限流自动恢复、HTTP/1.1/2/3、FTP/SFTP、HLS/DASH、BT/磁力与现场诊断。",
    ),
    ;

    companion object {
        fun fromId(id: String?): DownloadEngine =
            entries.firstOrNull { it.id == id } ?: TURBODL
    }
}
