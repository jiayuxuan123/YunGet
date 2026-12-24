package com.yunget.app.ui.components

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import com.yunget.app.data.backup.WebDavBackup
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.io.IOException
import javax.crypto.AEADBadTagException

internal data class WebDavSyncSelection(
    val includeAccounts: Boolean = true,
    val includeBookmarks: Boolean = true,
    val includeSettings: Boolean = true,
) {
    val anySelected: Boolean get() = includeAccounts || includeBookmarks || includeSettings
}

@Composable
internal fun WebDavBackupDialog(
    onDismiss: () -> Unit,
    exportSnapshot: suspend () -> JSONObject,
    restoreSnapshot: suspend (JSONObject) -> Int,
    initialUrl: String = "",
    initialUser: String = "",
    initialServerPassword: String = "",
    initialBackupPassword: String = "",
    initialRememberCredentials: Boolean = true,
    initialSelection: WebDavSyncSelection = WebDavSyncSelection(),
    onRememberEndpoint: (url: String, user: String) -> Unit = { _, _ -> },
    onRememberCredentials: (remember: Boolean, serverPass: String, backupPass: String) -> Unit = { _, _, _ -> },
    onSelectionChange: (WebDavSyncSelection) -> Unit = {},
    exportSnapshotWithSelection: (suspend (WebDavSyncSelection) -> JSONObject)? = null,
    restoreSnapshotWithSelection: (suspend (JSONObject, WebDavSyncSelection) -> Int)? = null,
) {
    val scope = rememberCoroutineScope()
    var url by remember(initialUrl) { mutableStateOf(initialUrl) }
    var user by remember(initialUser) { mutableStateOf(initialUser) }
    var serverPassword by remember(initialServerPassword) { mutableStateOf(initialServerPassword) }
    var backupPassword by remember(initialBackupPassword) { mutableStateOf(initialBackupPassword) }
    var rememberCredentials by remember(initialRememberCredentials) { mutableStateOf(initialRememberCredentials) }
    var selection by remember(initialSelection) { mutableStateOf(initialSelection) }
    var pendingRestore by remember { mutableStateOf<JSONObject?>(null) }
    var active by remember { mutableStateOf(false) }
    var result by remember { mutableStateOf("") }
    val ready = url.isNotBlank() && backupPassword.length >= 8 && selection.anySelected && !active

    fun persistChoices() {
        onRememberEndpoint(url.trim(), user.trim())
        onRememberCredentials(
            rememberCredentials,
            if (rememberCredentials) serverPassword else "",
            if (rememberCredentials) backupPassword else "",
        )
        onSelectionChange(selection)
    }

    fun run(operation: suspend () -> String) {
        active = true
        result = "正在处理…"
        scope.launch {
            try {
                result = operation()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: AEADBadTagException) {
                result = "备份口令错误或密文已损坏"
            } catch (_: IOException) {
                result = "无法连接 WebDAV，请检查地址、网络和证书"
            } catch (_: org.json.JSONException) {
                result = "无法读取该备份内容"
            } catch (failure: Exception) {
                result = failure.message ?: "备份操作失败：${failure.javaClass.simpleName}"
            } finally {
                active = false
            }
        }
    }

    val snapshot = pendingRestore
    if (snapshot != null) {
        val primaryCount = snapshot.optJSONArray("accounts")?.length() ?: 0
        val extraCount = snapshot.optJSONArray("extraAccounts")?.length() ?: 0
        val bookmarkArr = snapshot.optJSONArray("bookmarks")
        val bookmarkCount = bookmarkArr?.length() ?: 0
        val pinnedCount = if (bookmarkArr != null) {
            (0 until bookmarkArr.length()).count { bookmarkArr.optJSONObject(it)?.optBoolean("homePinned", false) == true }
        } else 0
        val hasSettings = snapshot.optJSONObject("downloadSettings") != null
        val summaryParts = buildList {
            if (primaryCount + extraCount > 0) add("${primaryCount + extraCount} 个网盘账号")
            if (bookmarkCount > 0) {
                add(if (pinnedCount > 0) "$bookmarkCount 条收藏（含 $pinnedCount 个主页快捷方式）" else "$bookmarkCount 条收藏链接")
            }
            if (hasSettings) add("下载与引擎设置")
        }.ifEmpty { listOf("0 项内容") }.joinToString("、")
        AlertDialog(
            onDismissRequest = { if (!active) pendingRestore = null },
            title = { Text("恢复 WebDAV 备份") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("检测到 $summaryParts。将按下方勾选项合并/更新到本机：")
                    SyncCheckRow("网盘账号登录态", selection.includeAccounts, !active) { checked ->
                        selection = selection.copy(includeAccounts = checked)
                        onSelectionChange(selection)
                    }
                    SyncCheckRow("收藏夹与主页快捷方式", selection.includeBookmarks, !active) { checked ->
                        selection = selection.copy(includeBookmarks = checked)
                        onSelectionChange(selection)
                    }
                    SyncCheckRow("下载与引擎设置", selection.includeSettings, !active) { checked ->
                        selection = selection.copy(includeSettings = checked)
                        onSelectionChange(selection)
                    }
                    if (result.isNotBlank() && (active || result != "备份已解密，请确认恢复")) {
                        Text(result)
                    }
                }
            },
            confirmButton = {
                TextButton(
                    enabled = !active && selection.anySelected,
                    onClick = {
                        run {
                            val restoredAccounts = if (restoreSnapshotWithSelection != null) {
                                restoreSnapshotWithSelection(snapshot, selection)
                            } else {
                                restoreSnapshot(snapshot)
                            }
                            pendingRestore = null
                            buildString {
                                append("已恢复：")
                                val done = buildList {
                                    if (selection.includeAccounts) add("$restoredAccounts 个账号")
                                    if (selection.includeBookmarks && bookmarkCount > 0) add("$bookmarkCount 条收藏与主页快捷方式")
                                    if (selection.includeSettings && hasSettings) add("下载设置")
                                }
                                append(done.ifEmpty { listOf("所选内容") }.joinToString("、"))
                            }
                        }
                    }
                ) { Text(if (active) "恢复中…" else "确认恢复") }
            },
            dismissButton = {
                TextButton(enabled = !active, onClick = { pendingRestore = null }) { Text("取消") }
            },
        )
    } else {
        AlertDialog(
            onDismissRequest = { if (!active) onDismiss() },
            title = { Text("WebDAV 加密同步") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(
                        "在手机和电脑填写同一个 HTTPS 文件地址，即可按勾选项加密同步。勾选记忆后应用密码与备份口令仅在本机硬件加密存储。",
                        style = MaterialTheme.typography.bodySmall,
                    )
                    OutlinedTextField(url, { url = it }, Modifier.fillMaxWidth(), enabled = !active, singleLine = true,
                        label = { Text("备份文件地址") })
                    OutlinedTextField(user, { user = it }, Modifier.fillMaxWidth(), enabled = !active, singleLine = true,
                        label = { Text("WebDAV 用户名") })
                    OutlinedTextField(serverPassword, { serverPassword = it }, Modifier.fillMaxWidth(), enabled = !active,
                        singleLine = true, label = { Text("WebDAV 应用密码") }, visualTransformation = PasswordVisualTransformation())
                    OutlinedTextField(backupPassword, { backupPassword = it }, Modifier.fillMaxWidth(), enabled = !active,
                        singleLine = true, label = { Text("备份口令（至少 8 位）") }, visualTransformation = PasswordVisualTransformation())
                    SyncCheckRow(
                        label = "本机加密记住应用密码与备份口令",
                        checked = rememberCredentials,
                        enabled = !active,
                    ) { checked ->
                        rememberCredentials = checked
                        if (!checked) onRememberCredentials(false, "", "")
                    }
                    Text(
                        "备份 / 同步内容",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.padding(top = 2.dp),
                    )
                    SyncCheckRow("网盘账号登录态", selection.includeAccounts, !active) { checked ->
                        selection = selection.copy(includeAccounts = checked)
                        onSelectionChange(selection)
                    }
                    SyncCheckRow("收藏夹与主页快捷方式", selection.includeBookmarks, !active) { checked ->
                        selection = selection.copy(includeBookmarks = checked)
                        onSelectionChange(selection)
                    }
                    SyncCheckRow("下载与引擎设置", selection.includeSettings, !active) { checked ->
                        selection = selection.copy(includeSettings = checked)
                        onSelectionChange(selection)
                    }
                    if (result.isNotBlank()) Text(result, style = MaterialTheme.typography.bodySmall)
                }
            },
            confirmButton = {
                TextButton(enabled = ready, onClick = {
                    persistChoices()
                    run {
                        val payload = if (exportSnapshotWithSelection != null) {
                            exportSnapshotWithSelection(selection)
                        } else {
                            exportSnapshot()
                        }
                        WebDavBackup(url, user, serverPassword).upload(payload, backupPassword)
                        val done = buildList {
                            if (selection.includeAccounts) add("账号")
                            if (selection.includeBookmarks) add("收藏与主页快捷方式")
                            if (selection.includeSettings) add("设置")
                        }.joinToString("、")
                        "已上传加密备份（含$done）"
                    }
                }) { Text("上传备份") }
            },
            dismissButton = {
                TextButton(enabled = !active, onClick = onDismiss) { Text("关闭") }
                TextButton(enabled = ready, onClick = {
                    persistChoices()
                    run {
                        pendingRestore = WebDavBackup(url, user, serverPassword).download(backupPassword)
                        "备份已解密，请确认恢复"
                    }
                }) { Text("读取备份") }
            },
        )
    }
}

@Composable
private fun SyncCheckRow(
    label: String,
    checked: Boolean,
    enabled: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = enabled) { onCheckedChange(!checked) },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Checkbox(checked = checked, onCheckedChange = null, enabled = enabled)
        Text(label, style = MaterialTheme.typography.bodyMedium)
    }
}
