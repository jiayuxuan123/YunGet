package com.yunget.app.data.plugin.wasm

import com.yunget.app.data.plugin.kernel.CapabilityGranter
import com.yunget.app.data.plugin.kernel.GrantDecision
import org.json.JSONObject

/**
 * 与桌面端 `internal/wasmrt` 100% 对齐的 WASM ABI v1 宿主封装。
 */
class WasmPluginRuntime(
    private val pluginId: String,
    wasmBytes: ByteArray,
    private val granter: CapabilityGranter,
    private val hostHandler: ((cap: String, url: String) -> ByteArray?)? = null,
    maxMemoryPages: Int = WasmInstance.DEFAULT_MAX_MEMORY_PAGES,
    maxFuel: Long = WasmInstance.DEFAULT_MAX_FUEL,
) {
    private val instance = WasmInstance(
        bytes = wasmBytes,
        maxMemoryPages = maxMemoryPages,
        maxFuel = maxFuel,
        hostCall = { reqBytes, _ -> handleHostCall(reqBytes) },
    )

    init {
        val ver = instance.call("yg_abi_version").toInt()
        require(ver == SUPPORTED_ABI_VERSION) { "unsupported WASM ABI version: $ver" }
    }

    fun manifest(): String {
        instance.resetFuel()
        val packed = instance.call("yg_manifest")
        return readPackedString(packed)
    }

    @Synchronized
    fun invoke(op: String, payloadJson: String): String {
        instance.resetFuel()
        val opBytes = op.toByteArray(Charsets.UTF_8)
        val reqBytes = payloadJson.toByteArray(Charsets.UTF_8)
        val opPtr = allocAndWrite(opBytes)
        val reqPtr = allocAndWrite(reqBytes)
        return try {
            val packed = instance.call(
                "yg_invoke",
                opPtr.toLong(),
                opBytes.size.toLong(),
                reqPtr.toLong(),
                reqBytes.size.toLong(),
            )
            readPackedString(packed)
        } finally {
            instance.call("yg_free", reqPtr.toLong(), reqBytes.size.toLong())
            instance.call("yg_free", opPtr.toLong(), opBytes.size.toLong())
        }
    }

    private fun handleHostCall(reqBytes: ByteArray): ByteArray? {
        val root = runCatching { JSONObject(String(reqBytes, Charsets.UTF_8)) }.getOrNull() ?: return null
        val cap = root.optString("cap").trim().lowercase()
        val url = root.optString("url")
        val decision = when (cap) {
            "http" -> granter.checkHttp(pluginId, url)
            "account" -> granter.checkAccount(pluginId, root.optString("providerId"), root.optString("accountId"))
            else -> GrantDecision.Deny("unsupported cap: $cap")
        }
        if (decision is GrantDecision.Deny) return null
        return hostHandler?.invoke(cap, url) ?: """{"allowed":true}""".toByteArray(Charsets.UTF_8)
    }

    private fun allocAndWrite(data: ByteArray): Int {
        if (data.isEmpty()) return 0
        val ptr = instance.call("yg_alloc", data.size.toLong()).toInt()
        require(ptr != 0) { "yg_alloc(${data.size}) returned null" }
        instance.writeMemory(ptr, data)
        return ptr
    }

    private fun readPackedString(packed: Long): String {
        val ptr = (packed ushr 32).toInt()
        val len = (packed and 0xffffffffL).toInt()
        if (len == 0) return ""
        return String(instance.readMemory(ptr, len), Charsets.UTF_8)
    }

    companion object {
        const val SUPPORTED_ABI_VERSION = 1
    }
}
