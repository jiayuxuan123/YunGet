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
import java.net.URI
import java.net.URLEncoder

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

private fun followSingleRedirect(client: OkHttpClient, url: String, headers: Map<String, String>): String {
    val noRedirect = client.newBuilder().followRedirects(false).followSslRedirects(false).build()
    var current = url
    repeat(5) {
        val req = Request.Builder().url(current).apply {
            headers.forEach { (k, v) -> header(k, v) }
        }.head().build()
        val next = runCatching {
            noRedirect.newCall(req).execute().use { resp ->
                if (resp.code in 300..399) resp.header("Location") else null
            }
        }.getOrNull() ?: return current
        current = if (next.startsWith("http://") || next.startsWith("https://")) next
        else runCatching { URI(current).resolve(next).toString() }.getOrDefault(current)
    }
    return current
}

// =========================================================================
// 1. 阿里云盘 (api.alipan.com / auth.alipan.com)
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
    )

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

            if (json == null) {
                // 允许用户直接粘贴 refresh_token（32~128 位字母数字）或 access_token（JWT）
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
                val refreshed = refreshAccessToken(refreshToken)
                accessToken = refreshed.accessToken
                refreshToken = refreshed.refreshToken
                if (driveId.isBlank()) driveId = refreshed.driveId
                if (nickname.isBlank()) nickname = refreshed.nickname
            }

            var user = runCatching { fetchUserAndQuota(accessToken) }.getOrNull()
            if (user == null && refreshToken.isNotBlank()) {
                val refreshed = refreshAccessToken(refreshToken)
                accessToken = refreshed.accessToken
                refreshToken = refreshed.refreshToken
                if (driveId.isBlank()) driveId = refreshed.driveId
                if (nickname.isBlank()) nickname = refreshed.nickname
                user = fetchUserAndQuota(accessToken)
            }
            val info = user ?: throw IllegalStateException("阿里云盘登录态已失效，请重新登录或更新 refresh_token")
            val finalDrive = driveId.ifBlank { info.driveId }
            val finalNick = nickname.ifBlank { info.nickname }.ifBlank { "阿里云盘用户" }
            val normalized = JSONObject()
                .put("access_token", accessToken)
                .put("refresh_token", refreshToken)
                .put("drive_id", finalDrive)
                .put("nickname", finalNick)
                .put("used", info.usedBytes)
                .put("total", info.totalBytes)
                .toString()
            ExternalDriveAccountInfo(finalNick, info.usedBytes, info.totalBytes, normalized)
        }

    override suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult =
        withContext(Dispatchers.IO) {
            var session = parseSession(payloadJson)
            var updated: String? = null
            val targetParent = parentId.ifBlank { rootFolderId }

            fun queryOnce(s: Session): List<ShareFile> {
                val all = mutableListOf<ShareFile>()
                var marker = ""
                repeat(20) {
                    val body = JSONObject()
                        .put("drive_id", s.driveId)
                        .put("parent_file_id", targetParent)
                        .put("limit", 100)
                        .put("all", false)
                        .put("fields", "*")
                        .put("order_by", "updated_at")
                        .put("order_direction", "DESC")
                        .apply { if (marker.isNotBlank()) put("marker", marker) }
                    val resp = postJson("https://api.alipan.com/adrive/v3/file/list", body, s.accessToken)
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
                val refreshed = refreshAccessToken(session.refreshToken)
                session = session.copy(
                    accessToken = refreshed.accessToken,
                    refreshToken = refreshed.refreshToken,
                    driveId = session.driveId.ifBlank { refreshed.driveId },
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
                val body = JSONObject()
                    .put("drive_id", s.driveId)
                    .put("file_id", file.fid)
                val resp = postJson("https://api.alipan.com/v2/file/get_download_url", body, s.accessToken)
                val url = resp.optString("url").ifBlank { resp.optString("internal_url") }
                if (!url.startsWith("http://") && !url.startsWith("https://")) {
                    throw IllegalStateException("阿里云盘未返回有效下载地址")
                }
                return ExternalDriveDownload(
                    url = url,
                    fileName = file.fname,
                    size = resp.optLong("size", file.fsize),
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
                val refreshed = refreshAccessToken(session.refreshToken)
                session = session.copy(
                    accessToken = refreshed.accessToken,
                    refreshToken = refreshed.refreshToken,
                    driveId = session.driveId.ifBlank { refreshed.driveId },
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
        if (access.isBlank() && refresh.isBlank()) throw IllegalStateException("阿里云盘凭证为空，请重新登录")
        return Session(access, refresh, driveId, nick)
    }

    private fun encodeSession(s: Session): String = JSONObject()
        .put("access_token", s.accessToken)
        .put("refresh_token", s.refreshToken)
        .put("drive_id", s.driveId)
        .put("nickname", s.nickname)
        .toString()

    private fun refreshAccessToken(refreshToken: String): Session {
        val body = JSONObject()
            .put("grant_type", "refresh_token")
            .put("refresh_token", refreshToken)
            .toString()
        val req = Request.Builder()
            .url("https://auth.alipan.com/v2/account/token")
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
            return Session(at, rt, driveId, nick)
        }
    }

    private data class AliyunUserInfo(val nickname: String, val driveId: String, val usedBytes: Long, val totalBytes: Long)

    private fun fetchUserAndQuota(accessToken: String): AliyunUserInfo {
        val userJson = postJson("https://user.alipan.com/v2/user/get", JSONObject(), accessToken)
        val nick = userJson.optString("nick_name").ifBlank { userJson.optString("user_name") }
        val driveId = userJson.optString("resource_drive_id").ifBlank { userJson.optString("default_drive_id") }
        val quota = runCatching {
            postJson("https://api.alipan.com/v2/databox/get_personal_info", JSONObject(), accessToken)
                .optJSONObject("personal_space_info")
        }.getOrNull()
        return AliyunUserInfo(
            nickname = nick,
            driveId = driveId,
            usedBytes = quota?.optLong("used_size", 0L) ?: 0L,
            totalBytes = quota?.optLong("total_size", 0L) ?: 0L,
        )
    }

    private fun postJson(url: String, body: JSONObject, accessToken: String): JSONObject {
        val req = Request.Builder()
            .url(url)
            .header("User-Agent", DESKTOP_UA)
            .header("Authorization", "Bearer $accessToken")
            .header("Origin", "https://www.alipan.com")
            .header("Referer", "https://www.alipan.com/")
            .post(body.toString().toRequestBody(JSON_MEDIA))
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (resp.code == 401) throw UnauthorizedException("HTTP 401")
            val json = parseJsonObjectSafe(raw)
                ?: throw IllegalStateException("阿里云盘接口返回异常（HTTP ${resp.code}）")
            if (json.optString("code") == "AccessTokenInvalid" || json.optString("code") == "AccessTokenExpired") {
                throw UnauthorizedException(json.optString("message"))
            }
            if (!resp.isSuccessful) {
                throw IllegalStateException(json.optString("message").ifBlank { "阿里云盘请求失败（HTTP ${resp.code}）" })
            }
            return json
        }
    }

    private class UnauthorizedException(msg: String) : Exception(msg)
}

// =========================================================================
// 2. 天翼云盘 (cloud.189.cn)
// =========================================================================
class TianyiDriveClient(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
) : NativeExternalDriveClient {
    override val platform = "tianyi"
    override val rootFolderId = "-11"

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            val cookie = parseJsonObjectSafe(rawCredential)?.optString("cookie").orEmpty()
                .ifBlank { rawCredential.trim() }
            if (cookie.isBlank()) throw IllegalStateException("未检测到天翼云盘 Cookie，请先完成登录")
            val brief = runCatching { getJson("https://cloud.189.cn/api/portal/v2/getUserBriefInfo.action", cookie) }.getOrNull()
            val quota = runCatching { getJson("https://cloud.189.cn/api/open/user/getUserInfoForPortal.action", cookie) }.getOrNull()
            val probeList = if (brief == null && quota == null) {
                runCatching {
                    getJson("https://cloud.189.cn/api/open/file/listFiles.action?pageSize=1&pageNum=1&mediaType=0&folderId=-11", cookie)
                }.getOrNull()
            } else null
            if (brief == null && quota == null && probeList == null) {
                throw IllegalStateException("天翼云盘登录态无效或已过期，请确认已在页面进入个人网盘后再点保存")
            }
            val nick = brief?.optString("nickname").orEmpty()
                .ifBlank { brief?.optString("loginName").orEmpty() }
                .ifBlank { quota?.optString("loginName").orEmpty() }
                .ifBlank { "天翼云盘用户" }
            val used = quota?.optLong("size", 0L) ?: 0L
            val total = quota?.optLong("capacity", 0L) ?: 0L
            val payload = JSONObject()
                .put("cookie", cookie)
                .put("nickname", nick)
                .put("used", used)
                .put("total", total)
                .toString()
            ExternalDriveAccountInfo(nick, used, total, payload)
        }

    override suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult =
        withContext(Dispatchers.IO) {
            val cookie = parseJsonObjectSafe(payloadJson)?.optString("cookie").orEmpty()
            if (cookie.isBlank()) throw IllegalStateException("天翼云盘登录已失效，请重新登录")
            val folderId = parentId.ifBlank { rootFolderId }
            val all = mutableListOf<ShareFile>()
            var page = 1
            while (page <= 20) {
                val url = "https://cloud.189.cn/api/open/file/listFiles.action?pageSize=100&pageNum=$page" +
                    "&mediaType=0&folderId=${URLEncoder.encode(folderId, "UTF-8")}&iconOption=5&orderBy=lastOpTime&descending=true"
                val json = getJson(url, cookie)
                val data = json.optJSONObject("fileListAO") ?: break
                val folders = data.optJSONArray("folderList") ?: JSONArray()
                for (i in 0 until folders.length()) {
                    val f = folders.optJSONObject(i) ?: continue
                    val id = f.optString("id")
                    val name = f.optString("name")
                    if (id.isBlank() || name.isBlank()) continue
                    all += ShareFile(fid = id, fname = name, fsize = 0L, isdir = true, pdirFid = folderId, fidToken = "")
                }
                val files = data.optJSONArray("fileList") ?: JSONArray()
                for (i in 0 until files.length()) {
                    val f = files.optJSONObject(i) ?: continue
                    val id = f.optString("id")
                    val name = f.optString("name")
                    if (id.isBlank() || name.isBlank()) continue
                    all += ShareFile(fid = id, fname = name, fsize = f.optLong("size", 0L), isdir = false, pdirFid = folderId, fidToken = f.optString("md5"))
                }
                val count = data.optInt("count", 0)
                if (all.size >= count || (folders.length() == 0 && files.length() == 0)) break
                page++
            }
            ExternalDriveListResult(all)
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            val cookie = parseJsonObjectSafe(payloadJson)?.optString("cookie").orEmpty()
            if (cookie.isBlank()) throw IllegalStateException("天翼云盘登录已失效，请重新登录")
            val json = getJson(
                "https://cloud.189.cn/api/open/file/getFileDownloadUrl.action?fileId=${URLEncoder.encode(file.fid, "UTF-8")}",
                cookie,
            )
            val rawUrl = json.optString("fileDownloadUrl")
            if (!rawUrl.startsWith("http://") && !rawUrl.startsWith("https://")) {
                throw IllegalStateException("天翼云盘未返回下载地址")
            }
            val headers = mapOf("User-Agent" to DESKTOP_UA, "Referer" to "https://cloud.189.cn/", "Cookie" to cookie)
            val finalUrl = followSingleRedirect(clientProvider(), rawUrl, headers)
            ExternalDriveDownloadResult(
                ExternalDriveDownload(
                    url = finalUrl,
                    fileName = file.fname,
                    size = file.fsize,
                    headers = mapOf("User-Agent" to DESKTOP_UA, "Referer" to "https://cloud.189.cn/"),
                ),
            )
        }

    private fun getJson(url: String, cookie: String): JSONObject {
        val req = Request.Builder()
            .url(url)
            .header("User-Agent", DESKTOP_UA)
            .header("Accept", "application/json;charset=UTF-8")
            .header("Referer", "https://cloud.189.cn/")
            .header("Cookie", cookie)
            .get()
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (resp.code == 401 || resp.code == 403) throw IllegalStateException("天翼云盘登录已过期，请重新登录")
            val json = parseJsonObjectSafe(raw)
                ?: throw IllegalStateException("天翼云盘接口返回异常（HTTP ${resp.code}）")
            val resCode = json.optInt("res_code", 0)
            if (resCode != 0) {
                throw IllegalStateException(json.optString("res_message").ifBlank { "天翼云盘请求失败（$resCode）" })
            }
            return json
        }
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

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            val trimmed = rawCredential.trim()
            val json = parseJsonObjectSafe(trimmed)
            var accessToken = json?.optString("access_token").orEmpty()
                .ifBlank { json?.optString("accessToken").orEmpty() }
            var refreshToken = json?.optString("refresh_token").orEmpty()
                .ifBlank { json?.optString("refreshToken").orEmpty() }
            val sub = json?.optString("sub").orEmpty()
            if (json == null && trimmed.isNotBlank()) {
                if (trimmed.count { it == '.' } == 2) accessToken = trimmed.removePrefix("Bearer ").trim()
                else refreshToken = trimmed
            }
            if (accessToken.isBlank() && refreshToken.isBlank()) {
                throw IllegalStateException("未检测到 PikPak Token，请完成登录后保存或手动粘贴 Token")
            }
            if (accessToken.isBlank() && refreshToken.isNotBlank()) {
                val r = refresh(refreshToken)
                accessToken = r.first
                refreshToken = r.second
            }
            var about = runCatching { fetchAbout(accessToken) }.getOrNull()
            if (about == null && refreshToken.isNotBlank()) {
                val r = refresh(refreshToken)
                accessToken = r.first
                refreshToken = r.second
                about = fetchAbout(accessToken)
            }
            val quota = about?.optJSONObject("quota")
            if (about == null) throw IllegalStateException("PikPak 登录态无效，请重新登录")
            val used = quota?.optString("usage")?.toLongOrNull() ?: quota?.optLong("usage", 0L) ?: 0L
            val total = quota?.optString("limit")?.toLongOrNull() ?: quota?.optLong("limit", 0L) ?: 0L
            val nick = sub.ifBlank { "PikPak 用户" }
            val payload = JSONObject()
                .put("access_token", accessToken)
                .put("refresh_token", refreshToken)
                .put("nickname", nick)
                .put("used", used)
                .put("total", total)
                .toString()
            ExternalDriveAccountInfo(nick, used, total, payload)
        }

    override suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("PikPak 账号缺失")
            var accessToken = obj.optString("access_token")
            var refreshToken = obj.optString("refresh_token")
            var updated: String? = null

            fun queryOnce(at: String): List<ShareFile> {
                val all = mutableListOf<ShareFile>()
                var token = ""
                val filters = URLEncoder.encode("""{"trashed":{"eq":false}}""", "UTF-8")
                repeat(20) {
                    val url = "https://api-drive.mypikpak.com/drive/v1/files?parent_id=${URLEncoder.encode(parentId, "UTF-8")}" +
                        "&limit=100&filters=$filters&page_token=${URLEncoder.encode(token, "UTF-8")}"
                    val json = getJson(url, at)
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
                        )
                    }
                    token = json.optString("next_page_token")
                    if (token.isBlank()) return all.sortedWith(compareByDescending<ShareFile> { it.isdir }.thenBy { it.fname.lowercase() })
                }
                return all.sortedWith(compareByDescending<ShareFile> { it.isdir }.thenBy { it.fname.lowercase() })
            }

            val files = try {
                queryOnce(accessToken)
            } catch (e: PikPakAuthError) {
                if (refreshToken.isBlank()) throw IllegalStateException("PikPak 登录已过期，请重新登录", e)
                val r = refresh(refreshToken)
                accessToken = r.first
                refreshToken = r.second
                obj.put("access_token", accessToken).put("refresh_token", refreshToken)
                updated = obj.toString()
                queryOnce(accessToken)
            }
            ExternalDriveListResult(files, updated)
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("PikPak 账号缺失")
            var accessToken = obj.optString("access_token")
            var refreshToken = obj.optString("refresh_token")
            var updated: String? = null

            fun fetchUrl(at: String): ExternalDriveDownload {
                val json = getJson("https://api-drive.mypikpak.com/drive/v1/files/${URLEncoder.encode(file.fid, "UTF-8")}", at)
                var dl = json.optString("web_content_link")
                if (dl.isBlank()) {
                    val medias = json.optJSONArray("medias")
                    if (medias != null && medias.length() > 0) {
                        dl = medias.optJSONObject(0)?.optJSONObject("link")?.optString("url").orEmpty()
                    }
                }
                if (!dl.startsWith("http://") && !dl.startsWith("https://")) {
                    throw IllegalStateException("PikPak 未返回有效直链")
                }
                val size = json.optString("size").toLongOrNull() ?: file.fsize
                return ExternalDriveDownload(
                    url = dl,
                    fileName = json.optString("name").ifBlank { file.fname },
                    size = size,
                    headers = mapOf("User-Agent" to DESKTOP_UA),
                )
            }

            val dl = try {
                fetchUrl(accessToken)
            } catch (e: PikPakAuthError) {
                if (refreshToken.isBlank()) throw IllegalStateException("PikPak 登录已过期，请重新登录", e)
                val r = refresh(refreshToken)
                accessToken = r.first
                refreshToken = r.second
                obj.put("access_token", accessToken).put("refresh_token", refreshToken)
                updated = obj.toString()
                fetchUrl(accessToken)
            }
            ExternalDriveDownloadResult(dl, updated)
        }

    private fun refresh(refreshToken: String): Pair<String, String> {
        val body = JSONObject()
            .put("client_id", "YUMx5nI8ZU8Ap8pm")
            .put("grant_type", "refresh_token")
            .put("refresh_token", refreshToken)
            .toString()
        val req = Request.Builder()
            .url("https://user.mypikpak.com/v1/auth/token")
            .header("User-Agent", DESKTOP_UA)
            .post(body.toRequestBody(JSON_MEDIA))
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            val json = parseJsonObjectSafe(resp.body?.string().orEmpty()) ?: JSONObject()
            val at = json.optString("access_token")
            val rt = json.optString("refresh_token").ifBlank { refreshToken }
            if (!resp.isSuccessful || at.isBlank()) throw IllegalStateException("PikPak 刷新 Token 失败（HTTP ${resp.code}）")
            return at to rt
        }
    }

    private fun fetchAbout(accessToken: String): JSONObject =
        getJson("https://api-drive.mypikpak.com/drive/v1/about", accessToken)

    private fun getJson(url: String, accessToken: String): JSONObject {
        val req = Request.Builder()
            .url(url)
            .header("User-Agent", DESKTOP_UA)
            .header("Authorization", "Bearer $accessToken")
            .get()
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (resp.code == 401) throw PikPakAuthError("HTTP 401")
            val json = parseJsonObjectSafe(raw)
                ?: throw IllegalStateException("PikPak 接口返回异常（HTTP ${resp.code}）")
            if (!resp.isSuccessful) {
                throw IllegalStateException(json.optString("error_description").ifBlank { "PikPak 请求失败（HTTP ${resp.code}）" })
            }
            return json
        }
    }

    private class PikPakAuthError(msg: String) : Exception(msg)
}

