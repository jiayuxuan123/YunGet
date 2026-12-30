package com.yunget.app.data.plugin.kernel

import com.yunget.app.data.plugin.PluginSignature
import org.json.JSONObject
import java.io.File
import java.net.InetAddress
import java.net.URI
import java.util.Base64
import java.util.concurrent.ConcurrentHashMap

data class GrantPolicy(
    val pluginId: String,
    val allowedHttpHosts: Set<String> = emptySet(),
    val allowLoopbackForTest: Boolean = false,
    val allowedFsPaths: List<File> = emptyList(),
    val allowedAccounts: Map<String, Set<String>> = emptyMap(),
)

sealed class GrantDecision {
    data object Allow : GrantDecision()
    data class Deny(val reason: String) : GrantDecision()
}

/**
 * 参数级最小权限授权器（HTTP / FS / Account）。
 * 统一拦截来自 JS 与 WASM 沙箱的越权请求；默认全部拒绝。
 */
class CapabilityGranter {
    private val policies = ConcurrentHashMap<String, GrantPolicy>()

    fun setPolicy(policy: GrantPolicy) {
        policies[policy.pluginId.trim()] = policy
    }

    fun getPolicy(pluginId: String): GrantPolicy? = policies[pluginId.trim()]

    fun revokeAll(pluginId: String) {
        policies.remove(pluginId.trim())
    }

    fun checkHttp(pluginId: String, rawUrl: String): GrantDecision {
        val policy = getPolicy(pluginId)
            ?: return GrantDecision.Deny("plugin $pluginId has no http host grants")
        if (policy.allowedHttpHosts.isEmpty()) {
            return GrantDecision.Deny("plugin $pluginId has empty http host grants")
        }
        val uri = runCatching { URI(rawUrl.trim()) }.getOrNull()
            ?: return GrantDecision.Deny("invalid url: $rawUrl")
        val scheme = uri.scheme?.lowercase()
        if (scheme != "http" && scheme != "https") {
            return GrantDecision.Deny("unsupported scheme: $scheme")
        }
        val host = uri.host?.lowercase()?.trim().orEmpty()
        if (host.isEmpty()) return GrantDecision.Deny("empty host in $rawUrl")

        if (!policy.allowLoopbackForTest && isBlockedHost(host)) {
            return GrantDecision.Deny("host $host is loopback/private/reserved")
        }
        val matched = policy.allowedHttpHosts.any { rawPat ->
            val pat = rawPat.trim().lowercase()
            when {
                pat.isEmpty() -> false
                pat == host -> true
                pat.startsWith(".") -> host.endsWith(pat) || host == pat.removePrefix(".")
                else -> false
            }
        }
        return if (matched) GrantDecision.Allow
        else GrantDecision.Deny("plugin $pluginId is not granted http host $host")
    }

    fun checkFs(pluginId: String, target: File): GrantDecision {
        val policy = getPolicy(pluginId)
            ?: return GrantDecision.Deny("plugin $pluginId has no fs grants")
        if (policy.allowedFsPaths.isEmpty()) {
            return GrantDecision.Deny("plugin $pluginId has empty fs grants")
        }
        val canonTarget = runCatching { target.canonicalFile }.getOrNull()
            ?: return GrantDecision.Deny("invalid target path: ${target.path}")
        val allowed = policy.allowedFsPaths.any { root ->
            val canonRoot = runCatching { root.canonicalFile }.getOrNull() ?: return@any false
            canonTarget.path == canonRoot.path || canonTarget.path.startsWith(canonRoot.path + File.separator)
        }
        return if (allowed) GrantDecision.Allow
        else GrantDecision.Deny("plugin $pluginId cannot access ${target.path}")
    }

    fun checkAccount(pluginId: String, providerId: String, accountId: String): GrantDecision {
        val policy = getPolicy(pluginId)
            ?: return GrantDecision.Deny("plugin $pluginId has no account grants")
        val prov = providerId.trim().lowercase()
        val acct = accountId.trim()
        if (prov.isEmpty() || acct.isEmpty() || acct == "*") {
            return GrantDecision.Deny("concrete providerId and accountId are required")
        }
        val allowed = policy.allowedAccounts[prov]?.contains(acct) == true
        return if (allowed) GrantDecision.Allow
        else GrantDecision.Deny("plugin $pluginId cannot access account $prov/$acct")
    }

