package com.yunget.app.data.collection

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.util.UUID

/**
 * 云取清单本地持久化仓库（3.0 M5）。
 *
 * 将 `List<CollectionEngine.Collection>` 原子写入 `filesDir/collections/collections.json`，
 * 并保存最近一次整理撤销日志，确保跨页与重启后状态一致。
 */
class CollectionRepository(private val baseDir: File) {

    constructor(context: Context) : this(File(context.applicationContext.filesDir, "collections"))

    private val storeFile: File = File(baseDir, "collections.json")
    private val journalFile: File = File(baseDir, "undo_journals.json")

    companion object {
        private val lock = Any()
    }

    fun list(): List<CollectionEngine.Collection> = synchronized(lock) {
        readCollectionsLocked()
    }

    fun get(id: String): CollectionEngine.Collection? = synchronized(lock) {
        readCollectionsLocked().firstOrNull { it.id == id }
    }

    fun upsert(collection: CollectionEngine.Collection) {
        synchronized(lock) {
            val current = readCollectionsLocked().toMutableList()
            val updated = collection.copy(updatedAt = System.currentTimeMillis())
            val idx = current.indexOfFirst { it.id == updated.id }
            if (idx >= 0) {
                current[idx] = updated
            } else {
                current.add(0, updated)
            }
            writeCollectionsLocked(current)
        }
    }

    fun delete(id: String): Boolean = synchronized(lock) {
        val current = readCollectionsLocked().toMutableList()
        val removed = current.removeAll { it.id == id }
        if (removed) {
            writeCollectionsLocked(current)
            val journals = readJournalsLocked().toMutableMap()
            if (journals.remove(id) != null) {
                writeJournalsLocked(journals)
            }
        }
        removed
    }

    fun createFromTemplate(
        template: CollectionEngine.Collection,
        name: String,
        targetDir: String = "",
    ): CollectionEngine.Collection {
        val now = System.currentTimeMillis()
        val cleanName = name.trim().ifEmpty { template.name }
        val created = template.copy(
            id = "col-${UUID.randomUUID().toString().take(8)}",
            name = cleanName,
            targetDir = targetDir.trim(),
            items = emptyList(),
            createdAt = now,
            updatedAt = now,
        )
        upsert(created)
        return created
    }

    fun exportManifestJson(
        collection: CollectionEngine.Collection,
        stripSensitive: Boolean = true,
    ): String {
        val target = if (stripSensitive) CollectionEngine.stripSensitiveForExport(collection) else collection
        return encodeCollection(target).toString(2)
    }

    fun importManifestJson(json: String): Result<Pair<CollectionEngine.Collection, Int>> = runCatching {
        val raw = json.trim()
        require(raw.isNotEmpty()) { "清单内容为空" }
        val obj = JSONObject(raw)
        val colObj = obj.optJSONObject("collection") ?: obj
        val parsed = decodeCollection(colObj)
        require(parsed.name.isNotBlank() || parsed.items.isNotEmpty()) { "未识别到有效清单字段" }
        val sanitized = CollectionEngine.stripSensitiveForExport(parsed).let { col ->
            col.copy(
                id = col.id.ifBlank { "col-${UUID.randomUUID().toString().take(8)}" },
                name = col.name.ifBlank { "导入的清单" },
            )
        }
        synchronized(lock) {
            val current = readCollectionsLocked().toMutableList()
            val idx = current.indexOfFirst { it.id == sanitized.id }
            val existing = if (idx >= 0) current[idx] else null
            val (merged, added) = CollectionEngine.mergeIdempotent(existing, sanitized)
            val saved = if (existing == null) {
                merged.copy(updatedAt = System.currentTimeMillis())
            } else {
                merged
            }
            if (idx >= 0) {
                current[idx] = saved
            } else {
                current.add(0, saved)
            }
            writeCollectionsLocked(current)
            saved to added
        }
    }

    fun saveUndoJournal(collectionId: String, journal: CollectionEngine.OrganizeUndoJournal) {
        synchronized(lock) {
            val map = readJournalsLocked().toMutableMap()
            map[collectionId] = journal
            writeJournalsLocked(map)
        }
    }

    fun getUndoJournal(collectionId: String): CollectionEngine.OrganizeUndoJournal? = synchronized(lock) {
        readJournalsLocked()[collectionId]
    }

    fun clearUndoJournal(collectionId: String) {
        synchronized(lock) {
            val map = readJournalsLocked().toMutableMap()
            if (map.remove(collectionId) != null) {
                writeJournalsLocked(map)
            }
        }
    }

