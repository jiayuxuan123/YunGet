package com.yunget.app.data.plugin.kernel

import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest

data class RecoverReport(
    val cleanedTempFiles: Int = 0,
    val rolledBackOps: Int = 0,
    val quarantinedBlobs: Int = 0,
)

/**
 * 只读内容寻址存储（CAS）与实例级写时复制覆盖层。
 *
 * 共享对象落在 `cas/sha256/<ab>/<sha256>` 并设为只读，绝不原地改写；
 * 任何可变覆盖写入 `overrides/<instanceId>/<relPath>` 的独立副本。
 * 写入过程记录在 `store_operations.json`，断电或磁盘满重启后由 [recover] 清理恢复。
 */
class CasStore(private val rootDir: File) {
    private val casDir = File(rootDir, "cas/sha256")
    private val overridesDir = File(rootDir, "overrides")
    private val journalFile = File(rootDir, "store_operations.json")
    private val lock = Any()

    @Volatile
    var failWriteHook: ((stage: String) -> Unit)? = null

    init {
        casDir.mkdirs()
        overridesDir.mkdirs()
        recover()
    }

    fun blobPath(digest: String): File? {
        val d = digest.trim().lowercase()
        if (!SHA256_REGEX.matches(d)) return null
        val f = File(File(casDir, d.substring(0, 2)), d)
        return f.takeIf { it.isFile }
    }

    fun put(content: ByteArray): String = synchronized(lock) {
        val digest = sha256Hex(content)
        val target = File(File(casDir, digest.substring(0, 2)), digest)
        if (target.isFile) {
            if (sha256Hex(target.readBytes()) == digest) {
                target.setWritable(false, false)
                return@synchronized digest
            }
            target.setWritable(true, false)
            target.delete()
        }
        target.parentFile?.mkdirs()
        val tmp = File("${target.absolutePath}.${System.nanoTime()}.tmp")
        val opId = "put-${System.nanoTime()}"
        appendOp(opId, "put", digest, tmp.absolutePath, target.absolutePath)
        failWriteHook?.invoke("after_journal")

        writeSyncFile(tmp, content)
        failWriteHook?.invoke("after_temp_write")

        tmp.setWritable(false, false)
        failWriteHook?.invoke("before_rename")

        if (!tmp.renameTo(target)) {
            if (target.isFile && sha256Hex(target.readBytes()) == digest) {
                tmp.setWritable(true, false)
                tmp.delete()
                markOp(opId, "committed", "")
                return@synchronized digest
            }
            tmp.setWritable(true, false)
            tmp.delete()
            markOp(opId, "rolled_back", "rename failed")
            error("extkernel: failed to commit CAS blob $digest")
        }
        target.setWritable(false, false)
        failWriteHook?.invoke("before_commit")
        markOp(opId, "committed", "")
        digest
    }

    fun get(digest: String): ByteArray = synchronized(lock) {
        val d = digest.trim().lowercase()
        val target = blobPath(d) ?: error("extkernel: CAS blob not found: $d")
        val data = target.readBytes()
        val actual = sha256Hex(data)
        require(actual == d) { "extkernel: CAS integrity mismatch for $d (got $actual)" }
        data
    }

    fun writeOverride(instanceId: String, relPath: String, content: ByteArray): File = synchronized(lock) {
        val safeInst = sanitizeSegment(instanceId)
        val base = File(overridesDir, safeInst).canonicalFile
        val target = File(base, relPath).canonicalFile
        require(target.path.startsWith(base.path + File.separator)) {
            "extkernel: override path escapes base: $relPath"
        }
        target.parentFile?.mkdirs()
        val tmp = File("${target.absolutePath}.${System.nanoTime()}.tmp")
        val opId = "ovr-${System.nanoTime()}"
        appendOp(opId, "override", "", tmp.absolutePath, target.absolutePath)
        writeSyncFile(tmp, content)
        failWriteHook?.invoke("before_rename")
        if (target.exists()) target.setWritable(true, false)
        if (!tmp.renameTo(target)) {
            tmp.delete()
            markOp(opId, "rolled_back", "rename failed")
            error("extkernel: override rename failed")
        }
        markOp(opId, "committed", "")
        target
    }

    fun readEffective(instanceId: String, relPath: String, fallbackDigest: String): Pair<ByteArray, Boolean> {
        val safeInst = sanitizeSegment(instanceId)
        val base = File(overridesDir, safeInst).canonicalFile
        val target = File(base, relPath).canonicalFile
        require(target.path.startsWith(base.path + File.separator)) {
            "extkernel: override path escapes base: $relPath"
        }
        if (target.isFile) return target.readBytes() to true
        return get(fallbackDigest) to false
    }

