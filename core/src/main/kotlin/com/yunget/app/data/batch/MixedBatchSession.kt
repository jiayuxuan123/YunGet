package com.yunget.app.data.batch

import java.net.URI
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

/**
 * 2.9.0 / 3.0 共享核心：混合批量下载状态机（一次确认）。
 *
 * 设计铁律：
 * 1. **单链接零侵入**：[isSingleFastPath] 返回 true 时，调用方走原有短路径，绝不多弹确认层。
 * 2. **混排清洗 + 提取码配对**：清理零宽字符与全角标点，识别提取码并支持「一处补码同步同源项」。
 * 3. **动态插件识别**：支持传入已安装 `CloudProvider` / JS 插件的匹配模式，自动归类插件来源。
 * 4. **强证据去重 + 同名异内容防覆盖**：同一规范化源 URL 去重；不同源同名文件自动重命名保留双份，绝不静默覆盖。
 * 5. **磁盘空间仪表 + 未知大小余量保护**：已知体积累加 + 每个未知大小项预留安全余量，避免下载半途爆盘。
 * 6. **队首阻塞放行**：支持按来源域/宿主分槽并发，单源限流不堵死其他源任务。
 */
object MixedBatchSession {

    enum class SourceKind {
        DIRECT_HTTP,
        CLOUD_SHARE,
        PLUGIN_CUSTOM,
        MAGNET_TORRENT,
        GITHUB_RELEASE,
        INVALID,
    }

    enum class ItemStatus {
        READY,
        NEEDS_CODE,
        NEEDS_ACCOUNT,
        DUPLICATE_SKIPPED,
        INVALID,
    }

    enum class FileCategory(val label: String) {
        VIDEO("视频"),
        AUDIO("音频"),
        ARCHIVE("压缩包"),
        DOCUMENT("文档"),
        INSTALLER("安装包"),
        IMAGE("图片"),
        OTHER("其他"),
    }

    data class PluginPatternRule(
        val pluginId: String,
        val displayName: String,
        val matchPatterns: List<String>,
        val requiresAccount: Boolean = false,
        val hasAccount: Boolean = true,
    )

    data class BatchItem(
        val id: String,
        val rawLine: String,
        val normalizedUrl: String,
        val fileName: String,
        val resolvedSaveName: String,
        val sourceKind: SourceKind,
        val providerId: String,
        val providerLabel: String,
        val extractCode: String = "",
        val sizeBytes: Long = -1L, // -1 = unknown
        val category: FileCategory = FileCategory.OTHER,
        val status: ItemStatus = ItemStatus.READY,
        val selected: Boolean = true,
        val duplicateOfId: String? = null,
        val reason: String = "",
        val shareGroupKey: String = "",
    )

    data class SpaceAssessment(
        val knownTotalBytes: Long,
        val unknownSizeCount: Int,
        val freeBytes: Long,
        val recommendedHeadroomBytes: Long,
        val sufficient: Boolean,
        val warning: String,
    )

    data class BatchPlan(
        val batchId: String,
        val title: String,
        val items: List<BatchItem>,
        val space: SpaceAssessment,
    ) {
        val readyCount: Int get() = items.count { it.selected && it.status == ItemStatus.READY }
        val needsCodeCount: Int get() = items.count { it.status == ItemStatus.NEEDS_CODE }
        val duplicateCount: Int get() = items.count { it.status == ItemStatus.DUPLICATE_SKIPPED }
        val invalidCount: Int get() = items.count { it.status == ItemStatus.INVALID }
    }

    data class BatchItemOutcome(
        val itemId: String,
        val fileName: String,
        val sourceUrl: String,
        val providerLabel: String,
        val succeeded: Boolean,
        val skippedDuplicate: Boolean = false,
        val bytesDownloaded: Long = 0L,
        val errorMessage: String = "",
    )

    data class BatchReport(
        val batchId: String,
        val title: String,
        val totalCount: Int,
        val succeededCount: Int,
        val failedCount: Int,
        val skippedCount: Int,
        val totalBytes: Long,
        val elapsedMillis: Long,
        val outcomes: List<BatchItemOutcome>,
    ) {
        val retryableFailed: List<BatchItemOutcome>
            get() = outcomes.filter { !it.succeeded && !it.skippedDuplicate }
    }

