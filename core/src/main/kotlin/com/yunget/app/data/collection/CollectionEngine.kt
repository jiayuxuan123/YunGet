package com.yunget.app.data.collection

import java.io.File
import java.security.MessageDigest
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * 3.0 共享内核：云取清单、授权目录索引、保存前整理预览与撤销、来源变动检测、检查并补齐与定期追更。
 *
 * 与 Windows Go `internal/collection/` 保持 1:1 语义一致。
 */
object CollectionEngine {

    enum class ItemLocalState {
        UNKNOWN,
        SAVED,
        MOVED,
        INACCESSIBLE,
        MISSING,
    }

    enum class OrganizeMode {
        KEEP_ORIGINAL,
        BY_TYPE,
        BY_DATE,
        BY_SOURCE,
    }

    data class OrganizeRule(
        val mode: OrganizeMode = OrganizeMode.KEEP_ORIGINAL,
        val prefix: String = "",
        val suffix: String = "",
        val numberingPrefix: Boolean = false,
    )

    data class WatchSchedulePolicy(
        val enabled: Boolean = false,
        val intervalMinutes: Int = 1440,
        val wifiOnly: Boolean = true,
        val chargingOnly: Boolean = false,
        val minBatteryPercent: Int = 20,
        val allowedStartHour: Int = 0,
        val allowedEndHour: Int = 0,
        val minFreeDiskBytes: Long = 1L * 1024 * 1024 * 1024,
        val lastCheckedAt: Long = 0L,
        val deferredReason: String = "",
    )

    data class CollectionItem(
        val id: String,
        val sourceUrl: String,
        val providerId: String = "",
        val remoteFileId: String = "",
        val remoteVersion: String = "",
        val fileName: String,
        val relativeDir: String = "",
        val expectedSize: Long = -1L,
        val expectedSha256: String = "",
        val localState: ItemLocalState = ItemLocalState.MISSING,
        val localPath: String = "",
        val lastError: String = "",
        val lastVerifiedAt: Long = 0L,
    )

    data class Collection(
        val schemaVersion: Int = 1,
        val id: String,
        val name: String,
        val template: String = "",
        val targetDir: String = "",
        val sourceFeedUrl: String = "",
        val organizeRule: OrganizeRule = OrganizeRule(),
        val watchPolicy: WatchSchedulePolicy = WatchSchedulePolicy(),
        val items: List<CollectionItem> = emptyList(),
        val createdAt: Long = System.currentTimeMillis(),
        val updatedAt: Long = System.currentTimeMillis(),
    )

    data class IndexedFile(
        val file: File,
        val size: Long,
        var sha256: String = "",
    )

    data class LocalIndex(
        val authorizedDirs: List<File>,
        val files: List<IndexedFile>,
        val inaccessibleRoots: Set<String>,
    )

    data class UpstreamSnapshot(
        val complete: Boolean,
        val items: List<CollectionItem>,
    )

    data class UpstreamDiff(
        val added: List<CollectionItem>,
        val updated: List<CollectionItem>,
        val removedIds: List<String>,
        val partialSafe: Boolean,
    )

    data class ConfirmationItem(
        val item: CollectionItem,
        val reason: String,
    )

    data class CheckAndCompletePlan(
        val reconciledCollection: Collection,
        val reusable: List<CollectionItem>,
        val toDownload: List<CollectionItem>,
        val needsConfirmation: List<ConfirmationItem>,
    )

    data class OrganizeMove(
        val itemId: String,
        val from: File,
        val to: File,
        val conflict: String = "",
        val sha256: String = "",
        val irreversible: Boolean = false,
    )

    data class OrganizePreview(
        val moves: List<OrganizeMove>,
        val conflicts: List<String>,
    ) {
        val irreversibleCount: Int get() = moves.count { it.irreversible }
    }

    data class OrganizeUndoJournal(
        val createdAt: Long,
        val completed: List<OrganizeMove>,
    )

    data class OrganizeUndoResult(
        val reverted: List<OrganizeMove>,
        val conflicts: List<String>,
    ) {
        val allOk: Boolean get() = conflicts.isEmpty()
    }

