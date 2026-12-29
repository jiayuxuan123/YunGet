package com.yunget.app.ui.screens

import android.content.Context
import android.os.Build
import android.text.format.Formatter
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.yunget.app.data.download.LanTlsPinning
import com.yunget.app.data.security.AndroidKeystoreCredentialCipher
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.scanner.rememberQrScanLauncher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.URI
import java.net.URLDecoder
import java.net.URLEncoder
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.UUID

private const val PAIRING_CIPHER_PURPOSE = "device_pairing"

private data class PairedHost(
    val baseUrl: String,
    val deviceId: String,
    val deviceName: String,
    val pcName: String,
    val deviceToken: String,
    val certFingerprint: String = "",
    val pairedAt: Long,
)

private data class DeliveryReceiptItem(
    val deliveryId: String,
    val title: String,
    val fileName: String,
    val status: String,
    val progress: Int,
    val totalBytes: Long,
    val sha256: String,
    val fetchReady: Boolean,
    val error: String,
    val updatedAt: Long,
)

private object PairedHostStore {
    private fun file(context: Context): File = File(context.applicationContext.filesDir, "paired_host.json")
    private fun receiptsFile(context: Context): File = File(context.applicationContext.filesDir, "paired_receipts.json")

    fun load(context: Context): PairedHost? {
        val f = file(context)
        if (!f.isFile) return null
        return runCatching {
            val obj = JSONObject(f.readText(Charsets.UTF_8))
            val storedToken = obj.optString("deviceToken")
            val token = if (storedToken.isNotBlank() && AndroidKeystoreCredentialCipher.shared.isEncrypted(storedToken)) {
                runCatching {
                    AndroidKeystoreCredentialCipher.shared.decrypt(storedToken, PAIRING_CIPHER_PURPOSE)
                }.getOrDefault("")
            } else {
                storedToken
            }
            val baseUrl = obj.optString("baseUrl")
            if (baseUrl.isBlank() || token.isBlank()) return null
            PairedHost(
                baseUrl = baseUrl,
                deviceId = obj.optString("deviceId"),
                deviceName = obj.optString("deviceName"),
                pcName = obj.optString("pcName"),
                deviceToken = token,
                certFingerprint = LanTlsPinning.normalizeFingerprint(obj.optString("certFingerprint")),
                pairedAt = obj.optLong("pairedAt", 0L),
            )
        }.getOrNull()
    }

    fun save(context: Context, host: PairedHost) {
        val f = file(context)
        val encryptedToken = runCatching {
            AndroidKeystoreCredentialCipher.shared.encrypt(host.deviceToken, PAIRING_CIPHER_PURPOSE)
        }.getOrDefault(host.deviceToken)
        val obj = JSONObject()
            .put("baseUrl", host.baseUrl)
            .put("deviceId", host.deviceId)
            .put("deviceName", host.deviceName)
            .put("pcName", host.pcName)
            .put("deviceToken", encryptedToken)
            .put("certFingerprint", LanTlsPinning.normalizeFingerprint(host.certFingerprint))
            .put("pairedAt", host.pairedAt)
        f.parentFile?.mkdirs()
        val tmp = File(f.parentFile, "${f.name}.tmp")
        tmp.writeText(obj.toString(2), Charsets.UTF_8)
        if (!tmp.renameTo(f)) {
            f.delete()
            tmp.renameTo(f)
        }
    }

    fun loadReceipts(context: Context): List<DeliveryReceiptItem> {
        val f = receiptsFile(context)
        if (!f.isFile) return emptyList()
        return runCatching { parseReceipts(f.readText(Charsets.UTF_8)) }.getOrDefault(emptyList())
    }

