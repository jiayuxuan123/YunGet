package com.yunget.app.data.update

import android.app.Activity
import android.content.ClipData
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import com.yunget.app.data.download.DownloadSource
import com.yunget.app.data.network.GitHubTokenStore
import com.yunget.app.data.network.HttpClients
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.withContext
import okhttp3.Request
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import java.util.concurrent.TimeUnit

/**
 * GitHub Release 更新检测。
 *
 * ## 为什么不用 `/releases/latest`（2026-09-29 修复）
 *
 * GitHub 的 `latest` 接口**按设计只返回已发布（非预发布、非草稿）的最新版**——
 * 预发布版（prerelease）永远不在其中。于是产生了一个真实故障：
 *
 * | 接口 | 返回 |
 * |---|---|
 * | `/releases/latest` | `v2.6.7`（把预发布都跳过了） |
 * | `/releases?per_page=30` | `v2.6.9`(prerelease)、`v2.6.7`、… |
 *
 * 用户装了 2.6.9 测试版后，检查更新反而提示"已是最新"（因为线上"最新"=2.6.7）。
 * 修法：改用列表接口，自行按**版本号**（而非发布时间）取最大的那个。
 *
 * 按版本号而非发布时间，是因为发布顺序不保证等于版本顺序
 * （补发旧版本、撤回重发都会打乱时间线）。
 */
object UpdateChecker {

    /** 官网 Cloudflare Release 元数据镜像（国内免代理秒开，失败自动回退 GitHub API） */
    const val RELEASES_MIRROR_URL = "https://yunget.yunl.us.ci/assets/releases.json"

    /** GitHub 零配额 Release Atom 订阅源（走 github.com，不计入 api.github.com 60 次/小时限额，仓库发版秒级更新） */
    const val RELEASES_ATOM_URL = "https://github.com/jiayuxuan123/YunGet/releases.atom"

    /** 官网 Cloudflare 下载直链镜像前缀（优先通道，保留 cdn.gh-proxy.org 与 GitHub 原链回退） */
    const val DOWNLOAD_EDGE_PREFIX = "https://dl.yunl.us.ci/yunget/releases/download"

    /**
     * 列表接口：一次取最近 30 个 release（含预发布），按版本号挑最大者。
     *
     * 取 30 个是本项目的发布节奏（rc 迭代密集）下的经验值 ——
     * 再多也只是徒增响应体积，30 个足够覆盖到"比当前版本新的那个"。
     */
    private const val RELEASES_LIST_URL =
        "https://api.github.com/repos/jiayuxuan123/YunGet/releases?per_page=30"

    /**
     * 任意仓库的 Release 列表接口（Gopeed 内核仓库等参数化调用用）。
     * @param repo `owner/name` 形式
     */
    private fun releasesListUrl(repo: String): String =
        "https://api.github.com/repos/$repo/releases?per_page=30"

    /** GitHub 下载加速镜像站前缀（国内直连 GitHub 慢/失败时的兜底下载通道） */
    const val MIRROR_PREFIX = "https://cdn.gh-proxy.org/"

    /** 把 GitHub release 直链转成镜像站直链：`<前缀><原直链>`；前缀未配置时用内置默认 */
    fun mirrorUrl(url: String, prefix: String = MIRROR_PREFIX): String = prefix + url

    /** 构造官网 Cloudflare 边缘下载镜像直链 */
    fun edgeDownloadUrl(tag: String, assetName: String): String {
        val cleanTag = tag.trim()
        val cleanName = assetName.trim()
        if (cleanTag.isBlank() || cleanName.isBlank()) return ""
        return "$DOWNLOAD_EDGE_PREFIX/$cleanTag/$cleanName"
    }

    /** 更新 APK 下载计划：主链接 + 回退链接 + 候选源 + 可选 SHA-256 */
    data class UpdateDownloadPlan(
        val primaryUrl: String,
        val fallbackUrl: String,
        val altSources: List<DownloadSource>,
        val expectedSha256: String?,
    )

    /**
     * 为目标更新包生成下载源优先级：
     * - 默认优先走 Cloudflare 边缘直链 `dl.yunl.us.ci`，回退 `cdn.gh-proxy.org` 与 GitHub 原链；
     * - 当用户点击"使用镜像站下载"时优先 `cdn.gh-proxy.org`，保留边缘直链与 GitHub 原链回退。
     */
    fun buildDownloadPlan(
        release: Release,
        asset: Asset,
        preferGhProxy: Boolean = false,
    ): UpdateDownloadPlan {
        val edge = edgeDownloadUrl(release.tagName, asset.name)
        val ghProxy = asset.downloadUrl.takeIf { it.isNotBlank() }?.let { mirrorUrl(it) }.orEmpty()
        val direct = asset.downloadUrl.trim()
        val ordered = if (preferGhProxy) {
            listOf(ghProxy, edge, direct)
        } else {
            listOf(edge, ghProxy, direct)
        }.filter { it.isNotBlank() }.distinct()
        return UpdateDownloadPlan(
            primaryUrl = ordered.firstOrNull().orEmpty(),
            fallbackUrl = ordered.getOrNull(1).orEmpty(),
            altSources = ordered.drop(2).map { DownloadSource(it, emptyMap()) },
            expectedSha256 = extractSha256(asset.sha256 ?: asset.digest),
        )
    }

