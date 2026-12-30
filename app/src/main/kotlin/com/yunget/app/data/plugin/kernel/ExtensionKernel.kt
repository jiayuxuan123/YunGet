package com.yunget.app.data.plugin.kernel

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.util.concurrent.ConcurrentHashMap

/**
 * 冷启动安全模式闸门（Android）：检测到 `safe_mode.flag` 时跳过所有插件自动装载。
 */
object SafeModeGate {
    const val FLAG_FILE = "safe_mode.flag"

    fun isActive(filesDir: File): Boolean = File(filesDir, FLAG_FILE).isFile

    fun isActive(context: Context): Boolean = isActive(context.filesDir)

    fun readReason(filesDir: File): String? {
        val f = File(filesDir, FLAG_FILE)
        if (!f.isFile) return null
        return runCatching { f.readText(Charsets.UTF_8).trim().ifEmpty { "flag:safe_mode.flag" } }.getOrNull()
    }

    fun enable(filesDir: File, reason: String) {
        filesDir.mkdirs()
        File(filesDir, FLAG_FILE).writeText(reason.trim().ifEmpty { "manual" }, Charsets.UTF_8)
    }

    fun clear(filesDir: File) {
        File(filesDir, FLAG_FILE).delete()
    }
}

enum class FiberState {
    IDLE, ACTIVATING, ACTIVE, DEACTIVATING, FAILED, QUARANTINED
}

class ActivationContext {
    private val effects = ArrayList<Pair<String, () -> Unit>>()

    fun registerEffect(name: String, undo: () -> Unit) {
        synchronized(effects) {
            effects.add(name to undo)
        }
    }

    internal fun unwindLifo(): List<String> {
        val snapshot = synchronized(effects) {
            val copy = effects.toList()
            effects.clear()
            copy
        }
        val errors = ArrayList<String>()
        for (i in snapshot.lastIndex downTo 0) {
            runCatching { snapshot[i].second.invoke() }
                .onFailure { errors.add("undo ${snapshot[i].first}: ${it.message}") }
        }
        return errors
    }
}

data class FiberSpec(
    val id: String,
    val activationEvents: List<String>,
    val activate: (ActivationContext) -> Unit,
)

class FiberRuntime(@Volatile var safeMode: Boolean = false) {
    private class Managed(
        val spec: FiberSpec,
        var state: FiberState = FiberState.IDLE,
        var lastError: String = "",
        var ctx: ActivationContext? = null,
    )

    private val fibers = ConcurrentHashMap<String, Managed>()

    fun register(spec: FiberSpec) {
        fibers[spec.id.trim()] = Managed(spec)
    }

    fun state(id: String): FiberState = fibers[id.trim()]?.state ?: FiberState.IDLE

    fun activate(id: String): Result<Unit> = runCatching {
        if (safeMode) error("safe mode active: refusing to activate $id")
        val f = fibers[id.trim()] ?: error("unknown fiber: $id")
        synchronized(f) {
            if (f.state == FiberState.ACTIVE) return@runCatching
            if (f.state == FiberState.QUARANTINED) error("fiber $id is quarantined")
            f.state = FiberState.ACTIVATING
            val act = ActivationContext()
            try {
                f.spec.activate(act)
                f.state = FiberState.ACTIVE
                f.lastError = ""
                f.ctx = act
            } catch (t: Throwable) {
                act.unwindLifo()
                f.state = FiberState.FAILED
                f.lastError = t.message ?: t.javaClass.simpleName
                f.ctx = null
                throw t
            }
        }
    }

    fun deactivate(id: String) {
        val f = fibers[id.trim()] ?: return
        val act = synchronized(f) {
            if (f.state != FiberState.ACTIVE) return
            f.state = FiberState.DEACTIVATING
            val prev = f.ctx
            f.ctx = null
            prev
        }
        act?.unwindLifo()
        synchronized(f) { f.state = FiberState.IDLE }
    }

    fun emitEvent(event: String): List<String> {
        if (safeMode || event.isBlank()) return emptyList()
        val activated = ArrayList<String>()
        for ((id, f) in fibers) {
            if (f.state != FiberState.IDLE) continue
            val matches = f.spec.activationEvents.any { pat ->
                pat == "*" || pat == event || (pat.endsWith(":*") && event.startsWith(pat.removeSuffix("*")))
            }
            if (matches && activate(id).isSuccess) {
                activated.add(id)
            }
        }
        return activated
    }
}

enum class ExtensionOrigin(val id: String) {
    USER("user"),
    PACK("pack"),
    AUTO_DEP("auto_dep"),
}

