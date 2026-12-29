package com.yunget.app.ui.login

import android.app.Dialog
import android.graphics.Bitmap
import android.os.Message
import android.view.ViewGroup
import android.webkit.ConsoleMessage
import android.webkit.CookieManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.URLUtil
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebStorage
import android.webkit.JavascriptInterface
import android.webkit.WebView
import android.webkit.WebChromeClient
import android.webkit.WebViewClient
import com.yunget.app.data.plugin.WebViewUserScriptBridge
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Switch
import androidx.compose.ui.Alignment
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.webkit.WebSettingsCompat
import androidx.webkit.WebStorageCompat
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import com.yunget.app.data.account.ExternalAccountStore
import com.yunget.app.data.download.DownloadManager
import com.yunget.app.data.download.DownloadSubmissionContext
import com.yunget.app.data.network.FeijipanApi
import com.yunget.app.data.network.NativeExternalDriveRegistry
import com.yunget.app.data.network.OfficialWebDrive
import com.yunget.app.data.network.video.ClientHints
import com.yunget.app.data.network.video.alignClientHintsWith
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.rememberGlobalSnackbarHostState
import com.yunget.app.util.DiagnosticLog
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.net.URI
import java.net.URLDecoder

internal data class ExternalDrive(
    val title: String,
    val avatar: String,
    val url: String? = null,
    val desktopUserAgent: Boolean = false,
    val additionalSessionSites: List<String> = emptyList(),
)

internal sealed interface ExternalDriveNavigationAction {
    data object Allow : ExternalDriveNavigationAction
    data class RedirectHttps(val url: String) : ExternalDriveNavigationAction
    data object Block : ExternalDriveNavigationAction
}

internal fun resolveExternalDriveNavigation(rawUrl: String): ExternalDriveNavigationAction {
    val trimmed = rawUrl.trim()
    val scheme = trimmed.substringBefore(':', missingDelimiterValue = "").lowercase()
    return when (scheme) {
        "https" -> ExternalDriveNavigationAction.Allow
        "http" -> {
            val rest = trimmed.substringAfter(':', "").trimStart('/')
            if (rest.isBlank()) ExternalDriveNavigationAction.Block
            else ExternalDriveNavigationAction.RedirectHttps("https://$rest")
        }
        else -> ExternalDriveNavigationAction.Block
    }
}

internal fun isWeiyunSessionTarget(rawUrl: String): Boolean {
    val uri = runCatching { URI(rawUrl.trim()) }.getOrNull() ?: return false
    val host = uri.host?.lowercase() ?: return false
    val path = uri.path?.lowercase().orEmpty()
    val isWeiyunHost = host == "weiyun.com" || host.endsWith(".weiyun.com")
    return isWeiyunHost && (path == "/disk" || path.startsWith("/disk/"))
}

internal fun externalDriveScreenTitle(driveTitle: String?, browseMode: Boolean): String {
    val name = driveTitle ?: "网盘"
    return if (browseMode) name else "${name}登录"
}

internal val externalDrives = mapOf(
    "feijipan" to ExternalDrive("小飞机网盘", "飞"),
) + OfficialWebDrive.entries.associate { drive ->
    val avatar = when (drive) {
        OfficialWebDrive.CTFILE -> "城"
        OfficialWebDrive.ALIYUN -> "阿"
        OfficialWebDrive.TIANYI -> "翼"
        OfficialWebDrive.WEIYUN -> "微"
        OfficialWebDrive.WOPAN -> "沃"
        OfficialWebDrive.PIKPAK -> "P"
    }
    val extraSites = when (drive) {
        OfficialWebDrive.ALIYUN -> listOf("aliyundrive.com", "alipan.com")
        OfficialWebDrive.TIANYI -> listOf("dlife.cn", "m.cloud.189.cn", "h5.cloud.189.cn", "cloud.189.cn", "e.189.cn", "open.e.189.cn", "189.cn")
        OfficialWebDrive.PIKPAK -> listOf("mypikpak.com", "user.mypikpak.com", "mypikpak.net")
        OfficialWebDrive.WEIYUN -> listOf("www.weiyun.com/webapp/json/weiyunQdiskClient/DiskUserInfoGet", "weiyun.com", "www.weiyun.com", "user.weiyun.com", "qq.com", "open.weixin.qq.com")
        OfficialWebDrive.WOPAN -> listOf("panservice.mail.wo.cn", "pan.wo.cn", "mail.wo.cn", "wo.cn")
        OfficialWebDrive.CTFILE -> listOf("api.ctfile.com/v4/user/auth/exchange-token", "my.ctfile.com", "www.ctfile.com", "home.ctfile.com", "ctfile.com")
    }
    drive.id to ExternalDrive(
        drive.displayName, avatar, drive.entryUrl,
        desktopUserAgent = drive != OfficialWebDrive.CTFILE &&
            drive != OfficialWebDrive.WEIYUN,
        additionalSessionSites = extraSites,
    )
}

internal fun clearExternalDriveSession(platform: String, onFinished: (Boolean) -> Unit) {
    val web = externalDrives[platform]
    val url = web?.url
    if (web == null || url == null) {
        onFinished(true)
        return
    }
    if (!WebViewFeature.isFeatureSupported(WebViewFeature.DELETE_BROWSING_DATA)) {
        onFinished(false)
        return
    }
    val sites = listOf(url) + web.additionalSessionSites
    var remaining = sites.size
    for (site in sites) {
        WebStorageCompat.deleteBrowsingDataForSite(WebStorage.getInstance(), site) {
            if (--remaining == 0) onFinished(true)
        }
    }
}

