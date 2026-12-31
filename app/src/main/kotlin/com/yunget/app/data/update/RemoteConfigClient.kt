package com.yunget.app.data.update

import android.content.Context
import com.yunget.app.data.community.CommunityApi
import com.yunget.app.data.network.HttpClients
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import java.net.InetAddress
import java.net.URI
import java.net.URLEncoder
import java.util.concurrent.TimeUnit

data class RemoteFestiveSkin(
    val mode: String = "auto",
    val startYmd: Int = 0,
    val endYmd: Int = 0,
    val badgeText: String = "",
)

data class RemoteBanner(
    val id: String = "",
    val tone: String = "info",
    val title: String = "",
    val message: String = "",
    val actionLabel: String = "",
    val actionUrl: String = "",
    val dismissible: Boolean = true,
)

data class RemoteHotfix(
    val id: String = "",
    val title: String = "",
    val notes: String = "",
    val silentCheck: Boolean = true,
    val platform: String = "android",
    val baseVersion: String = "",
    val targetVersion: String = "",
    val deltaUrl: String = "",
    val deltaSha256: String = "",
    val deltaSize: Long = 0L,
    val targetSha256: String = "",
    val targetSize: Long = 0L,
    val fullUrl: String = "",
)

data class RemoteMirrors(
    val githubPrefixes: List<String> = emptyList(),
    val pluginIndexMirror: String = "",
)

data class RemoteConfigPayload(
    val revision: Int = 0,
    val updatedAt: Long = 0L,
    val killSwitch: Boolean = false,
    val ttlSeconds: Long = 1800L,
    val festiveSkin: RemoteFestiveSkin = RemoteFestiveSkin(),
    val banner: RemoteBanner? = null,
    val activeHotfix: RemoteHotfix? = null,
    val mirrors: RemoteMirrors = RemoteMirrors(),
)

/**
 * 云端精简配置与 OTA 热补丁客户端（Fail-Open，仅内存态，严格校验公网 HTTPS）。
 */
object RemoteConfigClient {
    private const val MAX_PAYLOAD_BYTES = 256 * 1024
    private val HEX64_RE = Regex("^[a-f0-9]{64}$")
    private val VALID_MODES = setOf("auto", "force_off", "force_newyear_day", "force_newyear")

    fun defaultPayload(): RemoteConfigPayload = RemoteConfigPayload()

