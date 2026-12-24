/*
 * YunX (云析) - A network drive share-link parser and high-speed downloader for Android.
 * Copyright (C) 2026 CYQawa
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package com.yunget.app.data.download

import android.content.ContentResolver
import android.content.ContentUris
import android.content.ContentValues
import android.content.Context
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.DocumentsContract
import android.provider.MediaStore
import android.system.Os
import android.util.Log
import androidx.annotation.RequiresApi
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.OutputStream
import kotlinx.coroutines.CancellationException

private const val TAG = "YunGet-DL"

/**
 * 同名文件冲突策略：`RENAME` 自动重命名（默认）、`SKIP` 跳过保留原文件、`OVERWRITE` 直接覆盖。
 */
enum class FileConflictPolicy {
    RENAME,
    SKIP,
    OVERWRITE;

    companion object {
        fun fromKey(raw: String?): FileConflictPolicy = when (raw?.trim()?.lowercase()) {
            "skip" -> SKIP
            "overwrite" -> OVERWRITE
            else -> RENAME
        }
    }
}

/**
 * 保存目的地：**直接向最终位置流式写入**，不再经过私有缓存副本。
 *
 * 大文件下载由此把峰值存储占用从「分片 + 合并副本 + 公共副本」的 3 份降到 ≈ 1 份：
 * 上层可边写边删分片（见 [ChunkDownloader.mergeChunksToStream]），
 * 6GB 级文件在只预留约 1 倍空间的设备上也能保存成功。
 *
 * 生命周期：open() → 写入 → 校验 → commit()；中途失败/取消必须 abort() 删除半成品
 * （MediaStore 的 IS_PENDING 半成品在「下载」里不可见，却真实占空间）。
 */
class DownloadDestination internal constructor(
    /** 成功后返回上层、用于展示/删除的标识（MediaStore uri / SAF 文档 uri / 文件绝对路径） */
    path: String,
    private val openStream: () -> OutputStream?,
    private val onCommit: () -> Unit,
    private val onAbort: () -> Unit,
    /** 冲突策略为 [FileConflictPolicy.SKIP] 且目标已存在时为 true，无需重新写入 */
    val skipped: Boolean = false,
) {
    var path: String = path
        internal set
    /** 打开目标输出流；失败时透传原始异常（如 SecurityException / ENOSPC / FileNotFoundException） */
    fun open(): OutputStream? = openStream()

    /**
     * 写入完成且大小校验通过后调用，发布暂存结果或结束直接写入。
     *
     * 提交失败必须向上抛出，由 [DownloadSaver.save] 或直接使用目标的调用方负责 abort。
     */
    fun commit() {
        onCommit()
    }

    /** 失败/取消：删除半成品，避免残留不可见的占位数据 */
    fun abort() {
        runCatching { onAbort() }.onFailure { Log.e(TAG, "清理下载目标失败: ${it.message}") }
    }
}

/**
 * 完成文件保存到公共 Download 目录：
 * - Android 10+（Q）：MediaStore.Downloads，无需存储权限；
 * - Android 9-：Environment.getExternalStoragePublicDirectory + WRITE_EXTERNAL_STORAGE；
 * - 自定义目录：SAF 文档树。
 * 幽灵文件（文件已删但 MediaStore 残留）导致同名 insert 失败时，自动加时间戳防重保存。
 */
object DownloadSaver {

    /** 大文件拷贝缓冲：1MB（默认 copyTo 8KB 对 GB 级文件是灾难，IO 次数过多导致保存极慢） */
    private const val COPY_BUFFER_SIZE = 1 * 1024 * 1024

    /** 遗留半成品清理的年龄门槛（秒）：远大于任何一次正常保存的耗时，避免误删正在写入的记录 */
    private const val PENDING_PURGE_AGE_SEC = 3600L

