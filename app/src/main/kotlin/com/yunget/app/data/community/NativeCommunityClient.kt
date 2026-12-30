package com.yunget.app.data.community

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.StatFs
import android.webkit.CookieManager
import com.yunget.app.data.db.AppDatabase
import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.download.DownloadEngineRegistry
import com.yunget.app.data.network.HttpClients
import com.yunget.app.data.prefs.SettingsRepository
import com.yunget.app.data.security.AndroidKeystoreCredentialCipher
import com.yunget.app.data.update.VersionPolicyClient
import com.yunget.app.data.update.VersionPolicyVerdict
import com.yunget.app.util.DiagLog
import com.yunget.app.util.FlightRecorder
import com.yunget.app.util.LogRedactor
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.net.URLEncoder
import java.util.Locale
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
    val pool: String = "engine_network",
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
    val resolveEffectiveFailures: Int = resolveFailures,
    val resolveRiskFailures: Int = 0,
    val downloadSuccesses: Int,
    val downloadFailures: Int,
    val downloadEffectiveFailures: Int = downloadFailures,
    val downloadRiskFailures: Int = 0,
    val downloadEffectiveCompletionShare: Double? = null,
    val downloadRawCompletionShare: Double? = null,
    val resolveEffectiveCompletionShare: Double? = null,
    val versions: List<AdminAnalyticsVersionRow>,
    val platforms: List<AdminAnalyticsPlatformRow>,
    val daily: List<AdminAnalyticsDayRow>,
    val errors: List<AdminAnalyticsErrorRow>,
    val stabilityErrors: List<AdminAnalyticsErrorRow> = emptyList(),
    val engineNetworkErrors: List<AdminAnalyticsErrorRow> = emptyList(),
    val driveRiskErrors: List<AdminAnalyticsErrorRow> = emptyList(),
)

class AdminAuthRequiredException(message: String = "请先完成开发者 Cloudflare Access 登录验证") : IllegalStateException(message)

data class CommunitySession(
    val uid: String?,
    val nickname: String?,
    val recoveryReady: Boolean,
    val recoveryCode: String? = null,
    val faqQuizPassed: Boolean = false,
)

data class FaqQuizQuestion(
    val id: String,
    val topic: String,
    val timely: Boolean,
    val prompt: String,
    val options: List<String>,
)

data class FaqQuizExam(
    val examToken: String,
    val total: Int,
    val passScore: Int,
    val bankSize: Int,
    val questions: List<FaqQuizQuestion>,
)

data class FaqQuizWrongItem(
    val id: String,
    val prompt: String,
    val yourOption: String,
    val correctOption: String,
    val explanation: String,
)

