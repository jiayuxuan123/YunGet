package com.yunget.app.ui

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.unit.dp
import androidx.core.content.pm.PackageInfoCompat
import com.yunget.app.BuildConfig
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Bookmarks
import androidx.compose.material.icons.outlined.Checklist
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material3.LargeTopAppBar
import androidx.compose.material3.TopAppBar
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.rememberTopAppBarState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.text.font.FontWeight
import androidx.lifecycle.viewmodel.compose.viewModel
import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.PowerManager
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.outlined.Backup
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Security
import androidx.compose.material.icons.outlined.SystemUpdate
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.runtime.DisposableEffect
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.core.content.ContextCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.yunget.app.data.backup.AndroidWebDavSync
import com.yunget.app.data.security.CredentialStore
import com.yunget.app.data.community.CommunityApi
import com.yunget.app.data.update.RemoteConfigClient
import com.yunget.app.data.update.VersionPolicyClient
import com.yunget.app.data.update.VersionPolicyStatus
import com.yunget.app.data.update.VersionPolicyVerdict
import com.yunget.app.ui.components.WebDavBackupDialog
import com.yunget.app.ui.theme.spatialDefault
import com.yunget.app.ui.theme.spatialFast
import com.yunget.app.ui.theme.effectsDefault
import com.yunget.app.ui.theme.effectsFast
import com.yunget.app.ui.theme.AppUiStyle
import com.yunget.app.ui.theme.LocalAppUiStyle
import com.yunget.app.data.db.AppDatabase
import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.download.DownloadManager
import com.yunget.app.data.download.DownloadSource
import com.yunget.app.data.download.DownloadSubmissionContext
import com.yunget.app.data.backup.AuthBackupManager
import com.yunget.app.data.network.BaiduApi
import com.yunget.app.data.network.C139Api
import com.yunget.app.data.network.GuangYaApi
import com.yunget.app.data.network.ILanzouApi
import com.yunget.app.data.network.LanzouApi
import com.yunget.app.data.network.Pan115Api
import com.yunget.app.data.network.Pan123Api
import com.yunget.app.data.network.QuarkApi
import com.yunget.app.data.network.UCApi
import com.yunget.app.data.network.XunleiApi
import com.yunget.app.data.prefs.SettingsRepository
import com.yunget.app.data.update.UpdateChecker
import com.yunget.app.data.repository.BaiduAccountRepository
import com.yunget.app.data.repository.BaiduResolveRepository
import com.yunget.app.data.repository.C139AccountRepository
import com.yunget.app.data.repository.C139ResolveRepository
import com.yunget.app.data.repository.GuangYaAccountRepository
import com.yunget.app.data.repository.GuangYaResolveRepository
import com.yunget.app.data.repository.ILanzouAccountRepository
import com.yunget.app.data.repository.ILanzouResolveRepository
import com.yunget.app.data.repository.LanzouAccountRepository
import com.yunget.app.data.repository.LanzouResolveRepository
import com.yunget.app.data.repository.Pan115AccountRepository
import com.yunget.app.data.repository.Pan115ResolveRepository
import com.yunget.app.data.repository.Pan123AccountRepository
import com.yunget.app.data.repository.Pan123ResolveRepository
import com.yunget.app.data.repository.QuarkAccountRepository
import com.yunget.app.data.repository.QuarkResolveRepository
import com.yunget.app.data.repository.UCAccountRepository
import com.yunget.app.data.repository.UCResolveRepository
import com.yunget.app.data.repository.XunleiAccountRepository
import com.yunget.app.data.repository.XunleiResolveRepository
import com.yunget.app.ui.login.BaiduLoginScreen
import com.yunget.app.ui.login.C139LoginScreen
import com.yunget.app.ui.login.GuangYaLoginScreen
import com.yunget.app.ui.login.ILanzouLoginScreen
import com.yunget.app.ui.login.LanzouLoginScreen
import com.yunget.app.ui.login.Pan115LoginScreen
import com.yunget.app.ui.login.Pan123LoginScreen
import com.yunget.app.ui.login.QuarkLoginScreen
import com.yunget.app.ui.login.UCLoginScreen
import com.yunget.app.ui.login.XunleiLoginScreen
import com.yunget.app.ui.login.XunleiVerifyWebViewScreen
import com.yunget.app.ui.navigation.MainTab
import com.yunget.app.ui.navigation.SharedBottomBar
import com.yunget.app.ui.navigation.SharedNavigationRail
import com.yunget.app.ui.navigation.usesNavigationRail
import com.yunget.app.ui.theme.motionTween
import com.yunget.app.ui.screens.AboutScreen
import com.yunget.app.ui.screens.AnalyticsDisclosureDialog
import com.yunget.app.ui.screens.CollectionsScreen
import com.yunget.app.ui.screens.DevicePairingScreen
import com.yunget.app.ui.screens.DownloadScreen
import com.yunget.app.ui.screens.DriveScreen
import com.yunget.app.ui.screens.OnboardingScreen
import com.yunget.app.ui.screens.ResolveScreen
import com.yunget.app.ui.screens.LogViewerScreen
import com.yunget.app.ui.screens.DownloadEngineScreen
import com.yunget.app.ui.screens.PluginsScreen
import com.yunget.app.ui.screens.PluginMarketScreen
import com.yunget.app.ui.screens.SettingsScreen
import com.yunget.app.ui.screens.CommunityWebScreen
import com.yunget.app.ui.screens.SupportScreen
import com.yunget.app.ui.screens.ThemeScreen
import com.yunget.app.ui.screens.UpdateDialog
import com.yunget.app.ui.tour.SpotlightTourOverlay
import com.yunget.app.ui.tour.TourController
import com.yunget.app.ui.viewmodel.BaiduAccountViewModel
import com.yunget.app.ui.viewmodel.BaiduCloudViewModel
import com.yunget.app.ui.viewmodel.C139AccountViewModel
import com.yunget.app.ui.viewmodel.C139CloudViewModel
import com.yunget.app.ui.viewmodel.DownloadManagerViewModel
import com.yunget.app.ui.viewmodel.DownloadViewModel
import com.yunget.app.ui.viewmodel.DriveQuotaViewModel
import com.yunget.app.ui.viewmodel.GuangYaAccountViewModel
import com.yunget.app.ui.viewmodel.GuangYaCloudViewModel
import com.yunget.app.ui.viewmodel.ILanzouAccountViewModel
import com.yunget.app.ui.viewmodel.ILanzouCloudViewModel
import com.yunget.app.ui.viewmodel.LanzouAccountViewModel
import com.yunget.app.ui.viewmodel.LanzouCloudViewModel
import com.yunget.app.ui.viewmodel.Pan115AccountViewModel
import com.yunget.app.ui.viewmodel.Pan115CloudViewModel
import com.yunget.app.ui.viewmodel.Pan123AccountViewModel
import com.yunget.app.ui.viewmodel.Pan123CloudViewModel
import com.yunget.app.ui.viewmodel.QuarkAccountViewModel
import com.yunget.app.ui.viewmodel.QuarkCloudViewModel
import com.yunget.app.ui.screens.BookmarkScreen
import com.yunget.app.ui.viewmodel.BookmarkViewModel
import com.yunget.app.ui.viewmodel.ResolveViewModel
import com.yunget.app.ui.viewmodel.UCCoudViewModel
import com.yunget.app.ui.viewmodel.UCAccountViewModel
import com.yunget.app.ui.viewmodel.XunleiAccountViewModel
import com.yunget.app.ui.viewmodel.XunleiCloudViewModel
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import com.yunget.app.data.network.HttpClients
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.IconButton
import androidx.compose.material3.TextButton

