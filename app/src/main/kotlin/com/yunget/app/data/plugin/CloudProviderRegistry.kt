package com.yunget.app.data.plugin

import android.content.Context
import com.yunget.app.BuildConfig
import dev.turbodl.plugin.runtime.ext.ProviderAdapter

/**
 * 统一的网盘/源服务提供者注册表（支持 PureHost 纯净本体模式）。
 *
 * 规则：
 * 1. 当 `BuildConfig.YUNGET_PURE_HOST == true`（纯净本体构建）时，内置网盘提供者全部关闭，
 *    仅外部 JS `CloudProvider` 插件生效。
 * 2. 当 `BuildConfig.YUNGET_PURE_HOST == false`（兼容过渡构建）时，已安装的外部 JS 插件
 *    **优先覆盖**同 id 或同 URL 匹配规则的内置实现，让用户可无缝热替换网盘协议。
 */
class CloudProviderRegistry(
    private val pureHostMode: Boolean = BuildConfig.YUNGET_PURE_HOST,
    private val pluginAdaptersProvider: () -> List<ProviderAdapter>,
) {
    constructor(context: Context) : this(
        pureHostMode = BuildConfig.YUNGET_PURE_HOST,
        pluginAdaptersProvider = {
            sharedPluginRuntime(context).providerAdapters().map { it.instance }
        },
    )

    data class BuiltinProviderSpec(
        val id: String,
        val name: String,
        val matchPatterns: List<String>,
    )

    data class ResolvedProvider(
        val id: String,
        val name: String,
        val fromPlugin: Boolean,
        val pluginAdapter: ProviderAdapter? = null,
        val capabilities: Set<String> = emptySet(),
    )

    private val builtins = LinkedHashMap<String, BuiltinProviderSpec>()

    fun registerBuiltin(spec: BuiltinProviderSpec) {
        if (pureHostMode) return
        builtins[spec.id] = spec
    }

    fun isPureHost(): Boolean = pureHostMode

    /** 列出所有生效的提供者：外部插件永远覆盖同 id 的内置实现。 */
    fun listProviders(): List<ResolvedProvider> {
        val merged = LinkedHashMap<String, ResolvedProvider>()
        if (!pureHostMode) {
            for (b in builtins.values) {
                merged[b.id] = ResolvedProvider(
                    id = b.id,
                    name = b.name,
                    fromPlugin = false,
                )
            }
        }
        for (adapter in pluginAdaptersProvider()) {
            val d = adapter.descriptor
            merged[d.id] = ResolvedProvider(
                id = d.id,
                name = d.name,
                fromPlugin = true,
                pluginAdapter = adapter,
                capabilities = d.capabilities,
            )
        }
        return merged.values.toList()
    }

    /** 按分享链接路由：外部插件优先，未命中且非 PureHost 时回退到内置。 */
    fun matchByUrl(url: String): ResolvedProvider? {
        val trimmed = url.trim()
        if (trimmed.isEmpty()) return null
        for (adapter in pluginAdaptersProvider()) {
            val d = adapter.descriptor
            if (d.matchPatterns.any { globMatch(it, trimmed) }) {
                return ResolvedProvider(
                    id = d.id,
                    name = d.name,
                    fromPlugin = true,
                    pluginAdapter = adapter,
                    capabilities = d.capabilities,
                )
            }
        }
        if (!pureHostMode) {
            for (b in builtins.values) {
                if (b.matchPatterns.any { globMatch(it, trimmed) }) {
                    return ResolvedProvider(
                        id = b.id,
                        name = b.name,
                        fromPlugin = false,
                    )
                }
            }
        }
        return null
    }

    fun findById(id: String): ResolvedProvider? {
        val candidates = canonicalAliases(id)
        for (adapter in pluginAdaptersProvider()) {
            val d = adapter.descriptor
            val dNorm = d.id.trim().lowercase().removePrefix("provider.")
            if (d.id.trim().lowercase() in candidates || dNorm in candidates) {
                return ResolvedProvider(
                    id = d.id,
                    name = d.name,
                    fromPlugin = true,
                    pluginAdapter = adapter,
                    capabilities = d.capabilities,
                )
            }
        }
        if (!pureHostMode) {
            for (cand in candidates) {
                val b = builtins[cand]
                if (b != null) {
                    return ResolvedProvider(id = b.id, name = b.name, fromPlugin = false)
                }
            }
        }
        return null
    }

    companion object {
        private val DRIVE_ALIAS_GROUPS: Map<String, Set<String>> = mapOf(
            "123" to setOf("123", "pan123", "provider.pan123"),
            "pan123" to setOf("123", "pan123", "provider.pan123"),
            "115" to setOf("115", "pan115", "provider.pan115"),
            "pan115" to setOf("115", "pan115", "provider.pan115"),
            "c139" to setOf("c139", "mobile139", "provider.mobile139"),
            "mobile139" to setOf("c139", "mobile139", "provider.mobile139"),
            "189" to setOf("189", "tianyi", "provider.tianyi"),
            "tianyi" to setOf("189", "tianyi", "provider.tianyi"),
            "ali" to setOf("ali", "aliyun", "provider.aliyun"),
            "aliyun" to setOf("ali", "aliyun", "provider.aliyun"),
            "ilanzou" to setOf("ilanzou", "lanzou", "provider.lanzou"),
            "lanzou" to setOf("ilanzou", "lanzou", "provider.lanzou"),
        )

        fun canonicalAliases(raw: String): Set<String> {
            val low = raw.trim().lowercase()
            if (low.isEmpty()) return emptySet()
            val base = low.removePrefix("provider.")
            val out = LinkedHashSet<String>()
            out.add(low)
            out.add(base)
            out.add("provider.$base")
            DRIVE_ALIAS_GROUPS[base]?.let { out.addAll(it) }
            return out
        }
        fun globMatch(pattern: String, target: String): Boolean {
            val p = pattern.trim()
            if (p.isEmpty()) return false
            val regexStr = buildString {
                append('^')
                for (ch in p) {
                    when (ch) {
                        '*' -> append(".*")
                        '?' -> append('.')
                        '.', '+', '(', ')', '[', ']', '{', '}', '^', '$', '|', '\\' -> {
                            append('\\')
                            append(ch)
                        }
                        else -> append(ch)
                    }
                }
                append('$')
            }
            return runCatching { Regex(regexStr, RegexOption.IGNORE_CASE).matches(target) }.getOrDefault(false)
        }
    }
}
