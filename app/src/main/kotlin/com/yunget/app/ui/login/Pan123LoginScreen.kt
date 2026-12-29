/*
 * YunGet (云取) - A network drive share-link parser and high-speed downloader for Android.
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

package com.yunget.app.ui.login

import android.graphics.Bitmap
import android.view.ViewGroup
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.SnackbarHost
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.rememberGlobalSnackbarHostState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import com.yunget.app.data.network.Pan123Constants
import com.yunget.app.ui.components.LoginMultiAccountCard
import com.yunget.app.ui.viewmodel.Pan123AccountViewModel
import com.yunget.app.ui.components.YunGetLoading
import kotlin.coroutines.resume
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar

/**
 * 123 云盘登录页（网页登录方案，与夸克/百度等一致）：
 * - WebView 打开官网个人盘主页 [Pan123Constants.WEB_LOGIN_URL]，由用户手动登录（验证码/扫码由官网处理）；
 * - 登录成功后网页 SPA 会把 Bearer JWT 写入当前域 localStorage，键名 authorToken（旧账号密码登录的 data.token 同源同形）；
 * - 右上角「保存」/自动登录检测均从 localStorage 提取该值，经 user/info 接口校验后落库。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Pan123LoginScreen(
    viewModel: Pan123AccountViewModel,
    onBack: () -> Unit,
    onSaved: () -> Unit,
    addNew: Boolean = false,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    LaunchedEffect(addNew) { viewModel.changeLoginMode(addNew) }
    val allAccounts by viewModel.allAccounts.collectAsState()
    val existingCount = allAccounts.size
    var isSaving by remember { mutableStateOf(false) }
    var isLoading by remember { mutableStateOf(true) }
    // 0 = 网页登录，1 = 账号密码直登（兼容旧版 Android / 平板 WebView 白屏与渲染进程崩溃）
    var loginTab by remember { mutableIntStateOf(0) }
    var webRenderCrashed by remember { mutableStateOf(false) }
    var webPageBlank by remember { mutableStateOf(false) }
    var accountInput by remember { mutableStateOf("") }
    var passwordInput by remember { mutableStateOf("") }
    var passwordVisible by remember { mutableStateOf(false) }

    // 手动输入 Token 弹窗状态
    var showTokenDialog by remember { mutableStateOf(false) }
    var tokenInput by remember { mutableStateOf("") }
    var isSavingManual by remember { mutableStateOf(false) }

    // 登录教程弹窗：进入页面即展示一次
    var showTutorial by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { showTutorial = true }

    val webView = remember {
        WebView(context).apply {
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true   // 123 云盘把登录态（authorToken）存在 localStorage，必须开启
            settings.databaseEnabled = true
            settings.mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
            settings.mediaPlaybackRequiresUserGesture = false
            settings.setSupportZoom(true)
            settings.builtInZoomControls = true
            settings.displayZoomControls = false
            settings.useWideViewPort = true
            settings.loadWithOverviewMode = true
            setInitialScale(0)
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
            runCatching { android.webkit.CookieManager.getInstance().setAcceptThirdPartyCookies(this, true) }
            // 桌面 UA：yun.123pan.cn 个人盘是桌面 SPA；移动 UA 会跳到不完整的移动版页面
            settings.userAgentString = Pan123Constants.WEB_UA
            webViewClient = object : WebViewClient() {
                override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                    isLoading = true
                    webPageBlank = false
                }

                override fun onReceivedError(
                    view: WebView?,
                    request: android.webkit.WebResourceRequest?,
                    error: android.webkit.WebResourceError?,
                ) {
                    if (request?.isForMainFrame == true) {
                        isLoading = false
                        webPageBlank = true
                    }
                }

                override fun onPageFinished(view: WebView?, url: String?) {
                    isLoading = false
                    // 强制覆盖页面 viewport：适配屏幕宽度 + 允许双指缩放（桌面版页面无 viewport 或限制缩放时生效）
                    view?.evaluateJavascript(
                        "(function(){var m=document.querySelector('meta[name=\"viewport\"]');" +
                            "var c='width=device-width,minimum-scale=0.25,maximum-scale=3.0,user-scalable=yes';" +
                            "if(m){m.setAttribute('content',c);}else{var n=document.createElement('meta');n.name='viewport';n.content=c;document.head.appendChild(n);}" +
                            "window.dispatchEvent(new Event('resize'));" +
                            "var txt=(document.body&&document.body.innerText)?document.body.innerText.trim():'';" +
                            "return txt.length;})()"
                    ) { lenStr ->
                        val n = lenStr?.trim()?.trim('"')?.toIntOrNull() ?: -1
                        if (n == 0) webPageBlank = true
                    }
                }

                override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                    isLoading = false
                    webRenderCrashed = true
                    loginTab = 1
                    (view.parent as? ViewGroup)?.removeView(view)
                    SnackbarController.show("检测到设备 WebView 渲染异常，已自动切换为账号密码登录")
                    return true
                }
            }
            webChromeClient = WebChromeClient()
            loadUrl(Pan123Constants.WEB_LOGIN_URL)
        }
    }

    // 页面销毁时释放 WebView
    DisposableEffect(Unit) {
        onDispose { runCatching { webView.destroy() } }
    }

    val busy = isSaving || isSavingManual || viewModel.isLoggingIn
    // 系统返回键 → 返回主页（保存中禁用）
    BackHandler(enabled = !busy) { onBack() }

    // 自动登录检测：网页登录完成（authorToken 写入 localStorage）即自动提取并校验登录，无需手动点「保存」
    rememberWebLoginAutoDetect(
        sampleCredential = {
            if (webRenderCrashed || loginTab != 0) ""
            else webView.readLocalStorageValue(Pan123Constants.LOCAL_STORAGE_TOKEN_KEY)
        },
        isPlausible = { it.isNotBlank() },
        validateAndSave = { viewModel.saveToken(it) },
        isPaused = { busy || showTokenDialog || webRenderCrashed || loginTab != 0 },
        onInFlightChange = { isSaving = it },
        onAutoSaved = onSaved
    )

    // 全局 Snackbar 宿主
    val snackbarHostState = rememberGlobalSnackbarHostState()

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text("123云盘登录", style = MaterialTheme.typography.titleLarge) },
                navigationIcon = {
                    IconButton(onClick = { if (!isSaving && !isSavingManual) onBack() }) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    IconButton(
                        onClick = { if (!isSaving && !isSavingManual) showTokenDialog = true },
                        enabled = !isSaving && !isSavingManual
                    ) {
                        Icon(
                            Icons.Outlined.ContentPaste,
                            contentDescription = "手动输入 Token",
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                    if (loginTab == 0 && !webRenderCrashed) {
                        TextButton(
                            onClick = {
                                scope.launch {
                                    isSaving = true
                                    // 提取网页 localStorage 的 authorToken 作为登录凭证
                                    val token = webView.readLocalStorageValue(Pan123Constants.LOCAL_STORAGE_TOKEN_KEY)
                                    val saved = if (token.isBlank()) false else viewModel.saveToken(token)
                                    isSaving = false
                                    if (saved) {
                                        SnackbarController.show("登录成功")
                                        onSaved()
                                    } else {
                                        SnackbarController.show("未检测到登录态，请先完成登录")
                                    }
                                }
                            },
                            enabled = !busy
                        ) {
                            if (isSaving) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(18.dp),
                                    strokeWidth = 2.dp
                                )
                            } else {
                                Text("保存")
                            }
                        }
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.surface
                )
            )
        }
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
        ) {
            PrimaryTabRow(selectedTabIndex = loginTab) {
                Tab(
                    selected = loginTab == 0,
                    onClick = { if (!webRenderCrashed) loginTab = 0 else SnackbarController.show("当前设备 WebView 渲染异常，请使用账号密码或粘贴 Token 登录") },
                    text = { Text("网页登录") }
                )
                Tab(
                    selected = loginTab == 1,
                    onClick = { loginTab = 1 },
                    text = { Text("账号密码登录") }
                )
            }
            if (loginTab == 0 && !webRenderCrashed) {
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                ) {
                    AndroidView(
                        factory = { webView },
                        modifier = Modifier.fillMaxSize()
                    )
                    if (isLoading) {
                        YunGetLoading(modifier = Modifier.align(Alignment.Center).size(40.dp))
                    }
                    if (webPageBlank && !isLoading) {
                        androidx.compose.material3.Surface(
                            color = MaterialTheme.colorScheme.secondaryContainer,
                            shape = androidx.compose.foundation.shape.RoundedCornerShape(14.dp),
                            modifier = Modifier
                                .align(Alignment.BottomCenter)
                                .fillMaxWidth()
                                .padding(12.dp),
                        ) {
                            Column(
                                modifier = Modifier.padding(14.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Text(
                                    text = "检测到当前系统 WebView 渲染 123 云盘网页为空白（常见于旧版 Android WebView）。建议直接切换为「账号密码登录」。",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSecondaryContainer,
                                )
                                Button(
                                    onClick = { loginTab = 1 },
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Text("切换为账号密码登录")
                                }
                            }
                        }
                    }
                }
                if (existingCount > 0) {
                    SaveAsNewAccountBar(
                        addAsNew = viewModel.addAsNewAccount,
                        onCheckedChange = { viewModel.changeLoginMode(it) },
                        existingCount = existingCount,
                        onClearWebSession = {
                            clearLoginWebViewSession(webView, Pan123Constants.WEB_LOGIN_URL)
                            SnackbarController.show("已清空网页登录态，请登录新账号")
                        },
                    )
                }
            } else {
                Column(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .verticalScroll(rememberScrollState())
                        .padding(20.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp)
                ) {
                    Text(
                        text = if (webRenderCrashed) {
                            "当前设备系统 WebView 渲染异常（常见于旧版 Android 10 平板）。可直接通过 123 云盘手机号/邮箱与密码直登，或点击右上角粘贴 Token。"
                        } else {
                            "若网页白屏或加载缓慢，可直接使用 123 云盘手机号/邮箱与密码登录。"
                        },
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    if (existingCount > 0) {
                        LoginMultiAccountCard(
                            existingCount = existingCount,
                            addAsNew = viewModel.addAsNewAccount,
                            onAddAsNewChange = { viewModel.changeLoginMode(it) },
                            enabled = !busy,
                        )
                    }
                    OutlinedTextField(
                        value = accountInput,
                        onValueChange = { accountInput = it },
                        label = { Text("手机号 / 邮箱") },
                        singleLine = true,
                        enabled = !busy,
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = passwordInput,
                        onValueChange = { passwordInput = it },
                        label = { Text("密码") },
                        singleLine = true,
                        enabled = !busy,
                        visualTransformation = if (passwordVisible) VisualTransformation.None else PasswordVisualTransformation(),
                        trailingIcon = {
                            IconButton(onClick = { passwordVisible = !passwordVisible }) {
                                Icon(
                                    imageVector = if (passwordVisible) Icons.Outlined.Visibility else Icons.Outlined.VisibilityOff,
                                    contentDescription = if (passwordVisible) "隐藏密码" else "显示密码"
                                )
                            }
                        },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        modifier = Modifier.fillMaxWidth()
                    )
                    Button(
                        onClick = {
                            scope.launch {
                                val res = viewModel.loginSuspend(accountInput.trim(), passwordInput, viewModel.addAsNewAccount)
                                res.onSuccess {
                                    SnackbarController.show("123云盘登录成功")
                                    onSaved()
                                }.onFailure { err ->
                                    SnackbarController.show(err.message ?: "登录失败，请检查账号密码")
                                }
                            }
                        },
                        enabled = !busy && accountInput.isNotBlank() && passwordInput.isNotBlank(),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        if (viewModel.isLoggingIn) {
                            CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
                        } else {
                            Text(if (existingCount > 0 && viewModel.addAsNewAccount) "登录并添加 123 云盘账号" else "登录 123 云盘")
                        }
                    }
                }
            }
        }
    }

    // 登录教程弹窗
    if (showTutorial) {
        AlertDialog(
            onDismissRequest = { showTutorial = false },
            icon = { Icon(Icons.Outlined.Info, contentDescription = null) },
            title = { Text("登录教程") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "1. 在下方网页中登录 123 云盘账号（支持账号密码 / 短信验证码）",
                        style = MaterialTheme.typography.bodyMedium
                    )
                    Text(
                        text = "2. 登录完成后将自动检测并登录，无需手动操作",
                        style = MaterialTheme.typography.bodyMedium
                    )
                    Text(
                        text = "3. 若自动登录未触发，可点右上角「保存」手动提取（读取网页 localStorage 的 authorToken）",
                        style = MaterialTheme.typography.bodyMedium
                    )
                    Text(
                        text = "4. 或点击「粘贴」图标，手动粘贴 Token",
                        style = MaterialTheme.typography.bodyMedium
                    )
                    Text(
                        text = "5. Token 长期有效，失效后需重新登录",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            },
            confirmButton = {
                TextButton(onClick = { showTutorial = false }) { Text("知道了") }
            }
        )
    }

    // 手动输入 Token 弹窗
    if (showTokenDialog) {
        AlertDialog(
            onDismissRequest = { if (!isSavingManual) showTokenDialog = false },
            title = { Text("手动输入 Token") },
            text = {
                Column {
                    Text(
                        text = "登录 123 云盘网页后，复制其 localStorage 中的 authorToken 值粘贴到这里（可用浏览器开发者工具查看）",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    Spacer(modifier = Modifier.height(8.dp))
                    OutlinedTextField(
                        value = tokenInput,
                        onValueChange = { tokenInput = it },
                        modifier = Modifier.fillMaxWidth(),
                        placeholder = { Text("粘贴 authorToken…") },
                        minLines = 4,
                        maxLines = 8
                    )
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        scope.launch {
                            isSavingManual = true
                            val saved = viewModel.saveToken(tokenInput.trim())
                            isSavingManual = false
                            if (saved) {
                                SnackbarController.show("登录成功")
                                showTokenDialog = false
                                onSaved()
                            } else {
                                SnackbarController.show("Token 无效，请检查是否为完整的 authorToken")
                            }
                        }
                    },
                    enabled = tokenInput.isNotBlank() && !isSavingManual
                ) {
                    if (isSavingManual) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(18.dp),
                            strokeWidth = 2.dp
                        )
                    } else {
                        Text("保存")
                    }
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { if (!isSavingManual) showTokenDialog = false },
                    enabled = !isSavingManual
                ) { Text("取消") }
            }
        )
    }
}

/**
 * 读取当前 WebView 页面 localStorage 中 [key] 的值（123 云盘登录态存于 authorToken）。
 * ⚠️ 依赖 123 站点私有实现（键名 authorToken / 值为裸 JWT），官网改版可能失效——失效时用户可走「粘贴 Token」兜底。
 * JS 侧用 encodeURIComponent 包一层返回，避免 JWT 特殊字符干扰 evaluateJavascript 的 JSON 返回值解析；
 * 页面未就绪 / 跨域（如还停留在登录跳转中间页）时返回空串，由调用方继续轮询。
 */
private suspend fun WebView.readLocalStorageValue(key: String): String =
    withTimeoutOrNull(2_000) {
        suspendCancellableCoroutine { cont ->
            try {
                evaluateJavascript(
                    "(function(){try{var v=localStorage.getItem('" + key + "');" +
                        "return v===null?'':encodeURIComponent(v)}catch(e){return ''}})()"
                ) { result ->
                    val raw = result?.trim() ?: ""
                    val value = when {
                        raw.isEmpty() || raw == "\"\"" || raw == "null" -> ""
                        raw.length >= 2 && raw.startsWith("\"") && raw.endsWith("\"") ->
                            raw.substring(1, raw.length - 1)
                        else -> raw
                    }
                    val decoded = if (value.isBlank()) "" else
                        runCatching { java.net.URLDecoder.decode(value, "UTF-8") }.getOrDefault("")
                    if (cont.isActive) cont.resume(decoded)
                }
            } catch (e: Exception) {
                if (cont.isActive) cont.resume("")
            }
        }
    } ?: ""
