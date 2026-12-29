package com.yunget.app.data.download

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.util.UUID

/**
 * 手机端推送任务到局域网 PC 云取（对应桌面端 `DesktopRelayServer`）。
 * 支持 HTTPS TLS 证书指纹钉扎与 `deliveryId` 幂等去重。
 */
internal object PcRelayClient {

    suspend fun push(
        endpoint: String,
        token: String,
        url: String,
        fileName: String = "",
        headers: Map<String, String> = emptyMap(),
        mode: String = "download",
        certFingerprint: String? = null,
        deliveryId: String = "dlv-${UUID.randomUUID().toString().take(12)}",
    ): Result<String> = withContext(Dispatchers.IO) {
        runCatching {
            val rawFp = certFingerprint?.trim().orEmpty()
            val hasPin = LanTlsPinning.isValidFingerprint(rawFp)
            if (rawFp.isNotEmpty()) {
                require(hasPin) { "TLS 证书指纹格式无效（应为 64 位 SHA-256 十六进制字符串）" }
            }
            val base = endpoint.trim().trimEnd('/').let {
                when {
                    it.startsWith("https://", true) -> it
                    it.startsWith("http://", true) -> it
                    hasPin -> "https://$it"
                    else -> "http://$it"
                }
            }
            val parsed = requireNotNull(base.toHttpUrlOrNull()) {
                "请输入有效的电脑端地址（如 https://192.168.1.10:17891）"
            }
            require(parsed.scheme == "http" || parsed.scheme == "https") { "仅支持 http 或 https 地址" }
            val targetUrl = "$base/enqueue"
            val payload = JSONObject()
                .put("url", url.trim())
                .put("fileName", fileName.trim())
                .put("mode", mode)
                .put("source", "android")
                .put("deliveryId", deliveryId)
            if (headers.isNotEmpty()) {
                val headersObj = JSONObject()
                headers.forEach { (k, v) -> if (k.isNotBlank() && v.isNotBlank()) headersObj.put(k, v) }
                if (headersObj.length() > 0) payload.put("headers", headersObj)
            }
            val req = Request.Builder()
                .url(targetUrl)
                .apply {
                    if (token.isNotBlank()) header("X-YunGet-Token", token.trim())
                }
                .post(payload.toString().toRequestBody("application/json; charset=utf-8".toMediaType()))
                .build()
            val client = LanTlsPinning.clientFor(rawFp)
            client.newCall(req).execute().use { resp ->
                if (resp.code == 401) error("配对令牌不匹配，请核对电脑端「设置 → 局域网推送」中的配对状态")
                check(resp.isSuccessful) { "电脑端返回 HTTP ${resp.code}" }
            }
            if (parsed.scheme == "https") {
                "已通过 TLS 加密推送到电脑端云取"
            } else {
                "已推送到电脑端云取（当前为局域网 HTTP 明文，建议改用 HTTPS + TLS 证书指纹配对）"
            }
        }
    }
}