    data class WatchRuntimeEnv(
        val onWifi: Boolean,
        val charging: Boolean,
        val batteryPercent: Int,
        val currentHour: Int,
        val freeDiskBytes: Long,
    )

    /** 4 套内置 3.0 清单模板。 */
    fun builtinTemplates(): List<Collection> = listOf(
        Collection(
            id = "tpl-course",
            name = "课程资料",
            template = "course",
            organizeRule = OrganizeRule(mode = OrganizeMode.KEEP_ORIGINAL, numberingPrefix = true),
            watchPolicy = WatchSchedulePolicy(intervalMinutes = 1440, wifiOnly = true),
        ),
        Collection(
            id = "tpl-oss",
            name = "开源软件更新",
            template = "oss-release",
            organizeRule = OrganizeRule(mode = OrganizeMode.BY_SOURCE),
            watchPolicy = WatchSchedulePolicy(enabled = true, intervalMinutes = 360, wifiOnly = true),
        ),
        Collection(
            id = "tpl-photos",
            name = "照片与素材",
            template = "photos",
            organizeRule = OrganizeRule(mode = OrganizeMode.BY_DATE),
            watchPolicy = WatchSchedulePolicy(intervalMinutes = 1440, wifiOnly = true, chargingOnly = true),
        ),
        Collection(
            id = "tpl-archive",
            name = "项目归档",
            template = "archive",
            organizeRule = OrganizeRule(mode = OrganizeMode.BY_TYPE),
            watchPolicy = WatchSchedulePolicy(intervalMinutes = 1440, wifiOnly = true),
        ),
    )

    /** 幂等合并清单（重复导入三次零重复），导入导出自动剔除敏感查询参数。 */
    fun mergeIdempotent(existing: Collection?, incoming: Collection): Pair<Collection, Int> {
        if (existing == null) return incoming to incoming.items.size
        val merged = existing.items.toMutableList()
        val indexByKey = HashMap<String, Int>(merged.size)
        merged.forEachIndexed { idx, it -> indexByKey[itemStableKey(it)] = idx }
        var added = 0
        for (inc in incoming.items) {
            val k = itemStableKey(inc)
            val pos = indexByKey[k]
            if (pos != null) {
                val cur = merged[pos]
                merged[pos] = cur.copy(
                    expectedSha256 = cur.expectedSha256.ifEmpty { inc.expectedSha256 },
                    expectedSize = if (cur.expectedSize > 0) cur.expectedSize else inc.expectedSize,
                )
            } else {
                indexByKey[k] = merged.size
                merged.add(inc)
                added++
            }
        }
        return existing.copy(items = merged, updatedAt = System.currentTimeMillis()) to added
    }

    fun stripSensitiveForExport(collection: Collection): Collection =
        collection.copy(
            items = collection.items.map {
                it.copy(
                    sourceUrl = stripSensitiveQueryParams(it.sourceUrl),
                    localPath = "",
                    lastError = "",
                )
            }
        )

    fun buildLocalIndex(authorizedDirs: List<File>): LocalIndex {
        val files = ArrayList<IndexedFile>()
        val inaccessible = HashSet<String>()
        for (root in authorizedDirs) {
            if (!root.exists() || !root.isDirectory || !root.canRead()) {
                inaccessible.add(root.absolutePath.lowercase())
                continue
            }
            root.walkTopDown().forEach { f ->
                if (f.isFile) {
                    files.add(IndexedFile(file = f, size = f.length()))
                }
            }
        }
        return LocalIndex(authorizedDirs, files, inaccessible)
    }

    fun diffUpstream(collection: Collection, snapshot: UpstreamSnapshot): UpstreamDiff {
        val existing = collection.items.associateBy { itemStableKey(it) }
        val seenUpstream = HashSet<String>()
        val added = ArrayList<CollectionItem>()
        val updated = ArrayList<CollectionItem>()

        for (up in snapshot.items) {
            val key = itemStableKey(up)
            seenUpstream.add(key)
            val cur = existing[key]
            if (cur == null) {
                added.add(up)
            } else if ((up.remoteVersion.isNotEmpty() && cur.remoteVersion.isNotEmpty() && up.remoteVersion != cur.remoteVersion) ||
                (up.expectedSha256.isNotEmpty() && cur.expectedSha256.isNotEmpty() && !up.expectedSha256.equals(cur.expectedSha256, ignoreCase = true))
            ) {
                updated.add(up)
            }
        }

        val removed = if (snapshot.complete) {
            existing.filterKeys { it !in seenUpstream }.values.map { it.id }
        } else {
            emptyList()
        }
        return UpstreamDiff(added, updated, removed, partialSafe = !snapshot.complete)
    }

