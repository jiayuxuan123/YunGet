package com.yunget.app.data.backup

import android.content.ContentValues
import android.content.Context
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import com.yunget.app.data.account.ExternalAccountStore
import com.yunget.app.data.account.VideoAccountStore
import com.yunget.app.data.db.BaiduAccountDao
import com.yunget.app.data.db.BaiduAccountEntity
import com.yunget.app.data.db.C139AccountDao
import com.yunget.app.data.db.C139AccountEntity
import com.yunget.app.data.db.GuangYaAccountDao
import com.yunget.app.data.db.GuangYaAccountEntity
import com.yunget.app.data.db.ILanzouAccountDao
import com.yunget.app.data.db.ILanzouAccountEntity
import com.yunget.app.data.db.LanzouAccountDao
import com.yunget.app.data.db.LanzouAccountEntity
import com.yunget.app.data.db.Pan115AccountDao
import com.yunget.app.data.db.Pan115AccountEntity
import com.yunget.app.data.db.Pan123AccountDao
import com.yunget.app.data.db.Pan123AccountEntity
import com.yunget.app.data.db.QuarkAccountDao
import com.yunget.app.data.db.QuarkAccountEntity
import com.yunget.app.data.db.UCAccountDao
import com.yunget.app.data.db.UCAccountEntity
import com.yunget.app.data.db.XunleiAccountDao
import com.yunget.app.data.db.XunleiAccountEntity
import com.yunget.app.data.network.GitHubTokenStore
import com.yunget.app.data.network.HttpClients
import com.yunget.app.data.network.OfficialWebDrive
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.UUID

/**
 * 网盘认证信息备份：把已登录的平台（夸克/UC/迅雷/百度/139）凭证打包为 JSON，
 * 可导出到下载目录并在另一台设备导入恢复。
 */
