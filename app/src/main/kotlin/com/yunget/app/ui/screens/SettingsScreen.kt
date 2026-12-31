package com.yunget.app.ui.screens

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ListItem
import androidx.compose.material3.Surface
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.semantics.toggleableState
import androidx.compose.ui.state.ToggleableState

import dev.turbodl.core.TurboHttpClients
import dev.turbodl.core.DnsMode
import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.content.ContextCompat
import android.content.Intent
import android.net.Uri
import android.os.PowerManager
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.ui.graphics.graphicsLayer
import com.yunget.app.ui.theme.effectsFast
import com.yunget.app.ui.theme.spatialDefault
import com.yunget.app.ui.theme.spatialFast
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Article
import androidx.compose.material.icons.automirrored.outlined.ReceiptLong
import androidx.compose.material.icons.outlined.Backup
import androidx.compose.material.icons.outlined.Analytics
import androidx.compose.material.icons.outlined.ChevronRight
import androidx.compose.material.icons.outlined.Checklist
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Memory
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Extension
import androidx.compose.material.icons.outlined.FolderOpen
import androidx.compose.material.icons.outlined.History
import androidx.compose.material.icons.outlined.Groups
import androidx.compose.material.icons.outlined.HelpOutline
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Layers
import androidx.compose.material.icons.outlined.Campaign
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Palette
import androidx.compose.material.icons.outlined.Power
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Restore
import androidx.compose.material.icons.outlined.Speed
import androidx.compose.material.icons.outlined.Storefront
import androidx.compose.material.icons.outlined.SystemUpdate
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.ManageAccounts
import androidx.compose.material.icons.outlined.VerifiedUser
import androidx.compose.material.icons.automirrored.outlined.TrendingUp
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material.icons.outlined.VolunteerActivism
import androidx.compose.material.icons.outlined.Campaign
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBarScrollBehavior
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import com.yunget.app.data.backup.AuthBackupManager
import com.yunget.app.data.backup.AuthCrypto
import com.yunget.app.data.backup.MigrationPrepManager
import com.yunget.app.ui.components.MigrationPrepDialog
import com.yunget.app.ui.components.WebDavBackupDialog
import com.yunget.app.data.download.DownloadSaver
import com.yunget.app.data.download.DownloadSource
import com.yunget.app.data.download.DownloadEngineRegistry
import com.yunget.app.data.download.EngineBuildInfo
import com.yunget.app.data.download.ThreadCountAdvice
import com.yunget.app.data.network.HttpClients
import com.yunget.app.data.plugin.PluginRepository
import com.yunget.app.data.prefs.SettingsRepository
import com.yunget.app.ui.theme.ThemeController
import com.yunget.app.ui.theme.LocalUiMetrics
import com.yunget.app.ui.components.SettingsSection
import com.yunget.app.ui.theme.AppUiStyle
import com.yunget.app.ui.theme.LocalAppUiStyle
import com.yunget.app.ui.theme.accentText
import com.yunget.app.ui.theme.motionTween
import com.yunget.app.data.update.UpdateChecker
import com.yunget.app.ui.SnackbarController
import com.yunget.app.util.LogExporter
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Switch
import androidx.compose.material3.TextButton
import com.yunget.app.data.search.SettingsSearchIndex
import com.yunget.app.ui.tour.TourController
import com.yunget.app.ui.tour.tourAnchor

/**
 * 「自动 DNS」在设置里的哨兵值。
 *
 * 它不是合法 URL，因此不会与用户自定义输入的 DoH 地址冲突；
 * 存进 SettingsRepository 后由下载管理器翻译成 `DnsMode.Auto`。
 */
private const val AUTO_DOH = "auto://best"



/** 兼容下载器可用的并发上限档位。 */
private val threadOptions = listOf(1, 2, 4, 8, 16, 32, 64, 128, 192, 256)