    /**
     * Release 说明里「网盘下载」条目的匹配规则，形如：
     * `[网盘下载](https://pan.quark.cn/s/a7287ee935cb)`
     * 命中时客户端把主按钮切成「网盘更新」（走内置解析下载），GitHub 直链退到次级入口。
     *
     * Gopeed 内核仓库同样用这个约定发布网盘镜像，所以这条规则不只服务于应用自身更新。
     */
    private val NETDISK_LINK_REGEX = Regex("""\[网盘下载\]\s*\(\s*(https?://[^)\s]+?)\s*\)""")

    /** 从 Release 说明正文里提取「网盘下载」链接；没有该条目时返回 null */
    fun netdiskDownloadUrl(body: String): String? =
        NETDISK_LINK_REGEX.find(body)
            ?.groupValues
            ?.getOrNull(1)
            ?.trim()
            ?.takeIf { it.isNotBlank() }

    data class Asset(
        val name: String,
        val downloadUrl: String,
        /** 资产大小（GitHub API / releases.json 的 size，字节）；缺省 0 = 未知 */
        val size: Long = 0L,
        /** 资产摘要，形如 `sha256:xxxx`；缺省空串 = 未知 */
        val digest: String = "",
        /** 规范化后的 64 位小写 SHA-256（来自 releases.json `sha256` 或 GitHub `digest`） */
        val sha256: String? = extractSha256(digest),
    )

    data class Release(
        val tagName: String,
        val body: String,
        val assets: List<Asset>,
        val publishedAt: String,
        /** 是否为预发布（测试版）。宿主可据此在提示里标明"测试版"。 */
        val prerelease: Boolean = false,
        /** Release 页面地址（html_url / url），供「打开 GitHub 页面」跳浏览器；缺省空串 */
        val htmlUrl: String = "",
        /** 发布标题（可选） */
        val name: String = "",
    )

    private val knownAbis = listOf("arm64-v8a", "armeabi-v7a", "armeabi", "x86_64", "x86")

    /**
     * Pick the APK that the current device can actually install.
     *
     * Even when only a single APK exists in the release, validate its ABI suffix so
     * an x86_64 or armeabi-v7a-incompatible build is never offered to the wrong device;
     * universal or non-ABI-suffixed legacy APKs are always accepted as fallback.
     */
    fun selectApk(release: Release, supportedAbis: List<String>): Asset? {
        val apks = release.assets.filter { it.name.endsWith(".apk", ignoreCase = true) && !it.name.contains("kernel", ignoreCase = true) }
        if (apks.isEmpty()) return null

        val deviceAbis = supportedAbis.map { it.trim().lowercase() }.filter { it.isNotBlank() }
        for (abi in deviceAbis) {
            apks.firstOrNull { assetHasAbi(it.name, abi) }?.let { return it }
        }
        for (abi in deviceAbis) {
            for (fallback in compatible32BitFallbacks(abi)) {
                apks.firstOrNull { assetHasAbi(it.name, fallback) }?.let { return it }
            }
        }
        return apks.firstOrNull { asset ->
            asset.name.contains("universal", ignoreCase = true) ||
                knownAbis.none { assetHasAbi(asset.name, it) }
        }
    }

    private fun assetHasAbi(name: String, abi: String): Boolean {
        // 分隔符也可能是更长 ABI 的一部分，不能把 64 位包当作 x86 等短名包。
        val suffixGuard = when (abi.lowercase()) {
            "x86" -> "(?!_64(?:[-_.]|$))"
            "armeabi" -> "(?!-v7a(?:[-_.]|$))"
            else -> ""
        }
        val token = Regex(
            "(^|[-_.])${Regex.escape(abi.lowercase())}${suffixGuard}([-_.]|$)",
            RegexOption.IGNORE_CASE,
        )
        return token.containsMatchIn(name)
    }

    private fun compatible32BitFallbacks(abi: String): List<String> = when (abi) {
        "arm64-v8a" -> listOf("armeabi-v7a", "armeabi")
        "x86_64" -> listOf("x86")
        else -> emptyList()
    }

