package com.yunget.app.data.network

import com.yunget.app.data.network.model.ShareFile
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.math.BigInteger
import java.net.URI
import java.net.URLEncoder
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.concurrent.ConcurrentHashMap
import javax.crypto.Cipher
import javax.crypto.Mac
import javax.crypto.spec.IvParameterSpec
import javax.crypto.spec.SecretKeySpec

data class ExternalDriveAccountInfo(
    val nickname: String,
    val usedBytes: Long = 0L,
    val totalBytes: Long = 0L,
    val payloadJson: String,
)

data class ExternalDriveDownload(
    val url: String,
    val fileName: String,
    val size: Long = 0L,
    val headers: Map<String, String> = emptyMap(),
)

data class ExternalDriveListResult(
    val files: List<ShareFile>,
    val updatedPayloadJson: String? = null,
)

data class ExternalDriveDownloadResult(
    val download: ExternalDriveDownload,
    val updatedPayloadJson: String? = null,
)

interface NativeExternalDriveClient {
    val platform: String
    val rootFolderId: String
    suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo
    suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult
    suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult
}

object NativeExternalDriveRegistry {
    fun clientFor(
        platform: String,
        clientProvider: () -> OkHttpClient = { CoreHttp.client() },
    ): NativeExternalDriveClient? = when (platform.lowercase()) {
        "aliyun" -> AliyunDriveClient(clientProvider)
        "tianyi" -> TianyiDriveClient(clientProvider)
        "pikpak" -> PikPakDriveClient(clientProvider)
        "weiyun" -> WeiyunDriveClient(clientProvider)
        "wopan" -> WopanDriveClient(clientProvider)
        "ctfile" -> CtfileDriveClient(clientProvider)
        else -> null
    }

    fun isNativeSupported(platform: String): Boolean = platform.lowercase() in setOf(
        "feijipan", "aliyun", "tianyi", "pikpak", "weiyun", "wopan", "ctfile",
    )
}

private val JSON_MEDIA = "application/json; charset=utf-8".toMediaType()
private const val DESKTOP_UA =
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
private const val MOBILE_UA =
    "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"

private fun parseJsonObjectSafe(raw: String): JSONObject? =
    runCatching { JSONObject(raw.trim()) }.getOrNull()

private fun extractCookieValue(cookie: String, name: String): String {
    for (part in cookie.split(';')) {
        val trimmed = part.trim()
        val idx = trimmed.indexOf('=')
        if (idx > 0 && trimmed.substring(0, idx).trim().equals(name, ignoreCase = true)) {
            return trimmed.substring(idx + 1).trim()
        }
    }
    return ""
}

private fun parseCookieMap(cookie: String): LinkedHashMap<String, String> {
    val map = LinkedHashMap<String, String>()
    for (part in cookie.split(';')) {
        val trimmed = part.trim()
        val idx = trimmed.indexOf('=')
        if (idx > 0) {
            val k = trimmed.substring(0, idx).trim()
            val v = trimmed.substring(idx + 1).trim()
            if (k.isNotEmpty()) map[k] = v
        }
    }
    return map
}

private fun formatCookieMap(map: Map<String, String>): String =
    map.entries.filter { it.key.isNotBlank() && it.value.isNotBlank() }.joinToString("; ") { "${it.key}=${it.value}" }

private fun md5Hex(text: String): String =
    MessageDigest.getInstance("MD5").digest(text.toByteArray(Charsets.UTF_8))
        .joinToString("") { "%02x".format(it) }

private fun sha256Bytes(data: ByteArray): ByteArray =
    MessageDigest.getInstance("SHA-256").digest(data)

private fun extractJwtField(jwt: String, field: String): String {
    val parts = jwt.split('.')
    if (parts.size < 2) return ""
    return runCatching {
        val payload = parts[1].replace('-', '+').replace('_', '/')
        val padded = payload + "=".repeat((4 - payload.length % 4) % 4)
        JSONObject(String(CoreBase64.decode(padded), Charsets.UTF_8)).optString(field)
    }.getOrDefault("")
}

internal fun computeWeiyunGtk(cookie: String): String {
    val wyc = extractCookieValue(cookie, "wyctoken")
    if (wyc.isNotBlank()) return wyc
    val key = extractCookieValue(cookie, "p_skey").ifBlank { extractCookieValue(cookie, "skey") }
    if (key.isBlank()) return "5381"
    var hash = 5381L
    for (ch in key) {
        hash += (hash shl 5) + ch.code.toLong()
    }
    return (hash and 0x7fffffffL).toString()
}

// =========================================================================
// 纯 Kotlin secp256k1 + RFC6979 low-s ECDSA 签名器（阿里云盘设备签名）
// =========================================================================
internal object AliyunDeviceSigner {
    const val APP_ID = "5dde4e1bdf9e4966b387ba58f4b3fdc3"
    private val P = BigInteger("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEFFFFFC2F", 16)
    private val N = BigInteger("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEBAAEDCE6AF48A03BBFD25E8CD0364141", 16)
    private val HALF_N = N.shiftRight(1)
    private val GX = BigInteger("79BE667EF9DCBBAC55A06295CE870B07029BFCDB2DCE28D959F2815B16F81798", 16)
    private val GY = BigInteger("483ADA7726A3C4655DA4FBFC0E1108A8FD17B448A68554199C47D08FFB10D4B8", 16)
    private val ZERO = BigInteger.ZERO
    private val TWO = BigInteger.valueOf(2)
    private val THREE = BigInteger.valueOf(3)
    private val RNG = SecureRandom()

    data class Signed(val signature: String, val publicKey: String)
    private data class Point(val x: BigInteger?, val y: BigInteger?) {
        val isInfinity: Boolean get() = x == null || y == null
    }
    private val INFINITY = Point(null, null)
    private val G = Point(GX, GY)

    fun generatePrivateKey(): String {
        val buf = ByteArray(32)
        while (true) {
            RNG.nextBytes(buf)
            val d = BigInteger(1, buf)
            if (d > ZERO && d < N) return toHex64(d)
        }
    }

    fun sign(privateKeyHex: String, deviceId: String, userId: String, nonce: Int = 0): Signed {
        val d = BigInteger(privateKeyHex, 16)
        require(d > ZERO && d < N) { "阿里云盘设备密钥无效" }
        val digest = sha256Bytes("$APP_ID:$deviceId:$userId:$nonce".toByteArray(Charsets.UTF_8))
        val z = BigInteger(1, digest).mod(N)
        val k = rfc6979K(d, digest)
        val rPoint = mul(G, k)
        val r = rPoint.x!!.mod(N)
        var s = k.modInverse(N).multiply(z.add(r.multiply(d)).mod(N)).mod(N)
        var recId = (if (rPoint.y!!.testBit(0)) 1 else 0) or (if (rPoint.x >= N) 2 else 0)
        if (s > HALF_N) {
            s = N.subtract(s)
            recId = recId xor 1
        }
        val pub = mul(G, d)
        val pubKey = "04${toHex64(pub.x!!)}${toHex64(pub.y!!)}"
        val sig = "${toHex64(r)}${toHex64(s)}${"%02x".format(recId)}"
        return Signed(sig, pubKey)
    }

    private fun rfc6979K(d: BigInteger, hash: ByteArray): BigInteger {
        val xBytes = toFixed32(d)
        val h1 = toFixed32(BigInteger(1, hash).mod(N))
        var v = ByteArray(32) { 0x01 }
        var k = ByteArray(32) { 0x00 }
        k = hmacSha256(k, v + byteArrayOf(0x00) + xBytes + h1)
        v = hmacSha256(k, v)
        k = hmacSha256(k, v + byteArrayOf(0x01) + xBytes + h1)
        v = hmacSha256(k, v)
        while (true) {
            v = hmacSha256(k, v)
            val cand = BigInteger(1, v)
            if (cand > ZERO && cand < N) return cand
            k = hmacSha256(k, v + byteArrayOf(0x00))
            v = hmacSha256(k, v)
        }
    }

    private fun hmacSha256(key: ByteArray, data: ByteArray): ByteArray {
        val mac = Mac.getInstance("HmacSHA256")
        mac.init(SecretKeySpec(key, "HmacSHA256"))
        return mac.doFinal(data)
    }

    private fun add(p1: Point, p2: Point): Point {
        if (p1.isInfinity) return p2
        if (p2.isInfinity) return p1
        if (p1.x == p2.x) {
            if (p1.y == p2.y && p1.y != ZERO) return dbl(p1)
            return INFINITY
        }
        val dx = p2.x!!.subtract(p1.x!!).mod(P)
        val dy = p2.y!!.subtract(p1.y!!).mod(P)
        val lam = dy.multiply(dx.modInverse(P)).mod(P)
        val x3 = lam.multiply(lam).subtract(p1.x).subtract(p2.x).mod(P)
        val y3 = lam.multiply(p1.x.subtract(x3)).subtract(p1.y).mod(P)
        return Point(x3, y3)
    }

    private fun dbl(p: Point): Point {
        if (p.isInfinity || p.y == ZERO) return INFINITY
        val lam = THREE.multiply(p.x!!).multiply(p.x).multiply(TWO.multiply(p.y!!).modInverse(P)).mod(P)
        val x3 = lam.multiply(lam).subtract(TWO.multiply(p.x)).mod(P)
        val y3 = lam.multiply(p.x.subtract(x3)).subtract(p.y).mod(P)
        return Point(x3, y3)
    }

    private fun mul(base: Point, scalar: BigInteger): Point {
        var result = INFINITY
        var addend = base
        var k = scalar
        while (k > ZERO) {
            if (k.testBit(0)) result = add(result, addend)
            addend = dbl(addend)
            k = k.shiftRight(1)
        }
        return result
    }

    private fun toFixed32(v: BigInteger): ByteArray {
        val raw = v.toByteArray()
        val out = ByteArray(32)
        val start = if (raw.size > 32) raw.size - 32 else 0
        val len = raw.size - start
        System.arraycopy(raw, start, out, 32 - len, len)
        return out
    }

    private fun toHex64(v: BigInteger): String =
        v.toString(16).padStart(64, '0').takeLast(64)
}

