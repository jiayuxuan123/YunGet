package com.yunget.app.data.community

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import android.webkit.CookieManager
import com.yunget.app.data.download.DownloadEngineRegistry
import com.yunget.app.data.network.HttpClients
import com.yunget.app.data.prefs.SettingsRepository
import com.yunget.app.util.DiagLog
import com.yunget.app.util.LogRedactor
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.net.URLEncoder
import java.util.UUID

data class CommunityAuthor(
    val uid: String,
    val nickname: String,
    val developer: Boolean,
)

data class CommunityImage(
    val id: String,
    val url: String,
    val width: Int,
    val height: Int,
)

data class CommunityPollOption(
    val id: String,
    val label: String,
    val votes: Int,
)

data class CommunityPoll(
    val expiresAt: Long,
    val closed: Boolean,
    val yourVote: String?,
    val total: Int,
    val options: List<CommunityPollOption>,
)

data class CommunityPost(
    val id: String,
    val body: String,
    val category: String,
    val product: String,
    val author: CommunityAuthor,
    val mine: Boolean,
    val developer: Boolean,
    val pinned: Boolean,
    val hidden: Boolean = false,
    val locked: Boolean,
    val status: String,
    val commentCount: Int,
    val likeCount: Int,
    val liked: Boolean,
    val createdAt: Long,
    val images: List<CommunityImage>,
    val poll: CommunityPoll?,
)

data class CommunityCommentParent(
    val id: String,
    val nickname: String,
    val preview: String?,
)

data class CommunityComment(
    val id: String,
    val body: String,
    val author: CommunityAuthor,
    val createdAt: Long,
    val mine: Boolean,
    val developer: Boolean,
    val parent: CommunityCommentParent?,
    val images: List<CommunityImage>,
)

data class CommunityFeedbackItem(
    val id: String,
    val nickname: String,
    val product: String,
    val category: String,
    val title: String,
    val body: String,
    val appVersion: String,
    val status: String,
    val createdAt: Long,
    val mine: Boolean,
    val hidden: Boolean = false,
    val isPrivate: Boolean = false,
)

data class CommunityFeedbackReply(
    val id: String,
    val nickname: String,
    val developer: Boolean,
    val body: String,
    val createdAt: Long,
)

data class CommunityChatMessage(
    val id: Long,
    val nickname: String,
    val body: String,
    val createdAt: Long,
    val hidden: Boolean = false,
)

data class AdminAnnouncementItem(
    val id: String,
    val title: String,
    val body: String,
    val date: String,
    val pinned: Boolean,
    val important: Boolean,
    val published: Boolean,
    val updatedAt: Long,
)

data class AdminAnalyticsVersionRow(val version: String, val installs: Int)
data class AdminAnalyticsPlatformRow(val platform: String, val installs: Int)
data class AdminAnalyticsDayRow(val day: String, val installs: Int, val events: Int)
data class AdminAnalyticsErrorRow(
    val event: String,
    val source: String,
    val engine: String,
    val error: String,
    val httpStatus: Int?,
    val stage: String,
    val count: Int,
    val installs: Int,
)

data class AdminAnalyticsReport(
    val days: Int,
    val versionFilter: String?,
    val provider: String,
    val installs: Int,
    val events: Int,
    val appOpens: Int,
    val resolveSuccesses: Int,
    val resolveFailures: Int,
    val downloadSuccesses: Int,
    val downloadFailures: Int,
    val versions: List<AdminAnalyticsVersionRow>,
    val platforms: List<AdminAnalyticsPlatformRow>,
    val daily: List<AdminAnalyticsDayRow>,
    val errors: List<AdminAnalyticsErrorRow>,
)

class AdminAuthRequiredException(message: String = "请先完成开发者 Cloudflare Access 登录验证") : IllegalStateException(message)

data class CommunitySession(
    val uid: String?,
    val nickname: String?,
    val recoveryReady: Boolean,
    val recoveryCode: String? = null,
)

data class CommunityAnnouncementAlert(
    val id: String,
    val title: String,
    val body: String,
    val date: String,
    val revision: Long,
)

data class CommunityNotificationItem(
    val id: Long,
    val kind: String,
    val postId: String?,
    val commentId: String?,
    val feedbackId: String?,
    val preview: String,
    val createdAt: Long,
    val read: Boolean,
    val actorNickname: String?,
)

data class CommunityInbox(
    val items: List<CommunityNotificationItem>,
    val announcements: List<CommunityAnnouncementAlert>,
    val unread: Int,
    val throughId: Long,
)

/**
 * 原生社区 REST 客户端：直接对接 Cloudflare Worker JSON API（免 WebView）。
 * - 与 WebView CookieManager 双向同步唯一会话 Cookie，彻底杜绝原生/网页双身份冲突；
 * - 完整支持通过 /api/media 上传 WebP 图片（发帖最多 4 张、评论最多 2 张）；
 * - 完整支持未读公告 + 互动通知同步已读（含开发者后台 CF_Authorization 队列同步）。
 */