    /**
     * 筛选匹配「当前版本 -> 目标版本」及同一 ABI 的增量补丁资产（`.apk.ygdp`）。
     * 动态阈值约束：若差分补丁体积 >= 全量包 80%，直接放弃差分、返回 null 走全量包。
     */
    fun selectDeltaPatch(release: Release, targetApk: Asset, currentVersion: String): Asset? {
        val cur = currentVersion.trim().trimStart('v', 'V').lowercase()
        val target = release.tagName.trim().trimStart('v', 'V').lowercase()
        if (cur.isBlank() || target.isBlank() || cur == target) return null

        val abi = knownAbis.firstOrNull { assetHasAbi(targetApk.name, it) }
            ?: if (targetApk.name.contains("universal", ignoreCase = true)) "universal" else return null
        val wantName = "app-$abi-$cur-to-$target.apk.ygdp"
        val delta = release.assets.firstOrNull { it.name.equals(wantName, ignoreCase = true) } ?: return null
        if (targetApk.size > 0L && delta.size > 0L && delta.size * 100L >= targetApk.size * 80L) {
            return null
        }
        return delta
    }

    sealed interface DeltaMergeResult {
        data class Success(val apkFile: File) : DeltaMergeResult
        data class Failure(val reason: String) : DeltaMergeResult
    }

    sealed interface InstallLaunchResult {
        data object Launched : InstallLaunchResult
        data object NeedsUnknownSourcesPermission : InstallLaunchResult
        data class Failed(val reason: String) : InstallLaunchResult
    }

    /**
     * 尝试执行 Android APK 二进制增量更新（兼容旧签名，直接返回合并后文件或 null）。
     */
    suspend fun tryDownloadAndMergeDeltaApk(
        context: Context,
        release: Release,
        targetApk: Asset,
        preferGhProxy: Boolean = false,
    ): File? = when (val res = tryDownloadAndMergeDeltaApkDetailed(context, release, targetApk, preferGhProxy)) {
        is DeltaMergeResult.Success -> res.apkFile
        is DeltaMergeResult.Failure -> null
    }

    /**
     * 尝试执行 Android APK 二进制增量更新，支持实时下载进度/阶段回调并返回明确失败原因：
     * 1. 查找匹配且明显小于全量包的 `.apk.ygdp` 差分补丁；
     * 2. 下载补丁（回传实时字节/速度）并校验 `patch.sha256`；
     * 3. 读取本机 `applicationInfo.sourceDir`（旧 APK）流式合并输出完整新 APK；
     * 4. 校验合并后 APK 的 SHA-256、包名、versionCode 与签名证书一致；
     * 任意一步失败均清理临时文件并返回可读原因，由调用方无缝回退全量 APK 下载。
     */
    suspend fun tryDownloadAndMergeDeltaApkDetailed(
        context: Context,
        release: Release,
        targetApk: Asset,
        preferGhProxy: Boolean = false,
        onDownloadProgress: ((downloaded: Long, total: Long, speedBps: Long) -> Unit)? = null,
        onStage: ((String) -> Unit)? = null,
    ): DeltaMergeResult = withContext(Dispatchers.IO) {
        val currentVer = currentVersion(context)
        val delta = selectDeltaPatch(release, targetApk, currentVer)
            ?: return@withContext DeltaMergeResult.Failure("未匹配到增量补丁")
        val oldApkPath = runCatching { context.applicationInfo.sourceDir }.getOrNull().orEmpty()
        val oldApk = File(oldApkPath)
        if (!oldApk.isFile || !oldApk.canRead()) {
            return@withContext DeltaMergeResult.Failure("无法读取本机当前安装包")
        }

        val updateDir = File(context.cacheDir, "updates").apply { mkdirs() }
        val patchFile = File(updateDir, "${delta.name}.part")
        val mergedApk = File(updateDir, targetApk.name)
        val plan = buildDownloadPlan(release, delta, preferGhProxy = preferGhProxy)
        val candidates = buildList {
            if (plan.primaryUrl.isNotBlank()) add(plan.primaryUrl)
            if (plan.fallbackUrl.isNotBlank()) add(plan.fallbackUrl)
            plan.altSources.forEach { if (it.url.isNotBlank()) add(it.url) }
        }.distinct()
        if (candidates.isEmpty()) return@withContext DeltaMergeResult.Failure("无可用补丁下载地址")

        val client = HttpClients.apiClient().newBuilder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(45, TimeUnit.SECONDS)
            .callTimeout(180, TimeUnit.SECONDS)
            .build()

        var downloadedOk = false
        var lastDownloadErr = "补丁下载失败"
        for (url in candidates) {
            val attempt = runCatching {
                val req = Request.Builder().url(url).header("User-Agent", "YunGet").get().build()
                client.newCall(req).execute().use { resp ->
                    if (!resp.isSuccessful) {
                        error("HTTP ${resp.code}")
                    }
                    val body = resp.body ?: error("响应体为空")
                    val contentLen = body.contentLength().takeIf { it > 0L } ?: delta.size
                    val md = MessageDigest.getInstance("SHA-256")
                    var totalRead = 0L
                    var lastEmitMs = 0L
                    var speedWindowBytes = 0L
                    var speedWindowStartMs = System.nanoTime() / 1_000_000L
                    var currentSpeedBps = 0L

                    onDownloadProgress?.invoke(0L, contentLen, 0L)
                    FileOutputStream(patchFile).use { fos ->
                        body.byteStream().use { ins ->
                            val buf = ByteArray(64 * 1024)
                            while (true) {
                                val n = ins.read(buf)
                                if (n < 0) break
                                if (n > 0) {
                                    fos.write(buf, 0, n)
                                    md.update(buf, 0, n)
                                    totalRead += n
                                    speedWindowBytes += n
                                    val nowMs = System.nanoTime() / 1_000_000L
                                    val elapsedSpeed = nowMs - speedWindowStartMs
                                    if (elapsedSpeed >= 400L) {
                                        currentSpeedBps = (speedWindowBytes * 1000L) / elapsedSpeed
                                        speedWindowBytes = 0L
                                        speedWindowStartMs = nowMs
                                    }
                                    if (nowMs - lastEmitMs >= 120L) {
                                        lastEmitMs = nowMs
                                        onDownloadProgress?.invoke(totalRead, contentLen, currentSpeedBps)
                                    }
                                }
                            }
                        }
                    }
                    onDownloadProgress?.invoke(totalRead, if (contentLen > 0L) contentLen else totalRead, currentSpeedBps)
                    val actualPatchSha = md.digest().joinToString("") { "%02x".format(it) }
                    val expectedPatchSha = plan.expectedSha256
                    if (!expectedPatchSha.isNullOrBlank() && !actualPatchSha.equals(expectedPatchSha, ignoreCase = true)) {
                        patchFile.delete()
                        error("补丁 SHA-256 校验不匹配")
                    }
                }
            }
            if (attempt.isSuccess) {
                downloadedOk = true
                break
            }
            lastDownloadErr = attempt.exceptionOrNull()?.message ?: "补丁下载失败"
            patchFile.delete()
        }
        if (!downloadedOk) return@withContext DeltaMergeResult.Failure(lastDownloadErr)

        return@withContext try {
            onStage?.invoke("补丁下载完成，正在读取本机旧包并合并新安装包…")
            val targetExpectedSha = extractSha256(targetApk.sha256 ?: targetApk.digest)
            DeltaPatcher.applyPatch(
                oldFile = oldApk,
                patchFile = patchFile,
                outFile = mergedApk,
                expectedTargetSha256 = targetExpectedSha,
            )
            onStage?.invoke("正在校验合并后安装包的签名证书与版本…")
            if (!DeltaPatcher.verifyMergedApkIdentity(context, mergedApk)) {
                mergedApk.delete()
                DeltaMergeResult.Failure("合并后 APK 签名或版本校验未通过")
            } else {
                DeltaMergeResult.Success(mergedApk)
            }
        } catch (t: Throwable) {
            mergedApk.delete()
            DeltaMergeResult.Failure(t.message ?: "增量合并失败")
        } finally {
            patchFile.delete()
        }
    }

