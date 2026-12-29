package com.yunget.app.data.download

import android.content.Context
import com.yunget.app.BuildConfig
import com.yunget.app.data.db.AppDatabase
import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.plugin.CloudProviderRegistry
import com.yunget.app.data.plugin.sharedPluginRuntime
import dev.turbodl.plugin.runtime.ext.ProviderAdapter
import com.yunget.app.data.network.BaiduApi
import com.yunget.app.data.network.BaiduConstants
import com.yunget.app.data.network.C139Api
import com.yunget.app.data.network.NativeExternalDriveRegistry
import com.yunget.app.data.network.Pan123Api
import com.yunget.app.data.network.QuarkApi
import com.yunget.app.data.network.UCApi
import com.yunget.app.data.network.WebCaptchaInit
import com.yunget.app.data.network.XunleiApi
import com.yunget.app.data.network.XunleiWebCredential
import com.yunget.app.data.network.model.DownloadLink
import com.yunget.app.data.network.model.ShareFile
import com.yunget.app.data.account.ExternalAccountStore
import com.yunget.app.data.repository.BaiduResolveRepository
import com.yunget.app.data.repository.QuarkAccountRepository
import com.yunget.app.data.repository.UCAccountRepository
import com.yunget.app.data.repository.XunleiAccountRepository
import org.json.JSONObject
import java.net.URI
import java.net.URLDecoder

internal interface CloudDriveRefreshAccess {
    suspend fun refreshQuarkDrive(accountId: String, fileId: String): Pair<DownloadLink, String>?
    suspend fun refreshUcDrive(accountId: String, fileId: String): Pair<DownloadLink, String>?
    suspend fun refreshXunleiDrive(accountId: String, fileId: String): DownloadLink?
    suspend fun refreshPan123Drive(accountId: String, file: ShareFile): DownloadLink?
    suspend fun refreshC139Drive(accountId: String, fileId: String): DownloadLink?
    suspend fun refreshQuarkGuest(ref: TaskRefreshReference): DownloadLink? = null
    suspend fun refreshBaidu(
        accountId: String,
        ref: TaskRefreshReference?,
        task: DownloadTaskEntity,
        headers: Map<String, String>,
    ): Pair<DownloadLink, String>? = null
    suspend fun refreshExternalDrive(platform: String, file: ShareFile): Pair<DownloadLink, Map<String, String>>? = null
}

private class NetworkCloudDriveRefreshAccess(context: Context) : CloudDriveRefreshAccess {
    private val appContext = context.applicationContext
    private val db = AppDatabase.get(appContext)
    private val externalStore = ExternalAccountStore(appContext)
    private val quarkApi = QuarkApi()
    private val quarkRepo = QuarkAccountRepository(db.quarkAccountDao(), quarkApi)
    private val ucApi = UCApi()
    private val ucRepo = UCAccountRepository(db.ucAccountDao(), ucApi)
    private val xunleiApi = XunleiApi()
    private val xunleiRepo = XunleiAccountRepository(db.xunleiAccountDao(), xunleiApi).also { repo ->
        xunleiApi.refreshTokenProvider = { deviceId, token -> repo.refreshSession(token, deviceId) }
        xunleiApi.webCaptchaRefresher = { deviceId, action ->
            val account = repo.getAccount()
            if (account != null && account.authType == XunleiWebCredential.AUTH_TYPE) {
                xunleiApi.cacheUserId(account.accessToken)
                val effectiveDeviceId = deviceId.ifBlank {
                    account.deviceId.ifBlank { XunleiApi.newDeviceId() }
                }
                when (val init = xunleiApi.initWebCaptcha(effectiveDeviceId, action)) {
                    is WebCaptchaInit.Ok -> init.captcha
                    else -> null
                }
            } else {
                null
            }
        }
    }
    private val baiduApi = BaiduApi()
    private val baiduResolveRepo = BaiduResolveRepository(baiduApi)
    private val pan123Api = Pan123Api()
    private val c139Api = C139Api()

    override suspend fun refreshQuarkDrive(accountId: String, fileId: String): Pair<DownloadLink, String>? {
        val dao = db.quarkAccountDao()
        val owner = if (accountId.isNotBlank()) dao.getById(accountId) else dao.getAccount()
        val targetId = owner?.id ?: return null
        val cookie = quarkRepo.getFreshCookie(targetId, force = true) ?: owner.cookie
        if (cookie.isBlank()) return null
        val link = quarkApi.getDownloadLink(fileId, cookie) ?: return null
        val verifiedCookie = dao.getById(targetId)?.cookie?.takeIf { it.isNotBlank() } ?: return null
        return link to verifiedCookie
    }

