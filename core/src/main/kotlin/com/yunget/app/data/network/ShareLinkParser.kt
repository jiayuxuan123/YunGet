/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
 * 本文件取自上游 YunX (https://github.com/CYQawa/YunX)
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

package com.yunget.app.data.network

/** 网盘平台 */
enum class SharePlatform {
    QUARK, UC, XUNLEI, BAIDU, C139, PAN123, PAN115, GUANGYA, ILANZOU, LANZOU,
    FEIJIPAN, CTFILE, GITHUB
}

/**
 * 解析结果：share_id + 提取码 + 平台 + 可选初始子目录（如百度 `#list/path=%2F素材`）。
 */
data class ParsedShare(
    val shareId: String,
    val pwd: String?,
    val platform: SharePlatform,
    val initialDir: String? = null
)

/**
 * 从分享链接或整段分享文案中提取 share_id 与提取码。
 * 支持：pan.quark.cn/s/xxx（夸克）、drive.uc.cn/s/xxx（UC）、pan.xunlei.com/s/xxx（迅雷）
 */
object ShareLinkParser {

    private val urlRegex = Regex("""https?://[^\s\u4e00-\u9fff<>"]+""")
    private val bareUrlRegex = Regex(
        """(?:pan\.quark\.cn|drive\.uc\.cn|pan\.xunlei\.com|pan\.baidu\.com|(?:yun|caiyun|mcloud)\.139\.com|(?:[a-z0-9-]+\.)*123(?:pan|\d+)\.(?:com|cn)|115(?:cdn|rc)?\.com|www\.guangyapan\.com|guangyapan\.com|(?:[a-z0-9-]+\.)*ilanzou\.(?:com|net|org|cn)|(?:[a-z0-9-]+\.)*(?:lanzou[a-z0-9-]*|lan[zs]o[ux]|lanzn)\.(?:com|net|org|cn)|(?:[a-z0-9-]+\.)*feiji(?:pan|x)\.com|(?:[a-z0-9-]+\.)*(?:ctfile\.(?:com|net|cc|cn)|545c\.com|400gb\.com|pipipan\.com))/[^\s\u4e00-\u9fff<>"]+""",
        RegexOption.IGNORE_CASE,
    )
    private val obfuscatedDeleteRegex = Regex("""(?<=[A-Za-z0-9:/._?#&=%-])(?:删|%e5%88%a0)(?=[A-Za-z0-9:/._?#&=%-])""", RegexOption.IGNORE_CASE)
    private val quarkShareIdRegex = Regex("""pan\.quark\.cn/s/([A-Za-z0-9]+)""", RegexOption.IGNORE_CASE)
    private val ucShareIdRegex = Regex("""drive\.uc\.cn/s/([A-Za-z0-9]+)""", RegexOption.IGNORE_CASE)
    private val xunleiShareIdRegex = Regex("""pan\.xunlei\.com/s/([A-Za-z0-9_-]+)""", RegexOption.IGNORE_CASE)
    private val baiduShareIdRegex = Regex("""pan\.baidu\.com/s/([A-Za-z0-9_-]+)""", RegexOption.IGNORE_CASE)
    private val baiduSurlQueryRegex = Regex("""pan\.baidu\.com/[^?\s]*[?&]surl=([A-Za-z0-9_-]+)""", RegexOption.IGNORE_CASE)
    private val c139ShareIdRegex = Regex(
        """(?:yun|caiyun|mcloud)\.139\.com/(?:(?:shareweb|sharewap|link)/(?:.*?/)?[wm]/[is](?:/|\?)|[wm]/[is](?:/|\?)|(?:w|s)/)([A-Za-z0-9_-]+)|(?:yun|caiyun|mcloud)\.139\.com/[^?\s]*[?&]linkID=([A-Za-z0-9_-]+)""",
        RegexOption.IGNORE_CASE,
    )
    // 123 云盘分享链接：覆盖全部官方动态数字马甲域名（123pan/123865/123684/123912 等）
    private val pan123ShareIdRegex = Regex("""(?:^|[/.])123(?:pan|\d+)\.(?:com|cn)/s/([A-Za-z0-9_-]+)""", RegexOption.IGNORE_CASE)
    private val pan123ShareSubRegex = Regex("""123(?:pan|\d+)\.(?:com|cn)/123pan/([A-Za-z0-9_-]+)""", RegexOption.IGNORE_CASE)
    private val pan123SrrRegex = Regex("""123(?:pan|\d+)\.(?:com|cn)/[^?\s]*[?&]sk=([A-Za-z0-9_-]+)""", RegexOption.IGNORE_CASE)
    // 115 网盘分享链接
    private val pan115ShareIdRegex = Regex("""115(?:cdn|rc)?\.com/s/([A-Za-z0-9]+)""", RegexOption.IGNORE_CASE)
    private val pan115CommandRegex = Regex("""115(?:cdn|rc)?\.com/(sw[A-Za-z0-9]{8,})-([A-Za-z0-9]{4,8})""", RegexOption.IGNORE_CASE)
    private val pwdIn115UrlRegex = Regex("""[?&]password=([A-Za-z0-9]+)""")
    // 光鸭云盘分享链接
    private val guangyaShareIdRegex = Regex("""guangyapan\.com/s/([A-Za-z0-9_-]+)""", RegexOption.IGNORE_CASE)
    // 蓝奏云优享版分享链接
    private val ilanzouShareIdRegex =
        Regex("""(?:^|[/.])ilanzou\.(?:com|net|org|cn)/s/([A-Za-z0-9_-]+)""", RegexOption.IGNORE_CASE)
    // 蓝奏云分享链接
    private val lanzouShareIdRegex =
        Regex("""(?:^|[/.])(?:lanzou[a-z0-9-]*|lan[zs]o[ux]|lanzn)\.(?:com|net|org|cn)/([A-Za-z0-9_-]+)""", RegexOption.IGNORE_CASE)
    // 蓝奏云提取码参数：?pwd= / ?pass= / ?passcode= / ?password=
    private val pwdInLanzouUrlRegex = Regex("""[?&](?:pwd|pass|passcode|password)=([A-Za-z0-9]+)""", RegexOption.IGNORE_CASE)
    private val pwdInUrlRegex = Regex("""[?&#](?:pwd|passcode|password)=([A-Za-z0-9]+)""", RegexOption.IGNORE_CASE)
    private val pwdInTextRegex = Regex("""(?:提取码|访问码|密码)[：:\s]*([A-Za-z0-9]{4,8})""")
    private val feijipanShareRegex = Regex("""(?:^|[/.])feiji(?:pan|x)\.com/(?:#/)?s/([A-Za-z0-9]{4,64})""", RegexOption.IGNORE_CASE)
    private val feijipanCodeRegex = Regex("""[?&](?:code|pwd|password|passcode)=([A-Za-z0-9]{4})""", RegexOption.IGNORE_CASE)
    private val fragment4CodeRegex = Regex("""#([A-Za-z0-9]{4,6})$""")
    private val ctfileShareRegex = Regex(
        """(?:^|[/.])(?:ctfile\.(?:com|net|cc|cn)|545c\.com|400gb\.com|pipipan\.com)/(?:f|file)/([A-Za-z0-9]+(?:[-_][A-Za-z0-9]+)*)""",
        RegexOption.IGNORE_CASE,
    )
    private val ctfileCodeRegex = Regex("""[?&](?:p|pwd|password|passcode)=([A-Za-z0-9]{4,8})""", RegexOption.IGNORE_CASE)

    /** 清理防和谐“删”字混淆与 Markdown 转义协议。 */
    private fun sanitizeInput(raw: String): String {
        var s = raw.trim().replace("https\\://", "https://").replace("http\\://", "http://")
        repeat(4) {
            val next = obfuscatedDeleteRegex.replace(s, "")
            if (next == s) return@repeat
            s = next
        }
        return s
    }

    fun parse(text: String): ParsedShare? {
        val cleaned = sanitizeInput(text)
        val rawUrl = urlRegex.find(cleaned)?.value
            ?: bareUrlRegex.find(cleaned)?.value?.let { "https://$it" }
            ?: return null
        val url = rawUrl
            .substringBefore("](")
            .trimEnd('。', '，', ',', '；', ';', ')', ']', '}', '"', '\'', '`')
            .ifBlank { return null }
        // 夸克链接
        quarkShareIdRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = pwdInUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.QUARK)
        }
        // UC 链接
        ucShareIdRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = pwdInUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.UC)
        }
        // 迅雷链接
        xunleiShareIdRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = pwdInUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.XUNLEI)
        }
        // 百度链接：https://pan.baidu.com/s/1xxxxx?pwd=xxxx#list/path=%2F... 或 ?surl=xxxxx
        baiduShareIdRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val surl = if (sid.startsWith("1") && sid.length > 1) sid.substring(1) else sid
            val pwd = pwdInUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(
                shareId = surl,
                pwd = pwd,
                platform = SharePlatform.BAIDU,
                initialDir = extractBaiduShareInitialDir(url),
            )
        }
        baiduSurlQueryRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val surl = if (sid.startsWith("1") && sid.length > 22) sid.substring(1) else sid
            val pwd = pwdInUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(
                shareId = surl,
                pwd = pwd,
                platform = SharePlatform.BAIDU,
                initialDir = extractBaiduShareInitialDir(url),
            )
        }
        // 139（和彩云）链接：支持 /shareweb/#/w/i/、/m/i?、?linkID=、/w/
        c139ShareIdRegex.find(url)?.let { match ->
            val sid = match.groupValues.getOrNull(1)?.takeIf { it.isNotBlank() }
                ?: match.groupValues.getOrNull(2)?.takeIf { it.isNotBlank() }
                ?: return@let
            val pwd = pwdInUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.C139)
        }
        // 123 云盘链接（全数字马甲域 + 3 种形态）
        pan123ShareIdRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = pwdInUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.PAN123)
        }
        pan123ShareSubRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = pwdInUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.PAN123)
        }
        pan123SrrRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = pwdInUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.PAN123)
        }
        // 115 网盘链接
        pan115ShareIdRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = pwdIn115UrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.PAN115)
        }
        // 115 口令形式：https://115.com/sws8lxs36jf-n307/
        pan115CommandRegex.find(url)?.let { match ->
            return ParsedShare(
                shareId = match.groupValues[1],
                pwd = match.groupValues[2],
                platform = SharePlatform.PAN115
            )
        }
        // 光鸭云盘链接
        guangyaShareIdRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = pwdInUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.GUANGYA)
        }
        // 小飞机网盘：支持 /s/ 与 /#/s/ 及 #xxxx 片段提取码
        feijipanShareRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = feijipanCodeRegex.find(url)?.groupValues?.getOrNull(1)
                ?: fragment4CodeRegex.find(url)?.groupValues?.getOrNull(1)?.takeIf { it.length == 4 }
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.FEIJIPAN)
        }
        // 城通网盘：支持 ctfile/545c/400gb/pipipan 及 #passcode
        ctfileShareRegex.find(url)?.groupValues?.getOrNull(1)?.let { id ->
            val pwd = ctfileCodeRegex.find(url)?.groupValues?.getOrNull(1)
                ?: fragment4CodeRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = "f/$id", pwd = pwd, platform = SharePlatform.CTFILE)
        }
        // 蓝奏云优享版链接
        ilanzouShareIdRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = pwdInLanzouUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.ILANZOU)
        }
        // 蓝奏云链接
        lanzouShareIdRegex.find(url)?.groupValues?.getOrNull(1)?.let { sid ->
            val pwd = pwdInLanzouUrlRegex.find(url)?.groupValues?.getOrNull(1)
                ?: pwdInTextRegex.find(cleaned)?.groupValues?.getOrNull(1)
            return ParsedShare(shareId = sid, pwd = pwd, platform = SharePlatform.LANZOU)
        }
        return null
    }

    /**
     * 从混合长文本（群聊分享、多行/同行混排、带提取码文案）中提取全部去重后的有效链接。
     * 每条链接只在其“自身上下文切片”（本链接起至下一条链接前）内就近配对提取码，避免跨链接串码。
     */
    data class ExtractedLink(
        val rawUrl: String,
        val share: ParsedShare?,
        val isMagnet: Boolean = false,
    ) {
        val inferredPwd: String? get() = share?.pwd
        val platformLabel: String
            get() = when {
                isMagnet -> "磁力链接"
                share == null -> if (rawUrl.contains("github.com/", ignoreCase = true)) "GitHub" else "直链"
                else -> when (share.platform) {
                    SharePlatform.QUARK -> "夸克网盘"
                    SharePlatform.UC -> "UC 网盘"
                    SharePlatform.XUNLEI -> "迅雷云盘"
                    SharePlatform.BAIDU -> "百度网盘"
                    SharePlatform.C139 -> "移动云盘"
                    SharePlatform.PAN123 -> "123 云盘"
                    SharePlatform.PAN115 -> "115 网盘"
                    SharePlatform.GUANGYA -> "光鸭云盘"
                    SharePlatform.ILANZOU -> "蓝奏优享"
                    SharePlatform.LANZOU -> "蓝奏云"
                    SharePlatform.FEIJIPAN -> "小飞机网盘"
                    SharePlatform.CTFILE -> "城通网盘"
                    SharePlatform.GITHUB -> "GitHub"
                }
            }
    }

    private val magnetRegex = Regex("""magnet:\?[^\s<>"]+""", RegexOption.IGNORE_CASE)

    fun parseAll(text: String): List<ExtractedLink> {
        val cleaned = sanitizeInput(text)
        if (cleaned.isBlank()) return emptyList()
        data class Hit(val start: Int, val end: Int, val url: String, val isMagnet: Boolean)
        val hits = mutableListOf<Hit>()
        magnetRegex.findAll(cleaned).forEach { m ->
            hits += Hit(m.range.first, m.range.last + 1, m.value.trimEnd('。', '，', ',', '；', ';', ')', ']', '}'), true)
        }
        urlRegex.findAll(cleaned).forEach { m ->
            val u = m.value.substringBefore("](").trimEnd('。', '，', ',', '；', ';', ')', ']', '}', '"', '\'', '`')
            if (u.isNotBlank()) hits += Hit(m.range.first, m.range.last + 1, u, false)
        }
        bareUrlRegex.findAll(cleaned).forEach { m ->
            val overlaps = hits.any { m.range.first in it.start until it.end }
            if (!overlaps) {
                val u = "https://" + m.value.substringBefore("](").trimEnd('。', '，', ',', '；', ';', ')', ']', '}', '"', '\'', '`')
                hits += Hit(m.range.first, m.range.last + 1, u, false)
            }
        }
        hits.sortBy { it.start }
        val seen = LinkedHashSet<String>()
        val result = ArrayList<ExtractedLink>(hits.size)
        for (i in hits.indices) {
            val h = hits[i]
            val dedupeKey = h.url.lowercase()
            if (!seen.add(dedupeKey)) continue
            if (h.isMagnet) {
                result += ExtractedLink(rawUrl = h.url, share = null, isMagnet = true)
                continue
            }
            val segEnd = if (i + 1 < hits.size) hits[i + 1].start else cleaned.length
            val segment = cleaned.substring(h.start, segEnd.coerceAtMost(cleaned.length))
            val parsed = parse(segment)
            result += ExtractedLink(rawUrl = h.url, share = parsed, isMagnet = false)
        }
        return result
    }

    private val baiduFragmentPathRegex = Regex("""(?:^|[#?&/])path=([^&#]+)""", RegexOption.IGNORE_CASE)

    /**
     * 提取百度分享链接 `#list/path=%2F%E7%B4%A0%E6%9D%90&...` 中的初始子目录路径。
     * 根目录（`/`）或空值返回 null，交给默认根目录流程处理。
     */
    internal fun extractBaiduShareInitialDir(url: String): String? {
        val fragment = url.substringAfter('#', "")
        if (fragment.isBlank()) return null
        val raw = baiduFragmentPathRegex.find(fragment)?.groupValues?.getOrNull(1) ?: return null
        val decoded = runCatching { java.net.URLDecoder.decode(raw, "UTF-8") }.getOrNull()?.trim().orEmpty()
        if (decoded.isBlank() || decoded == "/") return null
        val normalized = if (decoded.startsWith("/")) decoded else "/$decoded"
        return normalized.trimEnd('/').takeIf { it.isNotBlank() }
    }
}
