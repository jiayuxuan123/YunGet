/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 */

package com.yunget.app.data.about

import android.content.Context
import com.yunget.app.data.network.GitHubTokenStore
import com.yunget.app.data.network.HttpClients
import java.io.File
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import okhttp3.Request
import org.json.JSONArray
import org.json.JSONObject

data class RepoContribution(
    val repoLabel: String,
    val repoFullName: String,
    val commits: Int,
)

data class ContributorInfo(
    val login: String,
    val avatarUrl: String,
    val profileUrl: String,
    val totalContributions: Int,
    val repos: List<RepoContribution>,
    val isMaintainer: Boolean,
)

data class ContributorsBundle(
    val projectContributors: List<ContributorInfo>,
    val upstreamContributors: List<ContributorInfo>,
    val fetchedAtMs: Long,
    val fromCache: Boolean,
    val partialError: String? = null,
)

data class ThirdPartyLibrary(
    val id: String,
    val name: String,
    val version: String,
    val author: String,
    val category: String,
    val platform: String,
    val spdx: String,
    val summary: String,
    val url: String,
    val licenseFile: String,
)

data class ProjectLegalDoc(
    val id: String,
    val title: String,
    val subtitle: String,
    val badge: String,
    val assetPath: String,
    val externalUrl: String,
)

/**
 * 动态拉取 GitHub 贡献者（支持本地持久化缓存与令牌鉴权）并加载打包在 assets 中的真实开源许可文本。
 * 不硬编码任何静态贡献者名单；所有贡献者信息与头像均来自 GitHub API 或本地已缓存的 API 响应。
 */
object OpenSourceRepository {
    private const val CACHE_FILE = "about_contributors_cache_v1.json"
    private const val CACHE_TTL_MS = 24L * 60L * 60L * 1000L // 24 小时（配合 ETag 304 零配额复核）

    private val projectRepos = listOf(
        "YunGet" to "jiayuxuan123/YunGet",
        "TurboDL" to "jiayuxuan123/TurboDL",
        "Plugins" to "jiayuxuan123/YunGet-Plugins",
    )
    private const val UPSTREAM_REPO = "CYQawa/YunX"

    val projectDocs: List<ProjectLegalDoc> = listOf(
        ProjectLegalDoc(
            id = "agpl-3.0",
            title = "GNU AGPL-3.0 开源许可协议",
            subtitle = "云取（YunGet）主许可协议全文，保障使用、研究、修改与再分发自由",
            badge = "AGPL-3.0",
            assetPath = "project/AGPL-3.0.txt",
            externalUrl = "https://www.gnu.org/licenses/agpl-3.0.html",
        ),
        ProjectLegalDoc(
            id = "notice",
            title = "NOTICE · 上游署名与修改说明",
            subtitle = "保留上游 CYQawa/YunX 版权声明与云取主要架构演进记录",
            badge = "NOTICE",
            assetPath = "project/NOTICE.txt",
            externalUrl = "https://github.com/jiayuxuan123/YunGet/blob/main/NOTICE",
        ),
        ProjectLegalDoc(
            id = "claude-policy",
            title = "CLAUDE.md · AI 协作与贡献边界",
            subtitle = "官方仓库贡献准入与协作政策（不限制下游 AGPL-3.0 权利）",
            badge = "POLICY",
            assetPath = "project/CLAUDE.md",
            externalUrl = "https://github.com/jiayuxuan123/YunGet/blob/main/CLAUDE.md",
        ),
    )

    @Volatile
    private var cachedCatalog: List<ThirdPartyLibrary>? = null
    private val licenseTextCache = java.util.concurrent.ConcurrentHashMap<String, String>()

    fun readCachedContributors(context: Context): ContributorsBundle? {
        val file = File(context.filesDir, CACHE_FILE)
        if (!file.isFile) return null
        return runCatching {
            val root = JSONObject(file.readText(Charsets.UTF_8))
            parseBundle(root, fromCache = true)
        }.getOrNull()
    }

    fun isCacheFresh(bundle: ContributorsBundle?): Boolean {
        if (bundle == null || bundle.fetchedAtMs <= 0L) return false
        return (System.currentTimeMillis() - bundle.fetchedAtMs) < CACHE_TTL_MS
    }

