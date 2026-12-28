/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
 * 本文件取自上游 YunX (https://github.com/CYQawa/YunX)
 * Copyright (C) 2026 CYQawa
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package com.yunget.app.data.network

import com.yunget.app.data.network.model.DownloadLink
import com.yunget.app.data.network.model.ShareFile
import com.yunget.app.data.network.model.ShareInfo
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.FormBody
import okhttp3.Headers
import okhttp3.HttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONArray
import org.json.JSONObject
import java.net.URI

/** 个人盘登录态参数（文档 §B1）。 */
data class LanzouLoginParams(val uid: String, val vei: String)

/** 文件夹分页参数（文档 §A7，兼容新版 uid/rep/up/ls 与带 ?file= 的接口路径）。 */
data class LanzouFolderParams(
    val lx: String,
    val fid: String,
    val t: String,
    val k: String,
    val uid: String = "",
    val rep: String = "0",
    val up: String = "1",
    val ls: String = "1",
    val ajaxPath: String = "/filemoreajax.php",
    val extraFields: Map<String, String> = emptyMap()
)

/** 分享页解析结果。 */
data class LanzouSharePage(
    val shareUrl: String,
    val baseUrl: String,
    val title: String,
    val isFolder: Boolean,
    val needsPwd: Boolean,
    val iframeUrl: String?,
    val fileId: String?,
    val folderParams: LanzouFolderParams?,
    val html: String,
    val singleFile: ShareFile?
)

/**
 * 蓝奏云 API 封装（文档 §3/§4）：
 * - 匿名分享：分享页 HTML → 同源 iframe → ajaxm/ajaxfile 取参数 → HEAD 探测直链 → 验证并下载；
 * - 个人盘：Cookie（ylogin + phpdisk_info）→ mydisk.php 取 uid/vei → doupload.php 系列 task。
 */
class LanzouApi(

    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() }
) {
    private val client get() = clientProvider()
    private val noRedirect get() = client.newBuilder().followRedirects(false).build()

    // 蓝奏可能返回 acw_sc__v2 的 JS 校验页（并下发 down_ip 等 Cookie）：
    // 按 host 记录 Cookie，遇到校验页时本地计算 Cookie 并重放一次（参考实现 wenxi lanzou.dart / lanzou_protocol.dart）。
    private val cookieJar = java.util.concurrent.ConcurrentHashMap<String, MutableMap<String, String>>()

    private fun hostOf(url: String): String = runCatching { URI(url).host }.getOrNull().orEmpty()

    private fun setCookie(host: String, name: String, value: String) {
        if (host.isBlank()) return
        cookieJar.getOrPut(host) { java.util.concurrent.ConcurrentHashMap() }[name] = value
    }

    private fun cookieHeader(host: String): String =
        cookieJar[host]?.entries?.joinToString("; ") { "${it.key}=${it.value}" } ?: ""

    /** 合并按域 Cookie 罐与调用方追加的 Cookie 串（如 down_ip=1）。 */
    private fun mergedCookie(host: String, extra: String?): String =
        listOfNotNull(
            cookieHeader(host).takeIf { it.isNotEmpty() },
            extra?.takeIf { it.isNotBlank() }
        ).joinToString("; ")

    // ---------- 个人盘（文档 §4） ----------

    /** B1：从 mydisk.php 提取 uid / vei。 */
    suspend fun fetchLoginParams(cookie: String): LanzouLoginParams? = withContext(Dispatchers.IO) {
        val request = Request.Builder()
            .url(LanzouConstants.MYDISK_FILES_URL)
            .header("Cookie", cookie)
            .header("User-Agent", LanzouConstants.WEB_UA)
            .header("Referer", LanzouConstants.MYDISK_URL)
            .header("Origin", LanzouConstants.ORIGIN)
            .get()
            .build()
        client.newCall(request).execute().use { resp ->
            if (!resp.isSuccessful) throw IllegalStateException("蓝奏登录态无效，请重新登录")
            val html = resp.body?.string().orEmpty()
            // 文件页里形如：url:'/doupload.php?uid=4133097', data:{ 'vei':'B1UHVFBWVQgFB1JWAFo=' }
            // uid 出现在 URL（uid=数字）；vei 带引号包裹、值为含 '=' 的 base64 —— 两者都要兼容。
            val uid = Regex("""uid['"]?\s*[=:]\s*['"]?(\d{1,20})""").find(html)?.groupValues?.get(1)
            val vei = Regex("""vei['"]?\s*[=:]\s*['"]?([A-Za-z0-9_\-+/=]{1,256})""").find(html)?.groupValues?.get(1)
            if (uid.isNullOrBlank() || vei.isNullOrBlank()) {
                throw IllegalStateException("蓝奏登录态无效，请重新登录")
            }
            LanzouLoginParams(uid, vei)
        }
    }

    /**
     * 原生账号密码登录（官网 accounts.woozooo.com）：
     * 1) POST /accounts.php（表单 task=uselogin / username / password / ref=pc.woozooo.com）；
     *    若返回 JS 人机校验页（`arg1` + acw_sc__v2）则计算 Cookie 后重试（最多 4 次）；
     * 2) 成功响应 `{zt:'1', msgs:<中转鉴权 URL>}` → GET msgs（带 Cookie、跟随跳转）下发登录 Cookie；
     * 3) 返回 `ylogin=..; ylogins=..; uag=..; phpdisk_info=..; lanzou_ifo=..`。
     * 失败抛 IllegalStateException（服务端 msg，如「密码错误」「用户名不正确」）。
     */
    suspend fun login(account: String, password: String): String = withContext(Dispatchers.IO) {
        val name = account.trim()
        if (name.isEmpty() || password.isEmpty()) throw IllegalStateException("请输入蓝奏云账号和密码")
        val jar = java.util.concurrent.ConcurrentHashMap<String, MutableMap<String, String>>()
        val loginClient = client.newBuilder()
            .followRedirects(true)
            .followSslRedirects(true)
            .cookieJar(object : CookieJar {
                override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
                    cookies.forEach { c ->
                        jar.getOrPut(url.host) { java.util.concurrent.ConcurrentHashMap() }[c.name] = c.value
                    }
                }

                override fun loadForRequest(url: HttpUrl): List<Cookie> =
                    jar[url.host]?.map { (k, v) ->
                        Cookie.Builder().domain(url.host).path("/").name(k).value(v).build()
                    } ?: emptyList()
            })
            .build()
        val headers = Headers.Builder()
            .add("User-Agent", LanzouConstants.WEB_UA)
            .add("Origin", LanzouConstants.ACCOUNTS_ORIGIN)
            .add("Referer", "${LanzouConstants.ACCOUNTS_ORIGIN}/accounts.php?action=login&ref=${LanzouConstants.LOGIN_REF}")
            .add("X-Requested-With", "XMLHttpRequest")
            .add("Accept", "application/json, text/javascript, */*; q=0.01")
            .build()
        fun postLogin(): String {
            val form = FormBody.Builder()
                .add("task", "uselogin")
                .add("username", name)
                .add("password", password)
                .add("ref", LanzouConstants.LOGIN_REF)
                .build()
            loginClient.newCall(
                Request.Builder().url(LanzouConstants.ACCOUNTS_URL).headers(headers).post(form).build()
            ).execute().use { return it.body?.string().orEmpty() }
        }

        var body = postLogin()
        var attempt = 0
        while (attempt < 4 && body.contains("arg1=") && !body.contains("\"zt\"")) {
            val arg1 = Regex("""arg1\s*=\s*'([0-9A-Fa-f]{40})'""").find(body)?.groupValues?.getOrNull(1)
                ?: break
            jar.getOrPut("accounts.woozooo.com") { java.util.concurrent.ConcurrentHashMap() }["acw_sc__v2"] = acwScV2(arg1)
            body = postLogin()
            attempt++
        }

        val json = runCatching { JSONObject(body) }.getOrElse {
            throw IllegalStateException("蓝奏云登录失败，请稍后重试")
        }
        if (json.optString("zt") != "1") {
            throw IllegalStateException(json.optString("msgs").ifBlank { "蓝奏云登录失败，请检查账号密码" })
        }
        val msgs = json.optString("msgs")
        if (msgs.isNotBlank()) {
            runCatching {
                loginClient.newCall(
                    Request.Builder().url(msgs).headers(
                        Headers.Builder()
                            .add("User-Agent", LanzouConstants.WEB_UA)
                            .add("Referer", "${LanzouConstants.ACCOUNTS_ORIGIN}/")
                            .build()
                    ).get().build()
                ).execute().use { it.body?.string() }
            }
            // 再访问一次文件页：获取/固定 PHPSESSID（vei 与该会话绑定，后续 doupload 需同一会话）
            runCatching {
                loginClient.newCall(
                    Request.Builder().url(LanzouConstants.MYDISK_FILES_URL).headers(
                        Headers.Builder()
                            .add("User-Agent", LanzouConstants.WEB_UA)
                            .add("Referer", LanzouConstants.MYDISK_URL)
                            .build()
                    ).get().build()
                ).execute().use { it.body?.string() }
            }
        }
        // 汇总 pc.woozooo.com 域下全部 Cookie（含 PHPSESSID），与网页登录得到的 Cookie 串等价
        val pc = jar["pc.woozooo.com"].orEmpty()
        val cookie = pc.entries.joinToString("; ") { "${it.key}=${it.value}" }
        if (!cookie.contains("ylogin") || !cookie.contains("phpdisk_info")) {
            throw IllegalStateException("蓝奏云登录未获取到有效凭据，请重试")
        }
        cookie
    }

    /**
     * 计算 JS 人机校验 Cookie `acw_sc__v2`（固定公开变换，仅字符串运算、不执行页面脚本）：
     * 页面给 40 位十六进制 `arg1`，按固定位置重排后与掩码逐字节异或。
     */
    private fun acwScV2(arg1: String): String {
        val pos = intArrayOf(
            15, 35, 29, 24, 33, 16, 1, 38, 10, 9, 19, 31, 40, 27, 22, 23, 25, 13, 6, 11,
            39, 18, 20, 8, 14, 21, 32, 26, 2, 30, 7, 4, 17, 5, 3, 28, 34, 37, 12, 36
        )
        val mask = "3000176000856006061501533003690027800375"
        val q = CharArray(pos.size)
        for (x in arg1.indices) {
            for (z in pos.indices) {
                if (pos[z] == x + 1) q[z] = arg1[x]
            }
        }
        val u = String(q)
        return buildString {
            var i = 0
            while (i + 2 <= u.length && i + 2 <= mask.length) {
                val a = u.substring(i, i + 2).toInt(16)
                val b = mask.substring(i, i + 2).toInt(16)
                append("%02x".format(a xor b))
                i += 2
            }
        }
    }

    /** 个人盘列目录：文件夹（task=47）+ 文件（task=5）合并。 */
    suspend fun listCloudFiles(cookie: String, uid: String, vei: String, folderId: String): List<ShareFile> =
        withContext(Dispatchers.IO) {
            val result = mutableListOf<ShareFile>()
            // 文件夹
            val folderJson = doupload(cookie, uid, vei, listOf("task" to "47", "folder_id" to folderId), allowEnd = true)
            folderJson.optJSONArray("text")?.let { arr ->
                for (i in 0 until arr.length()) {
                    val item = arr.optJSONObject(i) ?: continue
                    val id = firstNonBlank(item.optString("fol_id"), item.optString("id"))
                    if (id.isBlank()) continue
                    result.add(
                        ShareFile(
                            fid = LanzouConstants.FOLDER_PREFIX + id,
                            fname = firstNonBlank(item.optString("name"), item.optString("name_all")),
                            fsize = 0L,
                            isdir = true,
                            pdirFid = folderId,
                            fidToken = "",
                            modifyTime = item.optString("time")
                        )
                    )
                }
            }
            // 文件
            val seen = mutableSetOf<String>()
            var pg = 1
            while (pg <= LanzouConstants.MAX_FILE_PAGES) {
                val json = doupload(
                    cookie, uid, vei,
                    listOf("task" to "5", "folder_id" to folderId, "pg" to pg.toString()),
                    allowEnd = true
                )
                val arr = json.optJSONArray("text")
                if (arr == null || arr.length() == 0) break
                var added = 0
                for (i in 0 until arr.length()) {
                    val item = arr.optJSONObject(i) ?: continue
                    val id = item.optString("id")
                    if (id.isBlank() || !seen.add(id)) continue
                    result.add(
                        ShareFile(
                            fid = LanzouConstants.FILE_PREFIX + id,
                            fname = firstNonBlank(item.optString("name_all"), item.optString("name")),
                            fsize = parseDisplaySize(item.optString("size")),
                            isdir = false,
                            pdirFid = folderId,
                            fidToken = "",
                            modifyTime = item.optString("time")
                        )
                    )
                    added++
                }
                if (added == 0) throw IllegalStateException("蓝奏文件分页重复，请刷新后重试")
                pg++
            }
            result
        }

    /** B4：新建文件夹，返回新目录 id。 */
    suspend fun createFolder(cookie: String, uid: String, vei: String, parentId: String, name: String): String =
        withContext(Dispatchers.IO) {
            val json = doupload(
                cookie, uid, vei,
                listOf(
                    "task" to "2",
                    "parent_id" to parentId,
                    "folder_name" to name,
                    "folder_description" to ""
                )
            )
            val text = json.optString("text")
            if (!Regex("""^\d+$""").matches(text)) throw IllegalStateException("蓝奏未返回新文件夹信息")
            text
        }



    /**

     * B12：个人盘上传。蓝奏只有这一条上传通道——整个文件走一次 multipart POST，

     * **没有分片、没有秒传、没有预上传/合并**，所以大文件体验取决于网络稳定性。

     *

     * 成功判定看响应 `zt`：1 成功；4 请求频繁；9 登录过期。

     * 文件 id 取 `text[0].id`，与列表里的 `f:<id>` 前缀保持一致。

     */

    /** B5：重命名文件夹。 */
    suspend fun renameFolder(cookie: String, uid: String, vei: String, folderId: String, newName: String) =
        withContext(Dispatchers.IO) {
            doupload(
                cookie, uid, vei,
                listOf(
                    "task" to "4",
                    "folder_id" to folderId,
                    "folder_name" to newName,
                    "folder_description" to ""
                )
            )
        }

    /** B6：重命名文件。 */
    suspend fun renameFile(cookie: String, uid: String, vei: String, fileId: String, newName: String) =
        withContext(Dispatchers.IO) {
            doupload(
                cookie, uid, vei,
                listOf("task" to "46", "file_id" to fileId, "file_name" to newName, "type" to "2")
            )
        }

    /** B7：移动文件（逐个）。 */
    suspend fun moveFile(cookie: String, uid: String, vei: String, folderId: String, fileId: String) =
        withContext(Dispatchers.IO) {
            doupload(cookie, uid, vei, listOf("task" to "20", "folder_id" to folderId, "file_id" to fileId))
        }

    /** B8：删除文件夹。 */
    suspend fun deleteFolder(cookie: String, uid: String, vei: String, folderId: String) =
        withContext(Dispatchers.IO) {
            doupload(cookie, uid, vei, listOf("task" to "3", "folder_id" to folderId))
        }

    /** B9：删除文件。 */
    suspend fun deleteFile(cookie: String, uid: String, vei: String, fileId: String) =
        withContext(Dispatchers.IO) {
            doupload(cookie, uid, vei, listOf("task" to "6", "file_id" to fileId))
        }

    /** B10：获取文件分享链接。蓝奏 `onof=0` 表示已关闭提取码，此时 `pwd` 仍可能保留历史默认值，必须忽略。 */
    suspend fun createFileShare(cookie: String, uid: String, vei: String, fileId: String): ShareInfo =
        withContext(Dispatchers.IO) {
            val json = doupload(cookie, uid, vei, listOf("task" to "22", "file_id" to fileId))
            val info = json.optJSONObject("info") ?: throw IllegalStateException("蓝奏未返回分享链接")
            val pwdEnabled = !info.has("onof") || info.optString("onof").trim().let { it != "0" && !it.equals("false", ignoreCase = true) }
            val effectivePwd = if (pwdEnabled) info.optString("pwd") else ""
            buildShareInfo(info.optString("f_id"), info.optString("is_newd"), effectivePwd)
        }

    /** B11：获取文件夹分享链接。同样以 `onof` 判断是否开启提取码。 */
    suspend fun createFolderShare(cookie: String, uid: String, vei: String, folderId: String): ShareInfo =
        withContext(Dispatchers.IO) {
            val json = doupload(cookie, uid, vei, listOf("task" to "18", "file_id" to folderId))
            val info = json.optJSONObject("info") ?: throw IllegalStateException("蓝奏未返回分享链接")
            val pwdEnabled = !info.has("onof") || info.optString("onof").trim().let { it != "0" && !it.equals("false", ignoreCase = true) }
            val effectivePwd = if (pwdEnabled) info.optString("pwd") else ""
            buildShareInfo(info.optString("new_url"), info.optString("is_newd"), effectivePwd)
        }

    // ---------- 匿名分享（文档 §3） ----------

    /** A1/A2：获取分享页并解析（文件夹分享 / 文件分享）。 */
    suspend fun resolveShare(shareUrl: String, pwd: String?): LanzouSharePage = withContext(Dispatchers.IO) {
        val normalized = LanzouConstants.normalizeShareUrl(shareUrl)
        var (effectiveUrl, html) = fetchPageWithFinalUrl(normalized)
        if (isExpiredOrMissingSharePage(html)) {
            throw IllegalStateException("该蓝奏分享链接已失效或文件已被取消分享")
        }
        // 带提取码却在密码页：先把码提交给分享页解锁（否则后面拿到的参数来自密码页，
        // 分页/取链全都会失败）。解锁失败就按原样继续，让上层给出准确报错。
        if (!pwd.isNullOrBlank() && isLockedSharePage(html)) {
            unlockSharePage(effectiveUrl, pwd)?.let { html = it }
            if (isExpiredOrMissingSharePage(html)) {
                throw IllegalStateException("该蓝奏分享链接已失效或文件已被取消分享")
            }
        }
        val uri = URI(effectiveUrl)
        val origin = "${uri.scheme}://${uri.host}"
        var title = extractTitle(html)
        var needsPwd = isLockedSharePage(html)
        // 文件夹判定：除了页面里的分页标记，还要看分享 id 的前缀 ——
        // 蓝奏的文件夹分享 id 以 `b` 开头，单文件分享以 `i` 开头。
        // 新版文件夹页面上没有 `filemoreajax` 这些旧标记，只靠 HTML 会被误判成单文件，
        // 于是列表直接返回空（实测 2026-10-29：/b0cmny2aj 解析出标题但 0 项）。
        val shareKey = uri.path.trim('/').substringAfterLast('/')
        val isFolder = html.contains("filemoreajax") || html.contains("class=\"filemore\"") ||
            html.contains("file_more") || shareKey.startsWith("b")
        val iframeUrl = Regex("""<iframe[^>]+src=["']([^"']+)["']""").find(html)?.groupValues?.get(1)
            ?.let { absolutize(origin, it) }
        val fileId = Regex("""(?:ajaxm|ajaxfile)\.php\?file=(\d+)""").find(html)?.groupValues?.get(1)
            ?: Regex("""name=["']file["']\s+value=["'](\d+)["']""").find(html)?.groupValues?.get(1)
            ?: Regex("""file=(\d+)""").find(html)?.groupValues?.get(1)
        val folderParams = if (isFolder) {
            // 分页参数在新版页面里是对象字面量（`'t':1666…, 'k':'5e30…'`，且含 uid/rep/up/ls），旧版是变量 ——
            // folderParamsOf 两种都认；fid 缺失时才退回分享 key。
            folderParamsOf(html, uri.path.substringAfterLast('/'))
        } else null
        val shareId = uri.path.trim('/').substringAfterLast('/').ifBlank { uri.path.trim('/') }
        // 单文件分享的展示大小：页面文本「文件大小：1.5 M」（参考 wenxi LanzouPage.displaySize）
        var displaySize = Regex("""(?:文件大小|大小)\s*[:：]\s*([\d.]+)\s*([KMGT]?)(?:i?B)?""", RegexOption.IGNORE_CASE)
            .find(html)?.let { parseDisplaySize("${it.groupValues[1]} ${it.groupValues[2]}") } ?: 0L
        var singleFile = if (!isFolder) {
            ShareFile(
                fid = shareId,
                fname = title,
                fsize = displaySize,
                isdir = false,
                pdirFid = "",
                fidToken = ""
            )
        } else null
        // 新版加密单文件页面 POST 表单往往不解锁 HTML（仍停在密码页，导致文件大小 0KB 且错码不被拦截）。
        // 携带提取码时立即走一次 ajaxm/ajaxfile 验证提取码并补全真实文件名与大小。
        if (!isFolder && needsPwd && !pwd.isNullOrBlank() && singleFile != null) {
            val prelim = LanzouSharePage(
                shareUrl = effectiveUrl,
                baseUrl = origin,
                title = title.ifBlank { "蓝奏分享" },
                isFolder = false,
                needsPwd = true,
                iframeUrl = iframeUrl,
                fileId = fileId,
                folderParams = null,
                html = html,
                singleFile = singleFile
            )
            val probed = runCatching { getShareDownloadLink(prelim, singleFile, pwd) }
            probed.onSuccess { link ->
                if (link.filename.isNotBlank()) title = link.filename
                if (link.size > 0L) displaySize = link.size
                singleFile = singleFile!!.copy(
                    fname = title.ifBlank { singleFile!!.fname },
                    fsize = displaySize
                )
                needsPwd = false
            }.onFailure { err ->
                val msg = err.message.orEmpty()
                if (msg.contains("提取码") || msg.contains("密码") || msg.contains("失效") ||
                    msg.contains("不存在") || msg.contains("取消") || msg.contains("删除")
                ) {
                    throw err
                }
            }
        }
        LanzouLog.note("解析结果: key=$shareKey folder=$isFolder needsPwd=$needsPwd size=$displaySize iframe=${iframeUrl != null}")
        LanzouSharePage(
            shareUrl = effectiveUrl,
            baseUrl = origin,
            title = title.ifBlank { "蓝奏分享" },
            isFolder = isFolder,
            needsPwd = needsPwd,
            iframeUrl = iframeUrl,
            fileId = fileId,
            folderParams = folderParams,
            html = html,
            singleFile = singleFile
        )
    }

    internal fun isExpiredOrMissingSharePage(html: String): Boolean =
        html.contains("文件取消分享了") ||
            html.contains("来晚啦") ||
            html.contains("该链接已失效") ||
            html.contains("文件不存在") ||
            html.contains("分享已取消")

    /** A7：文件夹分页列表。`dirFid` 不是根目录时，先把这个子目录当成一个分享页取回来。 */
    suspend fun listShareFolder(page: LanzouSharePage, pwd: String?, dirFid: String): List<ShareFile> =
        withContext(Dispatchers.IO) {
            val root = dirFid.isBlank() || dirFid == LanzouConstants.ROOT_FOLDER_ID
            // 子目录不在 filemoreajax 的返回里，它自己也是一个页面（GET {host}/{folderKey}），
            // 分页参数得从那个页面重新解析一份。以前这里忽略 dirFid、永远拿根目录的参数去请求，
            // 于是点进子目录只会再看到根目录的内容（或者报「分页重复」）。
            val (effectiveReferer, baseHtml) = if (root) {
                page.shareUrl to page.html
            } else {
                val key = dirFid.removePrefix(LanzouConstants.FOLDER_PREFIX).trim()
                fetchPageWithFinalUrl("${page.baseUrl}/$key")
            }
            val effectiveOrigin = runCatching { URI(effectiveReferer) }.getOrNull()
                ?.let { "${it.scheme}://${it.host}" } ?: page.baseUrl
            val params = (if (root) page.folderParams ?: folderParamsOf(baseHtml, "") else folderParamsOf(baseHtml, ""))
                ?: throw IllegalStateException("蓝奏分享分页异常，请重试")
            val ajaxEndpoint = absolutize(effectiveOrigin, params.ajaxPath)
            val all = mutableListOf<ShareFile>()
            // 子目录要先列出来：它们只在页面 HTML 上，不在分页结果里
            all += parseSubFolders(baseHtml)
            val seen = all.map { it.fid }.toMutableSet()
            // 分页请求实际要带的提取码。
            //
            // 【为什么要可变、且允许置空】分享页在浏览器里输过密码之后，服务端已经用 Cookie
            // 记住了解锁状态；此时 filemoreajax 再收到 pwd 反而返回 zt=3（密码错误）。
            // 实测受害者是"个人网盘 → 文件夹 → 下载文件夹"：这条链路的分享是自己刚创建的，
            // 用户根本没有输入过什么提取码，却弹出「蓝奏提取码错误，请检查后重新解析」。
            // 现在遇到 zt=3 先用空提取码重试一次，多数情况就正常了。
            var pwdToSend = pwd.orEmpty()
            val hadUserPwd = !pwd.isNullOrBlank()
            var rateLimitRetries = 0
            var pg = 1
            while (pg <= LanzouConstants.MAX_FOLDER_PAGES) {
                var attempt = 0
                var json: JSONObject? = null
                while (attempt <= 2) {
                    json = try {
                        val reqFields = buildList {
                            add("lx" to params.lx)
                            add("fid" to params.fid)
                            if (params.uid.isNotBlank()) add("uid" to params.uid)
                            add("pg" to pg.toString())
                            add("rep" to params.rep)
                            add("t" to params.t)
                            add("k" to params.k)
                            add("up" to params.up)
                            add("ls" to params.ls)
                            add("pwd" to pwdToSend)
                            val standard = setOf("lx", "fid", "uid", "pg", "rep", "t", "k", "up", "ls", "pwd")
                            params.extraFields.forEach { (ek, ev) ->
                                if (ek !in standard) add(ek to ev)
                            }
                        }
                        formPost(
                            url = ajaxEndpoint,
                            fields = reqFields,
                            referer = effectiveReferer,
                            origin = effectiveOrigin,
                            cookie = null
                        )
                    } catch (e: Exception) {
                        attempt++
                        if (attempt > 2) throw IllegalStateException("蓝奏请求过于频繁，请稍后再试")
                        delay(300)
                        null
                    }
                    if (json != null) break
                }

                val body = json ?: break

                val zt = body.optInt("zt", 0)

                // 决策抽成纯函数（folderPageAction）：这些组合是用户实际踩到的那几种，

                // 放在 HTTP 循环里既难读也难测。这里只负责把决策落成动作。

                when (folderPageAction(zt, firstPageDone = pg > 1, pwdPresent = pwdToSend.isNotEmpty())) {

                    FolderPageAction.NEXT -> {}

                    FolderPageAction.DONE -> {

                        if (zt == 2) return@withContext all

                        break

                    }

                    FolderPageAction.RETRY_WITHOUT_PWD -> {

                        // 已解锁的分享再带提取码会被判"密码错误"（见 pwdToSend 的说明）。

                        pwdToSend = ""

                        continue

                    }

                    FolderPageAction.RETRY_LATER -> {

                        rateLimitRetries++

                        if (rateLimitRetries > 2) throw IllegalStateException("蓝奏请求过于频繁，请稍后再试")

                        delay(800)

                    }

                    FolderPageAction.FAIL_PWD -> {
                        val msg = if (hadUserPwd) {
                            "蓝奏提取码错误，请检查后重新解析"
                        } else {
                            val serverInfo = body.optString("info").trim()
                            if (serverInfo.isNotBlank() && !serverInfo.contains("密码") && !serverInfo.contains("提取码")) {
                                serverInfo
                            } else {
                                "该分享需要提取码，请填写后重试"
                            }
                        }
                        throw IllegalStateException(msg)
                    }

                    FolderPageAction.FAIL_BUSY ->

                        throw IllegalStateException("蓝奏请求过于频繁，请稍后再试")

                    FolderPageAction.FAIL_OTHER ->

                        throw IllegalStateException("蓝奏解析失败，请确认分享链接和提取码后重试")

                }



                LanzouLog.note("分页 pg=$pg zt=$zt 项目=${body.optJSONArray("text")?.length() ?: -1} 子目录=${all.size}")
                val arr = body.optJSONArray("text")
                if (arr == null || arr.length() == 0) break
                var added = 0
                for (i in 0 until arr.length()) {
                    val item = arr.optJSONObject(i) ?: continue
                    val id = item.optString("id")
                    if (id.isBlank() || !seen.add(id)) continue
                    all.add(
                        ShareFile(
                            fid = id,
                            fname = firstNonBlank(item.optString("name_all"), item.optString("name")),
                            fsize = parseDisplaySize(item.optString("size")),
                            isdir = false,
                            pdirFid = "",
                            fidToken = "",
                            modifyTime = item.optString("time")
                        )
                    )
                    added++
                }
                if (added == 0) throw IllegalStateException("蓝奏分页重复，请重新打开目录")
                pg++
            }
            all
        }

    /**
     * 文件夹分享里的文件，取链前必须先打**它自己的页面**（`{host}/{文件key}`）—— 分享页是目录页，
     * 上面没有任何下载参数。单文件分享的分享页本身就是那个文件的页面，不需要额外请求（返回 null）。
     */
    internal fun downloadPageUrlFor(page: LanzouSharePage, file: ShareFile): String? {
        if (!page.isFolder) return null
        val key = file.fid.removePrefix(LanzouConstants.FILE_PREFIX).trim()
        return if (key.isBlank()) null else "${page.baseUrl}/$key"
    }

    /**
     * A2-A6：获取分享文件下载直链（匿名）。
     *
     * 两条容易踩空的路，这里都按协议走对了：
     *  1. **文件夹分享里的文件**：分享页是目录页，上面没有任何下载参数；参数在**这个文件自己的
     *     页面**上（`{host}/{文件key}`）。以前直接拿目录页去找 sign，必然报「缺少下载参数」。
     *  2. **参数名不固定**：新版页面把参数写成一个对象（`data: {'action':'downprocess','sign':wp_sign}`），
     *     值还是**变量名**。所以不能硬编码 `wp_sign`/`sign`/`ajaxdata` 去抓，要把对象整体解析、
     *     再逐个回查变量（做法与 alist 的 htmlJsonToMap 一致）。
     */
    suspend fun getShareDownloadLink(page: LanzouSharePage, file: ShareFile, pwd: String?): DownloadLink =
        withContext(Dispatchers.IO) {
            val origin = page.baseUrl
            val withPwd = !pwd.isNullOrBlank()

            // ① 定位「这个文件自己的页面」
            val childPageUrl = downloadPageUrlFor(page, file)
            var entryHtml = childPageUrl?.let { fetchPageFollowingLanzou(it) } ?: page.html
            val entryUrl = childPageUrl ?: page.shareUrl
            if (withPwd && isLockedSharePage(entryHtml)) {
                unlockSharePage(entryUrl, pwd!!)?.let { entryHtml = it }
            }
            LanzouLog.note(
                if (childPageUrl != null) "取链：文件页 $origin${URI(childPageUrl).path.orEmpty()}（文件夹分享）"
                else "取链：分享页 ${URI(entryUrl).path.orEmpty()}（单文件分享）"
            )

            // ② 下载参数在同源 iframe 里（单文件分享的 iframe 解析阶段就记下了；子文件页面现场认）
            var html = entryHtml
            val iframe = if (childPageUrl != null) iframeSrc(entryHtml, origin) else page.iframeUrl
            if (iframe != null) {
                val iframeHost = runCatching { URI(iframe).host }.getOrNull()
                val entryHost = runCatching { URI(entryUrl).host }.getOrNull()
                if (iframeHost != null && entryHost != null && iframeHost.equals(entryHost, ignoreCase = true)) {
                    html = fetchPage(iframe, entryUrl, null)
                } else if (iframeHost != null && entryHost != null) {
                    throw IllegalStateException("蓝奏下载页面地址异常，请检查分享链接")
                }
            }

            // ③ 文件 id 与下载接口地址
            val fileId = Regex("""(?:ajaxm|ajaxfile)\.php\?file=(\d+)""").find(html)?.groupValues?.get(1)
                ?: Regex("""(?i)\b(?:f_id|fid)\s*=\s*['"]?(\d+)['"]?""").find(html)?.groupValues?.get(1)
                ?: Regex("""file=(\d+)""").find(html)?.groupValues?.get(1)
                ?: page.fileId
            val ajaxUrl = resolveAjaxUrl(html, origin, fileId.orEmpty(), withPwd)

            // ④ 组装表单：优先页面自己写的参数对象；页面没写就回退到旧版的固定变量名
            // 若已直接进入无密码下载 iframe，则页面本身不需要提交提取码 p（避免个人盘残留历史 pwd 被误拒为密码错误）。
            val sendPwd = withPwd && iframe == null
            val fields = mutableListOf<Pair<String, String>>()
            val declared = listOf(stripNotes(html), html).firstNotNullOfOrNull { dataObject(it) }
            if (declared != null) {
                // 带提取码时必须**覆盖**页面对象里的 p 和 kd。
                //
                // 页面对象（data:{action,sign,kd,p}）在“需要提取码”的分享里也会出现，
                // 但它的 p 是空占位、kd 是 0（未解锁）。旧写法是“页面里有 p 就不覆盖”，
                // 于是我们把空值原样提交，服务端如实回答 zt=0 密码错误 ——
                // 而用户明明填对了码。实测（2026-10-29，i0zxZ3d30m8f / fosv）就是这一支。
                val overrides = if (sendPwd) setOf("p", "kd") else emptySet()
                declared.forEach { (k, v) -> if (k !in overrides) fields += k to v }
                if (sendPwd) {
                    fields += "p" to pwd!!
                    fields += "kd" to "1"
                }
            } else {
                val sign = jsParam(html, "wp_sign") ?: jsParam(html, "sign") ?: inputValue(html, "sign")
                    ?: throw IllegalStateException("蓝奏分享页缺少下载参数，请重新解析")
                fields += "action" to "downprocess"
                fields += "sign" to sign
                if (sendPwd) {
                    fields += "p" to pwd!!
                    fields += "kd" to "1"
                } else {
                    // 旧版无密码协议：websignkey/signs 用 ajaxdata，websign 空，kd 用 kdns
                    val key = jsParam(html, "ajaxdata") ?: jsParam(html, "websignkey")
                        ?: inputValue(html, "websignkey") ?: ""
                    fields += "signs" to (jsParam(html, "signs") ?: key)
                    fields += "websignkey" to key
                    fields += "websign" to (jsParam(html, "websign") ?: "")
                    fields += "kd" to (jsParam(html, "kdns") ?: "1")
                    fields += "ves" to "1"
                }
            }

            val ajaxJson = formPost(ajaxUrl, fields, iframe ?: entryUrl, origin, null)
            LanzouLog.note(
                "取链响应 zt=${ajaxJson.optInt("zt", -1)} inf=${ajaxJson.optString("inf").take(40)} " +
                    "字段=${fields.joinToString(",") { it.first }} withPwd=$sendPwd"
            )
            LanzouLog.note(
                "取链：提交 ${URI(ajaxUrl).path.orEmpty()}（${if (declared != null) "参数取自页面对象 ${declared.size} 项" else "参数取自固定变量名"}）"
            )
            validateAjax(ajaxJson, sentPwd = sendPwd)
            val dom = ajaxJson.optString("dom")
            val rel = ajaxJson.optString("url")
            if (dom.isBlank() || rel.isBlank() || rel.startsWith("/") || rel.contains("://")) {
                throw IllegalStateException("蓝奏解析失败，请确认分享链接和提取码后重试")
            }
            val domOrigin = runCatching { URI(dom) }.getOrNull()
                ?: throw IllegalStateException("蓝奏解析失败，请确认分享链接和提取码后重试")
            val jump = "${domOrigin.scheme}://${domOrigin.host}/file/$rel"
            val (finalUrl, size, probedName) = probeAndVerify(jump, origin)
            val resolvedName = pickBestLanzouFileName(
                file.fname,
                probedName,
                ajaxJson.optString("inf"),
                extractTitle(entryHtml),
            )
            DownloadLink(
                fid = file.fid,
                filename = resolvedName,
                downloadUrl = finalUrl,
                size = size
            )
        }

    // ---------- 个人盘下载 ----------

    /**
     * 个人盘文件下载：蓝奏云文档未提供个人盘直链接口，这里按官方能力组合实现 ——
     * 先用 task=22 生成该文件的分享链接，再走匿名分享的下载链路取直链。
     */
    suspend fun getPersonalDownloadLink(
        cookie: String,
        uid: String,
        vei: String,
        fileId: String,
        fileName: String
    ): DownloadLink = withContext(Dispatchers.IO) {
        val info = createFileShare(cookie, uid, vei, fileId)
        LanzouLog.note(
            "个人盘取链：已生成分享 ${runCatching { URI(info.shareUrl).path }.getOrNull().orEmpty()}" +
                if (info.passcode.isNotBlank()) "（带提取码）" else "（无提取码）"
        )
        val page = resolveShare(info.shareUrl, info.passcode)
        val file = page.singleFile
            ?: ShareFile(fid = page.shareUrl, fname = fileName, fsize = 0L, isdir = false, pdirFid = "", fidToken = "")
        getShareDownloadLink(page, file, info.passcode)
    }

    // ---------- 内部 ----------

    /**
     * 「这一步是不是已经走过」的判据。
     *
     * **不能只按 URL 去重**：命中 acw_sc__v2 人机校验页时，做法是算出 Cookie 后**重放同一个地址**
     * —— 那是设计好的第二次请求，不是循环。原来这里只记 URL，于是那次重放必然被判成
     * 「循环跳转」，这条路根本走不通（真正的 A→B→A 循环它倒是也能抓到，所以一直没被发现）。
     *
     * 现在连着当时**发出去的 Cookie** 一起记：Cookie 变了就是一次新尝试，没变才是真循环。
     */
    internal class HopGuard {
        private val seen = mutableSetOf<String>()

        /** @return true 表示这一步可以走；false 表示同一个地址带着同一份 Cookie 又回来了 = 循环。 */
        fun enter(url: String, cookie: String): Boolean = seen.add("$url|$cookie")
    }

    private fun probeAndVerify(jump: String, shareOrigin: String): Triple<String, Long, String?> {
        var url = jump
        // 下载节点要求注入 down_ip=1 Cookie（文档 §A4）
        setCookie(hostOf(jump), "down_ip", "1")
        var confirmedHosts = mutableSetOf<String>()
        val challenges = mutableSetOf<String>()
        val guard = HopGuard()
        var detectedName: String? = null
        repeat(8) {
            val uri = runCatching { URI(url) }.getOrNull()
                ?: throw IllegalStateException("蓝奏下载地址暂时不可用，请稍后重试")
            val host = uri.host ?: throw IllegalStateException("蓝奏下载地址暂时不可用，请稍后重试")
            extractFilenameFromUrl(url)?.let { if (detectedName == null) detectedName = it }
            val cookie = mergedCookie(host, LanzouConstants.DOWN_IP_COOKIE)
            if (!guard.enter(url, cookie)) throw IllegalStateException("蓝奏下载地址循环跳转，请重新解析")
            val response = headRequest(url, shareOrigin)
            response.fileName?.let { detectedName = it }
            LanzouLog.hop(host, uri.path.orEmpty(), response.code, url == jump)
            when {
                response.code in 300..399 -> {
                    val loc = response.location ?: throw IllegalStateException("蓝奏下载地址暂时不可用，请稍后重试")
                    url = absolutize("${uri.scheme}://${uri.host}", loc)
                    extractFilenameFromUrl(url)?.let { detectedName = it }
                    response.close()
                }
                response.code == 200 || response.code == 206 -> {
                    val size = response.size
                    val contentType = response.contentType.orEmpty()
                    val isHtml = contentType.contains("text/html")
                    response.close()
                    if (isHtml) {
                        val body = httpGetText(url, shareOrigin)
                        // 下载节点可能先返回 acw_sc__v2 人机校验页：计算 Cookie 后重放
                        val challenge = lanzouChallengeCookie(body)
                        if (challenge != null) {
                            if (!challenges.add(host)) throw IllegalStateException("蓝奏需要进一步验证，请在分享页完成验证后重试")
                            LanzouLog.note("命中 acw_sc__v2 校验页，已算出 Cookie，重放 $host${uri.path.orEmpty()}")
                            setCookie(host, "acw_sc__v2", challenge)
                            return@repeat
                        }
                        if (body.contains("验证并下载")) {
                            if (confirmedHosts.add(host)) {
                                LanzouLog.note("下载节点要求「验证并下载」，提交验证 $host${uri.path.orEmpty()}")
                                val verified = submitVerify(url, body, shareOrigin)
                                if (verified != null) {
                                    url = verified
                                    return@repeat
                                }
                            }
                            throw IllegalStateException("蓝奏需要进一步验证，请在分享页完成验证后重试")
                        }
                        throw IllegalStateException("蓝奏返回的是验证页面，未创建下载任务，请在分享页完成验证后重试")
                    }
                    // HEAD 未给大小或缺少 content-type：回退 GET Range
                    if (size <= 0) {
                        val fallback = rangeProbe(url, shareOrigin)
                        val finalName = detectedName ?: fallback.third ?: extractFilenameFromUrl(url)
                        if (fallback.second > 0) return Triple(url, fallback.second, finalName)
                    }
                    return Triple(url, size, detectedName ?: extractFilenameFromUrl(url))
                }
                response.code == 403 || response.code == 404 || response.code == 410 -> {
                    response.close()
                    throw IllegalStateException("蓝奏下载地址已失效，请稍后重新解析")
                }
                response.code == 429 -> {
                    response.close()
                    throw IllegalStateException("蓝奏下载请求过于频繁，请稍后再试")
                }
                else -> {
                    response.close()
                    val fallback = rangeProbe(url, shareOrigin)
                    val finalName = detectedName ?: fallback.third ?: extractFilenameFromUrl(url)
                    if (fallback.second > 0) return Triple(url, fallback.second, finalName)
                    throw IllegalStateException("蓝奏下载地址暂时不可用，请稍后重试")
                }
            }
        }
        throw IllegalStateException("蓝奏下载地址暂时不可用，请稍后重试")
    }

    /** A6：提交「验证并下载」，返回新的直链 URL 或 null。 */
    private fun submitVerify(nodeUrl: String, html: String, shareOrigin: String): String? {
        val uri = runCatching { URI(nodeUrl) }.getOrNull() ?: return null
        // 新版确认页：data : { 'file':'<base64>','el':el,'sign':'<base64>' }
        val dataMatch = Regex("""data\s*:\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""", RegexOption.DOT_MATCHES_ALL)
            .findAll(html)
            .map { it.groupValues[1] }
            .firstOrNull { it.contains("'file'") || it.contains("\"file\"") }
        val file = dataMatch?.let { Regex("""['"]?file['"]?\s*:\s*['"]([^'"]+)['"]""").find(it)?.groupValues?.get(1) }
            ?: Regex("""name=["']file["'][^>]*value=["']([^"']+)["']""").find(html)?.groupValues?.get(1)
            ?: return null
        val sign = dataMatch?.let { Regex("""['"]?sign['"]?\s*:\s*['"]([^'"]+)['"]""").find(it)?.groupValues?.get(1) }
            ?: jsVar(html, "sign") ?: inputValue(html, "sign")
            ?: return null
        // 节点页面 2 秒后才显示按钮，需等同样时长再提交
        Thread.sleep(2000)
        val ajaxUrl = runCatching { uri.resolve("ajax.php").toString() }
            .getOrDefault("${uri.scheme}://${uri.host}/ajax.php")
        val json = runCatching {
            formPost(
                ajaxUrl,
                listOf("file" to file, "el" to "2", "sign" to sign),
                nodeUrl,
                "${uri.scheme}://${uri.host}",
                null
            )
        }.getOrNull() ?: throw IllegalStateException("蓝奏下载验证服务暂时不可用，请稍后重试")
        val zt = json.optInt("zt", 0)
        val url = json.optString("url")
        if (zt != 1 || url.isBlank()) {
            // zt!=1 时 url 字段承载错误文案（如「验证码错误」）
            throw IllegalStateException(url.ifBlank { "蓝奏需要进一步验证，请在分享页完成验证后重试" })
        }
        if (url == "?SignError") throw IllegalStateException("蓝奏下载验证已过期，请重新解析")
        return url
    }

    private class HeadResult(
        val code: Int,
        val location: String?,
        val size: Long,
        val contentType: String?,
        val fileName: String?,
        private val closeAction: () -> Unit
    ) {
        fun close() = closeAction.invoke()
    }

    private fun headRequest(url: String, shareOrigin: String): HeadResult {
        val request = Request.Builder()
            .url(url)
            .header("User-Agent", LanzouConstants.WEB_UA)
            .header("Referer", "$shareOrigin/")
            .apply {
                val c = mergedCookie(hostOf(url), LanzouConstants.DOWN_IP_COOKIE)
                if (c.isNotEmpty()) header("Cookie", c)
            }
            .head()
            .build()
        val response = noRedirect.newCall(request).execute()
        val cr = response.header("Content-Range")
        val size = when {
            cr != null -> cr.substringAfterLast('/').toLongOrNull() ?: 0L
            response.code == 200 -> response.header("Content-Length")?.toLongOrNull() ?: 0L
            else -> 0L
        }
        val cdName = extractFilenameFromContentDisposition(response.header("Content-Disposition"))
        return HeadResult(
            code = response.code,
            location = response.header("Location"),
            size = size,
            contentType = response.header("Content-Type"),
            fileName = cdName,
            closeAction = { response.close() }
        )
    }

    private fun rangeProbe(url: String, shareOrigin: String): Triple<String, Long, String?> {
        val request = Request.Builder()
            .url(url)
            .header("User-Agent", LanzouConstants.WEB_UA)
            .header("Referer", "$shareOrigin/")
            .apply {
                val c = mergedCookie(hostOf(url), LanzouConstants.DOWN_IP_COOKIE)
                if (c.isNotEmpty()) header("Cookie", c)
            }
            .header("Range", "bytes=0-8191")
            .get()
            .build()
        noRedirect.newCall(request).execute().use { resp ->
            val cr = resp.header("Content-Range")
            val size = if (cr != null) cr.substringAfterLast('/').toLongOrNull() ?: 0L else 0L
            val cdName = extractFilenameFromContentDisposition(resp.header("Content-Disposition"))
            resp.body?.close()
            return Triple(url, size, cdName)
        }
    }

    private fun httpGetText(url: String, referer: String?): String {
        val request = Request.Builder()
            .url(url)
            .header("User-Agent", LanzouConstants.WEB_UA)
            .apply { if (referer != null) header("Referer", referer) }
            .apply {
                val c = mergedCookie(hostOf(url), LanzouConstants.DOWN_IP_COOKIE)
                if (c.isNotEmpty()) header("Cookie", c)
            }
            .get()
            .build()
        client.newCall(request).execute().use { resp ->
            return resp.body?.string().orEmpty()
        }
    }

    /** 页面是否停在"请输入提取码"的表单上。 */
    internal fun isLockedSharePage(html: String): Boolean =
        html.contains("请输入密码") || html.contains("id=\"pwbox\"") ||
            html.contains("input_password") || html.contains("密码不正确")

    /** 记录 `Set-Cookie: name=value; Path=/...` 里的 name/value。 */
    private fun captureSetCookie(host: String, header: String) {
        val pair = header.substringBefore(';').trim()
        val name = pair.substringBefore('=', "").trim()
        val value = pair.substringAfter('=', "").trim()
        if (name.isNotEmpty() && value.isNotEmpty()) setCookie(host, name, value)
    }

    /**
     * 用提取码解锁分享页，返回解锁后的 HTML；没解开返回 null。
     *
     * 为什么不能只靠取链接口的 p 字段：浏览器是先把提取码**提交给分享页**，
     * 服务端用会话记住"已解锁"，再取链。个人盘"先建分享再取链"这条路径上，
     * 跳过提交这一步时服务端会回「请输入密码」，而我们把它翻译成了"提取码错误"。
     * 这里照浏览器的做法走一遍：POST pwd → 逐跳跟随重定向 → 回收 Set-Cookie。
     */
    private fun unlockSharePage(shareUrl: String, pwd: String): String? {
        var current = shareUrl
        val body = FormBody.Builder().add("pwd", pwd).build()
        repeat(4) {
            val host = hostOf(current)
            val origin = runCatching { URI(current) }.getOrNull()?.let { "${it.scheme}://${it.host}" }.orEmpty()
            val request = Request.Builder()
                .url(current)
                .header("User-Agent", LanzouConstants.WEB_UA)
                .header("Referer", shareUrl)
                .apply { if (origin.isNotEmpty()) header("Origin", origin) }
                .apply { val c = cookieHeader(host); if (c.isNotEmpty()) header("Cookie", c) }
                .post(body)
                .build()
            noRedirect.newCall(request).execute().use { resp ->
                resp.headers("Set-Cookie").forEach { captureSetCookie(host, it) }
                if (resp.code in 300..399) {
                    val loc = resp.header("Location") ?: return null
                    current = absolutize(current, loc)
                    return@use
                }
                val html = resp.body?.string().orEmpty()
                return if (isLockedSharePage(html)) null else html
            }
        }
        return null
    }

    private fun fetchPageFollowingLanzou(url: String): String = fetchPageWithFinalUrl(url).second

    private fun fetchPageWithFinalUrl(url: String): Pair<String, String> {
        var current = url
        val challenged = mutableSetOf<String>()
        repeat(8) {
            val host = hostOf(current)
            val request = Request.Builder()
                .url(current)
                .header("User-Agent", LanzouConstants.WEB_UA)
                .header("Referer", current)
                .apply { val c = cookieHeader(host); if (c.isNotEmpty()) header("Cookie", c) }
                .get()
                .build()
            noRedirect.newCall(request).execute().use { resp ->
                resp.headers("Set-Cookie").forEach { captureSetCookie(host, it) }
                val code = resp.code
                if (code in 300..399) {
                    val loc = resp.header("Location")
                        ?: throw IllegalStateException("蓝奏页面跳转次数过多，请重新解析")
                    val next = absolutize(current, loc)
                    val nextHost = runCatching { URI(next).host }.getOrNull()
                    if (nextHost == null || !LanzouConstants.isLanzouHost(nextHost)) {
                        throw IllegalStateException("蓝奏分享链接无效")
                    }
                    current = next
                    return@use
                }
                val body = resp.body?.string().orEmpty()
                if (body.length > 2_000_000) throw IllegalStateException("蓝奏分享页面过大或异常")
                // 分享页可能先返回 acw_sc__v2 人机校验页：计算 Cookie 后重放
                val challenge = lanzouChallengeCookie(body)
                if (challenge != null) {
                    if (!challenged.add(host)) throw IllegalStateException("蓝奏需要进一步验证，请在分享页完成验证后重试")
                    setCookie(host, "acw_sc__v2", challenge)
                    return@use
                }
                if (body.contains("文件已取消") || body.contains("不存在")) {
                    throw IllegalStateException("蓝奏文件已取消分享或不存在")
                }
                if (body.contains("请求过于频繁") || body.contains("稍后再试")) {
                    throw IllegalStateException("蓝奏请求过于频繁，请稍后再试")
                }
                return current to body
            }
        }
        throw IllegalStateException("蓝奏页面跳转次数过多，请重新解析")
    }

    private fun fetchPage(url: String, referer: String?, cookie: String?): String {
        val request = Request.Builder()
            .url(url)
            .header("User-Agent", LanzouConstants.WEB_UA)
            .header("Referer", referer ?: url)
            .apply {
                val c = mergedCookie(hostOf(url), cookie)
                if (c.isNotEmpty()) header("Cookie", c)
            }
            .get()
            .build()
        client.newCall(request).execute().use { resp ->
            if (!resp.isSuccessful) throw IllegalStateException("蓝奏文件已取消分享或不存在")
            return resp.body?.string().orEmpty()
        }
    }

    private fun validateAjax(json: JSONObject, sentPwd: Boolean = false) {
        if (json.optInt("zt", 0) == 1) return
        val inf = json.optString("inf")
        when {
            inf.contains("密码") || inf.contains("提取码") -> {
                // 区分两种完全不同的情况：我们根本没带码（该提示"需要提取码"，绝不能误报"提取码错误"），
                // 还是带了码被拒（才是"提取码错误"）。
                throw IllegalStateException(
                    if (!sentPwd) "该分享需要提取码，请填写后重试"
                    else "蓝奏提取码错误，请检查后重新解析"
                )
            }
            inf.contains("不存在") || inf.contains("取消") || inf.contains("过期") || inf.contains("删除") ->
                throw IllegalStateException("蓝奏文件已取消分享或不存在")
            inf.contains("频繁") || inf.contains("次数") || inf.contains("稍后") ->
                throw IllegalStateException("蓝奏请求过于频繁，请稍后再试")
            else -> throw IllegalStateException("蓝奏解析失败，请确认分享链接和提取码后重试")
        }
    }

    /** doupload.php 系列统一请求；allowEnd 时 zt==2 视为成功（列表结束）。 */
    private fun doupload(
        cookie: String,
        uid: String,
        vei: String,
        fields: List<Pair<String, String>>,
        allowEnd: Boolean = false
    ): JSONObject {
        val request = Request.Builder()
            .url("${LanzouConstants.DOUPLOAD_URL}?uid=$uid&vei=$vei")
            .header("Cookie", cookie)
            .header("User-Agent", LanzouConstants.WEB_UA)
            .header("Referer", LanzouConstants.MYDISK_URL)
            .header("Origin", LanzouConstants.ORIGIN)
            .header("X-Requested-With", "XMLHttpRequest")
            .post(formBody(fields))
            .build()
        client.newCall(request).execute().use { resp ->
            if (resp.code == 401 || resp.code == 403) throw IllegalStateException("蓝奏登录已过期，请重新网页登录")
            val body = resp.body?.string().orEmpty()
            val json = runCatching { JSONObject(body) }.getOrElse {
                throw IllegalStateException("蓝奏文件操作失败，请在官网检查权限和文件类型")
            }
            val zt = json.optInt("zt", -1)
            when {
                zt == 1 -> return json
                zt == 2 && allowEnd -> return json
                zt == 4 -> throw IllegalStateException("蓝奏请求频繁，请稍后重试")
                zt == 9 -> throw IllegalStateException("蓝奏登录已过期，请重新网页登录")
                else -> throw IllegalStateException("蓝奏文件操作失败（$zt），请在官网检查权限和文件类型")
            }
        }
    }

    private fun formPost(
        url: String,
        fields: List<Pair<String, String>>,
        referer: String,
        origin: String,
        cookie: String?
    ): JSONObject = formPostRaw(url, fields, referer, origin, cookie).let { body ->
        runCatching { JSONObject(body) }.getOrElse {
            if (body.trimStart().startsWith("<")) {
                throw IllegalStateException("蓝奏返回了验证页面，请稍后重试或在分享页完成验证")
            }
            throw IllegalStateException("蓝奏解析服务响应异常，请稍后重试")
        }
    }

    private fun formPostRaw(
        url: String,
        fields: List<Pair<String, String>>,
        referer: String,
        origin: String,
        cookie: String?
    ): String {
        return try {
            formPostOnce(url, fields, referer, origin, cookie)
        } catch (err: Exception) {
            val isProxyAuth407 = err is java.net.ProtocolException &&
                (err.message?.contains("407") == true || err.message?.contains("HTTP_PROXY_AUTH", ignoreCase = true) == true)
            val altUrl = ajaxFallbackUrl(url)
            val msg = err.message.orEmpty()
            if (altUrl != null && (isProxyAuth407 || msg.contains("HTTP 407") || msg.contains("HTTP 405") || msg.contains("HTTP 404"))) {
                LanzouLog.note("蓝奏接口 $url 返回异常（${msg.ifBlank { "407" }}），自动切换至 $altUrl 重试")
                formPostOnce(altUrl, fields, referer, origin, cookie)
            } else if (isProxyAuth407) {
                throw IllegalStateException("蓝奏下载接口返回 407 拒绝访问，请稍后重试或切换网络", err)
            } else {
                throw err
            }
        }
    }

    private fun formPostOnce(
        url: String,
        fields: List<Pair<String, String>>,
        referer: String,
        origin: String,
        cookie: String?
    ): String {
        val host = hostOf(url)
        repeat(2) { attempt ->
            val request = Request.Builder()
                .url(url)
                .header("User-Agent", LanzouConstants.WEB_UA)
                .header("Referer", referer)
                .header("Origin", origin)
                .header("X-Requested-With", "XMLHttpRequest")
                .apply {
                    val c = mergedCookie(host, cookie)
                    if (c.isNotEmpty()) header("Cookie", c)
                }
                .post(formBody(fields))
                .build()
            noRedirect.newCall(request).execute().use { resp ->
                resp.headers("Set-Cookie").forEach { captureSetCookie(host, it) }
                if (resp.code == 429) throw IllegalStateException("蓝奏请求过于频繁，请稍后再试")
                val body = resp.body?.string().orEmpty()
                if (body.length > 4_000_000) throw IllegalStateException("蓝奏解析服务返回内容过大，请稍后重试")
                if (!resp.isSuccessful) {
                    throw IllegalStateException("蓝奏解析服务响应异常（HTTP ${resp.code}），请稍后重试")
                }
                val challenge = lanzouChallengeCookie(body)
                if (challenge != null && attempt == 0) {
                    setCookie(host, "acw_sc__v2", challenge)
                    return@use
                }
                return body
            }
        }
        throw IllegalStateException("蓝奏返回了验证页面，请稍后重试或在分享页完成验证")
    }

    /** 蓝奏 CDN 对已下线或不支持方法的 ajaxfile.php / ajaxfiles.php 会返回 HTTP 404/405/407，自动回退到同源 ajaxm.php。 */
    internal fun ajaxFallbackUrl(url: String): String? = when {
        Regex("/ajaxfiles?\\.php", RegexOption.IGNORE_CASE).containsMatchIn(url) ->
            url.replace(Regex("/ajaxfiles?\\.php", RegexOption.IGNORE_CASE), "/ajaxm.php")
        else -> null
    }

    private fun formBody(fields: List<Pair<String, String>>): FormBody {
        val builder = FormBody.Builder()
        fields.forEach { (k, v) -> builder.add(k, v) }
        return builder.build()
    }

    private fun buildShareInfo(raw: String, domain: String, pwd: String): ShareInfo {
        val base = when {
            domain.isBlank() -> "https://pan.lanzoui.com"
            domain.contains("://") -> domain
            else -> "https://$domain"
        }
        val url = if (raw.contains("://")) {
            raw
        } else {
            val origin = runCatching { URI(base) }.getOrNull()?.let { "${it.scheme}://${it.host}" } ?: base
            "$origin/${raw.trimStart('/')}"
        }
        // 蓝奏有时把提取码放在链接里（`.../xxxx?pwd=abcd`）而 info.pwd 为空。
        // 丢掉它会让后面的取链走"无密码"分支，服务端回「请输入密码」，
        // 最终显示成「提取码错误」—— 用户根本没机会输入过任何提取码。
        val codeFromUrl = Regex("""[?&]pwd=([A-Za-z0-9]+)""").find(url)?.groupValues?.get(1).orEmpty()
        val cleanPwd = pwd.trim().takeUnless { it.isEmpty() || it == "0" || it.equals("null", ignoreCase = true) || it.equals("false", ignoreCase = true) }.orEmpty()
        return ShareInfo(
            shareUrl = url,
            passcode = cleanPwd.ifBlank { codeFromUrl },
            pwdId = raw,
            title = "蓝奏云分享",
            expiredType = com.yunget.app.data.network.model.ShareExpire.UNKNOWN
        )
    }

    internal fun extractTitle(html: String): String {
        val candidates = listOfNotNull(
            Regex("""<div[^>]+class=["']b["'][^>]*>([^<]+)<""", RegexOption.IGNORE_CASE).find(html)?.groupValues?.get(1),
            Regex("""<div[^>]+style=["'][^"']*font-size:\s*30px[^"']*["'][^>]*>([^<]+)<""", RegexOption.IGNORE_CASE).find(html)?.groupValues?.get(1),
            Regex("""<div[^>]+class=["']md["'][^>]*>([^<]+)<""", RegexOption.IGNORE_CASE).find(html)?.groupValues?.get(1),
            Regex("""id=["']filenajax["'][^>]*>([^<]+)<""", RegexOption.IGNORE_CASE).find(html)?.groupValues?.get(1),
            Regex("""class=["']filethetext["'][^>]*>([^<]+)<""", RegexOption.IGNORE_CASE).find(html)?.groupValues?.get(1),
            Regex("""class=["']n["']>([^<]+)<""").find(html)?.groupValues?.get(1),
            Regex("""var\s+filename\s*=\s*['"]([^'"]+)['"]""").find(html)?.groupValues?.get(1),
            Regex("""<title>([^<]*)</title>""", RegexOption.IGNORE_CASE).find(html)?.groupValues?.get(1)
                ?.replace(" - 蓝奏云", "")?.replace("蓝奏云", ""),
        )
        for (raw in candidates) {
            val clean = decodeBasicHtmlEntities(raw).trim()
            if (!isGenericLanzouName(clean)) return clean
        }
        return ""
    }

    internal fun pickBestLanzouFileName(vararg candidates: String?): String {
        val cleaned = candidates.mapNotNull { raw ->
            raw?.let { decodeBasicHtmlEntities(it).trim() }?.takeIf { it.isNotBlank() }
        }
        // 优先挑选带扩展名且非占位词（如 "文件" / "文件下载" / "0"）的真实文件名
        cleaned.firstOrNull { !isGenericLanzouName(it) && it.contains('.') }?.let { return it }
        cleaned.firstOrNull { !isGenericLanzouName(it) }?.let { return it }
        return cleaned.firstOrNull().orEmpty()
    }

    private fun isGenericLanzouName(name: String): Boolean {
        val t = name.trim()
        if (t.isBlank()) return true
        val lower = t.lowercase()
        val stem = lower.substringBeforeLast('.', lower)
        if (t.contains("密码") || t.contains("提取码")) return true
        return lower in setOf("文件", "文件下载", "蓝奏云", "蓝奏分享", "蓝奏云分享", "file", "download", "0", "1", "null", "undefined") ||
            stem in setOf("文件", "文件下载", "file")
    }

    private fun decodeBasicHtmlEntities(text: String): String =
        text.replace("&amp;", "&")
            .replace("&lt;", "<")
            .replace("&gt;", ">")
            .replace("&quot;", "\"")
            .replace("&#39;", "'")
            .replace("&nbsp;", " ")

    internal fun extractFilenameFromContentDisposition(header: String?): String? {
        if (header.isNullOrBlank()) return null
        Regex("""filename\*\s*=\s*(?:UTF-8|utf-8)?''([^;]+)""", RegexOption.IGNORE_CASE).find(header)?.groupValues?.get(1)?.let { encoded ->
            val decoded = runCatching { java.net.URLDecoder.decode(encoded.trim().trim('"', '\''), "UTF-8") }.getOrNull()?.trim()
            if (!decoded.isNullOrBlank() && !isGenericLanzouName(decoded)) return decoded
        }
        Regex("""filename\s*=\s*"([^"]+)"""", RegexOption.IGNORE_CASE).find(header)?.groupValues?.get(1)?.let { quoted ->
            val decoded = runCatching { java.net.URLDecoder.decode(quoted.trim(), "UTF-8") }.getOrDefault(quoted.trim())
            if (decoded.isNotBlank() && !isGenericLanzouName(decoded)) return decoded
        }
        Regex("""filename\s*=\s*([^;\s]+)""", RegexOption.IGNORE_CASE).find(header)?.groupValues?.get(1)?.let { bare ->
            val clean = bare.trim().trim('"', '\'')
            val decoded = runCatching { java.net.URLDecoder.decode(clean, "UTF-8") }.getOrDefault(clean)
            if (decoded.isNotBlank() && !isGenericLanzouName(decoded)) return decoded
        }
        return null
    }

    internal fun extractFilenameFromUrl(url: String): String? {
        val fn = Regex("""[?&]fn=([^&#]+)""").find(url)?.groupValues?.get(1) ?: return null
        val decoded = runCatching { java.net.URLDecoder.decode(fn, "UTF-8") }.getOrNull()?.trim() ?: return null
        return decoded.takeIf { it.isNotBlank() && !isGenericLanzouName(it) }
    }

    private fun jsVar(html: String, name: String): String? =
        Regex("""(?:(?:var|let|const)\s+)?$name\s*=\s*['"]([^'"]*)['"]""").find(html)?.groupValues?.get(1)

    /**
     * 去掉注释再解析参数。
     *
     * 蓝奏在页面里塞注释做干扰：真参数在活代码里、假的写在注释里（或者反过来让正则抓错地方），
     * 所以直接对整页跑正则容易被诱饵骗到。这里只删 HTML 注释与块注释 ——
     * **不动** `//` 行注释，那会把 `href="//cdn.…"` 这种协议相对地址一起吃掉。
     *
     * 注意调用方是"先看去掉注释的版本、没有参数再回退到原始 HTML"，所以就算某个变体把真值
     * 藏在注释里也不会因此漏掉。
     */
    internal fun stripNotes(html: String): String {
        val noBlock = html
            .replace(Regex("""<!--.*?-->""", RegexOption.DOT_MATCHES_ALL), "\n")
            .replace(Regex("""/\*.*?\*/""", RegexOption.DOT_MATCHES_ALL), "\n")
        // 引号感知剥离 JS 单行 // 注释（保护引号内的 https:// 与 //cdn...）
        val out = StringBuilder(noBlock.length)
        var quote: Char = '\u0000'
        var escaped = false
        var i = 0
        while (i < noBlock.length) {
            val c = noBlock[i]
            if (quote != '\u0000') {
                out.append(c)
                if (escaped) {
                    escaped = false
                } else if (c == '\\') {
                    escaped = true
                } else if (c == quote || c == '\n') {
                    quote = '\u0000'
                }
                i++
                continue
            }
            if (c == '\'' || c == '"') {
                quote = c
                out.append(c)
                i++
                continue
            }
            if (c == '/' && i + 1 < noBlock.length && noBlock[i + 1] == '/') {
                while (i < noBlock.length && noBlock[i] != '\n') i++
                continue
            }
            out.append(c)
            i++
        }
        return out.toString()
    }

    /** 页面若是 acw_sc__v2 校验页则返回应设置的 Cookie 值。 */
    private fun lanzouChallengeCookie(source: String): String? {
        val arg1 = Regex("""\barg1\s*=\s*'([0-9A-Fa-f]{40})'""").find(source)?.groupValues?.getOrNull(1)
            ?: return null
        return acwScV2(arg1)
    }

    /**
     * 下载接口 URL：优先页面里的 `domain1`/`domain2`（新版在 apifile.woozooo.com，跨域），
     * 其次页面中出现的绝对 ajaxm/ajaxfile 地址，最后回退同源。
     */
    internal fun resolveAjaxUrl(html: String, origin: String, fileId: String, withPwd: Boolean): String {
        val candidate = jsVar(html, "domain1")?.takeIf { it.contains("/ajax") }
            ?: jsVar(html, "domain2")?.takeIf { it.contains("/ajax") }
            ?: Regex("""https?://[^'"\s]+/(?:ajaxm|ajaxfiles?)\.php\?file=\d+""").find(html)?.value
            ?: findAjaxPath(html)?.let { absolutize(origin, it) }
        if (!candidate.isNullOrBlank()) return candidate
        // 蓝奏部分节点对 ajaxfile.php 返回 HTTP 407 NotFound，而 ajaxm.php 同时兼容带/不带提取码请求。
        return "$origin/ajaxm.php?file=$fileId"
    }

    /**
     * 下载接口路径：`/ajaxm.php?file=123`（旧版）或 `/ajaxm.php`（新版**不带** file 参数）。
     *
     * 新旧两种都必须在 `?file=` 之外认出来 —— 新版页面的取链请求就是裸 `/ajaxm.php`，
     * 参数全在 body 里；只认带 file 的写法会直接跳过这一页，最后落到硬拼的 URL 上。
     */
    internal fun findAjaxPath(html: String): String? =
        Regex("""(?i)(/ajax(?:m|files?)\.php(?:\?file=\d+\b)?)""").find(html)?.groupValues?.get(1)

    /** 页面里的同源 iframe（下载参数通常在这个 iframe 的页面里，而不是分享页本身）。 */
    internal fun iframeSrc(html: String, origin: String): String? =
        Regex("""<iframe[^>]+src=["']([^"']+)["']""", RegexOption.IGNORE_CASE)
            .find(html)?.groupValues?.get(1)?.let { absolutize(origin, it) }

    /**
     * `var name = '...' | "..." | 裸值;` —— 取最后一个非空匹配。
     *
     * 取最后一个而不是第一个：页面里同一个变量名可能先被声明成空、随后才赋值；
     * 反过来（取第一个）会拿到空串，等于白找。
     */
    internal fun jsVarValue(html: String, name: String): String? =
        Regex("""var\s+${Regex.escape(name)}\s*=\s*(?:'([^']*)'|"([^"]*)"|([^;\s]+))\s*;""")
            .findAll(html)
            .mapNotNull { m -> m.groupValues.drop(1).firstOrNull { it.isNotEmpty() } }
            .lastOrNull()

    /**
     * 从页面里取一个 `'key': value` 形式的参数（值可以是字面量，也可以是变量名）。
     *
     * 蓝奏页面上的参数有两种写法，两种都要认：
     *  - `var t = '1666146943';`（变量）
     *  - `{ 't': 1666146943, 'k': '5e30…', 'fid': 2455975 }`（对象字面量）
     */
    internal fun jsParam(html: String, key: String): String? {
        val quoted = Regex("""['"]${Regex.escape(key)}['"]\s*:\s*(?:'([^']*)'|"([^"]*)"|([^,}\s]+))""")
            .findAll(html)
            .mapNotNull { m -> m.groupValues.drop(1).firstOrNull { it.isNotEmpty() } }
            .lastOrNull()
        if (quoted != null) {
            val bare = quoted.trim().trim('\'', '"')
            // 值可能是变量名（'k': kValue）—— 回查一次；查不到就当字面量用
            if (bare.isNotEmpty() && !bare.all { it.isDigit() }) {
                return jsVarValue(html, bare) ?: jsVar(html, bare) ?: bare
            }
            return bare
        }
        return jsVar(html, key)
    }

    /**
     * 解析下载页上的 `data {…}` 参数对象 —— 这是新版页面取链用的**全部**表单字段。
     *
     * 为什么不能像以前那样只抓 `wp_sign`/`sign`/`ajaxdata` 几个名字：蓝奏的防爬手法之一就是
     * 让变量名随机、把真正的名字写在对象里（`data: {'action':'downprocess','sign':wp_sign}`，
     * 值是一个变量名）。硬编码名字只能碰运气，所以这里把对象整体解析出来再逐个回查变量
     * （与 alist 的 htmlJsonToMap 做法一致），页面上写什么名字就用什么名字。
     *
     * 页面上可能出现多个 `data {…}`（注释干扰），取**最长**的那个 = 参数最全的那个。
     */
    internal fun dataObject(html: String): Map<String, String>? {
        val bodies = Regex("""data[:\s]+(\{[^}]+\})""").findAll(html).map { it.groupValues[1] }.toList()
        val body = bodies.maxByOrNull { it.length } ?: return null
        val out = LinkedHashMap<String, String>()
        for (m in Regex("""['"]([^'"]+)['"]\s*:\s*('?[^' },]*)""").findAll(body)) {
            val key = m.groupValues[1]
            if (key.isBlank()) continue
            val raw = m.groupValues[2].trim()
            val value = when {
                raw.isEmpty() -> ""
                raw.contains("'") || raw.contains("\"") -> raw.trim('\'', '"')
                raw.all { it.isDigit() } -> raw
                else -> jsVarValue(html, raw) ?: jsVar(html, raw) ?: raw
            }
            out[key] = value
        }
        return out.ifEmpty { null }
    }

    /**
     * 文件夹分享的子目录条目。
     *
     * 子目录**不在** `filemoreajax` 的返回里，只在分享页 HTML 上；以前这里把它们全当成文件，
     * 于是点进去会走下载流程，报「缺少下载参数」。它们的 href 就是子目录自己的页面地址。
     * 同时兼容新版多行排版与嵌套 `<div class="foldername">...</div>` 写法。
     */
    internal fun parseSubFolders(html: String): List<ShareFile> {
        val results = mutableListOf<ShareFile>()
        val seen = mutableSetOf<String>()
        val tagStripper = Regex("""<[^>]+>""")
        val patterns = listOf(
            Regex("""(?is)(?:folderlink|mbxfolder|pc-folderlink)[^>]*>[\s\S]{0,400}?<a[^>]+href=["']/([^"'#?]+)["'][^>]*>([\s\S]{1,400}?)</a>"""),
            Regex("""(?is)(?:folderlink|mbxfolder|pc-folderlink)[^<]{0,200}?href=["']/([^"'#?]+)["'][^>]*>([\s\S]{1,400}?)</a>""")
        )
        for (pattern in patterns) {
            for (m in pattern.findAll(html)) {
                val fid = m.groupValues[1].trim().removePrefix("/")
                if (fid.isBlank() || fid.contains("javascript:") || !seen.add(fid)) continue
                val inner = m.groupValues[2]
                val named = Regex("""(?is)class=["'][^"']*foldername[^"']*["'][^>]*>([\s\S]*?)</""").find(inner)?.groupValues?.get(1)
                val rawName = (named ?: inner).replace(tagStripper, " ")
                val name = decodeBasicHtmlEntities(rawName).replace(Regex("""\s+"""), " ").trim()
                results.add(
                    ShareFile(
                        fid = fid,
                        fname = name.ifBlank { fid },
                        fsize = 0L,
                        isdir = true,
                        pdirFid = "",
                        fidToken = ""
                    )
                )
            }
        }
        return results
    }

    /** 文件夹分页参数（lx/fid/uid/t/k/rep/up/ls 及 ?file= 路径），先剥离注释诱饵并完整解析 filemoreajax data 对象。 */
    internal fun folderParamsOf(html: String, fallbackFid: String): LanzouFolderParams? {
        val clean = stripNotes(html)
        val ajaxPath = Regex("""(?i)(/filemoreajax\.php(?:\?file=\d+\b)?)""").find(clean)?.groupValues?.get(1)
            ?: Regex("""(?i)(/filemoreajax\.php(?:\?file=\d+\b)?)""").find(html)?.groupValues?.get(1)
            ?: "/filemoreajax.php"

        // 优先从 filemoreajax 所在的 data:{...} 对象完整提取所有字段（含 uid/rep/up/ls 及动态变量名）
        val folderData: Map<String, String> = extractFolderDataObject(clean)
            ?: extractFolderDataObject(html)
            ?: emptyMap()

        fun pick(key: String): String? =
            folderData[key]?.takeIf { it.isNotBlank() }
                ?: jsParam(clean, key)?.takeIf { it.isNotBlank() }
                ?: jsParam(html, key)?.takeIf { it.isNotBlank() }

        val lx = pick("lx") ?: "2"
        val fid = pick("fid") ?: fallbackFid
        val t = pick("t") ?: return null
        val k = pick("k") ?: return null
        if (fid.isBlank() || t.isBlank() || k.isBlank()) return null
        val uid = pick("uid").orEmpty()
        val rep = pick("rep") ?: "0"
        val up = pick("up") ?: "1"
        val ls = pick("ls") ?: "1"
        val reserved = setOf("lx", "fid", "uid", "pg", "rep", "t", "k", "up", "ls", "pwd")
        val extras = folderData.filterKeys { it !in reserved }
        return LanzouFolderParams(
            lx = lx,
            fid = fid,
            t = t,
            k = k,
            uid = uid,
            rep = rep,
            up = up,
            ls = ls,
            ajaxPath = ajaxPath,
            extraFields = extras
        )
    }

    private fun extractFolderDataObject(source: String): Map<String, String>? {
        val ajaxIdx = source.indexOf("filemoreajax", ignoreCase = true)
        val searchWindow = if (ajaxIdx >= 0) {
            source.substring(ajaxIdx, minOf(source.length, ajaxIdx + 2500))
        } else {
            source
        }
        val match = Regex("""data\s*:\s*(\{[^}]+\})""").find(searchWindow) ?: return null
        val body = match.groupValues[1]
        val out = LinkedHashMap<String, String>()
        for (m in Regex("""['"]?([A-Za-z0-9_]+)['"]?\s*:\s*('[^']*'|"[^"]*"|[A-Za-z0-9_.$]+)""").findAll(body)) {
            val key = m.groupValues[1]
            if (key.isBlank()) continue
            val raw = m.groupValues[2].trim()
            val value = when {
                raw.isEmpty() -> ""
                (raw.startsWith("'") && raw.endsWith("'")) || (raw.startsWith("\"") && raw.endsWith("\"")) ->
                    raw.substring(1, raw.length - 1)
                raw.all { it.isDigit() } -> raw
                else -> jsVarValue(source, raw) ?: jsVar(source, raw) ?: raw
            }
            out[key] = value
        }
        return out.ifEmpty { null }
    }

    private fun inputValue(html: String, name: String): String? =
        Regex("""<input[^>]*name=["']$name["'][^>]*value=["']([^"']*)["']""").find(html)?.groupValues?.get(1)
            ?: Regex("""<input[^>]*value=["']([^"']*)["'][^>]*name=["']$name["']""").find(html)?.groupValues?.get(1)

    private fun absolutize(base: String, target: String): String {
        if (target.startsWith("http://") || target.startsWith("https://")) return target
        val uri = runCatching { URI(base) }.getOrNull() ?: return target
        val root = "${uri.scheme}://${uri.host}"
        // 协议相对地址（`//host/path`）：蓝奏的 iframe src 经常这么写。
        // 以前这里按"以 / 开头"处理，拼出 `https://host//host/path` 这种双主机地址，
        // 请求必然失败 —— 拿不到参数，最后就报「缺少下载参数」。
        if (target.startsWith("//")) return "${uri.scheme}:$target"
        return if (target.startsWith("/")) root + target else "$root/$target"
    }

    private fun parseDisplaySize(text: String): Long {
        val t = text.trim()
        if (t.isEmpty()) return 0L
        val m = Regex("""([\d.]+)\s*([KMGT]?)""", RegexOption.IGNORE_CASE).find(t) ?: return 0L
        val value = m.groupValues[1].toDoubleOrNull() ?: return 0L
        val unit = m.groupValues[2].uppercase()
        val factor = when (unit) {
            "K" -> 1024L
            "M" -> 1024L * 1024
            "G" -> 1024L * 1024 * 1024
            "T" -> 1024L * 1024 * 1024 * 1024
            else -> 1L
        }
        return (value * factor).toLong()
    }

    private fun firstNonBlank(vararg values: String): String =
        values.firstOrNull { !it.isNullOrBlank() }?.trim().orEmpty()
}

