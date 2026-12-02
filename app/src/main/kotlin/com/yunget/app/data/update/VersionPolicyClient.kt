package com.yunget.app.data.update

import android.content.Context
import com.yunget.app.data.community.CommunityApi
import com.yunget.app.data.network.HttpClients
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import java.net.URI
import java.net.URLEncoder
import java.security.MessageDigest
import java.util.UUID
import java.util.concurrent.TimeUnit

/**
 * 服务端版本策略裁决等级。
 *
 * 客户端不内置任何版本黑名单或触发条件，只按服务端下发的裁决等级执行 UI 与交互约束。
 */
enum class VersionPolicyStatus {
    OK,
    OPTIONAL,
    WARN,
    RESTRICT,
    BLOCK,
    RETIRE;

    val wireName: String
        get() = name.lowercase()

    val isHardBlocked: Boolean
        get() = this == BLOCK || this == RETIRE

    companion object {
        fun fromWire(raw: String?): VersionPolicyStatus {
            val normalized = raw?.trim()?.lowercase().orEmpty()
            return entries.firstOrNull { it.wireName == normalized } ?: OK
        }
    }
}

/**
 * 服务端返回的最小化版本策略裁决。
 */
data class VersionPolicyVerdict(
    val status: VersionPolicyStatus = VersionPolicyStatus.OK,
    val title: String = "",
    val message: String = "",
    val targetVersion: String = "",
    val downloadUrl: String = "",
    val allowBackupExport: Boolean = true,
    val ttlSeconds: Long = VersionPolicyClient.DEFAULT_TTL_SECONDS,
) {
    fun displayTitle(): String = title.ifBlank { VersionPolicyClient.DEFAULT_TITLE }

    fun displayMessage(): String = message.ifBlank { VersionPolicyClient.defaultMessageFor(status) }

    fun effectiveDownloadUrl(): String = downloadUrl.ifBlank { VersionPolicyClient.DEFAULT_DOWNLOAD_URL }
}

/**
 * 服务端版本策略执行器客户端。
 *
 * 设计约束：
 * - 零客户端硬编码版本号或黑名单；
 * - 网络异常、超时、非 200 响应或 JSON 解析异常一律 Fail-Open 返回 [VersionPolicyStatus.OK]，绝不误锁离线用户；
 * - 不持久化任何锁死状态到磁盘，由冷启动与前台恢复（超过 `ttlSeconds`）动态刷新，确保全局放行后立即恢复。
 */
object VersionPolicyClient {

    const val PLATFORM_ANDROID = "android"
    const val DEFAULT_TTL_SECONDS = 1800L
    const val FAIL_OPEN_TTL_SECONDS = 300L
    const val MIN_TTL_SECONDS = 60L
    const val MAX_TTL_SECONDS = 86_400L
    const val DEFAULT_TITLE = "发现重要安全修复更新"
    const val DEFAULT_DOWNLOAD_URL = "https://yunget.yunl.us.ci/download/"

    private const val PREFS_NAME = "yunget_version_policy"
    private const val KEY_SEED_UUID = "install_seed_uuid"

    fun defaultMessageFor(status: VersionPolicyStatus): String = when (status) {
        VersionPolicyStatus.OK -> ""
        VersionPolicyStatus.OPTIONAL -> "发现新版本，建议更新以获得更好的使用体验。"
        VersionPolicyStatus.WARN -> "当前版本存在已知安全与稳定性风险，建议尽快升级至最新版本。"
        VersionPolicyStatus.RESTRICT -> "当前版本存在已知安全风险，部分在线功能已暂不可用，请尽快升级至最新版本。"
        VersionPolicyStatus.BLOCK, VersionPolicyStatus.RETIRE ->
            "当前版本存在安全风险已停止支持，请先备份导出本地数据，再升级至最新版本后继续使用。"
    }

    fun failOpenVerdict(): VersionPolicyVerdict = VersionPolicyVerdict(
        status = VersionPolicyStatus.OK,
        title = "",
        message = "",
        targetVersion = "",
        downloadUrl = "",
        allowBackupExport = true,
        ttlSeconds = FAIL_OPEN_TTL_SECONDS,
    )

    /**
     * 生成无 PII 的本地随机安装种子哈希（仅用于服务端灰度比例分桶）。
     */
    fun anonSeed(context: Context): String {
        val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        val raw = prefs.getString(KEY_SEED_UUID, null)?.takeIf { it.isNotBlank() } ?: run {
            val generated = UUID.randomUUID().toString()
            prefs.edit().putString(KEY_SEED_UUID, generated).apply()
            generated
        }
        return sha256Hex("yunget:policy-seed:$raw").take(24)
    }