    override suspend fun refreshUcDrive(accountId: String, fileId: String): Pair<DownloadLink, String>? {
        val dao = db.ucAccountDao()
        val owner = if (accountId.isNotBlank()) dao.getById(accountId) else dao.getAccount()
        val targetId = owner?.id ?: return null
        val refreshed = ucApi.refreshSession(owner.cookie)
        val cookie = if (!refreshed.isNullOrBlank()) {
            dao.upsert(owner.copy(cookie = refreshed, updatedAt = System.currentTimeMillis()))
            refreshed
        } else {
            owner.cookie
        }
        if (cookie.isBlank()) return null
        val link = ucApi.getDownloadLink(fileId, cookie) ?: return null
        val verifiedCookie = dao.getById(targetId)?.cookie?.takeIf { it.isNotBlank() } ?: return null
        return link to verifiedCookie
    }

    override suspend fun refreshXunleiDrive(accountId: String, fileId: String): DownloadLink? {
        val dao = db.xunleiAccountDao()
        val owner = if (accountId.isNotBlank()) dao.getById(accountId) else dao.getAccount()
        val target = owner ?: return null
        if (target.accessToken.isBlank()) return null
        val deviceId = target.deviceId.ifBlank { XunleiApi.newDeviceId() }
        val link = xunleiApi.getFileDetail(fileId, target.accessToken, deviceId, target.captchaToken)
        if (link != null && link.downloadUrl.isNotBlank()) return link
        // Token 可能已过期：尝试主动刷新后重试一次
        val refreshed = xunleiRepo.refreshSession(target.accessToken, deviceId) ?: return null
        return xunleiApi.getFileDetail(fileId, refreshed.first, deviceId, target.captchaToken)
            ?.takeIf { it.downloadUrl.isNotBlank() }
    }

    override suspend fun refreshPan123Drive(accountId: String, file: ShareFile): DownloadLink? {
        val dao = db.pan123AccountDao()
        val owner = if (accountId.isNotBlank()) dao.getById(accountId) else dao.getAccount()
        val token = owner?.accessToken?.takeIf { it.isNotBlank() } ?: return null
        return pan123Api.getDownloadLink(file, token)?.takeIf { it.downloadUrl.isNotBlank() }
    }

    override suspend fun refreshC139Drive(accountId: String, fileId: String): DownloadLink? {
        val dao = db.c139AccountDao()
        val owner = if (accountId.isNotBlank()) dao.getById(accountId) else dao.getAccount()
        val cookie = owner?.cookie?.takeIf { it.isNotBlank() } ?: return null
        return c139Api.getDownloadUrl(fileId, cookie)?.takeIf { it.downloadUrl.isNotBlank() }
    }

    override suspend fun refreshExternalDrive(platform: String, file: ShareFile): Pair<DownloadLink, Map<String, String>>? {
        val client = NativeExternalDriveRegistry.clientFor(platform) ?: return null
        val account = externalStore.load(platform) ?: return null
        val res = runCatching { client.getDownloadLink(account.payload, file) }.getOrNull() ?: return null
        res.updatedPayloadJson?.let { updated ->
            runCatching { externalStore.save(platform, account.nickname, updated) }
        }
        val url = res.download.url.takeIf { it.isNotBlank() } ?: return null
        val link = DownloadLink(
            fid = file.fid,
            filename = res.download.fileName.ifBlank { file.fname },
            downloadUrl = url,
            size = if (res.download.size > 0L) res.download.size else file.fsize,
            headers = res.download.headers,
        )
        return link to res.download.headers
    }

    override suspend fun refreshQuarkGuest(ref: TaskRefreshReference): DownloadLink? {
        if (ref.shareId.isBlank() || ref.fileId.isBlank()) return null
        val stoken = quarkApi.getShareToken(ref.shareId, ref.password, "")?.stoken ?: return null
        var target: ShareFile? = null
        for (page in 1..20) {
            val files = quarkApi.getShareFiles(ref.shareId, stoken, ref.parentId, "", page, 100) ?: break
            target = files.firstOrNull { it.fid == ref.fileId }
            if (target != null || files.size < 100) break
        }
        val fidToken = target?.fidToken?.takeIf { it.isNotBlank() } ?: ref.fidToken
        if (fidToken.isBlank()) return null
        if (ref.expectedSize > 0L && target != null && target.fsize > 0L && target.fsize != ref.expectedSize) {
            return null
        }
        return quarkApi.getGuestShareDownloadLink(ref.fileId, fidToken, ref.shareId, stoken)
            ?.takeIf { it.downloadUrl.isNotBlank() }
    }

