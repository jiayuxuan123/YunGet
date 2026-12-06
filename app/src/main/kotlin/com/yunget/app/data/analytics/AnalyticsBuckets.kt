package com.yunget.app.data.analytics

internal fun analyticsSizeBucket(bytes: Long): String = when {
    bytes <= 0 -> "unknown"
    bytes < 1L * 1024 * 1024 -> "<1MiB"
    bytes < 10L * 1024 * 1024 -> "1-10MiB"
    bytes < 50L * 1024 * 1024 -> "10-50MiB"
    bytes < 100L * 1024 * 1024 -> "50-100MiB"
    bytes < 512L * 1024 * 1024 -> "100-512MiB"
    bytes < 1L * 1024 * 1024 * 1024 -> "512MiB-1GiB"
    else -> ">=1GiB"
}

internal fun analyticsDurationBucket(millis: Long): String = when {
    millis <= 0 -> "unknown"
    millis < 5_000 -> "<5s"
    millis < 30_000 -> "5-30s"
    millis < 120_000 -> "30-120s"
    millis < 600_000 -> "2-10m"
    millis < 3_600_000 -> "10-60m"
    else -> ">=1h"
}

internal fun analyticsErrorCategory(raw: String, source: String? = null): String {
    val message = raw.lowercase()
    val status = analyticsHttpStatus(raw)
    return when {
        message.isBlank() -> "unknown"
        "cancelled" in message || "canceled" in message || "取消" in message -> "cancelled"
        "存储权限" in message || "permission denied" in message || "securityexception" in message -> "permission"
        status != null && source in setOf("direct", "github", "unknown", "other") -> "http_$status"
        status == 401 || status == 403 || "unauthorized" in message ||
            "forbidden" in message || "登录" in message || "授权" in message -> "auth"
        status == 404 || status == 410 || "not found" in message ||
            "不存在" in message || "失效" in message -> "gone"
        status == 412 || status == 429 || status == 503 ||
            message.contains("429/503") ||
            "too many" in message || "限流" in message -> "rate_limited"
        "checksum" in message || "sha-256" in message || "sha256" in message ||
            "校验和" in message || "完整性校验" in message || "大小校验" in message || "哈希校验" in message ||
            ("校验失败" in message && !("验证码" in message || "参数" in message || "签名" in message || "身份" in message)) -> "checksum"
        "handshake" in message || "ssl" in message || "tls" in message || "证书" in message -> "network"
        "content-range" in message || "range ignored" in message || "区间" in message -> "range"
        "短读" in message || "short read" in message || "不完整" in message -> "short_read"
        "html" in message || "网页" in message -> "html"
        "disk" in message || "space" in message || "存储" in message || "空间" in message ||
            "enospc" in message -> "storage"
        "timeout" in message || "timed out" in message ||
            "超时" in message -> "timeout"
        "cancelled" in message || "canceled" in message ||
            "取消" in message -> "cancelled"
        "connect" in message || "network" in message || "dns" in message ||
            "socket" in message || "网络" in message -> "network"
        else -> "other"
    }
}

private val httpPattern = Regex("""(?i)(?:\bhttp(?:/\d(?:\.\d)?)?\s*[:=：]?\s*|\bstatus(?:\s+code)?\s*[:=：]?\s*|状态码\s*[:=：]?\s*)([1-6]\d{2})(?!\d)""")

internal fun analyticsHttpStatus(raw: String): Int? {
    // A combined '429/503' label describes a class, not one observed response.
    if (raw.contains("429/503")) return null
    return httpPattern.find(raw)?.groupValues?.get(1)?.toIntOrNull()
}

private val analyticsSources = setOf("quark", "uc", "xunlei", "baidu", "pan123", "c139", "pan115",
    "guangya", "ilanzou", "lanzou", "feijipan", "ctfile", "aliyun", "tianyi", "weiyun", "wopan", "pikpak",
    "github", "douyin", "weibo", "xiaohongshu", "xhs", "bilibili",
    "kuaishou", "acfun", "pixiv", "magnet", "community", "update", "webdav", "plugin", "direct", "other", "unknown")

/**
 * 精细错误码分类（供 TurboDL 下载失败上报与黑匣子使用）：
 * 将原本笼统归入 `network` / `storage` / `other` 的错误细化为 `timeout`/`dns`/`tls`/`eof`/`reset`/`enospc`/`policy_302`。
 */
internal fun analyticsRefinedErrorCategory(
    raw: String,
    source: String? = null,
    httpStatus: Int? = null,
): String {
    val message = raw.lowercase(java.util.Locale.ROOT)
    val status = httpStatus ?: analyticsHttpStatus(raw)
    if (message.isBlank() && status == null) return "unknown"
    if ("cancelled" in message || "canceled" in message || "取消" in message) return "cancelled"
    if ("存储权限" in message || "permission denied" in message || "securityexception" in message) return "permission"
    if (status == 302 || "policy_302" in message || ("302" in message && ("redirect" in message || "重定向" in message || "跳转" in message))) {
        return "policy_302"
    }
    if ("enospc" in message || "no space left" in message || "空间不足" in message) return "enospc"
    if ("timeout" in message || "timed out" in message || "超时" in message) return "timeout"
    if ("unknownhost" in message || "unable to resolve" in message || "dns" in message || "域名解析" in message) return "dns"
    if ("handshake" in message || "ssl" in message || "tls" in message || "certificate" in message || "证书" in message) return "tls"
    if ("unexpected end of stream" in message || "eof" in message || "premature" in message) return "eof"
    if ("connection reset" in message || "broken pipe" in message || "econnreset" in message ||
        "连接被重置" in message || "reset by peer" in message
    ) return "reset"

    val base = analyticsErrorCategory(raw, source)
    if (base == "other" && status != null) {
        return when (status) {
            401 -> "http_401"
            403 -> if (source in setOf("direct", "github", "unknown", "other")) "http_403" else "auth"
            404 -> "http_404"
            405 -> "http_405"
            407 -> "http_407"
            410 -> "http_410"
            429 -> "rate_limited"
            502 -> "http_502"
            503 -> "rate_limited"
            in 500..599 -> "http_5xx"
            in 400..499 -> "http_$status"
            else -> "other"
        }
    }
    return base
}

internal fun analyticsSource(platform: String, url: String = ""): String {
    val normalized = platform.lowercase(java.util.Locale.ROOT)
    if (normalized in analyticsSources) return normalized
    val host = runCatching { java.net.URI(url).host?.lowercase(java.util.Locale.ROOT) }.getOrNull()
        ?: return "unknown"
    fun under(domain: String) = host == domain || host.endsWith(".$domain")
    return when {
        under("quark.cn") -> "quark"
        under("uc.cn") || under("ucweb.com") -> "uc"
        under("xunlei.com") || under("sandai.net") -> "xunlei"
        under("baidu.com") || under("baidupcs.com") -> "baidu"
        under("alipan.com") || under("aliyundrive.com") -> "aliyun"
        under("189.cn") -> "tianyi"
        under("weiyun.com") -> "weiyun"
        under("wo.cn") -> "wopan"
        under("mypikpak.com") || under("pikpak.com") -> "pikpak"
        under("github.com") || under("githubusercontent.com") -> "github"
        else -> "direct"
    }
}

internal fun analyticsConsentAllowsSending(enabled: Boolean, noticeVersion: Int): Boolean =
    enabled && noticeVersion >= AnonymousAnalytics.DISCLOSURE_VERSION
