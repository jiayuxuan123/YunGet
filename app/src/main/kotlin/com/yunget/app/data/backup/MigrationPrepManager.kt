package com.yunget.app.data.backup

import android.content.Context
import android.net.Uri
import android.os.StatFs
import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.prefs.SettingsRepository
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.security.MessageDigest
import java.util.Calendar
import java.util.Locale

/**
 * 2.8.15 大版本迁移准备与更新控制核心引擎（覆盖 YG-2.8.15-001 ~ 020）：
 * - 版本化快照（schemaVersion=2）+ 字段白名单（严禁包含 Cookie/Token/SFTP 密码/签名参数）
 * - 升级自检、历史核对、目录权限检测、旧任务稳定编号与来源拆分
 * - 低空间中止、未完成迁移标记识别、异常回退、按 migrationId 幂等跳过不重建
 * - 低打扰更新检查判定（频率 / 时段 / 跳过版本）
 */
object MigrationPrepManager {
    const val SCHEMA_VERSION = 2
    const val DEFAULT_MIN_FREE_BYTES = 16L * 1024L * 1024L

    data class TaskAuditItem(
        val roomId: Long,
        val stableId: String,
        val displayName: String,
        val sourcePlatform: String,
        val localPath: String,
        val status: Int,
        val fileExists: Boolean,
        val needsReassociate: Boolean,
    )

    data class SelfCheckReport(
        val appVersion: String,
        val totalTasks: Int,
        val activeTasks: Int,
        val pausedTasks: Int,
        val completedTasks: Int,
        val missingFileTasks: List<TaskAuditItem>,
        val downloadDirHealthy: Boolean,
        val downloadDirSummary: String,
        val availableBytes: Long,
        val lowSpace: Boolean,
        val interruptedMigrationId: String?,
        val lastBatchSummary: String,
        val taskRecords: List<TaskAuditItem>,
    )

    data class SnapshotExportResult(
        val ok: Boolean,
        val file: File? = null,
        val snapshotId: String = "",
        val checksum: String = "",
        val taskCount: Int = 0,
        val skippedDuplicate: Boolean = false,
        val errorMessage: String? = null,
    )

    data class SnapshotRestoreResult(
        val ok: Boolean,
        val restoredSettingCount: Int = 0,
        val rolledBack: Boolean = false,
        val errorMessage: String? = null,
    )

    /** 稳定旧任务编号转换（YG-2.8.15-011）与来源/路径字段拆分（YG-2.8.15-012 / 013）。 */
    fun toAuditItem(
        task: DownloadTaskEntity,
        fileExistsResolver: (String) -> Boolean,
    ): TaskAuditItem {
        val stableId = "legacy-room-${task.id}"
        val sourcePlatform = task.platform.trim().ifBlank { inferPlatformFromUrl(task.url) }
        val normalizedPath = normalizeCompatPath(task.savePath)
        val exists = normalizedPath.isNotBlank() && fileExistsResolver(normalizedPath)
        val missing = task.status == DownloadTaskEntity.STATUS_COMPLETED &&
            normalizedPath.isNotBlank() && !exists
        return TaskAuditItem(
            roomId = task.id,
            stableId = stableId,
            displayName = task.fileName.ifBlank { "未命名文件" },
            sourcePlatform = sourcePlatform,
            localPath = normalizedPath,
            status = task.status,
            fileExists = exists,
            needsReassociate = missing,
        )
    }

    /** 路径兼容映射（YG-2.8.15-013）：规范化 file:// 前缀与重复分隔符，保留 content:// URI。 */
    fun normalizeCompatPath(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return ""
        if (trimmed.startsWith("content://", ignoreCase = true)) return trimmed
        val withoutScheme = if (trimmed.startsWith("file://", ignoreCase = true)) {
            runCatching { Uri.parse(trimmed).path }.getOrNull().orEmpty().ifBlank { trimmed.removePrefix("file://") }
        } else {
            trimmed
        }
        return withoutScheme.replace("\\", "/").replace(Regex("/{2,}"), "/")
    }

    /** 剥离可能带鉴权签名的 query 参数，确保快照零凭证泄漏（YG-2.8.15-020）。 */
    fun sanitizeUrlForSnapshot(rawUrl: String): String {
        val trimmed = rawUrl.trim()
        if (trimmed.isEmpty()) return ""
        val qIdx = trimmed.indexOf('?')
        val base = if (qIdx >= 0) trimmed.substring(0, qIdx) else trimmed
        val hashIdx = base.indexOf('#')
        return if (hashIdx >= 0) base.substring(0, hashIdx) else base
    }