/**
 * 分页请求返回 `zt` 之后该做什么。
 *
 * 这些组合都来自真实故障：已解锁的分享再带提取码会被判"密码错误"（应重试不带码）、
 * 已经翻过页却被拒或限流（应保留已加载的列表）、首页就失败（才该报错）。
 * 抽成纯函数是为了让每一种组合都能被单测钉住 —— 之前这段逻辑埋在 HTTP 循环里，
 * 改动只能靠联网手测，于是同一个错误报了两轮。
 */
internal enum class FolderPageAction {
    /** 本页有效，继续解析并翻下一页。 */
    NEXT,

    /** 没有下一页（或已翻过的页被拒）：保留已加载的内容，正常结束。 */
    DONE,

    /** 带着提取码被拒：去掉提取码重试同一页。 */
    RETRY_WITHOUT_PWD,

    /** 首页被限流：稍后重试。 */
    RETRY_LATER,

    /** 首页就报提取码错误：只有这种情况才该这么提示。 */
    FAIL_PWD,

    /** 首页就被限流且重试用尽。 */
    FAIL_BUSY,

    /** 首页返回无法解释的 zt。 */
    FAIL_OTHER,
}

internal fun folderPageAction(zt: Int, firstPageDone: Boolean, pwdPresent: Boolean): FolderPageAction =
    when (zt) {
        1 -> FolderPageAction.NEXT
        2 -> FolderPageAction.DONE
        3 -> when {
            pwdPresent -> FolderPageAction.RETRY_WITHOUT_PWD
            firstPageDone -> FolderPageAction.DONE
            else -> FolderPageAction.FAIL_PWD
        }
        4 -> if (firstPageDone) FolderPageAction.DONE else FolderPageAction.RETRY_LATER
        else -> if (firstPageDone) FolderPageAction.DONE else FolderPageAction.FAIL_OTHER
    }