    fun planCheckAndComplete(
        collection: Collection,
        localIndex: LocalIndex?,
        upstream: UpstreamSnapshot? = null,
    ): CheckAndCompletePlan {
        val reconciled = if (localIndex != null) reconcileLocalStates(collection, localIndex) else collection
        val diff = upstream?.let { diffUpstream(reconciled, it) }
        val updatedByKey = diff?.updated?.associateBy { itemStableKey(it) }.orEmpty()
        val removedIds = diff?.removedIds?.toSet().orEmpty()

        val reusable = ArrayList<CollectionItem>()
        val toDownload = ArrayList<CollectionItem>()
        val needsConfirm = ArrayList<ConfirmationItem>()

        for (it in reconciled.items) {
            when {
                it.id in removedIds -> needsConfirm.add(ConfirmationItem(it, "源端已移除该文件（本地保留，需确认）"))
                itemStableKey(it) in updatedByKey -> needsConfirm.add(ConfirmationItem(updatedByKey.getValue(itemStableKey(it)), "源端有新版本，确认是否更新"))
                it.localState == ItemLocalState.SAVED || it.localState == ItemLocalState.MOVED -> reusable.add(it)
                it.localState == ItemLocalState.INACCESSIBLE -> needsConfirm.add(ConfirmationItem(it, "所在目录暂不可访问（离线盘或权限撤回）"))
                else -> toDownload.add(it)
            }
        }
        diff?.added?.forEach { toDownload.add(it) }
        return CheckAndCompletePlan(reconciled, reusable, toDownload, needsConfirm)
    }

    fun reconcileLocalStates(collection: Collection, index: LocalIndex): Collection {
        val now = System.currentTimeMillis()
        val byPath = index.files.associateBy { it.file.absolutePath.lowercase() }
        val updatedItems = collection.items.map { it ->
            val expPath = it.localPath.ifEmpty {
                if (collection.targetDir.isNotEmpty()) {
                    File(File(collection.targetDir, it.relativeDir), it.fileName).absolutePath
                } else ""
            }
            if (expPath.isNotEmpty()) {
                val exact = byPath[expPath.lowercase()]
                if (exact != null && verifyIdentity(it, exact)) {
                    return@map it.copy(localState = ItemLocalState.SAVED, localPath = exact.file.absolutePath, lastVerifiedAt = now)
                }
                if (isUnderInaccessible(expPath, index.inaccessibleRoots)) {
                    return@map it.copy(localState = ItemLocalState.INACCESSIBLE, lastVerifiedAt = now)
                }
            }
            val moved = index.files.firstOrNull { cand ->
                val nameOk = cand.file.name.equals(it.fileName, ignoreCase = true)
                val hashCand = it.expectedSha256.isNotEmpty() && it.expectedSize > 0 && cand.size == it.expectedSize
                (nameOk || hashCand) && verifyIdentity(it, cand)
            }
            if (moved != null) {
                return@map it.copy(localState = ItemLocalState.MOVED, localPath = moved.file.absolutePath, lastVerifiedAt = now)
            }
            if (collection.targetDir.isNotEmpty() && collection.targetDir.lowercase() in index.inaccessibleRoots) {
                return@map it.copy(localState = ItemLocalState.INACCESSIBLE, lastVerifiedAt = now)
            }
            it.copy(localState = ItemLocalState.MISSING, lastVerifiedAt = now)
        }
        return collection.copy(items = updatedItems)
    }

