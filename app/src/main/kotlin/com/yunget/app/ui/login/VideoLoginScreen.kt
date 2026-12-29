package com.yunget.app.ui.login

import android.content.ClipboardManager
import android.content.Context
import android.graphics.Bitmap
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.WebChromeClient
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import com.yunget.app.data.account.VideoAccountStore
import com.yunget.app.data.network.video.VideoPlatform
import com.yunget.app.data.network.video.alignClientHintsWith
import com.yunget.app.ui.SnackbarController
import kotlinx.coroutines.launch

/**
 * 视频与社区解析平台登录 / Cookie 配置页（支持抖音、小红书、哔哩哔哩、Pixiv、快手、微博、AcFun）。
 *
 * - 除 Pixiv（`manualCookieOnly = true`，受 reCAPTCHA Enterprise 限制）外，全部提供「网页登录」+「手动粘贴 Cookie」双模式；
 * - 小红书按 [VideoPlatform.loginViewportWidth] 自动注入桌面 viewport（1280px），解决窄屏裁切确认按钮问题；
 * - 保存时自动调用对应解析器的 `validateCookie` 校验登录态（B站自动带出昵称，小红书/Pixiv 行为探测拦住游客态 Cookie），
 *   网络不通或无强校验的平台提供明确提示并允许保存。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun VideoLoginScreen(
    platform: VideoPlatform,
    initialAddNew: Boolean = false,
    onBack: () -> Unit,
    onSaved: () -> Unit,
    modifier: Modifier = Modifier,
) {
    BackHandler { onBack() }

    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val loginUrl = remember(platform) { VideoAccountStore.webLoginUrl(platform) }
    val supportsWebLogin = loginUrl.isNotBlank() && !platform.manualCookieOnly
    val existingAccounts = remember(platform) { VideoAccountStore.loadAll(context, platform) }

    // 0 = 网页登录，1 = 手动粘贴 Cookie
    var mode by remember(platform) { mutableIntStateOf(if (supportsWebLogin) 0 else 1) }
    var addAsNew by remember(platform, initialAddNew) { mutableStateOf(initialAddNew && existingAccounts.isNotEmpty()) }
    var cookieInput by remember(platform) { mutableStateOf("") }
    var remarkInput by remember(platform) { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var errorMsg by remember { mutableStateOf<String?>(null) }
    var allowForceSave by remember { mutableStateOf(false) }
    var webProgress by remember { mutableIntStateOf(0) }
    var webViewRef by remember { mutableStateOf<WebView?>(null) }

    fun persistCookie(rawCookie: String, nick: String) {
        VideoAccountStore.saveCookie(
            context = context,
            platform = platform,
            cookie = rawCookie,
            nickname = nick,
            remark = remarkInput,
            addNew = addAsNew,
            makePrimary = true,
        )
        val label = nick.ifBlank { platform.displayName }
        SnackbarController.show("已保存 $label 登录态")
        onSaved()
    }

    fun submitCookie(rawCookie: String, skipValidation: Boolean = false) {
        val clean = VideoAccountStore.normalizeCookie(rawCookie)
        if (clean.isBlank()) {
            errorMsg = "未检测到可用 Cookie，请先完成登录或粘贴完整 Cookie"
            return
        }
        if (skipValidation) {
            persistCookie(clean, "")
            return
        }
        busy = true
        errorMsg = null
        allowForceSave = false
        scope.launch {
            val (valid, nick) = VideoAccountStore.validateCookie(platform, clean)
            busy = false
            if (valid) {
                persistCookie(clean, nick)
            } else {
                errorMsg = "未通过 ${platform.displayName} 登录态校验（可能仍是游客态或 Cookie 已失效）。确认已登录后可点「仍然保存」强行写入。"
                allowForceSave = true
            }
        }
    }

    fun extractFromWebViewAndSave() {
        val cm = CookieManager.getInstance()
        cm.flush()
        val urls = buildList {
            webViewRef?.url?.takeIf { it.startsWith("http") }?.let { add(it) }
            addAll(VideoAccountStore.cookieOrigins(platform))
        }.distinct()
        val rawCookies = urls.map { runCatching { cm.getCookie(it) }.getOrNull() }.toTypedArray()
        val merged = VideoAccountStore.mergeCookies(*rawCookies)
        if (merged.isBlank()) {
            errorMsg = "尚未读取到 ${platform.displayName} 的网页 Cookie，请先在下方页面完成登录"
            SnackbarController.show("未检测到登录 Cookie，请先完成登录")
            return
        }
        submitCookie(merged, skipValidation = false)
    }

    Scaffold(
        modifier = modifier.fillMaxSize(),
        topBar = {
            TopAppBar(
                title = { Text("${platform.displayName}登录与 Cookie") },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    if (mode == 0 && supportsWebLogin) {
                        IconButton(onClick = { webViewRef?.reload() }) {
                            Icon(Icons.Outlined.Refresh, contentDescription = "刷新网页")
                        }
                    }
                },
            )
        },
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding),
        ) {
            if (supportsWebLogin) {
                SingleChoiceSegmentedButtonRow(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 8.dp),
                ) {
                    SegmentedButton(
                        selected = mode == 0,
                        onClick = {
                            mode = 0
                            errorMsg = null
                            allowForceSave = false
                        },
                        shape = SegmentedButtonDefaults.itemShape(index = 0, count = 2),
                    ) { Text("网页登录") }
                    SegmentedButton(
                        selected = mode == 1,
                        onClick = {
                            mode = 1
                            errorMsg = null
                            allowForceSave = false
                        },
                        shape = SegmentedButtonDefaults.itemShape(index = 1, count = 2),
                    ) { Text("手动粘贴 Cookie") }
                }
            }

            if (mode == 0 && supportsWebLogin) {
                if (webProgress in 1..99) {
                    LinearProgressIndicator(
                        progress = { webProgress / 100f },
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                if (!errorMsg.isNullOrBlank()) {
                    Card(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 6.dp),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer),
                    ) {
                        Column(
                            modifier = Modifier.padding(10.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Text(
                                text = errorMsg!!,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onErrorContainer,
                            )
                            if (allowForceSave) {
                                OutlinedButton(
                                    enabled = !busy,
                                    onClick = {
                                        val cm = CookieManager.getInstance()
                                        val urls = buildList {
                                            webViewRef?.url?.takeIf { it.startsWith("http") }?.let { add(it) }
                                            addAll(VideoAccountStore.cookieOrigins(platform))
                                        }.distinct()
                                        val merged = VideoAccountStore.mergeCookies(
                                            *urls.map { runCatching { cm.getCookie(it) }.getOrNull() }.toTypedArray()
                                        )
                                        if (merged.isNotBlank()) {
                                            submitCookie(merged, skipValidation = true)
                                        }
                                    },
                                ) { Text("仍然保存") }
                            }
                        }
                    }
                }
                AndroidView(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth(),
                    factory = { ctx ->
                        WebView(ctx).apply {
                            layoutParams = ViewGroup.LayoutParams(
                                ViewGroup.LayoutParams.MATCH_PARENT,
                                ViewGroup.LayoutParams.MATCH_PARENT,
                            )
                            settings.javaScriptEnabled = true
                            settings.domStorageEnabled = true
                            settings.databaseEnabled = true
                            settings.useWideViewPort = true
                            settings.loadWithOverviewMode = true
                            settings.setSupportZoom(true)
                            settings.builtInZoomControls = true
                            settings.displayZoomControls = false
                            setOnTouchListener { v, event ->
                                when (event.actionMasked) {
                                    android.view.MotionEvent.ACTION_DOWN,
                                    android.view.MotionEvent.ACTION_MOVE ->
                                        v.parent?.requestDisallowInterceptTouchEvent(true)
                                    android.view.MotionEvent.ACTION_UP,
                                    android.view.MotionEvent.ACTION_CANCEL ->
                                        v.parent?.requestDisallowInterceptTouchEvent(false)
                                }
                                false
                            }
                            settings.mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
                            settings.userAgentString = platform.loginUserAgent
                            settings.alignClientHintsWith(platform.loginUserAgent)
                            val cm = CookieManager.getInstance()
                            cm.setAcceptCookie(true)
                            cm.setAcceptThirdPartyCookies(this, true)
                            webChromeClient = object : WebChromeClient() {
                                override fun onProgressChanged(view: WebView?, newProgress: Int) {
                                    webProgress = newProgress
                                }
                            }
                            webViewClient = object : WebViewClient() {
                                override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                                    super.onPageStarted(view, url, favicon)
                                }

                                override fun onPageFinished(view: WebView?, url: String?) {
                                    super.onPageFinished(view, url)
                                    val vw = platform.loginViewportWidth
                                    if (vw != null && view != null) {
                                        view.evaluateJavascript(
                                            "(function(){var m=document.querySelector('meta[name=viewport]');" +
                                                "if(!m){m=document.createElement('meta');m.name='viewport';document.head.appendChild(m);}" +
                                                "m.content='width=$vw, minimum-scale=0.25, maximum-scale=3.0, user-scalable=yes';})();",
                                            null,
                                        )
                                    }
                                }
                            }
                            webViewRef = this
                            loadUrl(loginUrl)
                        }
                    },
                )
                Card(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(12.dp),
                    colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
                ) {
                    Column(
                        modifier = Modifier.padding(12.dp),
                    ) {
                        Button(
                            modifier = Modifier.fillMaxWidth(),
                            enabled = !busy,
                            onClick = { extractFromWebViewAndSave() },
                        ) {
                            if (busy) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(16.dp),
                                    strokeWidth = 2.dp,
                                    color = MaterialTheme.colorScheme.onPrimary,
                                )
                                Spacer(Modifier.width(8.dp))
                                Text("校验中…")
                            } else {
                                Icon(Icons.Outlined.Check, contentDescription = null, modifier = Modifier.size(18.dp))
                                Spacer(Modifier.width(6.dp))
                                Text("提取并保存 Cookie")
                            }
                        }
                    }
                }
            } else {
                Column(
                    modifier = Modifier
                        .weight(1f)
                        .verticalScroll(rememberScrollState())
                        .padding(16.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Card(
                        modifier = Modifier.fillMaxWidth(),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.secondaryContainer),
                    ) {
                        Column(
                            modifier = Modifier.padding(14.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Text(
                                text = "${platform.displayName} Cookie 说明",
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.SemiBold,
                                color = MaterialTheme.colorScheme.onSecondaryContainer,
                            )
                            Text(
                                text = VideoAccountStore.loginGuide(platform),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSecondaryContainer,
                            )
                        }
                    }

                    OutlinedTextField(
                        value = cookieInput,
                        onValueChange = {
                            cookieInput = it
                            errorMsg = null
                            allowForceSave = false
                        },
                        modifier = Modifier.fillMaxWidth(),
                        minLines = 4,
                        maxLines = 8,
                        enabled = !busy,
                        label = { Text("${platform.displayName} Cookie") },
                        placeholder = { Text(VideoAccountStore.cookiePlaceholder(platform)) },
                    )

                    OutlinedButton(
                        enabled = !busy,
                        onClick = {
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                            val clip = cm?.primaryClip?.getItemAt(0)?.coerceToText(context)?.toString()?.trim().orEmpty()
                            if (clip.isNotBlank()) {
                                cookieInput = clip
                                errorMsg = null
                                allowForceSave = false
                            } else {
                                SnackbarController.show("剪贴板为空")
                            }
                        },
                    ) {
                        Icon(Icons.Outlined.ContentPaste, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("从剪贴板粘贴 Cookie")
                    }

                    OutlinedTextField(
                        value = remarkInput,
                        onValueChange = { remarkInput = it.take(40) },
                        modifier = Modifier.fillMaxWidth(),
                        singleLine = true,
                        enabled = !busy,
                        label = { Text("账号备注（可选）") },
                        placeholder = { Text("例如：大号 / 备用号") },
                    )

                    if (existingAccounts.isNotEmpty()) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text("保存为新增账号", style = MaterialTheme.typography.bodyMedium)
                                Text(
                                    text = if (addAsNew) "保留已有账号，追加一条新记录并设为主账号" else "覆盖当前主账号的 Cookie",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            Switch(checked = addAsNew, onCheckedChange = { addAsNew = it })
                        }
                    }

                    if (!errorMsg.isNullOrBlank()) {
                        Text(
                            text = errorMsg!!,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error,
                        )
                    }

                    Spacer(Modifier.height(4.dp))
                    Button(
                        modifier = Modifier.fillMaxWidth(),
                        enabled = !busy && cookieInput.isNotBlank(),
                        onClick = { submitCookie(cookieInput, skipValidation = false) },
                    ) {
                        if (busy) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(16.dp),
                                strokeWidth = 2.dp,
                                color = MaterialTheme.colorScheme.onPrimary,
                            )
                            Spacer(Modifier.width(8.dp))
                            Text("正在校验并保存…")
                        } else {
                            Text("校验并保存")
                        }
                    }
                    if (allowForceSave) {
                        OutlinedButton(
                            modifier = Modifier.fillMaxWidth(),
                            enabled = !busy && cookieInput.isNotBlank(),
                            onClick = { submitCookie(cookieInput, skipValidation = true) },
                        ) {
                            Text("跳过校验仍然保存")
                        }
                    }
                }
            }
        }
    }
}
