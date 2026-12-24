package com.yunget.app.data.backup

import com.yunget.app.data.db.BookmarkDao
import com.yunget.app.data.db.BookmarkEntity
import com.yunget.app.data.prefs.SettingsRepository
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

internal data class WebDavSyncOptions(
    val includeAccounts: Boolean = true,
    val includeBookmarks: Boolean = true,
    val includeSettings: Boolean = true,
)

/**
 * 安卓端 WebDAV 同步快照导出与恢复（多账号 + 收藏夹与主页快捷方式 + 完整下载/引擎设置），
 * 支持按需勾选导出/恢复范围，并与桌面端保持同一份 JSON 协议。
 */
internal object AndroidWebDavSync {
    suspend fun exportSnapshot(
        backupManager: AuthBackupManager,
        settingsRepo: SettingsRepository,
        bookmarkDao: BookmarkDao,
        options: WebDavSyncOptions = WebDavSyncOptions(),
    ): JSONObject = withContext(Dispatchers.IO) {
        val root = if (options.includeAccounts) {
            JSONObject(backupManager.exportJson())
        } else {
            JSONObject()
                .put("app", "yunget_auth_backup")
                .put("version", 1)
                .put("accounts", JSONArray())
        }
        if (options.includeBookmarks) {
            val bookmarks = runCatching { bookmarkDao.observeAll().first() }.getOrDefault(emptyList())
            if (bookmarks.isNotEmpty()) {
                val arr = JSONArray()
                bookmarks.forEach { b ->
                    arr.put(
                        JSONObject()
                            .put("link", b.link)
                            .put("title", b.title)
                            .put("platform", b.platform)
                            .put("pwd", b.pwd)
                            .put("category", b.category)
                            .put("homePinned", b.homePinned)
                            .put("homeLabel", b.homeLabel)
                            .put("createdAt", b.createTime)
                    )
                }
                root.put("bookmarks", arr)
            }
        }
        if (options.includeSettings) {
            root.put(
                "downloadSettings",
                JSONObject()
                    .put("connectionsPerTask", settingsRepo.downloadThreads)
                    .put("maxConcurrentTasks", settingsRepo.maxConcurrentDownloads)
                    .put("speedLimitBytesPerSec", settingsRepo.downloadSpeedLimit)
                    .put("httpPolicy", settingsRepo.engineHttpVersionPolicy)
                    .put("providerSafeCapEnabled", settingsRepo.providerSafeCapEnabled)
                    .put("providerThreadOverrides", com.yunget.app.data.download.ProviderDownloadPolicy.encodeOverrides(settingsRepo.providerThreadOverrides))
                    .put("autoCategorizeDownloads", settingsRepo.autoCategorizeDownloads)
                    .put("fileConflictPolicy", settingsRepo.fileConflictPolicy)
                    .put("autoResolveOnPaste", settingsRepo.autoResolveOnPaste)
                    .put("notificationShowPercent", settingsRepo.notificationShowPercent)
            )
        }
        root
    }

    suspend fun restoreSnapshot(
        snapshot: JSONObject,
        backupManager: AuthBackupManager,
        settingsRepo: SettingsRepository,
        bookmarkDao: BookmarkDao,
        options: WebDavSyncOptions = WebDavSyncOptions(),
    ): Int = withContext(Dispatchers.IO) {
        val count = if (options.includeAccounts) backupManager.importJson(snapshot.toString()) else 0
        if (options.includeSettings) {
            snapshot.optJSONObject("downloadSettings")?.let { settings ->
                settingsRepo.downloadThreads = settings.optInt("connectionsPerTask", settingsRepo.downloadThreads)
                settingsRepo.maxConcurrentDownloads = settings.optInt("maxConcurrentTasks", settingsRepo.maxConcurrentDownloads)
                if (settings.has("speedLimitBytesPerSec")) {
                    settingsRepo.downloadSpeedLimit = settings.optLong("speedLimitBytesPerSec", settingsRepo.downloadSpeedLimit)
                }
                if (settings.has("httpPolicy")) {
                    settingsRepo.engineHttpVersionPolicy = settings.optInt("httpPolicy", settingsRepo.engineHttpVersionPolicy)
                }
                if (settings.has("providerSafeCapEnabled")) {
                    settingsRepo.providerSafeCapEnabled = settings.optBoolean("providerSafeCapEnabled", settingsRepo.providerSafeCapEnabled)
                }
                if (settings.has("providerThreadOverrides")) {
                    settingsRepo.providerThreadOverrides = com.yunget.app.data.download.ProviderDownloadPolicy.decodeOverrides(
                        settings.optString("providerThreadOverrides")
                    )
                }
                if (settings.has("autoCategorizeDownloads")) {
                    settingsRepo.autoCategorizeDownloads = settings.optBoolean(
                        "autoCategorizeDownloads",
                        settingsRepo.autoCategorizeDownloads
                    )
                }
                if (settings.has("fileConflictPolicy")) {
                    settingsRepo.fileConflictPolicy = settings.optString(
                        "fileConflictPolicy",
                        settingsRepo.fileConflictPolicy
                    )
                }
                if (settings.has("autoResolveOnPaste")) {
                    settingsRepo.autoResolveOnPaste = settings.optBoolean(
                        "autoResolveOnPaste",
                        settingsRepo.autoResolveOnPaste
                    )
                }
                if (settings.has("notificationShowPercent")) {
                    settingsRepo.notificationShowPercent = settings.optBoolean(
                        "notificationShowPercent",
                        settingsRepo.notificationShowPercent
                    )
                }
            }
        }
        if (options.includeBookmarks) {
            snapshot.optJSONArray("bookmarks")?.let { arr ->
                val existingByLink = runCatching { bookmarkDao.observeAll().first() }
                    .getOrDefault(emptyList())
                    .associateBy { it.link.trim() }
                for (i in 0 until arr.length()) {
                    val obj = arr.optJSONObject(i) ?: continue
                    val link = obj.optString("link").trim()
                    if (link.isEmpty()) continue
                    val existing = existingByLink[link]
                    if (existing != null) {
                        // 已有相同链接时，仅补全主页快捷方式状态与色块文字，不重复插入
                        val pinned = obj.optBoolean("homePinned", existing.homePinned)
                        val homeLabel = obj.optString("homeLabel", existing.homeLabel)
                        if (pinned != existing.homePinned) {
                            bookmarkDao.updateHomePinned(existing.id, pinned)
                        }
                        if (homeLabel.isNotBlank() && existing.homeLabel.isBlank()) {
                            bookmarkDao.updateHomeLabel(existing.id, homeLabel)
                        }
                        continue
                    }
                    bookmarkDao.insert(
                        BookmarkEntity(
                            link = link,
                            title = obj.optString("title"),
                            platform = obj.optString("platform"),
                            pwd = obj.optString("pwd"),
                            category = obj.optString("category").ifBlank { "默认" },
                            homePinned = obj.optBoolean("homePinned", false),
                            homeLabel = obj.optString("homeLabel", ""),
                            createTime = obj.optLong("createdAt", System.currentTimeMillis()),
                        )
                    )
                }
            }
        }
        count
    }
}
