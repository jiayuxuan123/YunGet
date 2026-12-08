package com.yunget.app.data.db

import androidx.room.Dao
import androidx.room.Insert
import androidx.room.Query
import androidx.room.Transaction
import kotlinx.coroutines.flow.Flow

@Dao
interface DownloadTaskDao {

    // 大列表会跨多个 CursorWindow，换窗期间也要读取同一份数据库快照。
    @Transaction
    @Query("SELECT * FROM download_task ORDER BY createTime DESC")
    fun observeAll(): Flow<List<DownloadTaskEntity>>

    /** 一次性取全部任务（诊断等非响应式场景用，避免为拿一次快照而收集 Flow）。 */
    @Transaction
    @Query("SELECT * FROM download_task ORDER BY createTime DESC")
    suspend fun getAllOnce(): List<DownloadTaskEntity>

    /** 分页读取任务，避免千条以上任务一次性塞满 Android 2 MiB CursorWindow 导致崩溃。 */
    @Query("SELECT * FROM download_task ORDER BY createTime DESC LIMIT :limit OFFSET :offset")
    suspend fun getPage(limit: Int, offset: Int): List<DownloadTaskEntity>

    @Transaction
    suspend fun getAllSafe(pageSize: Int = 100): List<DownloadTaskEntity> {
        val result = ArrayList<DownloadTaskEntity>()
        var offset = 0
        while (true) {
            val page = getPage(pageSize, offset)
            if (page.isEmpty()) break
            result.addAll(page)
            if (page.size < pageSize) break
            offset += page.size
        }
        return result
    }

    @Insert
    suspend fun insert(task: DownloadTaskEntity): Long

    @Query("SELECT * FROM download_task WHERE id = :id")
    suspend fun get(id: Long): DownloadTaskEntity?

    /**
     * 进度落库。
     *
     * `totalSize` 用 CASE 兜底：进度事件偶尔会带 `totalBytes = 0`（该字段尚未填入），
     * 旧写法会直接把**已经知道的总大小覆盖成 0**，界面进度文案随之退化成空串
     * （`progressText` 里 `totalSize <= 0` 直接 return ""），表现为进度条有、文字没了。
     */
    @Query(
        "UPDATE download_task SET status = :status, downloadedSize = :downloadedSize, " +
            "totalSize = CASE WHEN :totalSize > 0 THEN :totalSize ELSE totalSize END WHERE id = :id"
    )
    suspend fun updateProgress(id: Long, status: Int, downloadedSize: Long, totalSize: Long)

    @Query("UPDATE download_task SET chunkCount = :chunkCount, plannedTotalSize = :totalSize WHERE id = :id")
    suspend fun updatePlan(id: Long, chunkCount: Int, totalSize: Long)

    @Query("UPDATE download_task SET status = 2 WHERE status = 1 OR status = 0")
    suspend fun markInterruptedAsPaused()

    @Query("UPDATE download_task SET status = :status WHERE id = :id")
    suspend fun updateStatus(id: Long, status: Int)

    @Query("UPDATE download_task SET url = :url, requestHeadersJson = :headersJson WHERE id = :id AND attemptGeneration = :generation AND status = 1")
    suspend fun replaceSource(id: Long, generation: Long, url: String, headersJson: String): Int

    @Query("UPDATE download_task SET status = 3, savePath = :savePath, downloadedSize = :size, totalSize = :total, pipelineStage = 'SAVED', completedCachePath = '', completedCacheSize = 0, requestHeadersJson = '{}' WHERE id = :id AND attemptGeneration = :generation AND status = 1")
    suspend fun completeGeneration(id: Long, generation: Long, savePath: String, size: Long, total: Long): Int

    @Query("UPDATE download_task SET status = 4, errorMsg = substr(:errorMsg, 1, 512), pipelineStage = COALESCE(:stage, pipelineStage) WHERE id = :id AND attemptGeneration = :generation AND status = 1")
    suspend fun failGeneration(id: Long, generation: Long, errorMsg: String, stage: String? = null): Int

    @Query("UPDATE download_task SET pipelineStage = :stage, completedCachePath = :path, completedCacheSize = :size WHERE id = :id AND attemptGeneration = :generation AND status = 1")
    suspend fun updatePipelineGeneration(id: Long, generation: Long, stage: String, path: String, size: Long): Int

    @Query("UPDATE download_task SET status = 2, attemptGeneration = attemptGeneration + 1 WHERE id = :id AND status IN (0,1)")
    suspend fun pauseActiveTask(id: Long): Int

    /** 原子暂停并推进代次（不限于 status IN (0,1)，避免竞态下漏递增 attemptGeneration）。 */
    @Query("UPDATE download_task SET status = 2, attemptGeneration = attemptGeneration + 1 WHERE id = :id AND status != 3")
    suspend fun pauseTaskAndAdvance(id: Long): Int

    /** 原子暂停并写回最新字节数与总大小，同时推进代次。 */
    @Query(
        "UPDATE download_task SET status = 2, attemptGeneration = attemptGeneration + 1, " +
            "downloadedSize = :downloadedSize, " +
            "totalSize = CASE WHEN :totalSize > 0 THEN :totalSize ELSE totalSize END " +
            "WHERE id = :id AND status != 3"
    )
    suspend fun pauseWithProgressAndAdvance(id: Long, downloadedSize: Long, totalSize: Long): Int