    private val zeroWidthRegex = Regex("[\u200B-\u200D\uFEFF\u2060]")
    private val urlRegex = Regex("""(https?://[^\s<>"'\]）】」]+|magnet:\?[^\s<>"'\]）】」]+)""", RegexOption.IGNORE_CASE)
    private val codeInlineRegex = Regex(
        """(?:提取码|密码|访问码|口令|pwd|code)\s*[:：=]?\s*([A-Za-z0-9]{4,8})""",
        RegexOption.IGNORE_CASE,
    )

    private val cloudDomains = listOf(
        "pan.quark.cn" to ("quark" to "夸克网盘"),
        "drive.uc.cn" to ("uc" to "UC网盘"),
        "pan.baidu.com" to ("baidu" to "百度网盘"),
        "www.alipan.com" to ("aliyun" to "阿里云盘"),
        "www.aliyundrive.com" to ("aliyun" to "阿里云盘"),
        "115.com" to ("pan115" to "115网盘"),
        "115cdn.com" to ("pan115" to "115网盘"),
        "www.123pan.com" to ("pan123" to "123云盘"),
        "www.123684.com" to ("pan123" to "123云盘"),
        "www.123865.com" to ("pan123" to "123云盘"),
        "lanzou" to ("lanzou" to "蓝奏云"),
        "cloud.189.cn" to ("tianyi" to "天翼云盘"),
        "pan.xunlei.com" to ("xunlei" to "迅雷云盘"),
        "mypikpak.com" to ("pikpak" to "PikPak"),
        "yun.139.com" to ("mobile139" to "中国移动云盘"),
        "www.jianguoyun.com" to ("jianguoyun" to "坚果云"),
        "1drv.ms" to ("onedrive" to "OneDrive"),
        "drive.google.com" to ("gdrive" to "Google Drive"),
        "mega.nz" to ("mega" to "MEGA"),
        "terabox" to ("terabox" to "TeraBox"),
    )

    /** 清洗零宽字符与全角标点，便于从聊天记录中准确提取链接与提取码。 */
    fun sanitizeMixedText(raw: String): String {
        val noZw = zeroWidthRegex.replace(raw, "")
        val sb = StringBuilder(noZw.length)
        for (ch in noZw) {
            when (ch) {
                '\u3000' -> sb.append(' ')
                in '\uFF01'..'\uFF5E' -> sb.append((ch.code - 0xFEE0).toChar())
                else -> sb.append(ch)
            }
        }
        return sb.toString()
    }

    /**
     * 判断输入是否属于「单链接短路径」：仅含 1 条有效链接（可有同行提取码）时返回 true，
     * 保持原有单链接极速体验，零多点一步。
     */
    fun isSingleFastPath(rawInput: String): Boolean {
        val cleaned = sanitizeMixedText(rawInput).trim()
        if (cleaned.isEmpty()) return true
        val urls = urlRegex.findAll(cleaned).map { trimTrailingPunct(it.value) }.distinct().toList()
        return urls.size <= 1
    }

