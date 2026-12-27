package com.yunget.app.data.account

import android.content.Context
import android.webkit.CookieManager
import com.yunget.app.data.network.video.VideoParsers
import com.yunget.app.data.network.video.VideoPlatform

/**
 * 视频与社区解析平台（抖音 / 小红书 / 哔哩哔哩 / Pixiv / 快手 / 微博 / AcFun）的加密 Cookie 存储。
 *
 * 直接复用 [ExternalAccountStore]（Android Keystore AES-GCM 加密，无需 Room 表结构迁移，支持多账号与备注），
 * 平台键名与 Windows 桌面端及 WebDAV 备份格式完全一致（小写：`douyin` / `xhs` / `bilibili` / `pixiv` / `kuaishou` / `weibo` / `acfun`）。
 */
object VideoAccountStore {

    /** 账号管理页展示的全部内置视频/社区解析平台（按常用与需登录程度排序） */
    val ALL_PLATFORMS: List<VideoPlatform> = listOf(
        VideoPlatform.DOUYIN,
        VideoPlatform.XHS,
        VideoPlatform.BILIBILI,
        VideoPlatform.PIXIV,
        VideoPlatform.KUAISHOU,
        VideoPlatform.WEIBO,
        VideoPlatform.ACFUN,
    )

    val ALL_STORAGE_KEYS: Set<String> = ALL_PLATFORMS.map { storageKey(it) }.toSet()

    fun storageKey(platform: VideoPlatform): String = platform.name.lowercase()

    fun fromStorageKey(key: String): VideoPlatform? =
        ALL_PLATFORMS.firstOrNull { storageKey(it).equals(key.trim(), ignoreCase = true) }

    fun loadAll(context: Context, platform: VideoPlatform): List<StoredExternalAccount> =
        ExternalAccountStore(context).loadAll(storageKey(platform))

    fun getPrimary(context: Context, platform: VideoPlatform): StoredExternalAccount? =
        ExternalAccountStore(context).load(storageKey(platform))

    /** 读取当前主账号 Cookie；未配置返回空串 */
    fun getCookie(context: Context, platform: VideoPlatform): String =
        getPrimary(context, platform)?.payload?.trim().orEmpty()

    fun saveCookie(
        context: Context,
        platform: VideoPlatform,
        cookie: String,
        nickname: String = "",
        remark: String = "",
        addNew: Boolean = false,
        accountId: String? = null,
        makePrimary: Boolean = true,
    ): StoredExternalAccount {
        val cleanCookie = normalizeCookie(cookie)
        require(cleanCookie.isNotBlank()) { "Cookie 不能为空" }
        val finalNick = nickname.trim().ifBlank { "${platform.displayName}账号" }
        val saved = ExternalAccountStore(context).saveAccount(
            platform = storageKey(platform),
            nickname = finalNick,
            payload = cleanCookie,
            addNew = addNew,
            remark = remark.trim(),
            accountId = accountId,
            makePrimary = makePrimary,
        )
        // 抖音解析走隐藏 WebView，把手动粘贴/同步来的 Cookie 也同步进 WebView CookieManager，立刻生效
        if (makePrimary) {
            syncCookieToWebView(platform, cleanCookie)
        }
        return saved
    }

    fun setPrimary(context: Context, platform: VideoPlatform, accountId: String): Boolean {
        val ok = ExternalAccountStore(context).setPrimary(storageKey(platform), accountId)
        if (ok) {
            getPrimary(context, platform)?.payload?.let { syncCookieToWebView(platform, it) }
        }
        return ok
    }

    fun deleteAccount(context: Context, platform: VideoPlatform, accountId: String): Boolean {
        val store = ExternalAccountStore(context)
        val ok = store.deleteAccount(storageKey(platform), accountId)
        if (ok) {
            val next = store.load(storageKey(platform))
            if (next != null) {
                syncCookieToWebView(platform, next.payload)
            }
        }
        return ok
    }

    /** 网页登录入口 URL；Pixiv 因风控仅支持手动粘贴 Cookie（返回空串） */
    fun webLoginUrl(platform: VideoPlatform): String = when {
        platform.manualCookieOnly -> ""
        platform.loginUrl.isNotBlank() -> platform.loginUrl
        platform == VideoPlatform.DOUYIN -> "https://www.douyin.com/"
        platform == VideoPlatform.KUAISHOU -> "https://www.kuaishou.com/"
        platform == VideoPlatform.WEIBO -> "https://m.weibo.cn/"
        platform == VideoPlatform.ACFUN -> "https://www.acfun.cn/login"
        else -> ""
    }

    /** 从系统 WebView CookieManager 提取/写入该平台登录态所需的站点列表 */
    fun cookieOrigins(platform: VideoPlatform): List<String> = when (platform) {
        VideoPlatform.DOUYIN -> listOf("https://www.douyin.com", "https://www.iesdouyin.com", "https://douyin.com")
        VideoPlatform.XHS -> listOf("https://www.xiaohongshu.com", "https://xiaohongshu.com")
        VideoPlatform.BILIBILI -> listOf("https://www.bilibili.com", "https://api.bilibili.com", "https://passport.bilibili.com", "https://bilibili.com")
        VideoPlatform.PIXIV -> listOf("https://www.pixiv.net", "https://pixiv.net")
        VideoPlatform.KUAISHOU -> listOf("https://www.kuaishou.com", "https://kuaishou.com")
        VideoPlatform.WEIBO -> listOf("https://m.weibo.cn", "https://weibo.com", "https://weibo.cn")
        VideoPlatform.ACFUN -> listOf("https://www.acfun.cn", "https://acfun.cn")
        VideoPlatform.OTHER -> emptyList()
    }

