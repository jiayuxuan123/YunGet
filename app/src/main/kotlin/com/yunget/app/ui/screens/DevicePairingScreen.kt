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
import com.yunget.app.data.security.AndroidKeystoreCredentialCipher
import com.yunget.app.ui.SnackbarController
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.Proxy
import java.net.URLEncoder
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.UUID
import java.util.concurrent.TimeUnit

private const val PAIRING_CIPHER_PURPOSE = "device_pairing"

private data class PairedHost(
    val baseUrl: String,
    val deviceId: String,
    val deviceName: String,
    val pcName: String,
    val deviceToken: String,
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
            .put("pairedAt", host.pairedAt)
        f.parentFile?.mkdirs()
        val tmp = File(f.parentFile, "${f.name}.tmp")
        tmp.writeText(obj.toString(2), Charsets.UTF_8)
        if (!tmp.renameTo(f)) {
            f.delete()
            tmp.renameTo(f)
        }
    }

    fun clear(context: Context) {
        runCatching { file(context).delete() }
    }
}

private val lanClient: OkHttpClient by lazy {
    OkHttpClient.Builder()
        .proxy(Proxy.NO_PROXY)
        .connectTimeout(5, TimeUnit.SECONDS)
        .readTimeout(8, TimeUnit.SECONDS)
        .writeTimeout(8, TimeUnit.SECONDS)
        .build()
}

private fun normalizeLanBaseUrl(raw: String): String {
    val trimmed = raw.trim().trimEnd('/')
    require(trimmed.isNotEmpty()) { "请输入电脑端局域网地址" }
    val withScheme = if (trimmed.startsWith("http://", true) || trimmed.startsWith("https://", true)) {
        trimmed
    } else {
        "http://$trimmed"
    }
    val parsed = requireNotNull(withScheme.toHttpUrlOrNull()) {
        "地址格式无效，例如 http://192.168.1.10:17890"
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
    onFetchFile: (url: String, fileName: String, headers: Map<String, String>, size: Long, expectedSha256: String?) -> Unit = { _, _, _, _, _ -> },
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var pairedHost by remember { mutableStateOf(PairedHostStore.load(context)) }
    var hostInput by remember { mutableStateOf(pairedHost?.baseUrl ?: "") }
    var codeInput by remember { mutableStateOf("") }
    var deviceNameInput by remember { mutableStateOf(Build.MODEL.ifBlank { "Android 手机" }) }
    var pairing by remember { mutableStateOf(false) }
    var loadingReceipts by remember { mutableStateOf(false) }
    var receipts by remember { mutableStateOf<List<DeliveryReceiptItem>>(emptyList()) }
    var statusError by remember { mutableStateOf<String?>(null) }
    var showUnpairConfirm by remember { mutableStateOf(false) }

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
                    lanClient.newCall(req).execute().use { resp ->
                        if (resp.code == 401) error("配对已失效，请重新配对")
                        check(resp.isSuccessful) { "电脑端返回 HTTP ${resp.code}" }
                        val body = resp.body?.string().orEmpty()
                        parseReceipts(body)
                    }
                }
            }
            loadingReceipts = false
            res.onSuccess { list ->
                receipts = list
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
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
                                    Text("连接电脑端", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                                }
                                OutlinedTextField(
                                    value = hostInput,
                                    onValueChange = { hostInput = it; statusError = null },
                                    label = { Text("电脑局域网地址") },
                                    placeholder = { Text("http://192.168.1.10:17890") },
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
                                                    val base = normalizeLanBaseUrl(hostInput)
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
                                                    lanClient.newCall(req).execute().use { resp ->
                                                        if (resp.code == 401) error("配对码无效或已过期")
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
                                                SnackbarController.show("已完成与电脑端配对")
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
                                    text = "设备：${host.deviceName}${if (pairedTimeText.isNotEmpty()) " · $pairedTimeText" else ""}",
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
                                    )
                                    SnackbarController.show("已加入取回队列：$fileName")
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
                    PairedHostStore.clear(context)
                    pairedHost = null
                    receipts = emptyList()
                    statusError = null
                    showUnpairConfirm = false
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
    if (trimmed.isEmpty()) return emptyList()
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