    fun saveReceipts(context: Context, items: List<DeliveryReceiptItem>) {
        val f = receiptsFile(context)
        val arr = JSONArray()
        items.take(200).forEach { r ->
            arr.put(
                JSONObject()
                    .put("deliveryId", r.deliveryId)
                    .put("title", r.title)
                    .put("fileName", r.fileName)
                    .put("status", r.status)
                    .put("progress", r.progress)
                    .put("totalBytes", r.totalBytes)
                    .put("sha256", r.sha256)
                    .put("fetchReady", r.fetchReady)
                    .put("error", r.error)
                    .put("updatedAt", r.updatedAt)
            )
        }
        runCatching {
            f.parentFile?.mkdirs()
            val tmp = File(f.parentFile, "${f.name}.tmp")
            tmp.writeText(arr.toString(2), Charsets.UTF_8)
            if (!tmp.renameTo(f)) {
                f.delete()
                tmp.renameTo(f)
            }
        }
    }

    fun clear(context: Context) {
        runCatching { file(context).delete() }
        runCatching { receiptsFile(context).delete() }
    }
}

private data class ParsedPairingPayload(
    val url: String = "",
    val code: String = "",
    val certFingerprint: String = "",
)

private fun parsePairingQrOrText(raw: String): ParsedPairingPayload? {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return null
    if (trimmed.startsWith("{")) {
        val obj = runCatching { JSONObject(trimmed) }.getOrNull() ?: return null
        val url = obj.optString("endpoint")
            .ifBlank { obj.optString("lanUrl") }
            .ifBlank { obj.optString("url") }
            .trim()
        val code = obj.optString("code").filter(Char::isDigit).take(6)
        val fp = LanTlsPinning.normalizeFingerprint(
            obj.optString("certFingerprint").ifBlank { obj.optString("fp") }
        )
        if (url.isNotEmpty() || code.isNotEmpty()) {
            return ParsedPairingPayload(url = url, code = code, certFingerprint = fp)
        }
        return null
    }
    if (trimmed.startsWith("yunget-pair://", ignoreCase = true)) {
        val uri = runCatching { URI(trimmed) }.getOrNull() ?: return null
        val params = mutableMapOf<String, String>()
        uri.rawQuery.orEmpty().split("&").forEach { seg ->
            val idx = seg.indexOf('=')
            if (idx > 0) {
                val k = runCatching { URLDecoder.decode(seg.substring(0, idx), "UTF-8") }.getOrNull()
                val v = runCatching { URLDecoder.decode(seg.substring(idx + 1), "UTF-8") }.getOrNull()
                if (!k.isNullOrEmpty() && v != null) {
                    params[k] = v
                }
            }
        }
        val url = params["endpoint"].orEmpty()
            .ifBlank { params["lanUrl"].orEmpty() }
            .ifBlank { params["url"].orEmpty() }
            .trim()
        val code = params["code"].orEmpty().filter(Char::isDigit).take(6)
        val fp = LanTlsPinning.normalizeFingerprint(params["fp"].orEmpty().ifBlank { params["certFingerprint"].orEmpty() })
        if (url.isNotEmpty() || code.isNotEmpty()) {
            return ParsedPairingPayload(url = url, code = code, certFingerprint = fp)
        }
    }
    return null
}

private fun normalizeLanBaseUrl(raw: String, hasTlsPin: Boolean): String {
    val trimmed = raw.trim().trimEnd('/')
    require(trimmed.isNotEmpty()) { "请输入电脑端局域网地址" }
    val withScheme = when {
        trimmed.startsWith("https://", true) -> trimmed
        trimmed.startsWith("http://", true) -> trimmed
        hasTlsPin -> "https://$trimmed"
        else -> "https://$trimmed"
    }
    val parsed = requireNotNull(withScheme.toHttpUrlOrNull()) {
        "地址格式无效，例如 https://192.168.1.10:17891"
    }
    require(parsed.scheme == "http" || parsed.scheme == "https") { "仅支持 http 或 https 地址" }
    return withScheme
}