/**
 * 设置页：下载线程数设置 + 主题外观 + 检查更新 + 日志与网盘认证。
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun SettingsScreen(
    scrollBehavior: TopAppBarScrollBehavior,
    downloadThreads: Int,
    onThreadsChange: (Int) -> Unit,
    onThemeClick: () -> Unit,
    onAboutClick: () -> Unit,
    onSupportClick: () -> Unit,
    backupManager: AuthBackupManager,
    /** 用应用内置下载器下载更新 APK（主链接 + 文件名 + 回退源 + 可选 SHA-256），由 MainScreen 注入 DownloadManager */
    onDownloadUpdateApk: (
        url: String,
        fileName: String,
        fallbackUrl: String,
        altSources: List<DownloadSource>,
        expectedSha256: String?,
    ) -> Unit,
    /**
     * 【开发诊断】连接数扫描。
     *  - [onConnectionDiagnose] 启动一次（约 1 分钟，内部会更新下面两个 provider 的值）
     *  - [diagStatusProvider]  状态行：null=从未运行；"运行中 2/4：…"；"✅ 已完成 …"
     *  - [diagResultProvider]  上次结果全文（进程内保留，切页面不丢）
     * 由 MainScreen 注入 DownloadManager 的状态；只在隐藏开发菜单里调用。
     */
    onConnectionDiagnose: suspend (urlOverride: String?) -> Unit,
    /** 并发任务扫描（1/2/3 任务并行）：回答"多任务能不能叠加速度"。 */
    onConcurrentDiagnose: suspend () -> Unit,
    diagStatusProvider: () -> String?,
    diagResultProvider: () -> String?,
    /**
     * 当前正在用的连接数（取活跃任务里最大的那个）；没有任务在跑时为 null。
     *
     * 为什么要有这个：P15 的核心是"让用户看得见自己这个旋钮的实际效果"。
     * 设定值是 256 而引擎自适应收敛到 32，与设定值 32 实际用 32，
     * 对用户是完全不同的两件事 —— 只显示设定值会让前者以为引擎没生效。
     */
    activeConnectionsProvider: () -> Int? = { null },
    /** 打开实时日志页（日志系统升级）。 */
    onLogViewClick: () -> Unit = {},
    /** 打开公告与社区页（仓库里的 announcements.json + 讨论区入口）。 */
    onAnnouncementClick: () -> Unit = {},
    /** 打开原生常见问题汇总页（可离线搜索 + 跳转答题认证）。 */
    onFaqClick: () -> Unit = {},
    /** 备份或 WebDAV 恢复后回调（刷新外置网盘账号等主屏缓存）。 */
    onAccountsRestored: () -> Unit = {},
    /** 版本策略处于 RESTRICT 受限模式时拦截插件市场等在线功能入口。 */
    restrictOnlineFeatures: Boolean = false,
    onRestrictedFeatureClick: (() -> Unit)? = null,
    /** 打开本版 BiliPai 风格「更新内容」底部弹窗。 */
    onWhatsNewClick: () -> Unit = {},
    /** 打开全屏沉浸式「升级迁移与更新」页（由 MainScreen 承载，避免 Dialog 顶部灰条）。 */
    onMigrationPrepClick: (() -> Unit)? = null,
    /** 引擎/插件独立全屏二级页由 MainScreen 顶层 YunSubpageOverlay 承载（获得统一弹簧与预测性返回，且不与主 Scaffold 嵌套）。 */
    onDownloadEngineClick: (() -> Unit)? = null,
    onEngineAdvancedClick: (() -> Unit)? = null,
    onPluginsClick: (() -> Unit)? = null,
    onMarketClick: (() -> Unit)? = null,
    onManageAccountsClick: (() -> Unit)? = null,
    onCollectionsClick: (() -> Unit)? = null,
    onDevicePairingClick: (() -> Unit)? = null,
    tourController: TourController? = null,
    onTourNavigate: ((String) -> Unit)? = null,
    pendingHighlightKey: String? = null,
    onHighlightConsumed: () -> Unit = {},
    engineChoiceRevision: Int = 0,
    modifier: Modifier = Modifier
) {
    if (com.yunget.app.ui.theme.LocalAppUiStyle.current == com.yunget.app.ui.theme.AppUiStyle.CLASSIC) {
        com.yunget.app.ui.classic.SettingsScreen(
            scrollBehavior = scrollBehavior,
            downloadThreads = downloadThreads,
            onThreadsChange = onThreadsChange,
            onThemeClick = onThemeClick,
            onAboutClick = onAboutClick,
            onSupportClick = onSupportClick,
            backupManager = backupManager,
            onDownloadUpdateApk = onDownloadUpdateApk,
            onConnectionDiagnose = onConnectionDiagnose,
            onConcurrentDiagnose = onConcurrentDiagnose,
            diagStatusProvider = diagStatusProvider,
            diagResultProvider = diagResultProvider,
            activeConnectionsProvider = activeConnectionsProvider,
            onLogViewClick = onLogViewClick,
            onAnnouncementClick = onAnnouncementClick,
            onFaqClick = onFaqClick,
            onAccountsRestored = onAccountsRestored,
            restrictOnlineFeatures = restrictOnlineFeatures,
            onRestrictedFeatureClick = onRestrictedFeatureClick,
            onDownloadEngineClick = onDownloadEngineClick,
            onEngineAdvancedClick = onEngineAdvancedClick,
            onPluginsClick = onPluginsClick,
            onMarketClick = onMarketClick,
            onManageAccountsClick = onManageAccountsClick,
            onWhatsNewClick = onWhatsNewClick,
            onCollectionsClick = onCollectionsClick,
            onDevicePairingClick = onDevicePairingClick,
            engineChoiceRevision = engineChoiceRevision,
            modifier = modifier,
        )
        return
    }

    val ui = LocalUiMetrics.current
    val settingsListState = rememberLazyListState()
    var showThreadsDialog by remember { mutableStateOf(false) }
    var showProviderConcurrencyDialog by remember { mutableStateOf(false) }
    var showLogDialog by remember { mutableStateOf(false) }
    var searchQuery by remember { mutableStateOf("") }
    var showToursDialog by remember { mutableStateOf(false) }
    var highlightedKey by remember { mutableStateOf<String?>(null) }
    val searchHits = remember(searchQuery) { SettingsSearchIndex.search(searchQuery) }
    fun scrollIndexForKey(targetKey: String): Int = when (targetKey) {
        "collection_list", "watch_policy", "device_pairing" -> 3
        "save_dir", "threads", "speed_limit", "engine_switch" -> 4
        "plugins_list", "plugin_sources", "modpack_import", "github_token", "github_mirror", "proxy" -> 5
        "yunui_studio" -> 6
        "whats_new", "diag_log" -> 8
        else -> 0
    }
    LaunchedEffect(pendingHighlightKey) {
        val key = pendingHighlightKey ?: return@LaunchedEffect
        highlightedKey = key
        settingsListState.animateScrollToItem(scrollIndexForKey(key))
        onHighlightConsumed()
    }
    LaunchedEffect(tourController?.currentStep?.anchorId) {
        val anchor = tourController?.currentStep?.anchorId ?: return@LaunchedEffect
        val idx = scrollIndexForKey(anchor)
        if (idx > 0) {
            highlightedKey = anchor
            settingsListState.animateScrollToItem(idx)
        }
    }
    LaunchedEffect(highlightedKey) {
        if (highlightedKey != null) {
            delay(1500)
            highlightedKey = null
        }
    }
    // 检查更新结果（非空时弹更新对话框）与内联即时反馈状态
    var updateRelease by remember { mutableStateOf<UpdateChecker.Release?>(null) }
    var checkingUpdate by remember { mutableStateOf(false) }
    var updateCheckInlineStatus by remember { mutableStateOf<String?>(null) }
    // 网盘认证导出弹窗（AES 加密 + 导出范围）
    var showExportAuthDialog by remember { mutableStateOf(false) }
    // 网盘认证导入：加密文件内容（非空时弹解密密码框）
    var pendingImportContent by remember { mutableStateOf<String?>(null) }
    var showImportAuthDialog by remember { mutableStateOf(false) }
    var showWebDavDialog by remember { mutableStateOf(false) }
    // 本地状态：修改后立即刷新 UI，同时同步外部保存值
    var threads by remember { mutableStateOf(downloadThreads) }
    LaunchedEffect(downloadThreads) { threads = downloadThreads }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    // 下载保存目录（SAF）：本地状态驱动 UI 刷新，同时同步 SharedPreferences
    val settingsRepo = remember { SettingsRepository(context) }
    var providerSafeCapEnabled by remember { mutableStateOf(settingsRepo.providerSafeCapEnabled) }
    var providerThreadOverrides by remember { mutableStateOf(settingsRepo.providerThreadOverrides) }
    // 插件仓库：只用来给下面「插件」一行取已装/启用数量（插件页自己会再拿一份，各管各的）
    val pluginRepo = remember { PluginRepository(context) }
    var downloadDirUri by remember { mutableStateOf(settingsRepo.downloadDirUri) }
    // 隐藏开发调试：忽略 SSL 证书（抓包用，长按「关于云取」打开菜单）
    var ignoreSsl by remember { mutableStateOf(settingsRepo.ignoreSslCert) }
    var showDevMenu by remember { mutableStateOf(false) }
    // 下载引擎页（两套下载器切换、导入内核、引擎启停与状态）：独立全屏页，返回时同步副标题
    var showDownloadEngine by remember { mutableStateOf(false) }
    // 引擎高级参数：TurboDL 的真实旋钮（12 项）。
    // 此前它们只有代码没有入口 —— 值被硬编码在 buildConfig() 里，
    // 遇到 HTTP/2 塌缩、CDN 反复 503、按连接数封禁都没有自救手段。
    var showEngineAdvanced by remember { mutableStateOf(false) }
    var engineChoice by remember { mutableStateOf(settingsRepo.downloadEngine) }
    // 插件页（JS 脚本导入/启停/详情）：独立全屏页，入口紧挨着「下载引擎」
    var showPlugins by remember { mutableStateOf(false) }
    // 插件市场页（插件源管理 / 检查更新 / 从源安装）：与插件页并列的独立全屏页
    var showMarket by remember { mutableStateOf(false) }
    var showRestrictMarketDialog by remember { mutableStateOf(false) }
    // GitHub 镜像前缀：市场里插件源、更新检查与远程图片（支持页赞赏码等）共用。
    // 存草稿而不是直接读设置，是为了让"编辑中"与"已保存"分离 —— 取消不该已经改掉。
    var mirrorDraft by remember { mutableStateOf(settingsRepo.githubMirrorPrefix.orEmpty()) }
    var showMirrorDialog by remember { mutableStateOf(false) }
    var showGitHubTokenDialog by remember { mutableStateOf(false) }
    var hasGitHubToken by remember {
        mutableStateOf(com.yunget.app.data.network.GitHubTokenStore.hasToken(context))
    }
    // 插件副标题的计数：直接从插件仓库的 Flow 取，装上/卸掉/启停后这一行会自己更新，
    // 不必等用户进插件页再回来。Flow 记住：listInstalled() 每次返回新 Flow，不记会反复重启收集。
    val installedPluginsFlow = remember(pluginRepo) { pluginRepo.listInstalled() }
    val installedPlugins by installedPluginsFlow.collectAsStateWithLifecycle(emptyList())
    val pluginTotal = installedPlugins.size
    val pluginEnabled = installedPlugins.count { it.enabled }
    // 【开发诊断】连接数扫描。
    // 状态与结果**由管理器持有**，这里只做轮询展示 —— 否则用户切页面/退出设置页，
    // remember 里的状态就没了，"跑没跑完"根本无从判断（用户实报的正是这一点）。
    var diagStatus by remember { mutableStateOf<String?>(null) }
    var diagResult by remember { mutableStateOf<String?>(null) }
    var showDiagResultDialog by remember { mutableStateOf(false) }
    /**
     * 手动指定用于诊断的直链（可空）。
     *
     * 为什么需要：诊断要用一条**当前可用**的链接，而任务表存的是取链时刻的签名直链 ——
     * 网盘直链短时有效（夸克约 3 小时），过期后诊断只会报"没有链接可用的任务"。
     * 提供输入框后，用户可在"旧任务全过期"时贴一条新链接继续诊断。
     */
    var diagUrlInput by remember { mutableStateOf("") }
    val diagRunning = diagStatus?.startsWith("运行中") == true
    // 诊断本身由管理器持有；只有查看诊断时才轮询，日常设置页不持续唤醒。
    LaunchedEffect(showDevMenu, showDiagResultDialog) {
        diagStatus = diagStatusProvider()
        diagResult = diagResultProvider()
        if (showDevMenu || showDiagResultDialog) {
            while (true) {
                delay(700)
                diagStatus = diagStatusProvider()
                diagResult = diagResultProvider()
            }
        }
    }
    LaunchedEffect(Unit) { ignoreSsl = settingsRepo.ignoreSslCert }
    // 网络与下载策略（本地状态驱动 UI，同时同步 SharedPreferences）
    var maxConcurrent by remember { mutableStateOf(settingsRepo.maxConcurrentDownloads) }
    var speedLimitBps by remember { mutableStateOf(settingsRepo.downloadSpeedLimit) }
    var retryCount by remember { mutableStateOf(settingsRepo.downloadRetryCount) }
    var autoCategorize by remember { mutableStateOf(settingsRepo.autoCategorizeDownloads) }
    var conflictPolicy by remember { mutableStateOf(settingsRepo.fileConflictPolicy) }
    var autoInstallApk by remember { mutableStateOf(settingsRepo.autoInstallApk) }
    var expandFileRules by remember { mutableStateOf(false) }
    var showBackupMenuDialog by remember { mutableStateOf(false) }
    var showMigrationPrepDialog by remember { mutableStateOf(false) }
    var autoResolveOnPaste by remember { mutableStateOf(settingsRepo.autoResolveOnPaste) }
    var showHomeResolveHistory by remember { mutableStateOf(settingsRepo.showHomeResolveHistory) }
    var dohUrl by remember { mutableStateOf(settingsRepo.dohUrl) }
    var showConcurrencyDialog by remember { mutableStateOf(false) }
    var showSpeedDialog by remember { mutableStateOf(false) }
    var showRetryDialog by remember { mutableStateOf(false) }
    var showDohDialog by remember { mutableStateOf(false) }
    // 用户体验与系统适配：锁屏保持下载 / 通知栏速度
    var keepLocked by remember { mutableStateOf(settingsRepo.keepDownloadWhenLocked) }
    var showSpeed by remember { mutableStateOf(settingsRepo.notificationShowSpeed) }
    var showPercent by remember { mutableStateOf(settingsRepo.notificationShowPercent) }
    var showBatteryDialog by remember { mutableStateOf(false) }
    // 通知权限（Android 13+）：未授权时点击「通知栏下载进度」先申请，授权后生效
    val notifyPermLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        if (granted) {
            showSpeed = true
            settingsRepo.notificationShowSpeed = true
        }
    }
    val dirLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocumentTree()
    ) { uri ->
        if (uri != null) {
            // 持久授权：应用重启后仍可写（API19+；Android 10/11+ 分区存储必需）
            val flags = Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION
            runCatching { context.contentResolver.takePersistableUriPermission(uri, flags) }
            val uriStr = uri.toString()
            settingsRepo.downloadDirUri = uriStr
            settingsRepo.engineDownloadDir = com.yunget.app.util.StorageDirs.safTreeUriToRealPath(uriStr).orEmpty()
            downloadDirUri = uriStr
            SnackbarController.show("下载保存目录已更新")
        }
    }
    // 导入网盘认证文件选择器：选择后先判断是否加密备份，加密则弹密码框
    val importLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument()
    ) { uri ->
        if (uri != null) {
            scope.launch {
                // 【必须切 IO】读的是 DocumentsProvider（可能是网盘/远端），
                // 一次 binder IPC + 整文件读取；scope 是 rememberCoroutineScope() = 主线程。
                // 下面 importJson 本来就切了 IO，只有这里漏了。
                val text = withContext(Dispatchers.IO) {
                    runCatching {
                        context.contentResolver.openInputStream(uri)?.bufferedReader()?.use { it.readText() }
                    }.getOrNull()
                }
                if (text == null) {
                    SnackbarController.show("读取文件失败")
                    return@launch
                }
                if (AuthCrypto.isEncrypted(text)) {
                    // 加密备份：弹解密密码框
                    pendingImportContent = text
                    showImportAuthDialog = true
                } else {
                    // 明文备份：直接导入
                    val count = runCatching {
                        withContext(Dispatchers.IO) { backupManager.importJson(text) }
                    }.getOrElse { e ->
                        SnackbarController.show("导入失败：${e.message}")
                        return@launch
                    }
                    onAccountsRestored()
                    SnackbarController.show("已恢复 $count 个平台的认证信息")
                }
            }
        }
    }

    LaunchedEffect(engineChoiceRevision) {
        engineChoice = settingsRepo.downloadEngine
    }

    // 独立预览兜底：未传顶层托管回调时提前 return，防止双层 Scaffold 裁切；主流程走 MainScreen 顶层 YunSubpageOverlay。
    if (showDownloadEngine) {
        DownloadEngineScreen(
            onBack = {
                showDownloadEngine = false
                engineChoice = settingsRepo.downloadEngine
            },
            onOpenAnnouncement = {
                showDownloadEngine = false
                onAnnouncementClick()
            }
        )
        return
    }
    if (showEngineAdvanced) {
        EngineAdvancedScreen(onBack = { showEngineAdvanced = false }, modifier = modifier)
        return
    }
    if (showPlugins) {
        PluginsScreen(onBack = { showPlugins = false }, modifier = modifier)
        return
    }
    if (showMarket) {
        PluginMarketScreen(onBack = { showMarket = false }, modifier = modifier)
        return
    }

    val activeConns = activeConnectionsProvider()
    val supports512 = ThreadCountAdvice.supports512(settingsRepo)
    val shownThreads = if (supports512) threads else threads.coerceAtMost(SettingsRepository.COMPAT_DOWNLOAD_THREADS)
    val dirHealth = remember(downloadDirUri) {
        MigrationPrepManager.checkDownloadDirHealth(context, downloadDirUri)
    }
    val currentVersionName = remember { UpdateChecker.currentVersion(context) }
    Box(
        modifier = modifier.fillMaxSize().nestedScroll(scrollBehavior.nestedScrollConnection),
        contentAlignment = Alignment.TopCenter
    ) {
        LazyColumn(
            state = settingsListState,
            modifier = Modifier.widthIn(max = 720.dp).fillMaxSize(),
            contentPadding = PaddingValues(
                start = ui.space(14.dp), end = ui.space(14.dp),
                top = ui.space(8.dp), bottom = ui.space(20.dp),
            ),
            verticalArrangement = Arrangement.spacedBy(ui.space(14.dp))
        ) {
            item(key = "settings_search_bar") {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = searchQuery,
                        onValueChange = { searchQuery = it },
                        modifier = Modifier.fillMaxWidth(),
                        placeholder = { Text("搜索设置项、功能或拼音首字母") },
                        leadingIcon = { Icon(Icons.Outlined.Search, contentDescription = null) },
                        trailingIcon = {
                            if (searchQuery.isNotEmpty()) {
                                IconButton(onClick = { searchQuery = "" }) {
                                    Icon(Icons.Outlined.Close, contentDescription = "清除搜索")
                                }
                            }
                        },
                        singleLine = true,
                        shape = RoundedCornerShape(16.dp),
                    )
                    if (searchQuery.isNotBlank()) {
                        Surface(
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(16.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerLow,
                        ) {
                            if (searchHits.isEmpty()) {
                                Text(
                                    text = "未找到匹配的设置项",
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(14.dp),
                                )
                            } else {
                                Column(modifier = Modifier.fillMaxWidth()) {
                                    searchHits.take(8).forEachIndexed { idx, hit ->
                                        if (idx > 0) SettingsDivider()
                                        val entry = hit.entry
                                        Row(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .combinedClickable(
                                                    onClick = {
                                                        searchQuery = ""
                                                        when (entry.route) {
                                                            "plugins" -> onPluginsClick?.invoke() ?: run { showPlugins = true }
                                                            "plugin_market" -> {
                                                                if (restrictOnlineFeatures) {
                                                                    onRestrictedFeatureClick?.invoke() ?: run { showRestrictMarketDialog = true }
                                                                } else {
                                                                    onMarketClick?.invoke() ?: run { showMarket = true }
                                                                }
                                                            }
                                                            "collections" -> onCollectionsClick?.invoke() ?: SnackbarController.show("请在主界面打开云取清单")
                                                            "settings_relay" -> onDevicePairingClick?.invoke() ?: SnackbarController.show("请在主界面打开跨设备配对")
                                                            "settings_appearance" -> {
                                                                highlightedKey = entry.targetKey
                                                                scope.launch { settingsListState.animateScrollToItem(scrollIndexForKey(entry.targetKey)) }
                                                            }
                                                            else -> {
                                                                highlightedKey = entry.targetKey
                                                                scope.launch { settingsListState.animateScrollToItem(scrollIndexForKey(entry.targetKey)) }
                                                            }
                                                        }
                                                    },
                                                )
                                                .padding(horizontal = 14.dp, vertical = 10.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                                        ) {
                                            Column(modifier = Modifier.weight(1f)) {
                                                Text(
                                                    text = entry.title,
                                                    style = MaterialTheme.typography.titleSmall,
                                                    fontWeight = FontWeight.Medium,
                                                )
                                                Text(
                                                    text = entry.section,
                                                    style = MaterialTheme.typography.bodySmall,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                )
                                            }
                                            if (entry.tourId.isNotEmpty() && tourController != null) {
                                                TextButton(
                                                    onClick = {
                                                        searchQuery = ""
                                                        tourController.start(entry.tourId) { route ->
                                                            onTourNavigate?.invoke(route)
                                                        }
                                                    },
                                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                                                ) {
                                                    Text("带我去看看 →", style = MaterialTheme.typography.labelSmall)
                                                }
                                            } else {
                                                Icon(
                                                    Icons.Outlined.ChevronRight,
                                                    contentDescription = null,
                                                    modifier = Modifier.size(18.dp),
                                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
            item(key = "download_overview") {
                val rawEngineName = if (engineChoice == SettingsRepository.ENGINE_GOPEED) "Gopeed"
                    else DownloadEngineRegistry.find(settingsRepo.downloadEngineId)?.displayName ?: "TurboDL"
                val overviewEngineName = rawEngineName
                    .replace("TurboDL 原生引擎（统一内核）", "TurboDL 统一原生引擎")
                SettingsOverview(
                    threads = shownThreads,
                    concurrent = maxConcurrent,
                    engineName = overviewEngineName,
                    onEngine = { onDownloadEngineClick?.invoke() ?: run { showDownloadEngine = true } },
                )
            }
            item(key = "settings_quick_actions") {
                SettingsQuickActions(
                    onTheme = onThemeClick,
                    onLogs = onLogViewClick,
                )
            }
            item(key = "settings_group_collections") {
                SettingsGroup(title = "清单与跨设备", description = "云取清单补齐、局域网设备配对与交互式引导") {
                    SettingsItem(
                        icon = Icons.Outlined.Checklist,
                        title = "云取清单",
                        description = "模板清单、检查并补齐、整理预览撤销与定期追更",
                        highlight = highlightedKey == "collection_list" || highlightedKey == "watch_policy",
                        modifier = Modifier.tourAnchor(tourController, "collection_list"),
                        onClick = { onCollectionsClick?.invoke() ?: SnackbarController.show("请在主界面打开云取清单") },
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Link,
                        title = "跨设备配对",
                        description = "配对局域网电脑端，查看回执并按需取回文件",
                        highlight = highlightedKey == "device_pairing",
                        modifier = Modifier.tourAnchor(tourController, "device_pairing"),
                        onClick = { onDevicePairingClick?.invoke() ?: SnackbarController.show("请在主界面打开跨设备配对") },
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.PlayArrow,
                        title = "功能引导",
                        description = "按需开启跨页聚光灯引导，随时可跳过",
                        onClick = { showToursDialog = true },
                    )
                }
            }
            item(key = "settings_group_0") {
                SettingsGroup(title = "下载与引擎", description = "保存位置、并发限速、引擎参数与自动安装") {
                    SettingsItem(
                        icon = Icons.Outlined.FolderOpen,
                        title = "下载保存目录",
                        highlight = highlightedKey == "save_dir",
                        valueText = downloadDirUri?.let { DownloadSaver.safDirDisplay(it) } ?: "Download",
                        description = if (!dirHealth.first) {
                            dirHealth.second
                        } else {
                            downloadDirUri?.let { "已自定义：${DownloadSaver.safDirDisplay(it)}" }
                                ?: "系统默认 Download（点击自定义）"
                        },
                        onClick = {
                            runCatching { dirLauncher.launch(null) }
                                .onFailure { e ->
                                    SnackbarController.show(
                                        if (e is ActivityNotFoundException) {
                                            "本机没有可用的文件选择器，无法自定义目录"
                                        } else {
                                            "打开目录选择器失败：${e.message ?: e::class.simpleName}"
                                        }
                                    )
                                }
                        },
                        trailing = if (downloadDirUri != null) {
                            {
                                TextButton(
                                    onClick = {
                                        downloadDirUri = null
                                        settingsRepo.downloadDirUri = null
                                        settingsRepo.engineDownloadDir = ""
                                        SnackbarController.show("已恢复默认下载目录")
                                    },
                                    modifier = Modifier.padding(start = 8.dp)
                                ) {
                                    Text(
                                        text = if (!dirHealth.first) "立即修复" else "恢复默认",
                                        style = MaterialTheme.typography.labelMedium,
                                        color = if (!dirHealth.first) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary
                                    )
                                }
                            }
                        } else {
                            null
                        }
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Layers,
                        title = "同时下载任务数",
                        valueText = "$maxConcurrent 个任务",
                        description = "同时下载 $maxConcurrent 个任务（限制后台并发，避免占满带宽）",
                        onClick = { showConcurrencyDialog = true }
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Tune,
                        title = "最大下载线程数",
                        highlight = highlightedKey == "threads",
                        valueText = if (activeConns != null) "$shownThreads 条上限 · 当前 $activeConns 条" else "$shownThreads 条连接",
                        description = buildString {
                            append(ThreadCountAdvice.describe(shownThreads))
                            if (activeConns != null) {
                                append("\n当前生效：$activeConns 条连接（引擎按实测吞吐自动调整）")
                            }
                        },
                        onClick = { showThreadsDialog = true }
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Speed,
                        title = "速度限制与失败重试",
                        highlight = highlightedKey == "speed_limit",
                        valueText = "${speedLimitText(speedLimitBps)} · 重试 ${if (retryCount == 0) "关闭" else "${retryCount}次"}",
                        description = "限速：${speedLimitText(speedLimitBps)}（点此调整限速，长按调整重试次数）",
                        onClick = { showSpeedDialog = true },
                        onLongClick = { showRetryDialog = true },
                        trailing = {
                            TextButton(onClick = { showRetryDialog = true }) {
                                Text("重试", style = MaterialTheme.typography.labelMedium)
                            }
                        }
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Memory,
                        title = "下载引擎与高级参数",
                        highlight = highlightedKey == "engine_switch",
                        valueText = if (engineChoice == SettingsRepository.ENGINE_GOPEED) {
                            "Gopeed"
                        } else {
                            DownloadEngineRegistry.find(settingsRepo.downloadEngineId)?.displayName ?: "TurboDL"
                        },
                        description = "切换下载引擎，或调整 HTTP、分片、连接预热、慢启动与超时",
                        onClick = { onEngineAdvancedClick?.invoke() ?: run { showEngineAdvanced = true } },
                        trailing = {
                            TextButton(onClick = { onDownloadEngineClick?.invoke() ?: run { showDownloadEngine = true } }) {
                                Text("切换引擎", style = MaterialTheme.typography.labelMedium)
                            }
                        }
                    )
                    SettingsDivider()
                    val conflictLabel = when (conflictPolicy) {
                        "skip" -> "跳过保留"
                        "overwrite" -> "直接覆盖"
                        else -> "自动重命名"
                    }
                    SettingsItem(
                        icon = Icons.Outlined.ContentCopy,
                        title = "文件归类、重名与自动安装",
                        valueText = if (expandFileRules) "收起" else "$conflictLabel${if (autoInstallApk) " · 自动装APK" else ""}",
                        description = "按类型自动归类目录、重名冲突策略与 APK 下载完成自动安装",
                        onClick = { expandFileRules = !expandFileRules }
                    )
                    AnimatedVisibility(
                        visible = expandFileRules,
                        enter = fadeIn(effectsFast()) + expandVertically(spatialDefault()),
                        exit = fadeOut(effectsFast()) + shrinkVertically(spatialFast()),
                    ) {
                        Column(modifier = Modifier.fillMaxWidth()) {
                            SettingsDivider()
                            SettingsItem(
                                checked = autoCategorize,
                                icon = Icons.Outlined.FolderOpen,
                                title = "按类型自动分类保存",
                                description = if (autoCategorize) {
                                    "已开启：视频 / 音乐 / 压缩包 / 文档 / 安装包 / 图片自动分目录保存"
                                } else {
                                    "关闭：所有文件直接保存到当前下载目录"
                                },
                                onClick = {
                                    autoCategorize = !autoCategorize
                                    settingsRepo.autoCategorizeDownloads = autoCategorize
                                },
                                trailing = { Switch(checked = autoCategorize, onCheckedChange = null) }
                            )
                            SettingsDivider()
                            SettingsItem(
                                icon = Icons.Outlined.ContentCopy,
                                title = "重名文件处理",
                                valueText = conflictLabel,
                                description = "遇到同名文件时：$conflictLabel（点此切换）",
                                onClick = {
                                    val next = when (conflictPolicy) {
                                        "rename" -> "skip"
                                        "skip" -> "overwrite"
                                        else -> "rename"
                                    }
                                    conflictPolicy = next
                                    settingsRepo.fileConflictPolicy = next
                                }
                            )
                            SettingsDivider()
                            SettingsItem(
                                checked = autoInstallApk,
                                icon = Icons.Outlined.SystemUpdate,
                                title = "APK 下载完成后自动安装",
                                description = if (autoInstallApk) {
                                    "已开启：下载并保存完 .apk 文件后自动调起系统安装器"
                                } else {
                                    "关闭：下载完成后需手动点击任务安装（默认）"
                                },
                                onClick = {
                                    autoInstallApk = !autoInstallApk
                                    settingsRepo.autoInstallApk = autoInstallApk
                                },
                                trailing = { Switch(checked = autoInstallApk, onCheckedChange = null) }
                            )
                        }
                    }
                }
            }
            item(key = "settings_group_1") {
                SettingsGroup(title = "解析、插件与网络", description = "插件扩展、剪贴板识别、镜像加速与 DoH") {
                    SettingsItem(
                        icon = Icons.Outlined.Extension,
                        title = "插件与插件市场",
                        highlight = highlightedKey == "plugins_list" || highlightedKey == "plugin_sources" || highlightedKey == "modpack_import",
                        modifier = Modifier.tourAnchor(tourController, "plugins_list"),
                        valueText = "已安装 $pluginTotal · 启用 $pluginEnabled",
                        description = if (restrictOnlineFeatures) {
                            "当前版本存在已知安全风险，插件市场暂受限"
                        } else {
                            "管理已安装的 JS 解析插件，或从插件市场浏览安装"
                        },
                        onClick = { onPluginsClick?.invoke() ?: run { showPlugins = true } },
                        trailing = {
                            TextButton(onClick = {
                                if (restrictOnlineFeatures) {
                                    if (onRestrictedFeatureClick != null) {
                                        onRestrictedFeatureClick()
                                    } else {
                                        showRestrictMarketDialog = true
                                    }
                                } else {
                                    onMarketClick?.invoke() ?: run { showMarket = true }
                                }
                            }) {
                                Text("市场", style = MaterialTheme.typography.labelMedium)
                            }
                        }
                    )
                    SettingsDivider()
                    SettingsItem(
                        checked = ThemeController.clipboardSuggestEnabled,
                        icon = Icons.Outlined.ContentPaste,
                        title = "自动识别剪贴板",
                        description = if (ThemeController.clipboardSuggestEnabled) {
                            "复制分享链接后自动提示解析"
                        } else {
                            "已关闭，应用不再读取剪贴板"
                        },
                        onClick = {
                            ThemeController.setClipboardSuggestEnabled(
                                context,
                                !ThemeController.clipboardSuggestEnabled
                            )
                        },
                        trailing = {
                            Switch(checked = ThemeController.clipboardSuggestEnabled, onCheckedChange = null)
                        }
                    )
                    SettingsDivider()
                    SettingsItem(
                        checked = autoResolveOnPaste,
                        icon = Icons.Outlined.ContentPaste,
                        title = "粘贴 / 扫码后自动解析",
                        description = if (autoResolveOnPaste) {
                            "点击粘贴或完成扫码后直接开始解析，无需再点解析按钮"
                        } else {
                            "默认仅填入输入框，确认后再手动点击解析"
                        },
                        onClick = {
                            autoResolveOnPaste = !autoResolveOnPaste
                            settingsRepo.autoResolveOnPaste = autoResolveOnPaste
                        },
                        trailing = { Switch(checked = autoResolveOnPaste, onCheckedChange = null) }
                    )
                    SettingsDivider()
                    SettingsItem(
                        checked = showHomeResolveHistory,
                        icon = Icons.Outlined.History,
                        title = "主页显示最近解析记录",
                        description = if (showHomeResolveHistory) {
                            "在解析主页展示最近解析过的链接记录，便于一键复用"
                        } else {
                            "已隐藏解析主页的最近解析记录列表"
                        },
                        onClick = {
                            showHomeResolveHistory = !showHomeResolveHistory
                            settingsRepo.showHomeResolveHistory = showHomeResolveHistory
                        },
                        trailing = { Switch(checked = showHomeResolveHistory, onCheckedChange = null) }
                    )
                    if (onManageAccountsClick != null) {
                        SettingsDivider()
                        SettingsItem(
                            icon = Icons.Outlined.ManageAccounts,
                            title = "网盘与视频解析账号",
                            description = "统一管理网盘多账号，以及抖音、小红书、哔哩哔哩、Pixiv、快手、微博、AcFun 登录与 Cookie",
                            onClick = onManageAccountsClick
                        )
                    }
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Lock,
                        title = "GitHub Token",
                        highlight = highlightedKey == "github_token",
                        modifier = Modifier.tourAnchor(tourController, "github_token"),
                        valueText = if (hasGitHubToken) "已配置 · 5000 次/小时" else "未配置 · 60 次/小时",
                        description = if (hasGitHubToken) {
                            "已加密保存，GitHub 解析与检查更新限额已提升至 5000 次/小时"
                        } else {
                            "配置 Personal Access Token（ghp_...）可避免 GitHub 匿名每小时 60 次限流"
                        },
                        onClick = { showGitHubTokenDialog = true }
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Dns,
                        title = "GitHub 网络镜像",
                        highlight = highlightedKey == "github_mirror",
                        valueText = if (mirrorDraft.isBlank()) "自动 / 直连" else mirrorDraft,
                        description = when {
                            mirrorDraft.isNullOrBlank() -> "未设置（直连；国内可按需填写镜像前缀）"
                            else -> "已启用：$mirrorDraft"
                        },
                        onClick = { showMirrorDialog = true }
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Dns,
                        title = "自定义 DNS (DoH)",
                        highlight = highlightedKey == "proxy",
                        valueText = if (dohUrl.isNullOrBlank()) "系统 DNS" else if (dohUrl == AUTO_DOH) "自动优选" else dohUrl,
                        description = when {
                            dohUrl == AUTO_DOH -> "自动（并发探测最快的公共 DoH）"
                            dohUrl != null -> "已启用：$dohUrl"
                            else -> "使用系统 DNS（点击配置 DNS over HTTPS）"
                        },
                        onClick = { showDohDialog = true }
                    )
                }
            }
            item(key = "settings_group_2") {
                SettingsGroup(title = "外观与系统", description = "主题配色、缩略图、后台保活与通知") {
                    SettingsItem(
                        icon = Icons.Outlined.Palette,
                        title = "主题与外观",
                        highlight = highlightedKey == "yunui_studio",
                        modifier = Modifier.tourAnchor(tourController, "yunui_studio"),
                        description = "主题色、动态色彩、对比度与深色模式",
                        onClick = onThemeClick
                    )
                    SettingsDivider()
                    SettingsDescriptionsToggle()
                    SettingsDivider()
                    SettingsItem(
                        checked = ThemeController.cloudThumbnails,
                        icon = Icons.Outlined.Image,
                        title = "列表缩略图",
                        description = if (ThemeController.cloudThumbnails) {
                            "图片文件在列表里显示小图（会消耗少量流量）"
                        } else {
                            "已关闭，列表仅显示文件图标"
                        },
                        onClick = {
                            ThemeController.setCloudThumbnails(context, !ThemeController.cloudThumbnails)
                        },
                        trailing = {
                            Switch(checked = ThemeController.cloudThumbnails, onCheckedChange = null)
                        }
                    )
                    SettingsDivider()
                    SettingsItem(
                        checked = keepLocked,
                        icon = Icons.Outlined.Power,
                        title = "锁屏后保持下载",
                        description = "开启后下载时获取 WakeLock 维持网络，并可加入「忽略电池优化」白名单",
                        onClick = {
                            keepLocked = !keepLocked
                            settingsRepo.keepDownloadWhenLocked = keepLocked
                            if (keepLocked) {
                                val pm = context.getSystemService(Context.POWER_SERVICE) as? PowerManager
                                if (pm?.isIgnoringBatteryOptimizations(context.packageName) != true) {
                                    showBatteryDialog = true
                                }
                            }
                        },
                        trailing = { Switch(checked = keepLocked, onCheckedChange = null) }
                    )
                    SettingsDivider()
                    SettingsItem(
                        checked = showSpeed,
                        icon = Icons.Outlined.Notifications,
                        title = "通知栏下载进度",
                        description = when {
                            Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
                                ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) !=
                                PackageManager.PERMISSION_GRANTED ->
                                "未授予通知权限，下载通知将不可见（点击申请）"
                            showSpeed -> "完整通知：进度条 + 下载速度"
                            else -> "仅显示通知（隐藏下载速度）"
                        },
                        onClick = {
                            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
                                ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) !=
                                PackageManager.PERMISSION_GRANTED
                            ) {
                                notifyPermLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
                            } else {
                                showSpeed = !showSpeed
                                settingsRepo.notificationShowSpeed = showSpeed
                            }
                        },
                        trailing = { Switch(checked = showSpeed, onCheckedChange = null) }
                    )
                    SettingsDivider()
                    SettingsItem(
                        checked = showPercent,
                        icon = Icons.Outlined.Notifications,
                        title = "通知栏显示百分比进度",
                        description = "在系统通知与状态栏实时胶囊中直接显示百分比数值（如 68%）",
                        onClick = {
                            showPercent = !showPercent
                            settingsRepo.notificationShowPercent = showPercent
                        },
                        trailing = { Switch(checked = showPercent, onCheckedChange = null) }
                    )
                    if (Build.VERSION.SDK_INT >= 36) {
                        SettingsDivider()
                        val promotedGranted = remember(showSpeed, showPercent) {
                            runCatching {
                                val nm = context.getSystemService(Context.NOTIFICATION_SERVICE) as? android.app.NotificationManager
                                nm?.canPostPromotedNotifications() == true
                            }.getOrDefault(false)
                        }
                        SettingsItem(
                            icon = Icons.Outlined.Notifications,
                            title = "实时更新 / 流体云通知",
                            valueText = if (promotedGranted) "已启用" else "去开启",
                            description = if (promotedGranted) {
                                "已适配 Android 16/17 实时更新（ColorOS 流体云），下载时将在状态栏实时展示进度"
                            } else {
                                "在系统通知设置中允许「实时更新 / 流体云」即可在状态栏悬浮显示下载进度"
                            },
                            onClick = {
                                val opened = runCatching {
                                    context.startActivity(
                                        Intent("android.settings.APP_NOTIFICATION_PROMOTION_SETTINGS").apply {
                                            putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
                                        }
                                    )
                                    true
                                }.getOrElse {
                                    runCatching {
                                        context.startActivity(
                                            Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).apply {
                                                putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
                                            }
                                        )
                                        true
                                    }.getOrDefault(false)
                                }
                                if (!opened) SnackbarController.show("无法打开系统通知设置")
                            }
                        )
                    }
                }
            }
            item(key = "settings_group_3") {
                SettingsGroup(title = "备份、迁移与更新", description = "升级自检、无凭证快照、WebDAV 与低打扰更新控制") {
                    SettingsItem(
                        icon = Icons.Outlined.VerifiedUser,
                        title = "升级迁移与更新",
                        valueText = if (settingsRepo.pendingMigrationId.isNotBlank()) "待核对" else "v${MigrationPrepManager.SCHEMA_VERSION}",
                        description = "历史任务核对、目录修复、单任务重新关联、无凭证本地快照、提醒频率与跳过版本",
                        onClick = {
                            if (onMigrationPrepClick != null) {
                                onMigrationPrepClick()
                            } else {
                                showMigrationPrepDialog = true
                            }
                        }
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Backup,
                        title = "网盘认证备份与 WebDAV 同步",
                        description = "口令加密导出/导入网盘登录态，或通过 WebDAV（含坚果云）跨设备同步",
                        onClick = { showBackupMenuDialog = true }
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.SystemUpdate,
                        title = "检查更新",
                        valueText = if (checkingUpdate) "检查中…" else "v$currentVersionName",
                        description = updateCheckInlineStatus ?: "优先从官网边缘源检查新版本，失败回退 GitHub",
                        onClick = {
                            if (checkingUpdate) {
                                SnackbarController.show("正在检查更新，请稍候…")
                                return@SettingsItem
                            }
                            scope.launch {
                                checkingUpdate = true
                                updateCheckInlineStatus = "正在连接更新源…"
                                SnackbarController.show("正在检查更新…")
                                try {
                                    val release = runCatching {
                                        UpdateChecker.fetchLatestRelease(
                                            includePrerelease = ThemeController.acceptPrereleaseUpdate,
                                            context = context,
                                        )
                                    }.getOrNull()
                                    val current = UpdateChecker.currentVersion(context)
                                    if (release == null) {
                                        updateCheckInlineStatus = "检查失败，请检查网络或代理后重试"
                                        SnackbarController.show("检查更新失败，请检查网络")
                                    } else if (UpdateChecker.compareVersions(release.tagName, current) > 0) {
                                        updateCheckInlineStatus = "发现新版本 ${release.tagName}"
                                        updateRelease = release
                                    } else {
                                        updateCheckInlineStatus = "当前 v$current 已是最新版本"
                                        SnackbarController.show("当前 v$current 已是最新版本")
                                    }
                                } finally {
                                    checkingUpdate = false
                                }
                            }
                        }
                    )
                    SettingsDivider()
                    if (com.yunget.app.StartupRecoveryPolicy.ISOLATE_REMOTE_CONFIG) {
                        SettingsItem(
                            icon = Icons.Outlined.Tune,
                            title = "云控与热修复接收（暂时隔离）",
                            description = "启动抢修候选：暂停自动同步，保留原有设置与本地数据。",
                            onClick = {},
                        )
                    } else {
                        var remoteConfigEnabled by remember {
                            mutableStateOf(SettingsRepository(context).remoteConfigEnabled)
                        }
                        SettingsItem(
                            icon = Icons.Outlined.Tune,
                            title = "接收云端热修复补丁与云控配置",
                            description = "仅在云端下发小体积修复补丁、节日装扮或镜像兜底时按需同步；关闭后立即恢复纯本地默认",
                            onClick = {
                                val next = !remoteConfigEnabled
                                remoteConfigEnabled = next
                                SettingsRepository(context).remoteConfigEnabled = next
                                if (!next) {
                                    com.yunget.app.ui.theme.SeasonalThemeGate.resetRemoteOverrides()
                                    SnackbarController.show("已关闭云端热修复与云控接收")
                                } else {
                                    SnackbarController.show("已开启云端热修复与云控接收")
                                }
                            },
                            checked = remoteConfigEnabled,
                            trailing = {
                                Switch(
                                    checked = remoteConfigEnabled,
                                    onCheckedChange = null,
                                )
                            },
                        )
                    }
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Analytics,
                        title = "匿名使用统计",
                        description = "仅记录功能结果和匿名安装标识，绝不包含链接、文件名、账号或 Cookie",
                        onClick = {
                            ThemeController.setAnonymousAnalyticsEnabled(
                                context,
                                !ThemeController.anonymousAnalyticsEnabled,
                            )
                        },
                        checked = ThemeController.anonymousAnalyticsEnabled,
                        trailing = {
                            Switch(
                                checked = ThemeController.anonymousAnalyticsEnabled,
                                onCheckedChange = null,
                            )
                        },
                    )
                }
            }
            item(key = "settings_group_4") {
                SettingsGroup(title = "关于云取", description = "更新内容、赞助与求星标、社区与 AI 协作致谢") {
                    SettingsItem(
                        icon = Icons.Outlined.Campaign,
                        title = "本版更新内容",
                        highlight = highlightedKey == "whats_new",
                        valueText = "v$currentVersionName",
                        description = "查看 v$currentVersionName 更新亮点、项目声明与修复清单",
                        onClick = onWhatsNewClick
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.VolunteerActivism,
                        title = "支持开发与求星标",
                        description = "微信 / 支付宝扫码赞赏，或前往 GitHub 为云取与 TurboDL 点亮 Star",
                        onClick = onSupportClick
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.HelpOutline,
                        title = "常见问题与公告社区",
                        description = "平台限制说明、已修复问题与社区反馈（点击看 FAQ，右侧进社区）",
                        onClick = onFaqClick,
                        trailing = {
                            TextButton(onClick = onAnnouncementClick) {
                                Text("社区", style = MaterialTheme.typography.labelMedium)
                            }
                        }
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.AutoMirrored.Outlined.ReceiptLong,
                        title = "实时日志与脱敏诊断导出",
                        highlight = highlightedKey == "diag_log",
                        description = "查看实时运行日志，或预览脱敏后导出崩溃诊断记录",
                        onClick = onLogViewClick,
                        trailing = {
                            TextButton(onClick = { showLogDialog = true }) {
                                Text("导出", style = MaterialTheme.typography.labelMedium)
                            }
                        }
                    )
                    SettingsDivider()
                    SettingsItem(
                        icon = Icons.Outlined.Info,
                        title = "关于云取与开源致谢",
                        valueText = "TurboDL ${EngineBuildInfo.TURBO_DL_VERSION}",
                        description = "由维护者与 DeepSeek、ChatGPT、Gemini 协作打磨（长按打开调试菜单）",
                        onClick = onAboutClick,
                        onLongClick = { showDevMenu = true }
                    )
                }
            }
        }
    }

    if (showBackupMenuDialog) {
        AlertDialog(
            onDismissRequest = { showBackupMenuDialog = false },
            title = { Text("网盘认证备份与同步") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        "导出与 WebDAV 同步均采用口令加密；若只需要迁移设置与任务清单（不含登录凭证），请使用「升级自检与本地快照」。",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    TextButton(
                        onClick = {
                            showBackupMenuDialog = false
                            showExportAuthDialog = true
                        },
                        modifier = Modifier.fillMaxWidth(),
                    ) { Text("导出加密网盘认证文件") }
                    TextButton(
                        onClick = {
                            showBackupMenuDialog = false
                            importLauncher.launch(arrayOf("application/json", "application/octet-stream", "*/*"))
                        },
                        modifier = Modifier.fillMaxWidth(),
                    ) { Text("导入本地网盘认证文件") }
                    TextButton(
                        onClick = {
                            showBackupMenuDialog = false
                            showWebDavDialog = true
                        },
                        modifier = Modifier.fillMaxWidth(),
                    ) { Text("WebDAV 加密云同步（支持坚果云）") }
                }
            },
            confirmButton = {
                TextButton(onClick = { showBackupMenuDialog = false }) { Text("关闭") }
            },
        )
    }

    if (showGitHubTokenDialog) {
        com.yunget.app.ui.components.GitHubTokenDialog(
            onDismiss = { showGitHubTokenDialog = false },
            onChanged = {
                hasGitHubToken = com.yunget.app.data.network.GitHubTokenStore.hasToken(context)
                onAccountsRestored()
            },
        )
    }

    if (showMigrationPrepDialog) {
        MigrationPrepDialog(
            onDismiss = { showMigrationPrepDialog = false },
            onRepairDownloadDir = {
                runCatching { dirLauncher.launch(null) }
                    .onFailure { SnackbarController.show("无法打开目录选择器") }
            },
        )
    }

    // 导出日志方式选择弹窗（2.8.14 新增脱敏诊断预览，导出前先确认不含隐私信息）
    if (showLogDialog) {
        val sanitizedPreview = remember { LogExporter.buildSanitizedPreview(context) }
        AlertDialog(
            onDismissRequest = { showLogDialog = false },
            title = { Text("诊断预览与日志导出") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    Text(
                        text = "导出前脱敏预览（已移除分享链接、文件名、凭证与账号信息）：",
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.primary
                    )
                    Spacer(modifier = Modifier.height(6.dp))
                    androidx.compose.material3.Surface(
                        color = MaterialTheme.colorScheme.surfaceContainerHighest,
                        shape = RoundedCornerShape(12.dp),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text(
                            text = sanitizedPreview,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(10.dp),
                            maxLines = 12,
                        )
                    }
                    Spacer(modifier = Modifier.height(8.dp))
                    TextButton(
                        onClick = {
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as android.content.ClipboardManager
                            cm.setPrimaryClip(android.content.ClipData.newPlainText("yunget-diag", sanitizedPreview))
                            SnackbarController.show("已复制脱敏诊断预览")
                        },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text("复制脱敏诊断预览")
                    }
                    TextButton(
                        onClick = {
                            showLogDialog = false
                            scope.launch {
                                val file = withContext(Dispatchers.IO) { LogExporter.export(context) }
                                if (file != null && LogExporter.share(context, file)) {
                                    SnackbarController.show("日志已分享")
                                } else {
                                    SnackbarController.show("导出日志失败")
                                }
                            }
                        },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text("分享日志（发送到其他应用）")
                    }
                    TextButton(
                        onClick = {
                            showLogDialog = false
                            scope.launch {
                                val ok = withContext(Dispatchers.IO) {
                                    LogExporter.saveToDownloads(context)
                                }
                                SnackbarController.show(if (ok) "已保存到下载目录" else "保存失败")
                            }
                        },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text("保存到下载目录")
                    }
                    TextButton(
                        onClick = {
                            showLogDialog = false
                            scope.launch {
                                val ok = withContext(Dispatchers.IO) {
                                    LogExporter.clearLogcat()
                                }
                                SnackbarController.show(if (ok) "日志缓存已清空" else "清空失败")
                            }
                        },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text("清空日志缓存（logcat -c）")
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showLogDialog = false }) { Text("取消") }
            }
        )
    }

    // 隐藏开发调试菜单（长按「关于云取」打开）：忽略 SSL 证书（抓包调试用）
    if (showDevMenu) {
        AlertDialog(
            onDismissRequest = { showDevMenu = false },
            title = { Text("开发调试") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    val toggleIgnoreSsl = {
                        ignoreSsl = !ignoreSsl
                        settingsRepo.ignoreSslCert = ignoreSsl
                        HttpClients.ignoreSsl = ignoreSsl
                        SnackbarController.show(
                            if (ignoreSsl) "已忽略 SSL 证书校验（抓包模式）" else "已恢复 SSL 证书校验"
                        )
                    }
                    val rowShape = MaterialTheme.shapes.medium
                    val rowInteraction = remember { MutableInteractionSource() }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(rowShape)
                            .combinedClickable(
                                interactionSource = rowInteraction,
                                indication = ripple(bounded = true),
                                onClick = toggleIgnoreSsl
                            ),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "忽略 SSL 证书",
                                style = MaterialTheme.typography.titleMedium,
                                fontWeight = FontWeight.Medium
                            )
                            Text(
                                text = if (ignoreSsl) "已开启：所有网络请求不校验证书（抓包用）" else "已关闭：正常校验证书",
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                        Switch(checked = ignoreSsl, onCheckedChange = { toggleIgnoreSsl() })
                    }
                    Spacer(modifier = Modifier.height(12.dp))
                    Text(
                        text = "开启后所有 API 与下载请求将忽略 SSL 证书校验，便于配合抓包调试。请勿在日常使用中开启，存在中间人攻击风险。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    Spacer(modifier = Modifier.height(16.dp))
                    Button(
                        onClick = {
                            showDevMenu = false
                            // 调试用途：直接弹出更新弹窗（不判断是否已是最新版），预览弹窗 UI
                            scope.launch {
                                val release = runCatching {
                                    UpdateChecker.fetchLatestRelease(
                                        includePrerelease = ThemeController.acceptPrereleaseUpdate,
                                        context = context,
                                    )
                                }.getOrNull()
                                updateRelease = release ?: UpdateChecker.Release(
                                    tagName = "v${UpdateChecker.currentVersion(context)}（预览）",
                                    body = "这是调试预览弹窗，用于查看更新弹窗 UI（含镜像站下载按钮）。",
                                    assets = emptyList(),
                                    publishedAt = ""
                                )
                            }
                        },
                        modifier = Modifier.fillMaxWidth()
                    ) { Text("显示检查更新弹窗") }

                    Spacer(modifier = Modifier.height(12.dp))
                    // 直链输入框（可空）：留空则自动从最近任务里挑一条可用的。
                    // 任务存的是取链时刻的签名直链，网盘直链短时有效（如夸克约 3 小时）；
                    // 全部过期时诊断只会报"没有链接可用的任务" —— 此时可在此粘贴一条新直链。
                    OutlinedTextField(
                        value = diagUrlInput,
                        onValueChange = { diagUrlInput = it.trim() },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("诊断用直链（留空则用最近任务）") },
                        placeholder = { Text("粘贴一条当前有效的下载直链") },
                        singleLine = true,
                        textStyle = MaterialTheme.typography.bodyMedium
                    )
                    Spacer(modifier = Modifier.height(8.dp))
                    Button(
                        onClick = {
                            showDevMenu = false
                            if (!diagRunning) {
                                // 状态由管理器更新，界面轮询显示；跑完会自动出现"查看结果"按钮。
                                //
                                // 【不再静默吞掉异常】原先写的是 `runCatching { ... }`，
                                // 于是任何异常（如曾出现的 NetworkOnMainThreadException）
                                // 都被无声丢弃 —— 用户只看到"什么都没发生"，无从判断原因。
                                // 这里至少把失败原因弹给用户。
                                scope.launch {
                                    runCatching { onConnectionDiagnose(diagUrlInput.takeIf { it.isNotBlank() }) }
                                        .onFailure { e ->
                                            SnackbarController.show(
                                                "诊断启动失败：${e.message ?: e::class.simpleName}"
                                            )
                                        }
                                }
                                SnackbarController.show("连接数诊断已开始（约 1 分钟），跑完会提示")
                            }
                        },
                        enabled = !diagRunning,
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text(
                            if (diagRunning) "连接数诊断运行中…（约 1 分钟）"
                            else if (diagUrlInput.isNotBlank()) "连接数诊断（用上方直链）"
                            else "连接数诊断（用最近任务）"
                        )
                    }
                    // 进度/完成状态：必须一直可见，用户才能知道"跑完了没有"。
                    diagStatus?.let { st ->
                        Spacer(modifier = Modifier.height(6.dp))
                        Text(
                            text = st,
                            style = MaterialTheme.typography.bodyMedium,
                            color = if (st.startsWith("❌")) MaterialTheme.colorScheme.error
                            else MaterialTheme.colorScheme.primary
                        )
                    }
                    Spacer(modifier = Modifier.height(6.dp))
                    Button(
                        onClick = {
                            showDevMenu = false
                            if (!diagRunning) {
                                scope.launch {
                                    runCatching { onConcurrentDiagnose() }
                                        .onFailure { e ->
                                            SnackbarController.show(
                                                "诊断启动失败：${e.message ?: e::class.simpleName}"
                                            )
                                        }
                                }
                                SnackbarController.show("并发任务诊断已开始（约 1 分钟），跑完会提示")
                            }
                        },
                        enabled = !diagRunning,
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text(if (diagRunning) "运行中…" else "并发任务诊断（1/2/3 任务并行）")
                    }
                    Spacer(modifier = Modifier.height(6.dp))
                    Text(
                        text = "并发任务诊断看「多开任务能不能叠加速度」。" +
                            "注意：本扫描固定每任务连接数，任务数增加时**总连接数也在增加**；" +
                            "判读会同时对照两者——增益与连接数同步＝提速来自连接；" +
                            "连接数涨而吞吐不动＝限速按 IP/账户（换来源才有用）。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    Spacer(modifier = Modifier.height(6.dp))
                    Button(
                        onClick = { showDevMenu = false; showDiagResultDialog = true },
                        enabled = diagResult != null,
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text(if (diagResult == null) "查看上次诊断结果（暂无）" else "查看/分享上次诊断结果")
                    }
                    Spacer(modifier = Modifier.height(6.dp))
                    Text(
                        text = "只改连接数、每档只跑 15 秒即取消，不会下完整个文件。" +
                            "结果用于判断服务器是「每连接限速」还是「按 IP 聚合限速」还是「对并发有惩罚」。" +
                            "结果会同时落到文件与日志里。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            },
            confirmButton = {
                TextButton(onClick = { showDevMenu = false }) { Text("关闭") }
            }
        )
    }

    // 连接数诊断结果：可选择复制、可直接分享（发给别人/发给自己都行）
    if (showDiagResultDialog) {
        val text = diagResult ?: "(暂无结果)"
        AlertDialog(
            onDismissRequest = { showDiagResultDialog = false },
            title = { Text("连接数诊断结果") },
            text = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 420.dp)
                        .verticalScroll(rememberScrollState())
                ) {
                    Text(
                        text = text,
                        style = MaterialTheme.typography.bodyMedium,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                Row {
                    TextButton(onClick = {
                        val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE)
                            as android.content.ClipboardManager
                        cm.setPrimaryClip(android.content.ClipData.newPlainText("连接数诊断", text))
                        SnackbarController.show("已复制诊断结果")
                    }) { Text("复制") }
                    TextButton(onClick = {
                        val send = android.content.Intent(android.content.Intent.ACTION_SEND).apply {
                            type = "text/plain"
                            putExtra(android.content.Intent.EXTRA_SUBJECT, "云取 · 连接数诊断结果")
                            putExtra(android.content.Intent.EXTRA_TEXT, text)
                        }
                        runCatching {
                            context.startActivity(
                                android.content.Intent.createChooser(send, "分享诊断结果")
                            )
                        }
                    }) { Text("分享") }
                    TextButton(onClick = { showDiagResultDialog = false }) { Text("关闭") }
                }
            }
        )
    }

    // 检查更新结果弹窗（发现新版本时展示，下载走系统浏览器）
    updateRelease?.let { release ->
        UpdateDialog(
            currentVersion = UpdateChecker.currentVersion(context),
            release = release,
            onDownload = {
                updateRelease = null
                val apk = UpdateChecker.selectApk(release, Build.SUPPORTED_ABIS.toList())
                if (apk != null) {
                    val deltaAvailable = UpdateChecker.selectDeltaPatch(release, apk, UpdateChecker.currentVersion(context)) != null
                    val plan = UpdateChecker.buildDownloadPlan(release, apk, preferGhProxy = false)
                    if (deltaAvailable) {
                        com.yunget.app.data.update.DeltaUpdateCoordinator.start(
                            context = context,
                            release = release,
                            targetApk = apk,
                            preferGhProxy = false,
                            onFallbackFullApk = { reason ->
                                SnackbarController.show("增量更新未命中（$reason），已自动回退下载完整安装包")
                                onDownloadUpdateApk(plan.primaryUrl, apk.name, plan.fallbackUrl, plan.altSources, plan.expectedSha256)
                            },
                        )
                    } else {
                        onDownloadUpdateApk(plan.primaryUrl, apk.name, plan.fallbackUrl, plan.altSources, plan.expectedSha256)
                        SnackbarController.show("已加入下载 ${apk.name}")
                    }
                } else {
                    val hasAnyApk = release.assets.any { it.name.endsWith(".apk", ignoreCase = true) }
                    SnackbarController.show(if (hasAnyApk) "当前设备架构暂无匹配 APK" else "未找到 APK 下载链接")
                }
            },
            onDownloadMirror = {
                updateRelease = null
                val apk = UpdateChecker.selectApk(release, Build.SUPPORTED_ABIS.toList())
                if (apk != null) {
                    val deltaAvailable = UpdateChecker.selectDeltaPatch(release, apk, UpdateChecker.currentVersion(context)) != null
                    val plan = UpdateChecker.buildDownloadPlan(release, apk, preferGhProxy = true)
                    if (deltaAvailable) {
                        com.yunget.app.data.update.DeltaUpdateCoordinator.start(
                            context = context,
                            release = release,
                            targetApk = apk,
                            preferGhProxy = true,
                            onFallbackFullApk = { reason ->
                                SnackbarController.show("增量更新未命中（$reason），已自动回退镜像站下载完整安装包")
                                onDownloadUpdateApk(plan.primaryUrl, apk.name, plan.fallbackUrl, plan.altSources, plan.expectedSha256)
                            },
                        )
                    } else {
                        onDownloadUpdateApk(plan.primaryUrl, apk.name, plan.fallbackUrl, plan.altSources, plan.expectedSha256)
                        SnackbarController.show("已通过镜像站加入下载 ${apk.name}")
                    }
                } else {
                    val hasAnyApk = release.assets.any { it.name.endsWith(".apk", ignoreCase = true) }
                    SnackbarController.show(if (hasAnyApk) "当前设备架构暂无匹配 APK" else "未找到 APK 下载链接")
                }
            },
            onLater = { updateRelease = null },
            onIgnore = {
                context.getSharedPreferences("yunget_prefs", android.content.Context.MODE_PRIVATE)
                    .edit()
                    .putString("ignored_version", release.tagName)
                    .apply()
                updateRelease = null
            }
        )
    }

    // 线程数选择弹窗
    if (showThreadsDialog) {
        val threadColumns = if (LocalDensity.current.fontScale > 1.2f) 1 else 2
        AlertDialog(
            onDismissRequest = { showThreadsDialog = false },
            title = { Text("下载线程数") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    Text(
                        text = ThreadCountAdvice.dialogNote(shownThreads, supports512),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    Spacer(modifier = Modifier.height(8.dp))
                    // 两列网格：10 个选项 5 行一屏可见，无需滑动就知道有哪些档位；
                    // 仍保留限高 + 滚动，横屏/矮屏时兜底
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 320.dp)
                            .verticalScroll(rememberScrollState())
                    ) {
                        val options = if (supports512) {
                            threadOptions + SettingsRepository.MAX_DOWNLOAD_THREADS
                        } else threadOptions
                        options.chunked(threadColumns).forEach { rowValues ->
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                rowValues.forEach { value ->
                                    RadioThreadRow(
                                        value = value,
                                        threads = shownThreads,
                                        onSelect = { v ->
                                            threads = v
                                            onThreadsChange(v)
                                            showThreadsDialog = false
                                        },
                                        modifier = Modifier.weight(1f)
                                    )
                                }
                                // 奇数个时补空占位，保持两列对齐
                                if (threadColumns == 2 && rowValues.size == 1) Spacer(modifier = Modifier.weight(1f))
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = {
                    showThreadsDialog = false
                    providerSafeCapEnabled = settingsRepo.providerSafeCapEnabled
                    providerThreadOverrides = settingsRepo.providerThreadOverrides
                    showProviderConcurrencyDialog = true
                }) { Text("分网盘快捷调节") }
            },
            dismissButton = {
                TextButton(onClick = { showThreadsDialog = false }) { Text("关闭") }
            }
        )
    }

    if (showProviderConcurrencyDialog) {
        com.yunget.app.ui.components.ProviderConcurrencyQuickDialog(
            globalConnections = shownThreads,
            maxAllowedConnections = if (supports512) SettingsRepository.MAX_DOWNLOAD_THREADS else SettingsRepository.COMPAT_DOWNLOAD_THREADS,
            safeCapEnabled = providerSafeCapEnabled,
            overrides = providerThreadOverrides,
            onSafeCapEnabledChange = { enabled ->
                providerSafeCapEnabled = enabled
                settingsRepo.providerSafeCapEnabled = enabled
            },
            onOverrideChange = { key, value ->
                val next = providerThreadOverrides.toMutableMap()
                if (value == null) next.remove(key) else next[key] = value
                providerThreadOverrides = next
                settingsRepo.providerThreadOverrides = next
            },
            onResetAll = {
                providerSafeCapEnabled = true
                providerThreadOverrides = emptyMap()
                settingsRepo.providerSafeCapEnabled = true
                settingsRepo.providerThreadOverrides = emptyMap()
                SnackbarController.show("已恢复全部分网盘默认安全并发")
            },
            onDismiss = { showProviderConcurrencyDialog = false },
        )
    }

    // 导出网盘认证弹窗（AES 加密密码 + 导出范围）
    if (showWebDavDialog) {
        val bookmarkDao = remember(context) { com.yunget.app.data.db.AppDatabase.get(context).bookmarkDao() }
        WebDavBackupDialog(
            onDismiss = { showWebDavDialog = false },
            exportSnapshot = {
                com.yunget.app.data.backup.AndroidWebDavSync.exportSnapshot(backupManager, settingsRepo, bookmarkDao)
            },
            restoreSnapshot = { snapshot ->
                val restored = com.yunget.app.data.backup.AndroidWebDavSync.restoreSnapshot(
                    snapshot, backupManager, settingsRepo, bookmarkDao
                )
                withContext(Dispatchers.Main) {
                    threads = settingsRepo.downloadThreads
                    onThreadsChange(settingsRepo.downloadThreads)
                    providerSafeCapEnabled = settingsRepo.providerSafeCapEnabled
                    providerThreadOverrides = settingsRepo.providerThreadOverrides
                    downloadDirUri = settingsRepo.downloadDirUri
                    ignoreSsl = settingsRepo.ignoreSslCert
                    engineChoice = settingsRepo.downloadEngine
                    mirrorDraft = settingsRepo.githubMirrorPrefix.orEmpty()
                    com.yunget.app.ui.components.RemoteImageLoader.mirrorPrefix = settingsRepo.githubMirrorPrefix
                    maxConcurrent = settingsRepo.maxConcurrentDownloads
                    speedLimitBps = settingsRepo.downloadSpeedLimit
                    retryCount = settingsRepo.downloadRetryCount
                    autoCategorize = settingsRepo.autoCategorizeDownloads
                    conflictPolicy = settingsRepo.fileConflictPolicy
                    autoResolveOnPaste = settingsRepo.autoResolveOnPaste
                    showHomeResolveHistory = settingsRepo.showHomeResolveHistory
                    dohUrl = settingsRepo.dohUrl
                    keepLocked = settingsRepo.keepDownloadWhenLocked
                    showSpeed = settingsRepo.notificationShowSpeed
                    showPercent = settingsRepo.notificationShowPercent
                    onAccountsRestored()
                }
                restored
            },
            initialUrl = settingsRepo.webdavUrl,
            initialUser = settingsRepo.webdavUser,
            initialServerPassword = if (settingsRepo.webdavRememberCredentials) settingsRepo.webdavServerPassword else "",
            initialBackupPassword = if (settingsRepo.webdavRememberCredentials) settingsRepo.webdavBackupPassword else "",
            initialRememberCredentials = settingsRepo.webdavRememberCredentials,
            initialSelection = com.yunget.app.ui.components.WebDavSyncSelection(
                includeAccounts = settingsRepo.webdavSyncAccounts,
                includeBookmarks = settingsRepo.webdavSyncBookmarks,
                includeSettings = settingsRepo.webdavSyncSettings,
            ),
            onRememberEndpoint = { u, usr ->
                settingsRepo.webdavUrl = u
                settingsRepo.webdavUser = usr
            },
            onRememberCredentials = { rememberCred, srvPass, bakPass ->
                settingsRepo.webdavRememberCredentials = rememberCred
                if (rememberCred) {
                    settingsRepo.webdavServerPassword = srvPass
                    settingsRepo.webdavBackupPassword = bakPass
                }
            },
            onSelectionChange = { sel ->
                settingsRepo.webdavSyncAccounts = sel.includeAccounts
                settingsRepo.webdavSyncBookmarks = sel.includeBookmarks
                settingsRepo.webdavSyncSettings = sel.includeSettings
            },
            exportSnapshotWithSelection = { sel ->
                com.yunget.app.data.backup.AndroidWebDavSync.exportSnapshot(
                    backupManager,
                    settingsRepo,
                    bookmarkDao,
                    com.yunget.app.data.backup.WebDavSyncOptions(
                        includeAccounts = sel.includeAccounts,
                        includeBookmarks = sel.includeBookmarks,
                        includeSettings = sel.includeSettings,
                    ),
                )
            },
            restoreSnapshotWithSelection = { snapshot, sel ->
                val restored = com.yunget.app.data.backup.AndroidWebDavSync.restoreSnapshot(
                    snapshot,
                    backupManager,
                    settingsRepo,
                    bookmarkDao,
                    com.yunget.app.data.backup.WebDavSyncOptions(
                        includeAccounts = sel.includeAccounts,
                        includeBookmarks = sel.includeBookmarks,
                        includeSettings = sel.includeSettings,
                    ),
                )
                withContext(Dispatchers.Main) {
                    threads = settingsRepo.downloadThreads
                    onThreadsChange(settingsRepo.downloadThreads)
                    providerSafeCapEnabled = settingsRepo.providerSafeCapEnabled
                    providerThreadOverrides = settingsRepo.providerThreadOverrides
                    downloadDirUri = settingsRepo.downloadDirUri
                    ignoreSsl = settingsRepo.ignoreSslCert
                    engineChoice = settingsRepo.downloadEngine
                    mirrorDraft = settingsRepo.githubMirrorPrefix.orEmpty()
                    com.yunget.app.ui.components.RemoteImageLoader.mirrorPrefix = settingsRepo.githubMirrorPrefix
                    maxConcurrent = settingsRepo.maxConcurrentDownloads
                    speedLimitBps = settingsRepo.downloadSpeedLimit
                    retryCount = settingsRepo.downloadRetryCount
                    autoCategorize = settingsRepo.autoCategorizeDownloads
                    conflictPolicy = settingsRepo.fileConflictPolicy
                    autoResolveOnPaste = settingsRepo.autoResolveOnPaste
                    showHomeResolveHistory = settingsRepo.showHomeResolveHistory
                    dohUrl = settingsRepo.dohUrl
                    keepLocked = settingsRepo.keepDownloadWhenLocked
                    showSpeed = settingsRepo.notificationShowSpeed
                    showPercent = settingsRepo.notificationShowPercent
                    onAccountsRestored()
                }
                restored
            },
        )
    }

    if (showExportAuthDialog) {
        ExportAuthDialog(
            onDismiss = { showExportAuthDialog = false },
            onConfirm = { password, onlyLoggedIn ->
                showExportAuthDialog = false
                scope.launch {
                    val content = runCatching {
                        withContext(Dispatchers.IO) { backupManager.export(password, onlyLoggedIn) }
                    }.getOrNull()
                    if (content == null) {
                        SnackbarController.show("导出失败")
                        return@launch
                    }
                    val encrypted = true
                    val saved = withContext(Dispatchers.IO) {
                        backupManager.saveToDownloads(context, content, encrypted)
                    }
                    SnackbarController.show(
                        if (saved) {
                            if (encrypted) "已加密导出到下载目录" else "已导出到下载目录"
                        } else {
                            "导出失败"
                        }
                    )
                }
            }
        )
    }

    // 导入加密备份弹窗（解密密码）
    if (showImportAuthDialog) {
        ImportAuthDialog(
            onDismiss = {
                showImportAuthDialog = false
                pendingImportContent = null
            },
            onConfirm = { password ->
                showImportAuthDialog = false
                val content = pendingImportContent
                pendingImportContent = null
                if (content != null) {
                    scope.launch {
                        val count = try {
                            withContext(Dispatchers.IO) { backupManager.import(content, password) }
                        } catch (e: javax.crypto.AEADBadTagException) {
                            SnackbarController.show("密码错误，解密失败")
                            return@launch
                        } catch (e: Exception) {
                            SnackbarController.show("导入失败：${e.message}")
                            return@launch
                        }
                        onAccountsRestored()
                        SnackbarController.show("已恢复 $count 个平台的认证信息")
                    }
                }
            }
        )
    }

    // 最大同时下载任务数

    if (showConcurrencyDialog) {
        val options = listOf(1, 2, 3, 5, 8)
        AlertDialog(
            onDismissRequest = { showConcurrencyDialog = false },
            title = { Text("最大同时下载任务数") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    options.forEach { v ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            RadioButton(
                                selected = maxConcurrent == v,
                                onClick = {
                                    maxConcurrent = v
                                    settingsRepo.maxConcurrentDownloads = v
                                    showConcurrencyDialog = false
                                }
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text("同时下载 $v 个任务", style = MaterialTheme.typography.bodyMedium)
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showConcurrencyDialog = false }) { Text("取消") }
            }
        )
    }

    // 下载速度限制：预设档位 + 自定义（KB/s）
    if (showSpeedDialog) {
        val presets = listOf(0L, 1L * 1024 * 1024, 2L * 1024 * 1024, 5L * 1024 * 1024, 10L * 1024 * 1024)
        // 弹窗内临时选择（不立即写设置）：null=未操作，-1=自定义，其余=预设值
        var tempSelected by remember { mutableStateOf<Long?>(null) }
        // 自定义输入：打开时若当前是自定义档位，带出原值（重新打开保留）
        var customKb by remember {
            mutableStateOf(
                if (speedLimitBps > 0 && speedLimitBps !in presets) (speedLimitBps / 1024).toString() else ""
            )
        }
        val effective = tempSelected ?: speedLimitBps
        // 自定义选中态：显式识别「-1=自定义」哨兵；未操作时按当前值是否为自定义档位判断
        val isCustom = when {
            tempSelected == -1L -> true
            tempSelected == null -> speedLimitBps > 0 && speedLimitBps !in presets
            else -> false
        }
        AlertDialog(
            onDismissRequest = { showSpeedDialog = false },
            title = { Text("下载速度限制") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    presets.forEach { v ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            RadioButton(
                                selected = !isCustom && effective == v,
                                onClick = { tempSelected = v }
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = if (v == 0L) "不限速" else speedLimitText(v),
                                style = MaterialTheme.typography.bodyMedium
                            )
                        }
                    }
                    // 自定义档位：点击单选即可选中（进入自定义模式）
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        RadioButton(
                            selected = isCustom,
                            onClick = {
                                tempSelected = -1L
                                // 当前已是自定义值时带出原值，便于修改
                                if (speedLimitBps > 0 && speedLimitBps !in presets && customKb.isBlank()) {
                                    customKb = (speedLimitBps / 1024).toString()
                                }
                            }
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        OutlinedTextField(
                            value = customKb,
                            onValueChange = {
                                customKb = it.filter(Char::isDigit).take(6)
                                // 输入即视为选择自定义
                                tempSelected = -1L
                            },
                            modifier = Modifier.weight(1f),
                            label = { Text("自定义 KB/s") },
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                            singleLine = true
                        )
                    }
                }
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        // 以当前选中项为准：选自定义则应用输入；选预设则应用预设值
                        if (isCustom) {
                            val kb = customKb.toLongOrNull()?.coerceAtLeast(1L)
                            if (kb != null) {
                                speedLimitBps = kb * 1024
                                settingsRepo.downloadSpeedLimit = kb * 1024
                            }
                            // 自定义输入为空：保持原值
                        } else if (tempSelected != null) {
                            val v = tempSelected ?: speedLimitBps
                            speedLimitBps = v
                            settingsRepo.downloadSpeedLimit = v
                        }
                        // 未做任何选择：保持当前值
                        showSpeedDialog = false
                    }
                ) { Text("确定") }
            },
            dismissButton = {
                TextButton(onClick = { showSpeedDialog = false }) { Text("取消") }
            }
        )
    }

    // 失败自动重试次数
    if (showRetryDialog) {
        val options = listOf(0, 1, 2, 3, 5, 8, 10)
        AlertDialog(
            onDismissRequest = { showRetryDialog = false },
            title = { Text("失败自动重试") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    options.forEach { v ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            RadioButton(
                                selected = retryCount == v,
                                onClick = {
                                    retryCount = v
                                    settingsRepo.downloadRetryCount = v
                                    showRetryDialog = false
                                }
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = if (v == 0) "不自动重试" else "失败后自动重试 $v 次",
                                style = MaterialTheme.typography.bodyMedium
                            )
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showRetryDialog = false }) { Text("取消") }
            }
        )
    }

    // 自定义 DNS over HTTPS：预设公共 DoH + 自定义 URL
    // 「自动」用哨兵值表示（不是合法 URL，故不会与自定义输入冲突）。
    // 存进 settings 后由下载管理器翻译成 DnsMode.Auto。

    if (showDohDialog) {
        val presets = listOf(
            "" to "不使用（系统 DNS）",
            AUTO_DOH to "自动（推荐：并发探测最快的公共 DoH）",
            "https://dns.alidns.com/dns-query" to "阿里 DoH（国内快）",
            "https://doh.pub/dns-query" to "腾讯 DoH（国内快）",
            "https://dns.google/dns-query" to "Google DoH（境外）",
            "https://cloudflare-dns.com/dns-query" to "Cloudflare DoH（境外）",
        )
        // -1 = 自定义档位哨兵；null = 未操作
        var tempPick by remember { mutableStateOf<Int?>(null) }
        var dohError by remember { mutableStateOf<String?>(null) }
        var customUrl by remember {
            mutableStateOf(
                if (dohUrl != null && presets.none { it.first == dohUrl }) dohUrl.orEmpty() else ""
            )
        }
        val isCustom = when {
            tempPick == -1 -> true
            tempPick == null -> dohUrl != null && presets.none { it.first == dohUrl }
            else -> false
        }
        AlertDialog(
            onDismissRequest = { showDohDialog = false },
            title = { Text("自定义 DNS (DoH)") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    Text(
                        text = "下载请求改用加密 DNS 解析域名，可绕过本地 DNS 污染、提升解析速度。仅影响下载引擎，不影响其他应用。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    Spacer(modifier = Modifier.height(8.dp))
                    presets.forEach { (url, label) ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            RadioButton(
                                selected = when {
                                    tempPick != null -> tempPick == presets.indexOfFirst { it.first == url }
                                    else -> (dohUrl ?: "") == url && !isCustom
                                },
                                onClick = {
                                    dohError = null
                                    tempPick = presets.indexOfFirst { it.first == url }
                                }
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(label, style = MaterialTheme.typography.bodyMedium)
                        }
                    }
                    // 选中「自动」时才显示各端点延迟：让用户直观看到"自动"到底选了谁、有多快
                    val autoSelected = (tempPick?.let { presets.getOrNull(it)?.first } ?: dohUrl) == AUTO_DOH
                    if (autoSelected) {
                        DohLatencyPanel()
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        RadioButton(
                            selected = isCustom,
                            onClick = {
                                dohError = null
                                tempPick = -1
                            }
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        OutlinedTextField(
                            value = customUrl,
                            onValueChange = {
                                dohError = null
                                customUrl = it.trim()
                                tempPick = -1
                            },
                            modifier = Modifier.weight(1f),
                            label = { Text("自定义 DoH URL") },
                            placeholder = { Text("https://…/dns-query") },
                            isError = dohError != null,
                            singleLine = true
                        )
                    }
                    dohError?.let { msg ->
                        Spacer(modifier = Modifier.height(6.dp))
                        Text(
                            text = msg,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error
                        )
                    }
                }
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        val pick = tempPick
                        when {
                            // 选中某个预设
                            pick != null && pick >= 0 -> {
                                dohUrl = presets[pick].first.ifBlank { null }
                                settingsRepo.dohUrl = dohUrl
                                showDohDialog = false
                            }
                            // 自定义（含已处于自定义态时点确定）
                            pick == -1 || (pick == null && isCustom) -> {
                                val trimmed = customUrl.trim()
                                if (!trimmed.startsWith("https://", ignoreCase = true) || trimmed.length <= "https://".length) {
                                    val msg = "自定义 DoH 地址必须以 https:// 开头"
                                    dohError = msg
                                    SnackbarController.show(msg)
                                } else {
                                    dohUrl = trimmed
                                    settingsRepo.dohUrl = trimmed
                                    showDohDialog = false
                                }
                            }
                            // 未操作：保持现值
                            else -> showDohDialog = false
                        }
                    }
                ) { Text("确定") }
            },
            dismissButton = {
                TextButton(onClick = { showDohDialog = false }) { Text("取消") }
            }
        )
    }

    // 锁屏保持下载：引导加入「忽略电池优化」白名单
    if (showBatteryDialog) {
        AlertDialog(
            onDismissRequest = { showBatteryDialog = false },
            title = { Text("保持后台下载") },
            text = {
                Text(
                    text = "为确保锁屏后下载不中断，建议将云取加入「忽略电池优化」白名单。是否前往系统设置？",
                    style = MaterialTheme.typography.bodyMedium
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        showBatteryDialog = false
                        runCatching {
                            context.startActivity(
                                Intent(
                                    Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                                    Uri.parse("package:${context.packageName}")
                                )
                            )
                        }
                    }
                ) { Text("前往设置") }
            },
            dismissButton = {
                TextButton(onClick = { showBatteryDialog = false }) { Text("暂不") }
            }
        )
    }

    // GitHub 镜像前缀编辑。与市场里的"按源配镜像"是两件事：这一项是**全局**的，
    // 作用于插件源、更新检查与远程图片（支持页赞赏码、README 图片）。
    if (showMirrorDialog) {
        GitHubMirrorDialog(
            initial = mirrorDraft,
            onDismiss = { showMirrorDialog = false },
            onSave = { value ->
                // 与 PluginRepository.setSourceMirror 同一套校验：镜像前缀必须是 http/https。
                // 这里**只校验不猜**：非法就退回原值并告知，不做静默修正。
                val trimmed = value.trim()
                if (trimmed.isNotEmpty()) {
                    val scheme = trimmed.substringBefore(':', "").lowercase()
                    if (scheme != "http" && scheme != "https") {
                        SnackbarController.show("镜像前缀必须是 http/https 地址")
                        return@GitHubMirrorDialog
                    }
                }
                val normalized = trimmed.ifEmpty { null }
                settingsRepo.githubMirrorPrefix = normalized
                com.yunget.app.ui.components.RemoteImageLoader.mirrorPrefix = normalized
                mirrorDraft = trimmed
                showMirrorDialog = false
                SnackbarController.show(
                    if (trimmed.isEmpty()) "已取消镜像（直连）" else "镜像已设为：$trimmed"
                )
            },
        )
    }

    if (showRestrictMarketDialog) {
        AlertDialog(
            onDismissRequest = { showRestrictMarketDialog = false },
            title = { Text("需要安全修复升级") },
            text = {
                Text(
                    "当前版本存在已知安全风险，已暂缓开放插件市场等在线入口。请先通过「检查更新」或官网下载升级至最新版本。",
                )
            },
            confirmButton = {
                TextButton(onClick = { showRestrictMarketDialog = false }) { Text("知道了") }
            },
        )
    }

    if (showToursDialog) {
        AlertDialog(
            onDismissRequest = { showToursDialog = false },
            title = { Text("功能引导") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    TourController.builtinTours.forEach { tour ->
                        Surface(
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(12.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerHighest,
                        ) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 12.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text(
                                    text = tour.title,
                                    style = MaterialTheme.typography.bodyMedium,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.weight(1f),
                                )
                                TextButton(
                                    enabled = tourController != null,
                                    onClick = {
                                        showToursDialog = false
                                        tourController?.start(tour.id) { route ->
                                            onTourNavigate?.invoke(route)
                                        }
                                    },
                                ) {
                                    Text("带我去看看 →")
                                }
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showToursDialog = false }) { Text("关闭") }
            },
        )
    }
}

