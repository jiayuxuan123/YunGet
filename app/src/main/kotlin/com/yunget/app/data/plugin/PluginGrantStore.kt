package com.yunget.app.data.plugin

import android.content.Context
import dev.turbodl.plugin.js.JsCapability
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

/**
 * 按插件粒度的能力授权存储（最小权限默认）。
 *
 * 规则：
 * - 默认只开放 [MINIMAL_GRANTS]（`http`, `crypto`, `log`, `time`）。
 * - `storage`, `timer`, `account`, `secrets`, `fs`, `webview`, `ui`, `strategy`
 *   属于显式授权能力，必须由用户逐插件授予，绝不全局默认放开。
 * - 实际生效能力 = `(MINIMAL_GRANTS ∪ userApproved(pluginId)) ∩ HOST_CEILING`。
 */
class PluginGrantStore(private val file: File) {

    constructor(context: Context) : this(File(context.applicationContext.filesDir, "plugins/grants.json"))

    companion object {
        val MINIMAL_GRANTS: Set<JsCapability> = setOf(
            JsCapability.HTTP,
            JsCapability.CRYPTO,
            JsCapability.LOG,
            JsCapability.TIME,
        )

        val OPT_IN_CAPABILITIES: Set<JsCapability> = setOf(
            JsCapability.STORAGE,
            JsCapability.TIMER,
            JsCapability.SECRETS,
            JsCapability.ACCOUNT,
            JsCapability.FS,
            JsCapability.WEBVIEW,
            JsCapability.UI,
            JsCapability.STRATEGY,
        )

        /** 宿主允许向 JS 插件授予的能力总上限（不含 env）。 */
        val HOST_CEILING: Set<JsCapability> = MINIMAL_GRANTS + OPT_IN_CAPABILITIES

        fun parseCapability(raw: String): JsCapability? {
            val key = raw.trim().lowercase()
            return JsCapability.entries.firstOrNull { it.jsName == key }
        }

        fun capabilityLabel(cap: JsCapability): String = when (cap) {
            JsCapability.HTTP -> "网络请求"
            JsCapability.CRYPTO -> "加密与签名"
            JsCapability.LOG -> "日志输出"
            JsCapability.TIME -> "时钟"
            JsCapability.STORAGE -> "本地持久化存储"
            JsCapability.TIMER -> "定时回调"
            JsCapability.SECRETS -> "加密密钥存储"
            JsCapability.ACCOUNT -> "独立网盘账号库"
            JsCapability.FS -> "沙箱文件读写"
            JsCapability.WEBVIEW -> "网页脚本注入"
            JsCapability.UI -> "声明式设置面板"
            JsCapability.STRATEGY -> "下载策略调优"
            JsCapability.ENV -> "环境变量"
        }
    }

    private val lock = Any()

    fun approvedOptInGrants(pluginId: String): Set<JsCapability> = synchronized(lock) {
        val root = readRoot()
        val arr = root.optJSONArray(pluginId) ?: return emptySet()
        buildSet {
            for (i in 0 until arr.length()) {
                val cap = parseCapability(arr.optString(i)) ?: continue
                if (cap in OPT_IN_CAPABILITIES) add(cap)
            }
        }
    }

    fun setApprovedOptInGrants(pluginId: String, grants: Set<JsCapability>) = synchronized(lock) {
        val filtered = grants.filter { it in OPT_IN_CAPABILITIES }.sortedBy { it.jsName }
        val root = readRoot()
        if (filtered.isEmpty()) {
            root.remove(pluginId)
        } else {
            root.put(pluginId, JSONArray(filtered.map { it.jsName }))
        }
        writeRoot(root)
    }

    fun setGrant(pluginId: String, capability: JsCapability, granted: Boolean): Set<JsCapability> = synchronized(lock) {
        if (capability !in OPT_IN_CAPABILITIES) return effectiveGrants(pluginId)
        val current = approvedOptInGrants(pluginId).toMutableSet()
        if (granted) current.add(capability) else current.remove(capability)
        setApprovedOptInGrants(pluginId, current)
        effectiveGrants(pluginId)
    }

    fun purge(pluginId: String) = synchronized(lock) {
        val root = readRoot()
        if (root.has(pluginId)) {
            root.remove(pluginId)
            writeRoot(root)
        }
    }

    /** 返回该插件实际获批的有效能力集（绝不越过宿主上限）。 */
    fun effectiveGrants(pluginId: String): Set<JsCapability> =
        (MINIMAL_GRANTS + approvedOptInGrants(pluginId)) intersect HOST_CEILING

    /** 返回插件在脚本里声明了、但尚未获得用户批准的扩展能力，供界面提示一键授权。 */
    fun pendingCapabilities(pluginId: String, declaredNames: Collection<String>): List<JsCapability> {
        val effective = effectiveGrants(pluginId)
        return declaredNames
            .mapNotNull { parseCapability(it) }
            .distinct()
            .filter { it in OPT_IN_CAPABILITIES && it !in effective }
    }

    private fun readRoot(): JSONObject {
        if (!file.isFile) return JSONObject()
        return runCatching { JSONObject(file.readText(Charsets.UTF_8)) }.getOrElse { JSONObject() }
    }

    private fun writeRoot(root: JSONObject) {
        file.parentFile?.mkdirs()
        val tmp = File(file.parentFile, "${file.name}.tmp")
        tmp.writeText(root.toString(2), Charsets.UTF_8)
        if (!tmp.renameTo(file)) {
            file.writeText(root.toString(2), Charsets.UTF_8)
            tmp.delete()
        }
    }
}
