package com.yunget.app.data.download

import com.yunget.app.data.db.DownloadTaskEntity
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone

enum class FailureOrigin(val label: String) {
    REMOTE("源端"),
    LOCAL("本地"),
}

enum class FailureCategory(val label: String) {
    EXPIRED_LINK("直链已过期"),
    AUTH_EXPIRED("登录已失效"),
    RATE_LIMITED("限流等待"),
    STORAGE_SPACE("存储空间不足"),
    STORAGE_PERM("存储权限受限"),
    WRITE_CONFLICT("写入冲突"),
    SOURCE_GONE("资源不存在"),
    INTEGRITY("校验失败"),
    NETWORK("网络中断"),
    UNKNOWN("下载失败"),
}

enum class FailureNextAction {
    REPLACE_LINK,
    RELOGIN,
    SWITCH_DIR,
    CANCEL_WAIT,
    RETRY,
}

data class TaskFailureInfo(
    val category: FailureCategory,
    val origin: FailureOrigin,
    val stageLabel: String,
    val actionHint: String,
    val nextAction: FailureNextAction,
    val retryAfterSec: Int = 0,
    val httpStatus: Int? = null,
)

/**
 * 2.8.14 统一失败分类与脱敏诊断器：
 * - 覆盖 YG-2.8.14-001 失败分类、002 下次重试时间、008 复制脱敏原因、010 定位失败步骤、011 区分源端与本地、013 Retry-After 解析。
 */
object DownloadFailureClassifier {
    private val retryAfterTagRegex = Regex("""(?i)retry[_-]?after\s*[=:]\s*(\d+)\s*s?""")
    private val urlRegex = Regex("""https?://[^\s"'<>]+""")
    private val secretKvRegex = Regex("""(?i)(token|cookie|password|passwd|pwd|secret|authorization|auth_key|sign)=([^&\s;"']+)""")

    fun parseRetryAfterMs(raw: String?, nowMs: Long = System.currentTimeMillis()): Long {
        val text = raw?.trim().orEmpty()
        if (text.isEmpty()) return 0L
        text.toLongOrNull()?.let { sec ->
            if (sec > 0) return sec.coerceAtMost(86_400L) * 1000L
        }
        retryAfterTagRegex.find(text)?.groupValues?.getOrNull(1)?.toLongOrNull()?.let { sec ->
            if (sec > 0) return sec.coerceAtMost(86_400L) * 1000L
        }
        for (pattern in listOf("EEE, dd MMM yyyy HH:mm:ss zzz", "EEEE, dd-MMM-yy HH:mm:ss zzz")) {
            val parsed = runCatching {
                SimpleDateFormat(pattern, Locale.US).apply {
                    timeZone = TimeZone.getTimeZone("GMT")
                }.parse(text)?.time
            }.getOrNull()
            if (parsed != null && parsed > nowMs) {
                return (parsed - nowMs).coerceAtMost(86_400_000L)
            }
        }
        return 0L
    }

    fun stageLabel(pipelineStage: String, diagStage: String?): String {
        val p = pipelineStage.uppercase(Locale.ROOT)
        if (p == "SAVE_FAILED" || p == "SAVING") return "写入保存"
        if (p == "PROCESSING") return "后处理"
        return when (diagStage?.lowercase(Locale.ROOT)) {
            "resolve" -> "解析取链"
            "queued", "probing" -> "探测文件"
            "transferring", "network" -> "传输下载"
            "verifying" -> "校验文件"
            "finalizing", "saving", "save_failed" -> "写入保存"
            else -> "传输下载"
        }
    }