    override suspend fun refreshBaidu(
        accountId: String,
        ref: TaskRefreshReference?,
        task: DownloadTaskEntity,
        headers: Map<String, String>,
    ): Pair<DownloadLink, String>? {
        val dao = db.baiduAccountDao()
        val persistedCookie = headers.entries.firstOrNull { it.key.equals("Cookie", ignoreCase = true) }
            ?.value?.takeIf { it.isNotBlank() }
        val cookie = if (accountId.isNotBlank()) {
            dao.getById(accountId)?.cookie?.takeIf { it.isNotBlank() } ?: persistedCookie
        } else {
            persistedCookie ?: dao.getAccount()?.cookie?.takeIf { it.isNotBlank() }
        } ?: return null
        if (ref != null && ref.mode == TaskRefreshReference.MODE_SHARE && ref.shareId.isNotBlank()) {
            val session = baiduResolveRepo.createSession(
                "https://pan.baidu.com/s/1${ref.shareId}",
                ref.password,
                cookie,
            ).getOrNull() ?: return null
            val stub = ShareFile(
                fid = ref.fileId,
                fname = ref.fileName.ifBlank { task.fileName },
                fsize = ref.expectedSize.takeIf { it > 0L } ?: task.totalSize.coerceAtLeast(0L),
                isdir = false,
                pdirFid = ref.parentId,
                fidToken = ref.fidToken,
            )
            val link = baiduResolveRepo.getShareDownloadLink(session, stub, cookie).getOrNull()
                ?.takeIf { it.downloadUrl.isNotBlank() } ?: return null
            return link to cookie
        }
        val path = ref?.extra?.get("path")?.takeIf { it.startsWith("/") }
            ?: ref?.fidToken?.takeIf { it.startsWith("/") }
            ?: ref?.parentId?.takeIf { it.startsWith("/") }
            ?: queryParam(task.url, "path")?.takeIf { it.startsWith("/") }
        val fileId = ref?.fileId?.takeIf { it.isNotBlank() }
            ?: queryParam(task.url, "fs_id")
            ?: queryParam(task.url, "fid")
            ?: ""
        val preferFallback = task.errorMsg.contains("403") && task.url.contains("baidupcs.com", ignoreCase = true)
        if (!path.isNullOrBlank() || fileId.isNotBlank()) {
            val dlink = runCatching {
                baiduApi.locateDownload(path.orEmpty(), cookie, fileId, preferFallback = preferFallback)
            }.getOrNull()?.takeIf { it.isNotBlank() } ?: return null
            val expected = ref?.expectedSize?.takeIf { it > 0L } ?: task.totalSize.coerceAtLeast(0L)
            return DownloadLink(
                fid = fileId.ifBlank { path.orEmpty() },
                filename = ref?.fileName?.ifBlank { task.fileName } ?: task.fileName,
                downloadUrl = dlink,
                size = expected,
            ) to cookie
        }
        val targetName = task.fileName.substringAfterLast('/')
        val targetDir = task.fileName.substringBeforeLast('/', "").let {
            if (it.isBlank()) "/" else "/$it"
        }
        val candidates = baiduApi.listCloudFiles(targetDir, cookie)
        val expected = task.totalSize.takeIf { it > 0L } ?: 0L
        val matched = candidates.singleOrNull {
            !it.isdir && it.fname == targetName && (expected <= 0L || it.fsize == expected)
        } ?: return null
        val dlink = runCatching {
            baiduApi.locateDownload(matched.fidToken, cookie, matched.fid, preferFallback = preferFallback)
        }.getOrNull()?.takeIf { it.isNotBlank() } ?: return null
        return DownloadLink(matched.fid, matched.fname, dlink, matched.fsize) to cookie
    }

    private fun queryParam(url: String, name: String): String? = runCatching {
        val raw = URI(url).rawQuery ?: return@runCatching null
        for (pair in raw.split('&')) {
            val eq = pair.indexOf('=')
            if (eq <= 0) continue
            if (pair.substring(0, eq).equals(name, ignoreCase = true)) {
                return@runCatching URLDecoder.decode(pair.substring(eq + 1), "UTF-8").takeIf { it.isNotBlank() }
            }
        }
        null
    }.getOrNull()
}

/**
 * 统一的多网盘直链过期自动换链器（夸克分享/个人盘、UC 个人盘、迅雷个人盘、123 个人盘、139 个人盘）。
 * 保持与既有 [QuarkTaskRefresher] 完全兼容，并校验预期文件大小，避免断点拼接错文件。
 */