// =========================================================================
// 1. 阿里云盘 (api.alipan.com / api.aliyundrive.com / auth.aliyundrive.com)
// =========================================================================
class AliyunDriveClient(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
) : NativeExternalDriveClient {
    override val platform = "aliyun"
    override val rootFolderId = "root"

    private data class Session(
        val accessToken: String,
        val refreshToken: String,
        val driveId: String,
        val nickname: String,
        val userId: String,
        val deviceId: String,
        val devicePrivateKey: String,
    )

    private val registeredSessions = ConcurrentHashMap<String, Long>()

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            val trimmed = rawCredential.trim()
            val json = parseJsonObjectSafe(trimmed)
            var accessToken = json?.optString("access_token").orEmpty()
                .ifBlank { json?.optString("accessToken").orEmpty() }
            var refreshToken = json?.optString("refresh_token").orEmpty()
                .ifBlank { json?.optString("refreshToken").orEmpty() }
            var driveId = json?.optString("resource_drive_id").orEmpty()
                .ifBlank { json?.optString("default_drive_id").orEmpty() }
                .ifBlank { json?.optString("drive_id").orEmpty() }
            var nickname = json?.optString("nick_name").orEmpty()
                .ifBlank { json?.optString("user_name").orEmpty() }
                .ifBlank { json?.optString("nickname").orEmpty() }
            var userId = json?.optString("user_id").orEmpty()
            val deviceId = json?.optString("device_id").orEmpty().ifBlank { CoreDeviceIds.randomHex32() }
            val devicePrivateKey = json?.optString("device_private_key").orEmpty()
                .takeIf { it.matches(Regex("^[0-9a-fA-F]{64}$")) }
                ?: AliyunDeviceSigner.generatePrivateKey()

            if (json == null) {
                if (trimmed.count { it == '.' } == 2 && trimmed.length > 60) {
                    accessToken = trimmed.removePrefix("Bearer ").trim()
                } else if (trimmed.length >= 20 && !trimmed.contains(' ')) {
                    refreshToken = trimmed
                }
            }

            if (accessToken.isBlank() && refreshToken.isBlank()) {
                throw IllegalStateException("未检测到阿里云盘登录 Token，请完成登录后保存或手动粘贴 refresh_token")
            }

            if (accessToken.isBlank() && refreshToken.isNotBlank()) {
                val refreshed = refreshAccessToken(refreshToken, deviceId, devicePrivateKey)
                accessToken = refreshed.accessToken
                refreshToken = refreshed.refreshToken
                if (driveId.isBlank()) driveId = refreshed.driveId
                if (nickname.isBlank()) nickname = refreshed.nickname
                if (userId.isBlank()) userId = refreshed.userId
            }

            var session = Session(accessToken, refreshToken, driveId, nickname, userId, deviceId, devicePrivateKey)
            var user = runCatching { fetchUserAndQuota(session) }.getOrNull()
            if (user == null && refreshToken.isNotBlank()) {
                val refreshed = refreshAccessToken(refreshToken, deviceId, devicePrivateKey)
                session = session.copy(
                    accessToken = refreshed.accessToken,
                    refreshToken = refreshed.refreshToken,
                    driveId = driveId.ifBlank { refreshed.driveId },
                    userId = userId.ifBlank { refreshed.userId },
                )
                user = fetchUserAndQuota(session)
            }
            val info = user ?: throw IllegalStateException("阿里云盘登录态已失效，请重新登录或更新 refresh_token")
            val finalDrive = session.driveId.ifBlank { info.driveId }
            val finalNick = session.nickname.ifBlank { info.nickname }.ifBlank { "阿里云盘用户" }
            val finalUserId = info.userId.ifBlank { session.userId }.ifBlank { extractJwtField(session.accessToken, "sub") }
            val finalSession = session.copy(driveId = finalDrive, nickname = finalNick, userId = finalUserId)
            runCatching { ensureDeviceSession(finalSession, force = true) }
            val normalized = encodeSession(finalSession, info.usedBytes, info.totalBytes)
            ExternalDriveAccountInfo(finalNick, info.usedBytes, info.totalBytes, normalized)
        }

    override suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult =
        withContext(Dispatchers.IO) {
            var session = parseSession(payloadJson)
            var updated: String? = null
            if (parseJsonObjectSafe(payloadJson)?.optString("device_private_key").isNullOrBlank()) {
                updated = encodeSession(session)
            }
            val targetParent = parentId.ifBlank { rootFolderId }

            fun queryOnce(s: Session): List<ShareFile> {
                ensureDeviceSession(s)
                val all = mutableListOf<ShareFile>()
                var marker = ""
                repeat(40) {
                    val body = JSONObject()
                        .put("drive_id", s.driveId)
                        .put("parent_file_id", targetParent)
                        .put("limit", 200)
                        .put("all", false)
                        .put("fields", "*")
                        .put("order_by", "updated_at")
                        .put("order_direction", "DESC")
                        .apply { if (marker.isNotBlank()) put("marker", marker) }
                    val resp = postSigned("https://api.alipan.com/adrive/v3/file/list", body, s)
                    val items = resp.optJSONArray("items") ?: JSONArray()
                    for (i in 0 until items.length()) {
                        val obj = items.optJSONObject(i) ?: continue
                        val fid = obj.optString("file_id")
                        val name = obj.optString("name")
                        if (fid.isBlank() || name.isBlank()) continue
                        all += ShareFile(
                            fid = fid,
                            fname = name,
                            fsize = obj.optLong("size", 0L),
                            isdir = obj.optString("type") == "folder",
                            pdirFid = obj.optString("parent_file_id", targetParent),
                            fidToken = obj.optString("content_hash"),
                            modifyTime = obj.optString("updated_at"),
                        )
                    }
                    marker = resp.optString("next_marker")
                    if (marker.isBlank()) return all.sortedWith(compareByDescending<ShareFile> { it.isdir }.thenBy { it.fname.lowercase() })
                }
                return all.sortedWith(compareByDescending<ShareFile> { it.isdir }.thenBy { it.fname.lowercase() })
            }

            val files = try {
                queryOnce(session)
            } catch (e: UnauthorizedException) {
                if (session.refreshToken.isBlank()) throw IllegalStateException("阿里云盘登录已过期，请重新登录", e)
                val refreshed = refreshAccessToken(session.refreshToken, session.deviceId, session.devicePrivateKey)
                session = session.copy(
                    accessToken = refreshed.accessToken,
                    refreshToken = refreshed.refreshToken,
                    driveId = session.driveId.ifBlank { refreshed.driveId },
                    userId = session.userId.ifBlank { refreshed.userId },
                )
                updated = encodeSession(session)
                queryOnce(session)
            }
            ExternalDriveListResult(files, updated)
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            var session = parseSession(payloadJson)
            var updated: String? = null

            fun fetchUrl(s: Session): ExternalDriveDownload {
                ensureDeviceSession(s)
                val body = JSONObject()
                    .put("drive_id", s.driveId)
                    .put("file_id", file.fid)
                    .put("expire_sec", 14400)
                var url = ""
                var size = file.fsize
                for (canary in listOf("client=web,app=adrive,version=v6.8.12", "client=Android,app=adrive,version=v4.1.0")) {
                    if (url.startsWith("http://") || url.startsWith("https://")) break
                    runCatching {
                        val resp = postSigned(
                            "https://api.alipan.com/v2/file/get_download_url",
                            body,
                            s,
                            canary = canary,
                        )
                        url = resp.optString("download_url")
                            .ifBlank { resp.optString("cdn_url") }
                            .ifBlank { resp.optString("url") }
                            .ifBlank { resp.optString("internal_url") }
                        size = resp.optLong("size", file.fsize)
                    }.onFailure { err ->
                        if (err is UnauthorizedException) throw err
                    }
                }
                if (!url.startsWith("http://") && !url.startsWith("https://")) {
                    // 回退 /v2/file/get，仅取 download_url 防止误把缩略图 url 当原文件
                    val fallback = postSigned(
                        "https://api.alipan.com/v2/file/get",
                        JSONObject()
                            .put("drive_id", s.driveId)
                            .put("file_id", file.fid)
                            .put("fields", "*")
                            .put("url_expire_sec", 14400),
                        s,
                        canary = "client=web,app=adrive,version=v6.8.12",
                    )
                    url = fallback.optString("download_url")
                    size = fallback.optLong("size", size)
                }
                if (!url.startsWith("http://") && !url.startsWith("https://")) {
                    throw IllegalStateException("阿里云盘未返回有效下载地址")
                }
                return ExternalDriveDownload(
                    url = url,
                    fileName = file.fname,
                    size = size,
                    headers = mapOf(
                        "User-Agent" to DESKTOP_UA,
                        "Referer" to "https://www.alipan.com/",
                    ),
                )
            }

            val download = try {
                fetchUrl(session)
            } catch (e: UnauthorizedException) {
                if (session.refreshToken.isBlank()) throw IllegalStateException("阿里云盘登录已过期，请重新登录", e)
                val refreshed = refreshAccessToken(session.refreshToken, session.deviceId, session.devicePrivateKey)
                session = session.copy(
                    accessToken = refreshed.accessToken,
                    refreshToken = refreshed.refreshToken,
                    driveId = session.driveId.ifBlank { refreshed.driveId },
                    userId = session.userId.ifBlank { refreshed.userId },
                )
                updated = encodeSession(session)
                fetchUrl(session)
            }
            ExternalDriveDownloadResult(download, updated)
        }

    private fun parseSession(payloadJson: String): Session {
        val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("阿里云盘账号信息缺失，请重新登录")
        val access = obj.optString("access_token")
        val refresh = obj.optString("refresh_token")
        val driveId = obj.optString("drive_id")
        val nick = obj.optString("nickname", "阿里云盘")
        val userId = obj.optString("user_id").ifBlank { extractJwtField(access, "sub") }
        val deviceId = obj.optString("device_id").ifBlank { CoreDeviceIds.randomHex32() }
        val privKey = obj.optString("device_private_key")
            .takeIf { it.matches(Regex("^[0-9a-fA-F]{64}$")) }
            ?: AliyunDeviceSigner.generatePrivateKey()
        if (access.isBlank() && refresh.isBlank()) throw IllegalStateException("阿里云盘凭证为空，请重新登录")
        return Session(access, refresh, driveId, nick, userId, deviceId, privKey)
    }

    private fun encodeSession(s: Session, used: Long = 0L, total: Long = 0L): String = JSONObject()
        .put("access_token", s.accessToken)
        .put("refresh_token", s.refreshToken)
        .put("drive_id", s.driveId)
        .put("nickname", s.nickname)
        .put("user_id", s.userId)
        .put("device_id", s.deviceId)
        .put("device_private_key", s.devicePrivateKey)
        .apply {
            if (used > 0L) put("used", used)
            if (total > 0L) put("total", total)
        }
        .toString()

    private fun ensureDeviceSession(s: Session, force: Boolean = false) {
        if (s.userId.isBlank() || s.accessToken.isBlank()) return
        val cacheKey = "${s.userId}:${s.deviceId}"
        val now = System.currentTimeMillis()
        if (!force && (now - (registeredSessions[cacheKey] ?: 0L)) < 25 * 60_000L) return
        val signed = AliyunDeviceSigner.sign(s.devicePrivateKey, s.deviceId, s.userId, 0)
        val body = JSONObject()
            .put("deviceName", "Chrome浏览器")
            .put("modelName", "Windows网页版")
            .put("pubKey", signed.publicKey)
        val req = Request.Builder()
            .url("https://api.alipan.com/users/v1/users/device/create_session")
            .header("User-Agent", DESKTOP_UA)
            .header("Authorization", "Bearer ${s.accessToken}")
            .header("Origin", "https://www.alipan.com")
            .header("Referer", "https://www.alipan.com/")
            .header("X-Device-Id", s.deviceId)
            .header("X-Signature", signed.signature)
            .header("X-Canary", "client=web,app=adrive,version=v6.8.12")
            .post(body.toString().toRequestBody(JSON_MEDIA))
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            if (resp.code == 401) throw UnauthorizedException("HTTP 401")
            if (resp.isSuccessful) registeredSessions[cacheKey] = now
        }
    }

    private fun refreshAccessToken(refreshToken: String, deviceId: String, devicePrivateKey: String): Session {
        val body = JSONObject()
            .put("grant_type", "refresh_token")
            .put("refresh_token", refreshToken)
            .toString()
        val req = Request.Builder()
            .url("https://auth.aliyundrive.com/v2/account/token")
            .header("User-Agent", DESKTOP_UA)
            .header("Origin", "https://www.alipan.com")
            .header("Referer", "https://www.alipan.com/")
            .post(body.toRequestBody(JSON_MEDIA))
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            val json = parseJsonObjectSafe(raw) ?: JSONObject()
            val at = json.optString("access_token")
            val rt = json.optString("refresh_token").ifBlank { refreshToken }
            if (!resp.isSuccessful || at.isBlank()) {
                throw IllegalStateException("阿里云盘刷新 Token 失败（${json.optString("message").ifBlank { "HTTP ${resp.code}" }}）")
            }
            val driveId = json.optString("resource_drive_id").ifBlank { json.optString("default_drive_id") }
            val nick = json.optString("nick_name").ifBlank { json.optString("user_name") }
            val userId = json.optString("user_id").ifBlank { extractJwtField(at, "sub") }
            return Session(at, rt, driveId, nick, userId, deviceId, devicePrivateKey)
        }
    }

    private data class AliyunUserInfo(
        val userId: String,
        val nickname: String,
        val driveId: String,
        val usedBytes: Long,
        val totalBytes: Long,
    )

    private fun fetchUserAndQuota(s: Session): AliyunUserInfo {
        val userJson = postSigned("https://user.alipan.com/v2/user/get", JSONObject(), s, withSignature = false)
        val uid = userJson.optString("user_id").ifBlank { extractJwtField(s.accessToken, "sub") }
        val nick = userJson.optString("nick_name").ifBlank { userJson.optString("user_name") }
        val driveId = userJson.optString("resource_drive_id").ifBlank { userJson.optString("default_drive_id") }
        val quota = runCatching {
            postSigned("https://api.alipan.com/v2/databox/get_personal_info", JSONObject(), s.copy(userId = uid))
                .optJSONObject("personal_space_info")
        }.getOrNull()
        return AliyunUserInfo(
            userId = uid,
            nickname = nick,
            driveId = driveId,
            usedBytes = quota?.optLong("used_size", 0L) ?: 0L,
            totalBytes = quota?.optLong("total_size", 0L) ?: 0L,
        )
    }

    private fun postSigned(
        url: String,
        body: JSONObject,
        s: Session,
        canary: String = "client=web,app=adrive,version=v6.8.12",
        withSignature: Boolean = true,
    ): JSONObject {
        repeat(2) { attempt ->
            val signed = if (withSignature && s.userId.isNotBlank()) {
                AliyunDeviceSigner.sign(s.devicePrivateKey, s.deviceId, s.userId, 0)
            } else null
            val req = Request.Builder()
                .url(url)
                .header("User-Agent", DESKTOP_UA)
                .header("Authorization", "Bearer ${s.accessToken}")
                .header("Origin", "https://www.alipan.com")
                .header("Referer", "https://www.alipan.com/")
                .header("X-Canary", canary)
                .apply {
                    if (signed != null) {
                        header("X-Device-Id", s.deviceId)
                        header("X-Signature", signed.signature)
                    }
                }
                .post(body.toString().toRequestBody(JSON_MEDIA))
                .build()
            clientProvider().newCall(req).execute().use { resp ->
                val raw = resp.body?.string().orEmpty()
                if (resp.code == 401) throw UnauthorizedException("HTTP 401")
                val json = parseJsonObjectSafe(raw)
                    ?: throw IllegalStateException("阿里云盘接口返回异常（HTTP ${resp.code}）")
                val code = json.optString("code")
                if (code == "AccessTokenInvalid" || code == "AccessTokenExpired") {
                    throw UnauthorizedException(json.optString("message"))
                }
                if (attempt == 0 && code in DEVICE_SESSION_ERRORS && s.userId.isNotBlank()) {
                    ensureDeviceSession(s, force = true)
                    return@repeat
                }
                if (!resp.isSuccessful) {
                    throw IllegalStateException(json.optString("message").ifBlank { "阿里云盘请求失败（HTTP ${resp.code}）" })
                }
                return json
            }
        }
        throw IllegalStateException("阿里云盘设备签名校验失败，请重新登录")
    }

    private class UnauthorizedException(msg: String) : Exception(msg)

    private companion object {
        val DEVICE_SESSION_ERRORS = setOf(
            "DeviceSessionSignatureInvalid",
            "UserDeviceOffline",
            "DeviceSessionNotFound",
            "SignatureInvalid",
            "InvalidDeviceSession",
        )
    }
}