/**
 * 主页框架：
 * - 顶部可折叠大标题（LargeTopAppBar），切换 Tab 时标题文字随 Tab 变化，折叠状态不受影响；
 * - 导航 Tab（解析 / 网盘 / 下载 / 设置）：竖屏为底部导航栏（NavigationBar），横屏切换为侧边导航栏（NavigationRail）；
 * - 通过 SaveableStateHolder 保存各页面状态，切换 Tab 再切回来不会重置；
 * - 夸克登录页全屏覆盖展示。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MainScreen(
    /**
     * 从深链接 / 系统分享 / 选中文本解析传进来的待解析内容。
     *
     * 由 MainActivity 持有并在 onCreate/onNewIntent 时赋值；这里只在**值变化时**消费一次，
     * 消费完立即回调置 null —— 否则每次重组都会重新解析，用户会被反复弹回解析页。
     */
    incomingLink: String? = null,
    onIncomingLinkConsumed: () -> Unit = {},
) {
    var currentTab by rememberSaveable { mutableStateOf(MainTab.Resolve) }
    var activeDownloadTabRequest by rememberSaveable { mutableStateOf(0) }
    fun openActiveDownloads() {
        activeDownloadTabRequest++
        currentTab = MainTab.Download
    }
    var showQuarkLogin by rememberSaveable { mutableStateOf(false) }
    var showUCLogin by rememberSaveable { mutableStateOf(false) }
    var showXunleiLogin by rememberSaveable { mutableStateOf(false) }
    var showXunleiVerify by rememberSaveable { mutableStateOf(false) }
    var xunleiVerifyUrl by rememberSaveable { mutableStateOf("") }
    var xunleiVerifyDeviceId by rememberSaveable { mutableStateOf("") }
    var showBaiduLogin by rememberSaveable { mutableStateOf(false) }
    var showC139Login by rememberSaveable { mutableStateOf(false) }
    var showPan123Login by rememberSaveable { mutableStateOf(false) }
    var showPan115Login by rememberSaveable { mutableStateOf(false) }
    var showGuangYaLogin by rememberSaveable { mutableStateOf(false) }
    var showILanzouLogin by rememberSaveable { mutableStateOf(false) }
    var showLanzouLogin by rememberSaveable { mutableStateOf(false) }
    var loginAddNew by rememberSaveable { mutableStateOf(false) }
    var showAbout by rememberSaveable { mutableStateOf(false) }
    var showContributors by rememberSaveable { mutableStateOf(false) }
    var showLicenses by rememberSaveable { mutableStateOf(false) }
    var licensesInitialTabName by rememberSaveable { mutableStateOf(com.yunget.app.ui.screens.LicensesTab.THIRD_PARTY.name) }
    var licensesInitialDocId by rememberSaveable { mutableStateOf<String?>(null) }
    var showFaq by rememberSaveable { mutableStateOf(false) }
    var communityOpenQuiz by rememberSaveable { mutableStateOf(false) }
    var communityUseWeb by rememberSaveable { mutableStateOf(false) }
    var showSupport by rememberSaveable { mutableStateOf(false) }
    var showTheme by rememberSaveable { mutableStateOf(false) }
    var showYunUiStudio by rememberSaveable { mutableStateOf(false) }
    var showWhatsNew by if (com.yunget.app.StartupRecoveryPolicy.ISOLATE_AUTOMATIC_WHATS_NEW) {
        remember { mutableStateOf(false) }
    } else {
        rememberSaveable { mutableStateOf(false) }
    }
    var showMigrationPrep by rememberSaveable { mutableStateOf(false) }
    /** 网盘链接收藏（解析页标题栏入口，独立覆盖层）。 */
    var showBookmarks by rememberSaveable { mutableStateOf(false) }
    val saveableStateHolder = rememberSaveableStateHolder()

    val context = LocalContext.current
    val haptic = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()
    // 横屏时使用侧边导航栏（NavigationRail），竖屏保持底部导航栏（NavigationBar）
    val configuration = LocalConfiguration.current
    val useNavigationRail = usesNavigationRail(configuration.screenWidthDp, configuration.screenHeightDp)
    // 首次启动引导页（context 声明后检测）
    var showOnboarding by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        val prefs = context.getSharedPreferences("yunget_prefs", android.content.Context.MODE_PRIVATE)
        showOnboarding = !prefs.getBoolean("onboarding_shown", false)
    }

    // 更新检测：优先请求官网镜像，失败回退 GitHub Release（按设置决定是否包含预发布版）
    var showUpdateDialog by remember { mutableStateOf(false) }
    var pendingRelease by remember { mutableStateOf<UpdateChecker.Release?>(null) }
    var policyVerdict by remember { mutableStateOf(VersionPolicyVerdict()) }
    var remoteConfig by remember { mutableStateOf(com.yunget.app.data.update.RemoteConfigPayload()) }
    var lastRemoteConfigAtMs by remember { androidx.compose.runtime.mutableLongStateOf(0L) }
    var remoteConfigChecking by remember { mutableStateOf(false) }
    var dismissedRemoteBannerId by rememberSaveable { mutableStateOf("") }
    var dismissedHotfixId by rememberSaveable { mutableStateOf("") }
    var lastPolicyCheckAtMs by remember { androidx.compose.runtime.mutableLongStateOf(0L) }
    var policyChecking by remember { mutableStateOf(false) }
    var warnDismissedInSession by remember { mutableStateOf(false) }
    var checkingSecurityUpgrade by remember { mutableStateOf(false) }
    var showPolicyBackupMenu by remember { mutableStateOf(false) }
    var showPolicyWebDavDialog by remember { mutableStateOf(false) }
    var showPolicyLocalExportDialog by remember { mutableStateOf(false) }
    var showRestrictNoticeDialog by remember { mutableStateOf(false) }

    fun refreshVersionPolicy(force: Boolean = false, showResultToast: Boolean = false) {
        val now = System.currentTimeMillis()
        val ttlMs = policyVerdict.ttlSeconds * 1000L
        if (!force && lastPolicyCheckAtMs > 0L && now - lastPolicyCheckAtMs < ttlMs) return
        if (policyChecking) return
        scope.launch {
            policyChecking = true
            val next = VersionPolicyClient.fetch(context)
            val prevStatus = policyVerdict.status
            policyVerdict = next
            lastPolicyCheckAtMs = System.currentTimeMillis()
            if (next.status != prevStatus) {
                warnDismissedInSession = false
            }
            policyChecking = false
            if (showResultToast) {
                SnackbarController.show(
                    if (!next.status.isHardBlocked && next.status != VersionPolicyStatus.RESTRICT) {
                        "已刷新状态，当前版本可正常使用"
                    } else {
                        "已刷新安全修复更新状态"
                    },
                )
            }
        }
    }

    fun refreshRemoteConfig(force: Boolean = false) {
        if (com.yunget.app.StartupRecoveryPolicy.ISOLATE_REMOTE_CONFIG) return
        val repo = SettingsRepository(context)
        if (!repo.remoteConfigEnabled) {
            lastRemoteConfigAtMs = 0L
            remoteConfig = RemoteConfigClient.defaultPayload()
            com.yunget.app.ui.theme.SeasonalThemeGate.resetRemoteOverrides()
            return
        }
        val now = System.currentTimeMillis()
        val ttlMs = remoteConfig.ttlSeconds * 1000L
        if (!force && lastRemoteConfigAtMs > 0L && now - lastRemoteConfigAtMs < ttlMs) return
        if (remoteConfigChecking) return
        remoteConfigChecking = true
        scope.launch {
            val next = try {
                RemoteConfigClient.fetch(context)
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                android.util.Log.w("YunGet", "Remote config unavailable; continuing locally", error)
                com.yunget.app.data.update.RemoteConfigPayload()
            } finally {
                remoteConfigChecking = false
            }
            if (!SettingsRepository(context).remoteConfigEnabled) return@launch
            remoteConfig = next
            lastRemoteConfigAtMs = System.currentTimeMillis()
            if (next.killSwitch) {
                com.yunget.app.ui.theme.SeasonalThemeGate.resetRemoteOverrides()
                // A remote kill switch must not immediately reactivate the local calendar theme.
                com.yunget.app.ui.theme.SeasonalThemeGate.applyRemoteFestive(
                    mode = "force_off", startYmd = 0, endYmd = 0, badgeText = "",
                )
            } else {
                com.yunget.app.ui.theme.SeasonalThemeGate.applyRemoteFestive(
                    mode = next.festiveSkin.mode,
                    startYmd = next.festiveSkin.startYmd,
                    endYmd = next.festiveSkin.endYmd,
                    badgeText = next.festiveSkin.badgeText,
                )
            }
        }
    }

    LaunchedEffect(Unit) {
        refreshVersionPolicy(force = true)
        refreshRemoteConfig(force = true)
    }

    if (!com.yunget.app.StartupRecoveryPolicy.ISOLATE_REMOTE_CONFIG) {
        DisposableEffect(context) {
            val prefs = context.applicationContext.getSharedPreferences("yunget_settings", Context.MODE_PRIVATE)
            val listener = android.content.SharedPreferences.OnSharedPreferenceChangeListener { _, key ->
                if (key == "remote_config_enabled" || key == null) refreshRemoteConfig(force = true)
            }
            prefs.registerOnSharedPreferenceChangeListener(listener)
            onDispose { prefs.unregisterOnSharedPreferenceChangeListener(listener) }
        }
    }

    val lifecycleOwner = LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                refreshVersionPolicy(force = false)
                refreshRemoteConfig(force = false)
            } else if (event == Lifecycle.Event.ON_STOP) {
                com.yunget.app.data.analytics.AnonymousAnalytics.flushNow()
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    LaunchedEffect(Unit) {
        val repo = SettingsRepository(context)
        val now = System.currentTimeMillis()
        if (!com.yunget.app.data.backup.MigrationPrepManager.shouldAutoCheckUpdate(
                frequency = repo.updateCheckFrequency,
                remindWindow = repo.updateRemindWindow,
                lastCheckAtMs = repo.lastUpdateCheckAtMs,
                nowMs = now,
            )
        ) {
            return@LaunchedEffect
        }
        repo.lastUpdateCheckAtMs = now
        val includePrerelease = repo.acceptPrereleaseUpdate
        val release = UpdateChecker.fetchLatestRelease(
            includePrerelease = includePrerelease,
            context = context,
        ) ?: return@LaunchedEffect
        val current = UpdateChecker.currentVersion(context)
        val ignored = repo.skippedUpdateVersion
        if (UpdateChecker.compareVersions(release.tagName, current) > 0 &&
            !com.yunget.app.data.backup.MigrationPrepManager.isVersionSkipped(release.tagName, ignored)
        ) {
            pendingRelease = release
            showUpdateDialog = true
        }
    }
    LaunchedEffect(showOnboarding) {
        if (!com.yunget.app.StartupRecoveryPolicy.ISOLATE_AUTOMATIC_WHATS_NEW && !showOnboarding) {
            val repo = SettingsRepository(context)
            val current = UpdateChecker.currentVersion(context)
            if (current.isNotBlank() && repo.lastSeenWhatsNewVersion != current) {
                showWhatsNew = true
            }
        }
    }
    val api = remember { QuarkApi() }
    val ucApi = remember { UCApi() }
    val xunleiApi = remember { XunleiApi() }
    val baiduApi = remember { BaiduApi() }
    val c139Api = remember { C139Api() }
    val pan123Api = remember { Pan123Api() }
    val pan115Api = remember { Pan115Api() }
    val guangyaApi = remember { GuangYaApi() }
    val ilanzouApi = remember { ILanzouApi() }
    val lanzouApi = remember { LanzouApi() }
    val db = remember { AppDatabase.get(context) }
    val settings = remember { SettingsRepository(context) }
    // 本机密钥失效提示：改锁屏密码/指纹、系统升级等会让 Android Keystore 里的密钥永久作废，
    // 此时加密保存的网盘凭证解不开了。数据层已把失效的那条清掉，这里负责**告诉用户
    // 为什么突然要重新登录**（不然就是「账号莫名其妙没了」）。
    //
    // 位置必须在 AppDatabase.get() **之后**：注册「密钥被重建」监听、以及第一次读账号
    // 都发生在建库那一步，之前读标记只会读到旧值，导致本次启动不弹、要等下次启动才弹。
    // 标记写在 SharedPreferences 里，所以进程被杀后重启仍会补弹，直到用户点「知道了」。
    var credentialLostNotice by remember { mutableStateOf(CredentialStore.hasKeyLostNotice(context)) }
    // 启动时同步「忽略 SSL 证书」开关（设置页隐藏菜单持久化，全局客户端即时生效）
    LaunchedEffect(Unit) { HttpClients.ignoreSsl = settings.ignoreSslCert }
    // 把用户配置的 GitHub 镜像前缀交给远程图片加载器。
    //
    // 此前这个全局变量**没有任何地方赋值**，于是 README 图片与插件支持条目里的图片
    // 全部直连 raw.githubusercontent.com —— 国内基本加载不出来（支持页的赞赏码就是
    // 第一个暴露出来的例子）。这里按设置注入：图片与插件源、更新检查走同一套镜像规则
    // （仅对 GitHub 域生效、失败自动回退直连，见 RemoteImageLoader.load）。
    val githubMirror = settings.githubMirrorPrefix.orEmpty()
    LaunchedEffect(githubMirror) {
        com.yunget.app.ui.components.RemoteImageLoader.mirrorPrefix = githubMirror
    }
    val repository = remember {
        QuarkAccountRepository(db.quarkAccountDao(), api)
    }
    val ucRepository = remember {
        UCAccountRepository(db.ucAccountDao(), ucApi)
    }
    val xunleiRepository = remember {
        XunleiAccountRepository(db.xunleiAccountDao(), xunleiApi)
    }
    val baiduRepository = remember {
        BaiduAccountRepository(db.baiduAccountDao(), baiduApi)
    }
    val c139Repository = remember {
        C139AccountRepository(db.c139AccountDao())
    }
    val pan123Repository = remember {
        Pan123AccountRepository(db.pan123AccountDao(), pan123Api)
    }
    val pan115Repository = remember {
        Pan115AccountRepository(db.pan115AccountDao(), pan115Api)
    }
    val guangyaRepository = remember {
        GuangYaAccountRepository(db.guangYaAccountDao(), guangyaApi)
    }
    // 光鸭业务 API（个人盘 / 分享）必须带 did 设备头：从仓库缓存的 deviceId 同步注入
    guangyaApi.deviceIdProvider = { guangyaRepository.cachedDeviceId() }
    val ilanzouRepository = remember {
        ILanzouAccountRepository(db.iLanzouAccountDao(), ilanzouApi)
    }
    val lanzouRepository = remember {
        LanzouAccountRepository(db.lanzouAccountDao(), lanzouApi)
    }
    // 网盘认证备份：打包/恢复各平台凭证
    val backupManager = remember {
        AuthBackupManager(
            db.quarkAccountDao(),
            db.ucAccountDao(),
            db.xunleiAccountDao(),
            db.baiduAccountDao(),
            db.c139AccountDao(),
            db.pan123AccountDao(),
            db.pan115AccountDao(),
            db.guangYaAccountDao(),
            db.iLanzouAccountDao(),
            db.lanzouAccountDao()
        )
    }
    // 下载管理器：交给 ViewModel 持有，生命周期与 Activity 真正结束对齐。
    //
    // 【为什么不用 `remember {}`】`remember` 无 key，Activity 重建（旋转屏幕/改主题/改图标）
    // 就会新建一个管理器；而 7 个业务 ViewModel 在构造时强引用管理器、且配置变更时被保留
    // → 旧 ViewModel 指着旧管理器、界面用着新管理器，**两套引擎同时活着**，
    // 且旧实例的 OkHttp 线程池/连接池与事件协程永不释放（原先全项目无 shutdown 调用）。
    // 放进 ViewModel：配置变更时保留（不重建、不误关），Activity 真正结束时 onCleared 释放。
    //
    // 设置项生效时机（两条不同路径，别混淆）：
    //  - 下载业务调参（线程数/并发/限速/重试/预热/慢启动）→ 每次 `start()` 走
    //    `refreshConfigIfChanged()` 热更新，**下一个任务**即生效；
    //  - 传输层设置（忽略SSL / DoH / 代理 / 超时）→ 引擎侧 TransportClientHolder
    //    按传输层签名惰性重建 OkHttpClient，同样**下一个任务**生效（原先必须重启进程）。
    val managerViewModel: DownloadManagerViewModel = viewModel(
        factory = DownloadManagerViewModel.Factory(settings, db.downloadTaskDao(), context.applicationContext)
    )
    val downloadManager = managerViewModel.manager
    // 订阅实时统计：设置页要显示"当前生效连接数"（P15），
    // 直接读 StateFlow.value 不会触发重组，数值变了界面不刷新。
    val liveStats by downloadManager.stats.collectAsState()
    // 实时日志页（日志系统升级）
    var showLogViewer by remember { mutableStateOf(false) }
    // Android 9- 写公共 Download 需要 WRITE_EXTERNAL_STORAGE 运行时授权：
    // 下载完成保存前由 DownloadManager.storagePermissionProvider 触发动态申请，授权后自动继续保存
    var pendingStoragePermission by remember { mutableStateOf<CompletableDeferred<Boolean>?>(null) }
    val storagePermissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        pendingStoragePermission?.complete(granted)
        pendingStoragePermission = null
    }
    downloadManager.storagePermissionProvider = {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            true // Android 10+ MediaStore 无需存储权限
        } else if (ContextCompat.checkSelfPermission(context, Manifest.permission.WRITE_EXTERNAL_STORAGE) == PackageManager.PERMISSION_GRANTED) {
            true
        } else {
            val deferred = CompletableDeferred<Boolean>()
            pendingStoragePermission = deferred
            withContext(Dispatchers.Main) {
                storagePermissionLauncher.launch(Manifest.permission.WRITE_EXTERNAL_STORAGE)
            }
            deferred.await()
        }
    }
    // 进程启动时把上次被杀遗留的“下载中/等待中”任务标为已暂停，
    // 避免状态永远卡在“下载中”；分片目录由 stableKey 保留，用户点击恢复即从断点继续。
    LaunchedEffect(Unit) { downloadManager.recoverInterruptedTasks() }
    val viewModel: QuarkAccountViewModel = viewModel(
        factory = QuarkAccountViewModel.Factory(repository)
    )
    val ucViewModel: UCAccountViewModel = viewModel(
        factory = UCAccountViewModel.Factory(ucRepository)
    )
    val xunleiViewModel: XunleiAccountViewModel = viewModel(
        factory = XunleiAccountViewModel.Factory(xunleiRepository)
    )
    val baiduViewModel: BaiduAccountViewModel = viewModel(
        factory = BaiduAccountViewModel.Factory(baiduRepository)
    )
    val c139ViewModel: C139AccountViewModel = viewModel(
        factory = C139AccountViewModel.Factory(c139Repository)
    )
    val pan123ViewModel: Pan123AccountViewModel = viewModel(
        factory = Pan123AccountViewModel.Factory(pan123Repository)
    )
    val pan115ViewModel: Pan115AccountViewModel = viewModel(
        factory = Pan115AccountViewModel.Factory(pan115Repository)
    )
    val guangyaViewModel: GuangYaAccountViewModel = viewModel(
        factory = GuangYaAccountViewModel.Factory(guangyaRepository)
    )
    val ilanzouViewModel: ILanzouAccountViewModel = viewModel(
        factory = ILanzouAccountViewModel.Factory(ilanzouRepository)
    )
    val lanzouViewModel: LanzouAccountViewModel = viewModel(
        factory = LanzouAccountViewModel.Factory(lanzouRepository)
    )
    // 夸克云盘浏览：作为网盘 Tab 内容展示（非全屏），cookie 从数据库读取（避免 StateFlow 初始值为空的竞态）；
    // 下载前经 getFreshCookie 惰性刷新 __puus（修复 AlistGo/alist#830 下载 412）
    val quarkCloudViewModel: QuarkCloudViewModel = viewModel(
        factory = QuarkCloudViewModel.Factory(
            api,
            { repository.getFreshCookie() },
            downloadManager,
            loginState = repository.observeAccount().map { it != null }
        )
    )
    // UC 网盘云盘浏览：点击已登录的 UC 卡片打开（cookie 从数据库读取）；
    // 取链前经 getFreshCookie 惰性刷新 __puus（与夸克同源，修复取链/直链过期失败）
    val ucCloudViewModel: UCCoudViewModel = viewModel(
        factory = UCCoudViewModel.Factory(
            ucApi,
            { ucRepository.getFreshCookie() },
            downloadManager,
            loginState = ucRepository.observeAccount().map { it != null }
        )
    )
    xunleiApi.refreshTokenProvider = { deviceId, token -> xunleiRepository.refreshSession(token, deviceId) }
    xunleiApi.webCaptchaRefresher = { deviceId, action ->
        val account = xunleiRepository.getAccount()
        if (account != null && (account.authType == com.yunget.app.data.network.XunleiWebCredential.AUTH_TYPE || account.authType.isBlank())) {
            xunleiApi.cacheUserId(account.accessToken)
            val effectiveDeviceId = deviceId.ifBlank {
                account.deviceId.ifBlank { XunleiApi.newDeviceId() }
            }
            when (val init = xunleiApi.initWebCaptcha(effectiveDeviceId, action)) {
                is com.yunget.app.data.network.WebCaptchaInit.Ok -> init.captcha
                else -> null
            }
        } else {
            null
        }
    }
    // 迅雷云盘浏览：点击已登录的迅雷卡片打开（access_token/设备指纹/captcha 从数据库读取）
    val xunleiCloudViewModel: XunleiCloudViewModel = viewModel(
        factory = XunleiCloudViewModel.Factory(
            xunleiApi,
            { xunleiRepository.getAccount()?.accessToken },
            { xunleiRepository.getAccount()?.deviceId },
            { xunleiRepository.getAccount()?.captchaToken },
            downloadManager,
            loginState = xunleiRepository.observeAccount().map { it != null }
        )
    )
    // 百度网盘云盘浏览：点击已登录的百度卡片打开（cookie 从数据库读取）
    val baiduCloudViewModel: BaiduCloudViewModel = viewModel(
        factory = BaiduCloudViewModel.Factory(
            baiduApi,
            baiduRepository::getAccount,
            downloadManager,
        )
    )
    // 139 网盘云盘浏览：点击已登录的 139 卡片打开（cookie 从数据库读取）
    val c139CloudViewModel: C139CloudViewModel = viewModel(
        factory = C139CloudViewModel.Factory(
            c139Api,
            { c139Repository.getAccount()?.cookie },
            downloadManager,
            loginState = c139Repository.observeAccount().map { it != null }
        )
    )
    // 123 云盘浏览：点击已登录的 123 卡片打开（token 从数据库读取）
    val pan123CloudViewModel: Pan123CloudViewModel = viewModel(
        factory = Pan123CloudViewModel.Factory(
            pan123Api,
            { pan123Repository.getAccount()?.accessToken },
            downloadManager,
            loginState = pan123Repository.observeAccount().map { it != null }
        )
    )
    // 115 网盘浏览：点击已登录的 115 卡片打开（Cookie 从数据库读取）
    val pan115CloudViewModel: Pan115CloudViewModel = viewModel(
        factory = Pan115CloudViewModel.Factory(
            pan115Api,
            { pan115Repository.getAccount()?.cookie },
            downloadManager,
            loginState = pan115Repository.observeAccount().map { it != null }
        )
    )
    // 光鸭云盘浏览：点击已登录的光鸭卡片打开（access token / 设备标识从数据库读取）
    val guangyaCloudViewModel: GuangYaCloudViewModel = viewModel(
        factory = GuangYaCloudViewModel.Factory(
            guangyaApi,
            guangyaRepository,
            downloadManager,
            loginState = guangyaRepository.observeAccount().map { it != null }
        )
    )
    // 蓝奏云优享版浏览：点击已登录的蓝奏优享卡片打开（appToken + uuid 从数据库读取）
    val ilanzouCloudViewModel: ILanzouCloudViewModel = viewModel(
        factory = ILanzouCloudViewModel.Factory(
            ilanzouApi,
            ilanzouRepository,
            downloadManager,
            loginState = ilanzouRepository.observeAccount().map { it != null }
        )
    )
    // 蓝奏云浏览：点击已登录的蓝奏云卡片打开（Cookie 从数据库读取）
    val lanzouCloudViewModel: LanzouCloudViewModel = viewModel(
        factory = LanzouCloudViewModel.Factory(
            lanzouApi,
            lanzouRepository,
            downloadManager,
            loginState = lanzouRepository.observeAccount().map { it != null }
        )
    )
    // 网盘空间详情：网盘页顶部「空间总览」展示 6 平台容量使用
    val driveQuotaViewModel: DriveQuotaViewModel = viewModel(
        factory = DriveQuotaViewModel.Factory(
            api, { repository.getAccount()?.cookie },
            ucApi, { ucRepository.getAccount()?.cookie },
            xunleiApi,
            { xunleiRepository.getAccount()?.accessToken },
            { xunleiRepository.getAccount()?.deviceId },
            { xunleiRepository.getAccount()?.captchaToken },
            baiduApi, { baiduRepository.getAccount()?.cookie },
            c139Api, { c139Repository.getAccount()?.cookie },
            pan123Api, { pan123Repository.getAccount()?.accessToken }
        )
    )
    val xunleiResolveRepository = remember {
        XunleiResolveRepository(
            api = xunleiApi,
            accountProvider = { xunleiRepository.getAccount()?.accessToken },
            deviceIdProvider = { xunleiRepository.getAccount()?.deviceId },
            captchaProvider = { xunleiRepository.getAccount()?.captchaToken },
            refreshProvider = { token -> xunleiRepository.refreshSession(token) },
        )
    }
    val baiduResolveRepository = remember {
        BaiduResolveRepository(baiduApi)
    }
    val c139ResolveRepository = remember {
        C139ResolveRepository(c139Api)
    }
    val pan123ResolveRepository = remember {
        Pan123ResolveRepository(
            api = pan123Api,
            tokenProvider = { pan123Repository.getAccount()?.accessToken }
        )
    }
    val pan115ResolveRepository = remember {
        Pan115ResolveRepository(pan115Api)
    }
    val guangyaResolveRepository = remember {
        GuangYaResolveRepository(
            api = guangyaApi,
            // 转存取链需要有效 access：用 ensureAccessToken（临近过期会先刷新）
            tokenProvider = { guangyaRepository.ensureAccessToken() }
        )
    }
    val ilanzouResolveRepository = remember {
        ILanzouResolveRepository(ilanzouApi) {
            ilanzouRepository.getAccount()?.let {
                com.yunget.app.data.repository.ILanzouCredentials(
                    appToken = it.appToken,
                    uuid = it.uuid,
                    userId = it.userId
                )
            }
        }
    }
    val lanzouResolveRepository = remember {
        LanzouResolveRepository(lanzouApi)
    }
    /** 网盘链接收藏：只依赖 bookmarkDao（无凭证内容，无需加密装饰器）。 */
    val bookmarkViewModel: BookmarkViewModel = viewModel(
        factory = BookmarkViewModel.Factory(db.bookmarkDao())
    )
    val resolveViewModel: ResolveViewModel = viewModel(
        factory = ResolveViewModel.Factory(
            context,
            repository,
            QuarkResolveRepository(api),
            ucRepository,
            UCResolveRepository(ucApi),
            xunleiRepository,
            xunleiResolveRepository,
            baiduRepository,
            baiduResolveRepository,
            c139Repository,
            c139ResolveRepository,
            pan123Repository,
            pan123ResolveRepository,
            pan115Repository,
            pan115ResolveRepository,
            guangyaRepository,
            guangyaResolveRepository,
            ilanzouRepository,
            ilanzouResolveRepository,
            lanzouRepository,
            lanzouResolveRepository,
            downloadManager,
            bookmarkDao = db.bookmarkDao(),
        )
    )
    val downloadViewModel: DownloadViewModel = viewModel(
        factory = DownloadViewModel.Factory(downloadManager)
    )

    /**
     * 消费深链接 / 系统分享 / 选中文本解析。
     *
     * 三条去向：
     *  - 磁力链接 → 下载页（只有下载引擎能处理，解析链路会判为"无法识别"）；
     *  - 其它文本 → 解析页，交给 startResolve 自己判断是网盘、视频平台还是直链。
     *
     * key 用 [incomingLink] 本身：同一个链接再次分享时值不变，但那时用户
     * 已经消费过（回调置 null），所以这里不会漏掉"又分享了一次同样的链接"。
     */
    LaunchedEffect(incomingLink, policyVerdict.status) {
        if (policyVerdict.status.isHardBlocked) return@LaunchedEffect
        val text = incomingLink?.trim()
        if (text.isNullOrBlank()) return@LaunchedEffect
        if (com.yunget.app.data.download.MagnetLink.isMagnet(text)) {
            // 磁力由支持 BT 的引擎处理；内置兼容和旧 TurboDL 不认识 BT。
            openActiveDownloads()
            val settings = com.yunget.app.data.prefs.SettingsRepository(context)
            val nativeProvider = com.yunget.app.data.download.DownloadEngineRegistry
                .find(settings.downloadEngineId)
                ?.takeIf { it.id == com.yunget.app.data.download.NativePreviewRouting.ENGINE_ID }
                ?.takeIf { it.isAvailable() }
                ?.capabilities?.bitTorrent == true
            val gopeedProvider = settings.downloadEngine ==
                com.yunget.app.data.prefs.SettingsRepository.ENGINE_GOPEED &&
                com.yunget.app.data.gopeed.GopeedEngine.isInstalled(context)
            if (nativeProvider || gopeedProvider) {
                downloadViewModel.enqueue(text, "")
            } else {
                com.yunget.app.ui.SnackbarController.show(
                    "当前引擎不支持 BT，请先在「下载引擎」里切换到支持 BT 的引擎",
                )
            }
        } else {
            currentTab = MainTab.Resolve
            resolveViewModel.startResolve(text, null)
        }
        onIncomingLinkConsumed()
    }
    val quarkAccount by viewModel.quarkAccount.collectAsState()
    val quarkAccounts by viewModel.allAccounts.collectAsState()
    val ucAccounts by ucViewModel.allAccounts.collectAsState()
    val xunleiAccounts by xunleiViewModel.allAccounts.collectAsState()
    val baiduAccounts by baiduViewModel.allAccounts.collectAsState()
    val c139Accounts by c139ViewModel.allAccounts.collectAsState()
    val pan123Accounts by pan123ViewModel.allAccounts.collectAsState()
    val pan115Accounts by pan115ViewModel.allAccounts.collectAsState()
    val guangyaAccounts by guangyaViewModel.allAccounts.collectAsState()
    val ilanzouAccounts by ilanzouViewModel.allAccounts.collectAsState()
    val lanzouAccounts by lanzouViewModel.allAccounts.collectAsState()
    var showAccountManager by rememberSaveable { mutableStateOf(false) }
    var externalLoginPlatform by rememberSaveable { mutableStateOf<String?>(null) }
    var externalLoginAddNew by rememberSaveable { mutableStateOf(false) }
    var externalBrowsePlatform by rememberSaveable { mutableStateOf<String?>(null) }
    var externalBrowseUrl by rememberSaveable { mutableStateOf<String?>(null) }
    var videoLoginPlatformKey by rememberSaveable { mutableStateOf<String?>(null) }
    var videoLoginAddNew by rememberSaveable { mutableStateOf(false) }
    var showGitHubTokenDialog by rememberSaveable { mutableStateOf(false) }
    var githubTokenRev by remember { mutableStateOf(0) }
    var externalAccountRefresh by remember { mutableStateOf(0) }
    val externalAccountStore = remember(context) {
        com.yunget.app.data.account.ExternalAccountStore(context)
    }
    val externalPlatformIds = remember {
        listOf("feijipan", "ctfile", "aliyun", "tianyi", "weiyun", "wopan", "pikpak")
    }
    val externalAccountsByPlatform = remember(externalAccountRefresh, externalAccountStore) {
        externalPlatformIds.associateWith { externalAccountStore.loadAll(it) }
    }
    val videoAccountsByPlatform = remember(externalAccountRefresh, context) {
        com.yunget.app.data.account.VideoAccountStore.ALL_PLATFORMS.associateWith {
            com.yunget.app.data.account.VideoAccountStore.loadAll(context, it)
        }
    }
    val hasGitHubToken = remember(githubTokenRev, externalAccountRefresh, context) {
        com.yunget.app.data.network.GitHubTokenStore.hasToken(context)
    }
    val ucAccount by ucViewModel.ucAccount.collectAsState()
    val xunleiAccount by xunleiViewModel.xunleiAccount.collectAsState()
    val baiduAccount by baiduViewModel.baiduAccount.collectAsState()
    val c139Account by c139ViewModel.c139Account.collectAsState()
    val pan123Account by pan123ViewModel.pan123Account.collectAsState()
    val pan115Account by pan115ViewModel.pan115Account.collectAsState()
    val guangyaAccount by guangyaViewModel.guangyaAccount.collectAsState()
    val ilanzouAccount by ilanzouViewModel.ilanzouAccount.collectAsState()
    val lanzouAccount by lanzouViewModel.lanzouAccount.collectAsState()

    // 首次下载引导：锁屏保持下载默认开启，但新用户未加入「忽略电池优化」白名单 →引导一次
    var showAnnouncement by rememberSaveable { mutableStateOf(false) }
    var showCommunity by rememberSaveable { mutableStateOf(false) }
    var showDownloadEngineOverlay by rememberSaveable { mutableStateOf(false) }
    var showEngineAdvancedOverlay by rememberSaveable { mutableStateOf(false) }
    var showPluginsOverlay by rememberSaveable { mutableStateOf(false) }
    var showMarketOverlay by rememberSaveable { mutableStateOf(false) }
    var showCollectionsOverlay by rememberSaveable { mutableStateOf(false) }
    var showDevicePairingOverlay by rememberSaveable { mutableStateOf(false) }
    var settingsHighlightKey by remember { mutableStateOf<String?>(null) }
    val tourController = remember(context) { TourController(context) }
    val handleTourNavigate: (String) -> Unit = { route ->
        when (route) {
            "resolve" -> {
                showCollectionsOverlay = false
                showDevicePairingOverlay = false
                showPluginsOverlay = false
                showMarketOverlay = false
                showTheme = false
                currentTab = MainTab.Resolve
            }
            "plugins" -> {
                showCollectionsOverlay = false
                showDevicePairingOverlay = false
                showMarketOverlay = false
                showTheme = false
                showPluginsOverlay = true
            }
            "plugin_market" -> {
                showCollectionsOverlay = false
                showDevicePairingOverlay = false
                showPluginsOverlay = false
                showTheme = false
                if (policyVerdict.status == VersionPolicyStatus.RESTRICT) {
                    showRestrictNoticeDialog = true
                } else {
                    showMarketOverlay = true
                }
            }
            "collections" -> {
                showDevicePairingOverlay = false
                showPluginsOverlay = false
                showMarketOverlay = false
                showTheme = false
                showCollectionsOverlay = true
            }
            "settings_relay" -> {
                showCollectionsOverlay = false
                showPluginsOverlay = false
                showMarketOverlay = false
                showTheme = false
                showDevicePairingOverlay = true
            }
            "settings_appearance" -> {
                showCollectionsOverlay = false
                showDevicePairingOverlay = false
                showPluginsOverlay = false
                showMarketOverlay = false
                currentTab = MainTab.Settings
                settingsHighlightKey = "yunui_studio"
            }
            "settings_network" -> {
                showCollectionsOverlay = false
                showDevicePairingOverlay = false
                showPluginsOverlay = false
                showMarketOverlay = false
                currentTab = MainTab.Settings
                settingsHighlightKey = "github_token"
            }
            "settings_download", "settings_about" -> {
                showCollectionsOverlay = false
                showDevicePairingOverlay = false
                showPluginsOverlay = false
                showMarketOverlay = false
                currentTab = MainTab.Settings
            }
        }
    }
    var engineOverlayRev by remember { mutableStateOf(0) }
    var communityFromAnnouncement by rememberSaveable { mutableStateOf(false) }
    var communityUrl by rememberSaveable { mutableStateOf(CommunityApi.BASE_URL) }
    var communityUnreadRefresh by remember { mutableStateOf(0) }
    val communityUnread = com.yunget.app.ui.screens.rememberCommunityUnread(
        active = !showCommunity,
        refreshKey = communityUnreadRefresh,
    )
    var showBatteryGuide by remember { mutableStateOf(false) }
    var batteryGuideShown by remember { mutableStateOf(false) }
    var showAnalyticsDisclosure by rememberSaveable {
        mutableStateOf(com.yunget.app.data.analytics.AnonymousAnalytics.needsDisclosure(context))
    }
    var showProviderConcurrencyNotice by rememberSaveable {
        mutableStateOf(settings.providerConcurrencyNoticeAckVersion < com.yunget.app.data.download.ProviderDownloadPolicy.CONCURRENCY_NOTICE_VERSION)
    }
    var showProviderConcurrencyDialog by rememberSaveable { mutableStateOf(false) }
    var providerSafeCapEnabled by remember { mutableStateOf(settings.providerSafeCapEnabled) }
    var providerThreadOverrides by remember { mutableStateOf(settings.providerThreadOverrides) }

    // 解析页发起下载后，自动切换到「下载」Tab 的正在下载列表
    LaunchedEffect(resolveViewModel.downloadStarted) {
        if (resolveViewModel.downloadStarted) {
            openActiveDownloads()
            resolveViewModel.consumeDownloadStarted()
        }
    }

    // 首次下载任务启动：锁屏保持下载默认开启但未豁免电池优化 →引导一次。
    // 监听任务状态而非 downloadStarted，覆盖解析页/网盘页/手动添加等所有下载入口。
    LaunchedEffect(Unit) {
        downloadViewModel.tasks.collect { tasks ->
            if (!batteryGuideShown && tasks.any {
                    it.status == DownloadTaskEntity.STATUS_DOWNLOADING ||
                        it.status == DownloadTaskEntity.STATUS_PENDING
                }
            ) {
                batteryGuideShown = true
                val pm = context.getSystemService(Context.POWER_SERVICE) as? PowerManager
                if (settings.keepDownloadWhenLocked &&
                    !settings.batteryGuideDismissedForever &&
                    pm?.isIgnoringBatteryOptimizations(context.packageName) != true
                ) {
                    showBatteryGuide = true
                }
            }
        }
    }

    // 首次启动引导页：全屏覆盖（优先级最高）
    if (showOnboarding) {
        OnboardingScreen(
            onFinish = {
                context.getSharedPreferences("yunget_prefs", android.content.Context.MODE_PRIVATE)
                    .edit()
                    .putBoolean("onboarding_shown", true)
                    .apply()
                showOnboarding = false
            }
        )
        return
    }

    val previewRequest by com.yunget.app.ui.preview.PreviewLauncher.request.collectAsState()
    previewRequest?.let { request ->
        com.yunget.app.ui.preview.MediaPreviewScreen(
            request = request,
            onClose = { com.yunget.app.ui.preview.PreviewLauncher.dismiss() }
        )
        return
    }

    // 11 个网盘登录/验证全屏页已统一迁入下方主 Box 的 YunSubpageOverlay，获得一致弹簧过渡与预测性返回。

    // 折叠标题状态提升到本层：跨页面共享，页面切换时折叠/展开状态保持不变
    // 用 exitUntilCollapsed（默认实现，含松手吸附）：滚动时标题先收起再滚内容；
    // 向上滚动回顶部过程中标题保持收起，只有列表到达最顶部后继续下拉（overscroll）才重新展开
    val topAppBarState = rememberTopAppBarState()
    // Festive app bars have a fixed height and do not update the Material3
    // heightOffsetLimit. A collapsing connection would consume list drags
    // against an unmeasured app bar, especially when scrolling back.
    val festiveFixedBar = com.yunget.app.ui.theme.LocalSeasonalSkin.current !=
        com.yunget.app.ui.theme.SeasonalSkin.NONE && LocalAppUiStyle.current != AppUiStyle.CLASSIC
    val scrollBehavior = if (festiveFixedBar) {
        TopAppBarDefaults.pinnedScrollBehavior(topAppBarState)
    } else {
        TopAppBarDefaults.exitUntilCollapsedScrollBehavior(topAppBarState)
    }

    // 全局 Snackbar 宿主（Material3，替换原 Toast 提示）
    val snackbarHostState = rememberGlobalSnackbarHostState()

    fun openExternalDownloadPage(url: String) {
        val safeUrl = url.ifBlank { VersionPolicyClient.DEFAULT_DOWNLOAD_URL }
        runCatching {
            context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(safeUrl)))
        }.onFailure {
            SnackbarController.show("无法打开浏览器，请访问：$safeUrl")
        }
    }

    fun triggerSecurityUpgrade() {
        if (checkingSecurityUpgrade) return
        scope.launch {
            checkingSecurityUpgrade = true
            val release = runCatching {
                UpdateChecker.fetchLatestRelease(
                    includePrerelease = settings.acceptPrereleaseUpdate,
                    context = context,
                )
            }.getOrNull()
            checkingSecurityUpgrade = false
            val current = UpdateChecker.currentVersion(context)
            if (release != null && UpdateChecker.compareVersions(release.tagName, current) > 0) {
                pendingRelease = release
                showUpdateDialog = true
            } else {
                openExternalDownloadPage(policyVerdict.effectiveDownloadUrl())
            }
        }
    }

    // 停服/阻断级安全更新：全屏不可绕过阻断主入口，但保留升级、备份导出（WebDAV / 本地加密）与重新检查状态
    if (policyVerdict.status.isHardBlocked) {
        VersionPolicyBlockingScreen(
            verdict = policyVerdict,
            checkingUpgrade = checkingSecurityUpgrade,
            rechecking = policyChecking,
            snackbarHostState = snackbarHostState,
            onUpgrade = ::triggerSecurityUpgrade,
            onOpenDownloadPage = { openExternalDownloadPage(policyVerdict.effectiveDownloadUrl()) },
            onBackupExport = { showPolicyBackupMenu = true },
            onRecheck = { refreshVersionPolicy(force = true, showResultToast = true) },
        )
    } else {
    // 主框架与全屏覆盖层（关于页）放在同一 Box：覆盖层带过渡动画
    Box(modifier = Modifier.fillMaxSize()) {
    // 顶部可折叠大标题（竖屏 / 横屏共用）
    val topBarContent: @Composable () -> Unit = {
        MainAppBar(
            currentTab, scrollBehavior,
            onBookmarks = { showBookmarks = true },
            onCollections = { showCollectionsOverlay = true },
            onProviderConcurrency = {
                providerSafeCapEnabled = settings.providerSafeCapEnabled
                providerThreadOverrides = settings.providerThreadOverrides
                showProviderConcurrencyDialog = true
            },
            onNotifications = {
                if (policyVerdict.status == VersionPolicyStatus.RESTRICT) {
                    showRestrictNoticeDialog = true
                } else {
                    communityUrl = CommunityApi.notificationsUrl
                    communityFromAnnouncement = false
                    showCommunity = true
                }
            },
            unreadNotifications = communityUnread,
        )
    }
    // Tab 内容区（竖屏 / 横屏共用）：每个页面独立保存状态，切换 Tab 再切回来不丢失；
    // 使用 M3 Expressive 弹簧驱动翻页，并在快速连续点击被打断时保证精确落位，杜绝卡在两页中间。
    val tabPager = rememberPagerState(initialPage = currentTab.ordinal) { MainTab.entries.size }
    var programmaticTargetTab by remember { mutableStateOf<Int?>(null) }
    val tabSpatialSpec = spatialFast<Float>()
    LaunchedEffect(currentTab) {
        val target = currentTab.ordinal
        val misaligned = tabPager.currentPage != target ||
            tabPager.settledPage != target ||
            kotlin.math.abs(tabPager.currentPageOffsetFraction) > 0.001f
        if (misaligned) {
            programmaticTargetTab = target
            try {
                tabPager.animateScrollToPage(
                    page = target,
                    animationSpec = tabSpatialSpec,
                )
            } finally {
                if (currentTab.ordinal == target &&
                    (tabPager.currentPage != target || kotlin.math.abs(tabPager.currentPageOffsetFraction) > 0.001f)
                ) {
                    tabPager.scrollToPage(target)
                }
                if (programmaticTargetTab == target) {
                    programmaticTargetTab = null
                }
            }
        }
    }
    LaunchedEffect(tabPager) {
        // 显式停稳看门狗：
        // 1. 仅在手势或动画完全停止（!scrolling）时处理状态同步；
        // 2. 若因与子页 HorizontalPager 嵌套滑动或连续反向拖动导致松手后停在两页中间
        //    （abs(offset) > 0.001f），立即强制吸附回整数页，彻底杜绝半页卡死；
        // 3. 仅当偏移归零且非程序化切换时，才将 settledPage 回写给 currentTab。
        snapshotFlow { Triple(tabPager.settledPage, tabPager.isScrollInProgress, tabPager.currentPageOffsetFraction) }
            .collect { (settled, scrolling, offset) ->
                if (!scrolling) {
                    if (kotlin.math.abs(offset) > 0.001f) {
                        val snapTarget = (programmaticTargetTab ?: tabPager.currentPage)
                            .coerceIn(0, MainTab.entries.lastIndex)
                        tabPager.scrollToPage(snapTarget)
                        val pageTab = MainTab.entries[snapTarget]
                        if (programmaticTargetTab == null && currentTab != pageTab) {
                            currentTab = pageTab
                        }
                    } else if (programmaticTargetTab == null) {
                        val pageTab = MainTab.entries[settled]
                        if (currentTab != pageTab) currentTab = pageTab
                    }
                }
            }
    }
    val tabContent: @Composable () -> Unit = {
        HorizontalPager(
            state = tabPager,
            modifier = Modifier.fillMaxSize(),
            key = { page -> MainTab.entries[page] },
        ) { page ->
            val tab = MainTab.entries[page]
            saveableStateHolder.SaveableStateProvider(tab) {
                when (tab) {
                    MainTab.Resolve -> ResolveScreen(
                        scrollBehavior,
                        resolveViewModel,
                        quarkCloudViewModel,
                        xunleiCloudViewModel,
                        baiduCloudViewModel,
                        c139CloudViewModel,
                        ucCloudViewModel,
                        pan123CloudViewModel,
                        pan115CloudViewModel,
                        guangyaCloudViewModel,
                        ilanzouCloudViewModel,
                        lanzouCloudViewModel,
                        bookmarkViewModel = bookmarkViewModel,
                        onOpenBookmarks = { showBookmarks = true },
                        onOpenExternalWeb = { platform, url ->
                            externalBrowseUrl = url
                            externalBrowsePlatform = platform
                        },
                        onCustomUiAction = { actionId ->
                            when (actionId) {
                                "open_downloads" -> currentTab = MainTab.Download
                                "open_accounts" -> showAccountManager = true
                                "open_theme" -> showTheme = true
                                "open_settings" -> currentTab = MainTab.Settings
                                "open_bookmarks" -> showBookmarks = true
                                "open_drive" -> currentTab = MainTab.Drive
                                "open_collections" -> showCollectionsOverlay = true
                                "open_plugins" -> showPluginsOverlay = true
                                "open_market" -> showMarketOverlay = true
                                "open_pairing" -> showDevicePairingOverlay = true
                                else -> SnackbarController.show("暂不支持该操作：$actionId")
                            }
                        },
                        tourController = tourController,
                    )
                    MainTab.Drive -> if (com.yunget.app.BuildConfig.YUNGET_PURE_HOST) {
                        val pureProviders = com.yunget.app.data.plugin.sharedPluginRuntime(context).providerAdapters()
                        Column(
                            modifier = Modifier
                                .fillMaxSize()
                                .verticalScroll(rememberScrollState())
                                .padding(20.dp),
                            verticalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Text(
                                text = "纯净宿主模式 · 网盘插件",
                                style = MaterialTheme.typography.titleLarge,
                                fontWeight = FontWeight.Bold,
                            )
                            Text(
                                text = if (pureProviders.isEmpty()) {
                                    "当前构建不含内置硬编码网盘。前往「插件市场」一键安装官方全量整合包或所需网盘插件即可使用。"
                                } else {
                                    "已加载 ${pureProviders.size} 个网盘插件，可在「插件与模组」中配置账号、权限与选项面板。"
                                },
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            pureProviders.forEach { adapter ->
                                Surface(
                                    shape = RoundedCornerShape(12.dp),
                                    color = MaterialTheme.colorScheme.surfaceContainerLow,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Row(
                                        modifier = Modifier.padding(14.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                                    ) {
                                        Column(modifier = Modifier.weight(1f)) {
                                            Text(
                                                text = adapter.instance.descriptor.name.ifBlank { adapter.instance.descriptor.id },
                                                style = MaterialTheme.typography.titleSmall,
                                                fontWeight = FontWeight.SemiBold,
                                            )
                                            Text(
                                                text = adapter.instance.descriptor.id,
                                                style = MaterialTheme.typography.bodySmall,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            )
                                        }
                                        FilledTonalButton(onClick = { showPluginsOverlay = true }) {
                                            Text("管理")
                                        }
                                    }
                                }
                            }
                            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                Button(onClick = { showMarketOverlay = true }) {
                                    Text("安装网盘整合包 / 插件")
                                }
                                OutlinedButton(onClick = { showPluginsOverlay = true }) {
                                    Text("已安装插件")
                                }
                            }
                        }
                    } else DriveScreen(
                        scrollBehavior = scrollBehavior,
                        quarkAccount = quarkAccount,
                        ucAccount = ucAccount,
                        xunleiAccount = xunleiAccount,
                        baiduAccount = baiduAccount,
                        c139Account = c139Account,
                        pan123Account = pan123Account,
                        pan115Account = pan115Account,
                        guangyaAccount = guangyaAccount,
                        ilanzouAccount = ilanzouAccount,
                        lanzouAccount = lanzouAccount,
                        quarkCloudViewModel = quarkCloudViewModel,
                        ucCloudViewModel = ucCloudViewModel,
                        xunleiCloudViewModel = xunleiCloudViewModel,
                        baiduCloudViewModel = baiduCloudViewModel,
                        c139CloudViewModel = c139CloudViewModel,
                        pan123CloudViewModel = pan123CloudViewModel,
                        pan115CloudViewModel = pan115CloudViewModel,
                        guangyaCloudViewModel = guangyaCloudViewModel,
                        ilanzouCloudViewModel = ilanzouCloudViewModel,
                        lanzouCloudViewModel = lanzouCloudViewModel,
                        driveQuotaViewModel = driveQuotaViewModel,
                        onQuarkLogin = {
                            loginAddNew = false
                            viewModel.changeLoginMode(false)
                            showQuarkLogin = true
                        },
                        onQuarkLogout = { viewModel.logout() },
                        onQuarkUpdateRemark = { r -> quarkAccount?.let { viewModel.updateRemark(it.id, r) } },
                        quarkAllAccounts = quarkAccounts.map {
                            com.yunget.app.ui.items.MultiAccountRow(
                                id = it.id,
                                remark = it.remark,
                                nickname = it.nickname,
                                isPrimary = it.isPrimary,
                            )
                        },
                        onQuarkSelectPrimary = { viewModel.setPrimary(it) },
                        onQuarkDeleteAccount = { viewModel.removeAccount(it) },
                        onManageAccounts = { showAccountManager = true },
                        onDownloadStarted = { openActiveDownloads() },
                        onUCLogin = { loginAddNew = false; showUCLogin = true },
                        onUCLogout = { ucViewModel.logout() },
                        onXunleiLogin = {
                            loginAddNew = false
                            xunleiViewModel.resetLoginFlow()
                            showXunleiLogin = true
                        },
                        onXunleiLogout = { xunleiViewModel.logout() },
                        onBaiduLogin = { loginAddNew = false; showBaiduLogin = true },
                        onBaiduLogout = { baiduViewModel.logout() },
                        onC139Login = { loginAddNew = false; showC139Login = true },
                        onC139Logout = { c139ViewModel.logout() },
                        onPan123Login = { loginAddNew = false; showPan123Login = true },
                        onPan123Logout = { pan123ViewModel.logout() },
                        onPan115Login = { loginAddNew = false; showPan115Login = true },
                        onPan115Logout = { pan115ViewModel.logout() },
                        onGuangYaLogin = { loginAddNew = false; showGuangYaLogin = true },
                        onGuangYaLogout = { guangyaViewModel.logout() },
                        onILanzouLogin = { loginAddNew = false; showILanzouLogin = true },
                        onILanzouLogout = { ilanzouViewModel.logout() },
                        onLanzouLogin = { loginAddNew = false; showLanzouLogin = true },
                        onLanzouLogout = { lanzouViewModel.logout() },
                        externalAccountLabels = buildMap {
                            externalAccountsByPlatform.forEach { (id, accounts) ->
                                val primary = accounts.firstOrNull { it.isPrimary } ?: accounts.firstOrNull()
                                if (primary != null) {
                                    val label = if (accounts.size > 1) {
                                        "${primary.displayLabel} · 共 ${accounts.size} 个账号"
                                    } else {
                                        primary.displayLabel
                                    }
                                    put(id, label)
                                }
                            }
                        },
                        onOpenExternalDrive = { platform ->
                            externalBrowseUrl = null
                            externalBrowsePlatform = platform
                        },
                        onLoginExternalDrive = { platform ->
                            externalBrowseUrl = null
                            externalLoginAddNew = false
                            externalLoginPlatform = platform
                        },
                        platformAccounts = mapOf(
                            "quark" to quarkAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                            "uc" to ucAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                            "xunlei" to xunleiAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                            "baidu" to baiduAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                            "c139" to c139Accounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                            "pan123" to pan123Accounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                            "pan115" to pan115Accounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                            "guangya" to guangyaAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                            "ilanzou" to ilanzouAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                            "lanzou" to lanzouAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                        ),
                        onSelectPlatformPrimary = { platform, id ->
                            when (platform) {
                                "quark" -> viewModel.setPrimary(id)
                                "uc" -> ucViewModel.setPrimary(id)
                                "xunlei" -> xunleiViewModel.setPrimary(id)
                                "baidu" -> baiduViewModel.setPrimary(id)
                                "c139" -> c139ViewModel.setPrimary(id)
                                "pan123" -> pan123ViewModel.setPrimary(id)
                                "pan115" -> pan115ViewModel.setPrimary(id)
                                "guangya" -> guangyaViewModel.setPrimary(id)
                                "ilanzou" -> ilanzouViewModel.setPrimary(id)
                                "lanzou" -> lanzouViewModel.setPrimary(id)
                            }
                        },
                        onAddPlatformAccount = { platform ->
                            loginAddNew = true
                            when (platform) {
                                "quark" -> {
                                    viewModel.changeLoginMode(true)
                                    showQuarkLogin = true
                                }
                                "uc" -> showUCLogin = true
                                "xunlei" -> {
                                    xunleiViewModel.resetLoginFlow()
                                    showXunleiLogin = true
                                }
                                "baidu" -> showBaiduLogin = true
                                "c139" -> showC139Login = true
                                "pan123" -> showPan123Login = true
                                "pan115" -> showPan115Login = true
                                "guangya" -> showGuangYaLogin = true
                                "ilanzou" -> showILanzouLogin = true
                                "lanzou" -> showLanzouLogin = true
                            }
                        },
                    )
                    MainTab.Download -> DownloadScreen(
                        scrollBehavior,
                        downloadViewModel,
                        activeTabRequest = activeDownloadTabRequest,
                    )
                    MainTab.Settings -> SettingsScreen(
                        scrollBehavior = scrollBehavior,
                        downloadThreads = settings.downloadThreads,
                        onThreadsChange = { settings.downloadThreads = it },
                        onThemeClick = { showTheme = true },
                        onAboutClick = { showAbout = true },
                        onFaqClick = { showFaq = true },
                        onSupportClick = { showSupport = true },
                        onWhatsNewClick = { showWhatsNew = true },
                        onMigrationPrepClick = { showMigrationPrep = true },
                        onDownloadEngineClick = { showDownloadEngineOverlay = true },
                        onEngineAdvancedClick = { showEngineAdvancedOverlay = true },
                        onPluginsClick = { showPluginsOverlay = true },
                        onMarketClick = { showMarketOverlay = true },
                        onCollectionsClick = { showCollectionsOverlay = true },
                        onDevicePairingClick = { showDevicePairingOverlay = true },
                        tourController = tourController,
                        onTourNavigate = handleTourNavigate,
                        pendingHighlightKey = settingsHighlightKey,
                        onHighlightConsumed = { settingsHighlightKey = null },
                        engineChoiceRevision = engineOverlayRev,
                        onLogViewClick = { showLogViewer = true },
                        onAnnouncementClick = { showAnnouncement = true },
                        onAccountsRestored = {
                            externalAccountRefresh++
                            githubTokenRev++
                        },
                        onManageAccountsClick = { showAccountManager = true },
                        restrictOnlineFeatures = policyVerdict.status == VersionPolicyStatus.RESTRICT,
                        onRestrictedFeatureClick = { showRestrictNoticeDialog = true },
                        backupManager = backupManager,
                        onConnectionDiagnose = { urlOverride -> downloadManager.diagnoseConnections(urlOverride = urlOverride) },
                        onConcurrentDiagnose = { downloadManager.diagnoseConcurrentTasks() },
                        diagStatusProvider = { downloadManager.diagnoseStatus },
                        diagResultProvider = { downloadManager.diagnoseLastResult },
                        // 当前生效连接数（P15）：取活跃任务里最大的那个。
                        // 为什么是"最大"而不是"求和"：这个数字是用来回答"我这个旋钮
                        // 实际开到多少"的，单任务的连接数才是那个答案；
                        // 多个任务并存时取最大，能显示引擎给某个任务放到的最高档。
                        activeConnectionsProvider = {
                            liveStats.values.maxOfOrNull { it.chunkCount }
                        },
                        onDownloadUpdateApk = { url, name, fallbackUrl, altSources, expectedSha256 ->
                            scope.launch {
                                downloadManager.enqueue(
                                    url = url,
                                    fileName = name,
                                    fallbackUrl = fallbackUrl,
                                    altSources = altSources,
                                    submission = DownloadSubmissionContext(expectedSha256 = expectedSha256),
                                )
                                openActiveDownloads()
                            }
                        }
                    )
                }
            }
        }
    }

    val policyBannerContent: @Composable () -> Unit = {
        val showBanner = policyVerdict.status == VersionPolicyStatus.RESTRICT ||
            (policyVerdict.status == VersionPolicyStatus.WARN && !warnDismissedInSession)
        if (showBanner) {
            VersionPolicyTopBanner(
                verdict = policyVerdict,
                persistent = policyVerdict.status == VersionPolicyStatus.RESTRICT,
                checkingUpgrade = checkingSecurityUpgrade,
                onUpgrade = ::triggerSecurityUpgrade,
                onDismiss = { warnDismissedInSession = true },
            )
        }
        val hf = remoteConfig.activeHotfix
        val hotfixKey = hf?.let { "${it.id}:${it.targetVersion}" }.orEmpty()
        if (!remoteConfig.killSwitch && hf != null && dismissedHotfixId != hotfixKey) {
            Surface(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 6.dp),
                shape = RoundedCornerShape(12.dp),
                color = MaterialTheme.colorScheme.primaryContainer,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)),
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Text(
                        text = hf.title,
                        style = MaterialTheme.typography.bodySmall,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onPrimaryContainer,
                        modifier = Modifier.weight(1f),
                        maxLines = 2,
                    )
                    TextButton(onClick = {
                        val url = hf.fullUrl.ifBlank { hf.deltaUrl }
                        if (url.isNotBlank() && RemoteConfigClient.isPublicHttpsUrl(url)) {
                            triggerSecurityUpgrade()
                        }
                    }) {
                        Text("一键热修", fontWeight = FontWeight.SemiBold)
                    }
                    TextButton(onClick = { dismissedHotfixId = hotfixKey }) {
                        Text("稍后")
                    }
                }
            }
        }
        val bn = remoteConfig.banner
        val bannerKey = bn?.let {
            if (it.id.isNotBlank()) "id:${it.id}"
            else "content:${it.title}\u0000${it.message}\u0000${it.actionUrl}"
        }.orEmpty()
        if (!remoteConfig.killSwitch && bn != null && dismissedRemoteBannerId != bannerKey) {
            val isFestiveTone = bn.tone.equals("festive", ignoreCase = true)
            Surface(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 4.dp),
                shape = RoundedCornerShape(12.dp),
                color = if (isFestiveTone) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceContainer,
                border = BorderStroke(
                    1.dp,
                    if (isFestiveTone) MaterialTheme.colorScheme.secondary.copy(alpha = 0.45f)
                    else MaterialTheme.colorScheme.outlineVariant,
                ),
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text(
                        text = listOf(bn.title, bn.message).filter { it.isNotBlank() }.joinToString(" · "),
                        style = MaterialTheme.typography.bodySmall,
                        color = if (isFestiveTone) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier.weight(1f),
                        maxLines = 2,
                    )
                    if (bn.actionLabel.isNotBlank() && bn.actionUrl.isNotBlank() && RemoteConfigClient.isPublicHttpsUrl(bn.actionUrl)) {
                        TextButton(onClick = { openExternalDownloadPage(bn.actionUrl) }) {
                            Text(bn.actionLabel)
                        }
                    }
                    if (bn.dismissible) {
                        TextButton(onClick = { dismissedRemoteBannerId = bannerKey }) {
                            Text("关闭")
                        }
                    }
                }
            }
        }
    }

    if (useNavigationRail) {
        // 横屏：左侧侧边导航栏（NavigationRail）+ 右侧顶栏 & 内容
        Box(
            modifier = Modifier
                .fillMaxSize()
                // 竖屏由 Scaffold 提供主题背景；横屏手动布局需显式设置，否则露出窗口默认白色
                .background(MaterialTheme.colorScheme.background)
        ) {
            Row(modifier = Modifier.fillMaxSize()) {
                MainNavigationRail(
                    currentTab = currentTab,
                    onTabSelected = {
                        if (it != currentTab) haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                        currentTab = it
                    }
                )
                Column(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxSize()
                ) {
                    topBarContent()
                    policyBannerContent()
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth()
                    ) {
                        tabContent()
                    }
                }
            }
        }
    } else {
        // 竖屏：Scaffold + 底部导航栏
        Scaffold(
            modifier = Modifier.fillMaxSize(),
            topBar = { topBarContent() },
            bottomBar = {
                MainBottomBar(
                    currentTab = currentTab,
                    onTabSelected = {
                        if (it != currentTab) haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                        currentTab = it
                    }
                )
            }
        ) { innerPadding ->
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(innerPadding)
            ) {
                policyBannerContent()
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                ) {
                    tabContent()
                }
            }
        }
    }

    // 关于云取：统一 YunSubpageOverlay（弹簧过渡 + Android 14+ 预测性返回）
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showAbout,
        onBack = { showAbout = false },
    ) {
        AboutScreen(
            onBack = { showAbout = false },
            onFaqClick = {
                showAbout = false
                showFaq = true
            },
            onWhatsNewClick = {
                showWhatsNew = true
            },
            onSupportClick = {
                showAbout = false
                showSupport = true
            },
            onContributorsClick = {
                showContributors = true
            },
            onOpenLicenses = { tab, docId ->
                licensesInitialTabName = tab.name
                licensesInitialDocId = docId
                showLicenses = true
            },
            onPreviewOnboarding = {
                // 仅在内存切换预览态，不改写持久化 onboarding_shown 标记
                showAbout = false
                showOnboarding = true
            }
        )
    }

    // 动态贡献者页（从 AboutScreen 进入，独立弹簧覆盖 + Android 14+ 预测性返回）
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showContributors,
        onBack = { showContributors = false },
    ) {
        com.yunget.app.ui.screens.ContributorsScreen(
            onBack = { showContributors = false },
        )
    }

    // 开源许可与第三方组件浏览器（支持离线全文阅读、搜索与协议筛选）
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showLicenses,
        onBack = { showLicenses = false },
    ) {
        val tab = runCatching {
            com.yunget.app.ui.screens.LicensesTab.valueOf(licensesInitialTabName)
        }.getOrDefault(com.yunget.app.ui.screens.LicensesTab.THIRD_PARTY)
        com.yunget.app.ui.screens.LicensesScreen(
            onBack = { showLicenses = false },
            initialTab = tab,
            initialDocId = licensesInitialDocId,
        )
    }

    // 2.8.15 大版本升级迁移与更新中心（同层边到边全屏覆盖 + 统一弹簧与预测性返回）
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showMigrationPrep,
        onBack = { showMigrationPrep = false },
    ) {
        com.yunget.app.ui.components.MigrationPrepScreen(
            onBack = { showMigrationPrep = false },
            onRepairDownloadDir = {
                showMigrationPrep = false
                currentTab = MainTab.Settings
            },
        )
    }

    // 常见问题汇总（离线原生可搜索 + 统一弹簧与预测性返回）
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showFaq,
        onBack = { showFaq = false },
    ) {
        com.yunget.app.ui.screens.FaqScreen(
            onBack = { showFaq = false },
            quizPassed = settings.faqQuizPassed,
            onStartQuiz = {
                showFaq = false
                communityFromAnnouncement = false
                communityUseWeb = false
                communityOpenQuiz = true
                communityUrl = CommunityApi.BASE_URL
                showCommunity = true
            },
        )
    }

    // 实时日志：统一弹簧与预测性返回
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showLogViewer,
        onBack = { showLogViewer = false },
    ) {
        LogViewerScreen(onBack = { showLogViewer = false })
    }

    // 账号管理（全平台多账号）：统一弹簧与预测性返回
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showAccountManager,
        onBack = { showAccountManager = false },
    ) {
        // 平台 id 与显示名：顺序按"常用程度"排，与网盘页一致。
        // 每个平台的账号列表映射成统一的 MultiAccountRow —— 各平台实体字段不同，
        // 但这一页只关心"谁是谁、谁是主账号"，所以在这里收敛。
        com.yunget.app.ui.screens.AccountManagerScreen(
            platforms = if (com.yunget.app.BuildConfig.YUNGET_PURE_HOST) emptyList() else listOf(
                com.yunget.app.ui.screens.PlatformAccounts(
                    "quark", "夸克网盘",
                    quarkAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "uc", "UC 网盘",
                    ucAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "xunlei", "迅雷网盘",
                    xunleiAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "baidu", "百度网盘",
                    baiduAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "c139", "中国移动云盘",
                    c139Accounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "pan123", "123 云盘",
                    pan123Accounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "pan115", "115 网盘",
                    pan115Accounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "guangya", "光鸭云盘",
                    guangyaAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "ilanzou", "蓝奏云优享版",
                    ilanzouAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "lanzou", "蓝奏云",
                    lanzouAccounts.map { com.yunget.app.ui.items.MultiAccountRow(it.id, it.remark, it.nickname, it.isPrimary) },
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "feijipan", "小飞机网盘",
                    externalAccountsByPlatform["feijipan"].orEmpty().map {
                        com.yunget.app.ui.items.MultiAccountRow(
                            id = it.id,
                            remark = it.remark,
                            nickname = it.nickname,
                            isPrimary = it.isPrimary,
                            detail = com.yunget.app.data.account.ExternalAccountStore.extractAccountDetail("feijipan", it.payload),
                        )
                    },
                    openable = true,
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "ctfile", "城通网盘",
                    externalAccountsByPlatform["ctfile"].orEmpty().map {
                        com.yunget.app.ui.items.MultiAccountRow(
                            id = it.id,
                            remark = it.remark,
                            nickname = it.nickname,
                            isPrimary = it.isPrimary,
                            detail = com.yunget.app.data.account.ExternalAccountStore.extractAccountDetail("ctfile", it.payload),
                        )
                    },
                    openable = true,
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "aliyun", "阿里云盘",
                    externalAccountsByPlatform["aliyun"].orEmpty().map {
                        com.yunget.app.ui.items.MultiAccountRow(
                            id = it.id,
                            remark = it.remark,
                            nickname = it.nickname,
                            isPrimary = it.isPrimary,
                            detail = com.yunget.app.data.account.ExternalAccountStore.extractAccountDetail("aliyun", it.payload),
                        )
                    },
                    openable = true,
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "tianyi", "天翼云盘",
                    externalAccountsByPlatform["tianyi"].orEmpty().map {
                        com.yunget.app.ui.items.MultiAccountRow(
                            id = it.id,
                            remark = it.remark,
                            nickname = it.nickname,
                            isPrimary = it.isPrimary,
                            detail = com.yunget.app.data.account.ExternalAccountStore.extractAccountDetail("tianyi", it.payload),
                        )
                    },
                    openable = true,
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "weiyun", "腾讯微云",
                    externalAccountsByPlatform["weiyun"].orEmpty().map {
                        com.yunget.app.ui.items.MultiAccountRow(
                            id = it.id,
                            remark = it.remark,
                            nickname = it.nickname,
                            isPrimary = it.isPrimary,
                            detail = com.yunget.app.data.account.ExternalAccountStore.extractAccountDetail("weiyun", it.payload),
                        )
                    },
                    openable = true,
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "wopan", "联通沃盘",
                    externalAccountsByPlatform["wopan"].orEmpty().map {
                        com.yunget.app.ui.items.MultiAccountRow(
                            id = it.id,
                            remark = it.remark,
                            nickname = it.nickname,
                            isPrimary = it.isPrimary,
                            detail = com.yunget.app.data.account.ExternalAccountStore.extractAccountDetail("wopan", it.payload),
                        )
                    },
                    openable = true,
                ),
                com.yunget.app.ui.screens.PlatformAccounts(
                    "pikpak", "PikPak",
                    externalAccountsByPlatform["pikpak"].orEmpty().map {
                        com.yunget.app.ui.items.MultiAccountRow(
                            id = it.id,
                            remark = it.remark,
                            nickname = it.nickname,
                            isPrimary = it.isPrimary,
                            detail = com.yunget.app.data.account.ExternalAccountStore.extractAccountDetail("pikpak", it.payload),
                        )
                    },
                    openable = true,
                ),
            ),
            onBack = { showAccountManager = false },
            onSelectPrimary = { platform, id ->
                when (platform) {
                    "quark" -> viewModel.setPrimary(id)
                    "uc" -> ucViewModel.setPrimary(id)
                    "xunlei" -> xunleiViewModel.setPrimary(id)
                    "baidu" -> baiduViewModel.setPrimary(id)
                    "c139" -> c139ViewModel.setPrimary(id)
                    "pan123" -> pan123ViewModel.setPrimary(id)
                    "pan115" -> pan115ViewModel.setPrimary(id)
                    "guangya" -> guangyaViewModel.setPrimary(id)
                    "ilanzou" -> ilanzouViewModel.setPrimary(id)
                    "lanzou" -> lanzouViewModel.setPrimary(id)
                    "feijipan", "ctfile", "aliyun", "tianyi", "weiyun", "wopan", "pikpak" -> {
                        if (externalAccountStore.setPrimary(platform, id)) {
                            externalAccountRefresh++
                        }
                    }
                    else -> {
                        com.yunget.app.data.account.VideoAccountStore.fromStorageKey(platform)?.let { vp ->
                            if (com.yunget.app.data.account.VideoAccountStore.setPrimary(context, vp, id)) {
                                externalAccountRefresh++
                            }
                        }
                    }
                }
            },
            onDeleteAccount = { platform, id ->
                when (platform) {
                    "quark" -> viewModel.removeAccount(id)
                    "uc" -> ucViewModel.removeAccount(id)
                    "xunlei" -> xunleiViewModel.removeAccount(id)
                    "baidu" -> baiduViewModel.removeAccount(id)
                    "c139" -> c139ViewModel.removeAccount(id)
                    "pan123" -> pan123ViewModel.removeAccount(id)
                    "pan115" -> pan115ViewModel.removeAccount(id)
                    "guangya" -> guangyaViewModel.removeAccount(id)
                    "ilanzou" -> ilanzouViewModel.removeAccount(id)
                    "lanzou" -> lanzouViewModel.removeAccount(id)
                    "feijipan", "ctfile", "aliyun", "tianyi", "weiyun", "wopan", "pikpak" -> {
                        if (externalAccountStore.deleteAccount(platform, id)) {
                            externalAccountRefresh++
                            if (externalAccountStore.loadAll(platform).isEmpty()) {
                                com.yunget.app.ui.login.clearExternalDriveSession(platform) { cleared ->
                                    if (!cleared) {
                                        SnackbarController.show("已移除云取中的账号记录。请在官网退出网页会话，或更新系统 WebView。")
                                    }
                                }
                            }
                        }
                    }
                    else -> {
                        com.yunget.app.data.account.VideoAccountStore.fromStorageKey(platform)?.let { vp ->
                            if (com.yunget.app.data.account.VideoAccountStore.deleteAccount(context, vp, id)) {
                                externalAccountRefresh++
                            }
                        }
                    }
                }
            },
            // 从账号管理页直接再加一个号：先关掉这一页，再打开对应平台的登录页。
            // 登录页自己会在「已有账号」时显示"保存为新增账号"开关，所以这里
            // 不需要额外传"这次是新增"的意图 —— 由用户在那个开关上决定。
            onAddAccount = { platform ->
                showAccountManager = false
                loginAddNew = true
                when (platform) {
                    "quark" -> {
                        viewModel.changeLoginMode(true)
                        showQuarkLogin = true
                    }
                    "uc" -> showUCLogin = true
                    "xunlei" -> {
                        xunleiViewModel.resetLoginFlow()
                        showXunleiLogin = true
                    }
                    "baidu" -> showBaiduLogin = true
                    "c139" -> showC139Login = true
                    "pan123" -> showPan123Login = true
                    "pan115" -> showPan115Login = true
                    "guangya" -> showGuangYaLogin = true
                    "ilanzou" -> showILanzouLogin = true
                    "lanzou" -> showLanzouLogin = true
                    "feijipan", "ctfile", "aliyun", "tianyi", "weiyun", "wopan", "pikpak" -> {
                        loginAddNew = false
                        externalLoginAddNew = true
                        externalLoginPlatform = platform
                    }
                    else -> {
                        loginAddNew = false
                        com.yunget.app.data.account.VideoAccountStore.fromStorageKey(platform)?.let { vp ->
                            videoLoginAddNew = true
                            videoLoginPlatformKey = com.yunget.app.data.account.VideoAccountStore.storageKey(vp)
                        }
                    }
                }
            },
            onOpenAccount = { platform, _ ->
                if (platform == "feijipan") {
                    showAccountManager = false
                    externalBrowsePlatform = "feijipan"
                } else if (platform in setOf("ctfile", "aliyun", "tianyi", "weiyun", "wopan", "pikpak")) {
                    showAccountManager = false
                    externalBrowseUrl = null
                    externalBrowsePlatform = platform
                }
            },
            videoPlatforms = com.yunget.app.data.account.VideoAccountStore.ALL_PLATFORMS.map { vp ->
                val key = com.yunget.app.data.account.VideoAccountStore.storageKey(vp)
                com.yunget.app.ui.screens.PlatformAccounts(
                    platformId = key,
                    displayName = vp.displayName,
                    accounts = videoAccountsByPlatform[vp].orEmpty().map { acc ->
                        com.yunget.app.ui.items.MultiAccountRow(
                            id = acc.id,
                            remark = acc.remark,
                            nickname = acc.nickname,
                            isPrimary = acc.isPrimary,
                        )
                    },
                )
            },
            hasGitHubToken = hasGitHubToken,
            onConfigureGitHubToken = { showGitHubTokenDialog = true },
        )
    }

    if (showGitHubTokenDialog) {
        com.yunget.app.ui.components.GitHubTokenDialog(
            onDismiss = { showGitHubTokenDialog = false },
            onChanged = { githubTokenRev++ },
        )
    }

    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = videoLoginPlatformKey != null,
        onBack = {
            videoLoginPlatformKey = null
            videoLoginAddNew = false
        },
    ) {
        videoLoginPlatformKey?.let { key ->
            com.yunget.app.data.account.VideoAccountStore.fromStorageKey(key)?.let { vp ->
                com.yunget.app.ui.login.VideoLoginScreen(
                    platform = vp,
                    initialAddNew = videoLoginAddNew,
                    onBack = {
                        videoLoginPlatformKey = null
                        videoLoginAddNew = false
                    },
                    onSaved = {
                        videoLoginPlatformKey = null
                        videoLoginAddNew = false
                        externalAccountRefresh++
                        showAccountManager = true
                    },
                )
            }
        }
    }

    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = externalLoginPlatform != null,
        onBack = {
            externalLoginPlatform = null
            externalLoginAddNew = false
        },
    ) {
        externalLoginPlatform?.let { platform ->
            com.yunget.app.ui.login.ExternalDriveLoginScreen(
                platform = platform,
                downloadManager = downloadManager,
                initialAddNew = externalLoginAddNew,
                onBack = {
                    externalLoginPlatform = null
                    externalLoginAddNew = false
                },
                onSaved = {
                    externalLoginPlatform = null
                    externalLoginAddNew = false
                    externalAccountRefresh++
                    showAccountManager = true
                },
                onDownloaded = {
                    externalLoginPlatform = null
                    externalLoginAddNew = false
                    openActiveDownloads()
                },
            )
        }
    }

    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = externalBrowsePlatform != null,
        onBack = {
            externalBrowsePlatform = null
            externalBrowseUrl = null
        },
    ) {
        val browsePlatform = externalBrowsePlatform
        if (browsePlatform != null && externalBrowseUrl == null &&
            com.yunget.app.data.network.NativeExternalDriveRegistry.isNativeSupported(browsePlatform)
        ) {
            val webFallbackUrl = com.yunget.app.ui.login.externalDrives[browsePlatform]?.url
            com.yunget.app.ui.screens.NativeExternalDriveScreen(
                platform = browsePlatform,
                downloadManager = downloadManager,
                onBack = {
                    externalBrowsePlatform = null
                    externalBrowseUrl = null
                },
                onDownloaded = {
                    externalBrowsePlatform = null
                    externalBrowseUrl = null
                    openActiveDownloads()
                },
                onRelogin = {
                    externalBrowsePlatform = null
                    externalBrowseUrl = null
                    externalLoginAddNew = false
                    externalLoginPlatform = browsePlatform
                },
                onOpenWebFallback = webFallbackUrl?.let { fallbackUrl ->
                    { externalBrowseUrl = fallbackUrl }
                },
                onAddAccount = {
                    externalBrowsePlatform = null
                    externalBrowseUrl = null
                    externalLoginAddNew = true
                    externalLoginPlatform = browsePlatform
                },
                onAccountsChanged = { externalAccountRefresh++ },
            )
        } else {
            externalBrowsePlatform?.let { platform ->
                com.yunget.app.ui.login.ExternalDriveLoginScreen(
                    platform = platform,
                    downloadManager = downloadManager,
                    initialUrl = externalBrowseUrl,
                    browseMode = true,
                    onBack = {
                        externalBrowsePlatform = null
                        externalBrowseUrl = null
                    },
                    onSaved = { externalAccountRefresh++ },
                    onDownloaded = {
                        externalBrowsePlatform = null
                        externalBrowseUrl = null
                        openActiveDownloads()
                    },
                )
            }
        }
    }

    // 公告与社区：统一弹簧过渡 + 预测性返回
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showAnnouncement,
        onBack = { showAnnouncement = false },
    ) {
        com.yunget.app.ui.screens.AnnouncementScreen(
            onBack = { showAnnouncement = false },
            onOpenCommunity = {
                if (policyVerdict.status == VersionPolicyStatus.RESTRICT) {
                    showRestrictNoticeDialog = true
                } else {
                    communityUrl = CommunityApi.BASE_URL
                    communityFromAnnouncement = true
                    showAnnouncement = false
                    showCommunity = true
                }
            },
            onOpenDeveloper = {
                communityUrl = CommunityApi.developerUrl
                communityFromAnnouncement = true
                showAnnouncement = false
                showCommunity = true
            },
        )
    }

    var communityNativeRefreshKey by remember { mutableStateOf(0) }

    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showCommunity,
        onBack = {
            if (communityUseWeb) {
                communityUseWeb = false
                communityNativeRefreshKey++
                communityUnreadRefresh++
            } else {
                communityUnreadRefresh++
                communityOpenQuiz = false
                showCommunity = false
                showAnnouncement = communityFromAnnouncement
            }
        },
    ) {
        val isDeveloperRoute = communityUrl.startsWith(CommunityApi.developerUrl)
        if (communityUseWeb) {
            CommunityWebScreen(
                initialUrl = communityUrl,
                onBack = {
                    communityUseWeb = false
                    communityNativeRefreshKey++
                    communityUnreadRefresh++
                },
            )
        } else {
            key(communityNativeRefreshKey) {
                Surface(
                    modifier = Modifier.fillMaxSize(),
                    color = MaterialTheme.colorScheme.background,
                ) {
                    if (isDeveloperRoute) {
                        com.yunget.app.ui.screens.NativeDeveloperScreen(
                            onBack = {
                                communityUnreadRefresh++
                                showCommunity = false
                                showAnnouncement = communityFromAnnouncement
                            },
                            onOpenWebFallback = { communityUseWeb = true },
                            onUnreadChanged = { communityUnreadRefresh++ },
                        )
                    } else {
                        com.yunget.app.ui.screens.NativeCommunityScreen(
                            openNotificationsInitially = communityUrl == CommunityApi.notificationsUrl,
                            openQuizInitially = communityOpenQuiz,
                            onOpenFaq = {
                                showCommunity = false
                                communityOpenQuiz = false
                                showFaq = true
                            },
                            onBack = {
                                communityUnreadRefresh++
                                communityOpenQuiz = false
                                showCommunity = false
                                showAnnouncement = communityFromAnnouncement
                            },
                            onOpenWebFallback = { communityUseWeb = true },
                            onUnreadChanged = { communityUnreadRefresh++ },
                        )
                    }
                }
            }
        }
    }

    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showSupport,
        onBack = { showSupport = false },
    ) {
        SupportScreen(
            onBack = { showSupport = false }
        )
    }

    // 主题与外观：统一弹簧过渡 + 预测性返回
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showTheme,
        onBack = { showTheme = false },
    ) {
        ThemeScreen(
            onBack = { showTheme = false },
            onOpenStudio = { showYunUiStudio = true },
        )
    }

    // YunUI 专业工作室：全屏实时联动编辑器
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showYunUiStudio,
        onBack = { showYunUiStudio = false },
    ) {
        com.yunget.app.ui.screens.YunUiStudioScreen(
            onBack = { showYunUiStudio = false },
        )
    }

    // 网盘链接收藏：统一弹簧过渡 + 预测性返回
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showBookmarks,
        onBack = { showBookmarks = false },
    ) {
        BookmarkScreen(
            viewModel = bookmarkViewModel,
            onBack = { showBookmarks = false },
            onResolve = { link, pwd ->
                showBookmarks = false
                currentTab = MainTab.Resolve
                resolveViewModel.startResolve(link, pwd)
            }
        )
    }

    // 设置页 4 个独立全屏二级页统一由顶层 YunSubpageOverlay 承载（边到边全屏 + 弹簧 + 预测性返回）
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showDownloadEngineOverlay,
        onBack = {
            showDownloadEngineOverlay = false
            engineOverlayRev++
        },
    ) {
        com.yunget.app.ui.screens.DownloadEngineScreen(
            onBack = {
                showDownloadEngineOverlay = false
                engineOverlayRev++
            },
            onOpenAnnouncement = {
                showDownloadEngineOverlay = false
                engineOverlayRev++
                showAnnouncement = true
            },
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showEngineAdvancedOverlay,
        onBack = { showEngineAdvancedOverlay = false },
    ) {
        com.yunget.app.ui.screens.EngineAdvancedScreen(
            onBack = { showEngineAdvancedOverlay = false },
            modifier = Modifier.fillMaxSize(),
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showPluginsOverlay,
        onBack = { showPluginsOverlay = false },
    ) {
        com.yunget.app.ui.screens.PluginsScreen(
            onBack = { showPluginsOverlay = false },
            tourController = tourController,
            modifier = Modifier.fillMaxSize(),
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showMarketOverlay,
        onBack = { showMarketOverlay = false },
    ) {
        com.yunget.app.ui.screens.PluginMarketScreen(
            onBack = { showMarketOverlay = false },
            tourController = tourController,
            onOpenPlugins = {
                showMarketOverlay = false
                showPluginsOverlay = true
            },
            modifier = Modifier.fillMaxSize(),
        )
    }

    // 全部 11 个网盘登录/验证页统一走 YunSubpageOverlay（弹簧过渡 + Android 14+ 预测性返回）
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showQuarkLogin,
        onBack = { loginAddNew = false; showQuarkLogin = false },
    ) {
        QuarkLoginScreen(
            viewModel = viewModel,
            onBack = { loginAddNew = false; showQuarkLogin = false },
            onSaved = { loginAddNew = false; showQuarkLogin = false },
            addNew = loginAddNew,
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showUCLogin,
        onBack = { loginAddNew = false; showUCLogin = false },
    ) {
        UCLoginScreen(
            viewModel = ucViewModel,
            onBack = { loginAddNew = false; showUCLogin = false },
            onSaved = { loginAddNew = false; showUCLogin = false },
            addNew = loginAddNew,
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showXunleiLogin,
        onBack = { loginAddNew = false; showXunleiLogin = false },
    ) {
        XunleiLoginScreen(
            viewModel = xunleiViewModel,
            onBack = { loginAddNew = false; showXunleiLogin = false },
            onSaved = { loginAddNew = false; showXunleiLogin = false },
            onVerify = { url, deviceId ->
                xunleiVerifyUrl = url
                xunleiVerifyDeviceId = deviceId
                showXunleiLogin = false
                showXunleiVerify = true
            },
            addNew = loginAddNew,
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showXunleiVerify,
        onBack = { showXunleiVerify = false; showXunleiLogin = true },
    ) {
        XunleiVerifyWebViewScreen(
            verifyUrl = xunleiVerifyUrl,
            deviceId = xunleiVerifyDeviceId,
            onResult = { success, _ ->
                showXunleiVerify = false
                showXunleiLogin = true
                if (success) {
                    SnackbarController.show("验证完成，正在自动登录…")
                    xunleiViewModel.retryLoginAfterVerify()
                } else {
                    SnackbarController.show("验证未完成，请重试")
                }
            },
            onBack = { showXunleiVerify = false; showXunleiLogin = true },
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showBaiduLogin,
        onBack = { loginAddNew = false; showBaiduLogin = false },
    ) {
        BaiduLoginScreen(
            viewModel = baiduViewModel,
            onBack = { loginAddNew = false; showBaiduLogin = false },
            onSaved = { loginAddNew = false; showBaiduLogin = false },
            addNew = loginAddNew,
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showC139Login,
        onBack = { loginAddNew = false; showC139Login = false },
    ) {
        C139LoginScreen(
            viewModel = c139ViewModel,
            onBack = { loginAddNew = false; showC139Login = false },
            onSaved = { loginAddNew = false; showC139Login = false },
            addNew = loginAddNew,
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showPan123Login,
        onBack = { loginAddNew = false; showPan123Login = false },
    ) {
        Pan123LoginScreen(
            viewModel = pan123ViewModel,
            onBack = { loginAddNew = false; showPan123Login = false },
            onSaved = { loginAddNew = false; showPan123Login = false },
            addNew = loginAddNew,
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showPan115Login,
        onBack = { loginAddNew = false; showPan115Login = false },
    ) {
        Pan115LoginScreen(
            viewModel = pan115ViewModel,
            onBack = { loginAddNew = false; showPan115Login = false },
            onSaved = { loginAddNew = false; showPan115Login = false },
            addNew = loginAddNew,
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showGuangYaLogin,
        onBack = { loginAddNew = false; showGuangYaLogin = false },
    ) {
        GuangYaLoginScreen(
            viewModel = guangyaViewModel,
            onBack = { loginAddNew = false; showGuangYaLogin = false },
            onSaved = { loginAddNew = false; showGuangYaLogin = false },
            addNew = loginAddNew,
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showILanzouLogin,
        onBack = { loginAddNew = false; showILanzouLogin = false },
    ) {
        ILanzouLoginScreen(
            viewModel = ilanzouViewModel,
            onBack = { loginAddNew = false; showILanzouLogin = false },
            onSaved = { loginAddNew = false; showILanzouLogin = false },
            addNew = loginAddNew,
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showLanzouLogin,
        onBack = { loginAddNew = false; showLanzouLogin = false },
    ) {
        LanzouLoginScreen(
            viewModel = lanzouViewModel,
            onBack = { loginAddNew = false; showLanzouLogin = false },
            onSaved = { loginAddNew = false; showLanzouLogin = false },
            addNew = loginAddNew,
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showCollectionsOverlay,
        onBack = { showCollectionsOverlay = false },
    ) {
        CollectionsScreen(
            onBack = { showCollectionsOverlay = false },
            tourController = tourController,
            onEnqueueUrls = { items ->
                scope.launch {
                    items.forEach { (url, fileName) ->
                        downloadManager.enqueue(url = url, fileName = fileName)
                    }
                    showCollectionsOverlay = false
                    openActiveDownloads()
                }
            },
        )
    }
    com.yunget.app.ui.components.YunSubpageOverlay(
        visible = showDevicePairingOverlay,
        onBack = { showDevicePairingOverlay = false },
    ) {
        DevicePairingScreen(
            onBack = { showDevicePairingOverlay = false },
            onFetchFile = { url, fileName, headers, size, expectedSha256, certFingerprint ->
                scope.launch {
                    val isPinnedHttps = url.startsWith("https://", ignoreCase = true) &&
                        com.yunget.app.data.download.LanTlsPinning.isValidFingerprint(certFingerprint)
                    if (isPinnedHttps) {
                        val result = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                            runCatching {
                                val safeName = fileName.replace(Regex("""[\\/:*?"<>|]"""), "_").ifBlank { "relay-file" }
                                val outDir = java.io.File(
                                    context.getExternalFilesDir(android.os.Environment.DIRECTORY_DOWNLOADS) ?: context.filesDir,
                                    "YunGetRelay",
                                ).apply { mkdirs() }
                                val target = java.io.File(outDir, safeName)
                                val tmp = java.io.File(outDir, "$safeName.${System.nanoTime()}.part")
                                val req = okhttp3.Request.Builder().url(url).apply {
                                    headers.forEach { (k, v) -> header(k, v) }
                                }.get().build()
                                val client = com.yunget.app.data.download.LanTlsPinning.clientFor(certFingerprint)
                                val md = java.security.MessageDigest.getInstance("SHA-256")
                                client.newCall(req).execute().use { resp ->
                                    check(resp.isSuccessful) { "取回失败：HTTP ${resp.code}" }
                                    val stream = resp.body?.byteStream() ?: error("空响应体")
                                    tmp.outputStream().use { out ->
                                        val buf = ByteArray(32 * 1024)
                                        while (true) {
                                            val n = stream.read(buf)
                                            if (n < 0) break
                                            md.update(buf, 0, n)
                                            out.write(buf, 0, n)
                                        }
                                    }
                                }
                                val actualSha = md.digest().joinToString("") { "%02x".format(it) }
                                if (!expectedSha256.isNullOrBlank() && !actualSha.equals(expectedSha256.trim(), ignoreCase = true)) {
                                    tmp.delete()
                                    error("SHA-256 校验失败，文件可能已损坏")
                                }
                                if (!tmp.renameTo(target)) {
                                    target.delete()
                                    check(tmp.renameTo(target)) { "保存取回文件失败" }
                                }
                                target.absolutePath
                            }
                        }
                        result.onSuccess { path ->
                            SnackbarController.show("已通过 TLS 加密取回并校验：$fileName（$path）")
                        }.onFailure { err ->
                            SnackbarController.show("TLS 取回失败：${err.message ?: "未知错误"}")
                        }
                    } else {
                        downloadManager.enqueue(
                            url = url,
                            fileName = fileName,
                            headers = headers,
                            size = size,
                            submission = DownloadSubmissionContext(expectedSha256 = expectedSha256),
                        )
                        showDevicePairingOverlay = false
                        openActiveDownloads()
                    }
                }
            },
        )
    }
    var tourPackInstalling by remember { mutableStateOf(false) }
    SpotlightTourOverlay(
        controller = tourController,
        onNavigate = handleTourNavigate,
        stepActionLabel = { step ->
            if (step.anchorId == "market_quick_guide") "立即一键安装官方全量整合包（全部官方网盘）" else null
        },
        stepActionBusy = tourPackInstalling,
        onStepAction = { step ->
            if (step.anchorId == "market_quick_guide" && !tourPackInstalling) {
                tourPackInstalling = true
                scope.launch {
                    val mirror = settings.githubMirrorPrefix
                    val previewRes = com.yunget.app.data.plugin.ModpackManager.downloadAndInspectOfficialPack(
                        packFile = "all-cloud-drives.ygpack",
                        globalMirrorPrefix = mirror,
                    )
                    previewRes.fold(
                        onSuccess = { preview ->
                            val installRes = com.yunget.app.data.plugin.ModpackManager(context).installCompatibleSubset(preview)
                            installRes.fold(
                                onSuccess = { summary ->
                                    val rt = com.yunget.app.data.plugin.sharedPluginRuntime(context)
                                    for (id in summary.installedIds) {
                                        rt.load(id)
                                    }
                                    SnackbarController.show("已一键安装并启用 ${summary.installedIds.size} 个网盘与增强插件")
                                    tourController.next(handleTourNavigate)
                                },
                                onFailure = { err ->
                                    SnackbarController.show("整合包安装失败：${err.message ?: err.javaClass.simpleName}")
                                }
                            )
                        },
                        onFailure = { err ->
                            SnackbarController.show("下载官方整合包失败：${err.message ?: err.javaClass.simpleName}")
                        }
                    )
                    tourPackInstalling = false
                }
            }
        },
    )
    // 顶层全局 SnackbarHost：置于全部全屏二级页与聚光灯引导浮层之上，绝不被覆盖或静默吞掉
    val hasTopOverlay = showPluginsOverlay || showMarketOverlay || showCollectionsOverlay ||
        showDevicePairingOverlay || showDownloadEngineOverlay || showEngineAdvancedOverlay ||
        showAbout || showSupport || showTheme || showAccountManager || showAnnouncement ||
        showCommunity || showFaq || showLogViewer || showBookmarks || showContributors ||
        showLicenses || showMigrationPrep || showYunUiStudio ||
        showQuarkLogin || showUCLogin || showXunleiLogin || showXunleiVerify ||
        showBaiduLogin || showC139Login || showPan123Login || showPan115Login ||
        showGuangYaLogin || showILanzouLogin || showLanzouLogin ||
        externalLoginPlatform != null || videoLoginPlatformKey != null || externalBrowseUrl != null ||
        tourController.activeTour != null
    SnackbarHost(
        hostState = snackbarHostState,
        modifier = Modifier
            .align(Alignment.BottomCenter)
            .padding(bottom = if (hasTopOverlay) 24.dp else 88.dp),
    )
    }
    }


    // 首次下载引导：加入「忽略电池优化」白名单（锁屏保持下载生效的前提）
    if (showBatteryGuide) {
        AlertDialog(
            onDismissRequest = { showBatteryGuide = false },
            title = { Text("保持后台下载") },
            text = {
                Text(
                    text = "「锁屏后保持下载」已开启，但应用尚未加入「忽略电池优化」白名单，息屏后可能被系统中断下载。是否前往系统设置？若不希望再看到此提醒，可点击「不再提示」。",
                    style = MaterialTheme.typography.bodyMedium
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        showBatteryGuide = false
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
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    TextButton(
                        onClick = {
                            settings.batteryGuideDismissedForever = true
                            showBatteryGuide = false
                        }
                    ) { Text("不再提示") }
                    TextButton(onClick = { showBatteryGuide = false }) { Text("暂不") }
                }
            }
        )
    }

    // 发现新版本弹窗（覆盖在主页之上）
    if (showWhatsNew) {
        val pkgInfo = remember(context) {
            runCatching { context.packageManager.getPackageInfo(context.packageName, 0) }.getOrNull()
        }
        val verName = pkgInfo?.versionName ?: UpdateChecker.currentVersion(context)
        val verCode = pkgInfo?.let { PackageInfoCompat.getLongVersionCode(it).toInt() } ?: BuildConfig.VERSION_CODE
        com.yunget.app.ui.components.YunWhatsNewSheet(
            versionName = verName,
            versionCode = verCode,
            onDismiss = {
                showWhatsNew = false
                settings.lastSeenWhatsNewVersion = verName
            },
            onOpenSupport = {
                settings.lastSeenWhatsNewVersion = verName
                showSupport = true
            },
            onOpenAbout = {
                settings.lastSeenWhatsNewVersion = verName
                showAbout = true
            },
            onOpenMigrationCenter = {
                settings.lastSeenWhatsNewVersion = verName
                showMigrationPrep = true
            },
            onStartTour = { tourId ->
                settings.lastSeenWhatsNewVersion = verName
                tourController.start(tourId) { route -> handleTourNavigate(route) }
            },
            onOpenPlugins = {
                settings.lastSeenWhatsNewVersion = verName
                showPluginsOverlay = true
            },
            onOpenCollections = {
                settings.lastSeenWhatsNewVersion = verName
                showCollectionsOverlay = true
            },
            onOpenEngine = {
                settings.lastSeenWhatsNewVersion = verName
                showDownloadEngineOverlay = true
            },
        )
    }

    pendingRelease?.let { release ->
        if (showUpdateDialog) {
            UpdateDialog(
                currentVersion = UpdateChecker.currentVersion(context),
                release = release,
                onDownload = {
                    showUpdateDialog = false
                    // 优先走 Cloudflare 边缘直链，保留 cdn.gh-proxy.org 与 GitHub 原链回退，并透传 SHA-256 校验
                    val apk = UpdateChecker.selectApk(release, Build.SUPPORTED_ABIS.toList())
                    if (apk != null) {
                        val deltaAvailable = UpdateChecker.selectDeltaPatch(release, apk, UpdateChecker.currentVersion(context)) != null
                        val plan = UpdateChecker.buildDownloadPlan(release, apk, preferGhProxy = false)
                        val enqueueFull: (String?) -> Unit = { fallbackReason ->
                            scope.launch {
                                if (!fallbackReason.isNullOrBlank()) {
                                    SnackbarController.show("增量更新未命中（$fallbackReason），已自动回退下载完整安装包")
                                }
                                downloadManager.enqueue(
                                    url = plan.primaryUrl,
                                    fileName = apk.name,
                                    fallbackUrl = plan.fallbackUrl,
                                    altSources = plan.altSources,
                                    submission = DownloadSubmissionContext(expectedSha256 = plan.expectedSha256),
                                )
                                if (!policyVerdict.status.isHardBlocked) {
                                    openActiveDownloads()
                                }
                            }
                        }
                        if (deltaAvailable) {
                            com.yunget.app.data.update.DeltaUpdateCoordinator.start(
                                context = context,
                                release = release,
                                targetApk = apk,
                                preferGhProxy = false,
                                onFallbackFullApk = { reason -> enqueueFull(reason) },
                            )
                        } else {
                            enqueueFull(null)
                            SnackbarController.show(
                                if (policyVerdict.status.isHardBlocked) "已加入后台下载，完成后请从系统通知栏点击安装"
                                else "已加入下载，完成后点击「打开」即可安装"
                            )
                        }
                    } else {
                        val hasAnyApk = release.assets.any { it.name.endsWith(".apk", ignoreCase = true) }
                        SnackbarController.show(if (hasAnyApk) "当前设备架构暂无匹配 APK" else "未找到 APK 下载链接")
                    }
                },
                onDownloadMirror = {
                    showUpdateDialog = false
                    // 备用镜像下载：优先 cdn.gh-proxy.org，保留边缘直链与 GitHub 原链回退
                    val apk = UpdateChecker.selectApk(release, Build.SUPPORTED_ABIS.toList())
                    if (apk != null) {
                        val deltaAvailable = UpdateChecker.selectDeltaPatch(release, apk, UpdateChecker.currentVersion(context)) != null
                        val plan = UpdateChecker.buildDownloadPlan(release, apk, preferGhProxy = true)
                        val enqueueFull: (String?) -> Unit = { fallbackReason ->
                            scope.launch {
                                if (!fallbackReason.isNullOrBlank()) {
                                    SnackbarController.show("增量更新未命中（$fallbackReason），已自动回退通过镜像站下载完整包")
                                }
                                downloadManager.enqueue(
                                    url = plan.primaryUrl,
                                    fileName = apk.name,
                                    fallbackUrl = plan.fallbackUrl,
                                    altSources = plan.altSources,
                                    submission = DownloadSubmissionContext(expectedSha256 = plan.expectedSha256),
                                )
                                if (!policyVerdict.status.isHardBlocked) {
                                    openActiveDownloads()
                                }
                            }
                        }
                        if (deltaAvailable) {
                            com.yunget.app.data.update.DeltaUpdateCoordinator.start(
                                context = context,
                                release = release,
                                targetApk = apk,
                                preferGhProxy = true,
                                onFallbackFullApk = { reason -> enqueueFull(reason) },
                            )
                        } else {
                            enqueueFull(null)
                            SnackbarController.show(
                                if (policyVerdict.status.isHardBlocked) "已通过镜像站加入后台下载，完成后请从系统通知栏点击安装"
                                else "已通过镜像站加入下载，完成后点击「打开」即可安装"
                            )
                        }
                    } else {
                        val hasAnyApk = release.assets.any { it.name.endsWith(".apk", ignoreCase = true) }
                        SnackbarController.show(if (hasAnyApk) "当前设备架构暂无匹配 APK" else "未找到 APK 下载链接")
                    }
                },
                onLater = { showUpdateDialog = false },
                onIgnore = {
                    context.getSharedPreferences("yunget_prefs", android.content.Context.MODE_PRIVATE)
                        .edit()
                        .putString("ignored_version", release.tagName)
                        .apply()
                    showUpdateDialog = false
                }
            )
        }
    }

    // 全局增量更新进度与就绪安装弹窗（跨页面持久展示，防止黑盒等待或系统拦截自动调起后丢失安装包）
    val deltaUpdateState by com.yunget.app.data.update.DeltaUpdateCoordinator.state.collectAsState()
    when (val st = deltaUpdateState) {
        com.yunget.app.data.update.DeltaUpdateCoordinator.State.Idle -> Unit
        is com.yunget.app.data.update.DeltaUpdateCoordinator.State.Downloading -> {
            val pct = if (st.totalBytes > 0L) (st.downloadedBytes.toFloat() / st.totalBytes.toFloat()).coerceIn(0f, 1f) else -1f
            val dlText = android.text.format.Formatter.formatShortFileSize(context, st.downloadedBytes)
            val totalText = if (st.totalBytes > 0L) android.text.format.Formatter.formatShortFileSize(context, st.totalBytes) else "未知大小"
            val speedText = if (st.speedBps > 0L) " · ${android.text.format.Formatter.formatShortFileSize(context, st.speedBps)}/s" else ""
            AlertDialog(
                onDismissRequest = {},
                title = { Text("正在增量更新至 ${st.targetVersion}") },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text(
                            text = "正在下载增量补丁：${st.patchName}",
                            style = MaterialTheme.typography.bodyMedium,
                        )
                        if (pct >= 0f) {
                            androidx.compose.material3.LinearProgressIndicator(
                                progress = { pct },
                                modifier = Modifier.fillMaxWidth(),
                            )
                            Text(
                                text = "已下载 $dlText / $totalText（${(pct * 100).toInt()}%）$speedText",
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        } else {
                            androidx.compose.material3.LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                            Text(
                                text = "已下载 $dlText$speedText",
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                },
                confirmButton = {
                    TextButton(onClick = { com.yunget.app.data.update.DeltaUpdateCoordinator.cancel() }) {
                        Text("取消")
                    }
                },
            )
        }
        is com.yunget.app.data.update.DeltaUpdateCoordinator.State.Merging -> {
            AlertDialog(
                onDismissRequest = {},
                title = { Text("正在合并安装包 ${st.targetVersion}") },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text(text = st.stageText, style = MaterialTheme.typography.bodyMedium)
                        androidx.compose.material3.LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                    }
                },
                confirmButton = {
                    TextButton(onClick = { com.yunget.app.data.update.DeltaUpdateCoordinator.cancel() }) {
                        Text("取消")
                    }
                },
            )
        }
        is com.yunget.app.data.update.DeltaUpdateCoordinator.State.ReadyToInstall -> {
            AlertDialog(
                onDismissRequest = { com.yunget.app.data.update.DeltaUpdateCoordinator.dismiss() },
                title = { Text("增量更新已就绪（${st.targetVersion}）") },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(
                            text = "新安装包已在本地合并完成并通过 SHA-256 与签名证书校验。",
                            style = MaterialTheme.typography.bodyMedium,
                        )
                        if (!st.launchError.isNullOrBlank()) {
                            Text(
                                text = st.launchError,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.error,
                            )
                        } else {
                            Text(
                                text = "若系统安装界面未自动弹出，请直接点击下方「立即安装」。",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                },
                confirmButton = {
                    TextButton(onClick = { com.yunget.app.data.update.DeltaUpdateCoordinator.retryInstall(context) }) {
                        Text(if (st.needsUnknownSourcesPermission) "前往授权 / 立即安装" else "立即安装")
                    }
                },
                dismissButton = {
                    TextButton(onClick = { com.yunget.app.data.update.DeltaUpdateCoordinator.dismiss() }) {
                        Text("稍后")
                    }
                },
            )
        }
    }

    if (showAnalyticsDisclosure) {
        AnalyticsDisclosureDialog(
            onFinished = { showAnalyticsDisclosure = false },
        )
    }

    // 本机密钥失效提示：只在「真的丢了密钥、凭证已被清空」时弹一次（标记由数据层写入）。
    // 这里**不可关闭**（onDismissRequest 为空）：用户必须看到「为什么突然要重新登录」，
    // 否则只会觉得账号莫名消失。
    if (credentialLostNotice && !showAnalyticsDisclosure) {
        AlertDialog(
            onDismissRequest = { },
            title = { Text(CredentialStore.LOST_TITLE) },
            text = { Text(CredentialStore.LOST_MESSAGE) },
            confirmButton = {
                TextButton(onClick = {
                    CredentialStore.consumeKeyLostNotice(context)
                    credentialLostNotice = false
                }) { Text("知道了") }
            }
        )
    }

    if (showProviderConcurrencyNotice && !showAnalyticsDisclosure && !credentialLostNotice && !showProviderConcurrencyDialog) {
        com.yunget.app.ui.components.ProviderConcurrencyNoticeDialog(
            globalConnections = settings.downloadThreads,
            onOpenQuickTune = {
                settings.providerConcurrencyNoticeAckVersion = com.yunget.app.data.download.ProviderDownloadPolicy.CONCURRENCY_NOTICE_VERSION
                showProviderConcurrencyNotice = false
                providerSafeCapEnabled = settings.providerSafeCapEnabled
                providerThreadOverrides = settings.providerThreadOverrides
                showProviderConcurrencyDialog = true
            },
            onDismissForever = {
                settings.providerConcurrencyNoticeAckVersion = com.yunget.app.data.download.ProviderDownloadPolicy.CONCURRENCY_NOTICE_VERSION
                showProviderConcurrencyNotice = false
            },
        )
    }

    if (showProviderConcurrencyDialog) {
        val maxAllowed = if (settings.downloadEngineId == com.yunget.app.data.download.NativePreviewRouting.ENGINE_ID) {
            SettingsRepository.MAX_DOWNLOAD_THREADS
        } else {
            SettingsRepository.COMPAT_DOWNLOAD_THREADS
        }
        com.yunget.app.ui.components.ProviderConcurrencyQuickDialog(
            globalConnections = settings.downloadThreads,
            maxAllowedConnections = maxAllowed,
            safeCapEnabled = providerSafeCapEnabled,
            overrides = providerThreadOverrides,
            onSafeCapEnabledChange = { enabled ->
                providerSafeCapEnabled = enabled
                settings.providerSafeCapEnabled = enabled
            },
            onOverrideChange = { key, value ->
                val next = providerThreadOverrides.toMutableMap()
                if (value == null) next.remove(key) else next[key] = value
                providerThreadOverrides = next
                settings.providerThreadOverrides = next
            },
            onResetAll = {
                providerSafeCapEnabled = true
                providerThreadOverrides = emptyMap()
                settings.providerSafeCapEnabled = true
                settings.providerThreadOverrides = emptyMap()
                SnackbarController.show("已恢复全部分网盘默认安全并发")
            },
            onDismiss = { showProviderConcurrencyDialog = false },
        )
    }

    if (showRestrictNoticeDialog) {
        AlertDialog(
            onDismissRequest = { showRestrictNoticeDialog = false },
            title = { Text(policyVerdict.displayTitle()) },
            text = {
                Text(
                    "当前版本已暂停社区互动等非核心在线入口，请升级至最新版本恢复完整体验；核心下载、网盘浏览与备份导出仍可正常使用。",
                    style = MaterialTheme.typography.bodyMedium,
                )
            },
            confirmButton = {
                Button(onClick = {
                    showRestrictNoticeDialog = false
                    triggerSecurityUpgrade()
                }) { Text("立即升级") }
            },
            dismissButton = {
                TextButton(onClick = { showRestrictNoticeDialog = false }) { Text("知道了") }
            },
        )
    }

    if (showPolicyBackupMenu) {
        AlertDialog(
            onDismissRequest = { showPolicyBackupMenu = false },
            title = { Text("导出 / 备份本地数据与账号") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(
                        "请选择备份方式，可将已登录网盘凭据、收藏夹与下载配置完整带走迁移：",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Button(
                        onClick = {
                            showPolicyBackupMenu = false
                            showPolicyLocalExportDialog = true
                        },
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text("本地加密导出到下载目录")
                    }
                    FilledTonalButton(
                        onClick = {
                            showPolicyBackupMenu = false
                            showPolicyWebDavDialog = true
                        },
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text("WebDAV 加密备份 / 同步")
                    }
                }
            },
            confirmButton = {},
            dismissButton = {
                TextButton(onClick = { showPolicyBackupMenu = false }) { Text("关闭") }
            },
        )
    }

    if (showPolicyWebDavDialog) {
        WebDavBackupDialog(
            onDismiss = { showPolicyWebDavDialog = false },
            exportSnapshot = {
                AndroidWebDavSync.exportSnapshot(backupManager, settings, db.bookmarkDao())
            },
            restoreSnapshot = { snapshot ->
                val restored = AndroidWebDavSync.restoreSnapshot(
                    snapshot, backupManager, settings, db.bookmarkDao(),
                )
                withContext(Dispatchers.Main) {
                    externalAccountRefresh++
                }
                restored
            },
            initialUrl = settings.webdavUrl,
            initialUser = settings.webdavUser,
            initialServerPassword = if (settings.webdavRememberCredentials) settings.webdavServerPassword else "",
            initialBackupPassword = if (settings.webdavRememberCredentials) settings.webdavBackupPassword else "",
            initialRememberCredentials = settings.webdavRememberCredentials,
            initialSelection = com.yunget.app.ui.components.WebDavSyncSelection(
                includeAccounts = settings.webdavSyncAccounts,
                includeBookmarks = settings.webdavSyncBookmarks,
                includeSettings = settings.webdavSyncSettings,
            ),
            onRememberEndpoint = { u, usr ->
                settings.webdavUrl = u
                settings.webdavUser = usr
            },
            onRememberCredentials = { rememberCred, srvPass, bakPass ->
                settings.webdavRememberCredentials = rememberCred
                if (rememberCred) {
                    settings.webdavServerPassword = srvPass
                    settings.webdavBackupPassword = bakPass
                }
            },
            onSelectionChange = { sel ->
                settings.webdavSyncAccounts = sel.includeAccounts
                settings.webdavSyncBookmarks = sel.includeBookmarks
                settings.webdavSyncSettings = sel.includeSettings
            },
            exportSnapshotWithSelection = { sel ->
                AndroidWebDavSync.exportSnapshot(
                    backupManager,
                    settings,
                    db.bookmarkDao(),
                    com.yunget.app.data.backup.WebDavSyncOptions(
                        includeAccounts = sel.includeAccounts,
                        includeBookmarks = sel.includeBookmarks,
                        includeSettings = sel.includeSettings,
                    ),
                )
            },
            restoreSnapshotWithSelection = { snapshot, sel ->
                val restored = AndroidWebDavSync.restoreSnapshot(
                    snapshot,
                    backupManager,
                    settings,
                    db.bookmarkDao(),
                    com.yunget.app.data.backup.WebDavSyncOptions(
                        includeAccounts = sel.includeAccounts,
                        includeBookmarks = sel.includeBookmarks,
                        includeSettings = sel.includeSettings,
                    ),
                )
                withContext(Dispatchers.Main) {
                    externalAccountRefresh++
                }
                restored
            },
        )
    }

    if (showPolicyLocalExportDialog) {
        PolicyExportAuthDialog(
            onDismiss = { showPolicyLocalExportDialog = false },
            onConfirm = { password, onlyLoggedIn ->
                showPolicyLocalExportDialog = false
                scope.launch {
                    val content = runCatching {
                        withContext(Dispatchers.IO) { backupManager.export(password, onlyLoggedIn) }
                    }.getOrNull()
                    if (content == null) {
                        SnackbarController.show("导出失败")
                        return@launch
                    }
                    val saved = withContext(Dispatchers.IO) {
                        backupManager.saveToDownloads(context, content, encrypted = true)
                    }
                    SnackbarController.show(if (saved) "已加密导出到下载目录" else "导出失败")
                }
            },
        )
    }
}

@Composable
private fun VersionPolicyTopBanner(
    verdict: VersionPolicyVerdict,
    persistent: Boolean,
    checkingUpgrade: Boolean,
    onUpgrade: () -> Unit,
    onDismiss: () -> Unit,
) {
    val container = if (persistent) {
        MaterialTheme.colorScheme.errorContainer
    } else {
        MaterialTheme.colorScheme.secondaryContainer
    }
    val onContainer = if (persistent) {
        MaterialTheme.colorScheme.onErrorContainer
    } else {
        MaterialTheme.colorScheme.onSecondaryContainer
    }
    Surface(
        color = container,
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 12.dp, vertical = 6.dp),
        shape = RoundedCornerShape(14.dp),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Icon(
                imageVector = Icons.Outlined.SystemUpdate,
                contentDescription = null,
                tint = onContainer,
                modifier = Modifier.size(20.dp),
            )
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                Text(
                    text = verdict.displayTitle() + if (verdict.targetVersion.isNotBlank()) "（${verdict.targetVersion}）" else "",
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.SemiBold,
                    color = onContainer,
                )
                Text(
                    text = verdict.displayMessage(),
                    style = MaterialTheme.typography.bodySmall,
                    color = onContainer,
                )
            }
            TextButton(
                enabled = !checkingUpgrade,
                onClick = onUpgrade,
            ) {
                Text(if (checkingUpgrade) "检查中…" else "立即升级", color = onContainer, fontWeight = FontWeight.SemiBold)
            }
            if (!persistent) {
                IconButton(onClick = onDismiss, modifier = Modifier.size(28.dp)) {
                    Icon(
                        imageVector = Icons.Outlined.Close,
                        contentDescription = "稍后",
                        tint = onContainer,
                        modifier = Modifier.size(18.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun VersionPolicyBlockingScreen(
    verdict: VersionPolicyVerdict,
    checkingUpgrade: Boolean,
    rechecking: Boolean,
    snackbarHostState: androidx.compose.material3.SnackbarHostState,
    onUpgrade: () -> Unit,
    onOpenDownloadPage: () -> Unit,
    onBackupExport: () -> Unit,
    onRecheck: () -> Unit,
) {
    BackHandler(enabled = true) {
        // 阻断期间禁止返回绕过，引导用户升级或导出备份
    }
    Scaffold(
        modifier = Modifier.fillMaxSize(),
        snackbarHost = { SnackbarHost(snackbarHostState) },
    ) { innerPadding ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .padding(horizontal = 24.dp, vertical = 20.dp),
            contentAlignment = Alignment.Center,
        ) {
            Column(
                modifier = Modifier
                    .widthIn(max = 460.dp)
                    .verticalScroll(rememberScrollState()),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                Surface(
                    modifier = Modifier.size(64.dp),
                    shape = RoundedCornerShape(18.dp),
                    color = MaterialTheme.colorScheme.errorContainer,
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(
                            imageVector = Icons.Outlined.Security,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onErrorContainer,
                            modifier = Modifier.size(32.dp),
                        )
                    }
                }
                Text(
                    text = verdict.displayTitle(),
                    style = MaterialTheme.typography.headlineSmall,
                    fontWeight = FontWeight.SemiBold,
                    textAlign = TextAlign.Center,
                )
                if (verdict.targetVersion.isNotBlank()) {
                    Surface(
                        color = MaterialTheme.colorScheme.primaryContainer,
                        shape = RoundedCornerShape(999.dp),
                    ) {
                        Text(
                            text = "建议升级至 ${verdict.targetVersion}",
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onPrimaryContainer,
                        )
                    }
                }
                Text(
                    text = verdict.displayMessage(),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center,
                )
                Spacer(Modifier.size(4.dp))
                Button(
                    enabled = !checkingUpgrade,
                    onClick = onUpgrade,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Icon(Icons.Outlined.Download, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text(if (checkingUpgrade) "正在获取安全更新…" else "立即下载并安全升级")
                }
                if (verdict.allowBackupExport) {
                    FilledTonalButton(
                        onClick = onBackupExport,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Icon(Icons.Outlined.Backup, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(8.dp))
                        Text("导出 / 备份本地数据与账号")
                    }
                }
                OutlinedButton(
                    enabled = !rechecking,
                    onClick = onRecheck,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text(if (rechecking) "正在重新检查…" else "重新检查状态")
                }
                TextButton(onClick = onOpenDownloadPage) {
                    Text("在浏览器中打开官方下载页")
                }
            }
        }
    }
}

@Composable
private fun PolicyExportAuthDialog(
    onDismiss: () -> Unit,
    onConfirm: (password: String, onlyLoggedIn: Boolean) -> Unit,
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
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                OutlinedTextField(
                    value = password,
                    onValueChange = { password = it },
                    modifier = Modifier.fillMaxWidth(),
                    label = { Text("加密密码（至少 8 位）") },
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                    singleLine = true,
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    RadioButton(selected = onlyLoggedIn, onClick = { onlyLoggedIn = true })
                    Spacer(Modifier.width(8.dp))
                    Text("仅导出当前已登录的网盘", style = MaterialTheme.typography.bodyMedium)
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    RadioButton(selected = !onlyLoggedIn, onClick = { onlyLoggedIn = false })
                    Spacer(Modifier.width(8.dp))
                    Text("导出全部绑定的网盘", style = MaterialTheme.typography.bodyMedium)
                }
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(password, onlyLoggedIn) },
                enabled = password.length >= 8,
            ) { Text("导出") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun MainAppBar(
    tab: MainTab,
    scrollBehavior: androidx.compose.material3.TopAppBarScrollBehavior? = null,
    onBookmarks: () -> Unit = {},
    onCollections: () -> Unit = {},
    onProviderConcurrency: () -> Unit = {},
    onNotifications: () -> Unit = {},
    unreadNotifications: Int = 0,
) {
    val title = if (tab == MainTab.Resolve) "云取" else tab.title
    val haptic = LocalHapticFeedback.current
    val animatedTitle: @Composable () -> Unit = {
        AnimatedContent(
            targetState = title,
            transitionSpec = {
                (fadeIn(effectsFast()) + slideInHorizontally(effectsFast()) { it / 10 })
                    .togetherWith(
                        fadeOut(effectsFast()) + slideOutHorizontally(effectsFast()) { -it / 10 }
                    )
            },
            label = "mainAppBarTitle",
        ) { text ->
            Text(
                text = text,
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.SemiBold,
            )
        }
    }
    val actions: @Composable RowScope.() -> Unit = {
        if (tab == MainTab.Resolve) {
            androidx.compose.material3.IconButton(onClick = {
                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onBookmarks()
            }) {
                Icon(Icons.Outlined.Bookmarks, contentDescription = "收藏网盘链接")
            }
            Spacer(Modifier.size(4.dp))
        }
        if (tab == MainTab.Download) {
            androidx.compose.material3.IconButton(onClick = {
                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onCollections()
            }) {
                Icon(
                    Icons.Outlined.Checklist,
                    contentDescription = "云取清单",
                )
            }
            Spacer(Modifier.size(4.dp))
            androidx.compose.material3.IconButton(onClick = {
                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onProviderConcurrency()
            }) {
                Icon(
                    Icons.Outlined.Tune,
                    contentDescription = "分网盘并发快捷调节",
                )
            }
            Spacer(Modifier.size(4.dp))
        }
        androidx.compose.material3.FilledTonalIconButton(onClick = {
            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
            onNotifications()
        }) {
            androidx.compose.material3.BadgedBox(
                badge = {
                    if (unreadNotifications > 0) androidx.compose.material3.Badge {
                        Text(if (unreadNotifications > 99) "99+" else unreadNotifications.toString())
                    }
                }
            ) {
                Icon(androidx.compose.material.icons.Icons.Outlined.Notifications, contentDescription = "社区通知")
            }
        }
        Spacer(Modifier.size(12.dp))
    }
    val seasonalSkin = com.yunget.app.ui.theme.LocalSeasonalSkin.current
    val isDarkSurface = MaterialTheme.colorScheme.background.luminance() < 0.5f
    if (seasonalSkin == com.yunget.app.ui.theme.SeasonalSkin.NEW_YEAR_DAY && LocalAppUiStyle.current != AppUiStyle.CLASSIC) {
        com.yunget.app.ui.theme.FestiveNewYearDayAppBar(
            title = title,
            showGreetingBadge = tab == MainTab.Resolve,
            isDark = isDarkSurface,
            actions = actions,
        )
    } else if (seasonalSkin == com.yunget.app.ui.theme.SeasonalSkin.NEW_YEAR && LocalAppUiStyle.current != AppUiStyle.CLASSIC) {
        com.yunget.app.ui.theme.FestiveNewYearAppBar(
            title = title,
            showGreetingBadge = tab == MainTab.Resolve,
            isDark = isDarkSurface,
            actions = actions,
        )
    } else if (LocalAppUiStyle.current == AppUiStyle.CLASSIC) {
        LargeTopAppBar(
            title = {
                Text(
                    text = title,
                    style = MaterialTheme.typography.headlineMedium,
                    fontWeight = FontWeight.SemiBold,
                )
            },
            actions = actions,
            scrollBehavior = scrollBehavior,
            colors = TopAppBarDefaults.topAppBarColors(
                containerColor = MaterialTheme.colorScheme.background,
                scrolledContainerColor = MaterialTheme.colorScheme.background,
            ),
        )
    } else {
        TopAppBar(
            title = animatedTitle,
            actions = actions,
            scrollBehavior = scrollBehavior,
            colors = TopAppBarDefaults.topAppBarColors(
                containerColor = MaterialTheme.colorScheme.background,
                scrolledContainerColor = MaterialTheme.colorScheme.background,
            ),
        )
    }
}

@Composable
internal fun MainBottomBar(currentTab: MainTab, onTabSelected: (MainTab) -> Unit) {
    if (LocalAppUiStyle.current == AppUiStyle.CLASSIC) {
        SharedBottomBar(currentTab, onTabSelected, true, spatialFast())
    } else {
        com.yunget.app.ui.theme.YunUiBottomBar(currentTab, onTabSelected, spatialFast())
    }
}

@Composable
internal fun MainNavigationRail(currentTab: MainTab, onTabSelected: (MainTab) -> Unit) {
    if (LocalAppUiStyle.current == AppUiStyle.CLASSIC) {
        SharedNavigationRail(currentTab, onTabSelected, true, spatialFast())
    } else {
        com.yunget.app.ui.theme.YunUiNavigationRail(currentTab, onTabSelected, spatialFast())
    }
}
