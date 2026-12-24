package com.yunget.app.data.backup

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.Credentials
import okhttp3.Dns
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.net.InetAddress
import java.net.Proxy
import java.net.UnknownHostException
import java.util.concurrent.TimeUnit

/** Uses an exact WebDAV file URL. The server receives only the encrypted backup. */
class WebDavBackup internal constructor(
    url: String,
    private val user: String,
    private val serverPassword: String,
    private val httpClient: OkHttpClient,
) {
    constructor(url: String, user: String, serverPassword: String) : this(url, user, serverPassword, client)

    private val endpoint = requireNotNull(url.trim().toHttpUrlOrNull()) { "请输入完整的 HTTPS 备份文件地址" }

    init {
        require(endpoint.isHttps && endpoint.username.isEmpty() && endpoint.password.isEmpty() &&
            endpoint.query == null && endpoint.fragment == null && endpoint.pathSegments.last().isNotEmpty()
        ) { "请输入完整的 HTTPS 备份文件地址，账号和密码请单独填写" }
    }

    suspend fun upload(
        snapshot: JSONObject,
        password: String,
        forceOverwrite: Boolean = false,
    ) = withContext(Dispatchers.IO) {
        validate(snapshot)
        val encrypted = AuthCrypto.encrypt(snapshot.toString(), password)
        require(encrypted.length <= MAX_BYTES) { "备份超过大小限制" }
        val current = read()
        val body = encrypted.toRequestBody("application/octet-stream".toMediaType())
        val request = request().put(body)
        val etag = current?.etag?.trim()
        val lastModified = current?.lastModified?.trim()?.takeIf { it.isNotEmpty() }
        val hasValidEtag = isValidEtag(etag)
        var usedUnmodifiedSince = false
        if (current == null) {
            request.header("If-None-Match", "*")
        } else {
            if (!forceOverwrite) {
                validate(JSONObject(AuthCrypto.decrypt(current.content, password)))
            }
            if (hasValidEtag && etag != null) {
                request.header("If-Match", etag)
            } else if (lastModified != null) {
                // 坚果云等 WebDAV 服务端可能不返回 ETag；在已解密校验远端备份合法后，优先用 Last-Modified 兜底并发检查。
                request.header("If-Unmodified-Since", lastModified)
                usedUnmodifiedSince = true
            }
        }
        httpClient.newCall(request.build()).execute().use { response ->
            if (current == null && (response.code == 400 || response.code == 501 || response.code == 412)) {
                // 部分轻量 WebDAV 服务端不支持创建时的 If-None-Match: * 条件头：
                // 重新确认远端确无现有备份文件后，降级为无条件 PUT。
                val latest = read()
                if (latest != null) {
                    error("远端已存在备份文件，请重新读取后再上传")
                }
                httpClient.newCall(request().put(body).build()).execute().use { retryResponse ->
                    if (retryResponse.code == 412) error("远端备份已变化，请重新读取后再上传")
                    check(retryResponse.isSuccessful) { "上传失败（HTTP ${retryResponse.code}）" }
                }
                return@use
            }
            if (response.code == 412 && etag != null && isWeakEtag(etag)) {
                // RFC 7232 §3.1 规定 If-Match 必须用强比较，部分服务端（如 Nginx/Caddy）会拒绝弱 ETag 返回 412；
                // 重新读取确认远端 ETag 未变化后再走无条件 PUT，若确实变化仍报错拦截。
                val latest = read()
                if (latest == null || latest.etag?.trim() != etag) {
                    error("远端备份已变化，请重新读取后再上传")
                }
                httpClient.newCall(request().put(body).build()).execute().use { retryResponse ->
                    if (retryResponse.code == 412) error("远端备份已变化，请重新读取后再上传")
                    check(retryResponse.isSuccessful) { "上传失败（HTTP ${retryResponse.code}）" }
                }
                return@use
            }
            if (usedUnmodifiedSince && (response.code == 400 || response.code == 501)) {
                // 部分服务端不支持 If-Unmodified-Since 条件头；已校验远端备份合法后降级为无条件 PUT。
                httpClient.newCall(request().put(body).build()).execute().use { retryResponse ->
                    if (retryResponse.code == 412) error("远端备份已变化，请重新读取后再上传")
                    check(retryResponse.isSuccessful) { "上传失败（HTTP ${retryResponse.code}）" }
                }
                return@use
            }
            if (response.code == 412) error("远端备份已变化，请重新读取后再上传")
            check(response.isSuccessful) { "上传失败（HTTP ${response.code}）" }
        }
    }

    suspend fun download(password: String): JSONObject = withContext(Dispatchers.IO) {
        val current = read() ?: error("该地址还没有备份文件")
        JSONObject(AuthCrypto.decrypt(current.content, password)).also(::validate)
    }

    private data class FileVersion(
        val content: String,
        val etag: String?,
        val lastModified: String? = null,
    )

    private fun request() = Request.Builder().url(endpoint).apply {
        if (user.isNotBlank()) header("Authorization", Credentials.basic(user, serverPassword, Charsets.UTF_8))
    }

    private fun read(): FileVersion? = httpClient.newCall(request().get().build()).execute().use { response ->
        if (response.code == 404) return null
        check(response.isSuccessful) { "读取失败（HTTP ${response.code}）" }
        val body = checkNotNull(response.body) { "备份文件为空" }
        val source = body.source()
        require(!source.request(MAX_BYTES + 1L)) { "备份超过大小限制" }
        FileVersion(source.readUtf8(), response.header("ETag"), response.header("Last-Modified"))
    }

    private companion object {
        const val MAX_BYTES = 2 * 1024 * 1024
        val client = OkHttpClient.Builder()
            .proxy(Proxy.NO_PROXY)
            .followRedirects(false)
            .followSslRedirects(false)
            .callTimeout(25, TimeUnit.SECONDS)
            .addInterceptor(com.yunget.app.data.network.NetworkAnomalyObserver.interceptor())
            .dns(object : Dns {
                override fun lookup(hostname: String): List<InetAddress> {
                    if (hostname.equals("localhost", true) || hostname.endsWith(".localhost", true) ||
                        hostname.endsWith(".local", true)
                    ) throw UnknownHostException("备份地址必须使用公网主机")
                    val addresses = Dns.SYSTEM.lookup(hostname)
                    if (addresses.any { !publicAddress(it) }) throw UnknownHostException("备份地址必须使用公网主机")
                    return addresses
                }
            })
            .build()

        fun isWeakEtag(etag: String): Boolean = etag.startsWith("W/")

        fun isValidEtag(etag: String?): Boolean {
            val trimmed = etag?.trim() ?: return false
            val opaque = if (trimmed.startsWith("W/")) trimmed.substring(2) else trimmed
            return opaque.length >= 2 && opaque.startsWith('"') && opaque.endsWith('"')
        }

        fun validate(snapshot: JSONObject) {
            require(snapshot.optString("app") == "yunget_auth_backup" && snapshot.optInt("version") == 1 &&
                snapshot.optJSONArray("accounts") != null
            ) { "无法识别该云取备份" }
        }

        fun publicAddress(address: InetAddress): Boolean {
            if (address.isAnyLocalAddress || address.isLoopbackAddress || address.isLinkLocalAddress ||
                address.isSiteLocalAddress || address.isMulticastAddress
            ) return false
            val bytes = address.address.map { it.toInt() and 255 }
            if (bytes.size == 4) {
                val (a, b, c) = bytes
                return a in 1..223 && !(a == 100 && b in 64..127) &&
                    !(a == 192 && b == 0 && c in setOf(0, 2)) && !(a == 198 && b in setOf(18, 19)) &&
                    !(a == 198 && b == 51 && c == 100) && !(a == 203 && b == 0 && c == 113)
            }
            return (bytes[0] and 0xe0) == 0x20 &&
                !(bytes[0] == 0x20 && bytes[1] == 0x01 && bytes[2] == 0x0d && bytes[3] == 0xb8)
        }
    }
}