/**
 * GitHub 镜像前缀编辑弹窗。
 *
 * 文案要说清两件容易误解的事：
 *  1. 它作用于**所有** GitHub 系地址（插件源、更新检查、图片），不只是插件；
 *  2. 换镜像**不影响校验** —— 插件照验 SHA-256 与签名（否则用户会以为这是个能绕验签的开关）。
 */
@Composable
private fun GitHubMirrorDialog(
    initial: String,
    onDismiss: () -> Unit,
    onSave: (String) -> Unit,
) {
    var draft by remember(initial) { mutableStateOf(initial) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("GitHub 网络镜像") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    text = "国内直连 raw.githubusercontent.com 经常取不到内容。填一个镜像前缀后，" +
                        "插件源、插件图片与应用更新会先走镜像、失败再回退直连。",
                    style = MaterialTheme.typography.bodyMedium,
                )
                OutlinedTextField(
                    value = draft,
                    onValueChange = { draft = it },
                    label = { Text("镜像前缀（留空 = 直连）") },
                    placeholder = { Text("https://gh.example.com/") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                Text(
                    text = "镜像只负责分发：取回的内容照验 SHA-256 与签名，换镜像不会让没验签的插件装得上。" +
                        "它只对 GitHub 系地址生效，其它图床不受影响。",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        },
        confirmButton = {
            TextButton(onClick = { onSave(draft) }) { Text("保存") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        },
    )
}

/** 导出网盘认证弹窗：AES 加密密码 + 导出范围（仅已登录 / 全部绑定） */
@Composable
private fun ExportAuthDialog(
    onDismiss: () -> Unit,
    onConfirm: (password: String, onlyLoggedIn: Boolean) -> Unit
) {
    var password by remember { mutableStateOf("") }
    var onlyLoggedIn by remember { mutableStateOf(true) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("导出网盘认证") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(
                    text = "设置至少 8 位密码对认证文件进行 AES 加密。密码请务必牢记，丢失无法找回。",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                OutlinedTextField(
                    value = password,
                    onValueChange = { password = it },
                    modifier = Modifier.fillMaxWidth(),
                    label = { Text("加密密码（至少 8 位）") },
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                    singleLine = true
                )
                Text(
                    text = "导出范围",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    RadioButton(
                        selected = onlyLoggedIn,
                        onClick = { onlyLoggedIn = true }
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    Text("仅导出当前已登录的网盘", style = MaterialTheme.typography.bodyMedium)
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    RadioButton(
                        selected = !onlyLoggedIn,
                        onClick = { onlyLoggedIn = false }
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    Text("导出全部绑定的网盘", style = MaterialTheme.typography.bodyMedium)
                }
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(password, onlyLoggedIn) },
                enabled = password.length >= 8
            ) { Text("导出") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        }
    )
}

/** 导入加密备份弹窗：输入解密密码 */
@Composable
private fun ImportAuthDialog(
    onDismiss: () -> Unit,
    onConfirm: (password: String) -> Unit
) {
    var password by remember { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("导入网盘认证") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(
                    text = "该备份文件已加密，请输入导出时设置的密码进行解密。",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                OutlinedTextField(
                    value = password,
                    onValueChange = { password = it },
                    modifier = Modifier.fillMaxWidth(),
                    label = { Text("解密密码") },
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                    singleLine = true
                )
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(password) },
                enabled = password.isNotBlank()
            ) { Text("解密并导入") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        }
    )
}

@Composable
private fun SettingsOverview(threads: Int, concurrent: Int, engineName: String, onEngine: () -> Unit) {
    val ui = LocalUiMetrics.current
    val interactionSource = remember { MutableInteractionSource() }
    val pressed by interactionSource.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.985f else 1f,
        animationSpec = spatialFast(),
        label = "settingsOverviewScale",
    )
    Surface(
        onClick = onEngine,
        interactionSource = interactionSource,
        modifier = Modifier
            .fillMaxWidth()
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            },
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        contentColor = MaterialTheme.colorScheme.onSurface,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = ui.space(14.dp), vertical = ui.space(12.dp)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Surface(
                modifier = Modifier.size(38.dp),
                shape = RoundedCornerShape(10.dp),
                color = MaterialTheme.colorScheme.primaryContainer,
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Icon(
                        Icons.Outlined.Memory,
                        contentDescription = null,
                        modifier = Modifier.size(20.dp),
                        tint = MaterialTheme.colorScheme.primary,
                    )
                }
            }
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    engineName,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                )
                Text(
                    "并发 $concurrent 项 · 每项 $threads 连接",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Icon(
                Icons.Outlined.ChevronRight,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun SettingsQuickActions(
    onTheme: () -> Unit,
    onLogs: () -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        SettingsQuickAction(Icons.Outlined.Palette, "主题外观", onTheme, Modifier.weight(1f))
        SettingsQuickAction(Icons.AutoMirrored.Outlined.ReceiptLong, "实时日志", onLogs, Modifier.weight(1f))
    }
}

@Composable
private fun SettingsQuickAction(
    icon: ImageVector,
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val interactionSource = remember { MutableInteractionSource() }
    val pressed by interactionSource.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.96f else 1f,
        animationSpec = spatialFast(),
        label = "quickActionScale",
    )
    Surface(
        onClick = onClick,
        interactionSource = interactionSource,
        modifier = modifier
            .heightIn(min = 62.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            },
        shape = com.yunget.app.ui.theme.yunUiCardShape(),
        color = com.yunget.app.ui.theme.yunUiCardContainerColor(),
        border = com.yunget.app.ui.theme.yunUiCardBorder(),
        shadowElevation = com.yunget.app.ui.theme.yunUiCardShadowElevation(),
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 10.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Icon(icon, contentDescription = null, modifier = Modifier.size(21.dp), tint = MaterialTheme.colorScheme.primary)
            Text(
                label,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
            )
        }
    }
}

