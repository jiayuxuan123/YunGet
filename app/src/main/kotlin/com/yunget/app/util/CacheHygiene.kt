package com.yunget.app.util

import java.io.File

/**
 * 启动期低优先级缓存与孤儿临时文件清理器。
 *
 * 硬边界（绝不误删用户数据或进行中的下载）：
 * 1. 仅操作应用私有缓存目录（`cacheDir/updates`、`cacheDir/logs`、`cacheDir/media-processing`）；
 * 2. 绝不触碰 TurboDL 断点数据库、活跃下载分片或用户下载目录里的任何成品文件；
 * 3. 所有异常静默吞掉并返回已回收字节数，避免影响启动稳定性。
 */
object CacheHygiene {

    data class PruneReport(
        val filesDeleted: Int,
        val bytesReclaimed: Long,
    )

    private const val UPDATE_MAX_AGE_MS = 3L * 24L * 60L * 60L * 1000L
    private const val LOG_MAX_AGE_MS = 7L * 24L * 60L * 60L * 1000L
    private const val LOG_KEEP_NEWEST = 10
    private const val MEDIA_ORPHAN_MAX_AGE_MS = 24L * 60L * 60L * 1000L

    fun pruneCacheDir(
        cacheDir: File,
        activeTaskIds: Set<Long> = emptySet(),
        nowMs: Long = System.currentTimeMillis(),
    ): PruneReport {
        var filesDeleted = 0
        var bytesReclaimed = 0L

        // 1. 清理陈旧的安装包与增量补丁残留（>3 天）
        val updatesDir = File(cacheDir, "updates")
        if (updatesDir.isDirectory) {
            updatesDir.listFiles().orEmpty().forEach { f ->
                if (f.isFile && nowMs - f.lastModified() > UPDATE_MAX_AGE_MS) {
                    val len = f.length()
                    if (runCatching { f.delete() }.getOrDefault(false)) {
                        filesDeleted++
                        bytesReclaimed += len
                    }
                }
            }
        }

        // 2. 清理陈旧的导出日志（保留最新 10 份，且只删 >7 天的文件）
        val logsDir = File(cacheDir, "logs")
        if (logsDir.isDirectory) {
            val files = logsDir.listFiles().orEmpty()
                .filter { it.isFile }
                .sortedByDescending { it.lastModified() }
            files.drop(LOG_KEEP_NEWEST).forEach { f ->
                if (nowMs - f.lastModified() > LOG_MAX_AGE_MS) {
                    val len = f.length()
                    if (runCatching { f.delete() }.getOrDefault(false)) {
                        filesDeleted++
                        bytesReclaimed += len
                    }
                }
            }
        }

        // 3. 清理已不在活跃任务中的孤儿媒体合成临时目录（>24 小时）
        val mediaDir = File(cacheDir, "media-processing")
        if (mediaDir.isDirectory) {
            mediaDir.listFiles().orEmpty().forEach { dir ->
                val taskId = dir.name.toLongOrNull()
                if (taskId != null && taskId !in activeTaskIds && nowMs - dir.lastModified() > MEDIA_ORPHAN_MAX_AGE_MS) {
                    val size = dirSize(dir)
                    if (runCatching { dir.deleteRecursively() }.getOrDefault(false)) {
                        filesDeleted++
                        bytesReclaimed += size
                    }
                }
            }
        }

        return PruneReport(filesDeleted = filesDeleted, bytesReclaimed = bytesReclaimed)
    }

    private fun dirSize(file: File): Long {
        if (!file.exists()) return 0L
        if (file.isFile) return file.length()
        return file.listFiles().orEmpty().sumOf { dirSize(it) }
    }
}