class AuthBackupManager(
    private val quarkDao: QuarkAccountDao,
    private val ucDao: UCAccountDao,
    private val xunleiDao: XunleiAccountDao,
    private val baiduDao: BaiduAccountDao,
    private val c139Dao: C139AccountDao,
    private val pan123Dao: Pan123AccountDao,
    private val pan115Dao: Pan115AccountDao,
    private val guangyaDao: GuangYaAccountDao,
    private val ilanzouDao: ILanzouAccountDao,
    private val lanzouDao: LanzouAccountDao,
    private val appContext: Context? = null,
) {

    private companion object {
        const val APP_TAG = "yunget_auth_backup"
        const val VERSION = 1
        val EXTERNAL_PLATFORMS = listOf("feijipan") +
            OfficialWebDrive.entries.map { it.id } +
            VideoAccountStore.ALL_STORAGE_KEYS.toList()
    }

    private fun resolveContext(): Context? = appContext?.applicationContext ?: HttpClients.appContext

    /**
     * 导出网盘认证（强制 AES-GCM 加密）：
     * @param password 至少 8 位的备份口令
     * @param onlyLoggedIn true=仅导出凭证可用的已登录平台；false=导出数据库里全部绑定记录
     * @return 明文 JSON 或 Base64 密文
     */
    suspend fun export(password: String? = null, onlyLoggedIn: Boolean = true): String =
        withContext(Dispatchers.IO) {
            require(!password.isNullOrBlank() && password.length >= 8) { "备份口令至少 8 位" }
            val json = exportJson(onlyLoggedIn)
            AuthCrypto.encrypt(json, password)
        }

    /** 导出所有已登录平台为 JSON 字符串；无已登录平台时返回空 accounts */
    suspend fun exportJson(onlyLoggedIn: Boolean = true): String = withContext(Dispatchers.IO) {
        val accounts = JSONArray()
        quarkDao.getAccount()?.let { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) accounts.put(
                JSONObject()
                    .put("id", a.id)
                    .put("platform", "quark")
                    .put("cookie", a.cookie)
                    .put("nickname", a.nickname)
                    .put("remark", a.remark)
                    .put("updatedAt", a.updatedAt)
            )
        }
        ucDao.getAccount()?.let { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) accounts.put(
                JSONObject()
                    .put("id", a.id)
                    .put("platform", "uc")
                    .put("cookie", a.cookie)
                    .put("nickname", a.nickname)
                    .put("remark", a.remark)
                    .put("updatedAt", a.updatedAt)
            )
        }
        xunleiDao.getAccount()?.let { a ->
            if (!onlyLoggedIn || a.accessToken.isNotBlank()) accounts.put(
                JSONObject()
                    .put("id", a.id)
                    .put("platform", "xunlei")
                    .put("accessToken", a.accessToken)
                    .put("refreshToken", a.refreshToken)
                    .put("deviceId", a.deviceId)
                    .put("captchaToken", a.captchaToken)
                    .put("authType", a.authType)
                    .put("nickname", a.nickname)
                    .put("remark", a.remark)
                    .put("updatedAt", a.updatedAt)
            )
        }
        baiduDao.getAccount()?.let { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) accounts.put(
                JSONObject()
                    .put("id", a.id)
                    .put("platform", "baidu")
                    .put("cookie", a.cookie)
                    .put("nickname", a.nickname)
                    .put("remark", a.remark)
                    .put("updatedAt", a.updatedAt)
            )
        }
        c139Dao.getAccount()?.let { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) accounts.put(
                JSONObject()
                    .put("id", a.id)
                    .put("platform", "c139")
                    .put("cookie", a.cookie)
                    .put("authorization", a.authorization)
                    .put("nickname", a.nickname)
                    .put("remark", a.remark)
                    .put("updatedAt", a.updatedAt)
            )
        }
        pan123Dao.getAccount()?.let { a ->
            if (!onlyLoggedIn || a.accessToken.isNotBlank()) accounts.put(
                JSONObject()
                    .put("id", a.id)
                    .put("platform", "pan123")
                    .put("accessToken", a.accessToken)
                    .put("account", a.account)
                    .put("nickname", a.nickname)
                    .put("remark", a.remark)
                    .put("updatedAt", a.updatedAt)
            )
        }
        pan115Dao.getAccount()?.let { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) accounts.put(
                JSONObject()
                    .put("id", a.id)
                    .put("platform", "pan115")
                    .put("cookie", a.cookie)
                    .put("nickname", a.nickname)
                    .put("remark", a.remark)
                    .put("updatedAt", a.updatedAt)
            )
        }
        guangyaDao.getAccount()?.let { a ->
            if (!onlyLoggedIn || a.accessToken.isNotBlank()) accounts.put(
                JSONObject()
                    .put("id", a.id)
                    .put("platform", "guangya")
                    .put("accessToken", a.accessToken)
                    .put("refreshToken", a.refreshToken)
                    .put("deviceId", a.deviceId)
                    .put("deviceSign", a.deviceSign)
                    .put("account", a.account)
                    .put("nickname", a.nickname)
                    .put("remark", a.remark)
                    .put("updatedAt", a.updatedAt)
            )
        }
        ilanzouDao.getAccount()?.let { a ->
            if (!onlyLoggedIn || a.appToken.isNotBlank()) accounts.put(
                JSONObject()
                    .put("id", a.id)
                    .put("platform", "ilanzou")
                    .put("appToken", a.appToken)
                    .put("uuid", a.uuid)
                    .put("account", a.account)
                    // 密码也导出：没有它，appToken 失效后无法自动重登（用户得手动重新登录）
                    .put("password", a.password)
                    .put("userId", a.userId)
                    .put("nickname", a.nickname)
                    .put("remark", a.remark)
                    .put("updatedAt", a.updatedAt)
            )
        }
        lanzouDao.getAccount()?.let { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) accounts.put(
                JSONObject()
                    .put("id", a.id)
                    .put("platform", "lanzou")
                    .put("cookie", a.cookie)
                    .put("nickname", a.nickname)
                    .put("remark", a.remark)
                    .put("updatedAt", a.updatedAt)
            )
        }
        val extraAccounts = JSONArray()
        // 导出副账号（保留主账号在 accounts 里的 v1 兼容性，副账号走 extraAccounts 供新版本跨端同步）
        runCatching { quarkDao.observeAll().first() }.getOrDefault(emptyList()).filter { !it.isPrimary }.forEach { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) extraAccounts.put(
                JSONObject().put("id", a.id).put("platform", "quark").put("cookie", a.cookie)
                    .put("nickname", a.nickname).put("remark", a.remark).put("updatedAt", a.updatedAt)
            )
        }
        runCatching { ucDao.observeAll().first() }.getOrDefault(emptyList()).filter { !it.isPrimary }.forEach { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) extraAccounts.put(
                JSONObject().put("id", a.id).put("platform", "uc").put("cookie", a.cookie)
                    .put("nickname", a.nickname).put("remark", a.remark).put("updatedAt", a.updatedAt)
            )
        }
        runCatching { xunleiDao.observeAll().first() }.getOrDefault(emptyList()).filter { !it.isPrimary }.forEach { a ->
            if (!onlyLoggedIn || a.accessToken.isNotBlank()) extraAccounts.put(
                JSONObject().put("id", a.id).put("platform", "xunlei").put("accessToken", a.accessToken)
                    .put("refreshToken", a.refreshToken).put("deviceId", a.deviceId)
                    .put("captchaToken", a.captchaToken).put("authType", a.authType)
                    .put("nickname", a.nickname).put("remark", a.remark).put("updatedAt", a.updatedAt)
            )
        }
        runCatching { baiduDao.observeAll().first() }.getOrDefault(emptyList()).filter { !it.isPrimary }.forEach { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) extraAccounts.put(
                JSONObject().put("id", a.id).put("platform", "baidu").put("cookie", a.cookie)
                    .put("nickname", a.nickname).put("remark", a.remark).put("updatedAt", a.updatedAt)
            )
        }
        runCatching { c139Dao.observeAll().first() }.getOrDefault(emptyList()).filter { !it.isPrimary }.forEach { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) extraAccounts.put(
                JSONObject().put("id", a.id).put("platform", "c139").put("cookie", a.cookie)
                    .put("authorization", a.authorization).put("nickname", a.nickname)
                    .put("remark", a.remark).put("updatedAt", a.updatedAt)
            )
        }
        runCatching { pan123Dao.observeAll().first() }.getOrDefault(emptyList()).filter { !it.isPrimary }.forEach { a ->
            if (!onlyLoggedIn || a.accessToken.isNotBlank()) extraAccounts.put(
                JSONObject().put("id", a.id).put("platform", "pan123").put("accessToken", a.accessToken)
                    .put("account", a.account).put("nickname", a.nickname)
                    .put("remark", a.remark).put("updatedAt", a.updatedAt)
            )
        }
        runCatching { pan115Dao.observeAll().first() }.getOrDefault(emptyList()).filter { !it.isPrimary }.forEach { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) extraAccounts.put(
                JSONObject().put("id", a.id).put("platform", "pan115").put("cookie", a.cookie)
                    .put("nickname", a.nickname).put("remark", a.remark).put("updatedAt", a.updatedAt)
            )
        }
        runCatching { guangyaDao.observeAll().first() }.getOrDefault(emptyList()).filter { !it.isPrimary }.forEach { a ->
            if (!onlyLoggedIn || a.accessToken.isNotBlank()) extraAccounts.put(
                JSONObject().put("id", a.id).put("platform", "guangya").put("accessToken", a.accessToken)
                    .put("refreshToken", a.refreshToken).put("deviceId", a.deviceId)
                    .put("deviceSign", a.deviceSign).put("account", a.account)
                    .put("nickname", a.nickname).put("remark", a.remark).put("updatedAt", a.updatedAt)
            )
        }
        runCatching { ilanzouDao.observeAll().first() }.getOrDefault(emptyList()).filter { !it.isPrimary }.forEach { a ->
            if (!onlyLoggedIn || a.appToken.isNotBlank()) extraAccounts.put(
                JSONObject().put("id", a.id).put("platform", "ilanzou").put("appToken", a.appToken)
                    .put("uuid", a.uuid).put("account", a.account).put("password", a.password)
                    .put("userId", a.userId).put("nickname", a.nickname)
                    .put("remark", a.remark).put("updatedAt", a.updatedAt)
            )
        }
        runCatching { lanzouDao.observeAll().first() }.getOrDefault(emptyList()).filter { !it.isPrimary }.forEach { a ->
            if (!onlyLoggedIn || a.cookie.isNotBlank()) extraAccounts.put(
                JSONObject().put("id", a.id).put("platform", "lanzou").put("cookie", a.cookie)
                    .put("nickname", a.nickname).put("remark", a.remark).put("updatedAt", a.updatedAt)
            )
        }
        val externalAccounts = JSONArray()
        val ctx = resolveContext()
        var githubToken: String? = null
        if (ctx != null) {
            val externalStore = ExternalAccountStore(ctx)
            for (platform in EXTERNAL_PLATFORMS) {
                val all = runCatching { externalStore.loadAll(platform) }.getOrDefault(emptyList())
                val primary = all.firstOrNull { it.isPrimary } ?: all.firstOrNull()
                if (primary != null && (!onlyLoggedIn || primary.payload.isNotBlank())) {
                    externalAccounts.put(
                        JSONObject()
                            .put("id", primary.id)
                            .put("platform", primary.platform)
                            .put("nickname", primary.nickname)
                            .put("remark", primary.remark)
                            .put("payload", primary.payload)
                            .put("updatedAt", primary.updatedAt)
                    )
                }
                all.filter { it.id != primary?.id }.forEach { extra ->
                    if (!onlyLoggedIn || extra.payload.isNotBlank()) {
                        extraAccounts.put(
                            JSONObject()
                                .put("id", extra.id)
                                .put("platform", extra.platform)
                                .put("nickname", extra.nickname)
                                .put("remark", extra.remark)
                                .put("payload", extra.payload)
                                .put("updatedAt", extra.updatedAt)
                        )
                    }
                }
            }
            githubToken = runCatching { GitHubTokenStore.getToken(ctx) }.getOrNull()?.takeIf { it.isNotBlank() }
        }
        JSONObject()
            .put("app", APP_TAG)
            .put("version", VERSION)
            .put("exportedAt", System.currentTimeMillis())
            .put("accounts", accounts)
            .apply {
                if (extraAccounts.length() > 0) put("extraAccounts", extraAccounts)
                if (externalAccounts.length() > 0) put("externalAccounts", externalAccounts)
                if (!githubToken.isNullOrBlank()) put("githubToken", githubToken)
            }
            .toString(2)
    }

    /**
     * 导入认证内容（可选 AES 解密）：
     * @param password 非空时先解密（密码错误抛异常）；null/空按明文 JSON 解析
     * @return 成功恢复的平台数；文件不合法抛异常
     */
    suspend fun import(content: String, password: String? = null): Int = withContext(Dispatchers.IO) {
        val json = if (password.isNullOrBlank()) content else AuthCrypto.decrypt(content, password)
        importJson(json)
    }

    /** 导入 JSON，恢复各平台凭证；返回成功恢复的平台数；文件不合法抛异常 */
    suspend fun importJson(json: String): Int = withContext(Dispatchers.IO) {
        val root = JSONObject(json)
        if (root.optString("app") != APP_TAG) {
            throw IllegalArgumentException("不是有效的云取认证备份文件")
        }
        val accounts = root.optJSONArray("accounts") ?: return@withContext 0
        var count = 0
        for (i in 0 until accounts.length()) {
            val obj = accounts.optJSONObject(i) ?: continue
            val platform = obj.optString("platform")
            val restoredId = obj.optString("id").trim().ifBlank { platform }
            val remark = obj.optString("remark")
            when (platform) {
                "quark" -> {
                    val c = obj.optString("cookie")
                    if (c.isNotBlank()) {
                        quarkDao.demoteAll()
                        quarkDao.upsert(
                            QuarkAccountEntity(
                                id = restoredId, cookie = c,
                                nickname = obj.optString("nickname"),
                                remark = remark,
                                isPrimary = true,
                                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                            )
                        ); count++
                    }
                }
                "uc" -> {
                    val c = obj.optString("cookie")
                    if (c.isNotBlank()) {
                        ucDao.demoteAll()
                        ucDao.upsert(
                            UCAccountEntity(
                                id = restoredId, cookie = c,
                                nickname = obj.optString("nickname"),
                                remark = remark,
                                isPrimary = true,
                                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                            )
                        ); count++
                    }
                }
                "xunlei" -> {
                    val t = obj.optString("accessToken")
                    if (t.isNotBlank()) {
                        xunleiDao.demoteAll()
                        xunleiDao.upsert(
                            XunleiAccountEntity(
                                id = restoredId, accessToken = t,
                                refreshToken = obj.optString("refreshToken"),
                                deviceId = obj.optString("deviceId"),
                                captchaToken = obj.optString("captchaToken"),
                                authType = obj.optString("authType"),
                                nickname = obj.optString("nickname"),
                                remark = remark,
                                isPrimary = true,
                                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                            )
                        ); count++
                    }
                }
                "baidu" -> {
                    val c = obj.optString("cookie")
                    if (c.isNotBlank()) {
                        baiduDao.demoteAll()
                        baiduDao.upsert(
                            BaiduAccountEntity(
                                id = restoredId, cookie = c,
                                nickname = obj.optString("nickname"),
                                remark = remark,
                                isPrimary = true,
                                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                            )
                        ); count++
                    }
                }
                "c139" -> {
                    val c = obj.optString("cookie")
                    if (c.isNotBlank()) {
                        c139Dao.demoteAll()
                        c139Dao.upsert(
                            C139AccountEntity(
                                id = restoredId, cookie = c,
                                authorization = obj.optString("authorization"),
                                nickname = obj.optString("nickname"),
                                remark = remark,
                                isPrimary = true,
                                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                            )
                        ); count++
                    }
                }
                "pan123" -> {
                    val t = obj.optString("accessToken")
                    if (t.isNotBlank()) {
                        pan123Dao.demoteAll()
                        pan123Dao.upsert(
                            Pan123AccountEntity(
                                id = restoredId, accessToken = t,
                                account = obj.optString("account"),
                                nickname = obj.optString("nickname"),
                                remark = remark,
                                isPrimary = true,
                                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                            )
                        ); count++
                    }
                }
                "pan115" -> {
                    val c = obj.optString("cookie")
                    if (c.isNotBlank()) {
                        pan115Dao.demoteAll()
                        pan115Dao.upsert(
                            Pan115AccountEntity(
                                id = restoredId, cookie = c,
                                nickname = obj.optString("nickname"),
                                remark = remark,
                                isPrimary = true,
                                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                            )
                        ); count++
                    }
                }
                "guangya" -> {
                    val t = obj.optString("accessToken")
                    if (t.isNotBlank()) {
                        guangyaDao.demoteAll()
                        guangyaDao.upsert(
                            GuangYaAccountEntity(
                                id = restoredId, accessToken = t,
                                refreshToken = obj.optString("refreshToken"),
                                deviceId = obj.optString("deviceId"),
                                deviceSign = obj.optString("deviceSign"),
                                account = obj.optString("account"),
                                nickname = obj.optString("nickname"),
                                remark = remark,
                                isPrimary = true,
                                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                            )
                        ); count++
                    }
                }
                "ilanzou" -> {
                    val t = obj.optString("appToken")
                    if (t.isNotBlank()) {
                        ilanzouDao.demoteAll()
                        ilanzouDao.upsert(
                            ILanzouAccountEntity(
                                id = restoredId, appToken = t,
                                uuid = obj.optString("uuid"),
                                account = obj.optString("account"),
                                password = obj.optString("password"),
                                userId = obj.optString("userId"),
                                nickname = obj.optString("nickname"),
                                remark = remark,
                                isPrimary = true,
                                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                            )
                        ); count++
                    }
                }
                "lanzou" -> {
                    val c = obj.optString("cookie")
                    if (c.isNotBlank()) {
                        lanzouDao.demoteAll()
                        lanzouDao.upsert(
                            LanzouAccountEntity(
                                id = restoredId, cookie = c,
                                nickname = obj.optString("nickname"),
                                remark = remark,
                                isPrimary = true,
                                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                            )
                        ); count++
                    }
                }
                else -> {
                    // 兼容桌面端将视频平台（bilibili/xhs/pixiv/douyin/kuaishou/weibo/acfun）导出在 accounts 数组里的格式
                    val videoPlatform = VideoAccountStore.fromStorageKey(platform)
                    val cookie = obj.optString("cookie").ifBlank { obj.optString("payload") }
                    val ctxForVideo = resolveContext()
                    if (videoPlatform != null && cookie.isNotBlank() && ctxForVideo != null) {
                        runCatching {
                            VideoAccountStore.saveCookie(
                                context = ctxForVideo,
                                platform = videoPlatform,
                                cookie = cookie,
                                nickname = obj.optString("nickname").ifBlank { "${videoPlatform.displayName}账号" },
                                remark = remark,
                                addNew = false,
                                accountId = restoredId,
                                makePrimary = true,
                            )
                        }.onSuccess { count++ }
                    }
                }
            }
        }
        // 先恢复外置平台主账号，再恢复 extraAccounts 中的副账号，避免空库导入时副账号被误判为主账号覆盖
        val ctx = resolveContext()
        if (ctx != null) {
            val externalArr = root.optJSONArray("externalAccounts")
            if (externalArr != null) {
                val externalStore = ExternalAccountStore(ctx)
                for (i in 0 until externalArr.length()) {
                    val obj = externalArr.optJSONObject(i) ?: continue
                    val platform = obj.optString("platform").trim()
                    val payload = obj.optString("payload")
                    if (platform in EXTERNAL_PLATFORMS && payload.isNotBlank()) {
                        val nickname = obj.optString("nickname").ifBlank { "已登录账号" }
                        val remark = obj.optString("remark")
                        val restoredId = obj.optString("id").trim().ifBlank { null }
                        runCatching {
                            externalStore.saveAccount(
                                platform = platform,
                                nickname = nickname,
                                payload = payload,
                                addNew = false,
                                remark = remark,
                                accountId = restoredId,
                                makePrimary = true,
                            )
                            VideoAccountStore.fromStorageKey(platform)?.let { vp ->
                                VideoAccountStore.syncCookieToWebView(vp, payload)
                            }
                        }.onSuccess { count++ }
                    }
                }
            }
            val githubToken = root.optString("githubToken").trim()
            if (githubToken.isNotBlank()) {
                runCatching { GitHubTokenStore.setToken(ctx, githubToken) }
            }
        }
        // 恢复副账号（不覆盖主账号，保留原 id 并按凭证/主键去重）
        val extras = root.optJSONArray("extraAccounts")
        if (extras != null) {
            for (i in 0 until extras.length()) {
                val obj = extras.optJSONObject(i) ?: continue
                val platform = obj.optString("platform")
                val remark = obj.optString("remark")
                val updatedAt = obj.optLong("updatedAt", System.currentTimeMillis())
                val restoredId = obj.optString("id").trim().ifBlank { "$platform-${UUID.randomUUID().toString().take(8)}" }
                when (platform) {
                    "quark" -> {
                        val c = obj.optString("cookie")
                        val existing = runCatching { quarkDao.observeAll().first() }.getOrDefault(emptyList())
                        val sameId = existing.firstOrNull { it.id == restoredId }
                        if (c.isNotBlank() && sameId?.isPrimary != true && (sameId != null || existing.none { it.cookie == c })) {
                            quarkDao.upsert(QuarkAccountEntity(id = restoredId, cookie = c, nickname = obj.optString("nickname"), remark = remark, isPrimary = false, updatedAt = updatedAt))
                            count++
                        }
                    }
                    "uc" -> {
                        val c = obj.optString("cookie")
                        val existing = runCatching { ucDao.observeAll().first() }.getOrDefault(emptyList())
                        val sameId = existing.firstOrNull { it.id == restoredId }
                        if (c.isNotBlank() && sameId?.isPrimary != true && (sameId != null || existing.none { it.cookie == c })) {
                            ucDao.upsert(UCAccountEntity(id = restoredId, cookie = c, nickname = obj.optString("nickname"), remark = remark, isPrimary = false, updatedAt = updatedAt))
                            count++
                        }
                    }
                    "xunlei" -> {
                        val t = obj.optString("accessToken")
                        val existing = runCatching { xunleiDao.observeAll().first() }.getOrDefault(emptyList())
                        val sameId = existing.firstOrNull { it.id == restoredId }
                        if (t.isNotBlank() && sameId?.isPrimary != true && (sameId != null || existing.none { it.accessToken == t })) {
                            xunleiDao.upsert(XunleiAccountEntity(
                                id = restoredId, accessToken = t, refreshToken = obj.optString("refreshToken"),
                                deviceId = obj.optString("deviceId"), captchaToken = obj.optString("captchaToken"),
                                authType = obj.optString("authType"), nickname = obj.optString("nickname"),
                                remark = remark, isPrimary = false, updatedAt = updatedAt
                            ))
                            count++
                        }
                    }
                    "baidu" -> {
                        val c = obj.optString("cookie")
                        val existing = runCatching { baiduDao.observeAll().first() }.getOrDefault(emptyList())
                        val sameId = existing.firstOrNull { it.id == restoredId }
                        if (c.isNotBlank() && sameId?.isPrimary != true && (sameId != null || existing.none { it.cookie == c })) {
                            baiduDao.upsert(BaiduAccountEntity(id = restoredId, cookie = c, nickname = obj.optString("nickname"), remark = remark, isPrimary = false, updatedAt = updatedAt))
                            count++
                        }
                    }
                    "c139" -> {
                        val c = obj.optString("cookie")
                        val existing = runCatching { c139Dao.observeAll().first() }.getOrDefault(emptyList())
                        val sameId = existing.firstOrNull { it.id == restoredId }
                        if (c.isNotBlank() && sameId?.isPrimary != true && (sameId != null || existing.none { it.cookie == c })) {
                            c139Dao.upsert(C139AccountEntity(id = restoredId, cookie = c, authorization = obj.optString("authorization"), nickname = obj.optString("nickname"), remark = remark, isPrimary = false, updatedAt = updatedAt))
                            count++
                        }
                    }
                    "pan123" -> {
                        val t = obj.optString("accessToken")
                        val existing = runCatching { pan123Dao.observeAll().first() }.getOrDefault(emptyList())
                        val sameId = existing.firstOrNull { it.id == restoredId }
                        if (t.isNotBlank() && sameId?.isPrimary != true && (sameId != null || existing.none { it.accessToken == t })) {
                            pan123Dao.upsert(Pan123AccountEntity(id = restoredId, accessToken = t, account = obj.optString("account"), nickname = obj.optString("nickname"), remark = remark, isPrimary = false, updatedAt = updatedAt))
                            count++
                        }
                    }
                    "pan115" -> {
                        val c = obj.optString("cookie")
                        val existing = runCatching { pan115Dao.observeAll().first() }.getOrDefault(emptyList())
                        val sameId = existing.firstOrNull { it.id == restoredId }
                        if (c.isNotBlank() && sameId?.isPrimary != true && (sameId != null || existing.none { it.cookie == c })) {
                            pan115Dao.upsert(Pan115AccountEntity(id = restoredId, cookie = c, nickname = obj.optString("nickname"), remark = remark, isPrimary = false, updatedAt = updatedAt))
                            count++
                        }
                    }
                    "guangya" -> {
                        val t = obj.optString("accessToken")
                        val existing = runCatching { guangyaDao.observeAll().first() }.getOrDefault(emptyList())
                        val sameId = existing.firstOrNull { it.id == restoredId }
                        if (t.isNotBlank() && sameId?.isPrimary != true && (sameId != null || existing.none { it.accessToken == t })) {
                            guangyaDao.upsert(GuangYaAccountEntity(id = restoredId, accessToken = t, refreshToken = obj.optString("refreshToken"), deviceId = obj.optString("deviceId"), deviceSign = obj.optString("deviceSign"), account = obj.optString("account"), nickname = obj.optString("nickname"), remark = remark, isPrimary = false, updatedAt = updatedAt))
                            count++
                        }
                    }
                    "ilanzou" -> {
                        val t = obj.optString("appToken")
                        val existing = runCatching { ilanzouDao.observeAll().first() }.getOrDefault(emptyList())
                        val sameId = existing.firstOrNull { it.id == restoredId }
                        if (t.isNotBlank() && sameId?.isPrimary != true && (sameId != null || existing.none { it.appToken == t })) {
                            ilanzouDao.upsert(ILanzouAccountEntity(id = restoredId, appToken = t, uuid = obj.optString("uuid"), account = obj.optString("account"), password = obj.optString("password"), userId = obj.optString("userId"), nickname = obj.optString("nickname"), remark = remark, isPrimary = false, updatedAt = updatedAt))
                            count++
                        }
                    }
                    "lanzou" -> {
                        val c = obj.optString("cookie")
                        val existing = runCatching { lanzouDao.observeAll().first() }.getOrDefault(emptyList())
                        val sameId = existing.firstOrNull { it.id == restoredId }
                        if (c.isNotBlank() && sameId?.isPrimary != true && (sameId != null || existing.none { it.cookie == c })) {
                            lanzouDao.upsert(LanzouAccountEntity(id = restoredId, cookie = c, nickname = obj.optString("nickname"), remark = remark, isPrimary = false, updatedAt = updatedAt))
                            count++
                        }
                    }
                    else -> {
                        val ctxForExtra = resolveContext()
                        if (ctxForExtra != null && platform in EXTERNAL_PLATFORMS) {
                            val payload = obj.optString("payload")
                                .ifBlank { obj.optString("cookie") }
                                .ifBlank { obj.optString("secret") }
                            if (payload.isNotBlank()) {
                                val externalStore = ExternalAccountStore(ctxForExtra)
                                val existing = runCatching { externalStore.loadAll(platform) }.getOrDefault(emptyList())
                                val sameId = existing.firstOrNull { it.id == restoredId }
                                val samePayload = existing.any { it.payload == payload }
                                if (sameId?.isPrimary != true && (sameId != null || !samePayload)) {
                                    val nickname = obj.optString("nickname").ifBlank { "已登录账号" }
                                    runCatching {
                                        externalStore.saveAccount(
                                            platform = platform,
                                            nickname = nickname,
                                            payload = payload,
                                            addNew = true,
                                            remark = remark,
                                            accountId = restoredId,
                                            makePrimary = false,
                                        )
                                    }.onSuccess { count++ }
                                }
                            }
                        }
                    }
                }
            }
        }
        count
    }

    /**
     * 把备份内容保存到公共下载目录（Android 10+ 走 MediaStore 无需权限）。
     * @param encrypted true 时文件名为 .yunx（加密备份），否则 .json（明文）
     */
    suspend fun saveToDownloads(context: Context, content: String, encrypted: Boolean = false): Boolean =
        withContext(Dispatchers.IO) {
            runCatching {
                val fileName = if (encrypted) {
                    "yunget_auth_backup_${timestamp()}.yunget"
                } else {
                    "yunget_auth_backup_${timestamp()}.json"
                }
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    val values = ContentValues().apply {
                        put(MediaStore.Downloads.DISPLAY_NAME, fileName)
                        put(
                            MediaStore.Downloads.MIME_TYPE,
                            if (encrypted) "application/octet-stream" else "application/json"
                        )
                        put(MediaStore.Downloads.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS)
                    }
                    val uri: Uri = context.contentResolver
                        .insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
                        ?: return@runCatching false
                    context.contentResolver.openOutputStream(uri)?.use { out ->
                        out.write(content.toByteArray(Charsets.UTF_8))
                    } ?: return@runCatching false
                    true
                } else {
                    val dir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS)
                    if (!dir.exists()) dir.mkdirs()
                    val file = File(dir, fileName)
                    FileOutputStream(file).use { it.write(content.toByteArray(Charsets.UTF_8)) }
                    true
                }
            }.getOrDefault(false)
        }

    private fun timestamp(): String =
        SimpleDateFormat("yyyyMMdd_HHmmss", Locale.getDefault()).format(Date())
}