    /**
     * 解析混排文本为完整的批量下载计划：
     * 提取多行链接 + 上下文配对提取码 + 识别插件源 + 强证据去重 + 同名异内容防覆盖 + 空间评估。
     */
    fun buildPlan(
        rawInput: String,
        pluginRules: List<PluginPatternRule> = emptyList(),
        freeDiskBytes: Long = Long.MAX_VALUE,
        knownSizesByUrl: Map<String, Long> = emptyMap(),
        knownNamesByUrl: Map<String, String> = emptyMap(),
        title: String = "批量下载",
    ): BatchPlan {
        val cleaned = sanitizeMixedText(rawInput)
        val lines = cleaned.lines().map { it.trim() }.filter { it.isNotEmpty() }

        data class RawExtracted(val rawLine: String, val url: String, var code: String)

        val extracted = ArrayList<RawExtracted>()
        var lastEntry: RawExtracted? = null

        for (line in lines) {
            val matches = urlRegex.findAll(line).map { trimTrailingPunct(it.value) }.toList()
            val lineCode = codeInlineRegex.find(line)?.groupValues?.getOrNull(1).orEmpty()
            if (matches.isEmpty()) {
                // 单独一行的「提取码: xxxx」自动回配给紧邻的上一条分享链接
                if (lineCode.isNotEmpty() && lastEntry != null && lastEntry.code.isEmpty()) {
                    lastEntry.code = lineCode
                }
                continue
            }
            for (u in matches) {
                val queryCode = extractQueryCode(u)
                val entry = RawExtracted(
                    rawLine = line,
                    url = u,
                    code = queryCode.ifEmpty { lineCode },
                )
                extracted.add(entry)
                lastEntry = entry
            }
        }

        val seenUrls = LinkedHashMap<String, String>() // normalizedUrl -> firstItemId
        val usedSaveNames = HashSet<String>()
        val items = ArrayList<BatchItem>(extracted.size)

        for ((idx, ex) in extracted.withIndex()) {
            val id = "item_${idx + 1}"
            val norm = normalizeUrl(ex.url)
            val (kind, providerId, providerLabel, needsAccount) = classifyUrl(norm, pluginRules)

            val rawName = knownNamesByUrl[ex.url]
                ?: knownNamesByUrl[norm]
                ?: inferFileName(norm, kind, idx + 1)
            val cleanName = sanitizeFileName(rawName)
            val category = detectCategory(cleanName)
            val size = knownSizesByUrl[ex.url] ?: knownSizesByUrl[norm] ?: -1L

            val dupOf = seenUrls[norm]
            val isDup = dupOf != null
            if (!isDup && kind != SourceKind.INVALID) {
                seenUrls[norm] = id
            }

            val resolvedName = if (isDup) cleanName else disambiguateFileName(cleanName, usedSaveNames)
            if (!isDup) usedSaveNames.add(resolvedName.lowercase())

            val status = when {
                kind == SourceKind.INVALID -> ItemStatus.INVALID
                isDup -> ItemStatus.DUPLICATE_SKIPPED
                needsAccount -> ItemStatus.NEEDS_ACCOUNT
                else -> ItemStatus.READY
            }
            val reason = when (status) {
                ItemStatus.DUPLICATE_SKIPPED -> "与第 ${dupOf?.removePrefix("item_")} 项来源相同，已自动去重"
                ItemStatus.NEEDS_ACCOUNT -> "需先登录「$providerLabel」账号"
                ItemStatus.INVALID -> "无效或不支持的链接地址"
                else -> ""
            }

            items.add(
                BatchItem(
                    id = id,
                    rawLine = ex.rawLine,
                    normalizedUrl = norm,
                    fileName = cleanName,
                    resolvedSaveName = resolvedName,
                    sourceKind = kind,
                    providerId = providerId,
                    providerLabel = providerLabel,
                    extractCode = ex.code,
                    sizeBytes = size,
                    category = category,
                    status = status,
                    selected = status == ItemStatus.READY,
                    duplicateOfId = dupOf,
                    reason = reason,
                    shareGroupKey = shareGroupKeyFor(norm),
                )
            )
        }

        return BatchPlan(
            batchId = "batch_${UUID.randomUUID().toString().take(8)}",
            title = title,
            items = items,
            space = assessSpace(items, freeDiskBytes),
        )
    }

    /** 一处补码同步：给某条缺提取码项补上提取码后，自动同步到所有同 `shareGroupKey` 的兄弟项。 */
    fun applyExtractCodeToGroup(plan: BatchPlan, shareGroupKey: String, code: String): BatchPlan {
        val trimmed = code.trim()
        if (shareGroupKey.isBlank() || trimmed.isEmpty()) return plan
        val updated = plan.items.map { item ->
            if (item.shareGroupKey == shareGroupKey) {
                val nextStatus = if (item.status == ItemStatus.NEEDS_CODE) ItemStatus.READY else item.status
                item.copy(
                    extractCode = trimmed,
                    status = nextStatus,
                    selected = if (item.status == ItemStatus.NEEDS_CODE) true else item.selected,
                    reason = if (item.status == ItemStatus.NEEDS_CODE) "" else item.reason,
                )
            } else {
                item
            }
        }
        return plan.copy(items = updated)
    }