data class ExtensionEntryV3(
    val id: String,
    val name: String,
    val version: String,
    val level: String,
    val origin: ExtensionOrigin,
    val digestSha256: String,
    val enabled: Boolean = true,
    val dependencies: List<String> = emptyList(),
)

data class PackLockEntryV2(
    val id: String,
    val name: String = "",
    val version: String,
    val level: String = "js",
    val sha256: String,
    val payload: ByteArray? = null,
    val manualDownloadUrl: String = "",
    val dependencies: List<String> = emptyList(),
    val optional: Boolean = false,
)

data class PackDiffV2(
    val packId: String,
    val fromVersion: String,
    val toVersion: String,
    val toAdd: List<String>,
    val toUpgrade: List<String>,
    val toRemove: List<String>,
    val skippedUnlinked: List<String>,
    val manualRequired: List<String>,
)

data class PendingManualDownload(
    val packId: String,
    val pluginId: String,
    val version: String,
    val manualUrl: String,
    val sha256: String,
)

data class PostUpgradeNotice(
    val packId: String,
    val fromVersion: String,
    val toVersion: String,
    val message: String,
)

/**
 * 统一扩展注册表与整合包事务引擎（与桌面端 `.ygpack v2` 对齐）。
 */
class PackRegistryV2(
    private val rootDir: File,
    private val cas: CasStore,
    private val revocations: RevocationStore? = null,
) {
    private val lock = Any()
    private val entries = LinkedHashMap<String, ExtensionEntryV3>()
    private val packVersions = LinkedHashMap<String, String>()
    private val packMembers = LinkedHashMap<String, List<String>>()
    private val packUnlinks = LinkedHashMap<String, MutableSet<String>>()
    private val pendingManual = ArrayList<PendingManualDownload>()
    private val notices = ArrayList<PostUpgradeNotice>()
    private val stateFile = File(rootDir, "extension_registry_v3.json")

    init {
        rootDir.mkdirs()
        load()
    }

    fun entries(): Map<String, ExtensionEntryV3> = synchronized(lock) { LinkedHashMap(entries) }
    fun pendingManualDownloads(): List<PendingManualDownload> = synchronized(lock) { pendingManual.toList() }
    fun postUpgradeNotices(): List<PostUpgradeNotice> = synchronized(lock) { notices.toList() }

    fun upsertUserEntry(entry: ExtensionEntryV3) = synchronized(lock) {
        entries[entry.id] = entry
        save()
    }

    fun unlinkFromPack(packId: String, pluginId: String) = synchronized(lock) {
        packUnlinks.getOrPut(packId) { LinkedHashSet() }.add(pluginId)
        val existing = entries[pluginId]
        if (existing != null && existing.origin == ExtensionOrigin.PACK) {
            entries[pluginId] = existing.copy(origin = ExtensionOrigin.USER)
        }
        save()
    }

    fun computePackDiff(packId: String, toVersion: String, lockEntries: List<PackLockEntryV2>): PackDiffV2 = synchronized(lock) {
        val unlinked = packUnlinks[packId].orEmpty()
        val targetIds = lockEntries.map { it.id }.toSet()
        val toAdd = ArrayList<String>()
        val toUpgrade = ArrayList<String>()
        val toRemove = ArrayList<String>()
        val skippedUnlinked = ArrayList<String>()
        val manualRequired = ArrayList<String>()
        for (e in lockEntries) {
            if (unlinked.contains(e.id)) {
                skippedUnlinked.add(e.id)
                continue
            }
            if (e.manualDownloadUrl.isNotEmpty() && e.payload == null) {
                manualRequired.add(e.id)
            }
            val existing = entries[e.id]
            if (existing == null) toAdd.add(e.id)
            else if (existing.version != e.version || existing.digestSha256 != e.sha256.lowercase()) {
                toUpgrade.add(e.id)
            }
        }
        for (oldId in packMembers[packId].orEmpty()) {
            if (!targetIds.contains(oldId) && !unlinked.contains(oldId)) {
                toRemove.add(oldId)
            }
        }
        PackDiffV2(packId, packVersions[packId].orEmpty(), toVersion, toAdd.sorted(), toUpgrade.sorted(), toRemove.sorted(), skippedUnlinked.sorted(), manualRequired.sorted())
    }

    fun installTransactional(
        packId: String,
        toVersion: String,
        keyId: String,
        lockEntries: List<PackLockEntryV2>,
        upgradeNotice: String = "",
        isCancelled: () -> Boolean = { false },
    ): Result<PackDiffV2> = runCatching {
        val diff = computePackDiff(packId, toVersion, lockEntries)
        val unlinked = synchronized(lock) { packUnlinks[packId]?.toSet().orEmpty() }
        val staged = ArrayList<ExtensionEntryV3>()
        val newPending = ArrayList<PendingManualDownload>()
        val members = ArrayList<String>()

        for (e in lockEntries) {
            check(!isCancelled()) { "pack install cancelled (rolled back)" }
            if (revocations != null) {
                val dec = revocations.checkAllowed(e.id, keyId, e.sha256)
                if (dec is GrantDecision.Deny) error("blocked by revocation: ${dec.reason}")
            }
            if (unlinked.contains(e.id)) continue
            val payload = e.payload
            if (payload == null) {
                if (e.manualDownloadUrl.isNotEmpty()) {
                    newPending.add(PendingManualDownload(packId, e.id, e.version, e.manualDownloadUrl, e.sha256))
                    continue
                }
                error("missing payload for ${e.id}")
            }
            val actual = CasStore.sha256Hex(payload)
            require(actual.equals(e.sha256, ignoreCase = true)) {
                "sha256 mismatch for ${e.id}: want ${e.sha256} got $actual"
            }
            val digest = cas.put(payload)
            staged.add(
                ExtensionEntryV3(
                    id = e.id,
                    name = e.name.ifBlank { e.id },
                    version = e.version,
                    level = e.level,
                    origin = if (e.optional) ExtensionOrigin.AUTO_DEP else ExtensionOrigin.PACK,
                    digestSha256 = digest,
                    dependencies = e.dependencies,
                )
            )
            members.add(e.id)
        }
        check(!isCancelled()) { "pack install cancelled before commit (rolled back)" }

        synchronized(lock) {
            val fromVer = packVersions[packId].orEmpty()
            for (remId in diff.toRemove) {
                val existing = entries[remId]
                if (existing != null && existing.origin != ExtensionOrigin.USER) {
                    entries.remove(remId)
                }
            }
            for (s in staged) entries[s.id] = s
            packVersions[packId] = toVersion
            packMembers[packId] = members
            pendingManual.removeAll { it.packId == packId }
            pendingManual.addAll(newPending)
            if (upgradeNotice.isNotBlank()) {
                notices.add(PostUpgradeNotice(packId, fromVer, toVersion, upgradeNotice.trim()))
            }
            save()
        }
        diff
    }

    fun findOrphanAutoDeps(): List<String> = synchronized(lock) {
        val referenced = HashSet<String>()
        for (e in entries.values) {
            if (e.origin == ExtensionOrigin.AUTO_DEP) continue
            referenced.addAll(e.dependencies)
        }
        entries.values
            .filter { it.origin == ExtensionOrigin.AUTO_DEP && !referenced.contains(it.id) }
            .map { it.id }
            .sorted()
    }

    fun pruneOrphanAutoDeps(): List<String> = synchronized(lock) {
        val orphans = findOrphanAutoDeps()
        if (orphans.isNotEmpty()) {
            orphans.forEach { entries.remove(it) }
            save()
        }
        orphans
    }

    private fun save() {
        val root = JSONObject().put("version", 3)
        val entriesObj = JSONObject()
        for ((k, v) in entries) {
            entriesObj.put(
                k,
                JSONObject()
                    .put("id", v.id)
                    .put("name", v.name)
                    .put("version", v.version)
                    .put("level", v.level)
                    .put("origin", v.origin.id)
                    .put("digestSha256", v.digestSha256)
                    .put("enabled", v.enabled)
                    .put("dependencies", JSONArray(v.dependencies))
            )
        }
        root.put("extension_entries", entriesObj)
        val tmp = File("${stateFile.absolutePath}.${System.nanoTime()}.tmp")
        tmp.writeText(root.toString(2), Charsets.UTF_8)
        if (!tmp.renameTo(stateFile)) {
            stateFile.writeText(root.toString(2), Charsets.UTF_8)
            tmp.delete()
        }
    }

    private fun load() {
        if (!stateFile.isFile) return
        runCatching {
            val root = JSONObject(stateFile.readText(Charsets.UTF_8))
            val obj = root.optJSONObject("extension_entries") ?: return@runCatching
            obj.keys().forEach { k ->
                val e = obj.optJSONObject(k) ?: return@forEach
                val origin = ExtensionOrigin.entries.firstOrNull { it.id == e.optString("origin") } ?: ExtensionOrigin.USER
                val deps = e.optJSONArray("dependencies")?.let { arr ->
                    List(arr.length()) { arr.optString(it) }
                }.orEmpty()
                entries[k] = ExtensionEntryV3(
                    id = e.optString("id", k),
                    name = e.optString("name", k),
                    version = e.optString("version"),
                    level = e.optString("level", "js"),
                    origin = origin,
                    digestSha256 = e.optString("digestSha256"),
                    enabled = e.optBoolean("enabled", true),
                    dependencies = deps,
                )
            }
        }
    }
}