    /** 拉起系统安装器安装本地已校验的合并 APK（兼容布尔返回值） */
    fun launchApkInstaller(context: Context, apkFile: File): Boolean =
        launchApkInstallerDetailed(context, apkFile) == InstallLaunchResult.Launched

    /**
     * 直接拉起 Android 系统安装器安装本地已校验的合并 APK：
     * - 避免使用 `Intent.createChooser` 包装 `package-archive`（Android 11+ / 定制 ROM 易丢 URI 读授权）；
     * - 显式附加 `ClipData` 并按需向解析出的安装器包名授予 `FLAG_GRANT_READ_URI_PERMISSION`；
     * - 尽量复用前台 Activity 上下文启动，避免后台启动限制导致静默无效；
     * - 返回明确结果，绝不静默吞错。
     */
    fun launchApkInstallerDetailed(context: Context, apkFile: File): InstallLaunchResult {
        if (!apkFile.isFile) return InstallLaunchResult.Failed("合并后的安装包文件不存在")
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && !context.packageManager.canRequestPackageInstalls()) {
            val intent = Intent(
                Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                Uri.parse("package:${context.packageName}"),
            ).apply {
                if (context !is Activity) addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            runCatching { context.startActivity(intent) }
            return InstallLaunchResult.NeedsUnknownSourcesPermission
        }
        return try {
            val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", apkFile)
            val directIntent = Intent(Intent.ACTION_VIEW).apply {
                setDataAndType(uri, "application/vnd.android.package-archive")
                clipData = ClipData.newRawUri("YunGetUpdateApk", uri)
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                if (context !is Activity) addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            // 显式向可处理安装请求的系统组件授予 URI 只读权限，兼容部分严格校验 FileProvider 权限的 ROM
            runCatching {
                val resInfos = context.packageManager.queryIntentActivities(directIntent, PackageManager.MATCH_DEFAULT_ONLY)
                for (ri in resInfos) {
                    val pkg = ri.activityInfo?.packageName ?: continue
                    context.grantUriPermission(pkg, uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
                }
            }
            val launchedDirect = runCatching {
                context.startActivity(directIntent)
            }
            if (launchedDirect.isSuccess) {
                InstallLaunchResult.Launched
            } else {
                // 兜底尝试 ACTION_INSTALL_PACKAGE（部分老定制系统仅注册该 Action）
                @Suppress("DEPRECATION")
                val fallbackIntent = Intent(Intent.ACTION_INSTALL_PACKAGE).apply {
                    data = uri
                    clipData = ClipData.newRawUri("YunGetUpdateApk", uri)
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    if (context !is Activity) addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                }
                context.startActivity(fallbackIntent)
                InstallLaunchResult.Launched
            }
        } catch (t: Throwable) {
            InstallLaunchResult.Failed(t.message ?: t::class.java.simpleName)
        }
    }

    /** 更新检测结果：失败时带上可读原因（HTTP 码 / 异常信息），既写 E 级日志也直接给用户提示 */
    sealed class CheckResult {
        data class Success(val release: Release) : CheckResult()
        data class Failure(val reason: String) : CheckResult()
    }

    /**
     * 比较两个版本号：v1 > v2 返回正数，v1 < v2 返回负数，相等返回 0。
     *
     * 支持预发布后缀（`2.6.9` / `2.6.9-rc1` / `2.6.9-dev12`）：
     * 按 semver 的约定，**有预发布后缀的比没有的小**（2.6.9-rc1 < 2.6.9），
     * 同后缀则按其中的数字比较（2.6.9-rc2 > 2.6.9-rc1）。
     *
     * 【为什么需要】本项目的测试版用 `-devN` / `-rcN` 命名（如 2.6.9-dev12）。
     * 若不识别后缀，`2.6.9-dev12` 与 `2.6.9` 会被判为相等，
     * 于是"从 dev12 升级到正式版"这类更新会检测不到。
     */
    fun compareVersions(v1: String, v2: String): Int {
        val (base1, pre1) = splitVersion(v1)
        val (base2, pre2) = splitVersion(v2)

        // 先比数字部分
        val maxLength = maxOf(base1.size, base2.size)
        for (i in 0 until maxLength) {
            val n1 = base1.getOrNull(i) ?: 0
            val n2 = base2.getOrNull(i) ?: 0
            if (n1 != n2) return n1 - n2
        }

        // 数字部分相同：无后缀 > 有后缀（2.6.9 > 2.6.9-rc1）
        if (pre1 == null && pre2 == null) return 0
        if (pre1 == null) return 1
        if (pre2 == null) return -1

        // 都有后缀：按"字母部分 + 数字部分"比较（dev9 < dev12，rc1 < rc2）
        val preParts1 = splitPre(pre1)
        val preParts2 = splitPre(pre2)
        val maxPre = maxOf(preParts1.size, preParts2.size)
        for (i in 0 until maxPre) {
            val (nameA, numA) = preParts1.getOrNull(i) ?: ("" to 0)
            val (nameB, numB) = preParts2.getOrNull(i) ?: ("" to 0)
            val byName = nameA.compareTo(nameB)
            if (byName != 0) return byName
            if (numA != numB) return numA - numB
        }
        return 0
    }

    /**
     * 把预发布后缀拆成 (字母段, 数字段) 的序列。
     *
     * `dev12` → [(dev,12)]；`rc1.2` → [(rc,1),("",2)]。
     * **必须把字母与数字分开比**：直接按字符串比会得出 `dev9 > dev12`
     * （字典序里 '9' > '1'），与直觉和 semver 都相反。
     */
    private fun splitPre(pre: String): List<Pair<String, Int>> =
        pre.split('.', '-')
            .flatMap { seg ->
                val m = Regex("^([a-zA-Z]*)(\\d*)$").find(seg)
                if (m == null) {
                    listOf(seg.lowercase() to 0)
                } else {
                    val name = m.groupValues[1].lowercase()
                    val num = m.groupValues[2].toIntOrNull() ?: 0
                    if (name.isEmpty() && num == 0) emptyList() else listOf(name to num)
                }
            }

    /** 把 `v2.6.9-dev12` 拆成 ([2,6,9], "dev12")；无后缀时第二项为 null，并按 SemVer §10 忽略 `+build` 元数据。 */
    private fun splitVersion(v: String): Pair<List<Int>, String?> {
        val s = v.trim().trimStart('v', 'V').substringBefore('+').trim()
        val idx = s.indexOf('-')
        val base = if (idx < 0) s else s.substring(0, idx)
        val pre = if (idx < 0) null else s.substring(idx + 1).takeIf { it.isNotBlank() }
        return base.split(".").map { it.trim().toIntOrNull() ?: 0 } to pre
    }

    /** 当前应用版本号（packageManager.versionName） */
    fun currentVersion(context: Context): String =
        runCatching {
            context.packageManager.getPackageInfo(context.packageName, 0).versionName
        }.getOrNull() ?: "1.0"

    /** 规范化 SHA-256 摘要（去除 `sha256:` 前缀并校验 64 位十六进制）；非法返回 null */
    internal fun extractSha256(raw: String?): String? {
        if (raw.isNullOrBlank()) return null
        val cleaned = raw.trim()
            .removePrefix("sha256:")
            .removePrefix("SHA256:")
            .trim()
            .lowercase()
        return cleaned.takeIf { it.length == 64 && it.all { ch -> ch in '0'..'9' || ch in 'a'..'f' } }
    }

    /** 校验已保存文件（File 路径或 content:// Uri）的 SHA-256 是否与预期摘要一致 */
    suspend fun verifyFileSha256(
        context: Context,
        savePath: String,
        expectedSha256: String,
    ): Boolean = withContext(Dispatchers.IO) {
        val expected = extractSha256(expectedSha256) ?: return@withContext false
        runCatching {
            val stream = if (savePath.startsWith("content://")) {
                context.contentResolver.openInputStream(Uri.parse(savePath))
            } else {
                val file = File(savePath)
                if (!file.isFile) null else file.inputStream()
            } ?: return@withContext false
            stream.use { input ->
                val md = MessageDigest.getInstance("SHA-256")
                val buf = ByteArray(64 * 1024)
                while (true) {
                    val n = input.read(buf)
                    if (n < 0) break
                    if (n > 0) md.update(buf, 0, n)
                }
                val actual = md.digest().joinToString("") { "%02x".format(it) }
                actual.equals(expected, ignoreCase = true)
            }
        }.getOrDefault(false)
    }

    private fun JSONObject.optNonNullString(key: String): String =
        if (!has(key) || isNull(key)) "" else optString(key, "").trim()

    private data class GitHubEtagCacheEntry(
        val etag: String?,
        val body: String,
        val fetchedAtMs: Long,
    )

    private const val GITHUB_RELEASES_TTL_MS = 15 * 60 * 1000L
    private val githubReleasesCache = java.util.concurrent.ConcurrentHashMap<String, GitHubEtagCacheEntry>()

    @Volatile
    private var githubRateLimitedUntilMs: Long = 0L

    /** 持久化/读取更新检查用的 ETag 与响应体（304 不消耗 GitHub 60 次/小时匿名配额） */
    private fun loadPersistedEtagCache(context: Context?, url: String): GitHubEtagCacheEntry? {
        githubReleasesCache[url]?.let { return it }
        val ctx = context ?: HttpClients.appContext ?: return null
        val prefs = runCatching { ctx.getSharedPreferences("yunget_update_gh_cache", Context.MODE_PRIVATE) }.getOrNull()
            ?: return null
        val key = url.hashCode().toString()
        val body = prefs.getString("body_$key", null)?.takeIf { it.isNotBlank() } ?: return null
        val etag = prefs.getString("etag_$key", null)?.takeIf { it.isNotBlank() }
        val ts = prefs.getLong("ts_$key", 0L)
        return GitHubEtagCacheEntry(etag = etag, body = body, fetchedAtMs = ts).also {
            githubReleasesCache[url] = it
        }
    }

    private fun savePersistedEtagCache(context: Context?, url: String, entry: GitHubEtagCacheEntry) {
        githubReleasesCache[url] = entry
        val ctx = context ?: HttpClients.appContext ?: return
        runCatching {
            val prefs = ctx.getSharedPreferences("yunget_update_gh_cache", Context.MODE_PRIVATE)
            val key = url.hashCode().toString()
            prefs.edit()
                .putString("body_$key", entry.body)
                .putString("etag_$key", entry.etag)
                .putLong("ts_$key", entry.fetchedAtMs)
                .apply()
        }
    }

    private val ATOM_TAG_REGEX = Regex("""/releases/tag/([^"'<>\s/?#]+)""")

    internal fun isPrereleaseTag(tag: String): Boolean {
        val clean = tag.trim().removePrefix("v").removePrefix("V")
        return clean.contains('-')
    }

    /** 从 GitHub `releases.atom` XML 提取符合通道条件的最高版本号（0 api.github.com 配额） */
    internal fun parseAtomLatestTag(xml: String, includePrerelease: Boolean): String? {
        var best: String? = null
        for (match in ATOM_TAG_REGEX.findAll(xml)) {
            val raw = match.groupValues.getOrNull(1)?.trim().orEmpty()
            val tag = runCatching { java.net.URLDecoder.decode(raw, "UTF-8") }.getOrDefault(raw).trim()
            if (tag.isBlank()) continue
            if (!includePrerelease && isPrereleaseTag(tag)) continue
            if (best == null || compareVersions(tag, best) > 0) {
                best = tag
            }
        }
        return best
    }

    private fun fetchAtomLatestTag(includePrerelease: Boolean): String? = runCatching {
        val client = HttpClients.apiClient().newBuilder()
            .connectTimeout(4, TimeUnit.SECONDS)
            .readTimeout(5, TimeUnit.SECONDS)
            .callTimeout(5, TimeUnit.SECONDS)
            .build()
        val req = Request.Builder()
            .url(RELEASES_ATOM_URL)
            .header("Accept", "application/atom+xml, application/xml, text/xml")
            .header("User-Agent", "YunGet")
            .get()
            .build()
        val body = client.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) return@runCatching null
            resp.body?.string() ?: return@runCatching null
        }
        parseAtomLatestTag(body, includePrerelease)
    }.getOrNull()