// =========================================================================
// 4. 腾讯微云 (www.weiyun.com JSON-RPC)
// =========================================================================
class WeiyunDriveClient(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
) : NativeExternalDriveClient {
    override val platform = "weiyun"
    override val rootFolderId = ""

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            val cookie = parseJsonObjectSafe(rawCredential)?.optString("cookie").orEmpty()
                .ifBlank { rawCredential.trim() }
            if (cookie.isBlank()) throw IllegalStateException("未检测到腾讯微云登录 Cookie，请先完成登录")
            val gtk = computeWeiyunGtk(cookie)
            val data = weiyunCall("DiskUserInfoGet", JSONObject(), cookie, gtk)
            val mainDirKey = data.optString("main_dir_key")
            val rootDirKey = data.optString("root_dir_key")
            val nick = data.optString("nickname").ifBlank {
                extractCookieValue(cookie, "uin").removePrefix("o").trimStart('0').ifBlank { "腾讯微云用户" }
            }
            val used = data.optLong("used_space", 0L)
            val total = data.optLong("total_space", 0L)
            val payload = JSONObject()
                .put("cookie", cookie)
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
            val cookie = obj.optString("cookie")
            if (cookie.isBlank()) throw IllegalStateException("腾讯微云登录已失效，请重新登录")
            val gtk = computeWeiyunGtk(cookie)
            var dirKey = parentId.ifBlank { obj.optString("main_dir_key") }
            var updated: String? = null
            if (dirKey.isBlank()) {
                val info = weiyunCall("DiskUserInfoGet", JSONObject(), cookie, gtk)
                dirKey = info.optString("main_dir_key")
                obj.put("main_dir_key", dirKey).put("root_dir_key", info.optString("root_dir_key"))
                updated = obj.toString()
            }
            val reqBody = JSONObject()
                .put("dir_list", JSONArray().put(JSONObject()
                    .put("get_type", 0)
                    .put("start", 0)
                    .put("count", 100)
                    .put("sort_field", 2)
                    .put("reverse_order", false)
                    .put("get_abstract_url", true)
                    .put("dir_key", dirKey)
                    .put("pdir_key", obj.optString("root_dir_key"))))
            val resp = weiyunCall("DiskDirBatchList", reqBody, cookie, gtk)
            val listArr = resp.optJSONArray("dir_list")
            val first = listArr?.optJSONObject(0) ?: resp
            val all = mutableListOf<ShareFile>()
            val dirs = first.optJSONArray("dir_list") ?: JSONArray()
            for (i in 0 until dirs.length()) {
                val d = dirs.optJSONObject(i) ?: continue
                val key = d.optString("dir_key")
                val name = d.optString("dir_name")
                if (key.isBlank() || name.isBlank()) continue
                all += ShareFile(fid = key, fname = name, fsize = 0L, isdir = true, pdirFid = dirKey, fidToken = "")
            }
            val files = first.optJSONArray("file_list") ?: JSONArray()
            for (i in 0 until files.length()) {
                val f = files.optJSONObject(i) ?: continue
                val id = f.optString("file_id")
                val name = f.optString("filename")
                if (id.isBlank() || name.isBlank()) continue
                all += ShareFile(fid = id, fname = name, fsize = f.optLong("file_size", 0L), isdir = false, pdirFid = dirKey, fidToken = f.optString("file_sha"))
            }
            ExternalDriveListResult(all, updated)
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("腾讯微云账号缺失")
            val cookie = obj.optString("cookie")
            val gtk = computeWeiyunGtk(cookie)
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
            val resp = weiyunCall("DiskFileBatchDownload", reqBody, cookie, gtk)
            val item = resp.optJSONArray("file_list")?.optJSONObject(0)
                ?: throw IllegalStateException("腾讯微云未返回下载信息")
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
            )
        }

    private fun weiyunCall(cmd: String, body: JSONObject, cookie: String, gtk: String): JSONObject {
        val uin = extractCookieValue(cookie, "p_uin").ifBlank { extractCookieValue(cookie, "uin") }
            .removePrefix("o").trimStart('0').toLongOrNull() ?: 0L
        val envelope = JSONObject().put(
            "req_header",
            JSONObject()
                .put("cmd", cmd)
                .put("main_v", 11)
                .put("sub_v", 1)
                .put("encrypt", 0)
                .put("msg_seq", System.currentTimeMillis() and 0x7fffffff)
                .put("source", 30111)
                .put("token_info", JSONObject().put("token_type", 0).put("login_key_type", 1))
                .put("client_ip", "127.0.0.1")
                .put("uin", uin),
        ).put("req_body", JSONObject().put("ReqMsg_body", JSONObject().put("ext_req_head", JSONObject()).put(".weiyun.${cmd}MsgReq_body", body)))
        val req = Request.Builder()
            .url("https://www.weiyun.com/webapp/json/weiyunQdiskClient/$cmd?g_tk=${URLEncoder.encode(gtk, "UTF-8")}")
            .header("User-Agent", DESKTOP_UA)
            .header("Origin", "https://www.weiyun.com")
            .header("Referer", "https://www.weiyun.com/disk")
            .header("Cookie", cookie)
            .post(JSONObject().put("data", envelope.toString()).toString().toRequestBody(JSON_MEDIA))
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            val root = parseJsonObjectSafe(raw) ?: throw IllegalStateException("腾讯微云响应异常（HTTP ${resp.code}）")
            val data = root.optJSONObject("data") ?: root
            val header = data.optJSONObject("rsp_header")
            val ret = header?.optInt("retcode", 0) ?: root.optInt("retcode", 0)
            if (ret == 100001 || ret == 100002 || ret == -10001) {
                throw IllegalStateException("腾讯微云登录已过期，请重新登录")
            }
            if (ret != 0) {
                val msg = header?.optString("retmsg").orEmpty().ifBlank { "腾讯微云请求失败（$ret）" }
                throw IllegalStateException(msg)
            }
            val rspBody = data.optJSONObject("rsp_body")?.optJSONObject("RspMsg_body") ?: return data
            val key = rspBody.keys().asSequence().firstOrNull { it.endsWith("MsgRsp_body") }
            return if (key != null) rspBody.optJSONObject(key) ?: rspBody else rspBody
        }
    }
}

