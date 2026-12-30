package com.yunget.app.data.linkbox

import java.net.URI
import java.net.URLDecoder
import java.security.MessageDigest

enum class RouteDecision {
    DIRECT_FAST_PATH,
    LINKBOX_STAGING,
}

data class MissingPluginSuggestion(
    val providerId: String,
    val displayName: String,
    val sampleUrl: String,
)

data class LinkBoxItem(
    val rawUrl: String,
    val normalizedUrl: String,
    val fingerprint: String,
    val fileName: String,
    val sanitizedName: String,
    val providerId: String,
    val groupKey: String,
    val isMultiVolume: Boolean,
    val volumeBase: String = "",
    val volumePart: Int = 0,
    val volumeFormat: String = "",
    val selected: Boolean = true,
    val missingPluginId: String = "",
)

data class LinkBoxSession(
    val decision: RouteDecision,
    val items: MutableList<LinkBoxItem>,
    val duplicatesDropped: Int,
    val missingPlugins: List<MissingPluginSuggestion>,
) {
    fun selectGroup(groupKey: String, selected: Boolean) {
        for (i in items.indices) {
            if (items[i].groupKey == groupKey) {
                items[i] = items[i].copy(selected = selected)
            }
        }
    }

    fun commitSelected(): List<LinkBoxItem> = items.filter { it.selected }
}

/**
 * LinkBox 暂存箱引擎（Android）：
 * 单直链保持原有短路径直达；多链/混合/网盘分享/分卷压缩包进入暂存箱完成去重、清洗、分组与缺插件提示。
 */
object LinkBoxEngine {
    private val urlRegex = Regex("""https?://[^\s"'<>]+""")
    private val rarPartRegex = Regex("""^(.+)\.part(\d+)\.rar$""", RegexOption.IGNORE_CASE)
    private val splitNumRegex = Regex("""^(.+)\.(7z|zip)\.(\d{3})$""", RegexOption.IGNORE_CASE)
    private val zipVolRegex = Regex("""^(.+)\.z(\d{2})$""", RegexOption.IGNORE_CASE)
    private val rarOldRegex = Regex("""^(.+)\.r(\d{2})$""", RegexOption.IGNORE_CASE)

    private val reservedStems = setOf(
        "con", "prn", "aux", "nul",
        "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9",
        "lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9",
    )

    private val hostRules = listOf(
        Triple("pan.quark.cn", "provider.quark", "夸克网盘"),
        Triple("drive.uc.cn", "provider.uc", "UC 网盘"),
        Triple("pan.baidu.com", "provider.baidu", "百度网盘"),
        Triple("alipan.com", "provider.aliyun", "阿里云盘"),
        Triple("aliyundrive.com", "provider.aliyun", "阿里云盘"),
        Triple("lanzou", "provider.lanzou", "蓝奏云"),
        Triple("lanzn.com", "provider.lanzou", "蓝奏云"),
        Triple("ilanzou.com", "provider.ilanzou", "蓝奏优享"),
        Triple("pan.xunlei.com", "provider.xunlei", "迅雷云盘"),
        Triple("123pan.com", "provider.pan123", "123 云盘"),
        Triple("115.com", "provider.pan115", "115 网盘"),
        Triple("yun.139.com", "provider.mobile139", "中国移动云盘"),
        Triple("cloud.189.cn", "provider.tianyi", "天翼云盘"),
        Triple("weiyun.com", "provider.weiyun", "腾讯微云"),
        Triple("ctfile.com", "provider.ctfile", "城通网盘"),
    )