data class FaqQuizResult(
    val passed: Boolean,
    val score: Int,
    val total: Int,
    val passScore: Int,
    val savedToAccount: Boolean,
    val wrongItems: List<FaqQuizWrongItem>,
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

data class AdminVersionPolicyItem(
    val id: String = "",
    val enabled: Boolean = true,
    val platform: String = "all",
    val minVersion: String = "",
    val maxVersion: String = "",
    val level: String = "optional",
    val effectiveAt: Long = 0L,
    val rolloutPercent: Int = 100,
    val withdrawAssets: Boolean = false,
    val targetVersion: String = "",
    val title: String = "",
    val message: String = "",
    val downloadUrl: String = "",
    val internalNote: String = "",
    val priority: Int = 100,
    val updatedAt: Long = 0L,
)

data class AdminVersionPolicyListResult(
    val globalKillSwitch: Boolean,
    val items: List<AdminVersionPolicyItem>,
)

data class AdminVersionPolicySimulateResult(
    val matchedRuleId: String?,
    val verdict: VersionPolicyVerdict,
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
        }.getOrDefault("2.8.1").ifBlank { "2.8.1" }
    }

    private val policySeed: String by lazy {
        runCatching { VersionPolicyClient.anonSeed(appContext) }.getOrDefault("")
    }

    private fun Request.Builder.withClientVersionHeaders(): Request.Builder = apply {
        header("X-YunGet-Platform", VersionPolicyClient.PLATFORM_ANDROID)
        header("X-YunGet-Version", appVersion)
        if (policySeed.isNotBlank()) {
            header("X-YunGet-Seed", policySeed)
        }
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
            faqQuizPassed = json.optBoolean("faqQuizPassed", false),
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
            faqQuizPassed = json.optBoolean("faqQuizPassed", false),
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
            faqQuizPassed = json.optBoolean("faqQuizPassed", false),
        )
    }

    suspend fun startFaqQuiz(): FaqQuizExam = withContext(Dispatchers.IO) {
        val json = requestJson("GET", "/api/faq-quiz/start")
        val arr = json.optJSONArray("questions") ?: JSONArray()
        val questions = buildList {
            for (i in 0 until arr.length()) {
                val item = arr.optJSONObject(i) ?: continue
                val optsArr = item.optJSONArray("options") ?: JSONArray()
                val opts = buildList {
                    for (j in 0 until optsArr.length()) add(optsArr.optString(j))
                }
                add(
                    FaqQuizQuestion(
                        id = item.optString("id"),
                        topic = item.optString("topic"),
                        timely = item.optBoolean("timely", false),
                        prompt = item.optString("prompt"),
                        options = opts,
                    ),
                )
            }
        }
        FaqQuizExam(
            examToken = json.optString("examToken"),
            total = json.optInt("total", questions.size),
            passScore = json.optInt("passScore", 15),
            bankSize = json.optInt("bankSize", 180),
            questions = questions,
        )
    }

    suspend fun submitFaqQuiz(examToken: String, answers: Map<String, Int>): FaqQuizResult = withContext(Dispatchers.IO) {
        val ansObj = JSONObject()
        answers.forEach { (k, v) -> ansObj.put(k, v) }
        val payload = JSONObject()
            .put("examToken", examToken)
            .put("answers", ansObj)
        val json = requestJson("POST", "/api/faq-quiz/submit", payload)
        val wrongArr = json.optJSONArray("wrongItems") ?: JSONArray()
        val wrongs = buildList {
            for (i in 0 until wrongArr.length()) {
                val w = wrongArr.optJSONObject(i) ?: continue
                add(
                    FaqQuizWrongItem(
                        id = w.optString("id"),
                        prompt = w.optString("prompt"),
                        yourOption = w.optString("yourOption"),
                        correctOption = w.optString("correctOption"),
                        explanation = w.optString("explanation"),
                    ),
                )
            }
        }
        FaqQuizResult(
            passed = json.optBoolean("passed", false),
            score = json.optInt("score", 0),
            total = json.optInt("total", 18),
            passScore = json.optInt("passScore", 15),
            savedToAccount = json.optBoolean("savedToAccount", false),
            wrongItems = wrongs,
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
            .withClientVersionHeaders()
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
                    .withClientVersionHeaders()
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
                        .withClientVersionHeaders()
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
            .withClientVersionHeaders()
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

    fun adminWebCookieHeader(): String? {
        val nowSec = System.currentTimeMillis() / 1000L
        val rawWeb = runCatching {
            CookieManager.getInstance().getCookie(CommunityApi.BASE_URL).orEmpty()
        }.getOrDefault("")
        val webCf = extractCookieValue(rawWeb, CF_AUTH_COOKIE_NAME)
        if (!webCf.isNullOrBlank()) {
            val exp = parseJwtExpiryEpochSec(webCf)
            if (exp != null && exp <= nowSec) {
                clearStoredAdminCookie()
                return null
            }
            persistAdminCookie(webCf, exp)
            return rawWeb
        }
        val restored = restoreStoredAdminCookie(nowSec) ?: return null
        return if (rawWeb.isBlank()) "$CF_AUTH_COOKIE_NAME=$restored" else "$rawWeb; $CF_AUTH_COOKIE_NAME=$restored"
    }

    fun captureAdminCookieFromWebView() {
        val nowSec = System.currentTimeMillis() / 1000L
        val rawWeb = runCatching {
            CookieManager.getInstance().getCookie(CommunityApi.BASE_URL).orEmpty()
        }.getOrDefault("")
        val webCf = extractCookieValue(rawWeb, CF_AUTH_COOKIE_NAME) ?: return
        val exp = parseJwtExpiryEpochSec(webCf)
        if (exp != null && exp <= nowSec) {
            clearStoredAdminCookie()
            return
        }
        persistAdminCookie(webCf, exp)
    }

    private fun persistAdminCookie(jwt: String, expSec: Long?) {
        runCatching {
            val prevPlain = prefs.getString(KEY_ADMIN_CF_EXP, "0")?.toLongOrNull() ?: 0L
            val existingEnc = prefs.getString(KEY_ADMIN_CF_AUTH_ENC, null)
            if (!existingEnc.isNullOrBlank() && expSec != null && expSec == prevPlain) {
                return
            }
            val enc = AndroidKeystoreCredentialCipher.shared.encrypt(jwt, ADMIN_CF_CIPHER_PURPOSE)
            prefs.edit()
                .putString(KEY_ADMIN_CF_AUTH_ENC, enc)
                .putString(KEY_ADMIN_CF_EXP, (expSec ?: 0L).toString())
                .apply()
        }
    }

    private fun restoreStoredAdminCookie(nowSec: Long): String? {
        val enc = prefs.getString(KEY_ADMIN_CF_AUTH_ENC, null)?.takeIf { it.isNotBlank() } ?: return null
        val jwt = runCatching {
            AndroidKeystoreCredentialCipher.shared.decrypt(enc, ADMIN_CF_CIPHER_PURPOSE)
        }.getOrNull()?.takeIf { it.isNotBlank() } ?: run {
            clearStoredAdminCookie()
            return null
        }
        val exp = parseJwtExpiryEpochSec(jwt)
        if (exp != null && exp <= nowSec) {
            clearStoredAdminCookie()
            return null
        }
        val maxAge = if (exp != null) (exp - nowSec).coerceIn(60L, 30L * 86400L) else 30L * 86400L
        runCatching {
            val cm = CookieManager.getInstance()
            cm.setCookie(CommunityApi.BASE_URL, "$CF_AUTH_COOKIE_NAME=$jwt; Path=/; Max-Age=$maxAge; HttpOnly; Secure; SameSite=Lax")
            cm.flush()
        }
        return jwt
    }

    fun clearStoredAdminCookie() {
        prefs.edit().remove(KEY_ADMIN_CF_AUTH_ENC).remove(KEY_ADMIN_CF_EXP).apply()
    }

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
            .withClientVersionHeaders()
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
            val poolsObj = json.optJSONObject("error_pools")
            fun parseErrorList(arr: JSONArray?, defaultPool: String): List<AdminAnalyticsErrorRow> = buildList {
                if (arr == null) return@buildList
                for (i in 0 until arr.length()) {
                    val r = arr.optJSONObject(i) ?: continue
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
                            pool = r.optString("pool", defaultPool).ifBlank { defaultPool },
                        ),
                    )
                }
            }
            fun optNullableDouble(obj: JSONObject, key: String): Double? =
                if (!obj.has(key) || obj.isNull(key)) null else obj.optDouble(key).takeIf { !it.isNaN() }

            val dlRawFail = sum.optInt("download_failures")
            val resRawFail = sum.optInt("resolve_failures")
            val allErrors = parseErrorList(errArr, "engine_network")
            val stabilityErrors = parseErrorList(poolsObj?.optJSONArray("stability"), "stability")
                .ifEmpty { allErrors.filter { it.pool == "stability" || it.event == "app_crash" || it.event == "ui_freeze" } }
            val engineNetworkErrors = parseErrorList(poolsObj?.optJSONArray("engine_network"), "engine_network")
                .ifEmpty { allErrors.filter { it.pool == "engine_network" && it.event != "app_crash" && it.event != "ui_freeze" } }
            val driveRiskErrors = parseErrorList(poolsObj?.optJSONArray("drive_risk"), "drive_risk")

            AdminAnalyticsReport(
                days = json.optInt("days", days),
                versionFilter = json.optString("version").takeIf { it.isNotBlank() && it != "null" },
                provider = json.optString("provider", "d1-daily-rollup"),
                installs = sum.optInt("installs"),
                events = sum.optInt("events"),
                appOpens = sum.optInt("app_opens"),
                resolveSuccesses = sum.optInt("resolve_successes"),
                resolveFailures = resRawFail,
                resolveEffectiveFailures = if (sum.has("resolve_effective_failures")) sum.optInt("resolve_effective_failures") else resRawFail,
                resolveRiskFailures = sum.optInt("resolve_risk_failures"),
                downloadSuccesses = sum.optInt("download_successes"),
                downloadFailures = dlRawFail,
                downloadEffectiveFailures = if (sum.has("download_effective_failures")) sum.optInt("download_effective_failures") else dlRawFail,
                downloadRiskFailures = sum.optInt("download_risk_failures"),
                downloadEffectiveCompletionShare = optNullableDouble(sum, "download_effective_completion_share")
                    ?: optNullableDouble(sum, "download_completion_share"),
                downloadRawCompletionShare = optNullableDouble(sum, "download_raw_completion_share"),
                resolveEffectiveCompletionShare = optNullableDouble(sum, "resolve_effective_completion_share"),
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
                errors = allErrors,
                stabilityErrors = stabilityErrors,
                engineNetworkErrors = engineNetworkErrors,
                driveRiskErrors = driveRiskErrors,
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

    suspend fun adminFetchVersionPolicies(): AdminVersionPolicyListResult = withContext(Dispatchers.IO) {
        val json = requestAdminJson("GET", "/admin/api/version-policies")
        val arr = json.optJSONArray("items") ?: JSONArray()
        val items = buildList {
            for (i in 0 until arr.length()) {
                arr.optJSONObject(i)?.let { add(parseAdminVersionPolicy(it)) }
            }
        }
        AdminVersionPolicyListResult(
            globalKillSwitch = json.optBoolean("globalKillSwitch", false),
            items = items,
        )
    }

    suspend fun adminSaveVersionPolicy(policy: AdminVersionPolicyItem): String = withContext(Dispatchers.IO) {
        val payload = JSONObject()
            .put("enabled", policy.enabled)
            .put("platform", policy.platform.trim().lowercase().ifBlank { "all" })
            .put("min_version", policy.minVersion.trim())
            .put("max_version", policy.maxVersion.trim())
            .put("level", policy.level.trim().lowercase().ifBlank { "optional" })
            .put("effective_at", policy.effectiveAt.coerceAtLeast(0L))
            .put("rollout_percent", policy.rolloutPercent.coerceIn(0, 100))
            .put("withdraw_assets", policy.withdrawAssets)
            .put("target_version", policy.targetVersion.trim())
            .put("title", policy.title.trim())
            .put("message", policy.message.trim())
            .put("download_url", policy.downloadUrl.trim())
            .put("internal_note", policy.internalNote.trim())
            .put("priority", policy.priority)
        if (policy.id.isNotBlank()) {
            payload.put("id", policy.id.trim())
        }
        val res = requestAdminJson("POST", "/admin/api/version-policies", payload)
        res.optString("id", policy.id)
    }

    suspend fun adminDeleteVersionPolicy(id: String) = withContext(Dispatchers.IO) {
        val encoded = URLEncoder.encode(id.trim(), "UTF-8")
        requestAdminJson("DELETE", "/admin/api/version-policies/$encoded")
    }

    suspend fun adminSetPolicyKillSwitch(enabled: Boolean): Boolean = withContext(Dispatchers.IO) {
        val res = requestAdminJson(
            "PATCH",
            "/admin/api/version-policies/kill-switch",
            JSONObject().put("enabled", enabled),
        )
        res.optBoolean("globalKillSwitch", enabled)
    }

    suspend fun adminSimulateVersionPolicy(
        platform: String,
        version: String,
        seed: String = "",
    ): AdminVersionPolicySimulateResult = withContext(Dispatchers.IO) {
        val payload = JSONObject()
            .put("platform", platform.trim().lowercase().ifBlank { "all" })
            .put("version", version.trim())
            .put("seed", seed.trim())
        val res = requestAdminJson("POST", "/admin/api/version-policies/simulate", payload)
        val matchedRuleId = res.optString("matchedRuleId", "")
            .takeIf { it.isNotBlank() && it != "null" && !res.isNull("matchedRuleId") }
        val verdictObj = res.optJSONObject("verdict")
        AdminVersionPolicySimulateResult(
            matchedRuleId = matchedRuleId,
            verdict = VersionPolicyClient.parseVerdict(verdictObj?.toString()),
        )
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
            .withClientVersionHeaders()
        if (idempotent) builder.header("Idempotency-Key", "yg-adm-" + UUID.randomUUID().toString())
        if (method == "GET") builder.get()
        else if (method == "DELETE" && body == null) builder.delete()
        else builder.method(method, (body ?: JSONObject()).toString().toRequestBody(JSON_TYPE))
        noRedirectClient.newCall(builder.build()).execute().use { resp ->
            if (resp.code in 300..399 || resp.code == 401 || resp.code == 403) {
                clearStoredAdminCookie()
                throw AdminAuthRequiredException("开发者登录已过期，请重新完成 Cloudflare Access 验证")
            }
            val raw = resp.body?.string().orEmpty()
            val trimmed = raw.trimStart()
            if (trimmed.startsWith("<")) {
                clearStoredAdminCookie()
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
            .withClientVersionHeaders()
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

    private fun parseAdminVersionPolicy(obj: JSONObject) = AdminVersionPolicyItem(
        id = obj.optString("id"),
        enabled = obj.optBoolean("enabled") || obj.optInt("enabled", 0) != 0,
        platform = obj.optString("platform", "all").ifBlank { "all" },
        minVersion = obj.optString("min_version"),
        maxVersion = obj.optString("max_version"),
        level = obj.optString("level", "optional").ifBlank { "optional" },
        effectiveAt = obj.optLong("effective_at", 0L),
        rolloutPercent = obj.optInt("rollout_percent", 100),
        withdrawAssets = obj.optBoolean("withdraw_assets") || obj.optInt("withdraw_assets", 0) != 0,
        targetVersion = obj.optString("target_version"),
        title = obj.optString("title"),
        message = obj.optString("message"),
        downloadUrl = obj.optString("download_url"),
        internalNote = obj.optString("internal_note"),
        priority = obj.optInt("priority", 100),
        updatedAt = obj.optLong("updated_at", 0L),
    )

    companion object {
        private const val PREFS_NAME = "community_native_session"
        private const val KEY_TOKEN = "session_token"
        private const val KEY_WEB_SYNCED = "web_session_synced"
        private const val KEY_RECOVERY_CODE = "recovery_code"
        private const val KEY_ADMIN_CF_AUTH_ENC = "admin_cf_auth_enc"
        private const val KEY_ADMIN_CF_EXP = "admin_cf_auth_exp"
        private const val ADMIN_CF_CIPHER_PURPOSE = "community_admin_cf_auth"
        private const val CF_AUTH_COOKIE_NAME = "CF_Authorization"
        private const val COOKIE_NAME = "__Host-yunget-community"

        internal fun extractCookieValue(cookieHeader: String, name: String): String? {
            if (cookieHeader.isBlank() || name.isBlank()) return null
            val prefix = "$name="
            return cookieHeader.split(';')
                .map { it.trim() }
                .firstOrNull { it.startsWith(prefix) }
                ?.substringAfter(prefix)
                ?.trim()
                ?.takeIf { it.isNotEmpty() }
        }

        internal fun parseJwtExpiryEpochSec(jwt: String): Long? = runCatching {
            val parts = jwt.split('.')
            if (parts.size != 3) return null
            val b64 = parts[1].replace('-', '+').replace('_', '/')
            val padded = b64 + "=".repeat((4 - b64.length % 4) % 4)
            val decoded = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                java.util.Base64.getDecoder().decode(padded)
            } else {
                android.util.Base64.decode(padded, android.util.Base64.DEFAULT)
            }
            val obj = JSONObject(String(decoded, Charsets.UTF_8))
            if (obj.has("exp") && !obj.isNull("exp")) obj.getLong("exp") else null
        }.getOrNull()
        private val TOKEN_REGEX = Regex("^[a-f0-9]{64}$")
        private val JSON_TYPE = "application/json; charset=utf-8".toMediaType()
        private val WEBP_TYPE = "image/webp".toMediaType()
        const val DIAG_SUMMARY_MARKER = "--- 设备与诊断摘要（已脱敏）---"
        private const val DIAG_SUMMARY_MAX_CHARS = 1800
        private val DIAG_CONTROL_CHARS = Regex("[\\u0000-\\u0008\\u000B\\u000C\\u000E-\\u001F]")
        private val DIAG_LINE_TS_REGEX = Regex("""^(\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}(?:\.\d{3})?)\s+(.*)$""")

        private data class ParsedDiagEntry(
            val sortKey: String,
            val order: Int,
            val fullTs: String,
            val shortTs: String,
            val body: String,
        )

        private fun sanitizeDiagLine(raw: String): String {
            val stripped = DIAG_CONTROL_CHARS.replace(raw, " ")
            return DiagLog.redact(LogRedactor.line(stripped)).trimEnd()
        }

        private fun formatFreeSpaceGb(dir: File?): String = runCatching {
            val target = dir?.takeIf { it.exists() } ?: return@runCatching "未知"
            val bytes = StatFs(target.absolutePath).availableBytes
            String.format(Locale.US, "%.2f GB", bytes / (1024.0 * 1024.0 * 1024.0))
        }.getOrDefault("未知")

        private fun formatBytesCompact(bytes: Long): String {
            if (bytes <= 0L) return "0B"
            val units = arrayOf("B", "KB", "MB", "GB", "TB")
            var v = bytes.toDouble()
            var idx = 0
            while (v >= 1024.0 && idx < units.lastIndex) {
                v /= 1024.0
                idx++
            }
            return if (idx == 0) "${bytes}B" else String.format(Locale.US, "%.1f%s", v, units[idx])
        }

        private fun buildTaskSnapshotLines(appCtx: Context): List<String> {
            val tasks = runCatching {
                runBlocking(Dispatchers.IO) {
                    withTimeout(1500L) {
                        AppDatabase.get(appCtx).downloadTaskDao().getAllSafe()
                    }
                }
            }.getOrDefault(emptyList())
            val activeOrFailed = tasks.asSequence()
                .filter { it.status != DownloadTaskEntity.STATUS_COMPLETED }
                .take(4)
                .toList()
            if (activeOrFailed.isEmpty()) return emptyList()
            return activeOrFailed.map { task ->
                val hostSource = LogRedactor.url(task.url)
                val sourceTag = if (task.platform.isNotBlank()) "${task.platform}/$hostSource" else hostSource
                val err = sanitizeDiagLine(task.errorMsg).take(80)
                val line = buildString {
                    append("#${task.id}")
                    append(" src=$sourceTag")
                    append(" st=${DownloadTaskEntity.statusText(task.status)}")
                    append(" stage=${task.pipelineStage}")
                    append(" prog=${formatBytesCompact(task.downloadedSize)}/${formatBytesCompact(task.totalSize)}")
                    append(" spd=${formatBytesCompact(task.avgSpeed)}/s")
                    if (err.isNotBlank()) append(" err=$err")
                }
                sanitizeDiagLine(line)
            }
        }

        private fun collectAndFoldDiagLogs(appCtx: Context): List<String> {
            val sources = listOfNotNull(
                DiagLog.readErrors(appCtx)?.let { "errors" to it },
                DiagLog.read(appCtx, DiagLog.Category.DOWNLOAD)?.let { "download" to it },
                DiagLog.read(appCtx, DiagLog.Category.STORAGE)?.let { "storage" to it },
                DiagLog.read(appCtx, DiagLog.Category.RESOLVE)?.let { "resolve" to it },
            )
            if (sources.isEmpty()) return emptyList()

            val entries = mutableListOf<ParsedDiagEntry>()
            val seenExact = HashSet<String>()
            var seq = 0
            for ((_, content) in sources) {
                var lastTs = ""
                val tail = content.lineSequence()
                    .map { sanitizeDiagLine(it) }
                    .filter { it.isNotBlank() }
                    .toList()
                    .takeLast(120)
                for (line in tail) {
                    val m = DIAG_LINE_TS_REGEX.matchEntire(line)
                    val fullTs = m?.groupValues?.get(1).orEmpty()
                    val body = (m?.groupValues?.get(2) ?: line).trim()
                    if (body.isBlank()) continue
                    if (fullTs.isNotBlank()) lastTs = fullTs
                    val shortTs = fullTs.substringBefore('.')
                    val dedupKey = "$shortTs|$body"
                    if (!seenExact.add(dedupKey)) continue
                    entries += ParsedDiagEntry(
                        sortKey = fullTs.ifBlank { lastTs },
                        order = seq++,
                        fullTs = fullTs,
                        shortTs = shortTs,
                        body = body,
                    )
                }
            }
            if (entries.isEmpty()) return emptyList()

            val sorted = entries.sortedWith(compareBy<ParsedDiagEntry>({ it.sortKey }, { it.order }))
            val folded = mutableListOf<String>()
            var i = 0
            while (i < sorted.size) {
                val first = sorted[i]
                var j = i + 1
                while (j < sorted.size && sorted[j].body == first.body) {
                    j++
                }
                val count = j - i
                val last = sorted[j - 1]
                val formatted = if (count <= 1) {
                    if (first.fullTs.isNotBlank()) "${first.fullTs} ${first.body}" else first.body
                } else {
                    val startLabel = first.shortTs.ifBlank { "?" }
                    val endLabel = last.shortTs.ifBlank { startLabel }
                    val range = if (startLabel == endLabel) startLabel else "$startLabel~$endLabel"
                    "[×$count $range] ${first.body}"
                }
                folded += sanitizeDiagLine(formatted)
                i = j
            }
            return folded
        }

        /**
         * 采集设备环境、磁盘可用空间、活跃/失败任务脱敏快照及多源折叠诊断日志，
         * 经双重脱敏（[LogRedactor.line] + [DiagLog.redact]）并剥离控制字符，严格控制总长 <= 1800 字符。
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
            val cacheFree = formatFreeSpaceGb(runCatching { appCtx.cacheDir }.getOrNull())
            val extFree = formatFreeSpaceGb(runCatching { Environment.getExternalStorageDirectory() }.getOrNull())
            val taskLines = buildTaskSnapshotLines(appCtx)

            val header = buildString {
                appendLine(DIAG_SUMMARY_MARKER)
                appendLine("应用版本：$versionName ($versionCode)")
                appendLine("系统版本：Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})")
                appendLine("设备机型：${sanitizeDiagLine(deviceModel)}")
                appendLine("主架构：${sanitizeDiagLine(primaryAbi)}")
                appendLine("下载引擎：${sanitizeDiagLine(engineLabel)}")
                append("存储剩余：缓存 $cacheFree · 外部存储 $extFree")
                if (taskLines.isNotEmpty()) {
                    appendLine()
                    append("未完成/失败任务（最多4条，已脱敏）：")
                    taskLines.forEach {
                        appendLine()
                        append(it)
                    }
                }
            }

            val foldedLogs = collectAndFoldDiagLogs(appCtx)
            val blackboxAlerts = FlightRecorder.formatRecentAlerts(limit = 5, maxChars = 320)
            val logcatLines = FlightRecorder.captureOwnProcessLogcat(maxLines = 30)

            val extraSections = buildString {
                if (blackboxAlerts.isNotBlank()) {
                    append("\n黑匣子巡检告警：\n")
                    append(blackboxAlerts)
                }
                if (logcatLines.isNotEmpty()) {
                    val logcatPrefix = "\n本进程异常日志（已脱敏）：\n"
                    val logcatBudget = 320
                    val picked = mutableListOf<String>()
                    var used = 0
                    for (idx in logcatLines.lastIndex downTo 0) {
                        val line = sanitizeDiagLine(logcatLines[idx])
                        if (line.isBlank()) continue
                        val add = line.length + if (picked.isEmpty()) 0 else 1
                        if (used + add > logcatBudget) {
                            if (picked.isEmpty()) picked += line.takeLast(logcatBudget)
                            break
                        }
                        picked += line
                        used += add
                    }
                    if (picked.isNotEmpty()) {
                        append(logcatPrefix)
                        append(picked.asReversed().joinToString("\n"))
                    }
                }
            }

            if (foldedLogs.isEmpty() && extraSections.isEmpty()) {
                return sanitizeDiagLine("$header\n最近诊断日志：暂无记录").take(DIAG_SUMMARY_MAX_CHARS)
            }

            val logPrefix = if (foldedLogs.isNotEmpty()) "\n最近诊断日志（已去重折叠并脱敏）：\n" else ""
            val budget = (DIAG_SUMMARY_MAX_CHARS - header.length - extraSections.length - logPrefix.length)
                .coerceAtLeast(if (foldedLogs.isNotEmpty()) 120 else 0)
            val selectedReversed = mutableListOf<String>()
            var used = 0
            if (foldedLogs.isNotEmpty() && budget > 0) {
                for (idx in foldedLogs.lastIndex downTo 0) {
                    val line = foldedLogs[idx]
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
            }
            val diagSection = if (selectedReversed.isNotEmpty()) {
                logPrefix + selectedReversed.asReversed().joinToString("\n")
            } else ""
            val full = header + diagSection + extraSections
            return DiagLog.redact(LogRedactor.line(full)).take(DIAG_SUMMARY_MAX_CHARS)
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
