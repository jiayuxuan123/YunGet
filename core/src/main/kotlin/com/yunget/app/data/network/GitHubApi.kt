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

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONArray
import org.json.JSONObject

/**
 * GitHub REST API 封装（匿名 / 可选 Token）。
 *
 * - 未配置 Token：限额 60 次/小时/IP；
 * - 配置 Token：限额提升至 5000 次/小时；
 * - Token 仅用于提升限额，不用于登录态；严禁打印到日志。
 *
 * 所有方法均运行在 [Dispatchers.IO]，失败（网络异常 / 非 2xx / JSON 解析失败）返回 null。
 */
class GitHubApi(
    private val clientProvider: () -> OkHttpClient = { CoreHttp.client() },
    private val tokenProvider: () -> String? = { null }
) {
    /** 每次请求动态获取全局客户端（忽略 SSL 开关切换即时生效） */
    private val client get() = clientProvider()

    /**
     * 携带的 Token 被 GitHub 拒绝（HTTP 401）时回调，只回调一次。
     *
     * 为什么必须处理：GitHub 对带**无效** Authorization 头的一切请求都返回 401，
     * 连公开仓库/Release 解析也会全量失败（不只是限额问题），所以上层要清除这个 Token 才能恢复匿名访问。
     */
    var onUnauthorized: (() -> Unit)? = null

    private var unauthorizedNotified = false

    @Volatile
    var lastFailureHint: String? = null
        private set

    @Volatile
    private var rateLimitedUntilMs: Long = 0L

    /** 当前是否配置了个人令牌（用于决定是否允许高开销辅助请求，例如逐文件提交时间） */
    fun hasToken(): Boolean = !tokenProvider().isNullOrBlank()

    /** 当前是否处于 GitHub 403/429 限流冷却窗口内 */
    fun isRateLimited(): Boolean = System.currentTimeMillis() < rateLimitedUntilMs

    /** 重置限流与 401 状态（用户新配置/更换 Token 后调用） */
    fun resetAuthState() {
        unauthorizedNotified = false
        rateLimitedUntilMs = 0L
        lastFailureHint = null
    }

    /** 统一检查响应码：401 → 清空缓存并通知上层；403/429 限流 → 记录明确指引，不吞为「无法识别」 */
    private fun noteResponseCode(
        code: Int,
        rateLimitRemaining: String? = null,
        rateLimitResetEpochSec: String? = null,
    ) {
        when {
            code == 401 -> {
                lastFailureHint = "GitHub Token 无效或已过期，已自动回退匿名访问，请重试"
                if (!unauthorizedNotified) {
                    unauthorizedNotified = true
                    GitHubResponseCache.clear()
                    onUnauthorized?.invoke()
                }
            }
            (code == 403 && rateLimitRemaining == "0") || code == 429 -> {
                val now = System.currentTimeMillis()
                val resetMs = rateLimitResetEpochSec?.trim()?.toLongOrNull()?.times(1000L)
                // 最长按 10 分钟冷却，避免 reset 头异常导致永久锁死；用户配 Token 后会立刻解除
                rateLimitedUntilMs = if (resetMs != null && resetMs > now) {
                    minOf(resetMs, now + 10 * 60 * 1000L)
                } else {
                    now + 5 * 60 * 1000L
                }
                lastFailureHint = if (hasToken()) {
                    "GitHub API 限额已用尽，请稍后重试"
                } else {
                    "GitHub 匿名 API 限额已用尽（每小时 60 次）。请在「设置 → GitHub Token」配置个人令牌提升至 5000 次/小时，或直接粘贴 Release 下载直链"
                }
            }
            code == 403 -> {
                lastFailureHint = "GitHub 访问受限（HTTP 403），可能触发匿名限流或仓库无权访问，可配置 GitHub Token 后重试"
            }
            code == 404 -> {
                lastFailureHint = "未找到该 GitHub 仓库或资源（私有仓库需先配置 GitHub Token）"
            }
            code in 200..299 || code == 304 -> {
                rateLimitedUntilMs = 0L
                lastFailureHint = null
            }
        }
    }

    /** 获取单个仓库信息：GET /repos/{owner}/{repo}（结果经统一缓存） */
    suspend fun getRepo(owner: String, repo: String): GitHubRepo? = withContext(Dispatchers.IO) {
        runCatching {
            val raw = cachedBody("repo:$owner/$repo", "https://api.github.com/repos/$owner/$repo")
                ?: return@withContext null
            parseRepo(JSONObject(raw))
        }.getOrNull()
    }

    /**
     * 获取目录树（仅当前层，**不加 recursive=1**，由浏览层按需进入子目录）。
     * GET /repos/{owner}/{repo}/git/trees/{sha}（结果经统一缓存）。
     */
    suspend fun getTree(owner: String, repo: String, sha: String): List<GitHubTreeEntry>? =
        withContext(Dispatchers.IO) {
            runCatching {
                val raw = cachedBody(
                    "tree:$owner/$repo/$sha",
                    "https://api.github.com/repos/$owner/$repo/git/trees/$sha"
                ) ?: return@withContext null
                val arr = JSONObject(raw).optJSONArray("tree") ?: return@withContext emptyList()
                buildList {
                    for (i in 0 until arr.length()) {
                        val o = arr.optJSONObject(i) ?: continue
                        add(
                            GitHubTreeEntry(
                                path = o.optString("path"),
                                type = o.optString("type"),
                                sha = o.optString("sha"),
                                size = if (o.isNull("size")) null else o.optLong("size")
                            )
                        )
                    }
                }
            }.getOrNull()
        }

    /** Releases 列表（分页，per_page=100）：GET /repos/{owner}/{repo}/releases（结果经统一缓存） */
    suspend fun getReleases(owner: String, repo: String, page: Int = 1): List<GitHubRelease>? =
        withContext(Dispatchers.IO) {
            runCatching {
                val raw = cachedBody(
                    "releases:$owner/$repo:$page",
                    "https://api.github.com/repos/$owner/$repo/releases?per_page=100&page=$page"
                ) ?: return@withContext null
                val arr = JSONArray(raw)
                buildList {
                    for (i in 0 until arr.length()) {
                        val o = arr.optJSONObject(i) ?: continue
                        add(parseRelease(o))
                    }
                }
            }.getOrNull()
        }

    /** 用户公开仓库列表（分页）：GET /users/{owner}/repos?sort=updated（带 Token 指纹 key，结果经缓存） */
    suspend fun getUserRepos(owner: String, page: Int = 1): List<GitHubRepo>? =
        withContext(Dispatchers.IO) {
            runCatching {
                val raw = cachedBody(
                    "userrepos:$owner:$page:${tokenFingerprint()}",
                    "https://api.github.com/users/$owner/repos?per_page=100&page=$page&sort=updated"
                ) ?: return@withContext null
                val arr = JSONArray(raw)
                buildList {
                    for (i in 0 until arr.length()) {
                        val o = arr.optJSONObject(i) ?: continue
                        add(parseRepo(o))
                    }
                }
            }.getOrNull()
        }

    /** 组织公开仓库列表（分页）：GET /orgs/{owner}/repos?sort=updated（带 Token 指纹 key，结果经缓存） */
    suspend fun getOrgRepos(owner: String, page: Int = 1): List<GitHubRepo>? =
        withContext(Dispatchers.IO) {
            runCatching {
                val raw = cachedBody(
                    "orgrepos:$owner:$page:${tokenFingerprint()}",
                    "https://api.github.com/orgs/$owner/repos?per_page=100&page=$page&sort=updated"
                ) ?: return@withContext null
                val arr = JSONArray(raw)
                buildList {
                    for (i in 0 until arr.length()) {
                        val o = arr.optJSONObject(i) ?: continue
                        add(parseRepo(o))
                    }
                }
            }.getOrNull()
        }

    /**
     * 判断 owner 是用户还是组织：GET /users/{owner}，取返回对象的 type 字段（结果经缓存）。
     * @return "User" / "Organization"；owner 不存在或网络失败返回 null（调用方按失败兜底）。
     */
    suspend fun getUserType(owner: String): String? =
        withContext(Dispatchers.IO) {
            runCatching {
                val raw = cachedBody("usertype:$owner", "https://api.github.com/users/$owner")
                    ?: return@withContext null
                JSONObject(raw).optString("type").takeIf { it.isNotBlank() }
            }.getOrNull()
        }

    /**
     * 获取当前 Token 对应用户的登录名：GET /user（需 Bearer token），取 login 字段（带 Token 指纹 key）。
     * 未配置 Token / 无效 Token / 网络失败返回 null。
     */
    suspend fun getUserLogin(): String? =
        withContext(Dispatchers.IO) {
            runCatching {
                val raw = cachedBody("userlogin:${tokenFingerprint()}", "https://api.github.com/user")
                    ?: return@withContext null
                JSONObject(raw).optString("login").takeIf { it.isNotBlank() }
            }.getOrNull()
        }

    /**
     * 校验一个**尚未保存**的 Token：GET /user。
     *
     * 不走 [cachedBody]（缓存 key 带 Token 指纹，校验的 Token 还没保存，会与匿名 key 串号）。
     * 保存前先校验可拦住乱填的 Token —— 无效 Token 会让之后所有 GitHub 请求返回 401。
     */
    suspend fun validateToken(token: String): TokenCheck = withContext(Dispatchers.IO) {
        runCatching {
            val request = Request.Builder()
                .url("https://api.github.com/user")
                .header("User-Agent", "YunGet")
                .header("Accept", "application/vnd.github+json")
                .header("Authorization", "Bearer $token")
                .get()
                .build()
            client.newCall(request).execute().use { resp ->
                if (!resp.isSuccessful) {
                    // 401 = Token 无效/已过期/被撤销；其余（403 限流、5xx 等）无法判定有效性
                    if (resp.code == 401) TokenCheck.Invalid else TokenCheck.Unknown
                } else {
                    val login = resp.body?.string()
                        ?.let { body -> runCatching { JSONObject(body).optString("login") }.getOrNull() }
                    if (login.isNullOrBlank()) TokenCheck.Unknown else TokenCheck.Valid(login)
                }
            }
        }.getOrElse { TokenCheck.Unknown }
    }

    /**
     * 获取仓库 README 原文（Markdown）。
     * - 优先直接请求零配额的 `raw.githubusercontent.com/{owner}/{repo}/{defaultBranch}/README.md`
     *   （不消耗 GitHub API 60 次/小时配额！）；
     * - 仅当 `README.md` 不存在（如小写 `readme.md` / `.rst` / 私有仓库）时再回退 `GET /repos/{owner}/{repo}/readme`；
     * - 全部失败返回 null，不抛异常。
     */
    suspend fun getReadme(owner: String, repo: String, defaultBranch: String): String? =
        withContext(Dispatchers.IO) {
            // README 原文缓存；>128KB 不写缓存（防超大 README 占内存，实际极少超）
            GitHubResponseCache.getOrFetch("readme:$owner/$repo/$defaultBranch", maxBytes = 128 * 1024) {
                runCatching {
                    // 1) 零配额直连 raw README.md（公开仓库绝大部分命中的是 README.md，零 API 消耗）
                    val rawRequest = Request.Builder()
                        .url("https://raw.githubusercontent.com/$owner/$repo/$defaultBranch/README.md")
                        .header("User-Agent", "YunGet")
                        .get()
                        .build()
                    client.newCall(rawRequest).execute().use { resp ->
                        if (resp.isSuccessful) {
                            val body = resp.body?.string()
                            if (!body.isNullOrBlank()) return@getOrFetch body
                        }
                    }
                    if (!hasToken() && isRateLimited()) return@getOrFetch null
                    // 2) 兜底：API readme 接口（兼容 readme.rst / 私有仓库等）
                    val apiRequest = Request.Builder()
                        .url("https://api.github.com/repos/$owner/$repo/readme")
                        .header("User-Agent", "YunGet")
                        .header("Accept", "application/vnd.github.raw")
                        .get()
                        .also { b ->
                            tokenProvider()?.takeIf { it.isNotBlank() }?.let { b.header("Authorization", "Bearer $it") }
                        }
                        .build()
                    client.newCall(apiRequest).execute().use { resp ->
                        noteResponseCode(
                            resp.code,
                            resp.header("X-RateLimit-Remaining"),
                            resp.header("X-RateLimit-Reset"),
                        )
                        if (!resp.isSuccessful) return@use null
                        resp.body?.string()?.takeIf { it.isNotBlank() }
                    }
                }.getOrNull()
            }
        }

    /**
     * 获取某路径最后一次提交的时间（ISO8601，如 "2026-09-20T10:30:00Z"）。
     * GET /repos/{owner}/{repo}/commits?path={path}&per_page=1，取 [0].commit.committer.date。
     * 任何失败（404/401/403/超时/网络错误/空数组）一律返回 null，不抛异常。
     */
    suspend fun getLastCommitDate(owner: String, repo: String, path: String): String? =
        withContext(Dispatchers.IO) {
            runCatching {
                val url = "https://api.github.com/repos/$owner/$repo/commits?path=${java.net.URLEncoder.encode(path, "UTF-8")}&per_page=1"
                val arr = requestJsonArray(url) ?: return@runCatching null
                if (arr.length() == 0) return@runCatching null
                arr.optJSONObject(0)
                    ?.optJSONObject("commit")
                    ?.optJSONObject("committer")
                    ?.optString("date")
                    ?.takeIf { it.isNotBlank() }
            }.getOrNull()
        }

    // ---------- 内部解析 ----------

    private fun parseRepo(o: JSONObject): GitHubRepo {
        val parent = o.optJSONObject("parent")
        return GitHubRepo(
            name = o.optString("name"),
            fullName = o.optString("full_name"),
            description = o.optString("description").ifBlank { null },
            fork = o.optBoolean("fork", false),
            parentFullName = parent?.optString("full_name")?.takeIf { it.isNotBlank() },
            defaultBranch = o.optString("default_branch").ifBlank { "main" },
            language = o.optString("language").ifBlank { null },
            updatedAt = o.optString("updated_at").ifBlank { null },
            pushedAt = o.optString("pushed_at").ifBlank { null }
        )
    }

    private fun parseRelease(o: JSONObject): GitHubRelease {
        val assetsArr = o.optJSONArray("assets")
        val assets = buildList {
            if (assetsArr != null) {
                for (i in 0 until assetsArr.length()) {
                    val a = assetsArr.optJSONObject(i) ?: continue
                    add(
                        GitHubAsset(
                            name = a.optString("name"),
                            downloadUrl = a.optString("browser_download_url"),
                            size = a.optLong("size"),
                            contentType = a.optString("content_type").ifBlank { null },
                            updatedAt = a.optString("updated_at").ifBlank { null }
                        )
                    )
                }
            }
        }
        return GitHubRelease(
            tagName = o.optString("tag_name"),
            name = o.optString("name").ifBlank { null },
            publishedAt = o.optString("published_at").ifBlank { null },
            assets = assets,
            prerelease = o.optBoolean("prerelease", false),
            draft = o.optBoolean("draft", false)
        )
    }

    // ---------- 请求执行 ----------

    /** Token 短指纹：带 Token 的请求 key 拼上，换/清 Token 后旧缓存不命中、不串号 */
    private fun tokenFingerprint(): String =
        tokenProvider()?.takeIf { it.isNotBlank() }?.hashCode()?.toString() ?: "anon"

    /**
     * 走统一缓存取 JSON 原始响应文本（支持 `If-None-Match` ETag 条件请求，`304` 不扣减配额）。
     * 非 2xx / 空 body 返回 null（失败也会被缓存短 TTL）。
     */
    private suspend fun cachedBody(key: String, url: String): String? =
        GitHubResponseCache.getOrFetchConditional(key) { prevEtag ->
            if (!hasToken() && isRateLimited() && prevEtag.isNullOrBlank()) {
                return@getOrFetchConditional GitHubResponseCache.ConditionalResult.Failure
            }
            client.newCall(buildRequest(url, prevEtag)).execute().use { resp ->
                noteResponseCode(
                    resp.code,
                    resp.header("X-RateLimit-Remaining"),
                    resp.header("X-RateLimit-Reset"),
                )
                when {
                    resp.code == 304 -> GitHubResponseCache.ConditionalResult.NotModified
                    resp.isSuccessful -> {
                        val body = resp.body?.string()
                        if (body != null) {
                            GitHubResponseCache.ConditionalResult.Fresh(body, resp.header("ETag"))
                        } else {
                            GitHubResponseCache.ConditionalResult.Failure
                        }
                    }
                    else -> GitHubResponseCache.ConditionalResult.Failure
                }
            }
        }

    /** 构建带鉴权头的 Request 并执行，返回 JSONArray；非 2xx / 空响应 / 解析失败返回 null */
    private fun requestJsonArray(url: String): JSONArray? {
        if (!hasToken() && isRateLimited()) return null
        val request = buildRequest(url)
        client.newCall(request).execute().use { response ->
            noteResponseCode(
                response.code,
                response.header("X-RateLimit-Remaining"),
                response.header("X-RateLimit-Reset"),
            )
            if (!response.isSuccessful) return null
            val body = response.body?.string() ?: return null
            return runCatching { JSONArray(body) }.getOrNull()
        }
    }

    private fun buildRequest(url: String, etag: String? = null): Request {
        val builder = Request.Builder()
            .url(url)
            .header("User-Agent", "YunGet")
            .header("Accept", "application/vnd.github+json")
            .get()
        if (!etag.isNullOrBlank()) {
            builder.header("If-None-Match", etag)
        }
        // Token 非空时携带 Authorization: Bearer（仅提升限额，不打印）
        val token = tokenProvider()
        if (!token.isNullOrBlank()) {
            builder.header("Authorization", "Bearer $token")
        }
        return builder.build()
    }
}

/** [GitHubApi.validateToken] 的校验结果 */
sealed class TokenCheck {
    /** 校验通过，[login] 为 Token 对应的 GitHub 登录名 */
    data class Valid(val login: String) : TokenCheck()

    /** GitHub 明确拒绝（HTTP 401）：Token 无效 / 已过期 / 被撤销 */
    object Invalid : TokenCheck()

    /** 无法判定（网络异常等）：不落盘，提示用户联网后重试 */
    object Unknown : TokenCheck()
}