    fun assessSpace(items: List<BatchItem>, freeDiskBytes: Long): SpaceAssessment {
        val selected = items.filter { it.selected && it.status == ItemStatus.READY }
        var knownTotal = 0L
        var unknownCount = 0
        for (it in selected) {
            if (it.sizeBytes > 0L) knownTotal += it.sizeBytes else unknownCount++
        }
        // 512 MiB base headroom + 100 MiB per unknown-size item
        val headroom = 512L * 1024L * 1024L + unknownCount * 100L * 1024L * 1024L
        val needed = knownTotal + headroom
        val sufficient = freeDiskBytes == Long.MAX_VALUE || freeDiskBytes >= needed
        val warning = when {
            freeDiskBytes != Long.MAX_VALUE && freeDiskBytes < knownTotal ->
                "剩余空间不足：预计至少需要 ${formatBytes(knownTotal)}，当前仅剩 ${formatBytes(freeDiskBytes)}"
            !sufficient ->
                "磁盘余量偏紧（含 $unknownCount 项未知大小文件），建议清理空间或分批下载"
            unknownCount > 0 ->
                "含 $unknownCount 项未知大小文件，已预留安全余量"
            else -> ""
        }
        return SpaceAssessment(
            knownTotalBytes = knownTotal,
            unknownSizeCount = unknownCount,
            freeBytes = freeDiskBytes,
            recommendedHeadroomBytes = headroom,
            sufficient = sufficient,
            warning = warning,
        )
    }

    /** 队首阻塞放行调度器：按来源域轮询挑选可执行项，单源被限流时优先放行其他来源。 */
    fun pickNextUnblocked(
        pending: List<BatchItem>,
        blockedProviders: Set<String>,
    ): BatchItem? {
        val unblocked = pending.firstOrNull {
            it.selected && it.status == ItemStatus.READY && it.providerId !in blockedProviders
        }
        return unblocked ?: pending.firstOrNull { it.selected && it.status == ItemStatus.READY }
    }

    /** 并发目标路径写锁：避免同一批次里两个并发任务同时写向同一个磁盘文件。 */
    class TargetPathLock {
        private val active = ConcurrentHashMap.newKeySet<String>()
        fun tryAcquire(canonicalPath: String): Boolean = active.add(canonicalPath.lowercase())
        fun release(canonicalPath: String) { active.remove(canonicalPath.lowercase()) }
        fun isLocked(canonicalPath: String): Boolean = active.contains(canonicalPath.lowercase())
    }

    private data class Classification(
        val kind: SourceKind,
        val providerId: String,
        val providerLabel: String,
        val needsAccount: Boolean = false,
    )

    private fun classifyUrl(url: String, pluginRules: List<PluginPatternRule>): Classification {
        if (url.startsWith("magnet:", ignoreCase = true)) {
            return Classification(SourceKind.MAGNET_TORRENT, "torrent", "磁力链接")
        }
        val uri = runCatching { URI(url) }.getOrNull()
        val scheme = uri?.scheme?.lowercase().orEmpty()
        val host = uri?.host?.lowercase().orEmpty()
        if ((scheme != "http" && scheme != "https") || host.isEmpty()) {
            return Classification(SourceKind.INVALID, "invalid", "无效链接")
        }
        if (host == "localhost" || host == "127.0.0.1" || host == "::1" || host.startsWith("192.168.") || host.startsWith("10.")) {
            return Classification(SourceKind.INVALID, "invalid", "内网受限地址")
        }
        // 1) Installed JS / CloudProvider plugins take priority
        for (rule in pluginRules) {
            if (rule.matchPatterns.any { globMatch(it, url) }) {
                return Classification(
                    kind = SourceKind.PLUGIN_CUSTOM,
                    providerId = rule.pluginId,
                    providerLabel = rule.displayName,
                    needsAccount = rule.requiresAccount && !rule.hasAccount,
                )
            }
        }
        // 2) GitHub Releases / Raw
        if (host == "github.com" || host == "raw.githubusercontent.com" || host == "objects.githubusercontent.com") {
            return Classification(SourceKind.GITHUB_RELEASE, "github", "GitHub")
        }
        // 3) Known cloud share hosts
        for ((needle, pair) in cloudDomains) {
            if (host == needle || host.endsWith(".$needle") || host.contains(needle)) {
                return Classification(SourceKind.CLOUD_SHARE, pair.first, pair.second)
            }
        }
        return Classification(SourceKind.DIRECT_HTTP, host, "直链")
    }

