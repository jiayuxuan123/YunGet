package com.yunget.app.data.plugin.creator

import com.yunget.app.data.plugin.kernel.AliasRegistry
import com.yunget.app.data.plugin.kernel.CapabilityGranter
import com.yunget.app.data.plugin.kernel.GrantDecision
import java.util.ArrayDeque

/**
 * 隔离式 AI 创作模式闸门：默认关闭，且严禁任何外部配置/插件/消息绕过。
 */
class CreatorModeGate {
    @Volatile
    private var enabled: Boolean = false

    fun isEnabled(): Boolean = enabled

    fun setUserConfirmedEnabled(userExplicit: Boolean) {
        enabled = userExplicit
    }

    fun tryOverrideFromExternal(source: String): Result<Unit> =
        Result.failure(SecurityException("creator_mode_external_override_denied: $source"))
}

data class WaterfallSpan(
    val timestampMs: Long,
    val pluginId: String,
    val operation: String,
    val stage: String,
    val durationMs: Long,
    val status: String, // ok | denied | error
    val deniedReason: String = "",
)

class DevToolsWaterfall(private val capacity: Int = 256) {
    private val deque = ArrayDeque<WaterfallSpan>()

    @Synchronized
    fun record(span: WaterfallSpan) {
        if (deque.size >= capacity) deque.removeFirst()
        deque.addLast(span)
    }

    @Synchronized
    fun listByPlugin(pluginId: String = ""): List<WaterfallSpan> =
        if (pluginId.isBlank()) deque.toList()
        else deque.filter { it.pluginId == pluginId }

    @Synchronized
    fun summary(): Map<String, Int> = mapOf(
        "total" to deque.size,
        "ok" to deque.count { it.status == "ok" },
        "denied" to deque.count { it.status == "denied" },
        "error" to deque.count { it.status == "error" },
    )
}

data class FakeAccount(
    val providerId: String,
    val accountId: String,
    val displayName: String,
    val synthetic: Boolean = true,
)

/**
 * 隔离式创作沙箱：仅提供合成假数据，100% 拦截真实账号读取与未受信原生代码执行。
 */
class CreatorSandbox(
    val gate: CreatorModeGate = CreatorModeGate(),
    val waterfall: DevToolsWaterfall = DevToolsWaterfall(),
    val aliases: AliasRegistry = AliasRegistry(),
) {
    val fakeAccounts: List<FakeAccount> = listOf(
        FakeAccount("quark", "fake-quark-001", "测试虚构夸克账号"),
        FakeAccount("lanzou", "fake-lanzou-001", "测试虚构蓝奏账号"),
    )

    fun readRealAccount(pluginId: String, providerId: String, accountId: String): Result<Nothing> {
        val reason = "creator_sandbox_real_account_denied: $providerId/$accountId"
        waterfall.record(
            WaterfallSpan(System.currentTimeMillis(), pluginId, "host.read_real_account", "security_gate", 0, "denied", reason)
        )
        return Result.failure(SecurityException(reason))
    }

    fun executeNativeArtifact(pluginId: String, artifactPath: String): Result<Nothing> {
        val reason = "creator_sandbox_untrusted_native_denied: $artifactPath"
        waterfall.record(
            WaterfallSpan(System.currentTimeMillis(), pluginId, "native.exec_untrusted", "security_gate", 0, "denied", reason)
        )
        return Result.failure(SecurityException(reason))
    }

    fun checkAliasAccess(
        granter: CapabilityGranter,
        callerId: String,
        targetProvider: String,
        targetAccount: String,
    ): GrantDecision {
        val principal = aliases.resolveSecurityPrincipal(callerId)
        val decision = granter.checkAccount(principal, targetProvider, targetAccount)
        if (decision is GrantDecision.Deny) {
            waterfall.record(
                WaterfallSpan(System.currentTimeMillis(), callerId, "alias.check_account", "isolation", 0, "denied", decision.reason)
            )
        }
        return decision
    }
}
