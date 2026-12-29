package com.yunget.app.data.download

import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.network.model.DownloadLink
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Deferred
import java.net.URI
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap

/**
 * 统一宿主换链结果（区分可恢复停止、永久拒绝、插件缺失/未登录、缺上下文、重复 URL 与刷新成功）。
 */
internal sealed interface RefreshOutcome {
    data class Success(
        val url: String,
        val headers: Map<String, String>,
        val source: String,
        val link: DownloadLink,
    ) : RefreshOutcome

    data class PermanentReject(val reason: String) : RefreshOutcome
    data class MissingContext(val reason: String) : RefreshOutcome
    data class DuplicateUrl(val url: String) : RefreshOutcome
    data class PluginUnavailable(val reason: String) : RefreshOutcome
    data class AuthRequired(val reason: String) : RefreshOutcome
    data class BudgetExhausted(val reason: String) : RefreshOutcome
    data class RateLimited(val retryAfterMs: Long, val reason: String) : RefreshOutcome
    data class Failed(val reason: String) : RefreshOutcome
}

/** 插件适配器抽象，便于 JVM 单测注入确定性夹具。 */
internal interface PluginProviderRefresher {
    val providerId: String
    fun isEnabled(): Boolean
    fun invoke(operation: String, payload: Map<String, Any?>): Map<String, Any?>?
}

/** 异常类型：仅当插件明确未实现 `onRefreshDownloadLink` 时抛出，允许降级到上下文重建 `getDownloadLink`。 */
internal class MethodNotImplementedException(message: String) : RuntimeException(message)

/** 异常类型：永久拒绝/鉴权/缺上下文等明确错误，宿主严禁静默吞错或回退。 */
internal class ProviderRefreshException(
    val kind: Kind,
    override val message: String,
    val retryAfterMs: Long = 0L,
) : RuntimeException(message) {
    enum class Kind {
        PERMANENT_REJECT,
        AUTH_REQUIRED,
        MISSING_CONTEXT,
        RATE_LIMITED,
        FAILED,
    }
}

/**
 * 统一宿主换链协调器（Android P1）：
 * - 同任务单飞（并发多分片 403/410 只触发 1 次刷链）
 * - 每任务最多 2 次自动刷新、重复 URL 最多 1 次即停
 * - 插件优先：`onRefreshDownloadLink` 已实现时报错绝不吞错回退；仅未实现时按 `TaskRefreshReference` + 绑定账号重建 `getDownloadLink`
 * - 跨源换链剥离敏感头（Authorization / Cookie / Proxy-Authorization），除非插件为新源显式返回
 * - 严格尊重 `Retry-After`，拒绝在长退避时于 1.5s 抢跑重提
 * - 保护已落盘断点：替换源或已有字节 > 0 时严禁触发删文件旧兜底
 */