// =========================================================================
// 2. 天翼云盘 (cloud.189.cn / api.cloud.189.cn)
// =========================================================================
class TianyiDriveClient(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
) : NativeExternalDriveClient {
    override val platform = "tianyi"
    override val rootFolderId = "-11"

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(rawCredential)
            val cookie = obj?.optString("cookie").orEmpty().ifBlank { rawCredential.trim() }
            val browserId = obj?.optString("browserId").orEmpty().ifBlank { CoreDeviceIds.randomHex32() }
            if (cookie.isBlank()) throw IllegalStateException("未检测到天翼云盘 Cookie，请先完成登录")
            val brief = runCatching { getJson("https://cloud.189.cn/api/portal/v2/getUserBriefInfo.action", cookie, browserId) }.getOrNull()
            val portal = runCatching { getJson("https://cloud.189.cn/api/open/user/getUserInfoForPortal.action", cookie, browserId) }.getOrNull()
            val sizeInfo = runCatching { getJson("https://cloud.189.cn/api/portal/getUserSizeInfo.action?needClassification=true", cookie, browserId) }.getOrNull()
            val probeList = if (brief == null && portal == null && sizeInfo == null) {
                runCatching {
                    getJson("https://cloud.189.cn/api/open/file/listFiles.action?pageSize=1&pageNum=1&mediaType=0&folderId=-11", cookie, browserId)
                }.getOrNull()
            } else null
            if (brief == null && portal == null && sizeInfo == null && probeList == null) {
                throw IllegalStateException("天翼云盘登录态无效或已过期，请确认已在页面进入个人网盘后再点保存")
            }
            val nick = portal?.optJSONObject("userExtResp")?.optString("nickName").orEmpty()
                .ifBlank { brief?.optString("nickname").orEmpty() }
                .ifBlank { brief?.optString("loginName").orEmpty() }
                .ifBlank { portal?.optString("loginName").orEmpty() }
                .ifBlank { "天翼云盘用户" }
            val cap = sizeInfo?.optJSONObject("cloudCapacityInfo")
            val used = cap?.optLong("usedSize", -1L)?.takeIf { it >= 0L } ?: portal?.optLong("size", 0L) ?: 0L
            val total = cap?.optLong("totalSize", -1L)?.takeIf { it >= 0L } ?: portal?.optLong("capacity", 0L) ?: 0L
            val payload = JSONObject()
                .put("cookie", cookie)
                .put("browserId", browserId)
                .put("nickname", nick)
                .put("used", used)
                .put("total", total)
                .toString()
            ExternalDriveAccountInfo(nick, used, total, payload)
        }

    override suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson)
            val cookie = obj?.optString("cookie").orEmpty()
            val browserId = obj?.optString("browserId").orEmpty().ifBlank { CoreDeviceIds.randomHex32() }
            if (cookie.isBlank()) throw IllegalStateException("天翼云盘登录已失效，请重新登录")
            val folderId = parentId.ifBlank { rootFolderId }
            val all = mutableListOf<ShareFile>()
            val seen = hashSetOf<String>()
            var page = 1
            while (page <= 100) {
                val url = "https://cloud.189.cn/api/open/file/listFiles.action?pageSize=100&pageNum=$page" +
                    "&mediaType=0&folderId=${URLEncoder.encode(folderId, "UTF-8")}&iconOption=5&orderBy=lastOpTime&descending=true"
                val json = getJson(url, cookie, browserId)
                val data = json.optJSONObject("fileListAO") ?: break
                var pageAdded = 0
                val folders = data.optJSONArray("folderList") ?: JSONArray()
                for (i in 0 until folders.length()) {
                    val f = folders.optJSONObject(i) ?: continue
                    val id = f.optString("id")
                    val name = f.optString("name")
                    if (id.isBlank() || name.isBlank() || !seen.add("d:$id")) continue
                    pageAdded++
                    all += ShareFile(fid = id, fname = name, fsize = 0L, isdir = true, pdirFid = folderId, fidToken = "")
                }
                val files = data.optJSONArray("fileList") ?: JSONArray()
                for (i in 0 until files.length()) {
                    val f = files.optJSONObject(i) ?: continue
                    val id = f.optString("id")
                    val name = f.optString("name")
                    if (id.isBlank() || name.isBlank() || !seen.add("f:$id")) continue
                    pageAdded++
                    all += ShareFile(fid = id, fname = name, fsize = f.optLong("size", 0L), isdir = false, pdirFid = folderId, fidToken = f.optString("md5"))
                }
                if ((folders.length() == 0 && files.length() == 0) || pageAdded == 0) break
                page++
            }
            ExternalDriveListResult(all)
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson)
            val cookie = obj?.optString("cookie").orEmpty()
            val browserId = obj?.optString("browserId").orEmpty().ifBlank { CoreDeviceIds.randomHex32() }
            if (cookie.isBlank()) throw IllegalStateException("天翼云盘登录已失效，请重新登录")
            var mobileRoute = false
            val rawUrl = try {
                val json = getJson(
                    "https://cloud.189.cn/api/open/file/getFileDownloadUrl.action?fileId=${URLEncoder.encode(file.fid, "UTF-8")}",
                    cookie,
                    browserId,
                )
                json.optString("fileDownloadUrl")
            } catch (e: TianyiFileTooLargeException) {
                mobileRoute = true
                fetchH5SignedDownloadUrl(file.fid, cookie, browserId)
            }
            val cleanedUrl = normalizeTianyiUrl(rawUrl)
            if (!cleanedUrl.startsWith("http://") && !cleanedUrl.startsWith("https://")) {
                throw IllegalStateException("天翼云盘未返回下载地址")
            }
            val headers = if (mobileRoute) {
                mapOf("User-Agent" to MOBILE_UA, "Referer" to "https://h5.cloud.189.cn/")
            } else {
                mapOf("User-Agent" to DESKTOP_UA, "Referer" to "https://cloud.189.cn/")
            }
            ExternalDriveDownloadResult(
                ExternalDriveDownload(
                    url = cleanedUrl,
                    fileName = file.fname,
                    size = file.fsize,
                    headers = headers,
                ),
            )
        }

    private fun normalizeTianyiUrl(raw: String): String {
        val unescaped = raw.trim().replace("&amp;", "&")
        return if (unescaped.startsWith("http://download.cloud.189.cn", ignoreCase = true)) {
            "https://" + unescaped.removePrefix("http://")
        } else unescaped
    }

    /** 天翼大文件 FileTooLarge 降级：sessionKey → getAccessTokenBySsKey → api.cloud.189.cn 签名取链 */
    private fun fetchH5SignedDownloadUrl(fileId: String, cookie: String, browserId: String): String {
        val brief = getJson("https://cloud.189.cn/api/portal/v2/getUserBriefInfo.action", cookie, browserId)
        val sessionKey = brief.optString("sessionKey")
        if (sessionKey.isBlank()) throw IllegalStateException("天翼云盘大文件降级失败：缺少 sessionKey")
        val ts1 = System.currentTimeMillis().toString()
        val sig1 = tianyiAccessSignature(mapOf("AppKey" to APP_KEY, "Timestamp" to ts1, "sessionKey" to sessionKey))
        val tokenReq = Request.Builder()
            .url("https://cloud.189.cn/api/open/oauth2/getAccessTokenBySsKey.action?sessionKey=${URLEncoder.encode(sessionKey, "UTF-8")}")
            .header("User-Agent", DESKTOP_UA)
            .header("Accept", "application/json;charset=UTF-8")
            .header("AppKey", APP_KEY)
            .header("Timestamp", ts1)
            .header("Signature", sig1)
            .header("Sign-Type", "1")
            .header("Cookie", cookie)
            .apply { if (browserId.isNotBlank()) header("Browser-Id", browserId) }
            .get()
            .build()
        val accessToken = clientProvider().newCall(tokenReq).execute().use { resp ->
            val json = parseJsonObjectSafe(resp.body?.string().orEmpty()) ?: JSONObject()
            json.optString("accessToken")
        }
        if (accessToken.isBlank()) throw IllegalStateException("天翼云盘大文件降级失败：获取 AccessToken 失败")

        val ts2 = System.currentTimeMillis().toString()
        val sig2 = tianyiAccessSignature(mapOf("AccessToken" to accessToken, "Timestamp" to ts2, "fileId" to fileId))
        val dlReq = Request.Builder()
            .url("https://api.cloud.189.cn/open/file/getFileDownloadUrl.action?fileId=${URLEncoder.encode(fileId, "UTF-8")}")
            .header("User-Agent", MOBILE_UA)
            .header("Accept", "application/json;charset=UTF-8")
            .header("Origin", "https://h5.cloud.189.cn")
            .header("Referer", "https://h5.cloud.189.cn/")
            .header("AccessToken", accessToken)
            .header("Timestamp", ts2)
            .header("Signature", sig2)
            .header("Sign-Type", "1")
            .header("X-Request-ID", CoreDeviceIds.randomHex32())
            .get()
            .build()
        clientProvider().newCall(dlReq).execute().use { resp ->
            val json = parseJsonObjectSafe(resp.body?.string().orEmpty())
                ?: throw IllegalStateException("天翼 H5 取链异常（HTTP ${resp.code}）")
            val url = json.optString("fileDownloadUrl")
            if (url.isBlank()) {
                throw IllegalStateException(json.optString("res_message").ifBlank { "天翼大文件暂不支持下载" })
            }
            return url
        }
    }

    private fun tianyiAccessSignature(params: Map<String, String>): String {
        val canonical = params.keys.sorted().joinToString("&") { k -> "$k=${params[k].orEmpty()}" }
        return md5Hex(canonical)
    }

    private fun getJson(url: String, cookie: String, browserId: String): JSONObject {
        val sep = if (url.contains('?')) "&" else "?"
        val finalUrl = if (url.contains("noCache=")) url else "$url${sep}noCache=0.${System.currentTimeMillis()}"
        val effectiveBrowserId = browserId.ifBlank { CoreDeviceIds.randomHex32() }
        val req = Request.Builder()
            .url(finalUrl)
            .header("User-Agent", DESKTOP_UA)
            .header("Accept", "application/json;charset=UTF-8")
            .header("Sign-Type", "1")
            .header("Origin", "https://cloud.189.cn")
            .header("Referer", "https://cloud.189.cn/")
            .header("X-Requested-With", "XMLHttpRequest")
            .header("Cookie", cookie)
            .header("Browser-Id", effectiveBrowserId)
            .get()
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (resp.code == 401 || resp.code == 403) throw IllegalStateException("天翼云盘登录已过期，请重新登录")
            val json = parseJsonObjectSafe(raw)
                ?: throw IllegalStateException(
                    if (resp.code == 400) "天翼云盘登录态未生效（HTTP 400），请确认已在页面进入个人网盘后再点保存"
                    else "天翼云盘接口返回异常（HTTP ${resp.code}）"
                )
            val errCode = json.optString("errorCode")
            if (errCode.equals("FileTooLarge", ignoreCase = true)) {
                throw TianyiFileTooLargeException()
            }
            val resCode = json.optInt("res_code", 0)
            if (resCode != 0) {
                val msg = json.optString("res_message")
                if (msg.contains("FileTooLarge", ignoreCase = true)) throw TianyiFileTooLargeException()
                throw IllegalStateException(msg.ifBlank { "天翼云盘请求失败（$resCode）" })
            }
            if (!resp.isSuccessful) {
                val msg = json.optString("errorMsg").ifBlank { json.optString("res_message") }
                throw IllegalStateException(msg.ifBlank { "天翼云盘登录态未生效（HTTP ${resp.code}），请重新登录" })
            }
            return json
        }
    }

    private class TianyiFileTooLargeException : Exception("FileTooLarge")

    private companion object {
        const val APP_KEY = "600100422"
    }
}