    /**
     * 打开「直接向最终位置写入」的保存目的地（大文件下载主路径）。
     *
     * 与 [save] 的区别：不接收源文件、不自己做拷贝，由调用方边合并分片边写入、边删分片。
     * 三条保存路径只在「选名/建目标」阶段换候选名；**写入阶段的失败一律由调用方 abort() 处理**，
     * 绝不在写失败后换名重写整文件（旧实现在磁盘写满时会把整文件重复写多遍，残留多份不可见半成品）。
     *
     * @param fileName 可为**相对路径**（如 "文件夹A/子/文件.mp4"，用于下载整个文件夹保持目录结构）；
     *                 纯文件名时保存到根目录。
     * @param targetDirUri 自定义保存目录（SAF tree Uri，content://...）；null 时用系统默认 Download
     * @return 保存目的地；路径非法/无可用目标时返回 null
     */
    fun openDestination(
        context: Context,
        fileName: String,
        targetDirUri: String? = null,
        conflictPolicy: FileConflictPolicy = FileConflictPolicy.RENAME,
        categorySubDir: String? = null,
    ): DownloadDestination? {
        val safePath = DownloadPathPolicy.sanitize(
            fileName,
            fallbackName = "download_${System.currentTimeMillis()}"
        ) ?: run {
            Log.e(TAG, "拒绝不安全的下载相对路径")
            return null
        }
        val safeName = safePath.fileName
        val safeDir = resolveEffectiveSubDir(safePath.relativeDirectory, categorySubDir)
        // 自定义 SAF 目录：优先走系统文档树（适配 Android 10/11+ 分区存储与 Android 9-，无需额外存储权限）
        if (!targetDirUri.isNullOrBlank()) {
            return runCatching {
                safDestinationOrThrow(context, safeName, safeDir, targetDirUri, conflictPolicy)
            }.onFailure { Log.e(TAG, "SAF 目标创建异常（$safeName）: ${it.message}") }.getOrNull()
        }
        // 默认目录：Android 10+ 优先 MediaStore；失败则回退传统文件路径（Android 9- 可用）
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            mediaStoreDestination(context, safeName, safeDir, conflictPolicy)?.let { return it }
            Log.e(TAG, "MediaStore 目标创建失败，回退传统路径：$safeDir/$safeName")
        }
        return legacyDestination(safeName, safeDir, conflictPolicy)
    }

    /**
     * 与 [openDestination] 相同，但保留 SAF 权限失效（[SecurityException]）等根因异常，
     * 让下载器向用户展示「请重新选择保存目录」而不是笼统的「无法创建下载目标」。
     */
    fun openDestinationOrThrow(
        context: Context,
        fileName: String,
        targetDirUri: String? = null,
        conflictPolicy: FileConflictPolicy = FileConflictPolicy.RENAME,
        categorySubDir: String? = null,
    ): DownloadDestination {
        val safePath = DownloadPathPolicy.sanitize(
            fileName,
            fallbackName = "download_${System.currentTimeMillis()}"
        ) ?: throw IOException("拒绝不安全的下载相对路径")
        val safeName = safePath.fileName
        val safeDir = resolveEffectiveSubDir(safePath.relativeDirectory, categorySubDir)
        if (!targetDirUri.isNullOrBlank()) {
            return safDestinationOrThrow(context, safeName, safeDir, targetDirUri, conflictPolicy)
                ?: throw IOException("无法在自定义保存目录创建文件，请重新选择保存目录")
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            mediaStoreDestination(context, safeName, safeDir, conflictPolicy)?.let { return it }
            Log.e(TAG, "MediaStore 目标创建失败，回退传统路径：$safeDir/$safeName")
        }
        return legacyDestination(safeName, safeDir, conflictPolicy)
            ?: throw IOException("无法创建下载目标")
    }

    internal fun resolveEffectiveSubDir(safeDir: String, categorySubDir: String?): String {
        val rawCategory = categorySubDir?.trim().orEmpty()
        if (rawCategory.isEmpty() || safeDir.isNotBlank()) return safeDir
        val sanitized = DownloadPathPolicy.sanitizeName(rawCategory)
            .takeUnless { it == "." || it == ".." }
            .orEmpty()
        return sanitized
    }

    /**
     * 保存文件到下载目录（小文件/一次性拷贝场景，如 HLS 转码流）。
     * 内部即 [openDestination] + 拷贝 + commit，失败自动 abort 半成品。
     * @param shouldContinue 返回 false 时取消保存；流关闭后、commit 前还会再检查一次
     * @return 保存成功后的标识（MediaStore uri 字符串 / SAF 文档 uri / 文件绝对路径）；失败返回 null
     */
    fun save(
        context: Context,
        fileName: String,
        source: File,
        targetDirUri: String? = null,
        shouldContinue: () -> Boolean = { true },
        conflictPolicy: FileConflictPolicy = FileConflictPolicy.RENAME,
        categorySubDir: String? = null,
    ): String? {
        val dest = openDestination(context, fileName, targetDirUri, conflictPolicy, categorySubDir) ?: return null
        return saveToDestination(dest, source, shouldContinue) { e ->
            Log.e(TAG, "保存异常（$fileName）: ${e.message}")
        }
    }

    /**
     * Save a completed directory tree while preserving its relative layout.
     * Used by native multi-file torrents, whose backend deliberately publishes
     * the verified directory instead of inventing an archive format.
     */
    fun saveDirectory(
        context: Context,
        rootName: String,
        source: File,
        targetDirUri: String? = null,
        shouldContinue: () -> Boolean = { true },
    ): String? {
        val safeRoot = DownloadPathPolicy.sanitizeName(rootName)
            .takeUnless { it == "." || it == ".." }.orEmpty()
            .ifBlank { "download_${System.currentTimeMillis()}" }
        val sourceRoot = source.canonicalFile
        if (!targetDirUri.isNullOrBlank()) {
            return saveDirectoryToSaf(context, safeRoot, sourceRoot, targetDirUri, shouldContinue)
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            return saveDirectoryToMediaStore(context, safeRoot, sourceRoot, shouldContinue)
        }
        return saveDirectoryToLegacy(safeRoot, sourceRoot, shouldContinue)
    }

    private fun saveDirectoryToSaf(
        context: Context,
        safeRoot: String,
        sourceRoot: File,
        targetDirUri: String,
        shouldContinue: () -> Boolean,
    ): String? {
        val tree = Uri.parse(targetDirUri)
        val resolver = context.contentResolver
        val parent = DocumentsContract.buildDocumentUriUsingTree(tree, DocumentsContract.getTreeDocumentId(tree))
        val root = DocumentsContract.createDocument(resolver, parent,
            DocumentsContract.Document.MIME_TYPE_DIR, safeRoot) ?: return null
        val buffer = ByteArray(COPY_BUFFER_SIZE)
        fun copyChildren(directory: File, target: Uri) {
            for (entry in directory.listFiles() ?: throw IOException("无法读取 BT 缓存目录")) {
                if (entry.canonicalFile != entry.absoluteFile) throw IOException("BT 缓存中的符号链接不能保存")
                if (!shouldContinue()) throw CancellationException("保存已取消")
                val isDirectory = entry.isDirectory
                val mime = if (isDirectory) DocumentsContract.Document.MIME_TYPE_DIR else mimeOf(entry.name)
                val doc = DocumentsContract.createDocument(resolver, target, mime, entry.name)
                    ?: throw IOException("无法创建 BT 下载目标")
                if (isDirectory) {
                    copyChildren(entry, doc)
                } else {
                    val output = resolver.openOutputStream(doc) ?: throw IOException("无法打开 BT 下载目标")
                    output.use { out ->
                        entry.inputStream().use { input ->
                            while (true) {
                                if (!shouldContinue()) throw CancellationException("保存已取消")
                                val count = input.read(buffer)
                                if (count < 0) break
                                out.write(buffer, 0, count)
                            }
                        }
                    }
                }
            }
        }
        var completed = false
        try {
            copyChildren(sourceRoot, root)
            if (!shouldContinue()) throw CancellationException("保存已取消")
            completed = true
            return root.toString()
        } finally {
            if (!completed) delete(context, root.toString())
        }
    }

    @RequiresApi(Build.VERSION_CODES.Q)
    private fun saveDirectoryToMediaStore(
        context: Context,
        safeRoot: String,
        sourceRoot: File,
        shouldContinue: () -> Boolean,
    ): String {
        val resolver = context.contentResolver
        @Suppress("DEPRECATION")
        val downloadsDir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS).canonicalFile
        val chosenRoot = nameCandidates(safeRoot).firstOrNull { candidate ->
            !File(downloadsDir, candidate).exists() &&
                !mediaStoreDirExists(resolver, "${Environment.DIRECTORY_DOWNLOADS}/$candidate")
        } ?: timestampedName(safeRoot, 0)
        val savedPaths = mutableListOf<String>()
        fun copyChildren(directory: File, relDir: String) {
            for (entry in directory.listFiles() ?: throw IOException("无法读取 BT 缓存目录")) {
                if (entry.canonicalFile != entry.absoluteFile) throw IOException("BT 缓存中的符号链接不能保存")
                if (!shouldContinue()) throw CancellationException("保存已取消")
                val safeEntryName = DownloadPathPolicy.sanitizeName(entry.name)
                    .takeUnless { it == "." || it == ".." }.orEmpty()
                    .ifBlank { "file_${System.currentTimeMillis()}" }
                if (entry.isDirectory) {
                    val nextRel = if (relDir.isBlank()) safeEntryName else "$relDir/$safeEntryName"
                    copyChildren(entry, nextRel)
                } else {
                    val subDir = if (relDir.isBlank()) chosenRoot else "$chosenRoot/$relDir"
                    val dest = mediaStoreDestination(context, safeEntryName, subDir)
                        ?: throw IOException("无法创建 BT 下载目标：$subDir/$safeEntryName")
                    var failure: Exception? = null
                    val savedPath = saveToDestination(dest, entry, shouldContinue) { err ->
                        failure = err
                        Log.e(TAG, "保存异常（$subDir/$safeEntryName）: ${err.message}")
                    } ?: throw (failure ?: IOException("无法保存 BT 文件：$subDir/$safeEntryName"))
                    savedPaths.add(savedPath)
                }
            }
        }
        var completed = false
        try {
            copyChildren(sourceRoot, "")
            if (!shouldContinue()) throw CancellationException("保存已取消")
            completed = true
            return File(downloadsDir, chosenRoot).absolutePath
        } finally {
            if (!completed) {
                savedPaths.forEach { delete(context, it) }
            }
        }
    }

    private fun saveDirectoryToLegacy(
        safeRoot: String,
        sourceRoot: File,
        shouldContinue: () -> Boolean,
    ): String {
        @Suppress("DEPRECATION")
        val downloadsDir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS).canonicalFile
        val chosenRoot = nameCandidates(safeRoot).firstOrNull { candidate ->
            !File(downloadsDir, candidate).exists()
        } ?: timestampedName(safeRoot, 0)
        val destRoot = File(downloadsDir, chosenRoot).canonicalFile
        if (!DownloadPathPolicy.isContained(downloadsDir, destRoot)) {
            throw SecurityException("下载目录越界")
        }
        if (!destRoot.exists() && !destRoot.mkdirs()) {
            throw IOException("无法创建 BT 下载目录：${destRoot.absolutePath}")
        }
        val buffer = ByteArray(COPY_BUFFER_SIZE)
        fun copyChildren(directory: File, targetDir: File) {
            for (entry in directory.listFiles() ?: throw IOException("无法读取 BT 缓存目录")) {
                if (entry.canonicalFile != entry.absoluteFile) throw IOException("BT 缓存中的符号链接不能保存")
                if (!shouldContinue()) throw CancellationException("保存已取消")
                val safeEntryName = DownloadPathPolicy.sanitizeName(entry.name)
                    .takeUnless { it == "." || it == ".." }.orEmpty()
                    .ifBlank { "file_${System.currentTimeMillis()}" }
                val target = File(targetDir, safeEntryName).canonicalFile
                if (!DownloadPathPolicy.isContained(destRoot, target)) {
                    throw SecurityException("下载路径越界")
                }
                if (entry.isDirectory) {
                    if (!target.exists() && !target.mkdirs()) {
                        throw IOException("无法创建 BT 子目录：${target.absolutePath}")
                    }
                    copyChildren(entry, target)
                } else {
                    FileOutputStream(target).use { out ->
                        entry.inputStream().use { input ->
                            while (true) {
                                if (!shouldContinue()) throw CancellationException("保存已取消")
                                val count = input.read(buffer)
                                if (count < 0) break
                                out.write(buffer, 0, count)
                            }
                        }
                    }
                }
            }
        }
        var completed = false
        try {
            copyChildren(sourceRoot, destRoot)
            if (!shouldContinue()) throw CancellationException("保存已取消")
            completed = true
            return destRoot.absolutePath
        } finally {
            if (!completed) destRoot.deleteRecursively()
        }
    }

    /**
     * [save] 的目标级执行核心：先关闭输出流，再提交目标。
     * 任一步失败都只 abort 当前这次创建的目标，避免把半成品留在 MediaStore/SAF/文件目录。
     */
    internal fun saveToDestination(
        destination: DownloadDestination,
        source: File,
        shouldContinue: () -> Boolean = { true },
        onProgress: ((copiedBytes: Long, totalBytes: Long) -> Unit)? = null,
        onFailure: (Exception) -> Unit
    ): String? {
        if (destination.skipped) return destination.path
        return try {
            val totalBytes = source.length().coerceAtLeast(0L)
            var copiedBytes = 0L
            var lastNotifyNs = 0L
            onProgress?.invoke(0L, totalBytes)
            val out = destination.open() ?: throw IllegalStateException("无法打开下载目标")
            out.use { o ->
                source.inputStream().use { input ->
                    val buffer = ByteArray(COPY_BUFFER_SIZE)
                    while (true) {
                        if (!shouldContinue()) throw CancellationException("保存已取消")
                        val read = input.read(buffer)
                        if (read < 0) break
                        if (!shouldContinue()) throw CancellationException("保存已取消")
                        o.write(buffer, 0, read)
                        copiedBytes += read
                        if (onProgress != null) {
                            val nowNs = System.nanoTime()
                            if (nowNs - lastNotifyNs >= 200_000_000L) {
                                lastNotifyNs = nowNs
                                onProgress.invoke(copiedBytes, totalBytes)
                            }
                        }
                    }
                }
            }
            if (!shouldContinue()) throw CancellationException("保存已取消")
            onProgress?.invoke(copiedBytes, totalBytes)
            destination.commit()
            destination.path
        } catch (e: Exception) {
            destination.abort()
            if (e is CancellationException) throw e
            onFailure(e)
            null
        }
    }

    /**
     * SAF 文档树目标（自定义下载目录）：
     * - tree uri 由用户经系统「选择文件夹」弹窗授权（takePersistableUriPermission 持久化）；
     * - 相对路径子目录逐级查找/创建（MIME_TYPE_DIR）；
     * - 仅在创建文档失败/重名时换时间戳候选名。
     */
    private fun safDestinationOrThrow(
        context: Context,
        fileName: String,
        subDir: String,
        treeUriString: String,
        conflictPolicy: FileConflictPolicy = FileConflictPolicy.RENAME,
    ): DownloadDestination? {
        val resolver = context.contentResolver
        val treeUri = Uri.parse(treeUriString)
        // tree URI 不能直接作为 createDocument 的父目录（Android 10 抛 Invalid URI）：
        // 先取根文档 id，构建根 document URI 作为初始目录
        val rootDocId = DocumentsContract.getTreeDocumentId(treeUri)
        var dirUri = DocumentsContract.buildDocumentUriUsingTree(treeUri, rootDocId)
        // 定位（或创建）目标目录：相对路径逐级解析
        if (subDir.isNotBlank()) {
            for (part in subDir.split('/').filter { it.isNotBlank() }) {
                dirUri = getOrCreateSafDir(resolver, treeUri, dirUri, part) ?: return null
            }
        }
        val existingUri = findSafChild(resolver, treeUri, dirUri, fileName)
        when (conflictPolicy) {
            FileConflictPolicy.SKIP -> if (existingUri != null) {
                return DownloadDestination(
                    path = existingUri.toString(),
                    openStream = { null },
                    onCommit = {},
                    onAbort = {},
                    skipped = true,
                )
            }
            FileConflictPolicy.OVERWRITE -> if (existingUri != null) {
                val tempName = timestampedName(fileName, 0)
                val tempUri = try {
                    DocumentsContract.createDocument(resolver, dirUri, mimeOf(fileName), tempName)
                } catch (sec: SecurityException) {
                    throw sec
                } catch (e: Exception) {
                    Log.e(TAG, "SAF 创建临时覆盖文档失败（$tempName）: ${e.message}")
                    null
                }
                if (tempUri != null) {
                    lateinit var destination: DownloadDestination
                    destination = DownloadDestination(
                        path = tempUri.toString(),
                        openStream = { resolver.openOutputStream(tempUri) },
                        onCommit = {
                            val deletedRows = runCatching { resolver.delete(existingUri, null, null) }
                                .onFailure { Log.w(TAG, "SAF 覆盖前删除旧文档失败: ${it.message}") }
                                .getOrDefault(0)
                            val canRename = deletedRows > 0 || findSafChild(resolver, treeUri, dirUri, fileName) == null
                            if (canRename) {
                                val renamed = runCatching {
                                    DocumentsContract.renameDocument(resolver, tempUri, fileName)
                                }.onFailure {
                                    Log.w(TAG, "SAF 覆盖重命名失败，保留临时文件名: ${it.message}")
                                }.getOrNull()
                                if (renamed != null) {
                                    destination.path = renamed.toString()
                                }
                            } else {
                                Log.w(TAG, "SAF 旧文档仍在且无法删除，保留新文件：$tempName")
                            }
                        },
                        onAbort = { runCatching { resolver.delete(tempUri, null, null) } },
                    )
                    return destination
                }
                Log.w(TAG, "SAF 覆盖临时文档不可用，回退为重命名保存：$fileName")
            }
            FileConflictPolicy.RENAME -> Unit
        }
        val candidates = if (conflictPolicy == FileConflictPolicy.RENAME || (conflictPolicy == FileConflictPolicy.OVERWRITE && existingUri != null)) {
            nameCandidates(fileName)
        } else {
            listOf(fileName)
        }
        for (candidate in candidates) {
            if (candidate == fileName && existingUri != null) {
                continue
            }
            val docUri = try {
                DocumentsContract.createDocument(resolver, dirUri, mimeOf(candidate), candidate)
            } catch (sec: SecurityException) {
                throw sec
            } catch (e: Exception) {
                Log.e(TAG, "SAF 创建文档失败（$candidate）: ${e.message}")
                null
            } ?: continue
            return DownloadDestination(
                path = docUri.toString(),
                openStream = { resolver.openOutputStream(docUri) },
                onCommit = {},
                onAbort = { resolver.delete(docUri, null, null) }
            )
        }
        return null
    }

    private fun findSafChild(
        resolver: ContentResolver,
        treeUri: Uri,
        parentDocUri: Uri,
        displayName: String,
    ): Uri? {
        val parentDocId = DocumentsContract.getDocumentId(parentDocUri)
        val childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, parentDocId)
        resolver.query(
            childrenUri,
            arrayOf(
                DocumentsContract.Document.COLUMN_DOCUMENT_ID,
                DocumentsContract.Document.COLUMN_DISPLAY_NAME,
            ),
            null,
            null,
            null,
        )?.use { cursor ->
            while (cursor.moveToNext()) {
                if (cursor.getString(1) == displayName) {
                    return DocumentsContract.buildDocumentUriUsingTree(treeUri, cursor.getString(0))
                }
            }
        }
        return null
    }

    /**
     * 在父文档树下查找/创建指定名称的子目录，返回其文档 uri。
     * @param treeUri 原始 tree Uri（供 buildChildDocumentsUriUsingTree / buildDocumentUriUsingTree 使用）
     * @param parentDocUri 当前父目录的 document Uri（供 createDocument 使用）
     */
    private fun getOrCreateSafDir(
        resolver: ContentResolver,
        treeUri: Uri,
        parentDocUri: Uri,
        name: String
    ): Uri? {
        // 先查已存在的子目录：children 查询基于 tree Uri + 父目录文档 id
        val parentDocId = DocumentsContract.getDocumentId(parentDocUri)
        val childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, parentDocId)
        resolver.query(
            childrenUri,
            arrayOf(
                DocumentsContract.Document.COLUMN_DOCUMENT_ID,
                DocumentsContract.Document.COLUMN_DISPLAY_NAME,
                DocumentsContract.Document.COLUMN_MIME_TYPE
            ),
            null, null, null
        )?.use { cursor ->
            while (cursor.moveToNext()) {
                val id = cursor.getString(0)
                val display = cursor.getString(1)
                val mime = cursor.getString(2)
                if (display == name && mime == DocumentsContract.Document.MIME_TYPE_DIR) {
                    return DocumentsContract.buildDocumentUriUsingTree(treeUri, id)
                }
            }
        }
        // 不存在则创建（父目录必须是 document Uri）
        return DocumentsContract.createDocument(
            resolver, parentDocUri, DocumentsContract.Document.MIME_TYPE_DIR, name
        )
    }

    /** 从 SAF tree uri 提取可读目录名（如 primary:Download/MyFolder → "Download/MyFolder"） */
    fun safDirDisplay(uriString: String): String {
        return runCatching {
            val treeId = DocumentsContract.getTreeDocumentId(Uri.parse(uriString))
            treeId.substringAfterLast(':').replace("%2F", "/").replace("%2f", "/")
                .ifBlank { "自定义目录" }
        }.getOrDefault("自定义目录")
    }

    /**
     * MediaStore.Downloads 目标（Android 10+ 默认下载目录）：
     * 1. 从原名开始尝试，同路径同名时换时间戳候选名，绝不预删用户文件；
     * 2. 以 IS_PENDING=1 插入（写入期间对外不可见），写入完成后 commit 置 0；
     * 3. 写入失败由调用方 abort() 删除该记录 —— 否则会残留「看不见却占空间」的半成品。
     */
    @RequiresApi(Build.VERSION_CODES.Q)
    private fun mediaStoreDestination(
        context: Context,
        fileName: String,
        subDir: String,
        conflictPolicy: FileConflictPolicy = FileConflictPolicy.RENAME,
    ): DownloadDestination? {
        val resolver = context.contentResolver
        val relativePath = if (subDir.isBlank()) {
            Environment.DIRECTORY_DOWNLOADS
        } else {
            "${Environment.DIRECTORY_DOWNLOADS}/$subDir"
        }
        val existingUri = mediaStoreFindUri(resolver, fileName, relativePath)
        var fallbackToRename = false
        when (conflictPolicy) {
            FileConflictPolicy.SKIP -> if (existingUri != null) {
                return DownloadDestination(
                    path = existingUri.toString(),
                    openStream = { null },
                    onCommit = {},
                    onAbort = {},
                    skipped = true,
                )
            }
            FileConflictPolicy.OVERWRITE -> if (existingUri != null) {
                val deletedRows = runCatching { resolver.delete(existingUri, null, null) }
                    .onFailure { Log.w(TAG, "MediaStore 覆盖前清理旧记录失败: ${it.message}") }
                    .getOrDefault(0)
                if (deletedRows <= 0) {
                    fallbackToRename = true
                    Log.w(TAG, "MediaStore 无法删除既有文件（deleted=$deletedRows），回退为唯一重命名：$fileName")
                }
            }
            FileConflictPolicy.RENAME -> Unit
        }
        val effectiveRename = conflictPolicy == FileConflictPolicy.RENAME || fallbackToRename
        val candidates = if (effectiveRename) nameCandidates(fileName) else listOf(fileName)
        for (candidate in candidates) {
            try {
                if (effectiveRename && mediaStoreNameExists(resolver, candidate, relativePath)) continue
                val values = ContentValues().apply {
                    put(MediaStore.Downloads.DISPLAY_NAME, candidate)
                    put(MediaStore.Downloads.MIME_TYPE, mimeOf(candidate))
                    put(MediaStore.Downloads.RELATIVE_PATH, relativePath)
                    put(MediaStore.Downloads.IS_PENDING, 1)
                }
                val uri = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values) ?: continue
                return DownloadDestination(
                    path = uri.toString(),
                    openStream = { resolver.openOutputStream(uri) },
                    onCommit = {
                        val updated = resolver.update(
                            uri,
                            ContentValues().apply { put(MediaStore.Downloads.IS_PENDING, 0) },
                            null, null
                        )
                        ensureMediaStoreCommit(updated)
                    },
                    onAbort = { resolver.delete(uri, null, null) }
                )
            } catch (e: Exception) {
                Log.e(TAG, "MediaStore 目标创建异常（$candidate）: ${e.message}")
            }
        }
        // 部分 OEM ROM 的 MediaStore 会拒绝特殊字符文件名或特定 MIME：兜底使用纯 ASCII 安全名 + octet-stream
        val ext = fileName.substringAfterLast('.', "").take(10).filter { it.isLetterOrDigit() }
        val asciiFallback = if (ext.isNotBlank() && ext != fileName) {
            "download_${System.currentTimeMillis()}.$ext"
        } else {
            "download_${System.currentTimeMillis()}.bin"
        }
        runCatching {
            val values = ContentValues().apply {
                put(MediaStore.Downloads.DISPLAY_NAME, asciiFallback)
                put(MediaStore.Downloads.MIME_TYPE, "application/octet-stream")
                put(MediaStore.Downloads.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS)
                put(MediaStore.Downloads.IS_PENDING, 1)
            }
            val uri = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
            if (uri != null) {
                return DownloadDestination(
                    path = uri.toString(),
                    openStream = { resolver.openOutputStream(uri) },
                    onCommit = {
                        val updated = resolver.update(
                            uri,
                            ContentValues().apply { put(MediaStore.Downloads.IS_PENDING, 0) },
                            null, null,
                        )
                        ensureMediaStoreCommit(updated)
                    },
                    onAbort = { resolver.delete(uri, null, null) }
                )
            }
        }.onFailure { Log.e(TAG, "MediaStore 兜底创建异常（$asciiFallback）: ${it.message}") }
        return null
    }

    /** MediaStore 只有实际更新到记录才算提交成功；update 返回 0 时必须走失败清理。 */
    internal fun ensureMediaStoreCommit(updatedRows: Int) {
        if (updatedRows <= 0) {
            throw IOException("MediaStore 提交失败：update 返回 $updatedRows")
        }
    }

    /** 传统文件路径目标（Android 9-）：createNewFile 原子占位，占用失败则换候选名 */
    private fun legacyDestination(
        fileName: String,
        subDir: String,
        conflictPolicy: FileConflictPolicy = FileConflictPolicy.RENAME,
    ): DownloadDestination? = runCatching {
        val dir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS).canonicalFile
        legacyDestinationInDir(dir, fileName, subDir, conflictPolicy)
    }.onFailure { Log.e(TAG, "传统路径目标创建异常（$fileName）: ${it.message}") }.getOrNull()

    internal fun legacyDestinationInDir(
        rootDir: File,
        fileName: String,
        subDir: String,
        conflictPolicy: FileConflictPolicy = FileConflictPolicy.RENAME,
        replace: (File, File) -> Unit = { staged, final -> Os.rename(staged.path, final.path) },
    ): DownloadDestination? {
        val canonicalRoot = rootDir.canonicalFile
        val destDir = (if (subDir.isBlank()) canonicalRoot else File(canonicalRoot, subDir)).canonicalFile
        if (destDir != canonicalRoot && !DownloadPathPolicy.isContained(canonicalRoot, destDir)) {
            throw SecurityException("下载目录越界")
        }
        if (!destDir.exists()) destDir.mkdirs()
        val primary = File(destDir, fileName).canonicalFile
        if (!DownloadPathPolicy.isContained(canonicalRoot, primary)) {
            throw SecurityException("下载路径越界")
        }
        when (conflictPolicy) {
            FileConflictPolicy.SKIP -> if (primary.exists()) {
                return DownloadDestination(
                    path = primary.absolutePath,
                    openStream = { null },
                    onCommit = {},
                    onAbort = {},
                    skipped = true,
                )
            }
            FileConflictPolicy.OVERWRITE -> {
                val staged = File.createTempFile(".yunget-", ".part", destDir)
                return DownloadDestination(
                    path = primary.absolutePath,
                    openStream = { FileOutputStream(staged) },
                    onCommit = { replace(staged, primary) },
                    onAbort = { staged.delete() },
                )
            }
            FileConflictPolicy.RENAME -> Unit
        }
        for (candidate in nameCandidates(fileName)) {
            val dest = File(destDir, candidate).canonicalFile
            if (!DownloadPathPolicy.isContained(canonicalRoot, dest) || dest.exists()) continue
            if (!dest.createNewFile()) continue
            return DownloadDestination(
                path = dest.absolutePath,
                openStream = { FileOutputStream(dest) },
                onCommit = {},
                onAbort = { dest.delete() }
            )
        }
        return null
    }

    /** 候选文件名：原名 → 时间戳防重名（base.apk → base_20260812165000.apk → base_..._2.apk） */
    private fun nameCandidates(fileName: String): List<String> = buildList {
        add(fileName)
        repeat(3) { i -> add(timestampedName(fileName, i)) }
    }

    /** 在文件名扩展名前加时间戳防重：base.apk → base_20260812165000.apk */
    private fun timestampedName(fileName: String, attempt: Int): String {
        val dot = fileName.lastIndexOf('.')
        val base = if (dot > 0) fileName.substring(0, dot) else fileName
        val ext = if (dot > 0) fileName.substring(dot) else ""
        val ts = System.currentTimeMillis()
        return if (attempt == 0) "${base}_$ts$ext" else "${base}_${ts}_${attempt + 1}$ext"
    }

    @RequiresApi(Build.VERSION_CODES.Q)
    private fun mediaStoreFindUri(
        resolver: ContentResolver,
        fileName: String,
        relativePath: String,
    ): Uri? = runCatching {
        val normalized = relativePath.trimEnd('/')
        // 仅匹配已提交且非空的可见文件，排除失败残留的 IS_PENDING=1 / SIZE=0 幽灵记录
        val selection = "${MediaStore.Downloads.DISPLAY_NAME}=? AND (${MediaStore.Downloads.RELATIVE_PATH}=? OR ${MediaStore.Downloads.RELATIVE_PATH}=?) AND ${MediaStore.Downloads.IS_PENDING}=0 AND ${MediaStore.Downloads.SIZE}>0"
        val projection = arrayOf(MediaStore.Downloads._ID)
        resolver.query(
            MediaStore.Downloads.EXTERNAL_CONTENT_URI,
            projection,
            selection,
            arrayOf(fileName, "$normalized/", normalized),
            null,
        )?.use { cursor ->
            while (cursor.moveToNext()) {
                val uri = ContentUris.withAppendedId(MediaStore.Downloads.EXTERNAL_CONTENT_URI, cursor.getLong(0))
                val readable = runCatching {
                    resolver.openAssetFileDescriptor(uri, "r")?.use { it.length != 0L } == true
                }.getOrDefault(false)
                if (readable) return@use uri
                // 底层文件已被外部删除但 MediaStore 仍残留记录：顺手清理幽灵条目，避免误判“文件已存在”
                runCatching { resolver.delete(uri, null, null) }
            }
            null
        }
    }.onFailure { Log.e(TAG, "查询 MediaStore 同名 URI 失败: ${it.message}") }
        .getOrNull()

    /** 同路径同名对象存在时换一个候选名，绝不删除既有内容。 */
    @RequiresApi(Build.VERSION_CODES.Q)
    private fun mediaStoreNameExists(
        resolver: ContentResolver,
        fileName: String,
        relativePath: String
    ): Boolean = mediaStoreFindUri(resolver, fileName, relativePath) != null

    @RequiresApi(Build.VERSION_CODES.Q)
    private fun mediaStoreDirExists(
        resolver: ContentResolver,
        relativeDir: String
    ): Boolean = runCatching {
        val normalized = relativeDir.trimEnd('/')
        val selection = "${MediaStore.Downloads.RELATIVE_PATH}=? OR ${MediaStore.Downloads.RELATIVE_PATH}=? OR ${MediaStore.Downloads.RELATIVE_PATH} LIKE ?"
        resolver.query(
            MediaStore.Downloads.EXTERNAL_CONTENT_URI,
            arrayOf(MediaStore.Downloads._ID),
            selection,
            arrayOf("$normalized/", normalized, "$normalized/%"),
            null
        )?.use { cursor -> cursor.moveToFirst() } ?: false
    }.onFailure { Log.e(TAG, "查询 MediaStore 目录失败: ${it.message}") }
        .getOrDefault(true)

    /**
     * 清理本应用遗留的「未完成 MediaStore 记录」（IS_PENDING=1）。
     *
     * 历史版本在保存失败（如 ENOSPC）时不删半成品，还会计时器式换名重写整文件，
     * 于是留下一批在文件管理器和「下载」里都**不可见**、却真实占空间的记录，
     * 把设备剩余空间吃到 0，导致之后任何下载都必然 ENOSPC。
     * 只删本应用自己的记录（分区存储保证跨应用不可见/不可删），且只删 1 小时前的，
     * 不会碰到本次运行中正在写入的目标。
     *
     * @return 实际删除的记录数
     */
    fun purgeOwnPendingFiles(context: Context): Int {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return 0
        val resolver = context.contentResolver
        val cutoffSec = System.currentTimeMillis() / 1000 - PENDING_PURGE_AGE_SEC
        return runCatching {
            val targets = mutableListOf<Uri>()
            resolver.query(
                MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                arrayOf(MediaStore.Downloads._ID),
                "${MediaStore.Downloads.IS_PENDING}=1 AND ${MediaStore.Downloads.DATE_ADDED}<?",
                arrayOf(cutoffSec.toString()),
                null
            )?.use { cursor ->
                while (cursor.moveToNext()) {
                    targets.add(
                        ContentUris.withAppendedId(
                            MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                            cursor.getLong(0)
                        )
                    )
                }
            }
            var deleted = 0
            targets.forEach { uri ->
                deleted += runCatching { resolver.delete(uri, null, null) }.getOrDefault(0)
            }
            if (deleted > 0) Log.d(TAG, "清理未完成的下载残留记录 $deleted 条")
            deleted
        }.onFailure { Log.e(TAG, "清理未完成下载记录失败: ${it.message}") }.getOrDefault(0)
    }

    /**
     * 重命名已保存的本地文件（支持 MediaStore、SAF 文档树与传统文件路径）。
     * @return 成功时返回更新后的 savePath（MediaStore URI 通常不变，SAF/File 返回新 URI 或新路径）
     */
    fun rename(context: Context, savePath: String, newFileName: String): Result<String> {
        if (savePath.isBlank()) return Result.failure(IllegalArgumentException("文件路径为空"))
        val safeName = DownloadPathPolicy.sanitizeName(newFileName)
            .takeUnless { it == "." || it == ".." || it.contains('/') || it.contains('\\') }
            .orEmpty()
        if (safeName.isBlank()) return Result.failure(IllegalArgumentException("文件名不能为空或包含非法字符"))
        return runCatching {
            if (savePath.startsWith("content://")) {
                val uri = Uri.parse(savePath)
                if (DocumentsContract.isDocumentUri(context, uri)) {
                    val renamed = DocumentsContract.renameDocument(context.contentResolver, uri, safeName)
                        ?: throw IOException("系统拒绝重命名该文档，请检查目录权限或是否重名")
                    renamed.toString()
                } else {
                    val values = ContentValues().apply {
                        put(MediaStore.MediaColumns.DISPLAY_NAME, safeName)
                    }
                    val updated = context.contentResolver.update(uri, values, null, null)
                    if (updated <= 0) throw IOException("媒体库重命名失败，文件可能已移动或重名")
                    savePath
                }
            } else {
                val file = File(savePath)
                if (!file.exists()) throw IOException("本地文件不存在或已被删除")
                val parent = file.parentFile ?: throw IOException("无法解析文件所在目录")
                val target = File(parent, safeName)
                if (target.canonicalPath == file.canonicalPath) return@runCatching file.absolutePath
                if (target.exists()) throw IOException("目标文件名已存在：$safeName")
                if (!file.renameTo(target)) throw IOException("重命名失败，请检查文件是否被占用")
                target.absolutePath
            }
        }
    }

    /**
     * 删除已保存的本地文件（配合任务删除）。
     * @param savePath 保存时返回的 MediaStore uri 字符串 / SAF 文档 uri / 文件绝对路径
     * @return 是否删除成功（false 表示未找到或删除失败）
     */
    fun delete(context: Context, savePath: String): Boolean {
        if (savePath.isBlank()) return false
        return runCatching {
            if (savePath.startsWith("content://")) {
                val uri = Uri.parse(savePath)
                if (DocumentsContract.isDocumentUri(context, uri)) {
                    deleteSafDocument(context, uri)
                } else {
                    context.contentResolver.delete(uri, null, null) > 0
                }
            } else {
                val file = File(savePath)
                // 目录分支：多文件任务落盘可能是**目录**（<下载目录>/<标题>/...），
                // 而 File.delete() 对非空目录必然返回 false ⇒ 用户勾了「同时删除本地文件」
                // 却什么都没删掉，且返回值 false 让调用方以为删除失败。
                val deletedFile = if (file.isDirectory) file.deleteRecursively() else file.delete()
                val deletedMediaStore = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    deleteMediaStoreTreeIfUnderDownloads(context, file)
                } else {
                    false
                }
                deletedFile || deletedMediaStore
            }
        }.onFailure {
            Log.e(TAG, "删除本地文件失败: ${it.message}")
        }.getOrDefault(false)
    }

    /**
     * SAF 文档删除：多级 fallback，兼容国产 ROM 对 tree 授权子文档删除的权限/实现差异。
     * ① resolver.delete（标准） → ② deleteDocument（重试） → ③ 还原 tree Uri 逐级查找删除。
     */
    private fun deleteSafDocument(context: Context, docUri: Uri): Boolean {
        // ① 标准删除
        if (runCatching { context.contentResolver.delete(docUri, null, null) > 0 }.getOrDefault(false)) {
            return true
        }
        // ② DocumentsContract.deleteDocument 重试
        if (runCatching { DocumentsContract.deleteDocument(context.contentResolver, docUri) }.getOrDefault(false)) {
            return true
        }
        // ③ 还原 tree Uri（持久授权域），沿相对路径逐级 findFile 后删除
        return runCatching {
            val segments = docUri.pathSegments
            val treeIdx = segments.indexOf("tree")
            if (treeIdx < 0 || segments.size < treeIdx + 2) return@runCatching false
            // docUri: /tree/{treeId}/document/{fileDocId} → treeUri: /tree/{treeId}
            val treeUri = docUri.buildUpon().path("/" + segments.subList(0, treeIdx + 2).joinToString("/")).build()
            val treeDocId = Uri.decode(segments[treeIdx + 1])
            val fileDocId = DocumentsContract.getDocumentId(docUri)
            if (!fileDocId.startsWith(treeDocId)) return@runCatching false
            val relParts = fileDocId.removePrefix(treeDocId).trimStart('/').split('/').filter { it.isNotBlank() }
            if (relParts.isEmpty()) return@runCatching false
            val resolver = context.contentResolver
            var parentDocId = treeDocId
            for ((i, part) in relParts.withIndex()) {
                val childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, parentDocId)
                var foundId: String? = null
                resolver.query(
                    childrenUri,
                    arrayOf(
                        DocumentsContract.Document.COLUMN_DOCUMENT_ID,
                        DocumentsContract.Document.COLUMN_DISPLAY_NAME
                    ),
                    null, null, null
                )?.use { c ->
                    while (c.moveToNext()) {
                        if (c.getString(1) == part) {
                            foundId = c.getString(0)
                            break
                        }
                    }
                } ?: return@runCatching false
                val id = foundId ?: return@runCatching false
                if (i == relParts.lastIndex) {
                    // 最后一层即目标文件：基于 tree 构造文档 uri 删除
                    val target = DocumentsContract.buildDocumentUriUsingTree(treeUri, id)
                    return@runCatching runCatching { resolver.delete(target, null, null) > 0 }
                        .getOrElse { DocumentsContract.deleteDocument(resolver, target) }
                }
                parentDocId = id
            }
            false
        }.getOrDefault(false)
    }

    /**
     * 按扩展名返回与后缀严格匹配的 MIME 类型。
     *
     * Android 10+ MediaStore / SAF 在 `MIME_TYPE` 对应的主扩展名与 `DISPLAY_NAME` 不一致时，
     * 会自动向文件名追加第二个后缀（例如把 `.7z` 映射为 `application/zip` 会落盘为 `.7z.zip`）。
     * 因此每种扩展名必须映射到自身精准 MIME，不确定时一律用 `application/octet-stream`。
     */
    internal fun mimeOf(fileName: String): String {
        val ext = fileName.substringAfterLast('.', "").lowercase()
        if (ext.isBlank() || ext == fileName.lowercase()) return "application/octet-stream"
        return when (ext) {
            "pdf" -> "application/pdf"
            "zip" -> "application/zip"
            "rar" -> "application/vnd.rar"
            "7z" -> "application/x-7z-compressed"
            "tar" -> "application/x-tar"
            "gz", "tgz" -> "application/gzip"
            "bz2" -> "application/x-bzip2"
            "xz" -> "application/x-xz"
            "apk" -> "application/vnd.android.package-archive"
            "iso" -> "application/x-iso9660-image"
            "epub" -> "application/epub+zip"
            "doc" -> "application/msword"
            "docx" -> "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
            "xls" -> "application/vnd.ms-excel"
            "xlsx" -> "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            "ppt" -> "application/vnd.ms-powerpoint"
            "pptx" -> "application/vnd.openxmlformats-officedocument.presentationml.presentation"
            "mp4" -> "video/mp4"
            "mkv" -> "video/x-matroska"
            "mov" -> "video/quicktime"
            "avi" -> "video/x-msvideo"
            "webm" -> "video/webm"
            "flv" -> "video/x-flv"
            "ts", "m2ts" -> "video/mp2t"
            "wmv" -> "video/x-ms-wmv"
            "3gp" -> "video/3gpp"
            "mp3" -> "audio/mpeg"
            "wav" -> "audio/wav"
            "flac" -> "audio/flac"
            "aac" -> "audio/aac"
            "ogg", "opus" -> "audio/ogg"
            // 「仅下载音频」的产物（AAC in MP4）与 B站 DASH 音轨
            "m4a", "m4s" -> "audio/mp4"
            "jpg", "jpeg" -> "image/jpeg"
            "png" -> "image/png"
            "gif" -> "image/gif"
            "webp" -> "image/webp"
            "bmp" -> "image/bmp"
            "svg" -> "image/svg+xml"
            "heic" -> "image/heic"
            "heif" -> "image/heif"
            "txt" -> "text/plain"
            "md" -> "text/markdown"
            "json" -> "application/json"
            "xml" -> "application/xml"
            "csv" -> "text/csv"
            else -> "application/octet-stream"
        }
    }

    @RequiresApi(Build.VERSION_CODES.Q)
    private fun deleteMediaStoreTreeIfUnderDownloads(context: Context, target: File): Boolean {
        @Suppress("DEPRECATION")
        val downloadsRoot = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS).canonicalFile
        val canonicalTarget = runCatching { target.canonicalFile }.getOrNull() ?: return false
        if (!DownloadPathPolicy.isContained(downloadsRoot, canonicalTarget)) return false
        val relSub = canonicalTarget.path.removePrefix(downloadsRoot.path).trimStart(File.separatorChar)
            .replace(File.separatorChar, '/')
        if (relSub.isBlank()) return false
        val rel = "${Environment.DIRECTORY_DOWNLOADS}/$relSub"
        val resolver = context.contentResolver
        val selection = "${MediaStore.Downloads.RELATIVE_PATH}=? OR ${MediaStore.Downloads.RELATIVE_PATH}=? OR ${MediaStore.Downloads.RELATIVE_PATH} LIKE ?"
        val uris = mutableListOf<Uri>()
        resolver.query(
            MediaStore.Downloads.EXTERNAL_CONTENT_URI,
            arrayOf(MediaStore.Downloads._ID),
            selection,
            arrayOf("$rel/", rel, "$rel/%"),
            null
        )?.use { cursor ->
            while (cursor.moveToNext()) {
                uris.add(ContentUris.withAppendedId(MediaStore.Downloads.EXTERNAL_CONTENT_URI, cursor.getLong(0)))
            }
        }
        var deleted = 0
        uris.forEach { uri ->
            deleted += runCatching { resolver.delete(uri, null, null) }.getOrDefault(0)
        }
        return deleted > 0
    }
}