    fun recover(): RecoverReport = synchronized(lock) {
        var cleaned = 0
        var rolledBack = 0
        var quarantined = 0
        val journal = loadJournal()
        val ops = journal.optJSONArray("operations") ?: JSONArray()
        var dirty = false
        for (i in 0 until ops.length()) {
            val op = ops.optJSONObject(i) ?: continue
            if (op.optString("status") != "pending") continue
            dirty = true
            val tmpPath = op.optString("tempPath")
            if (tmpPath.isNotEmpty()) {
                val tf = File(tmpPath)
                if (tf.exists()) {
                    tf.setWritable(true, false)
                    if (tf.delete()) cleaned++
                }
            }
            val kind = op.optString("kind")
            val targetPath = op.optString("targetPath")
            val digest = op.optString("digest")
            if (kind == "put" && targetPath.isNotEmpty() && digest.isNotEmpty()) {
                val f = File(targetPath)
                if (f.isFile) {
                    if (sha256Hex(f.readBytes()) == digest) {
                        f.setWritable(false, false)
                        op.put("status", "committed")
                        continue
                    } else {
                        f.setWritable(true, false)
                        f.delete()
                        quarantined++
                    }
                }
            }
            op.put("status", "rolled_back")
            op.put("error", "recovered after interrupted operation")
            rolledBack++
        }
        for (base in listOf(casDir, overridesDir)) {
            if (!base.exists()) continue
            base.walkTopDown().forEach { f ->
                if (f.isFile && f.name.endsWith(".tmp")) {
                    f.setWritable(true, false)
                    if (f.delete()) cleaned++
                }
            }
        }
        if (dirty) {
            saveJournal(journal)
        }
        RecoverReport(cleaned, rolledBack, quarantined)
    }

    fun verifyAll() {
        synchronized(lock) {
            if (!casDir.exists()) return
            casDir.walkTopDown().filter { it.isFile }.forEach { f ->
                require(SHA256_REGEX.matches(f.name)) { "extkernel: unexpected CAS file ${f.name}" }
                val actual = sha256Hex(f.readBytes())
                require(actual == f.name) { "extkernel: corrupt CAS blob ${f.name}" }
            }
        }
    }

    fun gc(liveDigests: Set<String>): Int = synchronized(lock) {
        val norm = liveDigests.map { it.trim().lowercase() }.toSet()
        var removed = 0
        casDir.walkTopDown().filter { it.isFile }.forEach { f ->
            if (!norm.contains(f.name.lowercase())) {
                f.setWritable(true, false)
                if (f.delete()) removed++
            }
        }
        removed
    }

    private fun loadJournal(): JSONObject {
        if (!journalFile.isFile) return JSONObject().put("version", 1).put("operations", JSONArray())
        return runCatching { JSONObject(journalFile.readText()) }
            .getOrElse { JSONObject().put("version", 1).put("operations", JSONArray()) }
    }

    private fun saveJournal(journal: JSONObject) {
        val ops = journal.optJSONArray("operations") ?: JSONArray()
        if (ops.length() > 128) {
            val trimmed = JSONArray()
            for (i in (ops.length() - 128) until ops.length()) {
                trimmed.put(ops.get(i))
            }
            journal.put("operations", trimmed)
        }
        val tmp = File("${journalFile.absolutePath}.${System.nanoTime()}.tmp")
        writeSyncFile(tmp, journal.toString(2).toByteArray(Charsets.UTF_8))
        if (!tmp.renameTo(journalFile)) {
            journalFile.writeText(journal.toString(2), Charsets.UTF_8)
            tmp.delete()
        }
    }

    private fun appendOp(id: String, kind: String, digest: String, tempPath: String, targetPath: String) {
        val j = loadJournal()
        val ops = j.optJSONArray("operations") ?: JSONArray().also { j.put("operations", it) }
        ops.put(
            JSONObject()
                .put("id", id)
                .put("kind", kind)
                .put("digest", digest)
                .put("tempPath", tempPath)
                .put("targetPath", targetPath)
                .put("status", "pending")
                .put("startedAt", System.currentTimeMillis() / 1000)
        )
        saveJournal(j)
    }

    private fun markOp(id: String, status: String, error: String) {
        val j = loadJournal()
        val ops = j.optJSONArray("operations") ?: return
        for (i in 0 until ops.length()) {
            val op = ops.optJSONObject(i) ?: continue
            if (op.optString("id") == id) {
                op.put("status", status)
                op.put("error", error)
                break
            }
        }
        saveJournal(j)
    }

    private fun writeSyncFile(file: File, bytes: ByteArray) {
        FileOutputStream(file).use { fos ->
            fos.write(bytes)
            fos.fd.sync()
        }
    }

    private fun sanitizeSegment(seg: String): String {
        val s = seg.trim()
        require(s.isNotEmpty() && s != "." && s != ".." && s.none { it in "/\\:*?\"<>|" }) {
            "extkernel: invalid path segment: $seg"
        }
        return s
    }

    companion object {
        private val SHA256_REGEX = Regex("^[0-9a-f]{64}$")

        fun sha256Hex(bytes: ByteArray): String {
            val digest = MessageDigest.getInstance("SHA-256").digest(bytes)
            return buildString(digest.size * 2) {
                for (b in digest) {
                    val v = b.toInt() and 0xff
                    append("0123456789abcdef"[v ushr 4])
                    append("0123456789abcdef"[v and 0x0f])
                }
            }
        }
    }
}