// =========================================================================
// 3. PikPak (api-drive.mypikpak.com / user.mypikpak.com)
// =========================================================================
class PikPakDriveClient(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
) : NativeExternalDriveClient {
    override val platform = "pikpak"
    override val rootFolderId = ""

    private data class Session(
        val accessToken: String,
        val refreshToken: String,
        val clientId: String,
        val deviceId: String,
        val captchaToken: String,
        val userId: String,
        val nickname: String,
    )

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            val trimmed = rawCredential.trim()
            val json = parseJsonObjectSafe(trimmed)
            var accessToken = json?.optString("access_token").orEmpty()
                .ifBlank { json?.optString("accessToken").orEmpty() }
            var refreshToken = json?.optString("refresh_token").orEmpty()
                .ifBlank { json?.optString("refreshToken").orEmpty() }
            val clientId = json?.optString("client_id").orEmpty()
                .ifBlank { json?.optString("clientId").orEmpty() }
                .ifBlank { WEB_CLIENT_ID }
            val deviceId = json?.optString("device_id").orEmpty()
                .ifBlank { json?.optString("deviceId").orEmpty() }
                .ifBlank { CoreDeviceIds.randomHex32() }
            var captchaToken = json?.optString("captcha_token").orEmpty()
                .ifBlank { json?.optString("captchaToken").orEmpty() }
            var userId = json?.optString("sub").orEmpty()
                .ifBlank { json?.optString("user_id").orEmpty() }
            if (json == null && trimmed.isNotBlank()) {
                if (trimmed.count { it == '.' } == 2) accessToken = trimmed.removePrefix("Bearer ").trim()
                else refreshToken = trimmed
            }
            if (accessToken.isBlank() && refreshToken.isBlank()) {
                throw IllegalStateException("未检测到 PikPak Token，请完成登录后保存或手动粘贴 Token")
            }
            if (accessToken.isBlank() && refreshToken.isNotBlank()) {
                val r = refresh(refreshToken, clientId, deviceId)
                accessToken = r.first
                refreshToken = r.second
            }
            if (userId.isBlank()) userId = extractJwtField(accessToken, "sub")
            var session = Session(accessToken, refreshToken, clientId, deviceId, captchaToken, userId, "")
            val aboutRes = runCatching { requestWithSelfHeal(session, "https://api-drive.mypikpak.com/drive/v1/about", "GET:/drive/v1/about") }
            val (about, updatedSession) = if (aboutRes.isSuccess) {
                aboutRes.getOrThrow()
            } else if (refreshToken.isNotBlank()) {
                val r = refresh(refreshToken, clientId, deviceId)
                session = session.copy(accessToken = r.first, refreshToken = r.second, userId = userId.ifBlank { extractJwtField(r.first, "sub") })
                requestWithSelfHeal(session, "https://api-drive.mypikpak.com/drive/v1/about", "GET:/drive/v1/about")
            } else {
                throw IllegalStateException(aboutRes.exceptionOrNull()?.message ?: "PikPak 登录态无效，请重新登录")
            }
            session = updatedSession
            val me = runCatching { requestWithSelfHeal(session, "https://user.mypikpak.com/v1/user/me", "GET:/v1/user/me").first }.getOrNull()
            val nick = me?.optString("name").orEmpty()
                .ifBlank { me?.optString("username").orEmpty() }
                .ifBlank { me?.optString("email").orEmpty() }
                .ifBlank { session.userId }
                .ifBlank { "PikPak 用户" }
            val finalUid = me?.optString("sub").orEmpty().ifBlank { session.userId }
            val quota = about.optJSONObject("quota")
            val used = quota?.optString("usage")?.toLongOrNull() ?: quota?.optLong("usage", 0L) ?: 0L
            val total = quota?.optString("limit")?.toLongOrNull() ?: quota?.optLong("limit", 0L) ?: 0L
            val finalSession = session.copy(userId = finalUid, nickname = nick)
            ExternalDriveAccountInfo(nick, used, total, encodeSession(finalSession, used, total))
        }

    override suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult =
        withContext(Dispatchers.IO) {
            var session = parseSession(payloadJson)
            var mutated = false
            val all = mutableListOf<ShareFile>()
            var token = ""
            val seenPages = hashSetOf<String>()
            val filters = URLEncoder.encode("""{"trashed":{"eq":false}}""", "UTF-8")
            for (page in 0 until 50) {
                val url = "https://api-drive.mypikpak.com/drive/v1/files?parent_id=${URLEncoder.encode(parentId, "UTF-8")}" +
                    "&limit=500&with_audit=false&thumbnail_size=SIZE_SMALL&filters=$filters&page_token=${URLEncoder.encode(token, "UTF-8")}"
                val (json, nextSession) = requestWithSelfHeal(session, url, "GET:/drive/v1/files")
                if (nextSession != session) {
                    session = nextSession
                    mutated = true
                }
                val arr = json.optJSONArray("files") ?: JSONArray()
                for (i in 0 until arr.length()) {
                    val f = arr.optJSONObject(i) ?: continue
                    val id = f.optString("id")
                    val name = f.optString("name")
                    if (id.isBlank() || name.isBlank()) continue
                    val size = f.optString("size").toLongOrNull() ?: f.optLong("size", 0L)
                    all += ShareFile(
                        fid = id,
                        fname = name,
                        fsize = size,
                        isdir = f.optString("kind") == "drive#folder",
                        pdirFid = f.optString("parent_id", parentId),
                        fidToken = f.optString("hash"),
                        modifyTime = f.optString("modified_time"),
                    )
                }
                token = json.optString("next_page_token")
                if (token.isBlank() || !seenPages.add(token)) break
            }
            val sorted = all.sortedWith(compareByDescending<ShareFile> { it.isdir }.thenBy { it.fname.lowercase() })
            ExternalDriveListResult(sorted, if (mutated) encodeSession(session) else null)
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            var session = parseSession(payloadJson)
            val url = "https://api-drive.mypikpak.com/drive/v1/files/${URLEncoder.encode(file.fid, "UTF-8")}?thumbnail_size=SIZE_SMALL"
            // PikPak 对单文件详情风控校验的 action 归一化为 GET:/drive/v1/files
            val (json, nextSession) = requestWithSelfHeal(session, url, "GET:/drive/v1/files")
            val updated = if (nextSession != session) encodeSession(nextSession) else null
            // 优先取 links["application/octet-stream"].url（原始文件），避免落入视频转码流
            val links = json.optJSONObject("links")
            var dl = links?.optJSONObject("application/octet-stream")?.optString("url").orEmpty()
            if (dl.isBlank()) dl = json.optString("web_content_link")
            if (!dl.startsWith("http://") && !dl.startsWith("https://")) {
                throw IllegalStateException("PikPak 未返回有效原文件直链")
            }
            val size = json.optString("size").toLongOrNull() ?: json.optLong("size", file.fsize)
            ExternalDriveDownloadResult(
                ExternalDriveDownload(
                    url = dl,
                    fileName = json.optString("name").ifBlank { file.fname },
                    size = size,
                    headers = mapOf("User-Agent" to APP_UA),
                ),
                updated,
            )
        }

    private fun parseSession(payloadJson: String): Session {
        val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("PikPak 账号缺失")
        val at = obj.optString("access_token")
        val rt = obj.optString("refresh_token")
        val cid = obj.optString("client_id").ifBlank { WEB_CLIENT_ID }
        val did = obj.optString("device_id").ifBlank { CoreDeviceIds.randomHex32() }
        val cap = obj.optString("captcha_token")
        val uid = obj.optString("user_id").ifBlank { obj.optString("sub") }.ifBlank { extractJwtField(at, "sub") }
        val nick = obj.optString("nickname", "PikPak 用户")
        return Session(at, rt, cid, did, cap, uid, nick)
    }

    private fun encodeSession(s: Session, used: Long = 0L, total: Long = 0L): String = JSONObject()
        .put("access_token", s.accessToken)
        .put("refresh_token", s.refreshToken)
        .put("client_id", s.clientId)
        .put("device_id", s.deviceId)
        .put("captcha_token", s.captchaToken)
        .put("user_id", s.userId)
        .put("nickname", s.nickname)
        .apply {
            if (used > 0L) put("used", used)
            if (total > 0L) put("total", total)
        }
        .toString()

    private fun requestWithSelfHeal(initial: Session, url: String, action: String): Pair<JSONObject, Session> {
        var cur = initial
        var refreshedAuth = false
        var refreshedCaptcha = false
        repeat(3) {
            val req = buildRequest("GET", url, cur)
            clientProvider().newCall(req).execute().use { resp ->
                val raw = resp.body?.string().orEmpty()
                val json = parseJsonObjectSafe(raw) ?: JSONObject()
                val err = json.optString("error")
                val errCode = json.optInt("error_code", 0)
                if ((resp.code == 401 || errCode == 4126 || err == "unauthenticated") && !refreshedAuth && cur.refreshToken.isNotBlank()) {
                    refreshedAuth = true
                    val r = refresh(cur.refreshToken, cur.clientId, cur.deviceId)
                    cur = cur.copy(accessToken = r.first, refreshToken = r.second)
                    return@repeat
                }
                if (err in CAPTCHA_ERRORS && !refreshedCaptcha) {
                    refreshedCaptcha = true
                    val cap = initCaptcha(cur, action)
                    cur = cur.copy(captchaToken = cap)
                    return@repeat
                }
                if (resp.code == 401 || errCode == 4126 || err == "unauthenticated") {
                    throw IllegalStateException("PikPak 登录已过期，请重新登录")
                }
                if (!resp.isSuccessful || errCode != 0 || err.isNotEmpty()) {
                    val desc = json.optString("error_description").ifBlank { err }.ifBlank { "HTTP ${resp.code}" }
                    throw IllegalStateException("PikPak 请求失败（$desc）")
                }
                return json to cur
            }
        }
        throw IllegalStateException("PikPak 请求失败，请重新登录")
    }

    private fun initCaptcha(s: Session, action: String): String {
        val web = s.clientId == WEB_CLIENT_ID
        val timestamp = if (web) WEB_TIMESTAMP else System.currentTimeMillis().toString()
        val version = if (web) WEB_VERSION else APP_VERSION
        val pkg = if (web) WEB_PACKAGE else APP_PACKAGE
        var sign = "${s.clientId}$version$pkg${s.deviceId}$timestamp"
        for (salt in if (web) WEB_SALTS else APP_SALTS) {
            sign = md5Hex(sign + salt)
        }
        val body = JSONObject()
            .put("client_id", s.clientId)
            .put("device_id", s.deviceId)
            .put("action", action)
            .put("captcha_token", s.captchaToken)
            .put(
                "meta",
                JSONObject()
                    .put("captcha_sign", "1.$sign")
                    .put("user_id", s.userId)
                    .put("package_name", pkg)
                    .put("client_version", version)
                    .put("timestamp", timestamp),
            )
            .put("redirect_uri", if (web) "https://mypikpak.com/loading" else "https://api.mypikpak.com/v1/auth/callback")
        val req = buildRequest("POST", "https://user.mypikpak.com/v1/shield/captcha/init", s.copy(accessToken = "", captchaToken = ""), body.toString())
        clientProvider().newCall(req).execute().use { resp ->
            val json = parseJsonObjectSafe(resp.body?.string().orEmpty()) ?: JSONObject()
            if (json.optString("url").isNotBlank()) {
                throw IllegalStateException("PikPak 需要安全验证，请切换网页登录完成验证")
            }
            val token = json.optString("captcha_token")
            if (!resp.isSuccessful || token.isBlank()) {
                throw IllegalStateException("PikPak 安全校验初始化失败，请重新网页登录")
            }
            return token
        }
    }

    private fun refresh(refreshToken: String, clientId: String, deviceId: String): Pair<String, String> {
        val body = JSONObject()
            .put("client_id", clientId)
            .put("grant_type", "refresh_token")
            .put("refresh_token", refreshToken)
            .apply { if (clientId == APP_CLIENT_ID) put("client_secret", APP_CLIENT_SECRET) }
            .toString()
        val req = buildRequest("POST", "https://user.mypikpak.com/v1/auth/token", Session("", refreshToken, clientId, deviceId, "", "", ""), body)
        clientProvider().newCall(req).execute().use { resp ->
            val json = parseJsonObjectSafe(resp.body?.string().orEmpty()) ?: JSONObject()
            val at = json.optString("access_token")
            val rt = json.optString("refresh_token").ifBlank { refreshToken }
            if (!resp.isSuccessful || at.isBlank()) throw IllegalStateException("PikPak 刷新 Token 失败（HTTP ${resp.code}）")
            return at to rt
        }
    }

    private fun buildRequest(method: String, url: String, s: Session, body: String? = null): Request {
        val web = s.clientId == WEB_CLIENT_ID
        val b = Request.Builder()
            .url(url)
            .header("User-Agent", if (web) DESKTOP_UA else APP_UA)
            .header("X-Device-Id", s.deviceId)
            .header("X-Client-Id", s.clientId)
        if (web) {
            b.header("Origin", "https://mypikpak.com")
            b.header("Referer", "https://mypikpak.com/")
            b.header("X-Sdk-Version", "8.1.4")
            b.header("X-Protocol-Version", "301")
        }
        if (s.accessToken.isNotBlank()) b.header("Authorization", "Bearer ${s.accessToken}")
        if (s.captchaToken.isNotBlank()) b.header("X-Captcha-Token", s.captchaToken)
        return if (method == "POST") b.post((body ?: "{}").toRequestBody(JSON_MEDIA)).build() else b.get().build()
    }

    private companion object {
        const val WEB_CLIENT_ID = "YUMx5nI8ZU8Ap8pm"
        const val WEB_VERSION = "2.0.0"
        const val WEB_PACKAGE = "mypikpak.com"
        const val WEB_TIMESTAMP = "1792067577543"
        const val APP_CLIENT_ID = "YNxT9w7GMdWvEOKa"
        const val APP_CLIENT_SECRET = "dbw2OtmVEeuUvIptb1Coyg"
        const val APP_VERSION = "1.21.0"
        const val APP_PACKAGE = "com.pikcloud.pikpak"
        const val APP_UA = "ANDROID-com.pikcloud.pikpak/1.21.0"
        val CAPTCHA_ERRORS = setOf("captcha_required", "captcha_invalid", "captcha_token_invalid")
        val WEB_SALTS = listOf(
            "C9qPpZLN8ucRTaTiUMWYS9cQvWOE", "+r6CQVxjzJV6LCV", "F", "pFJRC",
            "9WXYIDGrwTCz2OiVlgZa90qpECPD6olt", "/750aCr4lm/Sly/c", "RB+DT/gZCrbV", "",
            "CyLsf7hdkIRxRm215hl", "7xHvLi2tOYP0Y92b", "ZGTXXxu8E/MIWaEDB+Sm/", "1UI3",
            "E7fP5Pfijd+7K+t6Tg/NhuLq0eEUVChpJSkrKxpO", "ihtqpG6FMt65+Xk+tWUH2", "NhXXU9rg4XXdzo7u5o",
        )
        val APP_SALTS = listOf(
            "", "E32cSkYXC2bciKJGxRsE8ZgwmH/YwkvpD6/O9guSOa2irCwciH4xPHaH", "QtqgfMgHP2TFl",
            "zOKgHT56L7nIzFzDpUGhpWFrgP53m3G6ML", "S", "THxpsktzfFXizUv7DK1y/N7NZ1WhayViluBEvAJJ8bA1Wr6",
            "y9PXH3xGUhG/zQI8CaapRw2LhldCaFM9CRlKpZXJvj+pifu", "+RaaG7T8FRTI4cP019N5y9ofLyHE9ySFUr",
            "6Pf1l8UTeuzYldGtb/d",
        )
    }
}