    fun loginGuide(platform: VideoPlatform): String = when (platform) {
        VideoPlatform.DOUYIN -> "匿名默认可解析；登录后可应对高频风控页、登录可见作品与更稳定直链（含 ttwid / sessionid）"
        VideoPlatform.XHS -> "小红书网页端要求登录后才能读取笔记数据（含 web_session），未登录解析会失败"
        VideoPlatform.BILIBILI -> "登录后可解锁 1080P+/4K 高清 DASH 音视频流（含 SESSDATA）"
        VideoPlatform.PIXIV -> "Pixiv 风控不支持 App 内置网页登录，请从系统浏览器复制含 PHPSESSID 的 Cookie 粘贴保存"
        VideoPlatform.KUAISHOU -> "匿名默认可解析；登录或填入 Cookie 可提升受限/风控作品成功率"
        VideoPlatform.WEIBO -> "匿名默认可解析；登录或填入 Cookie（含 SUB / SUBP）可解决部分风控与仅登录可见微博"
        VideoPlatform.ACFUN -> "匿名默认可解析；登录或填入 Cookie 可提升高清与受限稿件解析成功率"
        VideoPlatform.OTHER -> ""
    }

    fun cookiePlaceholder(platform: VideoPlatform): String = when (platform) {
        VideoPlatform.DOUYIN -> "粘贴从 douyin.com 复制的完整 Cookie（如 ttwid=...; sessionid=...）"
        VideoPlatform.XHS -> "粘贴从 xiaohongshu.com 复制的完整 Cookie（需含 web_session=...）"
        VideoPlatform.BILIBILI -> "粘贴从 bilibili.com 复制的完整 Cookie（需含 SESSDATA=...）"
        VideoPlatform.PIXIV -> "粘贴从 pixiv.net 复制的完整 Cookie（需含 PHPSESSID=...）"
        VideoPlatform.KUAISHOU -> "粘贴从 kuaishou.com 复制的完整 Cookie"
        VideoPlatform.WEIBO -> "粘贴从 m.weibo.cn / weibo.com 复制的完整 Cookie（如 SUB=...）"
        VideoPlatform.ACFUN -> "粘贴从 acfun.cn 复制的完整 Cookie"
        VideoPlatform.OTHER -> "粘贴完整 Cookie"
    }

    /** 清洗用户从 DevTools / curl / 浏览器复制过来的 Cookie（去掉前导 `Cookie:` 与换行） */
    fun normalizeCookie(raw: String): String {
        val trimmed = raw.trim()
            .removePrefix("Cookie:")
            .removePrefix("cookie:")
            .trim()
            .replace("\r", "")
            .replace("\n", "; ")
        val parts = linkedMapOf<String, String>()
        for (segment in trimmed.split(';')) {
            val s = segment.trim()
            val eq = s.indexOf('=')
            if (eq <= 0) continue
            val k = s.substring(0, eq).trim()
            val v = s.substring(eq + 1).trim()
            if (k.isNotEmpty() && v.isNotEmpty()) {
                parts[k] = v
            }
        }
        return if (parts.isEmpty()) trimmed else parts.entries.joinToString("; ") { "${it.key}=${it.value}" }
    }

    /** 合并多个子域从 CookieManager 读出的 Cookie 字符串（后者覆盖同名键） */
    fun mergeCookies(vararg rawCookies: String?): String {
        val merged = linkedMapOf<String, String>()
        for (raw in rawCookies) {
            if (raw.isNullOrBlank()) continue
            for (segment in raw.split(';')) {
                val s = segment.trim()
                val eq = s.indexOf('=')
                if (eq <= 0) continue
                val k = s.substring(0, eq).trim()
                val v = s.substring(eq + 1).trim()
                if (k.isNotEmpty() && v.isNotEmpty()) {
                    merged[k] = v
                }
            }
        }
        return merged.entries.joinToString("; ") { "${it.key}=${it.value}" }
    }

    /** 将 Cookie 写入 WebView CookieManager，供抖音隐藏 WebView 等直接复用 */
    fun syncCookieToWebView(platform: VideoPlatform, cookie: String) {
        val origins = cookieOrigins(platform)
        if (origins.isEmpty() || cookie.isBlank()) return
        runCatching {
            val cm = CookieManager.getInstance()
            cm.setAcceptCookie(true)
            val pairs = cookie.split(';').mapNotNull { seg ->
                val s = seg.trim()
                if (s.indexOf('=') > 0) s else null
            }
            val primaryOrigin = origins.first()
            for (pair in pairs) {
                cm.setCookie(primaryOrigin, "$pair; Path=/")
            }
            cm.flush()
        }
    }

    /** 尝试调用内置解析器做登录态校验（小红书 / B站 / Pixiv 有真实探测，其余平台按非空有效放行） */
    suspend fun validateCookie(platform: VideoPlatform, cookie: String): Pair<Boolean, String> {
        val clean = normalizeCookie(cookie)
        if (clean.isBlank()) return false to ""
        val parser = VideoParsers.of(platform) ?: return true to ""
        val result = runCatching { parser.validateCookie(clean) }.getOrNull()
        return if (result != null) {
            true to result.trim()
        } else {
            false to ""
        }
    }
}