    fun classify(
        task: DownloadTaskEntity,
        diag: DownloadDiagnostics? = null,
        retryUntilMs: Long? = null,
        nowMs: Long = System.currentTimeMillis(),
    ): TaskFailureInfo {
        val msg = task.errorMsg.lowercase(Locale.ROOT)
        val stage = stageLabel(task.pipelineStage, diag?.failureStage)
        val http = diag?.lastHttpStatus
        val waitSecFromCooldown = retryUntilMs?.let { ((it - nowMs) / 1000L).toInt().coerceAtLeast(0) } ?: 0
        val waitSecFromMsg = (parseRetryAfterMs(task.errorMsg, nowMs) / 1000L).toInt()
        val waitSec = maxOf(waitSecFromCooldown, waitSecFromMsg)

        fun build(
            cat: FailureCategory,
            origin: FailureOrigin,
            hint: String,
            action: FailureNextAction,
        ) = TaskFailureInfo(
            category = cat,
            origin = origin,
            stageLabel = stage,
            actionHint = hint,
            nextAction = action,
            retryAfterSec = waitSec,
            httpStatus = http,
        )

        if (msg.contains("重复写入") || msg.contains("写入冲突") || msg.contains("另一活跃任务")) {
            return build(
                FailureCategory.WRITE_CONFLICT,
                FailureOrigin.LOCAL,
                "同一文件已有活跃任务正在写入，请等待完成或切换保存位置",
                FailureNextAction.SWITCH_DIR,
            )
        }
        if (msg.contains("enospc") || msg.contains("no space") || msg.contains("空间不足") || diag?.refinedError == "enospc") {
            return build(
                FailureCategory.STORAGE_SPACE,
                FailureOrigin.LOCAL,
                "存储空间不足，请清理空间或切换保存位置后继续（已保留断点）",
                FailureNextAction.SWITCH_DIR,
            )
        }
        if (msg.contains("存储权限") || msg.contains("permission") || msg.contains("securityexception") ||
            msg.contains("disk operation failed") || msg.contains("prior checkpoint retained") ||
            msg.contains("file lock") || msg.contains("read-only") || msg.contains("access is denied") ||
            task.pipelineStage == "SAVE_FAILED" || diag?.refinedError == "permission"
        ) {
            return build(
                FailureCategory.STORAGE_PERM,
                FailureOrigin.LOCAL,
                "保存目录权限受限、磁盘写入失败或文件被占用，请检查目录权限或切换保存位置（已保留断点）",
                FailureNextAction.SWITCH_DIR,
            )
        }
        if (http == 429 || http == 503 || waitSec > 0 || msg.contains("限流") || msg.contains("rate limit") || msg.contains("429")) {
            val action = if (waitSec > 0) FailureNextAction.CANCEL_WAIT else FailureNextAction.RETRY
            val hint = if (waitSec > 0) {
                "服务端限流等待中，约 ${waitSec} 秒后可继续（也可取消等待立即重试）"
            } else {
                "服务端触发限流，已保留已下载断点，请稍后重试"
            }
            return build(FailureCategory.RATE_LIMITED, FailureOrigin.REMOTE, hint, action)
        }
        if (msg.contains("撤权") || msg.contains("重新登录") || msg.contains("登录失效") || msg.contains("登录已失效") ||
            (http == 401 && task.platform.isNotBlank() && task.platform != DownloadPlatform.VIDEO)
        ) {
            return build(
                FailureCategory.AUTH_EXPIRED,
                FailureOrigin.REMOTE,
                "原网盘账号登录已失效或被撤权，请按原账号重新登录",
                FailureNextAction.RELOGIN,
            )
        }
        if (http == 403 || http == 410 || msg.contains("过期") || msg.contains("expired") || msg.contains("403") || msg.contains("410")) {
            return build(
                FailureCategory.EXPIRED_LINK,
                FailureOrigin.REMOTE,
                "下载直链已失效，可点击「原位换链」刷新或粘贴新直链保留断点续传",
                FailureNextAction.REPLACE_LINK,
            )
        }
        if (http == 404 || msg.contains("404") || msg.contains("不存在")) {
            return build(
                FailureCategory.SOURCE_GONE,
                FailureOrigin.REMOTE,
                "源端文件不存在或链接已失效，请原位换链后继续",
                FailureNextAction.REPLACE_LINK,
            )
        }
        if (msg.contains("校验失败") || msg.contains("sha-256") || msg.contains("integrity")) {
            return build(
                FailureCategory.INTEGRITY,
                FailureOrigin.LOCAL,
                "文件完整性校验未通过，建议重新下载或校验源文件",
                FailureNextAction.RETRY,
            )
        }
        if (msg.contains("network") || msg.contains("网络") || msg.contains("超时") || msg.contains("timeout") ||
            msg.contains("dns") || msg.contains("reset") || msg.contains("eof")
        ) {
            return build(
                FailureCategory.NETWORK,
                FailureOrigin.REMOTE,
                "网络连接中断或超时，已保留同步进度，可直接重试",
                FailureNextAction.RETRY,
            )
        }
        return build(
            FailureCategory.UNKNOWN,
            FailureOrigin.REMOTE,
            "可查看失败阶段与脱敏原因后重试，或点击原位换链",
            FailureNextAction.RETRY,
        )
    }

    fun sanitizedReason(
        task: DownloadTaskEntity,
        diag: DownloadDiagnostics? = null,
        retryUntilMs: Long? = null,
        nowMs: Long = System.currentTimeMillis(),
    ): String {
        val info = classify(task, diag, retryUntilMs, nowMs)
        var clean = task.errorMsg.trim()
        if (task.fileName.length >= 3) clean = clean.replace(task.fileName, "[FILE]")
        if (task.savePath.length >= 4) clean = clean.replace(task.savePath, "[PATH]")
        clean = secretKvRegex.replace(clean, "$1=[REDACTED]")
        clean = urlRegex.replace(clean, "[URL]")
        if (clean.length > 160) clean = clean.take(160) + "…"
        val httpPart = info.httpStatus?.takeIf { it >= 400 }?.let { " | HTTP=$it" }.orEmpty()
        val src = task.platform.ifBlank { "direct" }
        return "分类=${info.category.label}（${info.origin.label}）| 阶段=${info.stageLabel} | 来源=$src$httpPart | 摘要=$clean"
    }
}
