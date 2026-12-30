package com.yunget.app.ui.screens.extensionhub

import com.yunget.app.data.plugin.creator.WaterfallSpan
import java.io.File

/**
 * 零噪音消费级列表行模型：
 * 严禁包含技术 ID（provider.* / wasm.*）、SHA-256 哈希或英文权限缩写。
 */
data class ExtensionRowUiModel(
    val id: String,
    val displayName: String,
    val versionText: String,
    val sourceBadge: String,
    val statusBadge: String,
    val summary: String,
    val enabled: Boolean,
    val hasUpdate: Boolean = false,
)

private val FRIENDLY_META = mapOf(
    "provider.quark" to ("夸克网盘" to "支持分享解析、目录浏览、上传与高速直链续链"),
    "provider.uc" to ("UC 网盘" to "支持分享解析、目录管理与直链下载"),
    "provider.baidu" to ("百度网盘" to "支持分享解析、目录浏览与转存下载"),
    "provider.aliyun" to ("阿里云盘" to "支持公开分享浏览与高速直链解析"),
    "provider.lanzou" to ("蓝奏云" to "支持分享解析、密码提取与文件管理"),
    "provider.ilanzou" to ("蓝奏优享" to "支持分享解析与多目录文件管理"),
    "provider.xunlei" to ("迅雷云盘" to "支持分享解析、口令与多账号下载"),
    "provider.pan123" to ("123 云盘" to "支持分享解析、目录管理与直链下载"),
    "provider.pan115" to ("115 网盘" to "支持分享解析与网盘目录管理"),
    "provider.mobile139" to ("中国移动云盘" to "支持分享解析、口令与文件管理"),
    "wasm.filename-sanitizer" to ("文件名清洗与分卷识别" to "安全清理非法字符并自动分组分卷包"),
    "wasm.link-fingerprint" to ("链接归一化与指纹" to "去除追踪参数并生成稳定去重指纹"),
    "engine.aria2-bridge" to ("aria2 下载引擎" to "连接本机 aria2 提供多协议下载"),
    "engine.ytdlp-bridge" to ("yt-dlp 视频引擎" to "辅助解析音视频站点资源"),
    "userscript.web-media-helper" to ("网页媒体嗅探" to "识别网页音视频并一键转交云取"),
)

private val TECH_NOISE_TOKENS = listOf(
    "SHA-256", "sha-256", "provider.", "wasm.", "engine.", "parser.", "strategy.", "postprocess.", "userscript."
)

private fun cleanText(raw: String): String {
    val t = raw.trim()
    return if (TECH_NOISE_TOKENS.any { t.contains(it) }) "" else t
}

fun toZeroNoiseRowModel(
    id: String,
    rawName: String,
    version: String,
    sourceKind: String,
    trustLevel: String,
    enabled: Boolean,
    lastError: String = "",
    hasUpdate: Boolean = false,
): ExtensionRowUiModel {
    val preset = FRIENDLY_META[id.trim()]
    val displayName = cleanText(rawName).takeIf { it.isNotEmpty() && it != id }
        ?: preset?.first
        ?: "自定义扩展"
    val sourceBadge = when {
        trustLevel.equals("official", true) -> "官方"
        trustLevel.equals("verified", true) -> "认证"
        sourceKind.equals("modpack", true) -> "整合包"
        sourceKind.equals("local", true) || sourceKind.equals("editor", true) -> "本地"
        else -> "社区"
    }
    val statusBadge = when {
        lastError.isNotBlank() -> "需关注"
        hasUpdate -> "有更新"
        enabled -> "运行中"
        else -> "已停用"
    }
    val summary = preset?.second ?: when (sourceKind.lowercase()) {
        "modpack" -> "随整合包安装的扩展组件"
        "local", "editor" -> "从本地导入的自定义扩展"
        else -> "点击查看功能说明与权限设置"
    }
    val verText = version.trim().takeIf { it.isNotEmpty() }?.let { "v${it.removePrefix("v")}" }.orEmpty()
    return ExtensionRowUiModel(
        id = id,
        displayName = displayName,
        versionText = verText,
        sourceBadge = sourceBadge,
        statusBadge = statusBadge,
        summary = summary,
        enabled = enabled,
        hasUpdate = hasUpdate,
    )
}

data class HumanizedCapability(
    val key: String,
    val title: String,
    val description: String,
    val highRisk: Boolean,
)

fun humanizeCapability(key: String): HumanizedCapability = when (key.trim().lowercase()) {
    "http", "network" -> HumanizedCapability(key, "网络访问", "仅允许访问已授权域名", false)
    "storage" -> HumanizedCapability(key, "本地配置", "保存本扩展的独立偏好设置", false)
    "account" -> HumanizedCapability(key, "账号凭据", "仅访问你指定平台的绑定账号", true)
    "fs" -> HumanizedCapability(key, "文件读写", "仅限访问已授权的下载或输出目录", true)
    "webview" -> HumanizedCapability(key, "网页交互", "在受限页面中辅助登录或获取参数", true)
    "strategy" -> HumanizedCapability(key, "下载策略", "调整连接数与重试等待建议", false)
    "ui" -> HumanizedCapability(key, "界面面板", "在详情页中展示设置表单", false)
    "timer" -> HumanizedCapability(key, "定时任务", "按周期刷新目录或检查状态", false)
    else -> HumanizedCapability(key, "扩展能力", "受宿主最小权限规则约束", false)
}

