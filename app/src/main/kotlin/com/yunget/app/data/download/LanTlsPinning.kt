package com.yunget.app.data.download

import okhttp3.OkHttpClient
import java.net.Proxy
import java.security.MessageDigest
import java.security.SecureRandom
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManager
import javax.net.ssl.X509TrustManager

/**
 * 局域网跨设备 HTTPS TLS 证书指纹钉扎工具。
 *
 * 桌面端局域网中继使用自签名 ECDSA P-256 证书并通过配对码/二维码下发 64 位 SHA-256 证书指纹：
 * - 当客户端提供 `expectedFingerprintSha256` 时，严格校验服务端叶子证书的 DER SHA-256 与指纹完全一致，
 *   任何中间人或伪造证书一律拒绝握手；
 * - 未提供指纹时回落系统默认 TrustManager（绝不跳过校验）。
 */
internal object LanTlsPinning {
    private val defaultClient: OkHttpClient by lazy {
        OkHttpClient.Builder()
            .proxy(Proxy.NO_PROXY)
            .connectTimeout(5, TimeUnit.SECONDS)
            .readTimeout(10, TimeUnit.SECONDS)
            .writeTimeout(10, TimeUnit.SECONDS)
            .build()
    }

    private val pinnedCache = ConcurrentHashMap<String, OkHttpClient>()

    fun normalizeFingerprint(raw: String?): String =
        raw.orEmpty().replace(":", "").replace(" ", "").trim().lowercase()

    fun isValidFingerprint(raw: String?): Boolean {
        val norm = normalizeFingerprint(raw)
        return norm.length == 64 && norm.all { it in '0'..'9' || it in 'a'..'f' }
    }

    fun sha256Hex(cert: X509Certificate): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(cert.encoded)
        return digest.joinToString("") { "%02x".format(it) }
    }

    fun clientFor(expectedFingerprintSha256: String?): OkHttpClient {
        val norm = normalizeFingerprint(expectedFingerprintSha256)
        if (!isValidFingerprint(norm)) return defaultClient
        return pinnedCache.getOrPut(norm) { buildPinnedClient(norm) }
    }

    private fun buildPinnedClient(expectedHex: String): OkHttpClient {
        val trustManager = object : X509TrustManager {
            override fun checkClientTrusted(chain: Array<out X509Certificate>?, authType: String?) = Unit
            override fun checkServerTrusted(chain: Array<out X509Certificate>?, authType: String?) {
                val leaf = chain?.firstOrNull()
                    ?: throw CertificateException("LAN relay server presented no certificate")
                val actual = sha256Hex(leaf)
                if (!constantTimeEquals(actual, expectedHex)) {
                    throw CertificateException(
                        "LAN TLS certificate fingerprint mismatch (expected ${expectedHex.take(12)}…, got ${actual.take(12)}…)"
                    )
                }
            }

            override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
        }
        val sslContext = SSLContext.getInstance("TLS").apply {
            init(null, arrayOf<TrustManager>(trustManager), SecureRandom())
        }
        val verifier = HostnameVerifier { _, session ->
            val leaf = session.peerCertificates.firstOrNull() as? X509Certificate ?: return@HostnameVerifier false
            constantTimeEquals(sha256Hex(leaf), expectedHex)
        }
        return OkHttpClient.Builder()
            .proxy(Proxy.NO_PROXY)
            .connectTimeout(5, TimeUnit.SECONDS)
            .readTimeout(10, TimeUnit.SECONDS)
            .writeTimeout(10, TimeUnit.SECONDS)
            .sslSocketFactory(sslContext.socketFactory, trustManager)
            .hostnameVerifier(verifier)
            .build()
    }

    private fun constantTimeEquals(a: String, b: String): Boolean {
        if (a.length != b.length) return false
        var diff = 0
        for (i in a.indices) {
            diff = diff or (a[i].code xor b[i].code)
        }
        return diff == 0
    }
}