    /**
     * 获取最新 Release（按版本号取最大者）：
     * - 检查本应用更新（`repo` 为空）时，并发拉取官网 Cloudflare 镜像 `releases.json` 与零配额
     *   `github.com/.../releases.atom`（二者均不消耗 `api.github.com` 每小时 60 次限额）；
     * - 只有当官网镜像失败/为空，或者 `releases.atom` 明确发现比官网镜像更新的版本号时，
     *   才请求一次 `api.github.com/releases`（附带 ETag 与本地 Token）补齐完整资产与 SHA-256；
     * - 既保证仓库刚发版时秒级对齐（不被滞后的 CF 镜像遮挡），又保证常态下「每次启动检查」零 API 配额消耗。
     *
     * @param includePrerelease 是否包含预发布版（默认 false，对应设置项 `acceptPrereleaseUpdate`）
     * @param repo 目标仓库（`owner/name`）；为空时检查本应用自身更新
     * @param context 用于读取加密存储的 GitHub Token；缺省回退 [HttpClients.appContext]
     */
    suspend fun fetchLatestRelease(
        includePrerelease: Boolean = false,
        repo: String? = null,
        context: Context? = null,
    ): Release? = withContext(Dispatchers.IO) {
        if (!repo.isNullOrBlank()) return@withContext fetchFromGitHub(includePrerelease, repo, context)
        val mirrorDeferred = async { fetchFromMirror(includePrerelease) }
        val atomTagDeferred = async { fetchAtomLatestTag(includePrerelease) }
        val mirror = mirrorDeferred.await()
        val atomTag = atomTagDeferred.await()
        val needGitHubApi = mirror == null ||
            (atomTag != null && compareVersions(atomTag, mirror.tagName) > 0)
        if (!needGitHubApi) return@withContext mirror
        val github = fetchFromGitHub(includePrerelease, null, context)
        newestRelease(mirror, github)
    }

