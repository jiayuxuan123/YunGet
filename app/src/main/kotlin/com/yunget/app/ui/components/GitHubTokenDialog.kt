package com.yunget.app.ui.components

import android.content.ClipboardManager
import android.content.Context
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import com.yunget.app.data.network.GitHubApi
import com.yunget.app.data.network.GitHubResponseCache
import com.yunget.app.data.network.GitHubTokenStore
import com.yunget.app.data.network.TokenCheck
import com.yunget.app.ui.SnackbarController
import kotlinx.coroutines.launch

/**
 * GitHub Personal Access Token 配置弹窗。
 *
 * - 使用 [GitHubTokenStore]（Android Keystore AES-GCM）加密落盘，不回显已有明文 Token；
 * - 保存前自动调 `GET /user` 校验有效性，拦住无效令牌（避免后续公开仓库全量 401）；
 * - 校验遇到网络超时/被墙时提供「仍要保存」兜底，不锁死离线/弱网用户。
 */
@Composable
fun GitHubTokenDialog(
    onDismiss: () -> Unit,
    onChanged: () -> Unit = {},
) {
    val context = LocalContext.current
    val uriHandler = LocalUriHandler.current
    val scope = rememberCoroutineScope()

    var hasExisting by remember { mutableStateOf(GitHubTokenStore.hasToken(context)) }
    var draft by remember { mutableStateOf("") }
    var showToken by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var errorMsg by remember { mutableStateOf<String?>(null) }
    var allowForceSave by remember { mutableStateOf(false) }

    fun saveToken(token: String, label: String?) {
        GitHubTokenStore.setToken(context, token)
        GitHubResponseCache.clear()
        hasExisting = GitHubTokenStore.hasToken(context)
        onChanged()
        SnackbarController.show(
            if (!label.isNullOrBlank()) {
                "已保存 GitHub Token（@$label），限额已提升至 5000 次/小时"
            } else {
                "已保存 GitHub Token，限额已提升至 5000 次/小时"
            }
        )
        onDismiss()
    }

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text("GitHub Personal Access Token") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    text = if (hasExisting) {
                        "当前状态：已加密配置（API 限额 5000 次/小时）。为保障安全不回显原令牌，输入新令牌保存即可覆盖。"
                    } else {
                        "当前状态：未配置（匿名限额 60 次/小时/IP）。填入只读 Personal Access Token（ghp_... 或 github_pat_...）可提升至 5000 次/小时，并支持 WebDAV 跨设备同步。"
                    },
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                OutlinedTextField(
                    value = draft,
                    onValueChange = {
                        draft = it
                        errorMsg = null
                        allowForceSave = false
                    },
                    modifier = Modifier.fillMaxWidth(),
                    singleLine = true,
                    enabled = !busy,
                    label = { Text("Personal Access Token") },
                    placeholder = { Text("ghp_... 或 github_pat_...") },
                    visualTransformation = if (showToken) VisualTransformation.None else PasswordVisualTransformation(),
                    trailingIcon = {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            IconButton(
                                enabled = !busy,
                                onClick = {
                                    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                                    val clip = cm?.primaryClip?.getItemAt(0)?.coerceToText(context)?.toString()?.trim().orEmpty()
                                    if (clip.isNotBlank()) {
                                        draft = clip
                                        errorMsg = null
                                        allowForceSave = false
                                    } else {
                                        SnackbarController.show("剪贴板为空")
                                    }
                                },
                            ) {
                                Icon(Icons.Outlined.ContentPaste, contentDescription = "粘贴")
                            }
                            IconButton(onClick = { showToken = !showToken }) {
                                Icon(
                                    imageVector = if (showToken) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                                    contentDescription = if (showToken) "隐藏" else "显示",
                                )
                            }
                        }
                    },
                )
                if (!errorMsg.isNullOrBlank()) {
                    Text(
                        text = errorMsg!!,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    OutlinedButton(
                        enabled = !busy,
                        onClick = {
                            runCatching {
                                uriHandler.openUri("https://github.com/settings/tokens/new?description=YunGet")
                            }.onFailure {
                                SnackbarController.show("无法打开浏览器")
                            }
                        },
                    ) {
                        Icon(Icons.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("去 GitHub 创建")
                    }
                    if (hasExisting) {
                        TextButton(
                            enabled = !busy,
                            onClick = {
                                GitHubTokenStore.setToken(context, null)
                                GitHubResponseCache.clear()
                                hasExisting = false
                                onChanged()
                                SnackbarController.show("已清除 GitHub Token，恢复匿名访问")
                                onDismiss()
                            },
                        ) {
                            Text("清除令牌", color = MaterialTheme.colorScheme.error)
                        }
                    }
                }
            }
        },
        confirmButton = {
            if (allowForceSave) {
                Button(
                    enabled = !busy && draft.trim().isNotBlank(),
                    onClick = { saveToken(draft.trim(), null) },
                ) {
                    Text("跳过校验直接保存")
                }
            } else {
                Button(
                    enabled = !busy && draft.trim().isNotBlank(),
                    onClick = {
                        val candidate = draft.trim()
                        busy = true
                        errorMsg = null
                        scope.launch {
                            val check = GitHubApi().validateToken(candidate)
                            busy = false
                            when (check) {
                                is TokenCheck.Valid -> saveToken(candidate, check.login)
                                TokenCheck.Invalid -> {
                                    errorMsg = "GitHub 返回 401：该 Token 无效或已过期，请检查后重试"
                                }
                                TokenCheck.Unknown -> {
                                    errorMsg = "当前无法直连 GitHub 校验（可能网络波动或未开代理），可点击「跳过校验直接保存」"
                                    allowForceSave = true
                                }
                            }
                        }
                    },
                ) {
                    if (busy) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = MaterialTheme.colorScheme.onPrimary,
                        )
                        Spacer(Modifier.width(6.dp))
                    }
                    Text(if (busy) "校验中…" else "校验并保存")
                }
            }
        },
        dismissButton = {
            TextButton(enabled = !busy, onClick = onDismiss) {
                Text("取消")
            }
        },
    )
}