    private fun isBlockedHost(host: String): Boolean {
        if (host == "localhost" || host.endsWith(".localhost") || host.endsWith(".local") || host == "metadata.google.internal") {
            return true
        }
        // Only resolve literal IP addresses offline so unit tests stay deterministic.
        val isLiteralIp = host.all { it.isDigit() || it == '.' || it == ':' || it in 'a'..'f' }
        if (!isLiteralIp) return false
        val ip = runCatching { InetAddress.getByName(host) }.getOrNull() ?: return false
        if (ip.isLoopbackAddress || ip.isSiteLocalAddress || ip.isLinkLocalAddress || ip.isMulticastAddress || ip.isAnyLocalAddress) {
            return true
        }
        val bytes = ip.address
        if (bytes.size == 4) {
            val b0 = bytes[0].toInt() and 0xff
            val b1 = bytes[1].toInt() and 0xff
            if (b0 == 100 && b1 in 64..127) return true
            if (b0 == 0 || b0 >= 224) return true
        }
        return false
    }
}

/**
 * 跨源别名注册表：仅用于检索/显示路由；安全主体永远返回调用者自身 ID，
 * 严禁跨源别名继承目标扩展的凭据、权限或信任等级。
 */
class AliasRegistry {
    private val aliases = ConcurrentHashMap<String, String>()

    fun register(aliasId: String, canonicalId: String) {
        val a = aliasId.trim()
        val c = canonicalId.trim()
        require(a.isNotEmpty() && c.isNotEmpty() && a != c) { "invalid alias binding" }
        aliases[a] = c
    }

    fun resolveCanonical(id: String): String? = aliases[id.trim()]

    fun resolveSecurityPrincipal(callerId: String): String = callerId.trim()
}

data class SignedRevocationList(
    val keyId: String,
    val payloadBytes: ByteArray,
    val signatureBase64: String,
)

/**
 * 签名吊销列表存储：复用 [PluginSignature.Ed25519]（API 24+ 与 JVM 单测通用）。
 */
class RevocationStore(
    private val trustedRawPublicKeys: Map<String, ByteArray>,
) {
    @Volatile private var version = 0
    @Volatile private var revokedKeyIds: Set<String> = emptySet()
    @Volatile private var revokedSha256: Set<String> = emptySet()
    @Volatile private var revokedPluginIds: Set<String> = emptySet()

    fun apply(signed: SignedRevocationList): Result<Unit> = runCatching {
        val pub = trustedRawPublicKeys[signed.keyId.trim()]
            ?: error("untrusted revocation keyId: ${signed.keyId}")
        val sig = Base64.getDecoder().decode(signed.signatureBase64.trim())
        require(PluginSignature.Ed25519.verify(signed.payloadBytes, sig, pub)) {
            "revocation Ed25519 signature verification failed"
        }
        val root = JSONObject(String(signed.payloadBytes, Charsets.UTF_8))
        val newVer = root.optInt("version", 0)
        require(newVer >= version) { "stale revocation version $newVer < $version" }

        version = newVer
        revokedKeyIds = jsonStringSet(root, "revokedKeyIds").map { it.lowercase() }.toSet()
        revokedSha256 = jsonStringSet(root, "revokedSha256").map { it.lowercase() }.toSet()
        revokedPluginIds = jsonStringSet(root, "revokedPluginIds").map { it.lowercase() }.toSet()
    }

    fun checkAllowed(pluginId: String, keyId: String, artifactSha256: String): GrantDecision {
        if (keyId.isNotBlank() && revokedKeyIds.contains(keyId.trim().lowercase())) {
            return GrantDecision.Deny("revoked signing key: $keyId")
        }
        if (artifactSha256.isNotBlank() && revokedSha256.contains(artifactSha256.trim().lowercase())) {
            return GrantDecision.Deny("revoked artifact digest: $artifactSha256")
        }
        if (pluginId.isNotBlank() && revokedPluginIds.contains(pluginId.trim().lowercase())) {
            return GrantDecision.Deny("revoked plugin: $pluginId")
        }
        return GrantDecision.Allow
    }

    private fun jsonStringSet(root: JSONObject, key: String): Set<String> {
        val arr = root.optJSONArray(key) ?: return emptySet()
        return buildSet {
            for (i in 0 until arr.length()) {
                val s = arr.optString(i).trim()
                if (s.isNotEmpty()) add(s)
            }
        }
    }
}
