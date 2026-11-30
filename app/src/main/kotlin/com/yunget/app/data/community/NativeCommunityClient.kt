package com.yunget.app.data.community

import android.content.Context
import android.webkit.CookieManager
import com.yunget.app.data.network.HttpClients
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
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
)

data class CommunitySession(
    val uid: String?,
    val nickname: String?,
    val recoveryReady: Boolean,
    val recoveryCode: String? = null,
)

data class CommunityNotificationItem(
    val id: Long,
    val kind: String,
    val postId: String?,
    val feedbackId: String?,
    val preview: String,
    val createdAt: Long,
    val read: Boolean,
)

/**
 * 原生社区 REST 客户端：直接对接 Cloudflare Worker JSON API（免 WebView），
 * 自动兼容并导入旧 WebView Cookie 会话，支持 Bearer Token 持久化。
 */
class NativeCommunityClient(
    context: Context,
    private val clientProvider: () -> OkHttpClient = { HttpClients.apiClient() },
) {
    private val appContext = context.applicationContext
    private val prefs = appContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
    private val appVersion: String by lazy {
        runCatching {
            appContext.packageManager.getPackageInfo(appContext.packageName, 0).versionName.orEmpty()
        }.getOrDefault("2.7.52").ifBlank { "2.7.52" }
    }

    fun currentToken(): String? {
        prefs.getString(KEY_TOKEN, null)?.takeIf { TOKEN_REGEX.matches(it) }?.let { return it }
        val webCookie = runCatching {
            CookieManager.getInstance().getCookie(CommunityApi.BASE_URL).orEmpty()
        }.getOrDefault("")
        val imported = webCookie.split(';')
            .map { it.trim() }
            .firstOrNull { it.startsWith("$COOKIE_NAME=") }
            ?.substringAfter('=')
            ?.trim()
            ?.takeIf { TOKEN_REGEX.matches(it) }
        if (imported != null) {
            saveToken(imported)
        }
        return imported
    }

    fun saveToken(token: String?) {
        val editor = prefs.edit()
        if (token.isNullOrBlank()) editor.remove(KEY_TOKEN) else editor.putString(KEY_TOKEN, token)
        editor.apply()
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

    suspend fun createPost(body: String, category: String = "discussion", product: String = "yunget"): String =
        withContext(Dispatchers.IO) {
            val json = requestJson(
                "POST",
                "/api/posts",
                JSONObject()
                    .put("body", body.trim())
                    .put("category", category)
                    .put("product", product),
                idempotent = true,
            )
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

    suspend fun createComment(postId: String, body: String, parentId: String? = null): String =
        withContext(Dispatchers.IO) {
            val payload = JSONObject().put("body", body.trim()).apply {
                if (!parentId.isNullOrBlank()) put("parentId", parentId)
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

    suspend fun fetchNotifications(): List<CommunityNotificationItem> = withContext(Dispatchers.IO) {
        val json = requestJson("GET", "/api/notifications?limit=40")
        val arr = json.optJSONArray("items") ?: JSONArray()
        buildList {
            for (i in 0 until arr.length()) {
                val n = arr.optJSONObject(i) ?: continue
                add(
                    CommunityNotificationItem(
                        id = n.optLong("id"),
                        kind = n.optString("kind"),
                        postId = n.optString("postId").takeIf { it.isNotBlank() && it != "null" },
                        feedbackId = n.optString("feedbackId").takeIf { it.isNotBlank() && it != "null" },
                        preview = n.optString("preview"),
                        createdAt = n.optLong("createdAt"),
                        read = n.optBoolean("read"),
                    ),
                )
            }
        }
    }

    suspend fun markAllNotificationsRead() = withContext(Dispatchers.IO) {
        runCatching { requestJson("POST", "/api/notifications/read", JSONObject().put("all", true)) }
    }

    suspend fun downloadMediaBytes(relativeOrFullUrl: String): ByteArray? = withContext(Dispatchers.IO) {
        val full = if (relativeOrFullUrl.startsWith("http")) relativeOrFullUrl else CommunityApi.url(relativeOrFullUrl)
        val req = Request.Builder()
            .url(full)
            .header("User-Agent", "YunGet/$appVersion (Android)")
            .apply { currentToken()?.let { header("Authorization", "Bearer $it") } }
            .get()
            .build()
        runCatching {
            clientProvider().newCall(req).execute().use { resp ->
                if (resp.isSuccessful) resp.body?.bytes() else null
            }
        }.getOrNull()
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
        } else {
            val reqBody = (body ?: JSONObject()).toString().toRequestBody(JSON_TYPE)
            builder.method(method, reqBody)
        }
        clientProvider().newCall(builder.build()).execute().use { resp ->
            // 若服务端下发了新会话 Cookie，顺手持久化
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
    )

    companion object {
        private const val PREFS_NAME = "community_native_session"
        private const val KEY_TOKEN = "session_token"
        private const val KEY_RECOVERY_CODE = "recovery_code"
        private const val COOKIE_NAME = "__Host-yunget-community"
        private val TOKEN_REGEX = Regex("^[a-f0-9]{64}$")
        private val JSON_TYPE = "application/json; charset=utf-8".toMediaType()
    }
}