internal class SourceRefreshCoordinator(
    private val maxRefreshesPerTask: Int = MAX_REFRESHES,
) {
    private val inFlight = ConcurrentHashMap<Long, Deferred<RefreshOutcome>>()
    private val refreshCounts = ConcurrentHashMap<Long, Int>()
    private val seenUrls = ConcurrentHashMap<Long, MutableSet<String>>()
    private val replacedTasks = ConcurrentHashMap.newKeySet<Long>()
    private val retryAfterUntilMs = ConcurrentHashMap<Long, Long>()

    fun markSourceReplaced(taskId: Long) {
        replacedTasks.add(taskId)
    }

    fun isSourceReplaced(taskId: Long): Boolean = replacedTasks.contains(taskId)

    fun refreshAttempts(taskId: Long): Int = refreshCounts[taskId] ?: 0

    fun recordRetryAfter(taskId: Long, retryAfterMs: Long, nowMs: Long = System.currentTimeMillis()) {
        if (retryAfterMs > 0L) {
            retryAfterUntilMs[taskId] = maxOf(retryAfterUntilMs[taskId] ?: 0L, nowMs + retryAfterMs)
        }
    }

    fun clearTask(taskId: Long) {
        inFlight.remove(taskId)
        refreshCounts.remove(taskId)
        seenUrls.remove(taskId)
        replacedTasks.remove(taskId)
        retryAfterUntilMs.remove(taskId)
    }

    /**
     * 决定是否允许删除本地 `.part` 与侧车文件后重试：
     * - 一旦该任务发生过换源（无论 `< / = / > 10 MiB`）或已有任何已下载字节（`currentBytes > 0`），严禁删除！
     * - 仅允许全新 0 字节、未换源任务走常规单连接降级。
     */
    fun canDeletePartialForFallback(taskId: Long, currentBytes: Long): Boolean {
        if (replacedTasks.contains(taskId)) return false
        return currentBytes <= 0L
    }

    /**
     * 判断是否允许在 429/503 首次限流时走短退避（1.5s）重提：
     * 若响应或消息携带显式 `Retry-After`（`retryAfterMs > 0`），绝不抢跑！
     */
    fun shouldFastRetryRateLimit(retryAfterMs: Long, consecutiveFailures: Int): Boolean {
        if (retryAfterMs > 0L) return false
        return consecutiveFailures == 1
    }

    /**
     * 单飞执行换链动作。同一 `taskId` 并发调用会复用同一个 [Deferred]，只触发 1 次 `action()`。
     */
    suspend fun refreshSingleflight(
        taskId: Long,
        previousUrl: String,
        previousHeaders: Map<String, String>,
        httpStatus: Int,
        reason: String,
        nowMs: Long = System.currentTimeMillis(),
        action: suspend () -> RefreshOutcome,
    ): RefreshOutcome {
        val cooldownUntil = retryAfterUntilMs[taskId] ?: 0L
        if (cooldownUntil > nowMs) {
            return RefreshOutcome.RateLimited(cooldownUntil - nowMs, "处于 Retry-After 冷却期")
        }
        if (isPermanentRejection(httpStatus, reason)) {
            return RefreshOutcome.PermanentReject(reason.ifBlank { "源站永久拒绝访问 (HTTP $httpStatus)" })
        }

        val mine = CompletableDeferred<RefreshOutcome>()
        val existing = inFlight.putIfAbsent(taskId, mine)
        if (existing != null) {
            return existing.await()
        }

        return try {
            val attempts = refreshCounts.compute(taskId) { _, prev -> (prev ?: 0) + 1 } ?: 1
            if (attempts > maxRefreshesPerTask) {
                refreshCounts[taskId] = maxRefreshesPerTask
                val outcome = RefreshOutcome.BudgetExhausted("已达自动换链上限 ($maxRefreshesPerTask 次)")
                mine.complete(outcome)
                return outcome
            }

            val known = seenUrls.computeIfAbsent(taskId) { ConcurrentHashMap.newKeySet() }
            if (previousUrl.isNotBlank()) known.add(previousUrl.trim())

            val rawOutcome = try {
                action()
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                throw cancelled
            } catch (e: ProviderRefreshException) {
                when (e.kind) {
                    ProviderRefreshException.Kind.PERMANENT_REJECT -> RefreshOutcome.PermanentReject(e.message)
                    ProviderRefreshException.Kind.AUTH_REQUIRED -> RefreshOutcome.AuthRequired(e.message)
                    ProviderRefreshException.Kind.MISSING_CONTEXT -> RefreshOutcome.MissingContext(e.message)
                    ProviderRefreshException.Kind.RATE_LIMITED -> {
                        recordRetryAfter(taskId, e.retryAfterMs, nowMs)
                        RefreshOutcome.RateLimited(e.retryAfterMs, e.message)
                    }
                    ProviderRefreshException.Kind.FAILED -> RefreshOutcome.Failed(e.message)
                }
            } catch (e: Throwable) {
                RefreshOutcome.Failed(e.message ?: e.javaClass.simpleName)
            }

            val finalOutcome = when (rawOutcome) {
                is RefreshOutcome.Success -> {
                    val cleanUrl = rawOutcome.url.trim()
                    if (cleanUrl.isEmpty() || !known.add(cleanUrl)) {
                        RefreshOutcome.DuplicateUrl(cleanUrl.ifEmpty { previousUrl })
                    } else {
                        val sanitized = sanitizeHeadersForOrigin(
                            oldUrl = previousUrl,
                            newUrl = cleanUrl,
                            oldHeaders = previousHeaders,
                            returnedHeaders = rawOutcome.headers,
                        )
                        RefreshOutcome.Success(
                            url = cleanUrl,
                            headers = sanitized,
                            source = rawOutcome.source,
                            link = rawOutcome.link.copy(downloadUrl = cleanUrl, headers = sanitized),
                        )
                    }
                }
                is RefreshOutcome.RateLimited -> {
                    recordRetryAfter(taskId, rawOutcome.retryAfterMs, nowMs)
                    rawOutcome
                }
                else -> rawOutcome
            }
            mine.complete(finalOutcome)
            finalOutcome
        } catch (t: Throwable) {
            mine.completeExceptionally(t)
            throw t
        } finally {
            inFlight.remove(taskId, mine)
        }
    }

    companion object {
        const val MAX_REFRESHES = 2
        private val SENSITIVE_HEADERS = setOf("authorization", "cookie", "proxy-authorization")

        private val PERMANENT_KEYWORDS = listOf(
            "file deleted",
            "deleted",
            "banned",
            "invalid password",
            "wrong password",
            "password error",
            "share expired",
            "permanent_reject",
            "permission denied",
            "no permission",
            "forbidden permanently",
            "文件已删除",
            "分享已失效",
            "提取码错误",
            "密码错误",
            "已被封禁",
            "无权限访问",
            "不存在或已删除",
        )

        fun isPermanentRejection(httpStatus: Int, reason: String): Boolean {
            if (httpStatus == 451) return true
            val low = reason.lowercase(Locale.ROOT)
            if (PERMANENT_KEYWORDS.any { low.contains(it) }) return true
            if (httpStatus == 404 && !low.contains("cdn") && !low.contains("range")) {
                return true
            }
            return false
        }

        fun originOf(url: String): String {
            return runCatching {
                val u = URI(url.trim())
                val scheme = u.scheme?.lowercase(Locale.ROOT) ?: return@runCatching ""
                val host = u.host?.lowercase(Locale.ROOT) ?: return@runCatching ""
                val port = when {
                    u.port > 0 -> u.port
                    scheme == "https" -> 443
                    scheme == "http" -> 80
                    else -> -1
                }
                if (port > 0) "$scheme://$host:$port" else "$scheme://$host"
            }.getOrDefault("")
        }

        /**
         * 跨源换链剥离敏感认证头：
         * - 同源：保留旧头，并由新返回头覆盖同名字段（大小写不敏感）。
         * - 跨源：剥离旧头中的 `Authorization`、`Cookie`、`Proxy-Authorization`，
         *   仅保留插件针对新源显式返回的请求头。
         */
        fun sanitizeHeadersForOrigin(
            oldUrl: String,
            newUrl: String,
            oldHeaders: Map<String, String>,
            returnedHeaders: Map<String, String>,
        ): Map<String, String> {
            val sameOrigin = originOf(oldUrl).isNotEmpty() && originOf(oldUrl) == originOf(newUrl)
            val base = if (sameOrigin) {
                oldHeaders
            } else {
                oldHeaders.filterKeys { it.lowercase(Locale.ROOT) !in SENSITIVE_HEADERS }
            }
            if (returnedHeaders.isEmpty()) return base
            val merged = LinkedHashMap<String, String>()
            val returnedLower = returnedHeaders.keys.map { it.lowercase(Locale.ROOT) }.toSet()
            for ((k, v) in base) {
                if (k.lowercase(Locale.ROOT) !in returnedLower) merged[k] = v
            }
            for ((k, v) in returnedHeaders) {
                merged[k] = v
            }
            return merged
        }

        fun isMethodNotImplementedError(error: Throwable): Boolean {
            val msg = error.message.orEmpty().lowercase(Locale.ROOT)
            if (msg.contains("does not implement 'onrefreshdownloadlink'") ||
                msg.contains("method not implemented") ||
                msg.contains("unsupported operation")
            ) {
                return true
            }
            val codeField = runCatching {
                val m = error.javaClass.getMethod("getCode")
                (m.invoke(error) as? String)?.lowercase(Locale.ROOT)
            }.getOrNull()
            return codeField == "unsupported" && msg.contains("onrefreshdownloadlink")
        }

        /**
         * 执行插件优先刷链：
         * 1. 先调用 `onRefreshDownloadLink`；
         * 2. 若已实现且抛错（永久拒绝/鉴权/网络/缺上下文）-> 直接转为对应 [RefreshOutcome]，**绝不吞错回退**；
         * 3. 仅当明确未实现 `onRefreshDownloadLink` 时，用 `TaskRefreshReference` + 绑定 `accountId` 重建 `getDownloadLink`
         *    （夸克分享模式若缺 `stoken` 或会话过期先调 `resolveShare`；蓝奏绝不传裸过期直链）。
         */
        fun invokePluginRefresh(
            plugin: PluginProviderRefresher,
            task: DownloadTaskEntity,
            ref: TaskRefreshReference?,
            previousHeaders: Map<String, String>,
            httpStatus: Int,
            reason: String,
        ): RefreshOutcome {
            if (!plugin.isEnabled()) {
                return RefreshOutcome.PluginUnavailable("插件 ${plugin.providerId} 已停用，断点已保留")
            }

            val refMap = linkedMapOf<String, Any?>()
            if (ref != null) {
                refMap["platform"] = ref.platform
                refMap["mode"] = ref.mode
                refMap["fileId"] = ref.fileId
                refMap["fileName"] = ref.fileName
                refMap["expectedSize"] = ref.expectedSize
                refMap["shareId"] = ref.shareId
                refMap["password"] = ref.password
                refMap["passCode"] = ref.password
                refMap["parentId"] = ref.parentId
                refMap["savedFileId"] = ref.savedFileId
                refMap["fidToken"] = ref.fidToken
                if (ref.extra.isNotEmpty()) refMap.putAll(ref.extra)
            }

            val payload = linkedMapOf<String, Any?>(
                "url" to task.url,
                "headers" to previousHeaders,
                "fileId" to (ref?.fileId ?: ""),
                "fid" to (ref?.fileId ?: ""),
                "fileName" to (ref?.fileName?.ifBlank { task.fileName } ?: task.fileName),
                "shareId" to (ref?.shareId ?: ""),
                "shareUrl" to (ref?.extra?.get("shareUrl") ?: ""),
                "passCode" to (ref?.password ?: ""),
                "pwd" to (ref?.password ?: ""),
                "shareToken" to (ref?.extra?.get("stoken") ?: ref?.extra?.get("shareToken") ?: ""),
                "stoken" to (ref?.extra?.get("stoken") ?: ref?.extra?.get("shareToken") ?: ""),
                "fidToken" to (ref?.fidToken ?: ""),
                "accountId" to task.sourceAccountId,
                "httpStatus" to httpStatus,
                "reason" to reason,
                "refreshReference" to refMap,
            )

            val expectedSize = ref?.expectedSize?.takeIf { it > 0L } ?: task.totalSize.coerceAtLeast(0L)

            val refreshResult: Map<String, Any?>? = try {
                plugin.invoke("onRefreshDownloadLink", payload)
            } catch (e: MethodNotImplementedException) {
                return legacyReconstructViaGetDownloadLink(plugin, task, ref, expectedSize, httpStatus, reason)
            } catch (e: Throwable) {
                if (isMethodNotImplementedError(e)) {
                    return legacyReconstructViaGetDownloadLink(plugin, task, ref, expectedSize, httpStatus, reason)
                }
                // 已实现回调报错：严禁吞错回退到 getDownloadLink！
                return classifyPluginFailure(e)
            }

            if (refreshResult == null) {
                return RefreshOutcome.Failed("插件 ${plugin.providerId} 未返回有效直链")
            }
            return parsePluginLinkResult(refreshResult, task, ref, expectedSize, "plugin:${plugin.providerId}:onRefreshDownloadLink")
        }

        private fun legacyReconstructViaGetDownloadLink(
            plugin: PluginProviderRefresher,
            task: DownloadTaskEntity,
            ref: TaskRefreshReference?,
            expectedSize: Long,
            httpStatus: Int,
            reason: String,
        ): RefreshOutcome {
            if (ref == null) {
                return RefreshOutcome.MissingContext("旧插件缺少刷新上下文（无 TaskRefreshReference），已保留断点停止")
            }
            val isShare = ref.mode == TaskRefreshReference.MODE_SHARE || ref.shareId.isNotBlank()
            val hasDriveId = ref.fileId.isNotBlank() && ref.mode == TaskRefreshReference.MODE_DRIVE
            if (!isShare && !hasDriveId) {
                return RefreshOutcome.MissingContext("旧插件缺少 shareId/fileId 刷新上下文，已保留断点停止")
            }
            val normalizedId = plugin.providerId.lowercase(Locale.ROOT).removePrefix("provider.")
            if (normalizedId == "lanzou" && ref.shareId.isBlank()) {
                return RefreshOutcome.MissingContext("蓝奏旧插件缺少 shareId，拒绝传入旧直链，已保留断点停止")
            }

            var stoken = ref.extra["stoken"] ?: ref.extra["shareToken"] ?: ""
            var fidToken = ref.fidToken
            // 夸克分享模式若缺少 stoken 或遇到会话过期状态，先调 resolveShare 刷新上下文
            if (normalizedId == "quark" && isShare && ref.shareId.isNotBlank() &&
                (stoken.isBlank() || httpStatus in setOf(401, 403, 410, 412))
            ) {
                val shareArgs = linkedMapOf<String, Any?>(
                    "shareId" to ref.shareId,
                    "shareUrl" to (ref.extra["shareUrl"] ?: "https://pan.quark.cn/s/${ref.shareId}"),
                    "passCode" to ref.password,
                    "pwd" to ref.password,
                    "accountId" to task.sourceAccountId,
                    "fileId" to ref.fileId,
                )
                val resolved = try {
                    plugin.invoke("resolveShare", shareArgs)
                } catch (e: Throwable) {
                    return classifyPluginFailure(e)
                }
                if (resolved != null) {
                    (resolved["stoken"] as? String ?: resolved["shareToken"] as? String)?.takeIf { it.isNotBlank() }?.let {
                        stoken = it
                    }
                    (resolved["fidToken"] as? String)?.takeIf { it.isNotBlank() }?.let {
                        fidToken = it
                    }
                    val files = resolved["files"] as? List<*>
                    val match = files?.filterIsInstance<Map<*, *>>()?.firstOrNull {
                        it["fid"]?.toString() == ref.fileId || it["id"]?.toString() == ref.fileId
                    }
                    (match?.get("fidToken") as? String ?: match?.get("shareFidToken") as? String)
                        ?.takeIf { it.isNotBlank() }?.let { fidToken = it }
                }
                if (stoken.isBlank()) {
                    return RefreshOutcome.MissingContext("夸克分享上下文刷新失败（缺 stoken），已保留断点停止")
                }
            }

            // 注意：严禁把过期旧直链 `task.url` 塞进重建请求，避免蓝奏等旧插件原样回吐！
            val req = linkedMapOf<String, Any?>(
                "fid" to ref.fileId,
                "fileId" to ref.fileId,
                "fileName" to ref.fileName.ifBlank { task.fileName },
                "shareId" to ref.shareId,
                "shareUrl" to (ref.extra["shareUrl"] ?: ""),
                "passCode" to ref.password,
                "pwd" to ref.password,
                "stoken" to stoken,
                "shareToken" to stoken,
                "fidToken" to fidToken,
                "parentId" to ref.parentId,
                "accountId" to task.sourceAccountId,
                "refresh" to true,
                "reason" to reason,
            )
            val res = try {
                plugin.invoke("getDownloadLink", req)
            } catch (e: Throwable) {
                return classifyPluginFailure(e)
            }
            if (res == null) {
                return RefreshOutcome.Failed("旧插件 ${plugin.providerId} 未返回有效直链")
            }
            return parsePluginLinkResult(res, task, ref, expectedSize, "plugin:${plugin.providerId}:getDownloadLink_reconstruct")
        }

        private fun parsePluginLinkResult(
            map: Map<*, *>,
            task: DownloadTaskEntity,
            ref: TaskRefreshReference?,
            expectedSize: Long,
            source: String,
        ): RefreshOutcome {
            val url = (map["downloadUrl"] as? String ?: map["url"] as? String)?.trim().orEmpty()
            if (url.isEmpty()) {
                val errMsg = (map["error"] as? String ?: map["message"] as? String).orEmpty()
                return if (errMsg.isNotBlank()) RefreshOutcome.Failed(errMsg)
                else RefreshOutcome.Failed("插件返回空下载地址")
            }
            val size = (map["size"] as? Number)?.toLong() ?: 0L
            if (expectedSize > 0L && size > 0L && size != expectedSize) {
                return RefreshOutcome.Failed("刷新后文件大小不匹配（预期 $expectedSize，实际 $size），已保留断点")
            }
            val rawHeaders = map["headers"] as? Map<*, *>
            val headers = buildMap {
                rawHeaders?.forEach { (k, v) ->
                    val key = k?.toString()?.trim().orEmpty()
                    val value = v?.toString()?.trim().orEmpty()
                    if (key.isNotEmpty() && value.isNotEmpty()) put(key, value)
                }
            }
            val link = DownloadLink(
                fid = ref?.fileId ?: "",
                filename = (map["fileName"] as? String ?: map["filename"] as? String)?.ifBlank { task.fileName } ?: task.fileName,
                downloadUrl = url,
                size = if (size > 0L) size else expectedSize,
                headers = headers,
            )
            return RefreshOutcome.Success(url = url, headers = headers, source = source, link = link)
        }

        private fun classifyPluginFailure(e: Throwable): RefreshOutcome {
            val msg = e.message.orEmpty()
            val low = msg.lowercase(Locale.ROOT)
            val retryMs = DownloadFailureClassifier.parseRetryAfterMs(msg)
            return when {
                retryMs > 0L || low.contains("rate_limited") || low.contains("429") ->
                    RefreshOutcome.RateLimited(retryMs, msg.ifBlank { "插件上游限流" })
                low.contains("missing_refresh_context") || low.contains("missing_context") ->
                    RefreshOutcome.MissingContext(msg.ifBlank { "缺少刷新上下文" })
                low.contains("auth_required") || low.contains("not logged in") || low.contains("未登录") ->
                    RefreshOutcome.AuthRequired(msg.ifBlank { "绑定账号未登录或已失效" })
                low.contains("permanent_reject") || isPermanentRejection(0, msg) ->
                    RefreshOutcome.PermanentReject(msg.ifBlank { "资源已被永久拒绝或删除" })
                else -> RefreshOutcome.Failed(msg.ifBlank { e.javaClass.simpleName })
            }
        }
    }
}