data class UpgradeDiffWarning(
    val requiresConfirmation: Boolean,
    val addedCapabilities: List<HumanizedCapability>,
    val addedHosts: List<String>,
    val headline: String,
)

fun computeUpgradeWarning(
    oldCaps: Set<String>,
    newCaps: Set<String>,
    oldHosts: Set<String>,
    newHosts: Set<String>,
): UpgradeDiffWarning {
    val addedCaps = newCaps.map { it.trim().lowercase() }
        .filter { it.isNotEmpty() && !oldCaps.map { c -> c.trim().lowercase() }.contains(it) }
        .map(::humanizeCapability)
    val addedHosts = newHosts.map { it.trim().lowercase() }
        .filter { it.isNotEmpty() && !oldHosts.map { h -> h.trim().lowercase() }.contains(it) }
        .sorted()
    val hasHighRisk = addedCaps.any { it.highRisk }
    val req = hasHighRisk || addedHosts.isNotEmpty() || addedCaps.isNotEmpty()
    val headline = when {
        hasHighRisk && addedHosts.isNotEmpty() -> "本次更新新增敏感权限与访问域名，请确认后再继续"
        hasHighRisk -> "本次更新申请更高权限，请确认后再继续"
        addedHosts.isNotEmpty() -> "本次更新新增网络访问域名，请确认后再继续"
        addedCaps.isNotEmpty() -> "本次更新新增功能权限，请确认"
        else -> "未新增敏感权限或访问域名"
    }
    return UpgradeDiffWarning(req, addedCaps, addedHosts, headline)
}

data class InstallPreviewUiModel(
    val fileName: String,
    val formatLabel: String,
    val trustLabel: String,
    val riskSummary: String,
    val allowInstall: Boolean,
)

fun inspectInstallPreview(filePath: String): InstallPreviewUiModel {
    val name = File(filePath.trim()).name
    val ext = name.substringAfterLast('.', "").lowercase()
    return when (ext) {
        "ygpack" -> InstallPreviewUiModel(name, "整合包", "安装前核验签名与内容摘要", "将预览新增/升级差异，不会包含或上传账号密码", true)
        "js" -> InstallPreviewUiModel(name, "脚本扩展", "运行在隔离脚本沙箱中", "默认仅开放最小权限，敏感能力需你手动开启", true)
        "wasm" -> InstallPreviewUiModel(name, "编译扩展模块", "运行在线性内存沙箱中", "无默认网络、文件或账号权限，所有调用受宿主审批", true)
        "so", "dll", "dex", "jar" -> InstallPreviewUiModel(name, "原生扩展（手机端暂不支持）", "Android 端已禁用原生代码动态加载", "为保障稳定性，原生扩展仅在桌面端实验开关中提供", false)
        else -> InstallPreviewUiModel(name, "未知文件", "不受支持的安装格式", "仅支持 .ygpack、.js、.wasm 扩展文件", false)
    }
}

data class CancellableInstallState(
    val active: Boolean = false,
    val stage: String = "空闲",
    val logs: List<String> = emptyList(),
    val rolledBack: Boolean = false,
)

class CancellableInstallRunner {
    @Volatile
    private var cancelled = false
    var state: CancellableInstallState = CancellableInstallState()
        private set

    fun cancel() {
        cancelled = true
    }

    fun run(
        block: (isCancelled: () -> Boolean, log: (stage: String, line: String) -> Unit) -> Unit,
        rollback: () -> Unit,
    ): Boolean {
        cancelled = false
        val logs = ArrayList<String>()
        state = CancellableInstallState(active = true, stage = "准备中")
        return try {
            block({ cancelled }) { stage, line ->
                if (line.isNotBlank()) logs.add(line)
                state = CancellableInstallState(active = true, stage = stage, logs = logs.toList())
            }
            if (cancelled) {
                rollback()
                state = CancellableInstallState(active = false, stage = "已取消并还原", logs = logs.toList(), rolledBack = true)
                false
            } else {
                state = CancellableInstallState(active = false, stage = "已完成", logs = logs.toList())
                true
            }
        } catch (t: Throwable) {
            rollback()
            logs.add(t.message ?: "安装异常")
            state = CancellableInstallState(active = false, stage = "失败并已还原", logs = logs.toList(), rolledBack = true)
            false
        }
    }
}

data class ExtensionDetailUiModel(
    val row: ExtensionRowUiModel,
    val technicalId: String,
    val sha256: String,
    val capabilities: List<HumanizedCapability>,
    val canRollback: Boolean,
    val spans: List<WaterfallSpan> = emptyList(),
)