// =========================================================================
// 4. 腾讯微云 (www.weiyun.com JSON-RPC — 严格对齐无 data 外壳与 QQ/微信/OpenID 三态)
// =========================================================================
class WeiyunDriveClient(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
) : NativeExternalDriveClient {
    override val platform = "weiyun"
    override val rootFolderId = ""

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            var cookie = parseJsonObjectSafe(rawCredential)?.optString("cookie").orEmpty()
                .ifBlank { rawCredential.trim() }
            if (cookie.isBlank()) throw IllegalStateException("未检测到腾讯微云登录 Cookie，请先完成登录")
            if (extractCookieValue(cookie, "wyctoken").isBlank()) {
                cookie = refreshDiskCookie(cookie)
            }
            val (data, mergedCookie) = weiyunCall(
                name = "DiskUserInfoGet",
                cmd = 2201,
                body = JSONObject()
                    .put("is_get_upload_flow_flag", false)
                    .put("is_get_high_speed_flow_info", false)
                    .put("is_get_weiyun_flag", false)
                    .put("is_get_space_clean_info", false)
                    .put("is_get_user_reward_info", false),
                cookie = cookie,
            )
            val mainDirKey = data.optString("main_dir_key")
            val rootDirKey = data.optString("root_dir_key")
            val nick = data.optString("nick_name")
                .ifBlank { data.optString("nickname") }
                .ifBlank { extractCookieValue(mergedCookie, "uin").removePrefix("o").trimStart('0') }
                .ifBlank { "腾讯微云用户" }
            val used = data.optLong("used_space", 0L)
            val total = data.optLong("total_space", 0L)
            val payload = JSONObject()
                .put("cookie", mergedCookie)
                .put("main_dir_key", mainDirKey)
                .put("root_dir_key", rootDirKey)
                .put("nickname", nick)
                .put("used", used)
                .put("total", total)
                .toString()
            ExternalDriveAccountInfo(nick, used, total, payload)
        }

    override suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("腾讯微云账号缺失")
            var cookie = obj.optString("cookie")
            if (cookie.isBlank()) throw IllegalStateException("腾讯微云登录已失效，请重新登录")
            var dirKey = parentId.ifBlank { obj.optString("main_dir_key") }
            var mutated = false
            if (dirKey.isBlank()) {
                val (info, nextCookie) = weiyunCall("DiskUserInfoGet", 2201, JSONObject(), cookie)
                cookie = nextCookie
                dirKey = info.optString("main_dir_key")
                obj.put("cookie", cookie).put("main_dir_key", dirKey).put("root_dir_key", info.optString("root_dir_key"))
                mutated = true
            }
            val all = mutableListOf<ShareFile>()
            val seen = hashSetOf<String>()
            var start = 0
            for (page in 0 until 50) {
                val reqBody = JSONObject()
                    .put("get_type", 0)
                    .put("start", start)
                    .put("count", 500)
                    .put("sort_field", 2)
                    .put("reverse_order", false)
                    .put("get_abstract_url", true)
                    .put("dir_key", dirKey)
                val (resp, nextCookie) = weiyunCall("DiskDirList", 2208, reqBody, cookie, protocol = "weiyunQdisk")
                if (nextCookie != cookie) {
                    cookie = nextCookie
                    obj.put("cookie", cookie)
                    mutated = true
                }
                val dirs = resp.optJSONArray("dir_list") ?: JSONArray()
                var pageAdded = 0
                for (i in 0 until dirs.length()) {
                    val d = dirs.optJSONObject(i) ?: continue
                    val key = d.optString("dir_key")
                    val name = d.optString("dir_name")
                    if (key.isBlank() || name.isBlank() || !seen.add("d:$key")) continue
                    pageAdded++
                    all += ShareFile(fid = key, fname = name, fsize = 0L, isdir = true, pdirFid = dirKey, fidToken = "")
                }
                val files = resp.optJSONArray("file_list") ?: JSONArray()
                for (i in 0 until files.length()) {
                    val f = files.optJSONObject(i) ?: continue
                    val id = f.optString("file_id")
                    val name = f.optString("filename")
                    if (id.isBlank() || name.isBlank() || !seen.add("f:$id")) continue
                    pageAdded++
                    all += ShareFile(
                        fid = id,
                        fname = name,
                        fsize = f.optLong("file_size", 0L),
                        isdir = false,
                        pdirFid = dirKey,
                        fidToken = f.optString("file_sha"),
                        modifyTime = f.optString("file_mtime"),
                    )
                }
                val finished = when (val flag = resp.opt("finish_flag")) {
                    is Boolean -> flag
                    is Number -> flag.toInt() != 0
                    is String -> flag == "1" || flag.equals("true", ignoreCase = true)
                    else -> false
                }
                if (finished || files.length() == 0 || pageAdded == 0) break
                start += files.length()
            }
            ExternalDriveListResult(all, if (mutated) obj.toString() else null)
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("腾讯微云账号缺失")
            val cookie = obj.optString("cookie")
            val pdirKey = file.pdirFid.ifBlank { obj.optString("main_dir_key") }
            val reqBody = JSONObject().put(
                "file_list",
                JSONArray().put(
                    JSONObject()
                        .put("file_id", file.fid)
                        .put("pdir_key", pdirKey)
                        .put("filename", file.fname),
                ),
            ).put("download_type", 0)
            val (resp, nextCookie) = weiyunCall("DiskFileBatchDownload", 2402, reqBody, cookie)
            val updated = if (nextCookie != cookie) obj.put("cookie", nextCookie).toString() else null
            val item = resp.optJSONArray("file_list")?.optJSONObject(0)
                ?: throw IllegalStateException("腾讯微云未返回下载信息")
            val itemRet = item.optInt("retcode", 0)
            if (itemRet != 0) throw IllegalStateException("腾讯微云取链失败（$itemRet）")
            val url = item.optString("https_download_url").ifBlank { item.optString("download_url") }
            if (!url.startsWith("http://") && !url.startsWith("https://")) {
                throw IllegalStateException("腾讯微云未返回有效直链")
            }
            val dlCookieName = item.optString("cookie_name")
            val dlCookieVal = item.optString("cookie_value")
            val headers = buildMap {
                put("User-Agent", DESKTOP_UA)
                put("Referer", "https://www.weiyun.com/")
                if (dlCookieName.isNotBlank() && dlCookieVal.isNotBlank()) {
                    put("Cookie", "$dlCookieName=$dlCookieVal")
                }
            }
            ExternalDriveDownloadResult(
                ExternalDriveDownload(url = url, fileName = file.fname, size = file.fsize, headers = headers),
                updated,
            )
        }

    private fun buildWeiyunTokenInfo(cookies: Map<String, String>): JSONObject {
        val qqOpenId = cookies["weiyun_qq_openid"].orEmpty()
        val wxOpenId = cookies["weiyun_wx_openid"].orEmpty()
        return when {
            qqOpenId.isNotEmpty() || wxOpenId.isNotEmpty() -> JSONObject()
                .put("token_type", 3)
                .put("login_key_type", 1540)
                .apply {
                    if (qqOpenId.isNotEmpty()) put("qq_openid", qqOpenId)
                    if (wxOpenId.isNotEmpty()) put("openid", wxOpenId)
                }
            cookies.containsKey("openid") && cookies.containsKey("access_token") -> JSONObject()
                .put("token_type", 1)
                .put("openid", cookies["openid"].orEmpty())
                .put("open_appid", cookies["wy_appid"].orEmpty())
                .put("access_token", cookies["access_token"].orEmpty())
                .put("login_key_type", 192)
                .put("login_key_value", cookies["access_token"].orEmpty())
            else -> JSONObject()
                .put("token_type", 0)
                .put("login_key_type", 27)
                .put("login_key_value", cookies["p_skey"].orEmpty())
                .put("openid", "")
        }
    }

    private fun refreshDiskCookie(cookie: String): String {
        val req = Request.Builder()
            .url("https://www.weiyun.com/disk")
            .header("User-Agent", DESKTOP_UA)
            .header("Cookie", cookie)
            .get()
            .build()
        return runCatching {
            clientProvider().newCall(req).execute().use { resp ->
                absorbWeiyunCookies(cookie, resp.headers("Set-Cookie"))
            }
        }.getOrDefault(cookie)
    }

    private fun absorbWeiyunCookies(cookie: String, setCookies: List<String>): String {
        if (setCookies.isEmpty()) return cookie
        val map = parseCookieMap(cookie)
        for (raw in setCookies) {
            val first = raw.substringBefore(';').trim()
            val eq = first.indexOf('=')
            if (eq <= 0) continue
            val k = first.substring(0, eq).trim()
            val v = first.substring(eq + 1).trim()
            if (k.isNotEmpty() && v.isNotEmpty()) map[k] = v
        }
        return formatCookieMap(map)
    }

    private fun weiyunCall(
        name: String,
        cmd: Int,
        body: JSONObject,
        cookie: String,
        protocol: String = "weiyunQdiskClient",
    ): Pair<JSONObject, String> {
        var curCookie = cookie
        repeat(2) { attempt ->
            val cookies = parseCookieMap(curCookie)
            val tokenInfo = buildWeiyunTokenInfo(cookies)
            val gtk = computeWeiyunGtk(curCookie)
            val reqHeader = JSONObject()
                .put("seq", System.currentTimeMillis() / 1000L)
                .put("cmd", cmd)
                .put("wx_openid", tokenInfo.optString("openid"))
                .put("qq_openid", tokenInfo.opt("qq_openid") ?: JSONObject.NULL)
                .put("user_flag", tokenInfo.optInt("token_type", 0))
                .put("type", 1)
                .put("appid", 30013)
                .put("version", 3)
                .put("major_version", 3)
                .put("minor_version", 3)
                .put("fix_version", 3)
            val reqBody = JSONObject().put(
                "ReqMsg_body",
                JSONObject()
                    .put(
                        "ext_req_head",
                        JSONObject()
                            .put("token_info", tokenInfo)
                            .put("language_info", JSONObject().put("language_type", 2052)),
                    )
                    .put(".weiyun.${name}MsgReq_body", body),
            )
            // 正确协议：无外层 data 包装，直接传字符串化的 req_header 与 req_body
            val payload = JSONObject()
                .put("req_header", reqHeader.toString())
                .put("req_body", reqBody.toString())
                .toString()
            val req = Request.Builder()
                .url("https://www.weiyun.com/webapp/json/$protocol/$name?g_tk=${URLEncoder.encode(gtk, "UTF-8")}&cmd=$cmd")
                .header("User-Agent", DESKTOP_UA)
                .header("Origin", "https://www.weiyun.com")
                .header("Referer", "https://www.weiyun.com/disk")
                .header("Cookie", curCookie)
                .post(payload.toRequestBody(JSON_MEDIA))
                .build()
            clientProvider().newCall(req).execute().use { resp ->
                curCookie = absorbWeiyunCookies(curCookie, resp.headers("Set-Cookie"))
                if ((resp.code == 401 || resp.code == 403) && attempt == 0) {
                    curCookie = refreshDiskCookie(curCookie)
                    return@repeat
                }
                val raw = resp.body?.string().orEmpty()
                val root = parseJsonObjectSafe(raw) ?: throw IllegalStateException("腾讯微云响应异常（HTTP ${resp.code}）")
                val outerRet = root.optInt("ret", 0)
                val envelope = parseObjField(root, "data") ?: parseObjField(root, "result") ?: root
                val rspHeader = parseObjField(envelope, "rsp_header")
                val innerRet = rspHeader?.optInt("retcode", 0) ?: 0
                if (outerRet != 0 || innerRet != 0) {
                    val code = if (outerRet != 0) outerRet else innerRet
                    if (code in setOf(100001, 100002, -10001) && attempt == 0) {
                        curCookie = refreshDiskCookie(curCookie)
                        return@repeat
                    }
                    if (code in setOf(100001, 100002, -10001)) {
                        throw IllegalStateException("腾讯微云登录已过期，请重新登录")
                    }
                    val msg = rspHeader?.optString("retmsg").orEmpty().ifBlank { "腾讯微云请求失败（$code）" }
                    throw IllegalStateException(msg)
                }
                val rspBody = parseObjField(envelope, "rsp_body")?.let { parseObjField(it, "RspMsg_body") } ?: return envelope to curCookie
                val exact = parseObjField(rspBody, ".weiyun.${name}MsgRsp_body")
                    ?: parseObjField(rspBody, "weiyun.${name}MsgRsp_body")
                if (exact != null) return exact to curCookie
                val anyKey = rspBody.keys().asSequence().firstOrNull { it.endsWith("MsgRsp_body") }
                val unpacked = anyKey?.let { parseObjField(rspBody, it) } ?: rspBody
                return unpacked to curCookie
            }
        }
        throw IllegalStateException("腾讯微云登录已过期，请重新登录")
    }

    private fun parseObjField(obj: JSONObject, key: String): JSONObject? {
        val v = obj.opt(key) ?: return null
        return when (v) {
            is JSONObject -> v
            is String -> parseJsonObjectSafe(v)
            else -> null
        }
    }
}

