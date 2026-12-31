package com.yunget.app.data.plugin

import android.content.Context
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayInputStream
import java.io.File
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest
import java.util.zip.ZipInputStream

/**
 * Android 跨平台 `.ygpack` 整合包智能子集导入器（复用标准 ZIP + SHA-256 锁定 + Ed25519 验签）。
 *
 * 规则（护栏 #6）：
 * - 校验 `lock.json` 中每条插件的 SHA-256；篡改即中止。
 * - 自动过滤仅限 Windows 的原生引擎/DLL 条目，仅导入标记含 `android`（或未限定平台）的 JS 插件。
 * - 支持导入前回滚记录，遇到校验或写入异常不污染已装插件。
 */
class ModpackManager(private val context: Context) {

    data class ModpackPreview(
        val id: String,
        val name: String,
        val version: String,
        val author: String,
        val trustTier: String,
        val compatiblePlugins: List<LockedPluginItem>,
        val skippedWindowsOnly: List<String>,
        val signaturePresent: Boolean,
        val signatureValid: Boolean = false,
    )

    data class LockedPluginItem(
        val id: String,
        val name: String = id,
        val version: String,
        val entryFile: String,
        val sha256: String,
        val content: String,
        val capabilities: List<String> = emptyList(),
    )

    data class ImportSummary(
        val packId: String,
        val packName: String,
        val installedIds: List<String>,
        val skippedWindowsOnly: List<String>,
    )

    fun inspectArchive(stream: InputStream): Result<ModpackPreview> = Companion.inspectArchive(stream)

    /** 导入已校验通过的整合包中全部 Android 兼容子集；若中途失败则回滚本次新装与覆盖项。 */
    suspend fun installCompatibleSubset(preview: ModpackPreview): Result<ImportSummary> = withContext(Dispatchers.IO) {
        runCatching {
        val repo = PluginRepository(context)
        val grantStore = PluginGrantStore(context)
        val existingIds = repo.installedNow().map { it.id }.toSet()
        val prevGrants = existingIds.associateWith { grantStore.approvedOptInGrants(it) }
        val addedIds = ArrayList<String>()
        val updatedIds = ArrayList<String>()
        val installed = ArrayList<String>()
        try {
            for (item in preview.compatiblePlugins) {
                val existed = item.id in existingIds
                val isOfficialSigned = preview.signatureValid && preview.trustTier.equals("official", ignoreCase = true)
                val scriptPerms = runCatching {
                    PluginIds.stringListField(PluginIds.requiresBody(item.content), "permissions")
                }.getOrDefault(emptyList())
                val mergedPerms = (item.capabilities + scriptPerms)
                    .map { it.trim().lowercase() }
                    .filter { it.isNotEmpty() }
                    .distinct()
                if (isOfficialSigned) {
                    repo.installMarketPlugin(
                        id = item.id,
                        name = item.name,
                        version = item.version,
                        script = item.content,
                        sha256 = item.sha256,
                        sourceId = "modpack:${preview.id}",
                        sourceUri = "modpack://${preview.id}/${item.entryFile}",
                        trustLevel = com.yunget.app.data.db.PluginInstalledEntity.TRUST_OFFICIAL,
                        declaredPermissions = mergedPerms.joinToString(","),
                    ).getOrThrow()
                } else {
                    repo.installFromText(item.content, "${item.id}.js").getOrThrow()
                }
                if (existed) updatedIds.add(item.id) else addedIds.add(item.id)
                // 仅官方验签整合包自动继承白名单内扩展能力（含 lock.json 与脚本内 requires 声明）；未签名包严格遵守最小权限
                if (isOfficialSigned && mergedPerms.isNotEmpty()) {
                    val optIns = mergedPerms
                        .mapNotNull { PluginGrantStore.parseCapability(it) }
                        .filter { it in PluginGrantStore.OPT_IN_CAPABILITIES }
                        .toSet()
                    if (optIns.isNotEmpty()) {
                        grantStore.setApprovedOptInGrants(item.id, grantStore.approvedOptInGrants(item.id) + optIns)
                    }
                }
                installed.add(item.id)
            }
            ImportSummary(
                packId = preview.id,
                packName = preview.name,
                installedIds = installed,
                skippedWindowsOnly = preview.skippedWindowsOnly,
            )
        } catch (t: Throwable) {
            for (id in addedIds) {
                runCatching { repo.uninstall(id) }
                runCatching { grantStore.purge(id) }
            }
            for (id in updatedIds) {
                runCatching { repo.rollbackToPrevious(id) }
                runCatching {
                    grantStore.setApprovedOptInGrants(id, prevGrants[id].orEmpty())
                }
            }
            throw t
        }
        }
    }

