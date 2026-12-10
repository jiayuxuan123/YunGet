package com.yunget.app.ui.components

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.ManageAccounts
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.yunget.app.ui.items.MultiAccountRow

/**
 * 通用登录页多账号控制卡：
 * - 已有账号时展示「保存为新增账号」开关（默认保护已有主号不被误覆盖）
 * - 支持在登录时顺手填写账号备注
 * - 网页登录场景可选提供「清空当前网页态」按钮，方便在不删除已保存账号的前提下切号重登
 */
@Composable
fun LoginMultiAccountCard(
    existingCount: Int,
    addAsNew: Boolean,
    onAddAsNewChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
    remark: String? = null,
    onRemarkChange: ((String) -> Unit)? = null,
    enabled: Boolean = true,
    compact: Boolean = false,
    onClearWebSession: (() -> Unit)? = null,
) {
    if (existingCount <= 0 && onRemarkChange == null) return
    Card(
        modifier = modifier.fillMaxWidth(),
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
        ),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = if (compact) 8.dp else 10.dp),
            verticalArrangement = Arrangement.spacedBy(if (compact) 6.dp else 8.dp),
        ) {
            if (existingCount > 0) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "保存为新增账号（当前已有 $existingCount 个）",
                            style = MaterialTheme.typography.bodyMedium,
                        )
                        Text(
                            text = if (addAsNew) {
                                "新登录的账号将保留原账号并设为主账号"
                            } else {
                                "关闭时将覆盖当前主账号凭证"
                            },
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Switch(
                        checked = addAsNew,
                        onCheckedChange = onAddAsNewChange,
                        enabled = enabled,
                    )
                }
            }
            if (onRemarkChange != null && remark != null) {
                OutlinedTextField(
                    value = remark,
                    onValueChange = onRemarkChange,
                    label = { Text("账号备注（可选）") },
                    placeholder = { Text("如：主号 / 备用号 / 资源号") },
                    singleLine = true,
                    enabled = enabled,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            if (existingCount > 0 && addAsNew && onClearWebSession != null) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                ) {
                    TextButton(onClick = onClearWebSession, enabled = enabled) {
                        Text("清空网页登录态以登录新号")
                    }
                }
            }
        }
    }
}

/**
 * 通用云盘文件页顶部多账号一键切换条：
 * 当该网盘已保存 >= 2 个账号时自动展示横向账号胶囊条 + 「添加账号」快捷入口。
 */
@Composable
fun CloudAccountSwitcherStrip(
    accounts: List<MultiAccountRow>,
    onSelectPrimary: (String) -> Unit,
    modifier: Modifier = Modifier,
    onAddAccount: (() -> Unit)? = null,
    onManageAccounts: (() -> Unit)? = null,
) {
    if (accounts.size <= 1) return
    Column(modifier = modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 6.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            accounts.forEach { acc ->
                val label = when {
                    acc.remark.isNotBlank() && acc.nickname.isNotBlank() && acc.remark != acc.nickname ->
                        "${acc.remark} (${acc.nickname})"
                    acc.remark.isNotBlank() -> acc.remark
                    acc.nickname.isNotBlank() -> acc.nickname
                    else -> "账号"
                }
                FilterChip(
                    selected = acc.isPrimary,
                    onClick = { if (!acc.isPrimary) onSelectPrimary(acc.id) },
                    label = {
                        Text(
                            text = label,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    },
                )
            }
            if (onAddAccount != null) {
                AssistChip(
                    onClick = onAddAccount,
                    label = { Text("添加账号") },
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.Add,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                        )
                    },
                )
            }
            if (onManageAccounts != null) {
                AssistChip(
                    onClick = onManageAccounts,
                    label = { Text("管理") },
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.ManageAccounts,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                        )
                    },
                )
            }
        }
        HorizontalDivider()
    }
}

/**
 * 通用云盘浏览页多账号容器：
 * 顶部自动挂载 [CloudAccountSwitcherStrip]，并在切换主账号后自动回调 [onReloadRoot] 刷新当前网盘根目录。
 */
@Composable
fun CloudAccountSwitchHost(
    platformKey: String,
    accounts: List<MultiAccountRow>,
    onSelectPrimary: (String) -> Unit,
    onAddAccount: () -> Unit,
    onManageAccounts: (() -> Unit)?,
    onReloadRoot: () -> Unit,
    content: @Composable () -> Unit,
) {
    val primaryId = accounts.firstOrNull { it.isPrimary }?.id ?: accounts.firstOrNull()?.id
    var lastLoadedPrimary by remember(platformKey) { mutableStateOf(primaryId) }
    LaunchedEffect(platformKey, primaryId) {
        if (primaryId != null && primaryId != lastLoadedPrimary) {
            lastLoadedPrimary = primaryId
            onReloadRoot()
        }
    }
    Column(modifier = Modifier.fillMaxSize()) {
        CloudAccountSwitcherStrip(
            accounts = accounts,
            onSelectPrimary = onSelectPrimary,
            onAddAccount = onAddAccount,
            onManageAccounts = onManageAccounts,
        )
        Box(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth(),
        ) {
            content()
        }
    }
}