    internal fun newestRelease(mirror: Release?, github: Release?): Release? = when {
        mirror == null -> github
        github == null -> mirror
        compareVersions(github.tagName, mirror.tagName) > 0 -> github
        else -> mirror
    }

    private fun fetchFromMirror(includePrerelease: Boolean): Release? = runCatching {
        val mirrorClient = HttpClients.apiClient().newBuilder()
            .connectTimeout(8, TimeUnit.SECONDS)
            .readTimeout(10, TimeUnit.SECONDS)
            .callTimeout(12, TimeUnit.SECONDS)
            .build()
        val request = Request.Builder()
            .url(RELEASES_MIRROR_URL)
            .header("Accept", "application/json")
            .header("User-Agent", "YunGet")
            .get()
            .build()
        val body = mirrorClient.newCall(request).execute().use { resp ->
            if (!resp.isSuccessful) return@runCatching null
            resp.body?.string() ?: return@runCatching null
        }
        parseReleasesManifest(body, includePrerelease)
    }.getOrNull()

    private fun fetchFromGitHub(
        includePrerelease: Boolean,
        repo: String?,
        context: Context?,
    ): Release? = runCatching {
        val url = if (repo.isNullOrBlank()) RELEASES_LIST_URL else releasesListUrl(repo)
        val effectiveContext = context ?: HttpClients.appContext
        val token = effectiveContext?.let { ctx ->
            runCatching { GitHubTokenStore.getToken(ctx) }.getOrNull()
        }?.takeIf { it.isNotBlank() }

        val cached = loadPersistedEtagCache(effectiveContext, url)
        val now = System.currentTimeMillis()
        // 15 分钟内命中缓存直接复用，避免重启/频繁检查反复消耗匿名配额
        if (cached != null && now - cached.fetchedAtMs < GITHUB_RELEASES_TTL_MS) {
            return@runCatching parseGitHubReleases(cached.body, includePrerelease)
        }
        // 匿名且处于限流冷却期时，若无 ETag 则直接回退缓存/官网镜像，不继续空打 403
        if (token == null && now < githubRateLimitedUntilMs && cached?.etag.isNullOrBlank()) {
            return@runCatching cached?.body?.let { parseGitHubReleases(it, includePrerelease) }
        }

        val client = if (repo.isNullOrBlank()) {
            HttpClients.apiClient().newBuilder().callTimeout(5, TimeUnit.SECONDS).build()
        } else HttpClients.apiClient()
        val builder = Request.Builder()
            .url(url)
            .header("Accept", "application/vnd.github+json")
            .header("User-Agent", "YunGet")
            .get()
        if (!cached?.etag.isNullOrBlank()) {
            builder.header("If-None-Match", cached!!.etag!!)
        }
        if (token != null) {
            builder.header("Authorization", "Bearer $token")
        }
        val body = client.newCall(builder.build()).execute().use { resp ->
            when {
                resp.code == 304 && cached != null -> {
                    savePersistedEtagCache(effectiveContext, url, cached.copy(fetchedAtMs = now))
                    cached.body
                }
                (resp.code == 403 && resp.header("X-RateLimit-Remaining") == "0") || resp.code == 429 -> {
                    val resetMs = resp.header("X-RateLimit-Reset")?.trim()?.toLongOrNull()?.times(1000L)
                    githubRateLimitedUntilMs = if (resetMs != null && resetMs > now) {
                        minOf(resetMs, now + 10 * 60 * 1000L)
                    } else {
                        now + 5 * 60 * 1000L
                    }
                    cached?.body ?: return@runCatching null
                }
                !resp.isSuccessful -> return@runCatching cached?.body?.let { parseGitHubReleases(it, includePrerelease) }
                else -> {
                    githubRateLimitedUntilMs = 0L
                    val text = resp.body?.string() ?: return@runCatching null
                    savePersistedEtagCache(
                        effectiveContext,
                        url,
                        GitHubEtagCacheEntry(
                            etag = resp.header("ETag")?.takeIf { it.isNotBlank() } ?: cached?.etag,
                            body = text,
                            fetchedAtMs = now,
                        ),
                    )
                    text
                }
            }
        }
        parseGitHubReleases(body, includePrerelease)
    }.getOrNull()