    private fun readCollectionsLocked(): List<CollectionEngine.Collection> {
        if (!storeFile.isFile) return emptyList()
        return runCatching {
            val arr = JSONArray(storeFile.readText(Charsets.UTF_8))
            buildList {
                for (i in 0 until arr.length()) {
                    val obj = arr.optJSONObject(i) ?: continue
                    add(decodeCollection(obj))
                }
            }
        }.getOrDefault(emptyList())
    }

    private fun writeCollectionsLocked(list: List<CollectionEngine.Collection>) {
        val arr = JSONArray()
        list.forEach { arr.put(encodeCollection(it)) }
        atomicWrite(storeFile, arr.toString(2))
    }

    private fun readJournalsLocked(): Map<String, CollectionEngine.OrganizeUndoJournal> {
        if (!journalFile.isFile) return emptyMap()
        return runCatching {
            val root = JSONObject(journalFile.readText(Charsets.UTF_8))
            val out = LinkedHashMap<String, CollectionEngine.OrganizeUndoJournal>()
            val keys = root.keys()
            while (keys.hasNext()) {
                val id = keys.next()
                val obj = root.optJSONObject(id) ?: continue
                val movesArr = obj.optJSONArray("completed") ?: JSONArray()
                val moves = buildList {
                    for (i in 0 until movesArr.length()) {
                        val m = movesArr.optJSONObject(i) ?: continue
                        val fromPath = m.optString("from")
                        val toPath = m.optString("to")
                        if (fromPath.isNotBlank() && toPath.isNotBlank()) {
                            add(
                                CollectionEngine.OrganizeMove(
                                    itemId = m.optString("itemId"),
                                    from = File(fromPath),
                                    to = File(toPath),
                                    conflict = m.optString("conflict"),
                                )
                            )
                        }
                    }
                }
                if (moves.isNotEmpty()) {
                    out[id] = CollectionEngine.OrganizeUndoJournal(
                        createdAt = obj.optLong("createdAt", 0L),
                        completed = moves,
                    )
                }
            }
            out
        }.getOrDefault(emptyMap())
    }

    private fun writeJournalsLocked(map: Map<String, CollectionEngine.OrganizeUndoJournal>) {
        val root = JSONObject()
        map.forEach { (id, j) ->
            val movesArr = JSONArray()
            j.completed.forEach { m ->
                movesArr.put(
                    JSONObject()
                        .put("itemId", m.itemId)
                        .put("from", m.from.absolutePath)
                        .put("to", m.to.absolutePath)
                        .put("conflict", m.conflict)
                )
            }
            root.put(
                id,
                JSONObject()
                    .put("createdAt", j.createdAt)
                    .put("completed", movesArr)
            )
        }
        atomicWrite(journalFile, root.toString(2))
    }

    private fun atomicWrite(target: File, content: String) {
        target.parentFile?.mkdirs()
        val tmp = File(target.parentFile, "${target.name}.${System.nanoTime()}.tmp")
        FileOutputStream(tmp).use { fos ->
            fos.write(content.toByteArray(Charsets.UTF_8))
            fos.flush()
            runCatching { fos.fd.sync() }
        }
        if (!tmp.renameTo(target)) {
            target.delete()
            check(tmp.renameTo(target)) { "保存清单文件失败：${target.name}" }
        }
    }

    private fun encodeCollection(c: CollectionEngine.Collection): JSONObject {
        val itemsArr = JSONArray()
        c.items.forEach { it ->
            itemsArr.put(
                JSONObject()
                    .put("id", it.id)
                    .put("sourceUrl", it.sourceUrl)
                    .put("providerId", it.providerId)
                    .put("remoteFileId", it.remoteFileId)
                    .put("remoteVersion", it.remoteVersion)
                    .put("fileName", it.fileName)
                    .put("relativeDir", it.relativeDir)
                    .put("expectedSize", it.expectedSize)
                    .put("expectedSha256", it.expectedSha256)
                    .put("localState", it.localState.name)
                    .put("localPath", it.localPath)
                    .put("lastError", it.lastError)
                    .put("lastVerifiedAt", it.lastVerifiedAt)
            )
        }
        return JSONObject()
            .put("schemaVersion", c.schemaVersion)
            .put("id", c.id)
            .put("name", c.name)
            .put("template", c.template)
            .put("targetDir", c.targetDir)
            .put("sourceFeedUrl", c.sourceFeedUrl)
            .put(
                "organizeRule",
                JSONObject()
                    .put("mode", c.organizeRule.mode.name)
                    .put("prefix", c.organizeRule.prefix)
                    .put("suffix", c.organizeRule.suffix)
                    .put("numberingPrefix", c.organizeRule.numberingPrefix)
            )
            .put(
                "watchPolicy",
                JSONObject()
                    .put("enabled", c.watchPolicy.enabled)
                    .put("intervalMinutes", c.watchPolicy.intervalMinutes)
                    .put("wifiOnly", c.watchPolicy.wifiOnly)
                    .put("chargingOnly", c.watchPolicy.chargingOnly)
                    .put("minBatteryPercent", c.watchPolicy.minBatteryPercent)
                    .put("allowedStartHour", c.watchPolicy.allowedStartHour)
                    .put("allowedEndHour", c.watchPolicy.allowedEndHour)
                    .put("minFreeDiskBytes", c.watchPolicy.minFreeDiskBytes)
                    .put("lastCheckedAt", c.watchPolicy.lastCheckedAt)
                    .put("deferredReason", c.watchPolicy.deferredReason)
            )
            .put("items", itemsArr)
            .put("createdAt", c.createdAt)
            .put("updatedAt", c.updatedAt)
    }

