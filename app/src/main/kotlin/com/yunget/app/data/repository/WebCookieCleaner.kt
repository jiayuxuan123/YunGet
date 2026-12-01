package com.yunget.app.data.repository

import android.webkit.CookieManager
import android.webkit.WebStorage
import androidx.webkit.WebStorageCompat
import androidx.webkit.WebViewFeature

/**
 * 按平台域名精准清理 WebView Cookie 与站点存储，避免退出某一个网盘时误清其他全部已登录网盘的会话。
 */
internal object WebCookieCleaner {
    fun clearDomains(domains: List<String>, clearStorage: Boolean = false) {
        val cm = runCatching { CookieManager.getInstance() }.getOrNull()
        if (cm != null) {
            for (domain in domains) {
                val url = if (domain.startsWith("http://") || domain.startsWith("https://")) {
                    domain
                } else {
                    "https://$domain/"
                }
                val host = domain.removePrefix("https://").removePrefix("http://").substringBefore('/')
                val raw = runCatching { cm.getCookie(url) }.getOrNull().orEmpty()
                if (raw.isBlank()) continue
                for (part in raw.split(';')) {
                    val name = part.trim().substringBefore('=').trim()
                    if (name.isEmpty()) continue
                    cm.setCookie(url, "$name=; Max-Age=0; path=/")
                    cm.setCookie(url, "$name=; Max-Age=0; domain=$host; path=/")
                    val rootDomain = host.split('.').takeLast(2).joinToString(".")
                    if (rootDomain.contains('.') && rootDomain != host) {
                        cm.setCookie(url, "$name=; Max-Age=0; domain=.$rootDomain; path=/")
                    }
                }
            }
            runCatching { cm.flush() }
        }
        if (clearStorage && WebViewFeature.isFeatureSupported(WebViewFeature.DELETE_BROWSING_DATA)) {
            val storage = runCatching { WebStorage.getInstance() }.getOrNull() ?: return
            for (domain in domains) {
                val site = if (domain.startsWith("http://") || domain.startsWith("https://")) domain else "https://$domain"
                runCatching { WebStorageCompat.deleteBrowsingDataForSite(storage, site) {} }
            }
        }
    }
}