/**
 * 跨设备配对页面（3.0 M6）：局域网配对电脑端、刷新投递回执、按需取回文件。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DevicePairingScreen(
    onBack: () -> Unit,
    onFetchFile: (url: String, fileName: String, headers: Map<String, String>, size: Long, expectedSha256: String?, certFingerprint: String) -> Unit = { _, _, _, _, _, _ -> },
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var pairedHost by remember { mutableStateOf<PairedHost?>(null) }
    var hostInput by remember { mutableStateOf("") }
    var codeInput by remember { mutableStateOf("") }
    var certFingerprintInput by remember { mutableStateOf("") }
    var deviceNameInput by remember { mutableStateOf(Build.MODEL.ifBlank { "Android 手机" }) }
    var pairing by remember { mutableStateOf(false) }
    var loadingReceipts by remember { mutableStateOf(false) }
    var receipts by remember { mutableStateOf<List<DeliveryReceiptItem>>(emptyList()) }
    var statusError by remember { mutableStateOf<String?>(null) }
    var showUnpairConfirm by remember { mutableStateOf(false) }

    LaunchedEffect(Unit) {
        val (loadedHost, loadedReceipts) = withContext(Dispatchers.IO) {
            PairedHostStore.load(context) to PairedHostStore.loadReceipts(context)
        }
        pairedHost = loadedHost
        if (loadedHost != null) {
            hostInput = loadedHost.baseUrl
            certFingerprintInput = loadedHost.certFingerprint
            receipts = loadedReceipts
        }
    }

    val launchQrScan = rememberQrScanLauncher { scanned ->
        val parsed = parsePairingQrOrText(scanned)
        if (parsed != null) {
            if (parsed.url.isNotEmpty()) hostInput = parsed.url
            if (parsed.code.isNotEmpty()) codeInput = parsed.code
            if (parsed.certFingerprint.isNotEmpty()) certFingerprintInput = parsed.certFingerprint
            statusError = null
            if (parsed.url.isEmpty()) {
                SnackbarController.show("已识别配对码，但未包含电脑局域网地址，请确认电脑端已开启局域网协作")
            } else {
                SnackbarController.show("已识别电脑端配对信息与 TLS 证书指纹")
            }
        } else {
            SnackbarController.show("未识别到有效的云取配对二维码")
        }
    }

    fun refreshReceipts(host: PairedHost) {
        if (loadingReceipts) return
        scope.launch {
            loadingReceipts = true
            statusError = null
            val res = withContext(Dispatchers.IO) {
                runCatching {
                    val req = Request.Builder()
                        .url("${host.baseUrl}/api/v1/receipts")
                        .header("X-YunGet-Token", host.deviceToken)
                        .get()
                        .build()
                    val client = LanTlsPinning.clientFor(host.certFingerprint)
                    client.newCall(req).execute().use { resp ->
                        if (resp.code == 401) error("配对已失效，请重新配对")
                        check(resp.isSuccessful) { "电脑端返回 HTTP ${resp.code}" }
                        val body = resp.body?.string().orEmpty()
                        parseReceipts(body)
                    }
                }
            }
            loadingReceipts = false
            // Guard against concurrent unpair while request was in flight
            if (pairedHost?.deviceToken != host.deviceToken) return@launch
            res.onSuccess { list ->
                receipts = list
                withContext(Dispatchers.IO) { PairedHostStore.saveReceipts(context, list) }
            }.onFailure { e ->
                statusError = e.message ?: "刷新回执失败"
            }
        }
    }

    LaunchedEffect(pairedHost?.baseUrl, pairedHost?.deviceToken) {
        pairedHost?.let { refreshReceipts(it) }
    }

    Scaffold(
        modifier = modifier.fillMaxSize(),
        topBar = {
            TopAppBar(
                title = { Text("跨设备配对") },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    pairedHost?.let { host ->
                        IconButton(
                            enabled = !loadingReceipts,
                            onClick = { refreshReceipts(host) },
                        ) {
                            Icon(Icons.Outlined.Refresh, contentDescription = "刷新回执")
                        }
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.background,
                ),
            )
        },
    ) { innerPadding ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding),
            contentAlignment = Alignment.TopCenter,
        ) {
            LazyColumn(
                modifier = Modifier
                    .widthIn(max = 720.dp)
                    .fillMaxSize(),
                contentPadding = PaddingValues(14.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                val host = pairedHost
                if (host == null) {
                    item(key = "pair_form") {
                        Surface(
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(16.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerLow,
                        ) {
                            Column(
                                modifier = Modifier.padding(16.dp),
                                verticalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
                                    Text(
                                        "连接电脑端",
                                        style = MaterialTheme.typography.titleMedium,
                                        fontWeight = FontWeight.SemiBold,
                                        modifier = Modifier.weight(1f),
                                    )
                                    FilledTonalButton(onClick = launchQrScan, enabled = !pairing) {
                                        Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, modifier = Modifier.size(16.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text("扫码填入")
                                    }
                                }
                                Text(
                                    text = "在电脑端「设置 → 网络与扩展 → 跨设备配对」开启局域网协作后点击「生成 6 位配对码」，支持 HTTPS TLS 证书指纹加密连接。",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                OutlinedTextField(
                                    value = hostInput,
                                    onValueChange = { hostInput = it; statusError = null },
                                    label = { Text("电脑局域网 HTTPS 地址") },
                                    placeholder = { Text("https://192.168.1.10:17891") },
                                    singleLine = true,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                OutlinedTextField(
                                    value = codeInput,
                                    onValueChange = { codeInput = it.filter(Char::isDigit).take(6); statusError = null },
                                    label = { Text("6 位配对码") },
                                    placeholder = { Text("在电脑端查看配对码") },
                                    singleLine = true,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                OutlinedTextField(
                                    value = certFingerprintInput,
                                    onValueChange = { certFingerprintInput = it; statusError = null },
                                    label = { Text("TLS 证书指纹（SHA-256，防中间人）") },
                                    placeholder = { Text("从电脑端复制配对信息或扫码自动填入") },
                                    singleLine = true,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                OutlinedTextField(
                                    value = deviceNameInput,
                                    onValueChange = { deviceNameInput = it },
                                    label = { Text("本机名称") },
                                    singleLine = true,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                statusError?.let { err ->
                                    Text(err, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
                                }
                                Button(
                                    enabled = !pairing && hostInput.isNotBlank() && codeInput.length == 6,
                                    modifier = Modifier.fillMaxWidth(),
                                    onClick = {
                                        scope.launch {
                                            pairing = true
                                            statusError = null
                                            val result = withContext(Dispatchers.IO) {
                                                runCatching {
                                                    val normFp = LanTlsPinning.normalizeFingerprint(certFingerprintInput)
                                                    val base = normalizeLanBaseUrl(hostInput, normFp.isNotEmpty())
                                                    if (base.startsWith("https://", true)) {
                                                        require(normFp.isNotEmpty()) {
                                                            "HTTPS 局域网自签证书需要填写电脑端 TLS 证书指纹（请扫码或从电脑端「复制配对信息」粘贴）"
                                                        }
                                                        require(LanTlsPinning.isValidFingerprint(normFp)) {
                                                            "TLS 证书指纹格式无效（应为 64 位 SHA-256 十六进制字符串）"
                                                        }
                                                    } else if (normFp.isNotEmpty()) {
                                                        require(LanTlsPinning.isValidFingerprint(normFp)) {
                                                            "TLS 证书指纹格式无效（应为 64 位 SHA-256 十六进制字符串）"
                                                        }
                                                    }
                                                    val deviceId = "android-${UUID.randomUUID().toString().take(8)}"
                                                    val devName = deviceNameInput.trim().ifBlank { Build.MODEL.ifBlank { "Android 手机" } }
                                                    val payload = JSONObject()
                                                        .put("code", codeInput.trim())
                                                        .put("deviceId", deviceId)
                                                        .put("deviceName", devName)
                                                    val req = Request.Builder()
                                                        .url("$base/api/v1/pair/complete")
                                                        .post(payload.toString().toRequestBody("application/json; charset=utf-8".toMediaType()))
                                                        .build()
                                                    val client = LanTlsPinning.clientFor(normFp)
                                                    client.newCall(req).execute().use { resp ->
                                                        if (resp.code == 401) error("配对码无效、已过期或错误次数过多已锁定")
                                                        check(resp.isSuccessful) { "配对失败：HTTP ${resp.code}" }
                                                        val obj = JSONObject(resp.body?.string().orEmpty())
                                                        val token = obj.optString("token")
                                                        check(token.isNotBlank()) { "电脑端未返回设备令牌" }
                                                        val paired = PairedHost(
                                                            baseUrl = base,
                                                            deviceId = obj.optString("id").ifBlank { deviceId },
                                                            deviceName = obj.optString("name").ifBlank { devName },
                                                            pcName = base.removePrefix("http://").removePrefix("https://"),
                                                            deviceToken = token,
                                                            certFingerprint = normFp,
                                                            pairedAt = obj.optLong("pairedAt", System.currentTimeMillis() / 1000L),
                                                        )
                                                        PairedHostStore.save(context, paired)
                                                        paired
                                                    }
                                                }
                                            }
                                            pairing = false
                                            result.onSuccess { paired ->
                                                pairedHost = paired
                                                codeInput = ""
                                                SnackbarController.show("已完成加密配对")
                                            }.onFailure { e ->
                                                statusError = e.message ?: "配对失败"
                                            }
                                        }
                                    },
                                ) {
                                    Text(if (pairing) "配对中…" else "完成配对")
                                }
                            }
                        }
                    }
                } else {
                    item(key = "paired_card") {
                        Surface(
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(16.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerLow,
                        ) {
                            Column(
                                modifier = Modifier.padding(16.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Icon(Icons.Outlined.CheckCircle, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
                                    Text("已配对电脑", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                                }
                                Text(
                                    text = host.baseUrl,
                                    style = MaterialTheme.typography.bodyMedium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                val pairedTimeText = remember(host.pairedAt) {
                                    val ms = if (host.pairedAt in 1L..9_999_999_999L) host.pairedAt * 1000L else host.pairedAt
                                    if (ms > 0L) SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.getDefault()).format(Date(ms)) else ""
                                }
                                Text(
                                    text = "设备：${host.deviceName}${if (pairedTimeText.isNotEmpty()) " · $pairedTimeText" else ""}" +
                                        if (host.certFingerprint.isNotEmpty()) " · TLS 已钉扎 (${host.certFingerprint.take(12)}…)" else "",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                statusError?.let { err ->
                                    Text(err, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
                                }
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    FilledTonalButton(
                                        enabled = !loadingReceipts,
                                        onClick = { refreshReceipts(host) },
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(16.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text(if (loadingReceipts) "刷新中…" else "刷新回执")
                                    }
                                    OutlinedButton(
                                        onClick = { showUnpairConfirm = true },
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Icon(Icons.Outlined.Delete, contentDescription = null, modifier = Modifier.size(16.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text("解除配对")
                                    }
                                }
                            }
                        }
                    }

                    item(key = "receipts_header") {
                        Text(
                            text = "投递回执 (${receipts.size})",
                            style = MaterialTheme.typography.titleSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(horizontal = 4.dp),
                        )
                    }

                    if (receipts.isEmpty() && !loadingReceipts) {
                        item(key = "empty_receipts") {
                            Surface(
                                modifier = Modifier.fillMaxWidth(),
                                shape = RoundedCornerShape(14.dp),
                                color = MaterialTheme.colorScheme.surfaceContainerLow,
                            ) {
                                Text(
                                    text = "暂无投递回执",
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(16.dp),
                                )
                            }
                        }
                    } else {
                        items(receipts, key = { it.deliveryId }) { rec ->
                            ReceiptCard(
                                context = context,
                                receipt = rec,
                                onFetch = {
                                    val encodedId = URLEncoder.encode(rec.deliveryId, "UTF-8")
                                    val fetchUrl = "${host.baseUrl}/api/v1/fetch?deliveryId=$encodedId"
                                    val fileName = rec.fileName.ifBlank { rec.title.ifBlank { "relay-${rec.deliveryId}" } }
                                    onFetchFile(
                                        fetchUrl,
                                        fileName,
                                        mapOf("X-YunGet-Token" to host.deviceToken),
                                        if (rec.totalBytes > 0L) rec.totalBytes else -1L,
                                        rec.sha256.ifBlank { null },
                                        host.certFingerprint,
                                    )
                                    SnackbarController.show("已开始取回文件：$fileName")
                                },
                            )
                        }
                    }
                }
            }
        }
    }

    if (showUnpairConfirm) {
        AlertDialog(
            onDismissRequest = { showUnpairConfirm = false },
            title = { Text("解除配对") },
            text = { Text("确定断开与当前电脑端的配对记录？") },
            confirmButton = {
                TextButton(onClick = {
                    pairedHost = null
                    receipts = emptyList()
                    statusError = null
                    showUnpairConfirm = false
                    scope.launch(Dispatchers.IO) { PairedHostStore.clear(context) }
                    SnackbarController.show("已解除配对")
                }) {
                    Text("解除", color = MaterialTheme.colorScheme.error)
                }
            },
            dismissButton = {
                TextButton(onClick = { showUnpairConfirm = false }) { Text("取消") }
            },
        )
    }
}

@Composable
private fun ReceiptCard(
    context: Context,
    receipt: DeliveryReceiptItem,
    onFetch: () -> Unit,
) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLow,
    ) {
        Column(
            modifier = Modifier.padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Icon(
                    imageVector = when {
                        receipt.fetchReady -> Icons.Outlined.CheckCircle
                        receipt.status == "failed" -> Icons.Outlined.Warning
                        else -> Icons.Outlined.Link
                    },
                    contentDescription = null,
                    tint = when {
                        receipt.fetchReady -> MaterialTheme.colorScheme.primary
                        receipt.status == "failed" -> MaterialTheme.colorScheme.error
                        else -> MaterialTheme.colorScheme.onSurfaceVariant
                    },
                    modifier = Modifier.size(20.dp),
                )
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = receipt.fileName.ifBlank { receipt.title.ifBlank { receipt.deliveryId } },
                        style = MaterialTheme.typography.bodyMedium,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    val meta = buildString {
                        append(receiptStatusLabel(receipt.status))
                        if (receipt.progress in 0..100) append(" · ${receipt.progress}%")
                        if (receipt.totalBytes > 0L) {
                            append(" · ")
                            append(Formatter.formatShortFileSize(context, receipt.totalBytes))
                        }
                    }
                    Text(
                        text = meta,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            if (receipt.status == "downloading" && receipt.progress in 0..100) {
                LinearProgressIndicator(
                    progress = { receipt.progress / 100f },
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            if (receipt.error.isNotBlank()) {
                Text(
                    text = receipt.error,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                )
            }
            if (receipt.fetchReady) {
                Button(
                    onClick = onFetch,
                    modifier = Modifier
                        .align(Alignment.End)
                        .heightIn(min = 38.dp),
                ) {
                    Icon(Icons.Outlined.Download, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("取回文件")
                }
            }
        }
    }
}

private fun parseReceipts(raw: String): List<DeliveryReceiptItem> {
    val trimmed = raw.trim()
    if (trimmed.isEmpty() || trimmed.equals("null", ignoreCase = true)) return emptyList()
    val arr = if (trimmed.startsWith("[")) {
        JSONArray(trimmed)
    } else {
        val obj = JSONObject(trimmed)
        obj.optJSONArray("receipts") ?: JSONArray().put(obj)
    }
    return buildList {
        for (i in 0 until arr.length()) {
            val obj = arr.optJSONObject(i) ?: continue
            val id = obj.optString("deliveryId")
            if (id.isBlank()) continue
            add(
                DeliveryReceiptItem(
                    deliveryId = id,
                    title = obj.optString("title"),
                    fileName = obj.optString("fileName"),
                    status = obj.optString("status"),
                    progress = obj.optInt("progress", 0),
                    totalBytes = obj.optLong("totalBytes", 0L),
                    sha256 = obj.optString("sha256"),
                    fetchReady = obj.optBoolean("fetchReady", false),
                    error = obj.optString("error"),
                    updatedAt = obj.optLong("updatedAt", 0L),
                )
            )
        }
    }.sortedByDescending { it.updatedAt }
}

private fun receiptStatusLabel(status: String): String = when (status.lowercase()) {
    "queued" -> "排队中"
    "downloading" -> "下载中"
    "completed" -> "已完成"
    "failed" -> "失败"
    "cancelled" -> "已取消"
    else -> status.ifBlank { "未知状态" }
}