    private fun inferPlatformFromUrl(url: String): String {
        val lower = url.lowercase(Locale.ROOT)
        return when {
            "quark.cn" in lower -> "quark"
            "uc.cn" in lower || "ucweb.com" in lower -> "uc"
            "xunlei.com" in lower || "sandai.net" in lower -> "xunlei"
            "baidu.com" in lower || "baidupcs.com" in lower -> "baidu"
            "115.com" in lower || "115cdn.com" in lower -> "pan115"
            "123pan" in lower -> "pan123"
            "139.com" in lower -> "c139"
            "github.com" in lower || "githubusercontent.com" in lower -> "github"
            else -> "direct"
        }
    }

    fun checkLocalFileExists(context: Context, path: String): Boolean {
        if (path.isBlank()) return false
        return if (path.startsWith("content://", ignoreCase = true)) {
            runCatching {
                context.contentResolver.openAssetFileDescriptor(Uri.parse(path), "r")?.use { true } ?: false
            }.getOrDefault(false)
        } else {
            runCatching { File(path).exists() }.getOrDefault(false)
        }
    }

    fun checkDownloadDirHealth(context: Context, dirUri: String?): Pair<Boolean, String> {
        if (dirUri.isNullOrBlank()) return true to "系统默认 Download 目录（正常）"
        val parsed = runCatching { Uri.parse(dirUri) }.getOrNull()
            ?: return false to "自定义目录 URI 无效，建议点击修复重新选择"
        val hasPerm = runCatching {
            context.contentResolver.persistedUriPermissions.any {
                it.uri == parsed && it.isWritePermission
            }
        }.getOrDefault(false)
        return if (hasPerm) {
            true to "已授权自定义目录（读写权限正常）"
        } else {
            false to "自定义目录写入权限已失效，请重新授权或恢复默认目录"
        }
    }

    fun availableSpaceBytes(dir: File): Long = runCatching {
        val target = if (dir.exists()) dir else (dir.parentFile ?: dir)
        StatFs(target.absolutePath).availableBytes
    }.getOrDefault(Long.MAX_VALUE)

    /** 升级自检 + 历史记录核对 + 目录检查（YG-2.8.15-001 / 002 / 003 / 017）。 */
    fun runUpgradeSelfCheck(
        context: Context,
        appVersion: String,
        tasks: List<DownloadTaskEntity>,
        settingsRepo: SettingsRepository,
    ): SelfCheckReport {
        val audits = tasks.map { task ->
            toAuditItem(task) { path -> checkLocalFileExists(context, path) }
        }
        val (dirOk, dirMsg) = checkDownloadDirHealth(context, settingsRepo.downloadDirUri)
        val avail = availableSpaceBytes(context.filesDir)
        val interrupted = settingsRepo.pendingMigrationId.takeIf { it.isNotBlank() }
        return SelfCheckReport(
            appVersion = appVersion,
            totalTasks = audits.size,
            activeTasks = audits.count {
                it.status == DownloadTaskEntity.STATUS_DOWNLOADING || it.status == DownloadTaskEntity.STATUS_PENDING
            },
            pausedTasks = audits.count { it.status == DownloadTaskEntity.STATUS_PAUSED },
            completedTasks = audits.count { it.status == DownloadTaskEntity.STATUS_COMPLETED },
            missingFileTasks = audits.filter { it.needsReassociate },
            downloadDirHealthy = dirOk,
            downloadDirSummary = dirMsg,
            availableBytes = avail,
            lowSpace = avail < DEFAULT_MIN_FREE_BYTES,
            interruptedMigrationId = interrupted,
            lastBatchSummary = settingsRepo.lastMigrationBatchJson.takeIf { it.isNotBlank() }
                ?.let { summarizeBatch(it) } ?: "尚未执行迁移快照",
            taskRecords = audits,
        )
    }

    private fun summarizeBatch(raw: String): String = runCatching {
        val obj = JSONObject(raw)
        val id = obj.optString("migrationId", "-")
        val count = obj.optInt("taskCount", 0)
        val status = obj.optString("status", "committed")
        "批次 $id · 核对 $count 条任务（$status）"
    }.getOrDefault("已记录上次迁移批次")

