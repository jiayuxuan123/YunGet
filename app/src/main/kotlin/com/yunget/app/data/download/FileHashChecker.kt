package com.yunget.app.data.download

import android.content.Context
import android.net.Uri
import java.io.File
import java.io.FileInputStream
import java.io.FileNotFoundException
import java.io.InputStream
import java.security.MessageDigest
import kotlin.coroutines.coroutineContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext

/**
 * 单个文件的多算法哈希结果（小写十六进制）。
 */
data class FileHashes(
    val md5: String,
    val sha1: String,
    val sha256: String,
    val byteCount: Long,
) {
    /**
     * 校验期望哈希是否与 MD5 / SHA-1 / SHA-256 中任一项一致（忽略大小写与空白符）。
     */
    fun verify(expected: String): Boolean = matchedAlgorithm(expected) != null

    /**
     * 返回匹配的算法名（`"MD5"` / `"SHA-1"` / `"SHA-256"`），均不匹配或输入为空返回 `null`。
     */
    fun matchedAlgorithm(expected: String): String? {
        val normalized = normalizeExpected(expected)
        if (normalized.isEmpty()) return null
        return when (normalized) {
            md5 -> "MD5"
            sha1 -> "SHA-1"
            sha256 -> "SHA-256"
            else -> null
        }
    }

    companion object {
        fun normalizeExpected(expected: String): String =
            expected.filterNot { it.isWhitespace() }.lowercase()
    }
}

/**
 * 流式文件哈希校验工具：单遍流式读取同时计算 MD5 / SHA-1 / SHA-256，支持大文件低内存占用与协程取消。
 */
object FileHashChecker {

    private const val BUFFER_SIZE = 64 * 1024
    private val HEX_CHARS = charArrayOf(
        '0', '1', '2', '3', '4', '5', '6', '7',
        '8', '9', 'a', 'b', 'c', 'd', 'e', 'f',
    )

    /**
     * 根据本地文件路径或 `content://` Uri 流式计算三项哈希值。
     */
    suspend fun compute(
        context: Context,
        savePath: String,
        onProgress: ((bytesRead: Long) -> Unit)? = null,
    ): FileHashes = withContext(Dispatchers.IO) {
        require(savePath.isNotBlank()) { "文件路径为空" }
        if (savePath.startsWith("content://")) {
            val uri = Uri.parse(savePath)
            val stream = context.contentResolver.openInputStream(uri)
                ?: throw FileNotFoundException("无法读取文件：$savePath")
            stream.use { computeStream(it, onProgress) }
        } else {
            val file = File(savePath)
            if (file.isDirectory) {
                throw IllegalArgumentException("暂不支持对文件夹整体计算哈希")
            }
            if (!file.isFile) {
                throw FileNotFoundException("文件不存在或已被删除")
            }
            FileInputStream(file).use { computeStream(it, onProgress) }
        }
    }

    /**
     * 对本地 [File] 流式计算三项哈希值。
     */
    suspend fun compute(
        file: File,
        onProgress: ((bytesRead: Long) -> Unit)? = null,
    ): FileHashes = withContext(Dispatchers.IO) {
        if (file.isDirectory) {
            throw IllegalArgumentException("暂不支持对文件夹整体计算哈希")
        }
        if (!file.isFile) {
            throw FileNotFoundException("文件不存在或已被删除：${file.path}")
        }
        FileInputStream(file).use { computeStream(it, onProgress) }
    }

    /**
     * 对输入流单遍流式计算 MD5 / SHA-1 / SHA-256（在 [Dispatchers.IO] 执行，支持协程取消）。
     */
    suspend fun compute(
        input: InputStream,
        onProgress: ((bytesRead: Long) -> Unit)? = null,
    ): FileHashes = withContext(Dispatchers.IO) {
        computeStream(input, onProgress)
    }

    private suspend fun computeStream(
        input: InputStream,
        onProgress: ((bytesRead: Long) -> Unit)?,
    ): FileHashes {
        val md5 = MessageDigest.getInstance("MD5")
        val sha1 = MessageDigest.getInstance("SHA-1")
        val sha256 = MessageDigest.getInstance("SHA-256")
        val buffer = ByteArray(BUFFER_SIZE)
        var total = 0L
        while (true) {
            coroutineContext.ensureActive()
            val read = input.read(buffer)
            if (read < 0) break
            if (read > 0) {
                md5.update(buffer, 0, read)
                sha1.update(buffer, 0, read)
                sha256.update(buffer, 0, read)
                total += read
                onProgress?.invoke(total)
            }
        }
        coroutineContext.ensureActive()
        return FileHashes(
            md5 = toHex(md5.digest()),
            sha1 = toHex(sha1.digest()),
            sha256 = toHex(sha256.digest()),
            byteCount = total,
        )
    }

    private fun toHex(bytes: ByteArray): String {
        val out = CharArray(bytes.size * 2)
        for (i in bytes.indices) {
            val v = bytes[i].toInt() and 0xFF
            out[i * 2] = HEX_CHARS[v ushr 4]
            out[i * 2 + 1] = HEX_CHARS[v and 0x0F]
        }
        return String(out)
    }
}