    suspend fun loadContributors(
        context: Context,
        forceRefresh: Boolean = false,
    ): Result<ContributorsBundle> = withContext(Dispatchers.IO) {
        val cached = readCachedContributors(context)
        if (!forceRefresh && isCacheFresh(cached) && cached != null && cached.projectContributors.isNotEmpty()) {
            return@withContext Result.success(cached)
        }

        val token = runCatching { GitHubTokenStore.getToken(context) }.getOrNull()?.takeIf { it.isNotBlank() }
        val client = HttpClients.apiClient().newBuilder()
            .callTimeout(10, TimeUnit.SECONDS)
            .build()

        val errors = mutableListOf<String>()
        val existingEtags = readCachedEtags(context)
        val updatedEtags = java.util.concurrent.ConcurrentHashMap<String, String>(existingEtags)
        val rateLimited = java.util.concurrent.atomic.AtomicBoolean(false)

        data class RawContributor(
            val login: String,
            val avatarUrl: String,
            val htmlUrl: String,
            val contributions: Int,
        )

        fun cachedRawForRepo(repoFullName: String): List<RawContributor>? {
            val bundle = cached ?: return null
            val source = if (repoFullName.equals(UPSTREAM_REPO, ignoreCase = true)) {
                bundle.upstreamContributors
            } else {
                bundle.projectContributors
            }
            val matched = source.mapNotNull { c ->
                val rc = c.repos.firstOrNull { it.repoFullName.equals(repoFullName, ignoreCase = true) }
                    ?: return@mapNotNull null
                RawContributor(
                    login = c.login,
                    avatarUrl = c.avatarUrl,
                    htmlUrl = c.profileUrl,
                    contributions = rc.commits.coerceAtLeast(1),
                )
            }
            return matched.takeIf { it.isNotEmpty() }
        }

        fun fetchRepoContributors(repoFullName: String): List<RawContributor>? {
            val prevEtag = existingEtags[repoFullName]
            if (rateLimited.get() && prevEtag.isNullOrBlank()) {
                return cachedRawForRepo(repoFullName)
            }
            val url = "https://api.github.com/repos/$repoFullName/contributors?per_page=50"
            val req = Request.Builder()
                .url(url)
                .header("Accept", "application/vnd.github+json")
                .header("User-Agent", "YunGet-Android")
                .apply {
                    if (!prevEtag.isNullOrBlank()) header("If-None-Match", prevEtag)
                    if (token != null) header("Authorization", "Bearer $token")
                }
                .build()
            return try {
                client.newCall(req).execute().use { resp ->
                    if (resp.code == 304) {
                        return cachedRawForRepo(repoFullName) ?: emptyList()
                    }
                    if (!resp.isSuccessful) {
                        if (resp.code == 403 || resp.code == 429) {
                            rateLimited.set(true)
                        }
                        val hint = when (resp.code) {
                            403, 429 -> "GitHub API 速率受限 (${resp.code})"
                            else -> "HTTP ${resp.code}"
                        }
                        synchronized(errors) { errors += "$repoFullName: $hint" }
                        return cachedRawForRepo(repoFullName)
                    }
                    resp.header("ETag")?.takeIf { it.isNotBlank() }?.let { et ->
                        updatedEtags[repoFullName] = et
                    }
                    val body = resp.body?.string().orEmpty()
                    if (body.isBlank()) return emptyList()
                    val arr = JSONArray(body)
                    buildList(arr.length()) {
                        for (i in 0 until arr.length()) {
                            val o = arr.optJSONObject(i) ?: continue
                            val type = o.optString("type", "User")
                            val login = o.optString("login", "").trim()
                            if (login.isEmpty() || type.equals("Bot", ignoreCase = true) || login.endsWith("[bot]")) {
                                continue
                            }
                            add(
                                RawContributor(
                                    login = login,
                                    avatarUrl = o.optString("avatar_url", "").trim(),
                                    htmlUrl = o.optString("html_url", "https://github.com/$login").trim(),
                                    contributions = o.optInt("contributions", 0).coerceAtLeast(1),
                                )
                            )
                        }
                    }
                }
            } catch (e: Exception) {
                synchronized(errors) { errors += "$repoFullName: ${e.message ?: "网络异常"}" }
                cachedRawForRepo(repoFullName)
            }
        }

        val (projectResults, upstreamRaw) = coroutineScope {
            val projDeferred = projectRepos.map { (label, repo) ->
                async { Triple(label, repo, fetchRepoContributors(repo)) }
            }
            val upDeferred = async { fetchRepoContributors(UPSTREAM_REPO) }
            projDeferred.awaitAll() to upDeferred.await()
        }

        val anyProjectSucceeded = projectResults.any { it.third != null }
        if (!anyProjectSucceeded) {
            if (cached != null && cached.projectContributors.isNotEmpty()) {
                return@withContext Result.success(
                    cached.copy(partialError = errors.firstOrNull() ?: "无法连接 GitHub，当前展示本地缓存")
                )
            }
            return@withContext Result.failure(
                IllegalStateException(errors.firstOrNull() ?: "拉取 GitHub 贡献者失败，请检查网络连接")
            )
        }

        // 按 login 合并多仓贡献者（YunGet + TurboDL + YunGet-Plugins）
        class Acc(
            val login: String,
            var avatarUrl: String,
            var profileUrl: String,
            val repos: MutableList<RepoContribution> = mutableListOf(),
        )
        val merged = linkedMapOf<String, Acc>()
        for ((label, repo, list) in projectResults) {
            for (c in list.orEmpty()) {
                val key = c.login.lowercase()
                val acc = merged.getOrPut(key) { Acc(c.login, c.avatarUrl, c.htmlUrl) }
                if (acc.avatarUrl.isBlank() && c.avatarUrl.isNotBlank()) acc.avatarUrl = c.avatarUrl
                acc.repos += RepoContribution(label, repo, c.contributions)
            }
        }

        val projectList = merged.values
            .map { acc ->
                val total = acc.repos.sumOf { it.commits }
                ContributorInfo(
                    login = acc.login,
                    avatarUrl = acc.avatarUrl,
                    profileUrl = acc.profileUrl,
                    totalContributions = total,
                    repos = acc.repos.sortedByDescending { it.commits },
                    isMaintainer = acc.login.equals("jiayuxuan123", ignoreCase = true),
                )
            }
            .sortedWith(
                compareByDescending<ContributorInfo> { it.isMaintainer }
                    .thenByDescending { it.totalContributions }
                    .thenBy { it.login.lowercase() }
            )

        val upstreamList = upstreamRaw.orEmpty()
            .take(12)
            .map { c ->
                ContributorInfo(
                    login = c.login,
                    avatarUrl = c.avatarUrl,
                    profileUrl = c.htmlUrl,
                    totalContributions = c.contributions,
                    repos = listOf(RepoContribution("YunX", UPSTREAM_REPO, c.contributions)),
                    isMaintainer = c.login.equals("CYQawa", ignoreCase = true),
                )
            }

        val finalUpstream = if (upstreamList.isNotEmpty()) {
            upstreamList
        } else {
            cached?.upstreamContributors.orEmpty()
        }

        val bundle = ContributorsBundle(
            projectContributors = projectList,
            upstreamContributors = finalUpstream,
            fetchedAtMs = System.currentTimeMillis(),
            fromCache = false,
            partialError = errors.firstOrNull()?.takeIf { projectResults.any { r -> r.third == null } },
        )
        saveCache(context, bundle, updatedEtags)
        Result.success(bundle)
    }