    /**
     * 从服务端拉取当前版本策略裁决；任何异常或非 200 响应一律 Fail-Open 返回 OK。
     */
    suspend fun fetch(
        context: Context,
        clientOverride: OkHttpClient? = null,
        baseUrl: String = CommunityApi.BASE_URL,
    ): VersionPolicyVerdict = withContext(Dispatchers.IO) {
        val appCtx = context.applicationContext
        val versionName = UpdateChecker.currentVersion(appCtx)
        val seed = runCatching { anonSeed(appCtx) }.getOrDefault("")
        val client = clientOverride ?: HttpClients.apiClient().newBuilder()
            .connectTimeout(6, TimeUnit.SECONDS)
            .readTimeout(8, TimeUnit.SECONDS)
            .callTimeout(10, TimeUnit.SECONDS)
            .build()
        fetchFromEndpoint(
            baseUrl = baseUrl,
            versionName = versionName,
            seed = seed,
            client = client,
        )
    }

    internal fun fetchFromEndpoint(
        baseUrl: String,
        versionName: String,
        seed: String,
        client: OkHttpClient,
    ): VersionPolicyVerdict = runCatching {
        val cleanBase = baseUrl.trimEnd('/')
        val encodedPlatform = URLEncoder.encode(PLATFORM_ANDROID, "UTF-8")
        val encodedVersion = URLEncoder.encode(versionName, "UTF-8")
        val encodedSeed = URLEncoder.encode(seed, "UTF-8")
        val url = "$cleanBase/api/version-policy?platform=$encodedPlatform&version=$encodedVersion&seed=$encodedSeed"
        val request = Request.Builder()
            .url(url)
            .header("Accept", "application/json")
            .header("Cache-Control", "no-cache")
            .header("X-YunGet-Platform", PLATFORM_ANDROID)
            .header("X-YunGet-Version", versionName)
            .apply {
                if (seed.isNotBlank()) header("X-YunGet-Seed", seed)
            }
            .header("User-Agent", "YunGet/$versionName (Android)")
            .get()
            .build()
        client.newCall(request).execute().use { resp ->
            if (!resp.isSuccessful) return@runCatching failOpenVerdict()
            parseVerdict(resp.body?.string())
        }
    }.getOrElse { failOpenVerdict() }

    /**
     * 解析服务端 JSON 裁决；空串或非法 JSON 安全降级为 [VersionPolicyStatus.OK]。
     */
    internal fun parseVerdict(raw: String?): VersionPolicyVerdict {
        if (raw.isNullOrBlank()) return failOpenVerdict()
        return runCatching {
            val obj = JSONObject(raw)
            val status = VersionPolicyStatus.fromWire(obj.optNonNullString("status"))
            val defaultTtl = if (status.isHardBlocked) 300L else DEFAULT_TTL_SECONDS
            val rawTtl = if (obj.has("ttlSeconds") && !obj.isNull("ttlSeconds")) {
                obj.optLong("ttlSeconds", defaultTtl)
            } else {
                defaultTtl
            }
            val allowBackupExport = if (obj.has("allowBackupExport") && !obj.isNull("allowBackupExport")) {
                obj.optBoolean("allowBackupExport", true)
            } else {
                true
            }
            VersionPolicyVerdict(
                status = status,
                title = obj.optNonNullString("title"),
                message = obj.optNonNullString("message"),
                targetVersion = obj.optNonNullString("targetVersion"),
                downloadUrl = sanitizeHttpsUrl(obj.optNonNullString("downloadUrl")),
                allowBackupExport = allowBackupExport,
                ttlSeconds = rawTtl.coerceIn(MIN_TTL_SECONDS, MAX_TTL_SECONDS),
            )
        }.getOrElse { failOpenVerdict() }
    }

    private fun JSONObject.optNonNullString(key: String): String =
        if (!has(key) || isNull(key)) "" else optString(key, "").trim()

    private fun sanitizeHttpsUrl(raw: String): String {
        if (raw.isBlank()) return ""
        return runCatching {
            val uri = URI(raw.trim())
            if (uri.scheme.equals("https", ignoreCase = true) && !uri.host.isNullOrBlank()) {
                raw.trim()
            } else {
                ""
            }
        }.getOrDefault("")
    }

    private fun sha256Hex(input: String): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(input.toByteArray(Charsets.UTF_8))
        return digest.joinToString("") { "%02x".format(it) }
    }
}