    suspend fun fetch(
        context: Context,
        clientOverride: OkHttpClient? = null,
        baseUrl: String = CommunityApi.BASE_URL,
    ): RemoteConfigPayload = withContext(Dispatchers.IO) {
        val appCtx = context.applicationContext
        val versionName = UpdateChecker.currentVersion(appCtx)
        val seed = runCatching { VersionPolicyClient.anonSeed(appCtx) }.getOrDefault("")
        val client = clientOverride ?: HttpClients.apiClient().newBuilder()
            .connectTimeout(6, TimeUnit.SECONDS)
            .readTimeout(8, TimeUnit.SECONDS)
            .callTimeout(10, TimeUnit.SECONDS)
            .build()
        runCatching {
            val cleanBase = baseUrl.trimEnd('/')
            val url = "$cleanBase/api/remote-config?platform=android" +
                "&version=${URLEncoder.encode(versionName, "UTF-8")}" +
                "&seed=${URLEncoder.encode(seed, "UTF-8")}"
            val req = Request.Builder()
                .url(url)
                .header("Accept", "application/json")
                .header("Cache-Control", "no-cache")
                .header("X-YunGet-Platform", "android")
                .header("X-YunGet-Version", versionName)
                .header("User-Agent", "YunGet/$versionName (Android)")
                .get()
                .build()
            client.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) return@runCatching defaultPayload()
                val body = resp.body ?: return@runCatching defaultPayload()
                // Avoid InputStream.readNBytes on older Android releases.
                val source = body.source()
                if (source.request(MAX_PAYLOAD_BYTES + 1L)) return@runCatching defaultPayload()
                val payload = parsePayload(source.readUtf8())
                payload.copy(activeHotfix = payload.activeHotfix?.forDevice(versionName))
            }
        }.getOrElse { defaultPayload() }
    }

    internal fun RemoteHotfix.forDevice(current: String): RemoteHotfix? {
        if (platform.lowercase() !in setOf("android", "all", "*")) return null
        if (UpdateChecker.compareVersions(targetVersion, current) <= 0) return null
        if (baseVersion.isBlank() || UpdateChecker.compareVersions(baseVersion, current) == 0) return this
        return null
    }

    internal fun parsePayload(raw: String?): RemoteConfigPayload {
        if (raw.isNullOrBlank()) return defaultPayload()
        return runCatching {
            val obj = JSONObject(raw)
            val rev = obj.optInt("revision", 0)
            val updatedAt = obj.optLong("updatedAt", 0L)
            val killSwitch = obj.optBoolean("killSwitch", false)
            if (killSwitch) {
                return@runCatching RemoteConfigPayload(
                    revision = rev,
                    updatedAt = updatedAt,
                    killSwitch = true,
                    ttlSeconds = 300L,
                )
            }
            val ttl = obj.optLong("ttlSeconds", 1800L).coerceIn(60L, 86_400L)
            val fObj = obj.optJSONObject("festiveSkin")
            val rawMode = fObj?.optString("mode", "auto")?.trim()?.lowercase().orEmpty()
            val festive = RemoteFestiveSkin(
                mode = if (rawMode in VALID_MODES) rawMode else "auto",
                startYmd = fObj?.optInt("startYmd", 0) ?: 0,
                endYmd = fObj?.optInt("endYmd", 0) ?: 0,
                badgeText = fObj?.optNonBlank("badgeText").orEmpty(),
            )
            val bObj = obj.optJSONObject("banner")
            val banner = bObj?.let {
                val title = it.optNonBlank("title")
                val msg = it.optNonBlank("message")
                if (title.isEmpty() && msg.isEmpty()) {
                    null
                } else {
                    val rawUrl = it.optNonBlank("actionUrl")
                    val safeUrl = if (isPublicHttpsUrl(rawUrl)) rawUrl else ""
                    RemoteBanner(
                        id = it.optNonBlank("id"),
                        tone = it.optNonBlank("tone").ifBlank { "info" },
                        title = title,
                        message = msg,
                        actionLabel = if (safeUrl.isNotEmpty()) it.optNonBlank("actionLabel") else "",
                        actionUrl = safeUrl,
                        dismissible = it.optBoolean("dismissible", true),
                    )
                }
            }
            val hObj = obj.optJSONObject("activeHotfix")
            val hotfix = hObj?.let {
                val rawDelta = it.optNonBlank("deltaUrl")
                val deltaSha = it.optNonBlank("deltaSha256").lowercase()
                val deltaSize = it.optLong("deltaSize", 0L)
                val validDelta = isPublicHttpsUrl(rawDelta) && HEX64_RE.matches(deltaSha) && deltaSize > 0L
                val rawFull = it.optNonBlank("fullUrl")
                val validFull = isPublicHttpsUrl(rawFull)
                val targetVer = it.optNonBlank("targetVersion")
                if (targetVer.isEmpty() || (!validDelta && !validFull)) {
                    null
                } else {
                    RemoteHotfix(
                        id = it.optNonBlank("id"),
                        title = it.optNonBlank("title").ifBlank { "发现快速热修复补丁 v$targetVer" },
                        notes = it.optNonBlank("notes"),
                        silentCheck = it.optBoolean("silentCheck", true),
                        platform = it.optNonBlank("platform").ifBlank { "android" },
                        baseVersion = it.optNonBlank("baseVersion"),
                        targetVersion = targetVer,
                        deltaUrl = if (validDelta) rawDelta else "",
                        deltaSha256 = if (validDelta) deltaSha else "",
                        deltaSize = if (validDelta) deltaSize else 0L,
                        targetSha256 = it.optNonBlank("targetSha256").lowercase(),
                        targetSize = it.optLong("targetSize", 0L),
                        fullUrl = if (validFull) rawFull else "",
                    )
                }
            }
            val mObj = obj.optJSONObject("mirrors")
            val prefixes = mutableListOf<String>()
            val arr = mObj?.optJSONArray("githubPrefixes")
            if (arr != null) {
                for (i in 0 until arr.length()) {
                    val p = arr.optString(i, "").trim()
                    if (isPublicHttpsUrl(p)) prefixes.add(if (p.endsWith("/")) p else "$p/")
                }
            }
            val pluginMirrorRaw = mObj?.optNonBlank("pluginIndexMirror").orEmpty()
            val mirrors = RemoteMirrors(
                githubPrefixes = prefixes,
                pluginIndexMirror = if (isPublicHttpsUrl(pluginMirrorRaw)) pluginMirrorRaw else "",
            )
            RemoteConfigPayload(
                revision = rev,
                updatedAt = updatedAt,
                killSwitch = false,
                ttlSeconds = ttl,
                festiveSkin = festive,
                banner = banner,
                activeHotfix = hotfix,
                mirrors = mirrors,
            )
        }.getOrElse { defaultPayload() }
    }

    internal fun isPublicHttpsUrl(raw: String): Boolean {
        val clean = raw.trim()
        if (clean.isEmpty()) return false
        return runCatching {
            val uri = URI(clean)
            if (!"https".equals(uri.scheme, ignoreCase = true)) return@runCatching false
            if (!uri.userInfo.isNullOrEmpty()) return@runCatching false
            val host = uri.host?.lowercase()?.trimEnd('.').orEmpty()
            if (host.isEmpty()) return@runCatching false
            if (host == "localhost" || host.endsWith(".localhost") || host.endsWith(".local") ||
                host.endsWith(".internal") || host == "metadata.google.internal"
            ) {
                return@runCatching false
            }
            if (isIpLiteral(host)) {
                val addr = InetAddress.getByName(host)
                val b = addr.address
                if (addr.isLoopbackAddress || addr.isAnyLocalAddress || addr.isLinkLocalAddress ||
                    addr.isSiteLocalAddress || addr.isMulticastAddress
                ) {
                    return@runCatching false
                }
                if (b.size == 4) {
                    val a = b[0].toInt() and 0xFF
                    val c = b[1].toInt() and 0xFF
                    if (a == 0 || (a == 100 && c in 64..127)) return@runCatching false
                } else if (b.size == 16) {
                    val b0 = b[0].toInt() and 0xFF
                    if ((b0 and 0xFE) == 0xFC) return@runCatching false // fc00::/7 ULA
                }
                true
            } else {
                host.contains(".")
            }
        }.getOrDefault(false)
    }

    private fun isIpLiteral(host: String): Boolean {
        if (host.contains(':')) return true
        return Regex("^\\d{1,3}(\\.\\d{1,3}){3}$").matches(host)
    }

    private fun JSONObject.optNonBlank(key: String): String =
        if (!has(key) || isNull(key)) "" else optString(key, "").trim()
}
