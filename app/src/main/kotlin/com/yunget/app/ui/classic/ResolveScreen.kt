package com.yunget.app.ui.classic

import com.yunget.app.ui.screens.*

import android.content.ClipboardManager
import android.content.Context
import android.os.Build
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Key
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import com.yunget.app.ui.components.HomeShortcutGrid
import com.yunget.app.ui.components.YunGetLoading
import com.yunget.app.ui.theme.effectsDefault
import com.yunget.app.ui.theme.effectsFast
import com.yunget.app.ui.theme.spatialDefault
import com.yunget.app.ui.theme.spatialFast
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBarScrollBehavior
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.yunget.app.data.network.ShareLinkParser
import com.yunget.app.data.network.SharePlatform
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.classic.DownloadLinkDialog
import com.yunget.app.ui.classic.ShareDetailScreen
import com.yunget.app.ui.viewmodel.BaiduCloudViewModel
import com.yunget.app.ui.viewmodel.BookmarkViewModel
import com.yunget.app.ui.viewmodel.C139CloudViewModel
import com.yunget.app.ui.viewmodel.GuangYaCloudViewModel
import com.yunget.app.ui.viewmodel.ILanzouCloudViewModel
import com.yunget.app.ui.viewmodel.LanzouCloudViewModel
import com.yunget.app.ui.viewmodel.Pan115CloudViewModel
import com.yunget.app.ui.viewmodel.Pan123CloudViewModel
import com.yunget.app.ui.viewmodel.QuarkCloudViewModel
import com.yunget.app.ui.viewmodel.ResolveUiState
import com.yunget.app.ui.viewmodel.ResolveViewModel
import com.yunget.app.ui.viewmodel.UCCoudViewModel
import com.yunget.app.ui.viewmodel.XunleiCloudViewModel
import com.yunget.app.ui.classic.VideoResultSection
import com.yunget.app.ui.scanner.rememberQrScanLauncher