    @Query("UPDATE download_task SET downloadedSize = :bytes, totalSize = CASE WHEN :total > 0 THEN :total ELSE totalSize END WHERE id = :id AND attemptGeneration = :generation AND status = 1 AND pipelineStage = 'NETWORK'")
    suspend fun updateProgressGeneration(id: Long, generation: Long, bytes: Long, total: Long): Int

    @Query("UPDATE download_task SET downloadedSize = :size, totalSize = :total, pipelineStage = 'PROCESSING', completedCachePath = :path, completedCacheSize = :size WHERE id = :id AND attemptGeneration = :generation AND status = 1")
    suspend fun markDownloadedGeneration(id: Long, generation: Long, path: String, size: Long, total: Long): Int

    @Query("UPDATE download_task SET errorMsg = substr(:errorMsg, 1, 512) WHERE id = :id")
    suspend fun updateError(id: Long, errorMsg: String)

    /**
     * 标记完成，并**以实际落盘字节数为准**修正进度。
     *
     * 【为什么不能只写 status/savePath】`downloadedSize` 是由进度事件**节流**写入的
     * （`TurboDownloadManager` 里每 800ms 或每增长 1MB 才写一次），
     * 最后一段时间内的增量完全可能没写进库。于是任务明明已经完成，
     * 界面却显示「已完成 · 18.0/18.1 MB · 99%」——**完成状态与百分比自相矛盾**。
     *
     * 完成时刻的唯一真相是**实际文件的字节数**（引擎在完成前已做过长度校验），
     * 因此这里必须把它一并写回；只靠进度事件的累计值永远可能差最后一截。
     */
    @Query(
        "UPDATE download_task SET status = :status, savePath = :savePath, " +
            "downloadedSize = :downloadedSize, totalSize = :totalSize, requestHeadersJson = '{}' WHERE id = :id"
    )
    suspend fun complete(id: Long, status: Int, savePath: String, downloadedSize: Long, totalSize: Long)

    /** 持久化请求头（Cookie/Referer/UA），供进程重启后恢复下载。 */
    @Query("UPDATE download_task SET requestHeadersJson = :headersJson WHERE id = :id")
    suspend fun updateHeaders(id: Long, headersJson: String)

    /** 持久化完成/删除后需清理的云端临时目录 ID（如夸克转存目录）。 */
    @Query("UPDATE download_task SET cleanupId = :cleanupId WHERE id = :id")
    suspend fun updateCleanupId(id: Long, cleanupId: String)

    /** 更新任务来源账号与可安全持久化的刷新/传输策略。 */
    @Query(
        "UPDATE download_task SET sourceAccountId = :sourceAccountId, " +
            "refreshReferenceJson = :refreshReferenceJson, " +
            "transferPolicyJson = :transferPolicyJson WHERE id = :id"
    )
    suspend fun updateTransferContext(
        id: Long,
        sourceAccountId: String,
        refreshReferenceJson: String,
        transferPolicyJson: String,
    )

    /** 更新流水线阶段及完成缓存信息。 */
    @Query(
        "UPDATE download_task SET pipelineStage = :pipelineStage, " +
            "completedCachePath = :completedCachePath, " +
            "completedCacheSize = :completedCacheSize WHERE id = :id"
    )
    suspend fun updatePipelineStage(
        id: Long,
        pipelineStage: String,
        completedCachePath: String,
        completedCacheSize: Long,
    )

    /** 推进尝试代次；旧代次的异步回调不应再覆盖当前任务状态。 */
    @Query("UPDATE download_task SET attemptGeneration = attemptGeneration + 1 WHERE id = :id")
    suspend fun advanceGeneration(id: Long)

    /** 修正文件名（如探测到服务器 Content-Disposition 建议名，比 URL 末段的 UUID 可读）。 */
    @Query("UPDATE download_task SET fileName = :fileName WHERE id = :id")
    suspend fun updateFileName(id: Long, fileName: String)

    /** 重命名已完成任务：同步更新展示文件名与保存路径/URI。 */
    @Query("UPDATE download_task SET fileName = :fileName, savePath = :savePath WHERE id = :id")
    suspend fun updateFileNameAndPath(id: Long, fileName: String, savePath: String)

    /** 查询处于暂停态的任务（进程重启后据此恢复）。 */
    @Query("SELECT * FROM download_task WHERE status = 2 ORDER BY createTime ASC")
    suspend fun getPausedTasks(): List<DownloadTaskEntity>

    /** 记下这条任务对应的引擎任务 ID（走引擎下载时才写） */
    @Query("UPDATE download_task SET engineTaskId = :engineTaskId WHERE id = :id")
    suspend fun updateEngineTaskId(id: Long, engineTaskId: String)

    /** 还在引擎里跑、需要同步进度的任务（已完成/失败的不再同步） */
    @Query(
        "SELECT * FROM download_task WHERE engineTaskId != '' " +
            "AND status != 3 AND status != 4"
    )
    suspend fun listSyncableEngineTasks(): List<DownloadTaskEntity>

    @Query("DELETE FROM download_task WHERE id = :id")
    suspend fun delete(id: Long)

    @Query("DELETE FROM download_task WHERE id IN (:ids)")
    suspend fun deleteByIds(ids: List<Long>)

    /** 分片批量删除（每批 <= 400 条，规避 SQLite 999 变量上限并把千次 Room 重查合并为单事务）。 */
    @Transaction
    suspend fun deleteBatchChunked(ids: Collection<Long>) {
        ids.distinct().chunked(400).forEach { chunk ->
            if (chunk.isNotEmpty()) deleteByIds(chunk)
        }
    }
}