internal class CloudTaskRefresher(
    private val quarkShareRefresher: QuarkTaskRefresher,
    private val driveAccess: CloudDriveRefreshAccess,
    private val pluginLookup: ((platform: String, url: String) -> PluginProviderRefresher?)? = null,
    private val pureHostMode: Boolean = BuildConfig.YUNGET_PURE_HOST,
) {
    constructor(context: Context) : this(
        quarkShareRefresher = QuarkTaskRefresher(context),
        driveAccess = NetworkCloudDriveRefreshAccess(context),
        pluginLookup = { platform, url ->
            val appCtx = context.applicationContext
            val registry = CloudProviderRegistry(appCtx)
            val resolved = (if (platform.isNotBlank()) registry.findById(platform) else null)
                ?: registry.matchByUrl(url)
            val adapter: ProviderAdapter? = resolved?.pluginAdapter
            if (resolved?.fromPlugin == true && adapter != null) {
                object : PluginProviderRefresher {
                    override val providerId: String = resolved.id
                    override fun isEnabled(): Boolean =
                        sharedPluginRuntime(appCtx).providerAdapters().any { it.instance.descriptor.id == resolved.id }
                    override fun invoke(operation: String, payload: Map<String, Any?>): Map<String, Any?>? =
                        adapter.invokeOperation(operation, payload)
                }
            } else {
                null
            }
        },
        pureHostMode = BuildConfig.YUNGET_PURE_HOST,
    )

    suspend fun refreshOutcome(
        task: DownloadTaskEntity,
        headers: Map<String, String>,
        httpStatus: Int = 0,
        reason: String = "",
    ): RefreshOutcome {
        val ref = decodeReference(task.refreshReferenceJson)
        val lookupPlatform = ref?.platform?.ifBlank { task.platform } ?: task.platform
        val plugin = runCatching { pluginLookup?.invoke(lookupPlatform, task.url) }.getOrNull()
        if (plugin != null) {
            return SourceRefreshCoordinator.invokePluginRefresh(
                plugin = plugin,
                task = task,
                ref = ref,
                previousHeaders = headers,
                httpStatus = httpStatus,
                reason = reason,
            )
        }
        if (pureHostMode) {
            return RefreshOutcome.PluginUnavailable("PureHost 模式下未找到可用网盘插件（$lookupPlatform），断点已保留")
        }
        val legacy = refreshLegacy(task, headers, ref)
            ?: return if (ref == null && !task.platform.equals("baidu", ignoreCase = true)) {
                RefreshOutcome.MissingContext("缺少刷新上下文（无 TaskRefreshReference），已保留断点")
            } else {
                RefreshOutcome.Failed("内置刷链未能返回可用直链")
            }
        return RefreshOutcome.Success(
            url = legacy.link.downloadUrl,
            headers = legacy.headers,
            source = "legacy:$lookupPlatform",
            link = legacy.link,
        )
    }

    suspend fun refresh(task: DownloadTaskEntity, headers: Map<String, String>): RefreshedTaskSource? {
        return when (val out = refreshOutcome(task, headers)) {
            is RefreshOutcome.Success -> RefreshedTaskSource(out.link, out.headers)
            else -> null
        }
    }

    private suspend fun refreshLegacy(
        task: DownloadTaskEntity,
        headers: Map<String, String>,
        ref: TaskRefreshReference?,
    ): RefreshedTaskSource? {
        val expected = ref?.expectedSize?.takeIf { it > 0L } ?: task.totalSize.coerceAtLeast(0L)
        fun sizeMatches(link: DownloadLink): Boolean =
            expected <= 0L || link.size <= 0L || link.size == expected

        if (ref == null) {
            if (task.platform.equals("baidu", ignoreCase = true)) {
                val (link, cookie) = driveAccess.refreshBaidu(task.sourceAccountId, null, task, headers) ?: return null
                if (!sizeMatches(link)) return null
                return RefreshedTaskSource(
                    link,
                    headers.filterKeys {
                        !it.equals("Cookie", true) &&
                            !it.equals("User-Agent", true) &&
                            !it.equals("Referer", true)
                    } +
                        ("Cookie" to cookie) +
                        ("User-Agent" to BaiduConstants.UA_NETDISK) +
                        ("Referer" to BaiduConstants.DOWNLOAD_REFERER),
                )
            }
            return null
        }

        if (ref.platform == "quark" && ref.mode == TaskRefreshReference.MODE_SHARE) {
            if (task.sourceAccountId.isNotBlank()) {
                return quarkShareRefresher.refresh(task, headers)
            }
            val link = driveAccess.refreshQuarkGuest(ref) ?: return null
            if (!sizeMatches(link)) return null
            val updatedHeaders = if (link.guestCookie.isNotBlank()) {
                headers.filterKeys { !it.equals("Cookie", true) } + ("Cookie" to link.guestCookie)
            } else headers
            return RefreshedTaskSource(link, updatedHeaders)
        }

        return when (ref.platform) {
            "quark" -> {
                val (link, cookie) = driveAccess.refreshQuarkDrive(task.sourceAccountId, ref.fileId) ?: return null
                if (!sizeMatches(link)) return null
                RefreshedTaskSource(link, headers.filterKeys { !it.equals("Cookie", true) } + ("Cookie" to cookie))
            }
            "uc" -> {
                val (link, cookie) = driveAccess.refreshUcDrive(task.sourceAccountId, ref.fileId) ?: return null
                if (!sizeMatches(link)) return null
                RefreshedTaskSource(link, headers.filterKeys { !it.equals("Cookie", true) } + ("Cookie" to cookie))
            }
            "xunlei" -> {
                val link = driveAccess.refreshXunleiDrive(task.sourceAccountId, ref.fileId) ?: return null
                if (!sizeMatches(link)) return null
                RefreshedTaskSource(link, headers)
            }
            "baidu" -> {
                val (link, cookie) = driveAccess.refreshBaidu(task.sourceAccountId, ref, task, headers) ?: return null
                if (!sizeMatches(link)) return null
                RefreshedTaskSource(
                    link,
                    headers.filterKeys {
                        !it.equals("Cookie", true) &&
                            !it.equals("User-Agent", true) &&
                            !it.equals("Referer", true)
                    } +
                        ("Cookie" to cookie) +
                        ("User-Agent" to BaiduConstants.UA_NETDISK) +
                        ("Referer" to BaiduConstants.DOWNLOAD_REFERER),
                )
            }
            "pan123" -> {
                val stub = ShareFile(
                    fid = ref.fileId,
                    fname = ref.fileName.ifBlank { task.fileName },
                    fsize = expected,
                    isdir = false,
                    pdirFid = ref.parentId,
                    fidToken = ref.fidToken,
                )
                val link = driveAccess.refreshPan123Drive(task.sourceAccountId, stub) ?: return null
                if (!sizeMatches(link)) return null
                RefreshedTaskSource(link, headers)
            }
            "c139" -> {
                val link = driveAccess.refreshC139Drive(task.sourceAccountId, ref.fileId) ?: return null
                if (!sizeMatches(link)) return null
                RefreshedTaskSource(link, headers)
            }
            "aliyun", "pikpak", "tianyi", "weiyun", "wopan", "ctfile" -> {
                val stub = ShareFile(
                    fid = ref.fileId,
                    fname = ref.fileName.ifBlank { task.fileName },
                    fsize = expected,
                    isdir = false,
                    pdirFid = ref.extra["parentId"] ?: ref.parentId,
                    fidToken = ref.fidToken,
                )
                val (link, newHeaders) = driveAccess.refreshExternalDrive(ref.platform, stub) ?: return null
                if (!sizeMatches(link)) return null
                val mergedHeaders = if (newHeaders.isNotEmpty()) {
                    headers.filterKeys { k -> newHeaders.keys.none { it.equals(k, ignoreCase = true) } } + newHeaders
                } else {
                    headers
                }
                RefreshedTaskSource(link, mergedHeaders)
            }
            else -> null
        }
    }

    companion object {
        /** 兼容核心支持的平台以及百度分享/个人盘换链引用。 */
        fun decodeReference(raw: String): TaskRefreshReference? {
            TaskRefreshReference.decode(raw)?.let { return it }
            return runCatching {
                if (raw.isBlank() || raw.length > 8192) return@runCatching null
                val json = JSONObject(raw)
                if (json.optInt("version", 0) != TaskRefreshReference.VERSION) return@runCatching null
                val platform = json.optString("platform").trim().lowercase()
                if (platform != "baidu") return@runCatching null
                val fileId = json.optString("fileId").trim()
                if (fileId.isBlank()) return@runCatching null
                val mode = json.optString("mode").trim().lowercase()
                    .ifBlank { TaskRefreshReference.MODE_SHARE }
                TaskRefreshReference(
                    platform = platform,
                    mode = mode,
                    fileId = fileId.take(512),
                    fileName = json.optString("fileName").take(512),
                    expectedSize = json.optLong("expectedSize", 0L).coerceAtLeast(0L),
                    shareId = json.optString("shareId").take(256),
                    password = json.optString("password").take(128),
                    parentId = json.optString("parentId").take(256),
                    savedFileId = json.optString("savedFileId").take(512),
                    fidToken = json.optString("fidToken").take(512),
                )
            }.getOrNull()
        }
    }
}