/**
 * 解析页：输入分享链接与提取码 → 解析 → 展示分享详情 → 获取下载直链。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ResolveScreen(
    scrollBehavior: TopAppBarScrollBehavior,
    viewModel: ResolveViewModel,
    /** 夸克云盘浏览 ViewModel（分享文件转存目录选择用） */
    quarkCloudViewModel: QuarkCloudViewModel,
    /** 迅雷网盘云盘浏览 ViewModel（迅雷分享转存目录选择用） */
    xunleiCloudViewModel: XunleiCloudViewModel,
    /** 百度网盘云盘浏览 ViewModel（百度分享转存目录选择用） */
    baiduCloudViewModel: BaiduCloudViewModel,
    /** 139 网盘云盘浏览 ViewModel（139 分享转存目录选择用） */
    c139CloudViewModel: C139CloudViewModel,
    /** UC 网盘云盘浏览 ViewModel（UC 分享转存目录选择用） */
    ucCloudViewModel: UCCoudViewModel,
    /** 123 云盘浏览 ViewModel（123 分享转存目录选择用） */
    pan123CloudViewModel: Pan123CloudViewModel,
    /** 115 网盘浏览 ViewModel（115 分享转存目录选择用） */
    pan115CloudViewModel: Pan115CloudViewModel,
    /** 光鸭云盘浏览 ViewModel（光鸭分享转存目录选择用） */
    guangyaCloudViewModel: GuangYaCloudViewModel,
    /** 蓝奏云优享版浏览 ViewModel（转存目录选择用） */
    ilanzouCloudViewModel: ILanzouCloudViewModel,
    /** 蓝奏云浏览 ViewModel（转存目录选择用） */
    lanzouCloudViewModel: LanzouCloudViewModel,
    /** 收藏 ViewModel（主页快捷方式网格的数据源） */
    bookmarkViewModel: BookmarkViewModel,
    /** 点快捷方式网格的「管理」：切到收藏页 */
    onOpenBookmarks: () -> Unit,
    onOpenExternalWeb: (platform: String, url: String) -> Unit = { _, _ -> },
    modifier: Modifier = Modifier
) {
    val state = viewModel.uiState
    val downloadLink = viewModel.downloadLink
    val downloadError = viewModel.downloadError
    val context = LocalContext.current

    // 输入框状态提升到页面层：进入详情/文件夹再返回时不清空
    var link by rememberSaveable { mutableStateOf("") }
    var pwd by rememberSaveable { mutableStateOf("") }
    var pwdEdited by rememberSaveable { mutableStateOf(false) }

    // 剪贴板分享链接提示状态：待提示的剪贴板文本 + 已忽略的文本
    // 用 rememberSaveable：切换 Tab 后返回仍保留（避免「忽略后切页回来又弹」）
    var clipboardSuggestion by rememberSaveable { mutableStateOf<String?>(null) }
    var ignoredClipboard by rememberSaveable { mutableStateOf<String?>(null) }
    var history by remember { mutableStateOf(ResolveHistoryStore.load(context)) }

    // 检测函数：读取剪贴板，满足条件则设置提示（三重触发：组合时 / ON_RESUME / 剪贴板变化）
    // 网盘分享链接、普通 http(s) 直链均提示（后者粘贴后直接走多线程下载）
    val maybeSuggestClipboard: () -> Unit = {
        val text = if (com.yunget.app.ui.theme.ThemeController.clipboardSuggestEnabled) readClipboardSafely(context) else null
        if (text != null &&
            state is ResolveUiState.Idle &&
            text.isNotBlank() &&
            text != link &&
            text != ignoredClipboard &&
            (ShareLinkParser.parse(text) != null || com.yunget.app.data.network.C139KoulingParser.parse(text) != null || looksLikeDirectUrl(text))
        ) {
            clipboardSuggestion = text
        }
    }
    val latestMaybeSuggest by rememberUpdatedState(maybeSuggestClipboard)

    val lifecycleOwner = LocalLifecycleOwner.current
    val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
    DisposableEffect(lifecycleOwner, clipboard) {
        val handler = android.os.Handler(android.os.Looper.getMainLooper())
        // 剪贴板变化立即检测（前台最灵敏，复制即提示）
        val clipListener = ClipboardManager.OnPrimaryClipChangedListener {
            latestMaybeSuggest()
            // 部分 ROM 剪贴板内容写入有延迟，300ms 后重试一次
            handler.removeCallbacksAndMessages(null)
            handler.postDelayed({ latestMaybeSuggest() }, 300)
        }
        clipboard.addPrimaryClipChangedListener(clipListener)
        // 打开应用 / 从后台切回时检测
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) latestMaybeSuggest()
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        // 冷启动兜底：组合完成立即检测一次（避免 ON_RESUME 早于 observer 注册导致漏检）
        latestMaybeSuggest()
        onDispose {
            handler.removeCallbacksAndMessages(null)
            clipboard.removePrimaryClipChangedListener(clipListener)
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }

    // Android 11 及以下：轻量轮询兜底（2s 一次）。
    // 部分 ROM（如 vivo）剪贴板监听不触发时仍能识别；Android 12+ 读剪贴板会弹系统提示，不轮询。
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) {
        LaunchedEffect(Unit) {
            while (true) {
                kotlinx.coroutines.delay(2000)
                latestMaybeSuggest()
            }
        }
    }

    // 链接变化时自动匹配提取码（用户未手动输入时）
    LaunchedEffect(link) {
        if (!pwdEdited && pwd.isEmpty()) {
            extractPwdFromText(link)?.let { pwd = it }
        }
    }

    // 下载错误提示
    LaunchedEffect(downloadError) {
        downloadError?.let {
            SnackbarController.show(it)
            viewModel.consumeDownloadError()
        }
    }

    Box(modifier = modifier.fillMaxSize()) {
        // 状态切换过渡：输入态/加载/详情/错误之间平滑淡入淡出 + 轻微位移
        AnimatedContent(
            targetState = state,
            transitionSpec = {
                (fadeIn(effectsDefault()) + slideInVertically(spatialDefault()) { it / 20 })
                    .togetherWith(fadeOut(effectsFast()))
            },
            label = "resolveState"
        ) { s ->
            when (s) {
                is ResolveUiState.Detail -> ShareDetailScreen(
            session = s.session,
            files = s.files,
            viewModel = viewModel,
            quarkCloudViewModel = quarkCloudViewModel,
            xunleiCloudViewModel = xunleiCloudViewModel,
            baiduCloudViewModel = baiduCloudViewModel,
            c139CloudViewModel = c139CloudViewModel,
            ucCloudViewModel = ucCloudViewModel,
            pan123CloudViewModel = pan123CloudViewModel,
            pan115CloudViewModel = pan115CloudViewModel,
            guangYaCloudViewModel = guangyaCloudViewModel,
            scrollBehavior = scrollBehavior,
                    // 顶部左上角返回：退出文件页回到输入页（输入框内容保留）
                    onExit = { viewModel.backToInput() },
                    // 列表「返回上一级」：子目录回上级，根目录回输入页
                    onBack = { viewModel.navigateBack() }
                )
                is ResolveUiState.Loading -> LoadingContent()
                is ResolveUiState.Video -> VideoResultSection(
                    result = s.result,
                    modifier = Modifier.fillMaxSize(),
                    onDownloadMedia = { media -> viewModel.downloadVideoMedia(media) },
                    onDownloadAudio = { viewModel.downloadVideoAudio(it) },
                    onDownloadSelected = { viewModel.downloadVideoMedias(it) },
                    onBack = { viewModel.backToInput() },
                    onDownloadAll = { viewModel.downloadAllVideoMedia() },
                )

                is ResolveUiState.OpenWeb -> {
                    androidx.activity.compose.BackHandler { viewModel.backToInput() }
                    Column(
                        modifier = Modifier.fillMaxSize().padding(24.dp),
                        verticalArrangement = Arrangement.Center,
                    ) {
                        Text(s.title, style = MaterialTheme.typography.headlineSmall)
                        Text(
                            "该网盘使用应用内官方网页连接器。登录后可浏览文件，网页触发的下载会交给云取。",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(top = 10.dp, bottom = 20.dp),
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            Button(onClick = { onOpenExternalWeb(s.platform, s.url) }) {
                                Text("打开应用内网页")
                            }
                            androidx.compose.material3.OutlinedButton(onClick = { viewModel.backToInput() }) {
                                Text("返回解析输入")
                            }
                        }
                    }
                }

                else -> ResolveInputContent(
                    onResolve = { input, password ->
                        ResolveHistoryStore.record(context, input, password)
                        history = ResolveHistoryStore.load(context)
                        viewModel.startResolve(input, password)
                    },
                    scrollBehavior = scrollBehavior,
                    state = s,
                    link = link,
                    onLinkChange = { link = it },
                    pwd = pwd,
                    onPwdChange = {
                        pwd = it
                        pwdEdited = true
                    },
                    onClearLink = {
                        link = ""
                        pwd = ""
                        pwdEdited = false
                    },
                    onClearPwd = { pwd = "" },
                    shortcuts = {
                        HomeShortcutGrid(
                            viewModel = bookmarkViewModel, onManage = onOpenBookmarks,
                            onOpen = { bookmark ->
                                link = bookmark.link; pwd = bookmark.pwd; pwdEdited = true
                                ResolveHistoryStore.record(context, bookmark.link, bookmark.pwd)
                                history = ResolveHistoryStore.load(context)
                                viewModel.startResolve(bookmark.link, bookmark.pwd)
                            },
                        )
                    },
                    historySection = {
                        val historyPref = remember(context) { com.yunget.app.data.prefs.SettingsRepository(context) }
                        var showHistory by remember { mutableStateOf(historyPref.showHomeResolveHistory) }
                        DisposableEffect(context) {
                            val prefs = context.applicationContext.getSharedPreferences("yunget_settings", android.content.Context.MODE_PRIVATE)
                            val listener = android.content.SharedPreferences.OnSharedPreferenceChangeListener { _, key ->
                                if (key == "show_home_resolve_history") {
                                    showHistory = historyPref.showHomeResolveHistory
                                }
                            }
                            prefs.registerOnSharedPreferenceChangeListener(listener)
                            showHistory = historyPref.showHomeResolveHistory
                            onDispose { prefs.unregisterOnSharedPreferenceChangeListener(listener) }
                        }
                        if (showHistory) {
                            ResolveHistorySection(
                                history = history,
                                onSelect = { item ->
                                    link = item.link
                                    pwd = item.pwd
                                    pwdEdited = true
                                },
                                onClear = {
                                    ResolveHistoryStore.clear(context)
                                    history = emptyList()
                                },
                                onRemove = { item ->
                                    ResolveHistoryStore.remove(context, item.link)
                                    history = ResolveHistoryStore.load(context)
                                },
                            )
                        }
                    },
                )
            }
        }

        // 剪贴板分享链接提示卡片（仅输入页、有待提示内容时显示，带弹出动画）
        // animatedSuggestion 保留最后提示内容，保证退出动画期间卡片不消失
        var animatedSuggestion by remember { mutableStateOf<String?>(null) }
        LaunchedEffect(com.yunget.app.ui.theme.ThemeController.clipboardSuggestEnabled) {
        if (!com.yunget.app.ui.theme.ThemeController.clipboardSuggestEnabled) clipboardSuggestion = null
    }
    LaunchedEffect(clipboardSuggestion) {
            clipboardSuggestion?.let { animatedSuggestion = it }
        }
        AnimatedVisibility(
            visible = state is ResolveUiState.Idle && clipboardSuggestion != null,
            enter = fadeIn(effectsDefault()) +
                slideInVertically(spatialDefault()) { -it / 2 } +
                scaleIn(spatialDefault()),
            exit = fadeOut(effectsFast()) +
                slideOutVertically(spatialFast()) { -it / 2 } +
                scaleOut(spatialFast()),
            modifier = Modifier
                .align(Alignment.TopCenter)
                .fillMaxWidth()
                .padding(16.dp)
        ) {
            animatedSuggestion?.let { suggestion ->
                val parsed = ShareLinkParser.parse(suggestion)
                val command = com.yunget.app.data.network.C139KoulingParser.parse(suggestion)
                ClipboardSuggestCard(
                    platformName = parsed?.platform?.let { platformLabel(it) } ?: if (command != null) "139 网盘口令" else "下载",
                    isDirectLink = parsed == null && command == null,
                    onPaste = {
                        val resolvedPwd = parsed?.pwd ?: command?.password
                        link = suggestion
                        pwd = resolvedPwd.orEmpty()
                        pwdEdited = true
                        clipboardSuggestion = null
                        ResolveHistoryStore.record(context, suggestion, pwd)
                        history = ResolveHistoryStore.load(context)
                        // 网盘链接 → 解析；非网盘直链 → ViewModel 内部自动转为多线程下载
                        viewModel.startResolve(suggestion, resolvedPwd)
                    },
                    onDismiss = {
                        ignoredClipboard = suggestion
                        clipboardSuggestion = null
                    }
                )
            }
        }
    }

    // 获取下载直链加载弹窗（转存/取链需要时间，避免无反馈）
    if (viewModel.isFetchingDownloadLink) {
        AlertDialog(
            onDismissRequest = { viewModel.cancelFetchDownloadLink() },
            dismissButton = {
                TextButton(onClick = { viewModel.cancelFetchDownloadLink() }) {
                    Text("取消")
                }
            },
            confirmButton = {},
            title = { Text("获取下载链接") },
            text = {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    YunGetLoading(modifier = Modifier.size(24.dp))
                    Spacer(modifier = Modifier.width(12.dp))
                    Text(
                        text = "正在获取下载链接，请稍候…",
                        style = MaterialTheme.typography.bodyMedium
                    )
                }
            }
        )
    }

    // 下载直链弹窗（支持下载前自定义文件名）
    downloadLink?.let { link ->
        DownloadLinkDialog(
            link = link,
            onDownload = { viewModel.startDownload(link) },
            onDownloadWithName = { customName -> viewModel.startDownload(link.copy(filename = customName)) },
            onDismiss = { viewModel.dismissDownloadDialog() }
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun ResolveInputContent(
    onResolve: (String, String) -> Unit,
    scrollBehavior: TopAppBarScrollBehavior,
    state: ResolveUiState,
    link: String,
    onLinkChange: (String) -> Unit,
    pwd: String,
    onPwdChange: (String) -> Unit,
    onClearLink: () -> Unit,
    onClearPwd: () -> Unit,
    shortcuts: @Composable () -> Unit = {},
    historySection: @Composable () -> Unit = {},
) {
    val isLoading = state is ResolveUiState.Loading
    val context = LocalContext.current
    var showPassword by rememberSaveable { mutableStateOf(pwd.isNotBlank()) }
    var multiLineCandidates by rememberSaveable { mutableStateOf<List<String>>(emptyList()) }
    LaunchedEffect(pwd) {
        if (pwd.isNotBlank()) showPassword = true
    }
    val passwordRotation by animateFloatAsState(
        targetValue = if (showPassword) 180f else 0f,
        animationSpec = spatialFast(),
        label = "classicResolvePasswordArrow",
    )
    fun applyExtractedText(text: String) {
        onLinkChange(text)
        val extracted = extractPwdFromText(text)
        if (!extracted.isNullOrBlank()) {
            onPwdChange(extracted)
            showPassword = true
        }
    }
    val autoResolvePref = remember(context) { com.yunget.app.data.prefs.SettingsRepository(context) }
    val pasteLink = {
        val raw = readClipboardSafely(context)?.trim().orEmpty()
        if (raw.isBlank()) {
            SnackbarController.show("剪贴板为空")
        } else {
            val candidates = extractMultiLineLinkCandidates(raw)
            val target = if (candidates.size > 1) {
                multiLineCandidates = candidates
                SnackbarController.show("检测到 ${candidates.size} 条链接，已提取第 1 条，可在下方切换")
                candidates.first()
            } else {
                multiLineCandidates = emptyList()
                raw
            }
            applyExtractedText(target)
            if (autoResolvePref.autoResolveOnPaste) {
                val p = extractPwdFromText(target) ?: pwd
                onResolve(target, p)
            }
        }
    }
    val launchQrScanner = rememberQrScanLauncher { text ->
        multiLineCandidates = emptyList()
        applyExtractedText(text)
        com.yunget.app.data.analytics.AnonymousAnalytics.track(
            "qr_scan_success",
            mapOf("kind" to if (ShareLinkParser.parse(text) != null) "share" else "other"),
        )
        if (autoResolvePref.autoResolveOnPaste) {
            val p = extractPwdFromText(text) ?: pwd
            onResolve(text, p)
        } else {
            SnackbarController.show("已识别二维码内容，确认后即可解析")
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .nestedScroll(scrollBehavior.nestedScrollConnection)
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        Text(
            text = "粘贴分享链接，一键解析分享内容",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )

        OutlinedTextField(
            value = link,
            onValueChange = {
                if (it.isBlank()) multiLineCandidates = emptyList()
                onLinkChange(it)
            },
            modifier = Modifier.fillMaxWidth(),
            placeholder = { Text("例如：https://pan.quark.cn/s/xxxx") },
            leadingIcon = { Icon(Icons.Outlined.Link, contentDescription = null) },
            trailingIcon = {
                if (link.isNotEmpty()) {
                    IconButton(onClick = {
                        multiLineCandidates = emptyList()
                        onClearLink()
                    }) {
                        Icon(Icons.Filled.Close, contentDescription = "清空链接")
                    }
                }
            },
            minLines = 3,
            maxLines = 6,
            shape = MaterialTheme.shapes.large
        )

        if (multiLineCandidates.size > 1) {
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "检测到 ${multiLineCandidates.size} 条链接，点击切换：",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.primary,
                    )
                    TextButton(
                        onClick = { multiLineCandidates = emptyList() },
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                    ) {
                        Text("收起", style = MaterialTheme.typography.labelSmall)
                    }
                }
                Row(
                    modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    multiLineCandidates.forEachIndexed { idx, candidate ->
                        FilterChip(
                            selected = link == candidate,
                            onClick = { applyExtractedText(candidate) },
                            label = {
                                Text(
                                    text = "${idx + 1}. ${candidate.take(28)}",
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            },
                        )
                    }
                }
            }
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            FilledTonalButton(
                onClick = pasteLink,
                modifier = Modifier.weight(1f).heightIn(min = 44.dp),
                shape = RoundedCornerShape(12.dp),
                contentPadding = PaddingValues(horizontal = 10.dp),
            ) {
                Icon(Icons.Outlined.ContentPaste, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(4.dp))
                Text("粘贴", maxLines = 1, softWrap = false)
            }
            FilledTonalButton(
                onClick = launchQrScanner,
                modifier = Modifier.weight(1f).heightIn(min = 44.dp),
                shape = RoundedCornerShape(12.dp),
                contentPadding = PaddingValues(horizontal = 10.dp),
            ) {
                Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(4.dp))
                Text("扫码", maxLines = 1, softWrap = false)
            }
            val hasPwd = pwd.isNotBlank()
            FilledTonalButton(
                onClick = { showPassword = !showPassword },
                modifier = Modifier.heightIn(min = 44.dp).widthIn(max = 112.dp),
                shape = RoundedCornerShape(12.dp),
                contentPadding = PaddingValues(horizontal = 12.dp),
                colors = if (hasPwd) {
                    ButtonDefaults.filledTonalButtonColors(
                        containerColor = MaterialTheme.colorScheme.primaryContainer,
                        contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
                    )
                } else {
                    ButtonDefaults.filledTonalButtonColors(
                        containerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
                        contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                },
            ) {
                Icon(Icons.Outlined.Key, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(4.dp))
                Text(
                    text = if (hasPwd) "码:$pwd" else "提取码",
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false),
                )
                Spacer(Modifier.width(2.dp))
                Icon(
                    Icons.Outlined.KeyboardArrowDown,
                    contentDescription = if (showPassword) "收起提取码" else "展开提取码",
                    modifier = Modifier.size(18.dp).graphicsLayer { rotationZ = passwordRotation },
                )
            }
        }

        AnimatedVisibility(
            visible = showPassword,
            enter = fadeIn(effectsDefault()) + expandVertically(spatialDefault()),
            exit = fadeOut(effectsFast()) + shrinkVertically(spatialFast()),
        ) {
            OutlinedTextField(
                value = pwd,
                onValueChange = onPwdChange,
                modifier = Modifier.fillMaxWidth(),
                label = { Text("提取码（可选）") },
                placeholder = { Text("自动识别或手动输入") },
                trailingIcon = {
                    if (pwd.isNotEmpty()) {
                        IconButton(onClick = onClearPwd) {
                            Icon(Icons.Filled.Close, contentDescription = "清空提取码")
                        }
                    }
                },
                singleLine = true,
                shape = MaterialTheme.shapes.large
            )
        }

        // 按钮文案随链接类型变化：网盘分享链接→「开始解析」；普通直链→「开始下载」
        val isDirect = ShareLinkParser.parse(link) == null && looksLikeDirectUrl(link)
        Button(
            onClick = { onResolve(link, pwd) },
            modifier = Modifier
                .fillMaxWidth()
                .height(48.dp),
            enabled = link.isNotBlank() && !isLoading
        ) {
            if (isLoading) {
                YunGetLoading(modifier = Modifier.size(18.dp))
                Spacer(modifier = Modifier.width(8.dp))
                Text("解析中…")
            } else {
                Text(if (isDirect) "开始下载" else "开始解析")
            }
        }

        if (state is ResolveUiState.Error) {
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(
                    containerColor = MaterialTheme.colorScheme.errorContainer
                )
            ) {
                Row(
                    modifier = Modifier.padding(12.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Icon(
                        imageVector = Icons.Outlined.ErrorOutline,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onErrorContainer
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    Text(
                        text = state.message,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onErrorContainer
                    )
                }
            }
        }

        // 主页快捷方式：已固定到主页的收藏，点一下直接解析。
        // 放在输入区最后一个子项（错误卡片之后）—— 它是「快速入口」，
        // 不该挤在输入框与解析按钮之间打断主流程。
        shortcuts()
        historySection()
    }
}

@Composable
private fun LoadingContent() {
    Box(
        modifier = Modifier.fillMaxSize(),
        contentAlignment = Alignment.Center
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            YunGetLoading(modifier = Modifier.size(28.dp))
            Spacer(modifier = Modifier.height(12.dp))
            Text(
                text = "加载中…",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
    }
}

/** 安全读取剪贴板最新文本；失败返回 null（部分 ROM 可能限制剪贴板访问） */
private fun readClipboardSafely(context: Context): String? = runCatching {
    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
    cm.primaryClip
        ?.takeIf { it.itemCount > 0 }
        ?.getItemAt(0)
        ?.coerceToText(context)
        ?.toString()
}.getOrNull()

/** 平台名称（提示卡片展示） */
private fun platformLabel(platform: SharePlatform): String = when (platform) {
    SharePlatform.QUARK -> "夸克网盘"
    SharePlatform.UC -> "UC 网盘"
    SharePlatform.XUNLEI -> "迅雷网盘"
    SharePlatform.BAIDU -> "百度网盘"
    SharePlatform.C139 -> "139 网盘"
    SharePlatform.PAN123 -> "123云盘"
    SharePlatform.PAN115 -> "115网盘"
    SharePlatform.GUANGYA -> "光鸭云盘"
    SharePlatform.ILANZOU -> "蓝奏云优享版"
    SharePlatform.LANZOU -> "蓝奏云"
    SharePlatform.FEIJIPAN -> "小飞机网盘"
    SharePlatform.CTFILE -> "城通网盘"
    SharePlatform.GITHUB -> "GitHub"
}

/**
 * 是否看上去是一个可直接下载的普通 http(s) 链接。
 * 仅用于剪贴板提示判定；真正的分流在 ResolveViewModel.startResolve 里做。
 */
private fun looksLikeDirectUrl(text: String): Boolean {
    val url = Regex("""https?://[^\s]+""").find(text.trim())?.value ?: return false
    return url.length > "https://".length
}

/** 剪贴板分享链接提示卡片：检测到分享链接/直链时，询问是否粘贴处理 */
@Composable
private fun ClipboardSuggestCard(
    platformName: String,
    onPaste: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    /** true = 非网盘普通直链（粘贴后直接多线程下载，不做解析） */
    isDirectLink: Boolean = false
) {
    Card(
        modifier = modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.large,
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.primaryContainer
        )
    ) {
        Column(modifier = Modifier.padding(14.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(
                    imageVector = Icons.Outlined.Link,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onPrimaryContainer
                )
                Spacer(modifier = Modifier.width(10.dp))
                Column {
                    Text(
                        text = if (isDirectLink) "检测到下载链接" else "检测到 $platformName 分享链接",
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = androidx.compose.ui.text.font.FontWeight.Medium,
                        color = MaterialTheme.colorScheme.onPrimaryContainer
                    )
                    Text(
                        text = if (isDirectLink) "是否用多线程下载器直接下载？" else "是否粘贴到解析框并开始解析？",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onPrimaryContainer
                    )
                }
            }
            Spacer(modifier = Modifier.height(6.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.End,
                verticalAlignment = Alignment.CenterVertically
            ) {
                TextButton(onClick = onDismiss) {
                    Text("忽略", color = MaterialTheme.colorScheme.onPrimaryContainer)
                }
                Spacer(modifier = Modifier.width(4.dp))
                Button(
                    onClick = onPaste,
                    colors = androidx.compose.material3.ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.primary,
                        contentColor = MaterialTheme.colorScheme.onPrimary
                    )
                ) {
                    Text("粘贴并解析")
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun ClassicResolvePreview() {
    ResolveInputContent(
        onResolve = { _, _ -> }, scrollBehavior = androidx.compose.material3.TopAppBarDefaults.pinnedScrollBehavior(),
        state = ResolveUiState.Idle, link = "https://pan.quark.cn/s/preview", onLinkChange = {},
        pwd = "", onPwdChange = {}, onClearLink = {}, onClearPwd = {},
    )
}