// =========================================================================
// 5. 联通沃盘 (pan.wo.cn / panservice.mail.wo.cn)
// =========================================================================
class WopanDriveClient(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
) : NativeExternalDriveClient {
    override val platform = "wopan"
    override val rootFolderId = "0"

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(rawCredential)
            val token = obj?.optString("accessToken").orEmpty()
                .ifBlank { obj?.optString("access_token").orEmpty() }
                .ifBlank { obj?.optString("token").orEmpty() }
                .ifBlank { extractCookieValue(rawCredential, "accessToken") }
                .ifBlank { if (obj == null && !rawCredential.contains('=')) rawCredential.trim() else "" }
            val cookie = obj?.optString("cookie").orEmpty()
                .ifBlank { if (obj == null && rawCredential.contains('=')) rawCredential.trim() else "" }
            if (token.isBlank() && cookie.isBlank()) {
                throw IllegalStateException("未检测到联通沃盘登录凭证，请完成登录后保存或手动粘贴 accessToken")
            }
            val result = dispatcherCall("QueryAllFiles", JSONObject().put("parentDirectoryId", "0").put("pageNum", 0).put("pageSize", 10), token, cookie)
            val nick = obj?.optString("nickname").orEmpty().ifBlank { "联通沃盘用户" }
            val payload = JSONObject()
                .put("accessToken", token)
                .put("cookie", cookie)
                .put("nickname", nick)
                .put("verifiedCount", result.optJSONArray("files")?.length() ?: 0)
                .toString()
            ExternalDriveAccountInfo(nick, 0L, 0L, payload)
        }

    override suspend fun listFiles(payloadJson: String, parentId: String): ExternalDriveListResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("联通沃盘账号缺失")
            val token = obj.optString("accessToken")
            val cookie = obj.optString("cookie")
            val dirId = parentId.ifBlank { rootFolderId }
            val data = dispatcherCall(
                "QueryAllFiles",
                JSONObject().put("parentDirectoryId", dirId).put("pageNum", 0).put("pageSize", 100).put("sortRule", 0),
                token,
                cookie,
            )
            val arr = data.optJSONArray("files") ?: JSONArray()
            val all = mutableListOf<ShareFile>()
            for (i in 0 until arr.length()) {
                val f = arr.optJSONObject(i) ?: continue
                val id = f.optString("fid").ifBlank { f.optString("id") }
                val name = f.optString("name")
                if (id.isBlank() || name.isBlank()) continue
                val isDir = f.optInt("type", 1) == 0
                all += ShareFile(fid = id, fname = name, fsize = f.optLong("size", 0L), isdir = isDir, pdirFid = dirId, fidToken = "")
            }
            ExternalDriveListResult(all.sortedWith(compareByDescending<ShareFile> { it.isdir }.thenBy { it.fname.lowercase() }))
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("联通沃盘账号缺失")
            val token = obj.optString("accessToken")
            val cookie = obj.optString("cookie")
            val data = dispatcherCall(
                "GetDownloadUrlV2",
                JSONObject().put("fidList", JSONArray().put(file.fid)),
                token,
                cookie,
            )
            val item = data.optJSONArray("list")?.optJSONObject(0) ?: data
            val url = item.optString("downloadUrl").ifBlank { item.optString("url") }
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
            )
        }

    private fun dispatcherCall(key: String, param: JSONObject, accessToken: String, cookie: String): JSONObject {
        val header = JSONObject()
            .put("key", key)
            .put("resTime", System.currentTimeMillis())
            .put("reqSeq", System.currentTimeMillis() and 0x7fffffff)
            .put("channel", "wohome")
            .put("clientId", "1001000035")
            .put("version", "1.0.0")
            .apply { if (accessToken.isNotBlank()) put("token", accessToken) }
        val payload = JSONObject().put("header", header).put("body", param).toString()
        val req = Request.Builder()
            .url("https://panservice.mail.wo.cn/wohome/dispatcher")
            .header("User-Agent", DESKTOP_UA)
            .header("Origin", "https://pan.wo.cn")
            .header("Referer", "https://pan.wo.cn/")
            .apply {
                if (accessToken.isNotBlank()) header("accessToken", accessToken)
                if (cookie.isNotBlank()) header("Cookie", cookie)
            }
            .post(payload.toRequestBody(JSON_MEDIA))
            .build()
        clientProvider().newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            val root = parseJsonObjectSafe(raw) ?: throw IllegalStateException("联通沃盘响应异常（HTTP ${resp.code}）")
            val status = root.optString("STATUS").ifBlank { root.optJSONObject("RSP")?.optString("RSP_CODE").orEmpty() }
            if (status == "401" || status == "1001") throw IllegalStateException("联通沃盘登录已过期，请重新登录")
            val rsp = root.optJSONObject("RSP")?.optJSONObject("DATA") ?: root.optJSONObject("data") ?: root
            if (!resp.isSuccessful) throw IllegalStateException("联通沃盘请求失败（HTTP ${resp.code}）")
            return rsp
        }
    }
}