private val chromeVersionPattern = Regex("""Chrome/[\d.]+""")

private fun configureDriveWebView(
    webView: WebView,
    desktopMode: Boolean,
    supportMultipleWindows: Boolean,
) {
    webView.layoutParams = ViewGroup.LayoutParams(
        ViewGroup.LayoutParams.MATCH_PARENT,
        ViewGroup.LayoutParams.MATCH_PARENT,
    )
    val settings = webView.settings
    settings.javaScriptEnabled = true
    settings.domStorageEnabled = true
    settings.databaseEnabled = true
    settings.javaScriptCanOpenWindowsAutomatically = true
    settings.setSupportMultipleWindows(supportMultipleWindows)
    settings.mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
    settings.cacheMode = WebSettings.LOAD_DEFAULT
    settings.allowFileAccess = false
    settings.allowContentAccess = false
    if (desktopMode) {
        chromeVersionPattern.find(settings.userAgentString)?.value?.let { chrome ->
            val desktopUa = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) " +
                "AppleWebKit/537.36 (KHTML, like Gecko) $chrome Safari/537.36"
            settings.userAgentString = desktopUa
            settings.alignClientHintsWith(desktopUa)
            val platformName = ClientHints.fromUserAgent(desktopUa).navigatorPlatform
            if (platformName != null && WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
                val platformJs = "(function(){try{Object.defineProperty(navigator,'platform'," +
                    "{get:function(){return '$platformName';},configurable:true});}catch(e){}})()"
                WebViewCompat.addDocumentStartJavaScript(webView, platformJs, setOf("*"))
            }
        }
    }
    if (WebViewFeature.isFeatureSupported(WebViewFeature.REQUESTED_WITH_HEADER_ALLOW_LIST)) {
        WebSettingsCompat.setRequestedWithHeaderOriginAllowList(settings, emptySet())
    }
    settings.useWideViewPort = true
    settings.loadWithOverviewMode = true
    settings.layoutAlgorithm = WebSettings.LayoutAlgorithm.TEXT_AUTOSIZING
    settings.setSupportZoom(true)
    settings.builtInZoomControls = true
    settings.displayZoomControls = false
    webView.isHorizontalScrollBarEnabled = true
    webView.isVerticalScrollBarEnabled = true
    webView.overScrollMode = WebView.OVER_SCROLL_IF_CONTENT_SCROLLS
    if (desktopMode) {
        // 桌面版网盘登录页（如天翼/阿里）固定宽度较宽，设 initialScale=1 触发整页自适应完整显示，
        // 同时保留缩放与左右拖动能力以兼容滑块验证码。
        webView.setInitialScale(1)
    }
    CookieManager.getInstance().setAcceptCookie(true)
    CookieManager.getInstance().setAcceptThirdPartyCookies(webView, true)
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ExternalDriveLoginScreen(
    platform: String,
    downloadManager: DownloadManager,
    initialUrl: String? = null,
    browseMode: Boolean = false,
    initialAddNew: Boolean = false,
    onBack: () -> Unit,
    onSaved: () -> Unit,
    onDownloaded: () -> Unit,
) {
    val context = LocalContext.current
    val store = remember { ExternalAccountStore(context) }
    val scope = rememberCoroutineScope()
    val uriHandler = LocalUriHandler.current
    var saving by remember { mutableStateOf(false) }
    var user by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var passwordVisible by remember { mutableStateOf(false) }
    var remark by remember { mutableStateOf("") }
    val existingAccounts = remember(platform) { store.loadAll(platform) }
    var addAsNew by remember(platform, initialAddNew, existingAccounts.size) {
        mutableStateOf(initialAddNew || existingAccounts.isNotEmpty())
    }
    var clearStoredOnSessionClear by remember { mutableStateOf(true) }

    val drive = externalDrives[platform]
    val webUrl = drive?.url
    val startUrl = initialUrl ?: webUrl
    val title = externalDriveScreenTitle(drive?.title, browseMode = browseMode)
    var pageError by remember(startUrl) { mutableStateOf<String?>(null) }
    var loadProgress by remember(startUrl) { mutableIntStateOf(0) }
    var useDesktopMode by remember(platform) { mutableStateOf(drive?.desktopUserAgent == true) }
    var webViewRef by remember(startUrl) { mutableStateOf<WebView?>(null) }
    var menuOpen by remember { mutableStateOf(false) }
    var clearingSession by remember { mutableStateOf(false) }
    var webPageGeneration by remember { mutableIntStateOf(0) }
    var showManualDialog by remember { mutableStateOf(false) }
    var manualCredential by remember { mutableStateOf("") }

    fun openInBrowser() {
        val target = webViewRef?.url?.takeIf { it.startsWith("http://") || it.startsWith("https://") } ?: startUrl
        if (target == null) return
        runCatching { uriHandler.openUri(target) }.onFailure {
            SnackbarController.show("无法打开浏览器")
        }
    }

    LaunchedEffect(clearingSession) {
        if (!clearingSession) return@LaunchedEffect
        val deleteSaved = clearStoredOnSessionClear
        clearExternalDriveSession(platform) { cleared ->
            clearingSession = false
            clearStoredOnSessionClear = true
            if (cleared) {
                if (deleteSaved) {
                    store.delete(platform)
                    SnackbarController.show("已清除${drive?.title}的网页登录状态")
                    onSaved()
                } else {
                    SnackbarController.show("已清空网页登录态，请登录新的${drive?.title}账号")
                    webPageGeneration++
                }
            } else {
                SnackbarController.show("当前系统 WebView 无法单独清除网站数据，请在网页内退出或更新 WebView")
            }
        }
    }

    fun saveFeijipan() {
        if (saving) return
        saving = true
        scope.launch {
            runCatching {
                val login = FeijipanApi().login(user, password)
                val payload = JSONObject()
                    .put("token", login.token)
                    .put("uuid", login.uuid)
                    .put("username", user.trim())
                    .put("password", password)
                    .put("userId", login.account.userId)
                    .put("nickname", login.account.nickname)
                    .put("used", login.account.usedBytes)
                    .put("total", login.account.totalBytes)
                    .toString()
                store.saveAccount(
                    platform = "feijipan",
                    nickname = login.account.nickname,
                    payload = payload,
                    addNew = addAsNew,
                    remark = remark.trim(),
                    makePrimary = true,
                )
            }.onSuccess { saved ->
                val verb = if (existingAccounts.isNotEmpty() && addAsNew) "已添加并切换" else "登录成功"
                SnackbarController.show("小飞机$verb：${saved.displayLabel}")
                onSaved()
            }.onFailure {
                SnackbarController.show(it.message ?: "登录失败")
            }
            saving = false
        }
    }

    suspend fun readWebLocalStorageToken(webView: WebView?, targetPlatform: String): String {
        if (webView == null) return ""
        val js = when (targetPlatform) {
            "aliyun" -> "(function(){try{return localStorage.getItem('token')||'';}catch(e){return '';}})()"
            "pikpak" -> """(function(){try{var cid='YUMx5nI8ZU8Ap8pm';var storages=[window.localStorage,window.sessionStorage];function getAny(k){for(var s=0;s<storages.length;s++){var st=storages[s];if(!st)continue;var v=st.getItem(k);if(v)return v;}return '';}var sub=(getAny('current_sub')||'').trim();var device=(getAny('deviceid')||getAny('_deviceid')||'').trim();if(device.length>32)device=device.slice(-32);var cap='';var rawCap=getAny('captcha_'+cid);if(rawCap){try{var co=JSON.parse(rawCap);if(co&&co.captcha_token&&(!co.expires_at||co.expires_at>Date.now()+30000))cap=co.captcha_token;}catch(e){}}var cand=null;if(sub){var r1=getAny('credentials_'+cid+'@'+sub);if(r1){try{cand=JSON.parse(r1);}catch(e){}}}if(!cand){var r2=getAny('credentials_'+cid);if(r2){try{cand=JSON.parse(r2);}catch(e){}}}if(!cand){for(var s=0;s<storages.length&&!cand;s++){var st=storages[s];if(!st)continue;for(var i=0;i<st.length;i++){var k=st.key(i)||'';var v=st.getItem(k)||'';if(k.indexOf('credentials')===0&&(v.indexOf('access_token')>=0||v.indexOf('refresh_token')>=0)){try{cand=JSON.parse(v);break;}catch(e){}}}}}if(!cand){for(var s2=0;s2<storages.length&&!cand;s2++){var st2=storages[s2];if(!st2)continue;for(var j=0;j<st2.length;j++){var v2=st2.getItem(st2.key(j))||'';if(v2.indexOf('access_token')>=0&&v2.indexOf('refresh_token')>=0){try{cand=JSON.parse(v2);break;}catch(e){}}}}}if(cand){if(device&&!cand.device_id)cand.device_id=device;if(cap&&!cand.captcha_token)cand.captcha_token=cap;if(!cand.client_id)cand.client_id=cid;if(sub&&!cand.sub)cand.sub=sub;return JSON.stringify(cand);}var direct=getAny('token')||getAny('access_token')||'';return direct.length>20?direct:'';}catch(e){return '';}})()"""
            "wopan" -> """(function(){try{var out={};var aKeys=['accessToken','access_token','psToken','ps_token','wo_token','token','Authorization'];var rKeys=['refreshToken','refresh_token'];var storages=[window.localStorage,window.sessionStorage];for(var s=0;s<storages.length;s++){var st=storages[s];if(!st)continue;for(var j=0;j<aKeys.length&&!out.accessToken;j++){var dv=(st.getItem(aKeys[j])||'').replace(/^Bearer\s+/i,'').trim();if(dv&&dv.length>=16&&dv[0]!=='{'&&dv.indexOf(' ')<0)out.accessToken=dv;}for(var r=0;r<rKeys.length&&!out.refreshToken;r++){var rv=(st.getItem(rKeys[r])||'').trim();if(rv&&rv.length>=16&&rv[0]!=='{'&&rv.indexOf(' ')<0)out.refreshToken=rv;}}function scan(obj,d){if(!obj||d>6)return;if(typeof obj==='string'){if(obj.length>12&&obj[0]==='{'){try{scan(JSON.parse(obj),d+1);}catch(e){}}return;}if(typeof obj!=='object')return;for(var k in obj){var v=obj[k];if(typeof v==='string'){var c=v.replace(/^Bearer\s+/i,'').trim();if(!out.accessToken&&/(access_?token|ps_?token|wo_?token|^token$|authorization)/i.test(k)&&c.length>=16&&c.indexOf(' ')<0)out.accessToken=c;if(!out.refreshToken&&/refresh_?token/i.test(k)&&c.length>=16&&c.indexOf(' ')<0)out.refreshToken=c;}else{scan(v,d+1);}}}for(var s2=0;s2<storages.length;s2++){var st2=storages[s2];if(!st2)continue;for(var i=0;i<st2.length;i++){scan(st2.getItem(st2.key(i))||'',0);}}if(out.accessToken||out.refreshToken){out.clientId='1001000035';return JSON.stringify(out);}return '';}catch(e){return '';}})()"""
            "tianyi" -> """(function(){try{var bid='';var iframe=document.getElementById('udb_login');if(iframe&&iframe.src){var m=iframe.src.match(/[?&]browserId=([^&]+)/i);if(m)bid=decodeURIComponent(m[1]);}if(!bid&&window.__yungetTianyiBrowserId)bid=window.__yungetTianyiBrowserId;return bid?JSON.stringify({browserId:bid}):'';}catch(e){return '';}})()"""
            else -> "''"
        }
        return kotlinx.coroutines.withTimeoutOrNull(2_500L) {
            kotlinx.coroutines.suspendCancellableCoroutine { cont ->
                val posted = runCatching {
                    webView.post {
                        if (webViewRef !== webView) {
                            if (cont.isActive) cont.resumeWith(Result.success(""))
                            return@post
                        }
                        runCatching {
                            webView.evaluateJavascript(js) { raw ->
                                val decoded = runCatching {
                                    if (raw.isNullOrBlank() || raw == "null") ""
                                    else JSONObject("{\"v\":$raw}").optString("v")
                                }.getOrDefault("")
                                if (cont.isActive) cont.resumeWith(Result.success(decoded))
                            }
                        }.onFailure {
                            if (cont.isActive) cont.resumeWith(Result.success(""))
                        }
                    }
                }.getOrDefault(false)
                if (!posted && cont.isActive) cont.resumeWith(Result.success(""))
            }
        } ?: ""
    }

    fun collectDomainCookies(url: String, extras: List<String>): String {
        val cm = CookieManager.getInstance()
        cm.flush()
        val pairs = linkedMapOf<String, String>()
        val targets = buildList {
            add(url)
            extras.forEach { site -> add(if (site.startsWith("http")) site else "https://$site/") }
        }
        for (t in targets) {
            val raw = cm.getCookie(t).orEmpty()
            for (part in raw.split(';')) {
                val p = part.trim()
                val idx = p.indexOf('=')
                if (idx > 0) pairs[p.substring(0, idx).trim()] = p.substring(idx + 1).trim()
            }
        }
        return pairs.entries.joinToString("; ") { "${it.key}=${it.value}" }
    }

    fun verifyAndSaveNativeCredential(rawInput: String) {
        if (saving || drive == null) return
        val client = NativeExternalDriveRegistry.clientFor(platform)
        if (client == null) {
            SnackbarController.show("暂不支持该网盘原生凭证校验")
            return
        }
        saving = true
        scope.launch {
            runCatching {
                val info = client.verifyAndNormalize(rawInput)
                store.saveAccount(
                    platform = platform,
                    nickname = info.nickname,
                    payload = info.payloadJson,
                    addNew = addAsNew,
                    remark = remark.trim(),
                    makePrimary = true,
                )
            }.onSuccess { saved ->
                SnackbarController.show("${drive.title}原生接入成功：${saved.displayLabel}")
                showManualDialog = false
                manualCredential = ""
                onSaved()
            }.onFailure { err ->
                SnackbarController.show(err.message ?: "未检测到${drive.title}有效登录态，请先完成登录")
            }
            saving = false
        }
    }

    fun saveWebAccount() {
        if (saving || drive == null || webUrl == null) return
        val nativeClient = NativeExternalDriveRegistry.clientFor(platform)
        if (nativeClient != null) {
            saving = true
            scope.launch {
                val rawCredential = runCatching {
                    val curUrl = webViewRef?.url?.takeIf { it.startsWith("https://") }
                    val extraList = buildList {
                        addAll(drive.additionalSessionSites)
                        if (curUrl != null) add(curUrl)
                    }
                    val cookie = collectDomainCookies(webUrl, extraList)
                    val lsToken = readWebLocalStorageToken(webViewRef, platform)
                    when (platform) {
                        "aliyun", "pikpak" -> lsToken
                        "wopan" -> {
                            val obj = runCatching { JSONObject(lsToken) }.getOrNull() ?: JSONObject()
                            if (cookie.isNotBlank()) obj.put("cookie", cookie)
                            obj.toString()
                        }
                        "tianyi" -> {
                            val obj = runCatching { JSONObject(lsToken) }.getOrNull() ?: JSONObject()
                            if (cookie.isNotBlank()) obj.put("cookie", cookie)
                            if (obj.has("browserId")) obj.toString() else cookie
                        }
                        else -> cookie
                    }
                }.getOrDefault("")
                if (rawCredential.isBlank()) {
                    saving = false
                    SnackbarController.show("未检测到${drive.title}登录态，请完成登录后再点保存，或点右上角手动粘贴凭证")
                    return@launch
                }
                runCatching {
                    val info = nativeClient.verifyAndNormalize(rawCredential)
                    store.saveAccount(
                        platform = platform,
                        nickname = info.nickname,
                        payload = info.payloadJson,
                        addNew = addAsNew,
                        remark = remark.trim(),
                        makePrimary = true,
                    )
                }.onSuccess { saved ->
                    SnackbarController.show("${drive.title}登录成功（${saved.displayLabel}），已启用原生高速接入")
                    onSaved()
                }.onFailure { err ->
                    SnackbarController.show(err.message ?: "校验${drive.title}登录态失败，请重试或手动粘贴凭证")
                }
                saving = false
            }
            return
        }
        CookieManager.getInstance().flush()
        saving = true
        runCatching {
            val nickname = drive.title
            val payload = JSONObject().put("nickname", nickname).toString()
            store.saveAccount(
                platform = platform,
                nickname = nickname,
                payload = payload,
                addNew = addAsNew,
                remark = remark.trim(),
                makePrimary = true,
            )
        }.onSuccess { saved ->
            SnackbarController.show("${drive.title}已保存：${saved.displayLabel}")
            onSaved()
        }.onFailure {
            SnackbarController.show(it.message ?: "保存失败")
        }
        saving = false
    }

    BackHandler(enabled = !saving && !clearingSession) {
        val currentWebView = webViewRef
        if (currentWebView != null && currentWebView.canGoBack()) {
            currentWebView.goBack()
        } else {
            onBack()
        }
    }

    val snackbarHostState = rememberGlobalSnackbarHostState()

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text(title) },
                navigationIcon = {
                    IconButton(onClick = onBack, enabled = !saving && !clearingSession) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    if (!browseMode && platform != "feijipan" && NativeExternalDriveRegistry.clientFor(platform) != null) {
                        IconButton(
                            onClick = { showManualDialog = true },
                            enabled = !saving && !clearingSession,
                        ) {
                            Icon(Icons.Outlined.ContentPaste, contentDescription = "手动输入凭证")
                        }
                    }
                    if (!browseMode || platform == "feijipan") {
                        TextButton(
                            onClick = { if (platform == "feijipan") saveFeijipan() else saveWebAccount() },
                            enabled = !saving && !clearingSession && pageError == null,
                        ) {
                            if (saving) CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                            else Text("保存")
                        }
                    }
                    if (webUrl != null) {
                        IconButton(onClick = { menuOpen = true }, enabled = !clearingSession) {
                            Icon(Icons.Default.MoreVert, contentDescription = "网页操作")
                        }
                        DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                            DropdownMenuItem(text = { Text("重新加载网页") }, onClick = {
                                menuOpen = false
                                pageError = null
                                webViewRef?.clearCache(true)
                                webPageGeneration++
                            })
                            DropdownMenuItem(text = { Text("回到网盘首页") }, onClick = {
                                menuOpen = false
                                pageError = null
                                val current = webViewRef
                                if (current != null) current.loadUrl(webUrl)
                                else webPageGeneration++
                            })
                            DropdownMenuItem(
                                text = { Text(if (useDesktopMode) "切换为移动版网页" else "切换为桌面版网页") },
                                onClick = {
                                    menuOpen = false
                                    pageError = null
                                    useDesktopMode = !useDesktopMode
                                    webPageGeneration++
                                },
                            )
                            DropdownMenuItem(text = { Text("在浏览器打开") }, onClick = {
                                menuOpen = false
                                openInBrowser()
                            })
                            DropdownMenuItem(text = { Text("退出网页账号") }, onClick = {
                                menuOpen = false
                                clearingSession = true
                            })
                        }
                    }
                },
            )
        },
    ) { padding ->
        if (platform == "feijipan") {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(padding)
                    .verticalScroll(rememberScrollState())
                    .padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                Text(
                    text = "支持多账号登录与一键切换。登录后可浏览个人文件、切换不同小飞机账号以及解析分享文件。",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                if (existingAccounts.isNotEmpty()) {
                    com.yunget.app.ui.components.LoginMultiAccountCard(
                        existingCount = existingAccounts.size,
                        addAsNew = addAsNew,
                        onAddAsNewChange = { addAsNew = it },
                        enabled = !saving,
                    )
                }
                OutlinedTextField(
                    value = user,
                    onValueChange = { user = it },
                    label = { Text("账号") },
                    placeholder = { Text("手机号 / 用户名") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = password,
                    onValueChange = { password = it },
                    label = { Text("密码") },
                    singleLine = true,
                    visualTransformation = if (passwordVisible) {
                        VisualTransformation.None
                    } else {
                        PasswordVisualTransformation()
                    },
                    trailingIcon = {
                        IconButton(onClick = { passwordVisible = !passwordVisible }) {
                            Icon(
                                imageVector = if (passwordVisible) {
                                    Icons.Outlined.Visibility
                                } else {
                                    Icons.Outlined.VisibilityOff
                                },
                                contentDescription = if (passwordVisible) "隐藏密码" else "显示密码",
                            )
                        }
                    },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = remark,
                    onValueChange = { remark = it },
                    label = { Text("账号备注（可选）") },
                    placeholder = { Text("如：主号 / 备用号 / 资源号") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(2.dp))
                Button(
                    onClick = { saveFeijipan() },
                    enabled = !saving && user.isNotBlank() && password.isNotBlank(),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    if (saving) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                    else Text(
                        if (existingAccounts.isNotEmpty() && addAsNew) "登录并添加小飞机账号"
                        else "登录小飞机"
                    )
                }
            }
        } else if (startUrl != null) {
            Column(Modifier.fillMaxSize().padding(padding)) {
                val error = pageError
                if (clearingSession) {
                    Text("正在退出网页账号…", Modifier.padding(16.dp))
                } else if (error != null) {
                    Text(error, Modifier.padding(16.dp))
                    TextButton(onClick = {
                        pageError = null
                        webPageGeneration++
                    }) { Text("重试") }
                    TextButton(onClick = ::openInBrowser) { Text("在浏览器打开") }
                } else {
                    if (!browseMode) {
                        Text(
                            "请在下方登录${drive?.title ?: "网盘"}账号，完成后点右上角「保存」即可切换为原生目录浏览与高速下载（也可点粘贴图标手动填入 Token/Cookie）。",
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp),
                            style = MaterialTheme.typography.bodySmall,
                        )
                        com.yunget.app.ui.components.LoginMultiAccountCard(
                            existingCount = existingAccounts.size,
                            addAsNew = addAsNew,
                            onAddAsNewChange = { addAsNew = it },
                            remark = remark,
                            onRemarkChange = { remark = it },
                            enabled = !saving && !clearingSession,
                            compact = true,
                            onClearWebSession = {
                                clearStoredOnSessionClear = false
                                clearingSession = true
                            },
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
                        )
                    }
                    if (loadProgress in 1..99) {
                        LinearProgressIndicator(
                            progress = { loadProgress / 100f },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                    key(startUrl, useDesktopMode, webPageGeneration) {
                        var loginWindow by remember { mutableStateOf<Dialog?>(null) }
                        val supportsLoginPopup = drive?.url == OfficialWebDrive.WEIYUN.entryUrl
                        AndroidView(
                            modifier = Modifier.weight(1f).fillMaxWidth(),
                            onRelease = {
                                loginWindow?.dismiss()
                                if (webViewRef === it) webViewRef = null
                                it.destroy()
                            },
                            factory = { viewContext ->
                                object : WebView(viewContext) {
                                    override fun onTouchEvent(event: android.view.MotionEvent?): Boolean {
                                        // 禁止外层容器/返回手势抢占 WebView 内部水平拖动（如天翼云登录窗横滑与滑块验证）
                                        when (event?.actionMasked) {
                                            android.view.MotionEvent.ACTION_DOWN,
                                            android.view.MotionEvent.ACTION_MOVE ->
                                                parent?.requestDisallowInterceptTouchEvent(true)
                                            android.view.MotionEvent.ACTION_UP,
                                            android.view.MotionEvent.ACTION_CANCEL ->
                                                parent?.requestDisallowInterceptTouchEvent(false)
                                        }
                                        return super.onTouchEvent(event)
                                    }
                                }.apply {
                                    webViewRef = this
                                    val userScriptBridge = WebViewUserScriptBridge(viewContext)
                                    addJavascriptInterface(
                                        object {
                                            @JavascriptInterface
                                            fun postMessage(scriptId: String, payloadJson: String): String {
                                                val res = userScriptBridge.dispatchBridgeMessage(scriptId, payloadJson)
                                                return if (res != null) org.json.JSONObject(res).toString() else "null"
                                            }
                                        },
                                        "__yungetNativeBridge",
                                    )
                                    configureDriveWebView(
                                        webView = this,
                                        desktopMode = useDesktopMode,
                                        supportMultipleWindows = supportsLoginPopup,
                                    )
                                    webChromeClient = object : WebChromeClient() {
                                        override fun onProgressChanged(view: WebView?, newProgress: Int) {
                                            loadProgress = newProgress
                                        }

                                        override fun onConsoleMessage(consoleMessage: ConsoleMessage): Boolean {
                                            if (consoleMessage.messageLevel() == ConsoleMessage.MessageLevel.ERROR) {
                                                DiagnosticLog.webview(
                                                    "external_console_error",
                                                    consoleMessage.sourceId(),
                                                    code = consoleMessage.lineNumber(),
                                                    summary = "platform=$platform msg=${consoleMessage.message()}",
                                                )
                                            }
                                            return super.onConsoleMessage(consoleMessage)
                                        }

                                        override fun onCreateWindow(
                                            view: WebView, isDialog: Boolean, isUserGesture: Boolean, resultMsg: Message,
                                        ): Boolean {
                                            val transport = resultMsg.obj as? WebView.WebViewTransport ?: return false
                                            if (!supportsLoginPopup || loginWindow != null) {
                                                // 非弹窗窗口或已有弹窗时，将新窗口导航回收到当前主 WebView，避免静默丢弃跳转
                                                val relay = WebView(viewContext).apply {
                                                    webViewClient = object : WebViewClient() {
                                                        override fun shouldOverrideUrlLoading(
                                                            relayView: WebView,
                                                            request: WebResourceRequest,
                                                        ): Boolean {
                                                            val target = request.url?.toString().orEmpty()
                                                            when (val action = resolveExternalDriveNavigation(target)) {
                                                                ExternalDriveNavigationAction.Allow -> view.loadUrl(target)
                                                                is ExternalDriveNavigationAction.RedirectHttps -> view.loadUrl(action.url)
                                                                ExternalDriveNavigationAction.Block -> Unit
                                                            }
                                                            relayView.stopLoading()
                                                            relayView.post { relayView.destroy() }
                                                            return true
                                                        }
                                                    }
                                                }
                                                transport.webView = relay
                                                resultMsg.sendToTarget()
                                                return true
                                            }
                                            val dialog = Dialog(viewContext)
                                            val child = WebView(viewContext).apply {
                                                configureDriveWebView(
                                                    webView = this,
                                                    desktopMode = useDesktopMode,
                                                    supportMultipleWindows = false,
                                                )
                                                settings.mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
                                                webViewClient = object : WebViewClient() {
                                                    override fun shouldOverrideUrlLoading(
                                                        childView: WebView,
                                                        request: WebResourceRequest,
                                                    ): Boolean {
                                                        if (!request.isForMainFrame) return false
                                                        val target = request.url?.toString().orEmpty()
                                                        return when (val action = resolveExternalDriveNavigation(target)) {
                                                            ExternalDriveNavigationAction.Allow -> {
                                                                if (isWeiyunSessionTarget(target)) {
                                                                    CookieManager.getInstance().flush()
                                                                    dialog.dismiss()
                                                                    view.loadUrl(target)
                                                                    true
                                                                } else {
                                                                    false
                                                                }
                                                            }
                                                            is ExternalDriveNavigationAction.RedirectHttps -> {
                                                                if (isWeiyunSessionTarget(action.url)) {
                                                                    CookieManager.getInstance().flush()
                                                                    dialog.dismiss()
                                                                    view.loadUrl(action.url)
                                                                } else {
                                                                    childView.loadUrl(action.url)
                                                                }
                                                                true
                                                            }
                                                            ExternalDriveNavigationAction.Block -> true
                                                        }
                                                    }

                                                    override fun onPageFinished(childView: WebView?, url: String?) {
                                                        CookieManager.getInstance().flush()
                                                        val finishedUrl = url.orEmpty()
                                                        if (isWeiyunSessionTarget(finishedUrl)) {
                                                            dialog.dismiss()
                                                            view.loadUrl(finishedUrl)
                                                        }
                                                    }

                                                    override fun onRenderProcessGone(childView: WebView, detail: RenderProcessGoneDetail): Boolean {
                                                        dialog.dismiss()
                                                        return true
                                                    }
                                                }
                                                webChromeClient = object : WebChromeClient() {
                                                    override fun onCloseWindow(window: WebView) = dialog.dismiss()
                                                }
                                            }
                                            dialog.setContentView(child)
                                            dialog.setOnDismissListener {
                                                loginWindow = null
                                                CookieManager.getInstance().flush()
                                                (child.parent as? ViewGroup)?.removeView(child)
                                                child.destroy()
                                            }
                                            loginWindow = dialog
                                            dialog.show()
                                            dialog.window?.setLayout(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                                            transport.webView = child
                                            resultMsg.sendToTarget()
                                            return true
                                        }
                                    }
                                    webViewClient = object : WebViewClient() {
                                        override fun shouldOverrideUrlLoading(
                                            view: WebView,
                                            request: WebResourceRequest,
                                        ): Boolean {
                                            if (!request.isForMainFrame) return false
                                            val target = request.url?.toString().orEmpty()
                                            return when (val action = resolveExternalDriveNavigation(target)) {
                                                ExternalDriveNavigationAction.Allow -> false
                                                is ExternalDriveNavigationAction.RedirectHttps -> {
                                                    view.loadUrl(action.url)
                                                    true
                                                }
                                                ExternalDriveNavigationAction.Block -> true
                                            }
                                        }

                                        override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                                            pageError = null
                                            DiagnosticLog.webview("external_page_started", url, summary = "platform=$platform desktop=$useDesktopMode")
                                            if (view != null && !url.isNullOrBlank()) {
                                                val startJs = userScriptBridge.buildInjectionBundle(url, "document_start")
                                                if (startJs.isNotEmpty()) view.evaluateJavascript(startJs, null)
                                            }
                                        }

                                        override fun onPageFinished(view: WebView?, url: String?) {
                                            loadProgress = 100
                                            CookieManager.getInstance().flush()
                                            DiagnosticLog.webview("external_page_finished", url, summary = "platform=$platform desktop=$useDesktopMode")
                                            if (view != null && !url.isNullOrBlank()) {
                                                val endJs = userScriptBridge.buildInjectionBundle(url, "document_end")
                                                if (endJs.isNotEmpty()) view.evaluateJavascript(endJs, null)
                                                val idleJs = userScriptBridge.buildInjectionBundle(url, "document_idle")
                                                if (idleJs.isNotEmpty()) view.evaluateJavascript(idleJs, null)
                                            }
                                            // 天翼云盘登录页为 PC 宽栏布局 + 跨域 #udb_login iframe（内含横向滑块验证）：
                                            // 严禁将 html/body 或 iframe 锁死在 max-width:100vw（否则窄屏直接裁断右侧表单与滑块且无法左右拖动）；
                                            // 仅隐藏左侧装饰图，按实际屏幕宽度允许横向自由滚动与双指缩放，并给跨域 iframe 保留完整展示宽度。
                                            if (platform == "tianyi" && view != null) {
                                                val fitTianyiJs = """(function(){try{
                                                    var iframe=document.getElementById('udb_login')||document.querySelector('iframe[src*="browserId"],iframe[src*="e.189.cn"]');
                                                    if(iframe&&iframe.src){var m=iframe.src.match(/[?&]browserId=([^&]+)/i);if(m)window.__yungetTianyiBrowserId=decodeURIComponent(m[1]);}
                                                    var isLogin=/\/login|e\.189\.cn/i.test(location.href)||!!iframe;
                                                    if(!isLogin)return;
                                                    var sw=Math.max(320,window.screen&&window.screen.width?window.screen.width:360);
                                                    var targetW=520;
                                                    var initScale=sw<targetW?Math.max(0.55,Math.min(0.95,(sw-8)/targetW)):1.0;
                                                    var mvp=document.querySelector('meta[name="viewport"]');
                                                    var vp='width='+targetW+',initial-scale='+initScale.toFixed(2)+',minimum-scale=0.35,maximum-scale=3.0,user-scalable=yes';
                                                    if(mvp){mvp.setAttribute('content',vp);}else if(document.head){var n=document.createElement('meta');n.name='viewport';n.content=vp;document.head.appendChild(n);}
                                                    var styleId='__yunget_tianyi_fit';
                                                    var st=document.getElementById(styleId);
                                                    if(!st&&document.head){st=document.createElement('style');st.id=styleId;document.head.appendChild(st);}
                                                    if(st){st.textContent='html,body{width:auto!important;min-width:100%!important;max-width:none!important;overflow-x:auto!important;overflow-y:auto!important;-webkit-overflow-scrolling:touch!important;margin:0!important;padding:0!important;touch-action:pan-x pan-y pinch-zoom!important;}'
                                                        +'.login-left,.banner,.ad-box,.left-bg,.cloud-banner,.login-banner{display:none!important;}'
                                                        +'.login-content,.login-box,.login-wrap,.login-main,.content-box,.main-content{width:auto!important;min-width:460px!important;max-width:none!important;margin:0 auto!important;padding:8px 12px!important;overflow:visible!important;float:none!important;position:static!important;}'
                                                        +'#udb_login,iframe[src*="e.189.cn"]{min-width:440px!important;width:100%!important;max-width:none!important;min-height:540px!important;margin:0 auto!important;display:block!important;}';}
                                                    if(iframe){iframe.setAttribute('scrolling','auto');}
                                                }catch(e){}})()"""
                                                view.evaluateJavascript(fitTianyiJs, null)
                                                view.postDelayed({
                                                    if (webViewRef === view) view.evaluateJavascript(fitTianyiJs, null)
                                                }, 900L)
                                            }
                                            // 腾讯微云修复：移动版登录回跳 /disk 后 SPA 偶尔渲染为空白页，自动切桌面版重新加载。
                                            if (platform == "weiyun" && !useDesktopMode && isWeiyunSessionTarget(url.orEmpty()) && view != null) {
                                                view.postDelayed({
                                                    if (webViewRef !== view) return@postDelayed
                                                    view.evaluateJavascript("(document.body&&document.body.innerText?document.body.innerText.trim().length:0)") { lenStr ->
                                                        val textLen = lenStr?.trim()?.toIntOrNull() ?: 1
                                                        if (textLen == 0) {
                                                            useDesktopMode = true
                                                            webPageGeneration++
                                                        }
                                                    }
                                                }, 1200L)
                                            }
                                        }

                                        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
                                            DiagnosticLog.webview(
                                                "external_page_error",
                                                request.url?.toString(),
                                                code = error.errorCode,
                                                summary = "platform=$platform main=${request.isForMainFrame} desc=${error.description}",
                                            )
                                            if (request.isForMainFrame) pageError = "网页未能加载，请检查网络后重试。"
                                        }

                                        override fun onReceivedHttpError(view: WebView, request: WebResourceRequest, response: WebResourceResponse) {
                                            DiagnosticLog.webview(
                                                "external_http_error",
                                                request.url?.toString(),
                                                code = response.statusCode,
                                                summary = "platform=$platform main=${request.isForMainFrame}",
                                            )
                                            if (request.isForMainFrame && response.statusCode != 401 && response.statusCode != 403) {
                                                pageError = "网页返回 HTTP ${response.statusCode}，可以重试或改用浏览器。"
                                            }
                                        }

                                        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                                            (view.parent as? ViewGroup)?.removeView(view)
                                            pageError = "网页渲染已停止，请重试。"
                                            return true
                                        }
                                    }
                                    setDownloadListener { url, userAgent, contentDisposition, mimeType, _ ->
                                        val cookie = CookieManager.getInstance().getCookie(url).orEmpty()
                                        val fileName = URLUtil.guessFileName(url, contentDisposition, mimeType)
                                            .ifBlank {
                                                runCatching {
                                                    URLDecoder.decode(url.substringAfterLast('/'), "UTF-8")
                                                }.getOrDefault("")
                                            }
                                        scope.launch {
                                            runCatching {
                                                downloadManager.enqueue(
                                                    url = url,
                                                    fileName = fileName.ifBlank { "download.bin" },
                                                    headers = buildMap {
                                                        if (userAgent.isNotBlank()) put("User-Agent", userAgent)
                                                        if (cookie.isNotBlank()) put("Cookie", cookie)
                                                        put(
                                                            "Referer",
                                                            if (platform == "aliyun") "https://www.alipan.com/" else startUrl,
                                                        )
                                                    },
                                                    platform = platform,
                                                    submission = DownloadSubmissionContext(),
                                                )
                                            }.onSuccess {
                                                SnackbarController.show("已加入下载")
                                                onDownloaded()
                                            }.onFailure {
                                                SnackbarController.show(it.message ?: "下载失败")
                                            }
                                        }
                                    }
                                    loadUrl(startUrl)
                                }
                            },
                        )
                    }
                }
            }
        }
    }

    if (showManualDialog && drive != null) {
        val hint = when (platform) {
            "aliyun" -> "粘贴 refresh_token 或 localStorage 中的 token JSON"
            "pikpak" -> "粘贴 refresh_token / access_token 或 credentials JSON"
            "wopan" -> "粘贴 accessToken 或完整 Cookie"
            else -> "粘贴浏览器中复制的完整 Cookie"
        }
        AlertDialog(
            onDismissRequest = { if (!saving) showManualDialog = false },
            title = { Text("手动导入${drive.title}凭证") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(hint, style = MaterialTheme.typography.bodySmall)
                    OutlinedTextField(
                        value = manualCredential,
                        onValueChange = { manualCredential = it },
                        minLines = 3,
                        maxLines = 6,
                        placeholder = { Text("在此粘贴凭证内容…") },
                        modifier = Modifier.fillMaxWidth(),
                    )
                    OutlinedTextField(
                        value = remark,
                        onValueChange = { remark = it },
                        label = { Text("账号备注（可选）") },
                        placeholder = { Text("如：主号 / 备用号") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    if (existingAccounts.isNotEmpty()) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "保存为新增账号（当前已有 ${existingAccounts.size} 个）",
                                style = MaterialTheme.typography.bodySmall,
                                modifier = Modifier.weight(1f),
                            )
                            Switch(checked = addAsNew, onCheckedChange = { addAsNew = it }, enabled = !saving)
                        }
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = { verifyAndSaveNativeCredential(manualCredential) },
                    enabled = !saving && manualCredential.isNotBlank(),
                ) { Text(if (saving) "校验中…" else "校验并保存") }
            },
            dismissButton = {
                TextButton(onClick = { showManualDialog = false }, enabled = !saving) { Text("取消") }
            },
        )
    }
}