    /** 构建纯数据版本化快照 JSON（YG-2.8.15-015 / 020：字段白名单，绝不含任何凭证）。 */
    fun buildSnapshotJson(
        appVersion: String,
        snapshotId: String,
        createdAtMs: Long,
        safeSettings: Map<String, Any?>,
        tasks: List<TaskAuditItem>,
    ): Pair<String, String> {
        val settingsObj = JSONObject()
        safeSettings.toSortedMap().forEach { (k, v) ->
            if (!isSensitiveKey(k) && v != null) settingsObj.put(k, v)
        }
        val tasksArr = JSONArray()
        tasks.forEach { t ->
            tasksArr.put(
                JSONObject()
                    .put("stableId", t.stableId)
                    .put("displayName", t.displayName)
                    .put("sourcePlatform", t.sourcePlatform)
                    .put("localPath", t.localPath)
                    .put("status", t.status)
                    .put("fileExists", t.fileExists)
            )
        }
        val payload = JSONObject()
            .put("settings", settingsObj)
            .put("tasks", tasksArr)
            .put("credentialsExcluded", true)
        val checksum = sha256Hex(payload.toString())
        val root = JSONObject()
            .put("schemaVersion", SCHEMA_VERSION)
            .put("app", "yunget_local_snapshot")
            .put("appVersion", appVersion)
            .put("snapshotId", snapshotId)
            .put("createdAtMs", createdAtMs)
            .put("checksum", checksum)
            .put("payload", payload)
        return root.toString(2) to checksum
    }

    /** 导出本地快照（含低空间中止、pending 标记、异常回退、幂等不重建：YG-2.8.15-006/014/016/017/018/019/020）。 */
    fun exportLocalSnapshot(
        context: Context,
        appVersion: String,
        tasks: List<DownloadTaskEntity>,
        settingsRepo: SettingsRepository,
        migrationId: String,
        outputDir: File = File(context.filesDir, "snapshots"),
        minFreeBytes: Long = DEFAULT_MIN_FREE_BYTES,
        availableBytesOverride: Long? = null,
    ): SnapshotExportResult {
        // 幂等保护：同一 migrationId 已完成则直接跳过，不重复重建（YG-2.8.15-019）
        if (migrationId in settingsRepo.completedMigrationIds) {
            val existing = File(outputDir, "yunget-snapshot-$migrationId.json")
            if (existing.exists()) {
                return SnapshotExportResult(
                    ok = true,
                    file = existing,
                    snapshotId = migrationId,
                    taskCount = tasks.size,
                    skippedDuplicate = true,
                )
            }
        }
        val freeBytes = availableBytesOverride ?: availableSpaceBytes(outputDir)
        if (freeBytes < minFreeBytes) {
            return SnapshotExportResult(
                ok = false,
                errorMessage = "可用存储空间不足（剩余 ${freeBytes / (1024 * 1024)} MB），已中止迁移快照以保护原数据",
            )
        }
        // 写入 pending 标记以便进程中断后可识别（YG-2.8.15-017）
        settingsRepo.pendingMigrationId = migrationId
        val tmpFile = File(outputDir, "yunget-snapshot-$migrationId.tmp")
        val targetFile = File(outputDir, "yunget-snapshot-$migrationId.json")
        return try {
            outputDir.mkdirs()
            val audits = tasks.map { task ->
                toAuditItem(task) { path -> checkLocalFileExists(context, path) }
            }
            val now = System.currentTimeMillis()
            val (json, checksum) = buildSnapshotJson(
                appVersion = appVersion,
                snapshotId = migrationId,
                createdAtMs = now,
                safeSettings = settingsRepo.exportSafeSettingsMap(),
                tasks = audits,
            )
            tmpFile.writeText(json, Charsets.UTF_8)
            if (targetFile.exists()) targetFile.delete()
            check(tmpFile.renameTo(targetFile)) { "原子替换快照文件失败" }
            val batchRecord = JSONObject()
                .put("migrationId", migrationId)
                .put("schemaVersion", SCHEMA_VERSION)
                .put("appVersion", appVersion)
                .put("taskCount", audits.size)
                .put("checksum", checksum)
                .put("committedAtMs", now)
                .put("status", "committed")
                .toString()
            settingsRepo.lastMigrationBatchJson = batchRecord
            settingsRepo.completedMigrationIds = settingsRepo.completedMigrationIds + migrationId
            settingsRepo.pendingMigrationId = ""
            SnapshotExportResult(
                ok = true,
                file = targetFile,
                snapshotId = migrationId,
                checksum = checksum,
                taskCount = audits.size,
            )
        } catch (e: Throwable) {
            // 异常回退：清理临时文件并清除脏状态（YG-2.8.15-018）
            runCatching { if (tmpFile.exists()) tmpFile.delete() }
            SnapshotExportResult(
                ok = false,
                errorMessage = "快照生成失败并已回退：${e.message ?: e::class.simpleName}",
            )
        }
    }