    fun ingest(rawText: String, installedProviders: Set<String> = emptySet()): LinkBoxSession {
        val seen = HashSet<String>()
        val missingSeen = HashSet<String>()
        val items = ArrayList<LinkBoxItem>()
        val missing = ArrayList<MissingPluginSuggestion>()
        var duplicates = 0

        for (match in urlRegex.findAll(rawText)) {
            val raw = match.value.trimEnd('.', ',', ';', ')', ']', '}', '>')
            val (norm, host, fp) = normalizeAndFingerprint(raw)
            if (!seen.add(fp)) {
                duplicates++
                continue
            }
            val fileName = extractFileName(norm)
            val sanitized = sanitizeFilename(fileName)
            val vol = detectVolume(sanitized)
            val prov = hostRules.firstOrNull { host.contains(it.first) }
            val provId = prov?.second.orEmpty()
            val groupKey = when {
                vol.isMulti -> "vol:${vol.base.lowercase()}"
                provId.isNotEmpty() -> provId
                else -> "direct:$host"
            }
            val missingId = if (provId.isNotEmpty() && !installedProviders.contains(provId)) {
                if (missingSeen.add(provId)) {
                    missing.add(MissingPluginSuggestion(provId, prov!!.third, norm))
                }
                provId
            } else ""

            items.add(
                LinkBoxItem(
                    rawUrl = raw,
                    normalizedUrl = norm,
                    fingerprint = fp,
                    fileName = fileName,
                    sanitizedName = sanitized,
                    providerId = provId,
                    groupKey = groupKey,
                    isMultiVolume = vol.isMulti,
                    volumeBase = vol.base,
                    volumePart = vol.part,
                    volumeFormat = vol.format,
                    selected = missingId.isEmpty(),
                    missingPluginId = missingId,
                )
            )
        }

        val decision = if (items.size == 1 && duplicates == 0 && items[0].providerId.isEmpty() && !items[0].isMultiVolume) {
            RouteDecision.DIRECT_FAST_PATH
        } else {
            RouteDecision.LINKBOX_STAGING
        }
        return LinkBoxSession(decision, items, duplicates, missing)
    }

    private fun normalizeAndFingerprint(raw: String): Triple<String, String, String> {
        val noFrag = raw.trim().substringBefore('#')
        val uri = runCatching { URI(noFrag) }.getOrNull()
        val norm = if (uri == null) {
            noFrag
        } else {
            val scheme = uri.scheme?.lowercase().orEmpty()
            val host = uri.host?.lowercase().orEmpty()
            val port = if (uri.port > 0) ":${uri.port}" else ""
            val path = uri.rawPath.orEmpty()
            val keptQuery = uri.rawQuery.orEmpty()
                .split('&')
                .filter { it.isNotBlank() }
                .filterNot { pair ->
                    val k = pair.substringBefore('=').lowercase()
                    k.startsWith("utm_") || k in setOf("spm", "from", "fbclid", "gclid")
                }
                .sorted()
                .joinToString("&")
            buildString {
                append(scheme).append("://").append(host).append(port).append(path)
                if (keptQuery.isNotEmpty()) append('?').append(keptQuery)
            }
        }
        val host = uri?.host?.lowercase().orEmpty()
        val hash = MessageDigest.getInstance("SHA-256")
            .digest(norm.toByteArray(Charsets.UTF_8))
            .joinToString("") { "%02x".format(it) }
        return Triple(norm, host, hash)
    }

    private fun extractFileName(norm: String): String {
        val uri = runCatching { URI(norm) }.getOrNull() ?: return "download"
        val seg = uri.rawPath.orEmpty().trimEnd('/').substringAfterLast('/', "")
        if (seg.isEmpty()) return "download"
        return runCatching { URLDecoder.decode(seg, "UTF-8") }.getOrDefault(seg)
    }

    private fun sanitizeFilename(name: String): String {
        val sb = StringBuilder()
        var prevSpace = false
        for (ch in name) {
            when {
                ch.code < 0x20 || ch in "<>:\"/\\|?*" -> {
                    sb.append('_')
                    prevSpace = false
                }
                ch == ' ' -> {
                    if (!prevSpace) {
                        sb.append(' ')
                        prevSpace = true
                    }
                }
                else -> {
                    sb.append(ch)
                    prevSpace = false
                }
            }
        }
        var out = sb.toString().trim(' ').trimEnd('.', ' ')
        if (out.isEmpty()) return "unnamed"
        val stem = out.substringBefore('.')
        if (reservedStems.contains(stem.lowercase())) out = "_$out"
        return out
    }

    private data class VolMatch(val isMulti: Boolean, val base: String, val part: Int, val format: String)

    private fun detectVolume(name: String): VolMatch {
        rarPartRegex.matchEntire(name)?.let {
            return VolMatch(true, it.groupValues[1], it.groupValues[2].toIntOrNull() ?: 0, "rar_part")
        }
        splitNumRegex.matchEntire(name)?.let {
            return VolMatch(true, it.groupValues[1], it.groupValues[3].toIntOrNull() ?: 0, "${it.groupValues[2].lowercase()}_split")
        }
        zipVolRegex.matchEntire(name)?.let {
            return VolMatch(true, it.groupValues[1], it.groupValues[2].toIntOrNull() ?: 0, "zip_vol")
        }
        rarOldRegex.matchEntire(name)?.let {
            return VolMatch(true, it.groupValues[1], (it.groupValues[2].toIntOrNull() ?: 0) + 1, "rar_old")
        }
        return VolMatch(false, name, 0, "")
    }
}