    suspend fun loadThirdPartyCatalog(context: Context): List<ThirdPartyLibrary> = withContext(Dispatchers.IO) {
        cachedCatalog?.let { return@withContext it }
        val raw = runCatching {
            context.assets.open("licenses/third_party_catalog.json").bufferedReader(Charsets.UTF_8).use { it.readText() }
        }.getOrNull() ?: return@withContext emptyList()
        val arr = runCatching { JSONArray(raw) }.getOrNull() ?: return@withContext emptyList()
        val list = buildList(arr.length()) {
            for (i in 0 until arr.length()) {
                val o = arr.optJSONObject(i) ?: continue
                add(
                    ThirdPartyLibrary(
                        id = o.optString("id"),
                        name = o.optString("name"),
                        version = o.optString("version"),
                        author = o.optString("author"),
                        category = o.optString("category"),
                        platform = o.optString("platform", "all"),
                        spdx = o.optString("spdx"),
                        summary = o.optString("summary"),
                        url = o.optString("url"),
                        licenseFile = o.optString("licenseFile"),
                    )
                )
            }
        }
        cachedCatalog = list
        list
    }

    suspend fun loadLicenseText(context: Context, assetRelativePath: String): String = withContext(Dispatchers.IO) {
        licenseTextCache[assetRelativePath]?.let { return@withContext it }
        val text = runCatching {
            context.assets.open("licenses/$assetRelativePath").bufferedReader(Charsets.UTF_8).use { it.readText() }
        }.getOrElse { "未能读取内置许可文件：licenses/$assetRelativePath" }
        licenseTextCache[assetRelativePath] = text
        text
    }