    fun planOrganize(targetRoot: File, items: List<CollectionItem>, rule: OrganizeRule): OrganizePreview {
        val moves = ArrayList<OrganizeMove>()
        val conflicts = ArrayList<String>()
        val seenDest = HashMap<String, String>()
        val dateFolder = SimpleDateFormat("yyyy-MM", Locale.US).format(Date())

        for ((idx, it) in items.withIndex()) {
            if (it.localPath.isEmpty()) continue
            val src = File(it.localPath)
            if (!src.isFile) continue
            val subDir = when (rule.mode) {
                OrganizeMode.BY_TYPE -> categoryFolder(it.fileName)
                OrganizeMode.BY_DATE -> dateFolder
                OrganizeMode.BY_SOURCE -> it.providerId.ifBlank { "直链" }
                OrganizeMode.KEEP_ORIGINAL -> it.relativeDir
            }
            val dot = it.fileName.lastIndexOf('.')
            val stem = if (dot > 0) it.fileName.substring(0, dot) else it.fileName
            val ext = if (dot > 0) it.fileName.substring(dot) else ""
            val numbered = if (rule.numberingPrefix) "%02d_%s".format(idx + 1, stem) else stem
            val finalName = "${rule.prefix}$numbered${rule.suffix}$ext"
            val dst = if (subDir.isBlank()) File(targetRoot, finalName) else File(File(targetRoot, subDir), finalName)
            if (src.absolutePath.equals(dst.absolutePath, ignoreCase = true)) continue

            val key = dst.absolutePath.lowercase()
            val conflict = when {
                key in seenDest -> "与 ${seenDest[key]} 目标路径冲突"
                dst.exists() -> "目标路径已存在同名文件"
                else -> ""
            }
            if (conflict.isNotEmpty()) {
                conflicts.add("${src.name} -> ${dst.path}: $conflict")
            } else {
                seenDest[key] = it.id
            }
            val isIrreversible = dst.exists()
            moves.add(OrganizeMove(it.id, src, dst, conflict, irreversible = isIrreversible))
        }
        return OrganizePreview(moves, conflicts)
    }

    fun executeOrganize(preview: OrganizePreview): Result<OrganizeUndoJournal> = runCatching {
        require(preview.conflicts.isEmpty()) { "存在 ${preview.conflicts.size} 处未解决冲突，无法整理" }
        val completed = ArrayList<OrganizeMove>()
        try {
            for (m in preview.moves) {
                val srcHash = if (m.srcExists()) computeFileSha256(m.from) else ""
                m.to.parentFile?.mkdirs()
                require(m.from.renameTo(m.to)) { "移动失败：${m.from.name}" }
                completed.add(m.copy(sha256 = srcHash, irreversible = false))
            }
            OrganizeUndoJournal(System.currentTimeMillis(), completed)
        } catch (t: Throwable) {
            undoOrganize(OrganizeUndoJournal(System.currentTimeMillis(), completed))
            throw t
        }
    }

    private fun OrganizeMove.srcExists(): Boolean = from.isFile

    /**
     * S4 安全撤销：撤销前二次校验目标文件 SHA-256。
     * 若目标已被外部程序修改、删除或标记为不可撤销覆盖项，中止该项撤销并写入 conflicts，绝不误删用户新修改。
     */
    fun undoOrganizeChecked(journal: OrganizeUndoJournal): OrganizeUndoResult {
        val reverted = ArrayList<OrganizeMove>()
        val conflicts = ArrayList<String>()
        for (m in journal.completed.asReversed()) {
            if (m.irreversible) {
                conflicts.add("${m.to.name}: 标记为不可撤销覆盖操作，已跳过")
                continue
            }
            if (!m.to.isFile) {
                conflicts.add("${m.to.name}: 目标文件已不存在，无法撤销")
                continue
            }
            if (m.sha256.isNotBlank()) {
                val currentHash = computeFileSha256(m.to)
                if (!currentHash.equals(m.sha256, ignoreCase = true)) {
                    conflicts.add("${m.to.name}: 文件内容已被外部修改（SHA-256 不一致），已中止撤销")
                    continue
                }
            }
            if (m.from.exists()) {
                conflicts.add("${m.from.name}: 原路径已存在同名文件，已中止撤销")
                continue
            }
            m.from.parentFile?.mkdirs()
            if (m.to.renameTo(m.from)) {
                reverted.add(m)
            } else {
                conflicts.add("${m.to.name}: 移回原路径失败")
            }
        }
        return OrganizeUndoResult(reverted = reverted, conflicts = conflicts)
    }