@Composable
private fun SettingsGroup(
    title: String,
    description: String,
    content: @Composable ColumnScope.() -> Unit,
) {
    SettingsSection(
        title,
        description.takeIf { com.yunget.app.ui.theme.LocalShowSettingDescriptions.current },
        LocalUiMetrics.current.space(8.dp),
        content,
    )
}

@Composable
private fun SettingsDivider() {
    HorizontalDivider(
        Modifier.padding(start = 50.dp, end = 16.dp),
        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f),
    )
}

/** 生产设置行：常规尺寸使用 Material ListItem，大字下把说明和附加操作移到完整宽度。 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun SettingsItem(
    icon: ImageVector,
    title: String,
    description: String,
    onClick: () -> Unit,
    onLongClick: (() -> Unit)? = null,
    trailing: @Composable (() -> Unit)? = null,
    checked: Boolean? = null,
    valueText: String? = null,
    highlight: Boolean = false,
    modifier: Modifier = Modifier,
) {
    val ui = LocalUiMetrics.current
    val bringIntoView = remember { BringIntoViewRequester() }
    LaunchedEffect(highlight) {
        if (highlight) {
            delay(120)
            runCatching { bringIntoView.bringIntoView() }
        }
    }
    val supporting = com.yunget.app.ui.theme.settingSupportingText(
        description, valueText, com.yunget.app.ui.theme.LocalShowSettingDescriptions.current,
    )
    val interactionSource = remember { MutableInteractionSource() }
    val pressed by interactionSource.collectIsPressedAsState()
    val pressedBackground by animateColorAsState(
        targetValue = when {
            highlight -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.55f)
            pressed -> MaterialTheme.colorScheme.primary.copy(alpha = 0.055f)
            else -> Color.Transparent
        },
        animationSpec = motionTween(if (highlight) 260 else 120),
        label = "settingsRowPress",
    )
    BoxWithConstraints(modifier.fillMaxWidth().bringIntoViewRequester(bringIntoView)) {
    val showDescriptions = com.yunget.app.ui.theme.LocalShowSettingDescriptions.current
    val inlineValue = !showDescriptions && !valueText.isNullOrBlank() && valueText.length <= 24 &&
        trailing == null && maxWidth >= 340.dp &&
        LocalDensity.current.fontScale * ui.fontScale <= 1.15f
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(pressedBackground)
            .semantics {
                if (checked != null) {
                    toggleableState = ToggleableState(checked)
                    stateDescription = if (checked) "已开启" else "已关闭"
                }
            }
            .combinedClickable(
                interactionSource = interactionSource,
                indication = ripple(),
                role = if (checked == null) Role.Button else Role.Switch,
                onClick = onClick,
                onLongClick = onLongClick,
            )
            .heightIn(min = if (supporting == null || inlineValue) 56.dp else 68.dp)
            .padding(horizontal = 16.dp, vertical = ui.space(10.dp)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(icon, contentDescription = null, modifier = Modifier.size(22.dp),
            tint = MaterialTheme.colorScheme.onSurfaceVariant)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(title, style = MaterialTheme.typography.titleMedium)
            if (supporting != null && !inlineValue) {
                Text(
                    supporting, style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 2, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                )
            }
            if (showDescriptions && !valueText.isNullOrBlank() && valueText != supporting) {
                Text(valueText, style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.accentText, maxLines = 2,
                    overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
            }
        }
        if (inlineValue) Text(valueText.orEmpty(), Modifier.widthIn(max = 124.dp),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1,
            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
        if (trailing != null) trailing()
        else Icon(
            Icons.Outlined.ChevronRight,
            null,
            Modifier.size(20.dp),
            tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.72f),
        )
    }
    }
}

@Composable
private fun RadioThreadRow(value: Int, threads: Int, onSelect: (Int) -> Unit, modifier: Modifier = Modifier) {
    Row(
        modifier = modifier
            .heightIn(min = 48.dp)
            .clip(RoundedCornerShape(16.dp))
            .selectable(selected = threads == value, role = Role.RadioButton, onClick = { onSelect(value) })
            .padding(horizontal = 8.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        RadioButton(selected = threads == value, onClick = null, modifier = Modifier.size(24.dp))
        Text("$value 线程", style = MaterialTheme.typography.bodyLarge)
    }
}

/** Screenshot Preview 使用真实生产分组与行，不实例化 Repository 或启动网络请求。 */
@Composable
internal fun SettingsPreviewContent() {
    val ui = LocalUiMetrics.current
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(ui.space(14.dp)),
        verticalArrangement = Arrangement.spacedBy(ui.space(14.dp))
    ) {
        item { SettingsOverview(threads = 16, concurrent = 3, engineName = "TurboDL", onEngine = {}) }
        item {
            SettingsQuickActions(
                onTheme = {},
                onLogs = {},
            )
        }
        item {
            SettingsGroup("下载与引擎", "保存位置、并发限速、引擎参数与自动安装") {
                SettingsItem(Icons.Outlined.FolderOpen, "下载保存目录", "系统默认 Download（点击自定义）", {}, valueText = "Download")
                SettingsDivider()
                SettingsItem(Icons.Outlined.Layers, "并发与速度限制", "3 并发 · 16 线程 · 不限速 · 自动重试 3 次", {}, valueText = "3 并发 · 16 线程")
                SettingsDivider()
                SettingsItem(Icons.Outlined.Memory, "TurboDL 下载引擎与高级参数", "自适应分片、慢启动、连接预热与分网盘安全并发", {}, valueText = "TurboDL")
                SettingsDivider()
                SettingsItem(Icons.Outlined.SystemUpdate, "APK 下载完成自动唤起安装", "仅在应用位于前台且校验通过时触发系统安装器", {},
                    checked = true, trailing = { Switch(checked = true, onCheckedChange = null) })
            }
        }
        item {
            SettingsGroup("解析与网络", "插件扩展、剪贴板识别、镜像与域名解析") {
                SettingsItem(Icons.Outlined.Extension, "插件与插件市场", "已安装 3 · 已启用 3，支持自定义解析脚本", {}, valueText = "已启用 3")
                SettingsDivider()
                SettingsItem(Icons.Outlined.ContentPaste, "自动识别剪贴板", "复制分享链接后自动提示解析", {},
                    checked = true, trailing = { Switch(checked = true, onCheckedChange = null) })
                SettingsDivider()
                SettingsItem(Icons.Outlined.Dns, "GitHub 网络镜像与自定义 DNS", "自动镜像加速 · 系统默认 DoH", {}, valueText = "自动 / 直连")
            }
        }
        item {
            SettingsGroup("外观与后台", "主题配色、缩略图、锁屏保活与进度通知") {
                SettingsItem(Icons.Outlined.Palette, "主题、配色与列表显示", "动态色彩、深浅色、缩略图与紧凑度设置", {})
                SettingsDivider()
                SettingsItem(
                    icon = Icons.Outlined.Power, title = "锁屏后保持下载",
                    description = "维持网络连接，并可加入忽略电池优化名单", onClick = {},
                    checked = true, trailing = { Switch(checked = true, onCheckedChange = null) }
                )
                SettingsDivider()
                SettingsItem(
                    icon = Icons.Outlined.Notifications, title = "通知栏下载进度",
                    description = "实时显示进度条与当前传输速率", onClick = {},
                    checked = true, trailing = { Switch(checked = true, onCheckedChange = null) }
                )
            }
        }
        item {
            SettingsGroup("备份、迁移与更新", "大版本升级准备、WebDAV 加密同步与低打扰更新") {
                SettingsItem(Icons.Outlined.Backup, "升级自检与本地快照 (3.0.0)", "历史核对、目录修复、不含凭证的快照导出与回退", {})
                SettingsDivider()
                SettingsItem(Icons.Outlined.Restore, "网盘认证与 WebDAV 加密备份", "使用口令加密备份与跨设备恢复登录态", {})
                SettingsDivider()
                SettingsItem(Icons.Outlined.SystemUpdate, "检查更新与低打扰提醒", "支持提醒频率、时段、跳过本版与测试版退出指引", {}, valueText = "v3.0.0")
            }
        }
        item {
            SettingsGroup("关于云取", "更新内容、赞助与求星标、社区与 AI 协作致谢") {
                SettingsItem(Icons.Outlined.Campaign, "本版更新内容", "查看 v3.0.0 更新亮点、项目声明与修复清单", {}, valueText = "v3.0.0")
                SettingsDivider()
                SettingsItem(Icons.Outlined.VolunteerActivism, "支持开发与求星标", "微信 / 支付宝扫码赞赏，或前往 GitHub 点亮 Star", {})
                SettingsDivider()
                SettingsItem(Icons.Outlined.Info, "关于云取与 AI 协作致谢", "由维护者与 DeepSeek、ChatGPT、Gemini 协作打磨", {})
            }
        }
    }
}