    private fun normalizeUrl(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.startsWith("magnet:", ignoreCase = true)) return trimmed
        val uri = runCatching { URI(trimmed) }.getOrNull() ?: return trimmed
        val scheme = uri.scheme?.lowercase() ?: return trimmed
        val host = uri.host?.lowercase() ?: return trimmed
        val port = if ((scheme == "http" && uri.port == 80) || (scheme == "https" && uri.port == 443) || uri.port == -1) {
            ""
        } else {
            ":${uri.port}"
        }
        val path = uri.rawPath.orEmpty().ifEmpty { "/" }
        val query = uri.rawQuery?.let { "?$it" }.orEmpty()
        return "$scheme://$host$port$path$query"
    }

    private fun shareGroupKeyFor(url: String): String {
        val uri = runCatching { URI(url) }.getOrNull() ?: return url
        return "${uri.host.orEmpty().lowercase()}${uri.rawPath.orEmpty()}"
    }

    private fun extractQueryCode(url: String): String {
        val q = runCatching { URI(url).rawQuery }.getOrNull().orEmpty()
        if (q.isEmpty()) return ""
        for (pair in q.split('&')) {
            val k = pair.substringBefore('=').lowercase()
            val v = pair.substringAfter('=', "")
            if (k in setOf("pwd", "code", "password", "passcode") && v.length in 4..8) {
                return v
            }
        }
        return ""
    }

    private fun trimTrailingPunct(u: String): String =
        u.trimEnd('.', ',', ';', ')', ']', '}', '>', '\'', '"', '，', '。', '；', '）', '】', '」')

    private fun inferFileName(url: String, kind: SourceKind, index: Int): String {
        if (kind == SourceKind.MAGNET_TORRENT) return "magnet_$index.torrent"
        val path = runCatching { URI(url).path }.getOrNull().orEmpty()
        val seg = path.substringAfterLast('/').trim()
        return if (seg.isNotEmpty() && '.' in seg) seg else "item_$index"
    }

    fun sanitizeFileName(raw: String): String {
        val stripped = raw.replace(Regex("""[\\/:*?"<>|\u0000-\u001F]"""), "_")
            .replace("..", "_")
            .trim('.', ' ')
        return stripped.ifEmpty { "download_item" }.take(120)
    }

    private fun disambiguateFileName(name: String, usedLower: Set<String>): String {
        if (name.lowercase() !in usedLower) return name
        val dot = name.lastIndexOf('.')
        val stem = if (dot > 0) name.substring(0, dot) else name
        val ext = if (dot > 0) name.substring(dot) else ""
        var n = 2
        while (true) {
            val candidate = "$stem ($n)$ext"
            if (candidate.lowercase() !in usedLower) return candidate
            n++
        }
    }

    fun detectCategory(fileName: String): FileCategory {
        val ext = fileName.substringAfterLast('.', "").lowercase()
        return when (ext) {
            "mp4", "mkv", "mov", "avi", "webm", "flv", "ts", "m3u8" -> FileCategory.VIDEO
            "mp3", "flac", "wav", "aac", "m4a", "ogg", "opus" -> FileCategory.AUDIO
            "zip", "rar", "7z", "tar", "gz", "bz2", "xz", "zst" -> FileCategory.ARCHIVE
            "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "epub" -> FileCategory.DOCUMENT
            "apk", "exe", "msi", "dmg", "deb", "rpm", "appimage" -> FileCategory.INSTALLER
            "jpg", "jpeg", "png", "webp", "gif", "avif", "heic", "svg" -> FileCategory.IMAGE
            else -> FileCategory.OTHER
        }
    }

    private fun globMatch(pattern: String, target: String): Boolean {
        val p = pattern.trim()
        if (p.isEmpty()) return false
        val rx = buildString {
            append('^')
            for (ch in p) {
                when (ch) {
                    '*' -> append(".*")
                    '?' -> append('.')
                    '.', '+', '(', ')', '[', ']', '{', '}', '^', '$', '|', '\\' -> {
                        append('\\'); append(ch)
                    }
                    else -> append(ch)
                }
            }
            append('$')
        }
        return runCatching { Regex(rx, RegexOption.IGNORE_CASE).matches(target) }.getOrDefault(false)
    }

    private fun formatBytes(bytes: Long): String {
        val gb = bytes / (1024.0 * 1024.0 * 1024.0)
        if (gb >= 1.0) return String.format("%.2f GB", gb)
        val mb = bytes / (1024.0 * 1024.0)
        return String.format("%.1f MB", mb)
    }
}
