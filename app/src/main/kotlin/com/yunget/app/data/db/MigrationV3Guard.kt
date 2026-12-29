package com.yunget.app.data.db

import android.content.Context
import org.json.JSONObject
import java.io.File
import java.security.MessageDigest

/**
 * Android `v2.8.x → 3.0` 事务性迁移保护（护栏 #5）。
 *
 * 1. 迁移前先对旧版数据库与设置文件做只读快照备份，绝不静默删旧数据。
 * 2. 执行迁移回调后执行对账校验（[verify]）；任何异常或对账不符自动从备份恢复。
 * 3. 写入迁移回执 `migration_v3_receipt.json`，避免重复迁移。
 */
class MigrationV3Guard(private val baseDir: File) {

    constructor(context: Context) : this(File(context.applicationContext.filesDir, "migration_v3"))

    data class MigrationReceipt(
        val fromSchema: String,
        val toSchema: String,
        val backupDir: File,
        val reconciledCounts: Map<String, Int>,
    )

    fun isCompleted(toSchema: String): Boolean {
        val receiptFile = File(baseDir, "receipt_$toSchema.json")
        if (!receiptFile.isFile) return false
        return runCatching {
            JSONObject(receiptFile.readText(Charsets.UTF_8)).optString("toSchema") == toSchema
        }.getOrDefault(false)
    }

    private fun atomicWriteBytes(target: File, data: ByteArray) {
        target.parentFile?.mkdirs()
        val tmp = File(target.parentFile, "${target.name}.${System.nanoTime()}.tmp")
        tmp.writeBytes(data)
        if (!tmp.renameTo(target)) {
            target.delete()
            check(tmp.renameTo(target)) { "原子写入失败：${target.name}" }
        }
    }

    fun runTransactional(
        fromSchema: String,
        toSchema: String,
        legacyFiles: List<File>,
        execute: () -> Map<String, Int>,
        verify: (Map<String, Int>) -> Boolean,
    ): Result<MigrationReceipt> = runCatching {
        baseDir.mkdirs()
        val receiptFile = File(baseDir, "receipt_$toSchema.json")
        if (receiptFile.isFile) {
            val prev = JSONObject(receiptFile.readText(Charsets.UTF_8))
            if (prev.optString("toSchema") == toSchema) {
                return@runCatching MigrationReceipt(
                    fromSchema = prev.optString("fromSchema", fromSchema),
                    toSchema = toSchema,
                    backupDir = File(prev.optString("backupDir")),
                    reconciledCounts = emptyMap(),
                )
            }
        }

        val backupDir = File(baseDir, "legacy_backup_${fromSchema}_${System.currentTimeMillis()}").apply { mkdirs() }
        val backedUp = ArrayList<Pair<File, File>>()
        val checksums = JSONObject()
        for (src in legacyFiles) {
            if (!src.isFile) continue
            val bytes = src.readBytes()
            val dst = File(backupDir, src.name)
            dst.writeBytes(bytes)
            dst.setReadOnly()
            backedUp.add(src to dst)
            checksums.put(src.name, sha256Hex(bytes))
        }

        try {
            val counts = execute()
            require(verify(counts)) { "迁移后对账校验失败，已触发自动回滚" }
            val receiptJson = JSONObject().apply {
                put("fromSchema", fromSchema)
                put("toSchema", toSchema)
                put("migratedAt", System.currentTimeMillis())
                put("backupDir", backupDir.absolutePath)
                put("checksums", checksums)
                put("counts", JSONObject(counts))
            }
            atomicWriteBytes(receiptFile, receiptJson.toString(2).toByteArray(Charsets.UTF_8))
            MigrationReceipt(fromSchema, toSchema, backupDir, counts)
        } catch (t: Throwable) {
            for ((orig, snap) in backedUp) {
                runCatching { atomicWriteBytes(orig, snap.readBytes()) }
            }
            throw t
        }
    }

    private fun sha256Hex(bytes: ByteArray): String =
        MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }
}