    /** 解析官网 `releases.json`（含 `releases` 数组与可选 `latest` 回退对象） */
    internal fun parseReleasesManifest(body: String, includePrerelease: Boolean): Release? {
        val root = JSONObject(body)
        val arr = root.optJSONArray("releases")
        val candidates = buildList {
            if (arr != null && arr.length() > 0) {
                for (i in 0 until arr.length()) {
                    parseMirrorRelease(arr.optJSONObject(i), includePrerelease)?.let(::add)
                }
            } else {
                parseMirrorRelease(root.optJSONObject("latest"), includePrerelease)?.let(::add)
            }
        }
        return candidates.maxWithOrNull { a, b -> compareVersions(a.tagName, b.tagName) }
    }

    private fun parseMirrorRelease(json: JSONObject?, includePrerelease: Boolean): Release? {
        if (json == null) return null
        val isPrerelease = json.optBoolean("prerelease", false)
        if (!includePrerelease && isPrerelease) return null
        val tag = json.optNonNullString("tag")
        if (tag.isBlank()) return null
        val assets = buildList {
            json.optJSONArray("assets")?.let { arr ->
                for (j in 0 until arr.length()) {
                    val obj = arr.optJSONObject(j) ?: continue
                    val rawSha = obj.optNonNullString("sha256")
                    val normalizedSha = extractSha256(rawSha)
                    add(
                        Asset(
                            name = obj.optNonNullString("name"),
                            downloadUrl = obj.optNonNullString("url"),
                            size = obj.optLong("size"),
                            digest = normalizedSha?.let { "sha256:$it" } ?: "",
                            sha256 = normalizedSha,
                        )
                    )
                }
            }
        }
        return Release(
            tagName = tag,
            body = json.optNonNullString("summary"),
            assets = assets,
            publishedAt = json.optNonNullString("published"),
            prerelease = isPrerelease,
            htmlUrl = json.optNonNullString("url"),
            name = json.optNonNullString("name"),
        )
    }