// =========================================================================
// 5. 联通沃盘 (panservice.mail.wo.cn — 完整 AES-128-CBC + MD5 签名加解密协议)
// =========================================================================
class WopanDriveClient(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
) : NativeExternalDriveClient {
    override val platform = "wopan"
    override val rootFolderId = "0"

    private data class Session(
        val accessToken: String,
        val refreshToken: String,
        val clientId: String,
        val cookie: String,
        val nickname: String,
        val userId: String,
    )

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(rawCredential)
            val token = obj?.optString("accessToken").orEmpty()
                .ifBlank { obj?.optString("access_token").orEmpty() }
                .ifBlank { obj?.optString("token").orEmpty() }
                .ifBlank { extractCookieValue(rawCredential, "accessToken") }
                .ifBlank { if (obj == null && !rawCredential.contains('=')) rawCredential.trim() else "" }
            val refreshToken = obj?.optString("refreshToken").orEmpty()
                .ifBlank { obj?.optString("refresh_token").orEmpty() }
            val clientId = obj?.optString("clientId").orEmpty()
                .ifBlank { WEB_CLIENT_ID }
            val cookie = obj?.optString("cookie").orEmpty()
                .ifBlank { if (obj == null && rawCredential.contains('=')) rawCredential.trim() else "" }
            if (token.isBlank() && refreshToken.isBlank()) {
                throw IllegalStateException("未检测到联通沃盘登录凭证，请完成登录后保存或手动粘贴 accessToken")
            }
            var session = Session(token, refreshToken, clientId, cookie, obj?.optString("nickname").orEmpty(), "")
            if (session.accessToken.length < 16 && session.refreshToken.isNotBlank()) {
                session = refreshTokens(session)
            }
            val (user, nextSession) = callWithRefresh(session, "api-user", "AppQueryUser", JSONObject().put("accessToken", session.accessToken))
            session = nextSession
            val userId = user.optString("userId")
            val nick = user.optString("userName").ifBlank { session.nickname }.ifBlank { "联通沃盘用户" }
            var used = 0L
            var total = 0L
            if (userId.isNotBlank()) {
                runCatching {
                    val (usageResp, _) = callWithRefresh(session, "wohome", "QueryCloudUsageInfo", JSONObject().put("phoneNum", userId))
                    val usage = usageResp.optJSONObject("usageInfo") ?: usageResp
                    used = usage.optLong("byteUsedSize", 0L)
                    total = usage.optLong("byteTotalSize", 0L)
                }
            }
            val finalSession = session.copy(nickname = nick, userId = userId)
            ExternalDriveAccountInfo(nick, used, total, encodeSession(finalSession, used, total))
        }

    override suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult =
        withContext(Dispatchers.IO) {
            var session = parseSession(payloadJson)
            var mutated = false
            val dirId = parentId.ifBlank { rootFolderId }
            val all = mutableListOf<ShareFile>()
            val seen = hashSetOf<String>()
            for (page in 0 until 50) {
                val param = JSONObject()
                    .put("spaceType", "0")
                    .put("parentDirectoryId", dirId)
                    .put("pageNum", page)
                    .put("pageSize", 100)
                    .put("sortRule", 0)
                val (data, nextSession) = callWithRefresh(session, "wohome", "QueryAllFiles", param)
                if (nextSession != session) {
                    session = nextSession
                    mutated = true
                }
                val arr = data.optJSONArray("files") ?: JSONArray()
                var pageAdded = 0
                for (i in 0 until arr.length()) {
                    val f = arr.optJSONObject(i) ?: continue
                    val id = f.optString("id")
                    val dlFid = f.optString("fid")
                    val primaryId = id.ifBlank { dlFid }
                    val name = f.optString("name")
                    if (primaryId.isBlank() || name.isBlank() || !seen.add(primaryId)) continue
                    pageAdded++
                    val isDir = f.optInt("type", 1) == 0
                    // 沃盘目录导航用 id，文件下载用 fid（存入 fidToken 分离保存）
                    all += ShareFile(
                        fid = primaryId,
                        fname = name,
                        fsize = f.optLong("size", 0L),
                        isdir = isDir,
                        pdirFid = dirId,
                        fidToken = dlFid.ifBlank { primaryId },
                    )
                }
                if (arr.length() < 100 || pageAdded == 0) break
            }
            val sorted = all.sortedWith(compareByDescending<ShareFile> { it.isdir }.thenBy { it.fname.lowercase() })
            ExternalDriveListResult(sorted, if (mutated) encodeSession(session) else null)
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            var session = parseSession(payloadJson)
            var mutated = false
            val dlFid = file.fidToken.ifBlank { file.fid }
            var url = ""
            // 首选 GetDownloadUrlV2 (type="1", fidList=[fid])
            runCatching {
                val (data, next) = callWithRefresh(
                    session,
                    "wohome",
                    "GetDownloadUrlV2",
                    JSONObject().put("type", "1").put("fidList", JSONArray().put(dlFid)),
                )
                if (next != session) { session = next; mutated = true }
                val item = data.optJSONArray("list")?.optJSONObject(0) ?: data
                url = item.optString("downloadUrl").ifBlank { item.optString("url") }
            }
            // 回退旧接口 GetDownloadUrl
            if (!url.startsWith("http://") && !url.startsWith("https://")) {
                val (data, next) = callWithRefresh(
                    session,
                    "wohome",
                    "GetDownloadUrl",
                    JSONObject().put("spaceType", "0").put("fidList", JSONArray().put(dlFid)),
                    listResult = true,
                )
                if (next != session) { session = next; mutated = true }
                val item = data.optJSONArray("list")?.optJSONObject(0) ?: data
                url = item.optString("downloadUrl").ifBlank { item.optString("url") }
            }
            if (!url.startsWith("http://") && !url.startsWith("https://")) {
                throw IllegalStateException("联通沃盘未返回有效下载地址")
            }
            ExternalDriveDownloadResult(
                ExternalDriveDownload(
                    url = url,
                    fileName = file.fname,
                    size = file.fsize,
                    headers = mapOf("User-Agent" to DESKTOP_UA, "Referer" to "https://pan.wo.cn/"),
                ),
                if (mutated) encodeSession(session) else null,
            )
        }

    private fun parseSession(payloadJson: String): Session {
        val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("联通沃盘账号缺失")
        return Session(
            accessToken = obj.optString("accessToken").ifBlank { obj.optString("access_token") },
            refreshToken = obj.optString("refreshToken").ifBlank { obj.optString("refresh_token") },
            clientId = obj.optString("clientId").ifBlank { WEB_CLIENT_ID },
            cookie = obj.optString("cookie"),
            nickname = obj.optString("nickname", "联通沃盘用户"),
            userId = obj.optString("userId"),
        )
    }

    private fun encodeSession(s: Session, used: Long = 0L, total: Long = 0L): String = JSONObject()
        .put("accessToken", s.accessToken)
        .put("refreshToken", s.refreshToken)
        .put("clientId", s.clientId)
        .put("cookie", s.cookie)
        .put("nickname", s.nickname)
        .put("userId", s.userId)
        .apply {
            if (used > 0L) put("used", used)
            if (total > 0L) put("total", total)
        }
        .toString()

    private fun refreshTokens(s: Session): Session {
        if (s.refreshToken.isBlank()) throw IllegalStateException("联通沃盘登录已过期，请重新登录")
        val param = JSONObject()
            .put("refreshToken", s.refreshToken)
            .put("clientSecret", secretFor(s.clientId))
        val resp = dispatcherCallRaw("api-user", "AppRefreshToken", param, s, listResult = false)
        val newAt = resp.optString("access_token").ifBlank { resp.optString("accessToken") }
        val newRt = resp.optString("refresh_token").ifBlank { resp.optString("refreshToken") }.ifBlank { s.refreshToken }
        if (newAt.length < 16) throw IllegalStateException("联通沃盘续期凭据已失效，请重新登录")
        return s.copy(accessToken = newAt, refreshToken = newRt)
    }

    private fun callWithRefresh(
        initial: Session,
        channel: String,
        key: String,
        param: JSONObject,
        listResult: Boolean = false,
    ): Pair<JSONObject, Session> {
        var cur = initial
        repeat(2) { attempt ->
            try {
                val p = JSONObject(param.toString())
                if (channel == "wohome" && key != "ClassifyRule") p.put("clientId", cur.clientId)
                if (key == "AppQueryUser") p.put("accessToken", cur.accessToken)
                return dispatcherCallRaw(channel, key, p, cur, listResult) to cur
            } catch (e: WopanAuthException) {
                if (attempt == 0 && cur.refreshToken.isNotBlank()) {
                    cur = refreshTokens(cur)
                } else {
                    throw IllegalStateException("联通沃盘登录已失效，请重新登录", e)
                }
            }
        }
        throw IllegalStateException("联通沃盘登录已失效，请重新登录")
    }

    private fun dispatcherCallRaw(
        channel: String,
        key: String,
        param: JSONObject,
        s: Session,
        listResult: Boolean,
    ): JSONObject {
        val now = System.currentTimeMillis()
        val seq = 100000 + (SecureRandom().nextInt(89999))
        val sign = md5Hex("$key$now$seq$channel")
        val aesKey = aesKeyFor(channel, s.accessToken, s.clientId)
        val encryptedParam = aesCbcEncryptBase64(param.toString(), aesKey)
        val headerObj = JSONObject()
            .put("key", key)
            .put("resTime", now)
            .put("reqSeq", seq)
            .put("channel", channel)
            .put("sign", sign)
            .put("version", "")
        val bodyObj = JSONObject()
            .put("secret", true)
            .put("param", encryptedParam)
            .apply { if (channel == "api-user") put("clientId", s.clientId) }
        val payload = JSONObject().put("header", headerObj).put("body", bodyObj).toString()
        val reqBuilder = Request.Builder()
            .url("https://panservice.mail.wo.cn/$channel/dispatcher")
            .header("User-Agent", DESKTOP_UA)
            .header("Origin", if (s.clientId == WEB_CLIENT_ID) "https://panservice.mail.wo.cn" else "https://pan.wo.cn")
            .header("Referer", if (s.clientId == WEB_CLIENT_ID) "https://panservice.mail.wo.cn/h5/wocloud_ai/login" else "https://pan.wo.cn/")
        if (s.accessToken.isNotBlank()) reqBuilder.header("Accesstoken", s.accessToken)
        if (s.clientId == WEB_CLIENT_ID) {
            reqBuilder.header("X-PATH", "/h5/wocloud_ai/login")
            reqBuilder.header("X-CM-SERVICE", "PHONE")
            reqBuilder.header("Client-Id", WEB_CLIENT_ID)
            reqBuilder.header("X-YP-Client-Id", WEB_CLIENT_ID)
            reqBuilder.header("clientId", WEB_CLIENT_ID)
            reqBuilder.header("source-type", "woapi")
            reqBuilder.header("X-YP-Open-Version", "v1.0")
            reqBuilder.header("requestTime", now.toString())
            if (s.accessToken.isNotBlank()) reqBuilder.header("X-YP-Access-Token", s.accessToken)
        }
        val req = reqBuilder.post(payload.toRequestBody(JSON_MEDIA)).build()
        clientProvider().newCall(req).execute().use { resp ->
            if (resp.code == 401 || resp.code == 403) throw WopanAuthException("HTTP ${resp.code}")
            val raw = resp.body?.string().orEmpty()
            val root = parseJsonObjectSafe(raw) ?: throw IllegalStateException("联通沃盘响应异常（HTTP ${resp.code}）")
            val rsp = root.optJSONObject("RSP") ?: JSONObject()
            val rspCode = rsp.optString("RSP_CODE")
            val rspDesc = rsp.optString("RSP_DESC")
            if (rspCode.isNotBlank() && rspCode != "0000" && Regex("token|登录|令牌|鉴权", RegexOption.IGNORE_CASE).containsMatchIn(rspDesc)) {
                throw WopanAuthException(rspDesc)
            }
            if (!resp.isSuccessful || root.optString("STATUS") != "200" || rspCode != "0000") {
                throw IllegalStateException("联通沃盘请求失败（${rspCode.ifBlank { root.optString("STATUS") }.ifBlank { "HTTP ${resp.code}" }}）")
            }
            val dataVal = rsp.opt("DATA") ?: return JSONObject()
            return when (dataVal) {
                is JSONObject -> dataVal
                is JSONArray -> JSONObject().put("list", dataVal)
                is String -> {
                    if (dataVal.isBlank()) return JSONObject()
                    val plain = aesCbcDecryptBase64(dataVal, aesKey)
                    val trimmed = plain.trim()
                    if (trimmed.startsWith("[")) JSONObject().put("list", JSONArray(trimmed))
                    else JSONObject(trimmed)
                }
                else -> JSONObject()
            }
        }
    }

    private fun secretFor(clientId: String): String =
        if (clientId == WEB_CLIENT_ID) WEB_CLIENT_SECRET else APP_CLIENT_SECRET

    private fun aesKeyFor(channel: String, accessToken: String, clientId: String): String {
        if (channel == "api-user") return secretFor(clientId)
        if (accessToken.length < 16) throw WopanAuthException("accessToken 长度不足 16")
        return accessToken.substring(0, 16)
    }

    private fun aesCbcEncryptBase64(plain: String, key: String): String {
        val cipher = Cipher.getInstance("AES/CBC/PKCS5Padding")
        cipher.init(Cipher.ENCRYPT_MODE, SecretKeySpec(key.toByteArray(Charsets.UTF_8), "AES"), IvParameterSpec(IV.toByteArray(Charsets.UTF_8)))
        return CoreBase64.encode(cipher.doFinal(plain.toByteArray(Charsets.UTF_8)))
    }

    private fun aesCbcDecryptBase64(encoded: String, key: String): String {
        val cipher = Cipher.getInstance("AES/CBC/PKCS5Padding")
        cipher.init(Cipher.DECRYPT_MODE, SecretKeySpec(key.toByteArray(Charsets.UTF_8), "AES"), IvParameterSpec(IV.toByteArray(Charsets.UTF_8)))
        return String(cipher.doFinal(CoreBase64.decode(encoded)), Charsets.UTF_8)
    }

    private class WopanAuthException(msg: String) : Exception(msg)

    private companion object {
        const val APP_CLIENT_ID = "1001000021"
        const val APP_CLIENT_SECRET = "XFmi9GS2hzk98jGX"
        const val WEB_CLIENT_ID = "1001000035"
        const val WEB_CLIENT_SECRET = "iELf0UL07o6I8eRK"
        const val IV = "wNSOYIB1k1DjY5lA"
    }
}