// =========================================================================
// 6. 城通网盘个人盘 (www.ctfile.com / rest.ctfile.com)
// =========================================================================
class CtfileDriveClient(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
) : NativeExternalDriveClient {
    override val platform = "ctfile"
    override val rootFolderId = "d0"

    override suspend fun verifyAndNormalize(rawCredential: String): ExternalDriveAccountInfo =
        withContext(Dispatchers.IO) {
            val cookie = parseJsonObjectSafe(rawCredential)?.optString("cookie").orEmpty()
                .ifBlank { rawCredential.trim() }
            if (cookie.isBlank()) throw IllegalStateException("未检测到城通网盘 Cookie，请先完成登录")
            val session = fetchSession(cookie)
            val payload = JSONObject()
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
            var session = obj.optString("session")
            var updated: String? = null
            if (session.isBlank() && cookie.isNotBlank()) {
                session = fetchSession(cookie)
                obj.put("session", session)
                updated = obj.toString()
            }
            val folderId = parentId.ifBlank { rootFolderId }
            val url = "https://rest.ctfile.com/v1/public/file/list"
            val body = JSONObject()
                .put("session", session)
                .put("folder_id", folderId)
                .put("reload", true)
            val req = Request.Builder()
                .url(url)
                .header("User-Agent", DESKTOP_UA)
                .header("Origin", "https://www.ctfile.com")
                .header("Referer", "https://www.ctfile.com/")
                .apply { if (cookie.isNotBlank()) header("Cookie", cookie) }
                .post(body.toString().toRequestBody(JSON_MEDIA))
                .build()
            val files = clientProvider().newCall(req).execute().use { resp ->
                val raw = resp.body?.string().orEmpty()
                val json = parseJsonObjectSafe(raw)
                    ?: throw IllegalStateException("城通目录响应异常（HTTP ${resp.code}）")
                if (json.optInt("code", 200) != 200 && json.optInt("code", 0) != 0) {
                    throw IllegalStateException(json.optString("message").ifBlank { "城通读取目录失败，请重新登录" })
                }
                val arr = json.optJSONArray("results") ?: json.optJSONArray("list") ?: JSONArray()
                buildList {
                    for (i in 0 until arr.length()) {
                        val item = arr.optJSONObject(i) ?: continue
                        val key = item.optString("key").ifBlank { item.optString("file_id") }
                        val name = item.optString("name").ifBlank { item.optString("file_name") }
                        if (key.isBlank() || name.isBlank()) continue
                        val isDir = key.startsWith("d") || item.optString("icon") == "folder"
                        add(ShareFile(fid = key, fname = name, fsize = item.optLong("size", 0L), isdir = isDir, pdirFid = folderId, fidToken = ""))
                    }
                }.sortedWith(compareByDescending<ShareFile> { it.isdir }.thenBy { it.fname.lowercase() })
            }
            ExternalDriveListResult(files, updated)
        }

    override suspend fun getDownloadLink(payloadJson: String, file: ShareFile): ExternalDriveDownloadResult =
        withContext(Dispatchers.IO) {
            val obj = parseJsonObjectSafe(payloadJson) ?: throw IllegalStateException("城通网盘账号缺失")
            val cookie = obj.optString("cookie")
            val session = obj.optString("session").ifBlank { fetchSession(cookie) }
            val body = JSONObject().put("session", session).put("file_id", file.fid)
            val req = Request.Builder()
                .url("https://rest.ctfile.com/v1/public/file/fetch")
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

    private fun fetchSession(cookie: String): String {
        val pubcookie = extractCookieValue(cookie, "pubcookie")
        if (pubcookie.isNotBlank()) return pubcookie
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