/** 速度限制展示文案：0=不限速；>=1MB/s 显示 MB/s，否则 KB/s */
private fun speedLimitText(bps: Long): String {
    if (bps <= 0) return "不限速"
    return if (bps >= 1024 * 1024) {
        val mb = bps / (1024.0 * 1024.0)
        if (mb >= 10) String.format("%.0f MB/s", mb) else String.format("%.1f MB/s", mb)
    } else {
        "${bps / 1024} KB/s"
    }
}


/**
 * 各公共 DoH 端点的实时延迟面板。
 *
 * 【为什么要有】用户此前只能二选一（系统 DNS / 手填一个 DoH），看不到"哪个快"。
 * 开了自动模式后也想知道它到底选了谁。这里把每个端点的解析延迟画出来，
 * 并把最快的那条标为已选中 —— 一眼能看出当前网络下哪个 DoH 可用。
 *
 * 【只测一次】进入面板时探测一次（并发，最多约 4 秒），不做定时轮询：
 * 这是"看一眼"的信息，持续探测只会白耗流量与电量。
 */
@Composable
private fun DohLatencyPanel() {
    var results by remember { mutableStateOf<List<Pair<String, Long>>?>(null) }
    var probing by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        if (results == null && !probing) {
            probing = true
            results = runCatching {
                // 【必须切 IO】probeDohLatency 是**同步阻塞** API：内部把候选端点丢进线程池后，
                // 用 futures[i].get(remaining) 阻塞调用线程，总期限 4 秒（网络 socket 在池线程上，
                // 所以不抛 NetworkOnMainThreadException，但会直接冻住 UI）。
                // LaunchedEffect 跑在主线程，必须自己切走。
                withContext(Dispatchers.IO) { TurboHttpClients.probeDohLatency() }
            }.getOrDefault(emptyList())
            probing = false
        }
    }
    val list = results
    Spacer(modifier = Modifier.height(4.dp))
    Text(
        text = if (probing) "正在测速…" else "各 DoH 端点延迟（越短越好）",
        style = MaterialTheme.typography.labelMedium,
        color = MaterialTheme.colorScheme.onSurfaceVariant
    )
    if (list != null) {
        val best = list.filter { it.second >= 0 }.minByOrNull { it.second }
        list.forEach { (url, ms) ->
            val label = url.removePrefix("https://").substringBefore('/')
            val isBest = best != null && url == best.first
            Row(
                modifier = Modifier.fillMaxWidth().padding(vertical = 1.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = if (isBest) "✔ " else "   ",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.primary
                )
                Text(
                    text = label,
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.weight(1f)
                )
                Text(
                    text = if (ms < 0) "不可用" else "${ms}ms",
                    style = MaterialTheme.typography.bodyMedium,
                    color = when {
                        ms < 0 -> MaterialTheme.colorScheme.error
                        isBest -> MaterialTheme.colorScheme.primary
                        else -> MaterialTheme.colorScheme.onSurfaceVariant
                    }
                )
            }
        }
    }
}