    /** 校验并恢复快照设置，失败时自动回滚到恢复前的原设置（YG-2.8.15-008 / 018）。 */
    fun restoreSettingsFromSnapshot(
        rawJson: String,
        settingsRepo: SettingsRepository,
    ): SnapshotRestoreResult {
        val previousBackup = settingsRepo.exportSafeSettingsMap()
        return try {
            val root = JSONObject(rawJson)
            require(root.optString("app") == "yunget_local_snapshot") { "无法识别的云取快照格式" }
            val schema = root.optInt("schemaVersion", 0)
            require(schema in 1..SCHEMA_VERSION) { "不支持的快照版本（v$schema）" }
            val payload = root.getJSONObject("payload")
            val expectedChecksum = root.optString("checksum", "")
            if (expectedChecksum.isNotBlank()) {
                val actual = sha256Hex(payload.toString())
                require(actual.equals(expectedChecksum, ignoreCase = true)) { "快照校验和不匹配，文件可能已损坏" }
            }
            val settingsObj = payload.optJSONObject("settings") ?: JSONObject()
            val map = linkedMapOf<String, Any?>()
            val keys = settingsObj.keys()
            while (keys.hasNext()) {
                val key = keys.next()
                if (!isSensitiveKey(key)) map[key] = settingsObj.get(key)
            }
            val count = settingsRepo.importSafeSettingsMap(map)
            SnapshotRestoreResult(ok = true, restoredSettingCount = count)
        } catch (e: Throwable) {
            runCatching { settingsRepo.importSafeSettingsMap(previousBackup) }
            SnapshotRestoreResult(
                ok = false,
                rolledBack = true,
                errorMessage = e.message ?: "恢复失败，已自动回退到原设置",
            )
        }
    }

    /** 低打扰更新检查门控（YG-2.8.15-004 / 009 / 010）。 */
    fun shouldAutoCheckUpdate(
        frequency: String,
        remindWindow: String,
        lastCheckAtMs: Long,
        nowMs: Long = System.currentTimeMillis(),
        hourOfDay: Int = Calendar.getInstance().apply { timeInMillis = nowMs }.get(Calendar.HOUR_OF_DAY),
    ): Boolean {
        val freq = frequency.trim().lowercase(Locale.ROOT)
        if (freq == "manual") return false
        val inWindow = when (remindWindow.trim().lowercase(Locale.ROOT)) {
            "daytime" -> hourOfDay in 9..20
            "evening" -> hourOfDay in 19..23
            else -> true
        }
        if (!inWindow) return false
        val intervalMs = when (freq) {
            "startup" -> 0L
            "weekly" -> 7L * 24L * 3600L * 1000L
            else -> 24L * 3600L * 1000L // daily
        }
        return lastCheckAtMs <= 0L || (nowMs - lastCheckAtMs) >= intervalMs
    }

    fun isVersionSkipped(tagName: String, skippedVersion: String): Boolean {
        val normTag = tagName.trim().removePrefix("v").removePrefix("V")
        val normSkip = skippedVersion.trim().removePrefix("v").removePrefix("V")
        return normSkip.isNotEmpty() && normTag.equals(normSkip, ignoreCase = true)
    }

    fun isSensitiveKey(key: String): Boolean {
        val k = key.lowercase(Locale.ROOT)
        return "cookie" in k || "token" in k || "password" in k || "secret" in k ||
            "auth" in k || "private_key" in k || "credential" in k
    }

    private fun sha256Hex(text: String): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(text.toByteArray(Charsets.UTF_8))
        return digest.joinToString("") { "%02x".format(it) }
    }
}