    private fun readCachedEtags(context: Context): Map<String, String> {
        val file = File(context.filesDir, CACHE_FILE)
        if (!file.isFile) return emptyMap()
        return runCatching {
            val obj = JSONObject(file.readText(Charsets.UTF_8)).optJSONObject("etags") ?: return@runCatching emptyMap()
            buildMap {
                obj.keys().forEach { k ->
                    val v = obj.optString(k, "").trim()
                    if (v.isNotBlank()) put(k, v)
                }
            }
        }.getOrDefault(emptyMap())
    }

    private fun saveCache(context: Context, bundle: ContributorsBundle, etags: Map<String, String> = emptyMap()) {
        runCatching {
            val root = JSONObject().apply {
                put("fetchedAtMs", bundle.fetchedAtMs)
                put("projectContributors", encodeList(bundle.projectContributors))
                put("upstreamContributors", encodeList(bundle.upstreamContributors))
                if (etags.isNotEmpty()) {
                    put("etags", JSONObject().apply { etags.forEach { (k, v) -> put(k, v) } })
                }
            }
            val tmp = File(context.filesDir, "$CACHE_FILE.tmp")
            val dst = File(context.filesDir, CACHE_FILE)
            tmp.writeText(root.toString(), Charsets.UTF_8)
            if (!tmp.renameTo(dst)) {
                dst.writeText(root.toString(), Charsets.UTF_8)
                tmp.delete()
            }
        }
    }

    private fun encodeList(items: List<ContributorInfo>): JSONArray = JSONArray().apply {
        items.forEach { c ->
            put(
                JSONObject().apply {
                    put("login", c.login)
                    put("avatarUrl", c.avatarUrl)
                    put("profileUrl", c.profileUrl)
                    put("totalContributions", c.totalContributions)
                    put("isMaintainer", c.isMaintainer)
                    put("repos", JSONArray().apply {
                        c.repos.forEach { r ->
                            put(
                                JSONObject().apply {
                                    put("repoLabel", r.repoLabel)
                                    put("repoFullName", r.repoFullName)
                                    put("commits", r.commits)
                                }
                            )
                        }
                    })
                }
            )
        }
    }

    private fun parseBundle(root: JSONObject, fromCache: Boolean): ContributorsBundle {
        fun parseList(arr: JSONArray?): List<ContributorInfo> {
            if (arr == null) return emptyList()
            return buildList(arr.length()) {
                for (i in 0 until arr.length()) {
                    val o = arr.optJSONObject(i) ?: continue
                    val reposArr = o.optJSONArray("repos")
                    val repos = buildList {
                        if (reposArr != null) {
                            for (j in 0 until reposArr.length()) {
                                val r = reposArr.optJSONObject(j) ?: continue
                                add(
                                    RepoContribution(
                                        repoLabel = r.optString("repoLabel"),
                                        repoFullName = r.optString("repoFullName"),
                                        commits = r.optInt("commits", 0),
                                    )
                                )
                            }
                        }
                    }
                    add(
                        ContributorInfo(
                            login = o.optString("login"),
                            avatarUrl = o.optString("avatarUrl"),
                            profileUrl = o.optString("profileUrl"),
                            totalContributions = o.optInt("totalContributions", 0),
                            repos = repos,
                            isMaintainer = o.optBoolean("isMaintainer", false),
                        )
                    )
                }
            }
        }
        return ContributorsBundle(
            projectContributors = parseList(root.optJSONArray("projectContributors")),
            upstreamContributors = parseList(root.optJSONArray("upstreamContributors")),
            fetchedAtMs = root.optLong("fetchedAtMs", 0L),
            fromCache = fromCache,
        )
    }
}