    fun undoOrganize(journal: OrganizeUndoJournal): Boolean = undoOrganizeChecked(journal).allOk

    private fun computeFileSha256(file: File): String {
        val md = MessageDigest.getInstance("SHA-256")
        file.inputStream().use { input ->
            val buf = ByteArray(16384)
            while (true) {
                val n = input.read(buf)
                if (n <= 0) break
                md.update(buf, 0, n)
            }
        }
        return md.digest().joinToString("") { "%02x".format(it) }
    }

    fun shouldRunWatchNow(policy: WatchSchedulePolicy, env: WatchRuntimeEnv): Pair<Boolean, String> {
        if (!policy.enabled) return false to "未开启定期追更"
        if (policy.wifiOnly && !env.onWifi) return false to "等待 Wi-Fi 网络"
        if (policy.chargingOnly && !env.charging) return false to "等待充电状态"
        if (policy.minBatteryPercent > 0 && env.batteryPercent < policy.minBatteryPercent) return false to "电量低于阈值"
        if (policy.minFreeDiskBytes > 0 && env.freeDiskBytes in 0 until policy.minFreeDiskBytes) return false to "剩余空间低于预算"
        if (policy.allowedStartHour != policy.allowedEndHour) {
            val inWin = if (policy.allowedStartHour < policy.allowedEndHour) {
                env.currentHour in policy.allowedStartHour until policy.allowedEndHour
            } else {
                env.currentHour >= policy.allowedStartHour || env.currentHour < policy.allowedEndHour
            }
            if (!inWin) return false to "当前不在追更时段内"
        }
        return true to ""
    }

    fun itemStableKey(it: CollectionItem): String =
        if (it.remoteFileId.isNotEmpty()) "${it.providerId}|${it.remoteFileId}".lowercase()
        else "${stripSensitiveQueryParams(it.sourceUrl)}|${it.fileName}".lowercase()

    fun stripSensitiveQueryParams(raw: String): String {
        val q = raw.indexOf('?')
        if (q < 0) return raw
        val base = raw.substring(0, q)
        val kept = raw.substring(q + 1).split('&').filter { part ->
            val k = part.substringBefore('=').lowercase()
            k !in setOf("pwd", "code", "token", "access_token", "auth", "sign", "sig", "expires", "password")
        }
        return if (kept.isEmpty()) base else "$base?${kept.joinToString("&")}"
    }

    private fun verifyIdentity(it: CollectionItem, f: IndexedFile): Boolean {
        if (it.expectedSize > 0 && f.size != it.expectedSize) return false
        if (it.expectedSha256.isNotEmpty()) {
            val actual = ensureSha256(f)
            return actual.equals(it.expectedSha256.trim(), ignoreCase = true)
        }
        return it.expectedSize > 0 && it.fileName.equals(f.file.name, ignoreCase = true)
    }

    private fun ensureSha256(f: IndexedFile): String {
        if (f.sha256.isNotEmpty()) return f.sha256
        val md = MessageDigest.getInstance("SHA-256")
        f.file.inputStream().use { input ->
            val buf = ByteArray(16384)
            while (true) {
                val n = input.read(buf)
                if (n <= 0) break
                md.update(buf, 0, n)
            }
        }
        f.sha256 = md.digest().joinToString("") { "%02x".format(it) }
        return f.sha256
    }

    private fun isUnderInaccessible(path: String, roots: Set<String>): Boolean {
        val low = path.lowercase()
        return roots.any { r -> low == r || low.startsWith("$r${File.separator}") }
    }

    private fun categoryFolder(fileName: String): String = when (fileName.substringAfterLast('.', "").lowercase()) {
        "mp4", "mkv", "mov", "avi", "webm", "flv" -> "视频"
        "mp3", "flac", "wav", "aac", "m4a", "ogg" -> "音频"
        "zip", "rar", "7z", "tar", "gz", "xz", "zst" -> "压缩包"
        "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "epub" -> "文档"
        "apk", "exe", "msi", "dmg", "deb", "rpm" -> "安装包"
        "jpg", "jpeg", "png", "webp", "gif", "heic" -> "图片"
        else -> "其他"
    }
}