    companion object {
        private const val OFFICIAL_MODPACK_PUB_KEY_PEM =
            "-----BEGIN PUBLIC KEY-----\n" +
                "MCowBQYDK2VwAyEAreoDyAm377RaS2C91NsidyEFwLO8KDjvW3WLkRx7DqE=\n" +
                "-----END PUBLIC KEY-----"

        private const val MAX_ENTRY_BYTES = 8 * 1024 * 1024
        private const val MAX_TOTAL_BYTES = 64L * 1024L * 1024L
        private const val MAX_ENTRY_COUNT = 512

        private fun readBoundedBytes(stream: InputStream, maxBytes: Int, entryName: String): ByteArray {
            val out = java.io.ByteArrayOutputStream()
            val buf = ByteArray(16 * 1024)
            var total = 0
            while (true) {
                val n = stream.read(buf)
                if (n < 0) break
                total += n
                require(total <= maxBytes) { "整合包条目过大：$entryName" }
                out.write(buf, 0, n)
            }
            return out.toByteArray()
        }

        fun inspectArchive(stream: InputStream): Result<ModpackPreview> = runCatching {
            val entries = LinkedHashMap<String, ByteArray>()
            var totalUncompressed = 0L
            ZipInputStream(stream).use { zis ->
                while (true) {
                    val entry = zis.nextEntry ?: break
                    require(entries.size < MAX_ENTRY_COUNT) { "整合包条目数量超限" }
                    val name = entry.name
                    require(!name.contains("..") && !name.startsWith("/") && !name.startsWith("\\")) {
                        "非法整合包路径：$name"
                    }
                    if (!entry.isDirectory) {
                        val bytes = readBoundedBytes(zis, MAX_ENTRY_BYTES, name)
                        totalUncompressed += bytes.size
                        require(totalUncompressed <= MAX_TOTAL_BYTES) { "整合包解压总体积超出 64 MiB 限制" }
                        entries[name] = bytes
                    }
                    zis.closeEntry()
                }
            }
            val manifestBytes = entries["manifest.json"] ?: error("整合包缺少 manifest.json")
            val lockBytes = entries["lock.json"] ?: error("整合包缺少 lock.json")
            val manifest = JSONObject(String(manifestBytes, Charsets.UTF_8))
            val lock = JSONObject(String(lockBytes, Charsets.UTF_8))

            val packId = manifest.getString("id")
            val packVersion = manifest.getString("version")
            require(lock.optString("packId") == packId && lock.optString("packVersion") == packVersion) {
                "lock.json 与 manifest.json 版本标识不一致"
            }

            val signatureStr = manifest.optString("signature").trim()
            val signaturePresent = signatureStr.isNotEmpty()
            val signatureValid = if (signaturePresent) {
                PluginSignature.verify(lockBytes, signatureStr, OFFICIAL_MODPACK_PUB_KEY_PEM)
            } else {
                false
            }
            val rawTrustTier = manifest.optString("trustTier", "community").trim()
            if (rawTrustTier.equals("official", ignoreCase = true) && !signatureValid) {
                error("官方整合包缺少有效的 Ed25519 签名或签名验证未通过（可能被篡改）")
            }
            val effectiveTrustTier = if (!signatureValid && rawTrustTier.equals("verified", ignoreCase = true)) {
                "community"
            } else {
                rawTrustTier
            }

            val arr = lock.optJSONArray("entries") ?: JSONArray()
            val compatible = ArrayList<LockedPluginItem>()
            val skipped = ArrayList<String>()
            for (i in 0 until arr.length()) {
                val o = arr.getJSONObject(i)
                val id = o.getString("id")
                val displayName = o.optString("name").trim().ifEmpty { id }
                val version = o.optString("version")
                val entryFile = o.getString("entryFile")
                val expectedSha = o.getString("sha256").trim().lowercase()
                val bytes = entries[entryFile] ?: error("锁定文件缺失：$entryFile")
                val actualSha = sha256Hex(bytes)
                require(actualSha == expectedSha) { "插件 $id 校验和不一致（文件可能被篡改）" }

                val plats = o.optJSONArray("platforms")
                val supportsAndroid = if (plats == null || plats.length() == 0) {
                    true
                } else {
                    (0 until plats.length()).any { plats.optString(it).equals("android", ignoreCase = true) }
                }
                if (!supportsAndroid) {
                    skipped.add(id)
                    continue
                }
                val capsArr = o.optJSONArray("capabilities")
                val caps = if (capsArr != null) {
                    (0 until capsArr.length()).mapNotNull { capsArr.optString(it).trim().takeIf { s -> s.isNotEmpty() } }
                } else {
                    emptyList()
                }
                compatible.add(
                    LockedPluginItem(
                        id = id,
                        name = displayName,
                        version = version,
                        entryFile = entryFile,
                        sha256 = actualSha,
                        content = String(bytes, Charsets.UTF_8),
                        capabilities = caps,
                    )
                )
            }

            ModpackPreview(
                id = packId,
                name = manifest.optString("name", packId),
                version = packVersion,
                author = manifest.optString("author"),
                trustTier = effectiveTrustTier,
                compatiblePlugins = compatible,
                skippedWindowsOnly = skipped,
                signaturePresent = signaturePresent,
                signatureValid = signatureValid,
            )
        }

        fun sha256Hex(bytes: ByteArray): String =
            MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .joinToString("") { "%02x".format(it) }

        /**
         * 通过国内 Cloudflare Edge 镜像（自动回退公共镜像与 GitHub 直连）下载官方 `.ygpack` 整合包，
         * 并在本地执行 Ed25519 + 全量 SHA-256 校验后返回预览对象。
         */
        suspend fun downloadAndInspectOfficialPack(
            packFile: String,
            globalMirrorPrefix: String? = null,
        ): Result<ModpackPreview> = withContext(Dispatchers.IO) {
            runCatching {
                val rawUrl = "https://raw.githubusercontent.com/jiayuxuan123/YunGet-Plugins/main/packs/" +
                    packFile.trimStart('/')
                val cands = PluginMirror.candidates(
                    url = rawUrl,
                    globalPrefix = globalMirrorPrefix.orEmpty(),
                    sourceMirror = "",
                )
                var bytes: ByteArray? = null
                var lastErr: Throwable? = null
                for (cand in cands) {
                    try {
                        val conn = (URL(cand.url).openConnection() as HttpURLConnection).apply {
                            requestMethod = "GET"
                            connectTimeout = 12_000
                            readTimeout = 25_000
                            setRequestProperty("User-Agent", "YunGet/3.0")
                        }
                        try {
                            val code = conn.responseCode
                            if (code in 200..299) {
                                val data = readBoundedBytes(conn.inputStream, MAX_TOTAL_BYTES.toInt(), packFile)
                                if (data.size >= 64) {
                                    bytes = data
                                    break
                                }
                            } else {
                                lastErr = IllegalStateException("HTTP $code (${cand.route})")
                            }
                        } finally {
                            conn.disconnect()
                        }
                    } catch (t: Throwable) {
                        lastErr = t
                    }
                }
                val payload = bytes ?: throw (lastErr ?: IllegalStateException("全部镜像通道下载失败"))
                val preview = inspectArchive(ByteArrayInputStream(payload)).getOrThrow()
                require(preview.signatureValid && preview.trustTier.equals("official", ignoreCase = true)) {
                    "下载的官方整合包未通过 Ed25519 官方签名校验（已拒绝加载）"
                }
                preview
            }
        }
    }
}