// =========================================================================
// 6. 城通网盘个人盘（双轨：新版 my.ctfile.com Web v4 + 旧版 OpenAPI 兼容）
// =========================================================================
class CtfileDriveClient(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
) : NativeExternalDriveClient {
    override val platform = "ctfile"
    override val rootFolderId = "d0"

    private data class V4Token(val token: String, val expiresAtMs: Long)
    private val v4Cache = ConcurrentHashMap<String, V4Token>()

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(rawCredential)
            val cookie = obj?.optString("cookie").orEmpty().ifBlank { rawCredential.trim() }
            if (cookie.isBlank()) throw IllegalStateException("未检测到城通网盘 Cookie，请先完成登录")

            // 轨道 A：新版官网 Web v4（ctfile_session → /v4/user/auth/exchange-token）
            if (isWebV4Cookie(cookie)) {
                val profile = v4Post(cookie, "user/profile/info", JSONObject())
                val workspaces = v4Workspaces(cookie)
                val userId = profile.optString("userid")
                val nick = profile.optString("nick_name")
                    .ifBlank { profile.optString("display_name") }
                    .ifBlank { profile.optString("username") }
                    .ifBlank { "城通网盘用户" }
                var used = 0L
                var total = 0L
                var defaultWorkspace = ""
                for (ws in workspaces) {
                    if (defaultWorkspace.isBlank() || ws.optBoolean("is_default")) {
                        defaultWorkspace = ws.optString("id")
                    }
                    if (userId.isBlank() || ws.optString("owner_id") == userId) {
                        used += ws.optLong("space_used", 0L)
                        total += ws.optLong("space_quota", 0L)
                    }
                }
                val payload = JSONObject()
                    .put("authType", "webV4")
                    .put("cookie", cookie)
                    .put("workspace_id", defaultWorkspace)
                    .put("user_id", userId)
                    .put("nickname", nick)
                    .put("used", used)
                    .put("total", total)
                    .toString()
                return@withContext ExternalDriveAccountInfo(nick, used, total, payload)
            }

            // 轨道 B：旧版 OpenAPI Session Token 兼容
            val session = fetchLegacySession(cookie)
            val payload = JSONObject()
                .put("authType", "legacy")
                .put("cookie", cookie)
                .put("session", session)
                .put("nickname", "城通网盘用户")
                .toString()
            ExternalDriveAccountInfo("城通网盘用户", 0L, 0L, payload)
        }

    override suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("城通网盘账号缺失")
            val cookie = obj.optString("cookie")
            val folderId = parentId.ifBlank { rootFolderId }

            if (obj.optString("authType") == "webV4" || isWebV4Cookie(cookie)) {
                var workspaceId = obj.optString("workspace_id")
                var updated: String? = null
                if (workspaceId.isBlank()) {
                    workspaceId = v4Workspaces(cookie).firstOrNull()?.optString("id").orEmpty()
                    if (workspaceId.isBlank()) throw IllegalStateException("城通账号暂无可访问的存储空间")
                    obj.put("workspace_id", workspaceId).put("authType", "webV4")
                    updated = obj.toString()
                }
                val all = mutableListOf<ShareFile>()
                val seen = hashSetOf<String>()
                var start = 0
                for (page in 0 until 50) {
                    val data = v4Post(
                        cookie,
                        "file/browse/list",
                        JSONObject()
                            .put("workspace_id", workspaceId)
                            .put("folder_id", folderId)
                            .put("start", start)
                            .put("pagesize", 100)
                            .put("orderby", "old"),
                    )
                    val rows = data.optJSONArray("results") ?: JSONArray()
                    var added = 0
                    for (i in 0 until rows.length()) {
                        val row = rows.optJSONObject(i) ?: continue
                        val id = row.optString("fid").ifBlank { row.optString("key") }
                        val name = row.optString("name")
                        if (id.isBlank() || name.isBlank() || !seen.add(id)) continue
                        added++
                        all += ShareFile(
                            fid = id,
                            fname = name,
                            fsize = row.optLong("size", 0L),
                            isdir = id.startsWith("d"),
                            pdirFid = folderId,
                            fidToken = "",
                            modifyTime = row.optString("date"),
                        )
                    }
                    val total = data.optInt("totalNum", -1)
                    if (rows.length() == 0 || added == 0 || (total >= 0 && all.size >= total)) break
                    start = all.size
                }
                return@withContext ExternalDriveListResult(
                    all.sortedWith(compareByDescending<ShareFile> { it.isdir }.thenBy { it.fname.lowercase() }),
                    updated,
                )
            }

            // 轨道 B：旧版 OpenAPI（支持分页与去重）
            var session = obj.optString("session")
            var updated: String? = null
            if (session.isBlank() && cookie.isNotBlank()) {
                session = fetchLegacySession(cookie)
                obj.put("session", session)
                updated = obj.toString()
            }
            val all = mutableListOf<ShareFile>()
            val seen = hashSetOf<String>()
            var start = 0
            for (page in 0 until 50) {
                val body = JSONObject()
                    .put("session", session)
                    .put("folder_id", folderId)
                    .put("reload", page == 0)
                    .put("start", start)
                    .put("pagesize", 100)
                val req = Request.Builder()
                    .url("https://rest.ctfile.com/v1/public/file/list")
                    .header("User-Agent", DESKTOP_UA)
                    .header("Origin", "https://www.ctfile.com")
                    .header("Referer", "https://www.ctfile.com/")
                    .apply { if (cookie.isNotBlank()) header("Cookie", cookie) }
                    .post(body.toString().toRequestBody(JSON_MEDIA))
                    .build()
                val json = clientProvider().newCall(req).execute().use { resp ->
                    val raw = resp.body?.string().orEmpty()
                    parseJsonObjectSafe(raw)
                        ?: throw IllegalStateException("城通目录响应异常（HTTP ${resp.code}）")
                }
                if (json.optInt("code", 200) != 200 && json.optInt("code", 0) != 0) {
                    throw IllegalStateException(json.optString("message").ifBlank { "城通读取目录失败，请重新登录" })
                }
                val arr = json.optJSONArray("results") ?: json.optJSONArray("list") ?: JSONArray()
                var added = 0
                for (i in 0 until arr.length()) {
                    val item = arr.optJSONObject(i) ?: continue
                    val key = item.optString("key").ifBlank { item.optString("file_id") }
                    val name = item.optString("name").ifBlank { item.optString("file_name") }
                    if (key.isBlank() || name.isBlank() || !seen.add(key)) continue
                    added++
                    val isDir = key.startsWith("d") || item.optString("icon") == "folder"
                    all += ShareFile(fid = key, fname = name, fsize = item.optLong("size", 0L), isdir = isDir, pdirFid = folderId, fidToken = "")
                }
                val total = json.optInt("totalNum", json.optInt("total", -1))
                if (arr.length() == 0 || added == 0 || (total >= 0 && all.size >= total)) break
                start += arr.length()
            }
            val files = all.sortedWith(compareByDescending<ShareFile> { it.isdir }.thenBy { it.fname.lowercase() })
            ExternalDriveListResult(files, updated)
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("城通网盘账号缺失")
            val cookie = obj.optString("cookie")

            if (obj.optString("authType") == "webV4" || isWebV4Cookie(cookie)) {
                val workspaceId = obj.optString("workspace_id").ifBlank {
                    v4Workspaces(cookie).firstOrNull()?.optString("id").orEmpty()
                }
                val data = v4Post(
                    cookie,
                    "file/browse/fetch-url",
                    JSONObject().put("workspace_id", workspaceId).put("file_id", file.fid),
                )
                val dl = data.optString("download_url")
                if (!dl.startsWith("http://") && !dl.startsWith("https://")) {
                    throw IllegalStateException("城通未返回有效下载地址")
                }
                return@withContext ExternalDriveDownloadResult(
                    ExternalDriveDownload(
                        url = dl,
                        fileName = file.fname,
                        size = file.fsize,
                        headers = mapOf("User-Agent" to DESKTOP_UA, "Referer" to "https://my.ctfile.com/"),
                    ),
                )
            }

            // 轨道 B：修正接口路径为 /v1/public/file/fetch_url（原 fetch 路径不存在），且去掉 'f' 前缀
            val session = obj.optString("session").ifBlank { fetchLegacySession(cookie) }
            val cleanId = file.fid.removePrefix("f")
            val body = JSONObject().put("session", session).put("file_id", cleanId)
            val req = Request.Builder()
                .url("https://rest.ctfile.com/v1/public/file/fetch_url")
                .header("User-Agent", DESKTOP_UA)
                .header("Origin", "https://www.ctfile.com")
                .header("Referer", "https://www.ctfile.com/")
                .apply { if (cookie.isNotBlank()) header("Cookie", cookie) }
                .post(body.toString().toRequestBody(JSON_MEDIA))
                .build()
            clientProvider().newCall(req).execute().use { resp ->
                val raw = resp.body?.string().orEmpty()
                val json = parseJsonObjectSafe(raw)
                    ?: throw IllegalStateException("城通取链响应异常（HTTP ${resp.code}）")
                val dl = json.optString("download_url").ifBlank { json.optString("downurl") }
                if (!dl.startsWith("http://") && !dl.startsWith("https://")) {
                    throw IllegalStateException(json.optString("message").ifBlank { "城通未返回有效下载地址" })
                }
                ExternalDriveDownloadResult(
                    ExternalDriveDownload(
                        url = dl,
                        fileName = file.fname,
                        size = file.fsize,
                        headers = mapOf("User-Agent" to DESKTOP_UA, "Referer" to "https://www.ctfile.com/"),
                    ),
                )
            }
        }

    private fun isWebV4Cookie(cookie: String): Boolean =
        extractCookieValue(cookie, "ctfile_session").isNotBlank()

    private fun exchangeV4Token(cookie: String, force: Boolean = false): String {
        val now = System.currentTimeMillis()
        if (!force) {
            v4Cache[cookie]?.takeIf { now < it.expiresAtMs }?.let { return it.token }
        }
        val req = Request.Builder()
            .url("https://api.ctfile.com/v4/user/auth/exchange-token")
            .header("User-Agent", DESKTOP_UA)
            .header("Referer", "https://my.ctfile.com/")
            .header("Accept-Language", "zh-CN")
            .header("Cookie", cookie)
            .post("""{"rotate_token":false}""".toRequestBody(JSON_MEDIA))
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            val json = parseJsonObjectSafe(resp.body?.string().orEmpty()) ?: JSONObject()
            if (resp.code == 401 || json.optInt("code") == 401) {
                throw IllegalStateException("城通登录已过期，请重新登录")
            }
            val data = json.optJSONObject("data") ?: json
            val token = data.optString("token").ifBlank { json.optString("token") }
            if (!resp.isSuccessful || json.optInt("code", 200) != 200 || token.isBlank()) {
                throw IllegalStateException(json.optString("message").ifBlank { "城通换取登录令牌失败，请重新登录" })
            }
            val expiresIn = data.optLong("expires_in", 900L).coerceAtLeast(60L)
            v4Cache[cookie] = V4Token(token, now + (expiresIn - 30L) * 1000L)
            return token
        }
    }

    private fun v4Post(cookie: String, path: String, body: JSONObject): JSONObject {
        repeat(2) { attempt ->
            val token = exchangeV4Token(cookie, force = attempt > 0)
            val req = Request.Builder()
                .url("https://api.ctfile.com/v4/$path")
                .header("User-Agent", DESKTOP_UA)
                .header("Referer", "https://my.ctfile.com/")
                .header("Accept-Language", "zh-CN")
                .header("Authorization", "Bearer $token")
                .post(body.toString().toRequestBody(JSON_MEDIA))
                .build()
            clientProvider().newCall(req).execute().use { resp ->
                val json = parseJsonObjectSafe(resp.body?.string().orEmpty()) ?: JSONObject()
                val code = json.optInt("code", resp.code)
                if ((resp.code == 401 || code == 401) && attempt == 0) {
                    v4Cache.remove(cookie)
                    return@repeat
                }
                if (resp.code == 401 || code == 401) {
                    throw IllegalStateException("城通登录已过期，请重新登录")
                }
                if (!resp.isSuccessful || code != 200) {
                    throw IllegalStateException(json.optString("message").ifBlank { "城通请求失败（$code）" })
                }
                val merged = JSONObject(json.toString())
                json.optJSONObject("data")?.let { inner ->
                    val keys = inner.keys()
                    while (keys.hasNext()) {
                        val k = keys.next()
                        merged.put(k, inner.opt(k))
                    }
                }
                return merged
            }
        }
        throw IllegalStateException("城通登录已过期，请重新登录")
    }

    private fun v4Workspaces(cookie: String): List<JSONObject> {
        val out = mutableListOf<JSONObject>()
        var start = 0
        for (page in 0 until 20) {
            val data = v4Post(cookie, "workspace/manage/list", JSONObject().put("start", start).put("pagesize", 100))
            val arr = data.optJSONArray("workspaces") ?: break
            for (i in 0 until arr.length()) {
                arr.optJSONObject(i)?.let { out += it }
            }
            if (!data.optBoolean("has_more", false) || arr.length() == 0) break
            start = data.optInt("next_start", start + arr.length())
        }
        return out
    }

    private fun fetchLegacySession(cookie: String): String {
        val pubcookie = extractCookieValue(cookie, "pubcookie")
        if (pubcookie.isNotBlank()) return pubcookie
        if (!cookie.contains('=') && cookie.length in 16..128) return cookie
        val req = Request.Builder()
            .url("https://www.ctfile.com/mydisk.php")
            .header("User-Agent", DESKTOP_UA)
            .header("Cookie", cookie)
            .get()
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            val html = resp.body?.string().orEmpty()
            val m = Regex("""session['"]?\s*[:=]\s*['"]([A-Za-z0-9._-]{8,128})['"]""").find(html)
            if (m != null) return m.groupValues[1]
            if (!resp.isSuccessful || html.contains("login.php")) {
                throw IllegalStateException("城通登录态已失效，请重新登录")
            }
            return extractCookieValue(cookie, "phpdisk_info").ifBlank {
                throw IllegalStateException("未能从城通页面提取会话凭证，请重新登录或手动粘贴 Cookie")
            }
        }
    }
}