    private fun decodeCollection(obj: JSONObject): CollectionEngine.Collection {
        val ruleObj = obj.optJSONObject("organizeRule")
        val mode = ruleObj?.optString("mode")
            ?.let { name -> CollectionEngine.OrganizeMode.entries.firstOrNull { it.name == name } }
            ?: CollectionEngine.OrganizeMode.KEEP_ORIGINAL
        val rule = CollectionEngine.OrganizeRule(
            mode = mode,
            prefix = ruleObj?.optString("prefix").orEmpty(),
            suffix = ruleObj?.optString("suffix").orEmpty(),
            numberingPrefix = ruleObj?.optBoolean("numberingPrefix", false) ?: false,
        )

        val watchObj = obj.optJSONObject("watchPolicy")
        val watch = CollectionEngine.WatchSchedulePolicy(
            enabled = watchObj?.optBoolean("enabled", false) ?: false,
            intervalMinutes = watchObj?.optInt("intervalMinutes", 1440) ?: 1440,
            wifiOnly = watchObj?.optBoolean("wifiOnly", true) ?: true,
            chargingOnly = watchObj?.optBoolean("chargingOnly", false) ?: false,
            minBatteryPercent = watchObj?.optInt("minBatteryPercent", 20) ?: 20,
            allowedStartHour = watchObj?.optInt("allowedStartHour", 0) ?: 0,
            allowedEndHour = watchObj?.optInt("allowedEndHour", 0) ?: 0,
            minFreeDiskBytes = watchObj?.optLong("minFreeDiskBytes", 1L * 1024 * 1024 * 1024)
                ?: (1L * 1024 * 1024 * 1024),
            lastCheckedAt = watchObj?.optLong("lastCheckedAt", 0L) ?: 0L,
            deferredReason = watchObj?.optString("deferredReason").orEmpty(),
        )

        val itemsArr = obj.optJSONArray("items") ?: JSONArray()
        val items = buildList {
            for (i in 0 until itemsArr.length()) {
                val it = itemsArr.optJSONObject(i) ?: continue
                val state = it.optString("localState")
                    .let { name -> CollectionEngine.ItemLocalState.entries.firstOrNull { s -> s.name == name } }
                    ?: CollectionEngine.ItemLocalState.MISSING
                val fileName = it.optString("fileName")
                val sourceUrl = it.optString("sourceUrl")
                if (fileName.isBlank() && sourceUrl.isBlank()) continue
                add(
                    CollectionEngine.CollectionItem(
                        id = it.optString("id").ifBlank { "item-${UUID.randomUUID().toString().take(8)}" },
                        sourceUrl = sourceUrl,
                        providerId = it.optString("providerId"),
                        remoteFileId = it.optString("remoteFileId"),
                        remoteVersion = it.optString("remoteVersion"),
                        fileName = fileName.ifBlank { sourceUrl.substringAfterLast('/').substringBefore('?').ifBlank { "file" } },
                        relativeDir = it.optString("relativeDir"),
                        expectedSize = it.optLong("expectedSize", -1L),
                        expectedSha256 = it.optString("expectedSha256"),
                        localState = state,
                        localPath = it.optString("localPath"),
                        lastError = it.optString("lastError"),
                        lastVerifiedAt = it.optLong("lastVerifiedAt", 0L),
                    )
                )
            }
        }

        val now = System.currentTimeMillis()
        return CollectionEngine.Collection(
            schemaVersion = obj.optInt("schemaVersion", 1),
            id = obj.optString("id").ifBlank { "col-${UUID.randomUUID().toString().take(8)}" },
            name = obj.optString("name"),
            template = obj.optString("template"),
            targetDir = obj.optString("targetDir"),
            sourceFeedUrl = obj.optString("sourceFeedUrl"),
            organizeRule = rule,
            watchPolicy = watch,
            items = items,
            createdAt = obj.optLong("createdAt", now),
            updatedAt = obj.optLong("updatedAt", now),
        )
    }
}