class NativeCommunityClient(
    context: Context,
    private val clientProvider: () -> OkHttpClient = { HttpClients.apiClient() },
) {
    private val appContext = context.applicationContext
    private val prefs = appContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
    val appVersion: String by lazy {
        runCatching {
            appContext.packageManager.getPackageInfo(appContext.packageName, 0).versionName.orEmpty()
        }.getOrDefault("2.7.55").ifBlank { "2.7.55" }
    }

    fun currentToken(): String? {
        val webCookieResult = runCatching {
            CookieManager.getInstance().getCookie(CommunityApi.BASE_URL).orEmpty()
        }
        if (webCookieResult.isFailure) {
            return prefs.getString(KEY_TOKEN, null)?.takeIf { TOKEN_REGEX.matches(it) }
        }
        val webCookie = webCookieResult.getOrDefault("")
        val webToken = webCookie.split(';')
            .map { it.trim() }
            .firstOrNull { it.startsWith("$COOKIE_NAME=") }
            ?.substringAfter('=')
            ?.trim()
            ?.takeIf { TOKEN_REGEX.matches(it) }
        val stored = prefs.getString(KEY_TOKEN, null)?.takeIf { TOKEN_REGEX.matches(it) }
        if (webToken != null) {
            if (webToken != stored || !prefs.getBoolean(KEY_WEB_SYNCED, false)) {
                prefs.edit()
                    .putString(KEY_TOKEN, webToken)
                    .putBoolean(KEY_WEB_SYNCED, true)
                    .apply()
            }
            return webToken
        }
        if (stored != null) {
            if (prefs.getBoolean(KEY_WEB_SYNCED, false)) {
                prefs.edit()
                    .remove(KEY_TOKEN)
                    .putBoolean(KEY_WEB_SYNCED, false)
                    .apply()
                return null
            }
            syncTokenToWebCookie(stored)
            prefs.edit().putBoolean(KEY_WEB_SYNCED, true).apply()
            return stored
        }
        return null
    }

    fun saveToken(token: String?) {
        val clean = token?.takeIf { TOKEN_REGEX.matches(it) }
        val editor = prefs.edit()
        if (clean == null) {
            editor.remove(KEY_TOKEN).putBoolean(KEY_WEB_SYNCED, false)
        } else {
            editor.putString(KEY_TOKEN, clean).putBoolean(KEY_WEB_SYNCED, true)
        }
        editor.apply()
        syncTokenToWebCookie(clean)
    }

    private fun syncTokenToWebCookie(token: String?) {
        runCatching {
            val cm = CookieManager.getInstance()
            val value = if (token.isNullOrBlank()) {
                "$COOKIE_NAME=; Path=/; Max-Age=0; Secure; SameSite=Lax"
            } else {
                "$COOKIE_NAME=$token; Path=/; Max-Age=2592000; Secure; SameSite=Lax"
            }
            cm.setCookie(CommunityApi.BASE_URL, value)
            cm.flush()
        }
    }

    fun savedRecoveryCode(): String? = prefs.getString(KEY_RECOVERY_CODE, null)

    fun saveRecoveryCode(code: String?) {
        val editor = prefs.edit()
        if (code.isNullOrBlank()) editor.remove(KEY_RECOVERY_CODE) else editor.putString(KEY_RECOVERY_CODE, code)
        editor.apply()
    }

    suspend fun fetchSession(): CommunitySession = withContext(Dispatchers.IO) {
        val json = requestJson("GET", "/api/session")
        CommunitySession(
            uid = json.optString("uid").takeIf { it.isNotBlank() && it != "null" },
            nickname = json.optString("nickname").takeIf { it.isNotBlank() && it != "null" },
            recoveryReady = json.optBoolean("recoveryReady", false),
            recoveryCode = savedRecoveryCode(),
        )
    }

    suspend fun registerOrRename(nickname: String): CommunitySession = withContext(Dispatchers.IO) {
        val json = requestJson("POST", "/api/session", JSONObject().put("nickname", nickname.trim()))
        json.optString("sessionToken").takeIf { TOKEN_REGEX.matches(it) }?.let(::saveToken)
        val rec = json.optString("recoveryCode").takeIf { it.isNotBlank() && it != "null" }
        if (rec != null) saveRecoveryCode(rec)
        CommunitySession(
            uid = json.optString("uid").takeIf { it.isNotBlank() && it != "null" },
            nickname = json.optString("nickname").takeIf { it.isNotBlank() && it != "null" },
            recoveryReady = json.optBoolean("recoveryReady", false),
            recoveryCode = rec ?: savedRecoveryCode(),
        )
    }

    suspend fun recoverAccount(recoveryCode: String): CommunitySession = withContext(Dispatchers.IO) {
        val json = requestJson("POST", "/api/account/recover", JSONObject().put("recoveryCode", recoveryCode.trim()))
        json.optString("sessionToken").takeIf { TOKEN_REGEX.matches(it) }?.let(::saveToken)
        saveRecoveryCode(recoveryCode.trim())
        CommunitySession(
            uid = json.optString("uid").takeIf { it.isNotBlank() && it != "null" },
            nickname = json.optString("nickname").takeIf { it.isNotBlank() && it != "null" },
            recoveryReady = json.optBoolean("recoveryReady", true),
            recoveryCode = recoveryCode.trim(),
        )
    }

    suspend fun logout() = withContext(Dispatchers.IO) {
        runCatching { requestJson("POST", "/api/account/logout", JSONObject()) }
        saveToken(null)
    }

    suspend fun fetchPosts(category: String? = null, cursor: String? = null, limit: Int = 25): Pair<List<CommunityPost>, String?> =
        withContext(Dispatchers.IO) {
            val qs = buildList {
                add("limit=$limit")
                if (!category.isNullOrBlank()) add("category=${URLEncoder.encode(category, "UTF-8")}")
                if (!cursor.isNullOrBlank()) add("cursor=${URLEncoder.encode(cursor, "UTF-8")}")
            }.joinToString("&")
            val json = requestJson("GET", "/api/posts?$qs")
            val arr = json.optJSONArray("items") ?: JSONArray()
            val list = buildList {
                for (i in 0 until arr.length()) {
                    arr.optJSONObject(i)?.let { add(parsePost(it)) }
                }
            }
            val next = json.optString("next").takeIf { it.isNotBlank() && it != "null" }
            list to next
        }

    suspend fun fetchPostById(postId: String): CommunityPost = withContext(Dispatchers.IO) {
        val json = requestJson("GET", "/api/posts/$postId")
        parsePost(json.getJSONObject("post"))
    }

    suspend fun uploadImage(uri: Uri): CommunityImage = withContext(Dispatchers.IO) {
        val webpBytes = compressImageToWebp(appContext, uri)
            ?: throw IllegalStateException("图片读取或压缩失败，请选择清晰静态图片")
        val builder = Request.Builder()
            .url(CommunityApi.url("/api/media"))
            .header("Accept", "application/json")
            .header("Origin", CommunityApi.BASE_URL)
            .header("X-YunGet-Native", "1")
            .header("User-Agent", "YunGet/$appVersion (Android)")
            .header("Idempotency-Key", "yg-img-" + UUID.randomUUID().toString())
        currentToken()?.let { token ->
            builder.header("Authorization", "Bearer $token")
            builder.header("Cookie", "$COOKIE_NAME=$token")
        }
        builder.post(webpBytes.toRequestBody(WEBP_TYPE))
        clientProvider().newCall(builder.build()).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            val json = runCatching { JSONObject(raw) }.getOrNull()
            if (!resp.isSuccessful || json == null) {
                throw IllegalStateException(json?.optString("error").orEmpty().ifBlank { "图片上传失败（HTTP ${resp.code}）" })
            }
            CommunityImage(
                id = json.getString("id"),
                url = json.optString("url"),
                width = json.optInt("width"),
                height = json.optInt("height"),
            )
        }
    }

    suspend fun deleteUnusedImage(imageId: String) = withContext(Dispatchers.IO) {
        runCatching { requestJson("DELETE", "/api/media/$imageId") }
    }

    suspend fun createPost(
        body: String,
        category: String = "discussion",
        product: String = "yunget",
        imageIds: List<String> = emptyList(),
        pollOptions: List<String> = emptyList(),
        pollDurationHours: Int = 168,
    ): String = withContext(Dispatchers.IO) {
        val payload = JSONObject()
            .put("body", body.trim())
            .put("category", category)
            .put("product", product)
        if (imageIds.isNotEmpty()) {
            payload.put("images", JSONArray(imageIds))
        }
        if (pollOptions.size >= 2) {
            payload.put(
                "poll",
                JSONObject()
                    .put("options", JSONArray(pollOptions))
                    .put("durationHours", pollDurationHours),
            )
        }
        val json = requestJson("POST", "/api/posts", payload, idempotent = true)
        json.optString("id")
    }

    suspend fun toggleLike(postId: String, liked: Boolean): CommunityPost = withContext(Dispatchers.IO) {
        val json = requestJson("POST", "/api/posts/$postId/like", JSONObject().put("liked", liked))
        parsePost(json.getJSONObject("post"))
    }

    suspend fun votePoll(postId: String, optionId: String): CommunityPost = withContext(Dispatchers.IO) {
        val json = requestJson("POST", "/api/posts/$postId/vote", JSONObject().put("optionId", optionId))
        parsePost(json.getJSONObject("post"))
    }

    suspend fun deleteMyPost(postId: String) = withContext(Dispatchers.IO) {
        requestJson("DELETE", "/api/posts/$postId")
    }

    suspend fun deleteMyComment(postId: String, commentId: String) = withContext(Dispatchers.IO) {
        requestJson("DELETE", "/api/posts/$postId/comments", JSONObject().put("id", commentId))
    }

    suspend fun fetchComments(postId: String): List<CommunityComment> = withContext(Dispatchers.IO) {
        val json = requestJson("GET", "/api/posts/$postId/comments?limit=50")
        val arr = json.optJSONArray("items") ?: JSONArray()
        buildList {
            for (i in 0 until arr.length()) {
                val obj = arr.optJSONObject(i) ?: continue
                val authorObj = obj.optJSONObject("author") ?: JSONObject()
                val parentObj = obj.optJSONObject("parent")
                add(
                    CommunityComment(
                        id = obj.optString("id"),
                        body = obj.optString("body"),
                        author = CommunityAuthor(
                            uid = authorObj.optString("uid"),
                            nickname = authorObj.optString("nickname", "访客"),
                            developer = authorObj.optBoolean("developer") || obj.optBoolean("developer"),
                        ),
                        createdAt = obj.optLong("createdAt"),
                        mine = obj.optBoolean("mine"),
                        developer = obj.optBoolean("developer"),
                        parent = parentObj?.let {
                            CommunityCommentParent(
                                id = it.optString("id"),
                                nickname = it.optString("nickname", "访客"),
                                preview = it.optString("preview").takeIf { p -> p.isNotBlank() && p != "null" },
                            )
                        },
                        images = parseImages(obj.optJSONArray("images")),
                    ),
                )
            }
        }
    }

    suspend fun createComment(
        postId: String,
        body: String,
        parentId: String? = null,
        imageIds: List<String> = emptyList(),
    ): String = withContext(Dispatchers.IO) {
        val payload = JSONObject().put("body", body.trim()).apply {
            if (!parentId.isNullOrBlank()) put("parentId", parentId)
            if (imageIds.isNotEmpty()) put("images", JSONArray(imageIds))
        }
        val json = requestJson("POST", "/api/posts/$postId/comments", payload, idempotent = true)
        json.optString("id")
    }

    suspend fun fetchFeedback(page: Int = 0): List<CommunityFeedbackItem> = withContext(Dispatchers.IO) {
        val json = requestJson("GET", "/api/feedback?page=$page")
        val arr = json.optJSONArray("items") ?: JSONArray()
        buildList {
            for (i in 0 until arr.length()) {
                val obj = arr.optJSONObject(i) ?: continue
                add(parseFeedback(obj))
            }
        }
    }

    suspend fun fetchFeedbackDetail(id: String): Pair<CommunityFeedbackItem, List<CommunityFeedbackReply>> =
        withContext(Dispatchers.IO) {
            val json = requestJson("GET", "/api/feedback/$id")
            val item = parseFeedback(json.getJSONObject("item"))
            val arr = json.optJSONArray("replies") ?: JSONArray()
            val replies = buildList {
                for (i in 0 until arr.length()) {
                    val r = arr.optJSONObject(i) ?: continue
                    add(
                        CommunityFeedbackReply(
                            id = r.optString("id"),
                            nickname = r.optString("nickname", "访客"),
                            developer = r.optBoolean("developer"),
                            body = r.optString("body"),
                            createdAt = r.optLong("created_at"),
                        ),
                    )
                }
            }
            item to replies
        }

    suspend fun submitFeedback(category: String, title: String, body: String): String =
        withContext(Dispatchers.IO) {
            val json = requestJson(
                "POST",
                "/api/feedback",
                JSONObject()
                    .put("product", "yunget")
                    .put("category", category)
                    .put("title", title.trim())
                    .put("body", body.trim())
                    .put("app_version", appVersion)
                    .put("private", false),
                idempotent = true,
            )
            json.optString("id")
        }

    suspend fun replyFeedback(id: String, body: String) = withContext(Dispatchers.IO) {
        requestJson("POST", "/api/feedback/$id/replies", JSONObject().put("body", body.trim()), idempotent = true)
    }

    suspend fun deleteMyFeedback(feedbackId: String) = withContext(Dispatchers.IO) {
        requestJson("DELETE", "/api/feedback/$feedbackId")
    }

    fun buildDiagnosticSummary(): String = buildSanitizedDiagnosticSummary(appContext)

    suspend fun fetchChat(after: Long = 0L): List<CommunityChatMessage> = withContext(Dispatchers.IO) {
        val json = requestJson("GET", "/api/chat?after=$after")
        val arr = json.optJSONArray("items") ?: JSONArray()
        buildList {
            for (i in 0 until arr.length()) {
                val m = arr.optJSONObject(i) ?: continue
                add(
                    CommunityChatMessage(
                        id = m.optLong("id"),
                        nickname = m.optString("nickname", "访客"),
                        body = m.optString("body"),
                        createdAt = m.optLong("created_at"),
                    ),
                )
            }
        }
    }

    suspend fun sendChat(body: String) = withContext(Dispatchers.IO) {
        requestJson("POST", "/api/chat", JSONObject().put("body", body.trim()), idempotent = true)
    }

    suspend fun fetchInbox(): CommunityInbox = withContext(Dispatchers.IO) {
        val json = requestJson("GET", "/api/notifications")
        parseInbox(json)
    }

    /**
     * 精确调用服务端 POST /api/notifications/read：
     * 同时把 throughId（互动通知高水位）和未读公告列表（id + revision）全部标为已读；
     * 若本机 WebView 持有开发者 Cloudflare Access Cookie（CF_Authorization），也顺手同步清理开发者队列。
     */
    suspend fun markInboxRead(inbox: CommunityInbox) = withContext(Dispatchers.IO) {
        val annArr = JSONArray()
        inbox.announcements.forEach { a ->
            annArr.put(JSONObject().put("id", a.id).put("revision", a.revision))
        }
        val payload = JSONObject()
            .put("throughId", inbox.throughId)
            .put("ids", JSONArray(inbox.items.filter { !it.read }.map { it.id }))
            .put("announcements", annArr)
        requestJson("POST", "/api/notifications/read", payload)

        // 若当前设备同时登录了开发者后台（CF_Authorization），同步消除开发者通知未读
        val fullWebCookie = runCatching {
            CookieManager.getInstance().getCookie(CommunityApi.BASE_URL).orEmpty()
        }.getOrDefault("")
        if (fullWebCookie.contains("CF_Authorization=")) {
            runCatching {
                val adminClient = noRedirectClient()
                val adminInboxReq = Request.Builder()
                    .url(CommunityApi.url("/admin/api/notifications"))
                    .header("Accept", "application/json")
                    .header("Cookie", fullWebCookie)
                    .get()
                    .build()
                val adminJson = adminClient.newCall(adminInboxReq).execute().use { resp ->
                    if (resp.isSuccessful) runCatching { JSONObject(resp.body?.string().orEmpty()) }.getOrNull() else null
                }
                if (adminJson != null) {
                    val adminInbox = parseInbox(adminJson)
                    val adminAnn = JSONArray()
                    adminInbox.announcements.forEach { a ->
                        adminAnn.put(JSONObject().put("id", a.id).put("revision", a.revision))
                    }
                    val adminBody = JSONObject()
                        .put("throughId", adminInbox.throughId)
                        .put("ids", JSONArray(adminInbox.items.filter { !it.read }.map { it.id }))
                        .put("announcements", adminAnn)
                        .toString()
                        .toRequestBody(JSON_TYPE)
                    val markAdmin = Request.Builder()
                        .url(CommunityApi.url("/admin/api/notifications/read"))
                        .header("Accept", "application/json")
                        .header("Origin", CommunityApi.BASE_URL)
                        .header("Cookie", fullWebCookie)
                        .post(adminBody)
                        .build()
                    adminClient.newCall(markAdmin).execute().close()
                }
            }
        }
    }

    suspend fun downloadMediaBytes(relativeOrFullUrl: String): ByteArray? = withContext(Dispatchers.IO) {
        val full = if (relativeOrFullUrl.startsWith("http")) relativeOrFullUrl else CommunityApi.url(relativeOrFullUrl)
        val req = Request.Builder()
            .url(full)
            .header("User-Agent", "YunGet/$appVersion (Android)")
            .apply {
                val webCookie = adminWebCookieHeader()
                if (relativeOrFullUrl.startsWith("/admin/") && webCookie != null) {
                    header("Cookie", webCookie)
                } else {
                    currentToken()?.let { header("Authorization", "Bearer $it") }
                }
            }
            .get()
            .build()
        runCatching {
            clientProvider().newCall(req).execute().use { resp ->
                if (resp.isSuccessful) resp.body?.bytes() else null
            }
        }.getOrNull()
    }

    // =========================================================================
    // 开发者后台原生 API（/admin/api/*，基于 Cloudflare Access CF_Authorization）
    // =========================================================================

    fun adminWebCookieHeader(): String? = runCatching {
        CookieManager.getInstance().getCookie(CommunityApi.BASE_URL)?.takeIf { it.contains("CF_Authorization=") }
    }.getOrNull()

    suspend fun adminCheckSession(): Boolean = withContext(Dispatchers.IO) {
        runCatching {
            val json = requestAdminJson("GET", "/admin/api/session")
            json.optBoolean("developer", false)
        }.getOrDefault(false)
    }

    suspend fun adminFetchPosts(category: String? = null, includeHidden: Boolean = true, limit: Int = 30): List<CommunityPost> =
        withContext(Dispatchers.IO) {
            val qs = buildList {
                add("limit=$limit")
                if (includeHidden) add("include_hidden=1")
                if (!category.isNullOrBlank()) add("category=${URLEncoder.encode(category, "UTF-8")}")
            }.joinToString("&")
            val json = requestAdminJson("GET", "/admin/api/posts?$qs")
            val arr = json.optJSONArray("items") ?: JSONArray()
            buildList {
                for (i in 0 until arr.length()) arr.optJSONObject(i)?.let { add(parsePost(it)) }
            }
        }

    suspend fun adminUploadImage(uri: Uri): CommunityImage = withContext(Dispatchers.IO) {
        val cookie = adminWebCookieHeader() ?: throw AdminAuthRequiredException()
        val webpBytes = compressImageToWebp(appContext, uri)
            ?: throw IllegalStateException("图片读取或压缩失败，请选择清晰静态图片")
        val noRedirectClient = clientProvider().newBuilder().followRedirects(false).followSslRedirects(false).build()
        val req = Request.Builder()
            .url(CommunityApi.url("/admin/api/media"))
            .header("Accept", "application/json")
            .header("Origin", CommunityApi.BASE_URL)
            .header("Cookie", cookie)
            .header("User-Agent", "YunGet/$appVersion (Android)")
            .header("Idempotency-Key", "yg-adm-img-" + UUID.randomUUID().toString())
            .post(webpBytes.toRequestBody(WEBP_TYPE))
            .build()
        noRedirectClient.newCall(req).execute().use { resp ->
            if (resp.code in 300..399 || resp.code == 401 || resp.code == 403) throw AdminAuthRequiredException()
            val raw = resp.body?.string().orEmpty()
            val json = runCatching { JSONObject(raw) }.getOrNull()
            if (!resp.isSuccessful || json == null) {
                throw IllegalStateException(json?.optString("error").orEmpty().ifBlank { "图片上传失败（HTTP ${resp.code}）" })
            }
            CommunityImage(json.getString("id"), json.optString("url"), json.optInt("width"), json.optInt("height"))
        }
    }

    suspend fun adminCreatePost(
        body: String,
        category: String = "discussion",
        imageIds: List<String> = emptyList(),
        pollOptions: List<String> = emptyList(),
        pollDurationHours: Int = 168,
    ): String = withContext(Dispatchers.IO) {
        val payload = JSONObject()
            .put("body", body.trim())
            .put("category", category)
            .put("product", "yunget")
        if (imageIds.isNotEmpty()) payload.put("images", JSONArray(imageIds.take(4)))
        val cleanPoll = pollOptions.map { it.trim() }.filter { it.isNotEmpty() }.take(6)
        if (cleanPoll.size >= 2) {
            payload.put("poll", JSONObject().put("options", JSONArray(cleanPoll)).put("durationHours", pollDurationHours))
        }
        requestAdminJson("POST", "/admin/api/posts", payload, idempotent = true).optString("id")
    }

    suspend fun adminFetchPostById(postId: String): CommunityPost = withContext(Dispatchers.IO) {
        val json = requestAdminJson("GET", "/admin/api/posts/$postId")
        parsePost(json.getJSONObject("post"))
    }

    suspend fun adminDeleteUnusedImage(imageId: String) = withContext(Dispatchers.IO) {
        runCatching { requestAdminJson("DELETE", "/admin/media/$imageId") }
    }

    suspend fun adminVotePoll(postId: String, optionId: String): CommunityPost = withContext(Dispatchers.IO) {
        val json = requestAdminJson("POST", "/admin/api/posts/$postId/vote", JSONObject().put("optionId", optionId))
        parsePost(json.getJSONObject("post"))
    }

    suspend fun adminFetchComments(postId: String): List<CommunityComment> = withContext(Dispatchers.IO) {
        val json = requestAdminJson("GET", "/admin/api/posts/$postId/comments?limit=50")
        val arr = json.optJSONArray("items") ?: JSONArray()
        buildList {
            for (i in 0 until arr.length()) {
                val c = arr.optJSONObject(i) ?: continue
                val authorObj = c.optJSONObject("author") ?: JSONObject()
                val parentObj = c.optJSONObject("parent")
                add(
                    CommunityComment(
                        id = c.optString("id"),
                        body = c.optString("body"),
                        author = CommunityAuthor(
                            uid = authorObj.optString("uid"),
                            nickname = authorObj.optString("nickname", "访客"),
                            developer = authorObj.optBoolean("developer") || c.optBoolean("developer"),
                        ),
                        createdAt = c.optLong("createdAt"),
                        mine = c.optBoolean("mine"),
                        developer = c.optBoolean("developer"),
                        parent = parentObj?.let {
                            CommunityCommentParent(
                                id = it.optString("id"),
                                nickname = it.optString("nickname", "访客"),
                                preview = it.optString("preview").takeIf { s -> s.isNotBlank() && s != "null" },
                            )
                        },
                        images = parseImages(c.optJSONArray("images")),
                    ),
                )
            }
        }
    }

    suspend fun adminCreateComment(
        postId: String,
        body: String,
        parentId: String? = null,
        imageIds: List<String> = emptyList(),
    ) = withContext(Dispatchers.IO) {
        val payload = JSONObject().put("body", body.trim())
        if (!parentId.isNullOrBlank()) payload.put("parentId", parentId)
        if (imageIds.isNotEmpty()) payload.put("images", JSONArray(imageIds.take(2)))
        requestAdminJson("POST", "/admin/api/posts/$postId/comments", payload, idempotent = true)
    }

    suspend fun adminModeratePost(
        postId: String,
        pinned: Boolean? = null,
        hidden: Boolean? = null,
        locked: Boolean? = null,
        status: String? = null,
    ) = withContext(Dispatchers.IO) {
        val payload = JSONObject()
        if (pinned != null) payload.put("pinned", pinned)
        if (hidden != null) payload.put("hidden", hidden)
        if (locked != null) payload.put("locked", locked)
        if (status != null) payload.put("status", status)
        requestAdminJson("PATCH", "/admin/api/posts/$postId/moderate", payload)
    }

    suspend fun adminDeletePost(postId: String) = withContext(Dispatchers.IO) {
        requestAdminJson("DELETE", "/admin/api/posts/$postId")
    }

    suspend fun adminFetchFeedback(status: String? = null, page: Int = 0): List<CommunityFeedbackItem> =
        withContext(Dispatchers.IO) {
            val qs = buildList {
                add("page=$page")
                if (!status.isNullOrBlank()) add("status=${URLEncoder.encode(status, "UTF-8")}")
            }.joinToString("&")
            val json = requestAdminJson("GET", "/admin/api/feedback?$qs")
            val arr = json.optJSONArray("items") ?: JSONArray()
            buildList {
                for (i in 0 until arr.length()) arr.optJSONObject(i)?.let { add(parseFeedback(it)) }
            }
        }

    suspend fun adminFetchFeedbackDetail(id: String): Pair<CommunityFeedbackItem, List<CommunityFeedbackReply>> =
        withContext(Dispatchers.IO) {
            val json = requestAdminJson("GET", "/admin/api/feedback/$id")
            val item = parseFeedback(json.getJSONObject("item"))
            val arr = json.optJSONArray("replies") ?: JSONArray()
            val replies = buildList {
                for (i in 0 until arr.length()) {
                    val r = arr.optJSONObject(i) ?: continue
                    add(
                        CommunityFeedbackReply(
                            id = r.optString("id"),
                            nickname = r.optString("nickname", "访客"),
                            developer = r.optBoolean("developer"),
                            body = r.optString("body"),
                            createdAt = r.optLong("created_at"),
                        ),
                    )
                }
            }
            item to replies
        }

    suspend fun adminReplyFeedback(id: String, body: String) = withContext(Dispatchers.IO) {
        requestAdminJson("POST", "/admin/api/feedback/$id/replies", JSONObject().put("body", body.trim()), idempotent = true)
    }

    suspend fun adminUpdateFeedback(id: String, status: String? = null, hidden: Boolean? = null) =
        withContext(Dispatchers.IO) {
            val payload = JSONObject()
            if (status != null) payload.put("status", status)
            if (hidden != null) payload.put("hidden", hidden)
            requestAdminJson("PATCH", "/admin/api/feedback/$id", payload)
        }

    suspend fun adminFetchAnnouncements(): List<AdminAnnouncementItem> = withContext(Dispatchers.IO) {
        val json = requestAdminJson("GET", "/admin/api/announcements")
        val arr = json.optJSONArray("items") ?: JSONArray()
        buildList {
            for (i in 0 until arr.length()) {
                val a = arr.optJSONObject(i) ?: continue
                add(
                    AdminAnnouncementItem(
                        id = a.optString("id"),
                        title = a.optString("title"),
                        body = a.optString("body"),
                        date = a.optString("date"),
                        pinned = a.optInt("pinned", 0) != 0 || a.optBoolean("pinned"),
                        important = a.optInt("important", 0) != 0 || a.optBoolean("important"),
                        published = a.optInt("published", 1) != 0 || a.optBoolean("published", true),
                        updatedAt = a.optLong("updated_at"),
                    ),
                )
            }
        }
    }

    suspend fun adminSaveAnnouncement(
        id: String? = null,
        title: String,
        body: String,
        date: String,
        pinned: Boolean,
        important: Boolean,
        published: Boolean,
    ): String = withContext(Dispatchers.IO) {
        val payload = JSONObject()
            .put("title", title.trim())
            .put("body", body.trim())
            .put("date", date.trim())
            .put("pinned", pinned)
            .put("important", important)
            .put("published", published)
        if (!id.isNullOrBlank()) payload.put("id", id)
        requestAdminJson("POST", "/admin/api/announcements", payload).optString("id")
    }

    suspend fun adminFetchAnalytics(days: Int = 7, version: String? = null): AdminAnalyticsReport =
        withContext(Dispatchers.IO) {
            val qs = buildList {
                add("days=$days")
                if (!version.isNullOrBlank()) add("version=${URLEncoder.encode(version, "UTF-8")}")
            }.joinToString("&")
            val json = requestAdminJson("GET", "/admin/api/analytics?$qs")
            val sum = json.optJSONObject("summary") ?: JSONObject()
            val verArr = json.optJSONArray("versions") ?: JSONArray()
            val platArr = json.optJSONArray("platforms") ?: JSONArray()
            val dayArr = json.optJSONArray("daily") ?: JSONArray()
            val errArr = json.optJSONArray("errors") ?: JSONArray()
            AdminAnalyticsReport(
                days = json.optInt("days", days),
                versionFilter = json.optString("version").takeIf { it.isNotBlank() && it != "null" },
                provider = json.optString("provider", "d1-daily-rollup"),
                installs = sum.optInt("installs"),
                events = sum.optInt("events"),
                appOpens = sum.optInt("app_opens"),
                resolveSuccesses = sum.optInt("resolve_successes"),
                resolveFailures = sum.optInt("resolve_failures"),
                downloadSuccesses = sum.optInt("download_successes"),
                downloadFailures = sum.optInt("download_failures"),
                versions = buildList {
                    for (i in 0 until verArr.length()) {
                        val r = verArr.optJSONObject(i) ?: continue
                        add(AdminAnalyticsVersionRow(r.optString("app_version", "unknown"), r.optInt("installs")))
                    }
                },
                platforms = buildList {
                    for (i in 0 until platArr.length()) {
                        val r = platArr.optJSONObject(i) ?: continue
                        add(AdminAnalyticsPlatformRow(r.optString("platform", "unknown"), r.optInt("installs")))
                    }
                },
                daily = buildList {
                    for (i in 0 until dayArr.length()) {
                        val r = dayArr.optJSONObject(i) ?: continue
                        add(AdminAnalyticsDayRow(r.optString("day"), r.optInt("installs"), r.optInt("count")))
                    }
                },
                errors = buildList {
                    for (i in 0 until errArr.length()) {
                        val r = errArr.optJSONObject(i) ?: continue
                        val status = if (r.isNull("http_status")) null else r.optInt("http_status").takeIf { it > 0 }
                        add(
                            AdminAnalyticsErrorRow(
                                event = r.optString("event"),
                                source = r.optString("source"),
                                engine = r.optString("engine"),
                                error = r.optString("error"),
                                httpStatus = status,
                                stage = r.optString("stage"),
                                count = r.optInt("count"),
                                installs = r.optInt("installs"),
                            ),
                        )
                    }
                },
            )
        }

    suspend fun adminFetchInbox(): CommunityInbox = withContext(Dispatchers.IO) {
        parseInbox(requestAdminJson("GET", "/admin/api/notifications"))
    }

    suspend fun adminMarkInboxRead(inbox: CommunityInbox) = withContext(Dispatchers.IO) {
        val annArr = JSONArray()
        inbox.announcements.forEach { a -> annArr.put(JSONObject().put("id", a.id).put("revision", a.revision)) }
        val payload = JSONObject()
            .put("throughId", inbox.throughId)
            .put("ids", JSONArray(inbox.items.filter { !it.read }.map { it.id }))
            .put("announcements", annArr)
        requestAdminJson("POST", "/admin/api/notifications/read", payload)
    }

    suspend fun adminFetchChat(): List<CommunityChatMessage> = withContext(Dispatchers.IO) {
        val json = requestAdminJson("GET", "/admin/api/chat")
        val arr = json.optJSONArray("items") ?: JSONArray()
        buildList {
            for (i in 0 until arr.length()) {
                val m = arr.optJSONObject(i) ?: continue
                add(
                    CommunityChatMessage(
                        id = m.optLong("id"),
                        nickname = m.optString("nickname", "访客"),
                        body = m.optString("body"),
                        createdAt = m.optLong("created_at"),
                        hidden = m.optInt("hidden", 0) != 0 || m.optBoolean("hidden"),
                    ),
                )
            }
        }
    }

    suspend fun adminSetChatHidden(id: Long, hidden: Boolean) = withContext(Dispatchers.IO) {
        requestAdminJson("PATCH", "/admin/api/messages/$id", JSONObject().put("hidden", hidden))
    }

    private fun noRedirectClient(): OkHttpClient =
        clientProvider().newBuilder().followRedirects(false).followSslRedirects(false).build()

    private fun requestAdminJson(
        method: String,
        path: String,
        body: JSONObject? = null,
        idempotent: Boolean = false,
    ): JSONObject {
        val cookie = adminWebCookieHeader() ?: throw AdminAuthRequiredException()
        val noRedirectClient = noRedirectClient()
        val builder = Request.Builder()
            .url(CommunityApi.url(path))
            .header("Accept", "application/json")
            .header("Origin", CommunityApi.BASE_URL)
            .header("Cookie", cookie)
            .header("User-Agent", "YunGet/$appVersion (Android)")
        if (idempotent) builder.header("Idempotency-Key", "yg-adm-" + UUID.randomUUID().toString())
        if (method == "GET") builder.get()
        else if (method == "DELETE" && body == null) builder.delete()
        else builder.method(method, (body ?: JSONObject()).toString().toRequestBody(JSON_TYPE))
        noRedirectClient.newCall(builder.build()).execute().use { resp ->
            if (resp.code in 300..399 || resp.code == 401 || resp.code == 403) {
                throw AdminAuthRequiredException("开发者登录已过期，请重新完成 Cloudflare Access 验证")
            }
            val raw = resp.body?.string().orEmpty()
            val trimmed = raw.trimStart()
            if (trimmed.startsWith("<")) {
                throw AdminAuthRequiredException("开发者会话未授权，请重新完成 Cloudflare Access 验证")
            }
            val json = runCatching { JSONObject(raw) }.getOrNull()
            if (!resp.isSuccessful) {
                throw IllegalStateException(json?.optString("error").orEmpty().ifBlank { "开发者请求失败（HTTP ${resp.code}）" })
            }
            return json ?: JSONObject()
        }
    }

    private fun parseInbox(json: JSONObject): CommunityInbox {
        val itemsArr = json.optJSONArray("items") ?: JSONArray()
        val items = buildList {
            for (i in 0 until itemsArr.length()) {
                val n = itemsArr.optJSONObject(i) ?: continue
                add(
                    CommunityNotificationItem(
                        id = n.optLong("id"),
                        kind = n.optString("kind"),
                        postId = n.optString("postId").takeIf { it.isNotBlank() && it != "null" },
                        commentId = n.optString("commentId").takeIf { it.isNotBlank() && it != "null" },
                        feedbackId = n.optString("feedbackId").takeIf { it.isNotBlank() && it != "null" },
                        preview = n.optString("preview"),
                        createdAt = n.optLong("createdAt"),
                        read = n.optBoolean("read"),
                        actorNickname = n.optJSONObject("actor")?.optString("nickname")?.takeIf { it.isNotBlank() },
                    ),
                )
            }
        }
        val annArr = json.optJSONArray("announcements") ?: JSONArray()
        val announcements = buildList {
            for (i in 0 until annArr.length()) {
                val a = annArr.optJSONObject(i) ?: continue
                add(
                    CommunityAnnouncementAlert(
                        id = a.optString("id"),
                        title = a.optString("title"),
                        body = a.optString("body"),
                        date = a.optString("date"),
                        revision = a.optLong("revision"),
                    ),
                )
            }
        }
        return CommunityInbox(
            items = items,
            announcements = announcements,
            unread = json.optInt("unread", items.count { !it.read } + announcements.size),
            throughId = json.optLong("throughId", items.maxOfOrNull { it.id } ?: 0L),
        )
    }

    private fun requestJson(
        method: String,
        path: String,
        body: JSONObject? = null,
        idempotent: Boolean = false,
    ): JSONObject {
        val builder = Request.Builder()
            .url(CommunityApi.url(path))
            .header("Accept", "application/json")
            .header("Origin", CommunityApi.BASE_URL)
            .header("X-YunGet-Native", "1")
            .header("User-Agent", "YunGet/$appVersion (Android)")
        currentToken()?.let { token ->
            builder.header("Authorization", "Bearer $token")
            builder.header("Cookie", "$COOKIE_NAME=$token")
        }
        if (idempotent) {
            builder.header("Idempotency-Key", "yg-" + UUID.randomUUID().toString())
        }
        if (method == "GET") {
            builder.get()
        } else if (method == "DELETE" && body == null) {
            builder.delete()
        } else {
            val reqBody = (body ?: JSONObject()).toString().toRequestBody(JSON_TYPE)
            builder.method(method, reqBody)
        }
        clientProvider().newCall(builder.build()).execute().use { resp ->
            resp.headers("Set-Cookie").forEach { setCookie ->
                if (setCookie.startsWith("$COOKIE_NAME=")) {
                    val value = setCookie.substringAfter("$COOKIE_NAME=").substringBefore(';').trim()
                    if (TOKEN_REGEX.matches(value)) saveToken(value)
                }
            }
            val raw = resp.body?.string().orEmpty()
            val json = runCatching { JSONObject(raw) }.getOrNull()
            if (!resp.isSuccessful) {
                val msg = json?.optString("error").orEmpty().ifBlank { "社区请求失败（HTTP ${resp.code}）" }
                throw IllegalStateException(msg)
            }
            return json ?: JSONObject()
        }
    }

    private fun parsePost(obj: JSONObject): CommunityPost {
        val authorObj = obj.optJSONObject("author") ?: JSONObject()
        val pollObj = obj.optJSONObject("poll")
        val poll = pollObj?.let { p ->
            val optsArr = p.optJSONArray("options") ?: JSONArray()
            val opts = buildList {
                for (j in 0 until optsArr.length()) {
                    val o = optsArr.optJSONObject(j) ?: continue
                    add(CommunityPollOption(o.optString("id"), o.optString("label"), o.optInt("votes")))
                }
            }
            CommunityPoll(
                expiresAt = p.optLong("expiresAt"),
                closed = p.optBoolean("closed"),
                yourVote = p.optString("yourVote").takeIf { it.isNotBlank() && it != "null" },
                total = p.optInt("total"),
                options = opts,
            )
        }
        return CommunityPost(
            id = obj.optString("id"),
            body = obj.optString("body"),
            category = obj.optString("category", "discussion"),
            product = obj.optString("product", "yunget"),
            author = CommunityAuthor(
                uid = authorObj.optString("uid"),
                nickname = authorObj.optString("nickname", "访客"),
                developer = authorObj.optBoolean("developer") || obj.optBoolean("developer"),
            ),
            mine = obj.optBoolean("mine"),
            developer = obj.optBoolean("developer"),
            pinned = obj.optBoolean("pinned"),
            hidden = obj.optBoolean("hidden"),
            locked = obj.optBoolean("locked"),
            status = obj.optString("status", "new"),
            commentCount = obj.optInt("commentCount"),
            likeCount = obj.optInt("likeCount"),
            liked = obj.optBoolean("liked"),
            createdAt = obj.optLong("createdAt"),
            images = parseImages(obj.optJSONArray("images")),
            poll = poll,
        )
    }

    private fun parseImages(arr: JSONArray?): List<CommunityImage> {
        if (arr == null) return emptyList()
        return buildList {
            for (i in 0 until arr.length()) {
                val img = arr.optJSONObject(i) ?: continue
                val url = img.optString("url")
                if (url.isNotBlank()) {
                    add(CommunityImage(img.optString("id"), url, img.optInt("width"), img.optInt("height")))
                }
            }
        }
    }

    private fun parseFeedback(obj: JSONObject) = CommunityFeedbackItem(
        id = obj.optString("id"),
        nickname = obj.optString("nickname", "访客"),
        product = obj.optString("product", "yunget"),
        category = obj.optString("category", "bug"),
        title = obj.optString("title"),
        body = obj.optString("body"),
        appVersion = obj.optString("app_version"),
        status = obj.optString("status", "new"),
        createdAt = obj.optLong("created_at"),
        mine = obj.optBoolean("mine"),
        hidden = obj.optBoolean("hidden") || obj.optInt("hidden", 0) != 0,
        isPrivate = obj.optBoolean("private") || obj.optInt("private", 0) != 0,
    )

    companion object {
        private const val PREFS_NAME = "community_native_session"
        private const val KEY_TOKEN = "session_token"
        private const val KEY_WEB_SYNCED = "web_session_synced"
        private const val KEY_RECOVERY_CODE = "recovery_code"
        private const val COOKIE_NAME = "__Host-yunget-community"
        private val TOKEN_REGEX = Regex("^[a-f0-9]{64}$")
        private val JSON_TYPE = "application/json; charset=utf-8".toMediaType()
        private val WEBP_TYPE = "image/webp".toMediaType()
        const val DIAG_SUMMARY_MARKER = "--- 设备与诊断摘要（已脱敏）---"
        private const val DIAG_SUMMARY_MAX_CHARS = 1400
        private val DIAG_CONTROL_CHARS = Regex("[\\u0000-\\u0008\\u000B\\u000C\\u000E-\\u001F]")

        private fun sanitizeDiagLine(raw: String): String {
            val stripped = DIAG_CONTROL_CHARS.replace(raw, " ")
            return DiagLog.redact(LogRedactor.line(stripped)).trimEnd()
        }

        /**
         * 采集设备环境与最近错误/崩溃日志尾部，经双重脱敏（[LogRedactor.line] + [DiagLog.redact]）
         * 并剥离控制字符，严格控制总长 <= 1400 字符。
         */
        fun buildSanitizedDiagnosticSummary(context: Context): String {
            val appCtx = context.applicationContext
            val pkg = runCatching { appCtx.packageManager.getPackageInfo(appCtx.packageName, 0) }.getOrNull()
            val versionName = pkg?.versionName?.takeIf { it.isNotBlank() } ?: "unknown"
            val versionCode = pkg?.let {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) it.longVersionCode
                else @Suppress("DEPRECATION") it.versionCode.toLong()
            } ?: 0L
            val deviceModel = listOf(Build.MANUFACTURER, Build.MODEL)
                .map { it.orEmpty().trim() }
                .filter { it.isNotEmpty() }
                .joinToString(" ")
                .ifBlank { "unknown" }
            val primaryAbi = Build.SUPPORTED_ABIS.firstOrNull().orEmpty().ifBlank { "unknown" }
            val engineLabel = runCatching {
                val settings = SettingsRepository(appCtx)
                if (settings.downloadEngine == SettingsRepository.ENGINE_GOPEED) {
                    "Gopeed (${settings.downloadEngineId})"
                } else {
                    val name = DownloadEngineRegistry.find(settings.downloadEngineId)?.displayName ?: settings.downloadEngineId
                    "$name (${settings.downloadEngineId})"
                }
            }.getOrDefault("unknown")

            val header = buildString {
                appendLine(DIAG_SUMMARY_MARKER)
                appendLine("应用版本：$versionName ($versionCode)")
                appendLine("系统版本：Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})")
                appendLine("设备机型：${sanitizeDiagLine(deviceModel)}")
                appendLine("主架构：${sanitizeDiagLine(primaryAbi)}")
                append("下载引擎：${sanitizeDiagLine(engineLabel)}")
            }

            val rawErrors = DiagLog.readErrors(appCtx)
            if (rawErrors.isNullOrBlank()) {
                return "$header\n最近错误日志：暂无记录".take(DIAG_SUMMARY_MAX_CHARS)
            }

            val logPrefix = "\n最近错误日志（已脱敏）：\n"
            val budget = (DIAG_SUMMARY_MAX_CHARS - header.length - logPrefix.length).coerceAtLeast(120)
            val tailLines = rawErrors.lineSequence()
                .map { sanitizeDiagLine(it) }
                .filter { it.isNotBlank() }
                .toList()
            if (tailLines.isEmpty()) {
                return "$header\n最近错误日志：暂无记录".take(DIAG_SUMMARY_MAX_CHARS)
            }

            val selectedReversed = mutableListOf<String>()
            var used = 0
            for (idx in tailLines.lastIndex downTo 0) {
                val line = tailLines[idx]
                val addLen = line.length + (if (selectedReversed.isEmpty()) 0 else 1)
                if (used + addLen > budget) {
                    if (selectedReversed.isEmpty()) {
                        selectedReversed += line.takeLast(budget)
                    }
                    break
                }
                selectedReversed += line
                used += addLen
            }
            val full = header + logPrefix + selectedReversed.asReversed().joinToString("\n")
            return if (full.length <= DIAG_SUMMARY_MAX_CHARS) full else full.take(DIAG_SUMMARY_MAX_CHARS)
        }

        private fun compressImageToWebp(context: Context, uri: Uri): ByteArray? = runCatching {
            val resolver = context.contentResolver
            val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            resolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, bounds) }
            if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return@runCatching null

            var sample = 1
            while (bounds.outWidth / sample > 2880 || bounds.outHeight / sample > 2880) sample *= 2
            val decoded = resolver.openInputStream(uri)?.use {
                BitmapFactory.decodeStream(it, null, BitmapFactory.Options().apply { inSampleSize = sample })
            } ?: return@runCatching null

            try {
                val maxEdge = maxOf(decoded.width, decoded.height)
                val scaled = if (maxEdge > 1440) {
                    val ratio = 1440f / maxEdge
                    Bitmap.createScaledBitmap(
                        decoded,
                        (decoded.width * ratio).toInt().coerceAtLeast(1),
                        (decoded.height * ratio).toInt().coerceAtLeast(1),
                        true,
                    )
                } else decoded
                try {
                    val format = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                        Bitmap.CompressFormat.WEBP_LOSSY
                    } else {
                        @Suppress("DEPRECATION") Bitmap.CompressFormat.WEBP
                    }
                    for (quality in listOf(82, 74, 66, 56, 46, 36)) {
                        val out = ByteArrayOutputStream()
                        scaled.compress(format, quality, out)
                        if (out.size() in 1..(480 * 1024)) return@runCatching out.toByteArray()
                    }
                } finally {
                    if (scaled !== decoded) scaled.recycle()
                }
            } finally {
                decoded.recycle()
            }
            null
        }.getOrNull()
    }
}