    /** 解析 GitHub `/releases` 列表 JSON */
    internal fun parseGitHubReleases(body: String, includePrerelease: Boolean): Release? {
        val arr = JSONArray(body)
        val candidates = buildList {
            for (i in 0 until arr.length()) {
                val json = arr.optJSONObject(i) ?: continue
                // 草稿一律跳过（未发布，不该提示用户）
                if (json.optBoolean("draft")) continue
                val isPrerelease = json.optBoolean("prerelease")
                if (!includePrerelease && isPrerelease) continue
                val tag = json.optNonNullString("tag_name")
                if (tag.isBlank()) continue
                val assets = buildList {
                    json.optJSONArray("assets")?.let { a ->
                        for (j in 0 until a.length()) {
                            val obj = a.optJSONObject(j) ?: continue
                            val digest = obj.optNonNullString("digest")
                            add(
                                Asset(
                                    name = obj.optNonNullString("name"),
                                    downloadUrl = obj.optNonNullString("browser_download_url"),
                                    size = obj.optLong("size"),
                                    digest = digest,
                                    sha256 = extractSha256(digest),
                                )
                            )
                        }
                    }
                }
                add(
                    Release(
                        tagName = tag,
                        body = json.optNonNullString("body"),
                        assets = assets,
                        publishedAt = json.optNonNullString("published_at"),
                        prerelease = isPrerelease,
                        htmlUrl = json.optNonNullString("html_url"),
                        name = json.optNonNullString("name"),
                    )
                )
            }
        }
        // 按**版本号**取最大（不用发布时间：补发/撤回会打乱时间线）
        return candidates.maxWithOrNull { a, b -> compareVersions(a.tagName, b.tagName) }
    }
}
