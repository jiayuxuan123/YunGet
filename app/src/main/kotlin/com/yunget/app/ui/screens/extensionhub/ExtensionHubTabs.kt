package com.yunget.app.ui.screens.extensionhub

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

/**
 * 扩展中心顶部状态过滤胶囊（全部 / 已启用 / 已禁用 / 可更新）。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MyProfileFilterBar(
    selected: String,
    onSelect: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val options = listOf(
        "" to "全部",
        "enabled" to "已启用",
        "disabled" to "已禁用",
        "updatable" to "可更新",
    )
    FlowRow(
        modifier = modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        options.forEach { (key, label) ->
            FilterChip(
                selected = selected == key,
                onClick = { onSelect(key) },
                label = { Text(label) },
            )
        }
    }
}

/**
 * 零噪音扩展列表行：仅显示中文名称、版本、来源与状态徽标、一句话功能描述与开关。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ZeroNoiseExtensionRow(
    model: ExtensionRowUiModel,
    busy: Boolean = false,
    onOpenDetail: () -> Unit,
    onToggle: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    Card(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
        onClick = onOpenDetail,
    ) {
        Column(Modifier.fillMaxWidth().padding(14.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text(
                            text = model.displayName,
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                        if (model.versionText.isNotEmpty()) {
                            Text(
                                text = model.versionText,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    Spacer(Modifier.height(4.dp))
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        MiniBadge(
                            text = model.sourceBadge,
                            container = MaterialTheme.colorScheme.surfaceContainerHighest,
                            content = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        val (sc, st) = when (model.statusBadge) {
                            "运行中" -> MaterialTheme.colorScheme.tertiaryContainer to MaterialTheme.colorScheme.onTertiaryContainer
                            "需关注" -> MaterialTheme.colorScheme.errorContainer to MaterialTheme.colorScheme.onErrorContainer
                            else -> MaterialTheme.colorScheme.secondaryContainer to MaterialTheme.colorScheme.onSecondaryContainer
                        }
                        MiniBadge(text = model.statusBadge, container = sc, content = st)
                    }
                }
                Switch(
                    checked = model.enabled,
                    onCheckedChange = onToggle,
                    enabled = !busy,
                )
            }
            Spacer(Modifier.height(6.dp))
            Text(
                text = model.summary,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

/**
 * 扩展详情卡片（用于底部详情抽屉）：技术标识、SHA-256、中文权限与回滚统一下沉至此。
 */
@Composable
fun ExtensionDetailCardContent(
    detail: ExtensionDetailUiModel,
    onToggleCap: (String) -> Unit,
    onRollback: () -> Unit,
    onUninstall: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier.fillMaxWidth().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Text(
            text = detail.row.displayName,
            style = MaterialTheme.typography.titleLarge,
            fontWeight = FontWeight.Bold,
        )
        Text(
            text = detail.row.summary,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        HorizontalDivider()
        Text("权限与安全", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
        if (detail.capabilities.isEmpty()) {
            Text("当前未申请额外敏感权限", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        } else {
            detail.capabilities.forEach { cap ->
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(cap.title, style = MaterialTheme.typography.bodyMedium)
                        Text(cap.description, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    OutlinedButton(onClick = { onToggleCap(cap.key) }) {
                        Text(if (cap.highRisk) "确认授权" else "管理")
                    }
                }
            }
        }
        HorizontalDivider()
        Text("版本与校验", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
        Text("来源：${detail.row.sourceBadge} · 版本：${detail.row.versionText}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text("标识：${detail.technicalId}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        if (detail.sha256.isNotBlank()) {
            Text("SHA-256：${detail.sha256.take(20)}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            if (detail.canRollback) {
                Button(onClick = onRollback) { Text("回滚上一版") }
            }
            OutlinedButton(onClick = onUninstall) { Text("卸载扩展") }
        }
    }
}

/**
 * 外部打开 / 拖拽安装预览卡片。
 */
@Composable
fun InstallPreviewCard(
    preview: InstallPreviewUiModel,
    onConfirm: () -> Unit,
    onCancel: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Card(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
    ) {
        Column(Modifier.fillMaxWidth().padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(preview.fileName, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
            MiniBadge(
                text = preview.formatLabel,
                container = MaterialTheme.colorScheme.primaryContainer,
                content = MaterialTheme.colorScheme.onPrimaryContainer,
            )
            Text(preview.trustLabel, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurface)
            Text(preview.riskSummary, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = onCancel, modifier = Modifier.weight(1f)) { Text("取消") }
                Button(onClick = onConfirm, enabled = preview.allowInstall, modifier = Modifier.weight(1f)) {
                    Text(if (preview.allowInstall) "确认安装" else "暂不支持")
                }
            }
        }
    }
}

@Composable
private fun MiniBadge(
    text: String,
    container: androidx.compose.ui.graphics.Color,
    content: androidx.compose.ui.graphics.Color,
) {
    Surface(
        shape = RoundedCornerShape(8.dp),
        color = container,
    ) {
        Text(
            text = text,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
            style = MaterialTheme.typography.labelSmall,
            color = content,
        )
    }
}
