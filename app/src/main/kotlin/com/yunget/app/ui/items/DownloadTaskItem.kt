package com.yunget.app.ui.items

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.SizeTransform
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.InsertDriveFile
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Pause
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.SystemUpdate
import androidx.compose.material.icons.outlined.VerifiedUser
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.download.DownloadStats
import com.yunget.app.ui.components.FileNameText
import com.yunget.app.ui.preview.PreviewKind
import com.yunget.app.ui.preview.PreviewTypes
import com.yunget.app.ui.theme.effectsDefault
import com.yunget.app.ui.theme.effectsFast
import com.yunget.app.ui.theme.spatialDefault
import com.yunget.app.ui.theme.spatialFast
import com.yunget.app.ui.theme.LocalUiMetrics
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

/** 列表结构只依赖这些低频字段；字节数、速度与曲线不进入页面的订阅。 */
@Immutable
internal data class DownloadTaskListItem(
    val id: Long,
    val fileName: String,
    val status: Int,
    val hasSavedFile: Boolean,
) {
    val isCompleted: Boolean get() = status == DownloadTaskEntity.STATUS_COMPLETED
    val isActive: Boolean get() = status == DownloadTaskEntity.STATUS_DOWNLOADING ||
        status == DownloadTaskEntity.STATUS_PENDING
    val isResumable: Boolean get() = status == DownloadTaskEntity.STATUS_PAUSED ||
        status == DownloadTaskEntity.STATUS_FAILED
}

internal fun DownloadTaskEntity.toDownloadListItem() = DownloadTaskListItem(
    id = id,
    fileName = fileName,
    status = status,
    hasSavedFile = savePath.isNotBlank(),
)

/** 普通任务和目录内任务共用同一组操作，避免目录内缺少详情、安装或视频预览入口。 */
@Composable
internal fun DownloadTaskItem(
    item: DownloadTaskListItem,
    tasksById: StateFlow<Map<Long, DownloadTaskEntity>>,
    stats: StateFlow<Map<Long, DownloadStats>>,
    onPause: (Long) -> Unit,
    onResume: (Long) -> Unit,
    onOpen: (Long) -> Unit,
    onInstall: (Long) -> Unit,
    onDetails: (Long) -> Unit,
    onRemove: (Long) -> Unit,
    modifier: Modifier = Modifier,
    inFolder: Boolean = false,
    onCheckHash: ((Long) -> Unit)? = null,
) {
    val ui = LocalUiMetrics.current
    if (item.isCompleted && item.hasSavedFile) {
        CompletedFileRow(item, tasksById, inFolder, onOpen, onInstall, onDetails, onRemove, onCheckHash, modifier)
        return
    }
    val name = if (inFolder) item.fileName.substringAfter('/') else item.fileName
    val dark = MaterialTheme.colorScheme.background.luminance() < 0.5f
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        color = if (dark) MaterialTheme.colorScheme.surfaceContainerLow else MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (dark) 0.55f else 0.45f)),
    ) {
        BoxWithConstraints(modifier = Modifier.fillMaxWidth()) {
            val stacked = maxWidth < 300.dp || LocalDensity.current.fontScale > 1.25f
            Column(
                modifier = Modifier.padding(vertical = ui.space(14.dp)),
                verticalArrangement = Arrangement.spacedBy(ui.space(10.dp)),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(start = 12.dp, end = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    com.yunget.app.ui.components.FileTypeIconBadge(
                        fileName = name, isDir = false, size = 40.dp, iconSize = 23.dp,
                        shape = RoundedCornerShape(12.dp),
                    )
                    Spacer(Modifier.width(12.dp))
                    Column(
                        modifier = Modifier.weight(1f).padding(end = 8.dp),
                        verticalArrangement = Arrangement.spacedBy(3.dp),
                    ) {
                        FileNameText(
                            text = name, style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.SemiBold, maxLines = 2,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                        Text(
                            text = DownloadTaskEntity.statusText(item.status),
                            style = MaterialTheme.typography.labelMedium,
                            color = when {
                                item.status == DownloadTaskEntity.STATUS_FAILED -> MaterialTheme.colorScheme.error
                                item.isActive -> MaterialTheme.colorScheme.primary
                                else -> MaterialTheme.colorScheme.onSurfaceVariant
                            },
                        )
                    }
                    if (!stacked && (item.isActive || item.isResumable)) {
                        val (icon, action) = when {
                            item.isActive -> Icons.Outlined.Pause to "暂停"
                            item.status == DownloadTaskEntity.STATUS_FAILED -> Icons.Outlined.Refresh to "重试"
                            else -> Icons.Outlined.PlayArrow to "继续"
                        }
                        FilledTonalIconButton(
                            onClick = { if (item.isActive) onPause(item.id) else onResume(item.id) },
                            modifier = Modifier.size(48.dp),
                        ) {
                            Icon(icon, contentDescription = "$action $name")
                        }
                    }
                    TaskOverflow(item, false, onOpen, onRemove, onCheckHash, onDetails)
                }
                Column(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    if (item.isCompleted) DownloadCompletionBanner(item)
                    DownloadTaskProgress(item.id, item.status, tasksById, stats)
                    if (stacked && (item.isActive || item.isResumable)) {
                        val (icon, action) = when {
                            item.isActive -> Icons.Outlined.Pause to "暂停"
                            item.status == DownloadTaskEntity.STATUS_FAILED -> Icons.Outlined.Refresh to "重试"
                            else -> Icons.Outlined.PlayArrow to "继续"
                        }
                        FilledTonalButton(
                            onClick = { if (item.isActive) onPause(item.id) else onResume(item.id) },
                            modifier = Modifier.heightIn(min = 48.dp).semantics { contentDescription = "$action $name" },
                            shape = MaterialTheme.shapes.medium,
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 8.dp),
                        ) {
                            Icon(icon, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text(action, style = MaterialTheme.typography.labelLarge)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun CompletedFileRow(
    item: DownloadTaskListItem,
    tasksById: StateFlow<Map<Long, DownloadTaskEntity>>,
    inFolder: Boolean,
    onOpen: (Long) -> Unit,
    onInstall: (Long) -> Unit,
    onDetails: (Long) -> Unit,
    onRemove: (Long) -> Unit,
    onCheckHash: ((Long) -> Unit)?,
    modifier: Modifier,
) {
    val name = if (inFolder) item.fileName.substringAfter('/') else item.fileName
    val sizeFlow = remember(tasksById, item.id) {
        tasksById.map { index -> index[item.id]?.let { it.totalSize.takeIf { n -> n > 0 } ?: it.downloadedSize } }
            .distinctUntilChanged()
    }
    val size by sizeFlow.collectAsState(initial = tasksById.value[item.id]?.let {
        it.totalSize.takeIf { n -> n > 0 } ?: it.downloadedSize
    })
    val ext = name.substringAfterLast('.', "").takeIf { it.length in 1..8 && it.all(Char::isLetterOrDigit) }
    val install = ext.equals("apk", ignoreCase = true)
    val action = when {
        install -> "安装"
        PreviewTypes.kindOf(name) == PreviewKind.VIDEO -> "预览"
        else -> "打开"
    }
    val metadata = listOfNotNull(ext?.uppercase(), size?.let { formatDownloadSize(it) }).joinToString("  ·  ")
    val dark = MaterialTheme.colorScheme.background.luminance() < 0.5f
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        color = if (dark) MaterialTheme.colorScheme.surfaceContainerLow else MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (dark) 0.55f else 0.45f)),
    ) {
        BoxWithConstraints(Modifier.fillMaxWidth().padding(start = 12.dp, end = 4.dp, top = 12.dp, bottom = 12.dp)) {
            val stacked = maxWidth < 266.dp || LocalDensity.current.fontScale > 1.25f
            val primary: @Composable () -> Unit = {
                TextButton(
                    onClick = { if (install) onInstall(item.id) else onOpen(item.id) },
                    modifier = Modifier.heightIn(min = 48.dp).semantics { contentDescription = "$action $name" },
                    shape = RoundedCornerShape(10.dp),
                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 8.dp),
                ) { Text(action, style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.SemiBold) }
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                com.yunget.app.ui.components.FileTypeIconBadge(
                    fileName = name, isDir = false, size = 40.dp, iconSize = 23.dp, shape = RoundedCornerShape(12.dp),
                )
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f).padding(end = 8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    FileNameText(
                        text = name, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurface, maxLines = 2,
                    )
                    Text(metadata, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (stacked) primary()
                }
                if (!stacked) primary()
                TaskOverflow(item, install, onOpen, onRemove, onCheckHash, onDetails)
            }
        }
    }
}

@Composable
private fun TaskOverflow(
    item: DownloadTaskListItem,
    install: Boolean,
    onOpen: (Long) -> Unit,
    onRemove: (Long) -> Unit,
    onCheckHash: ((Long) -> Unit)?,
    onDetails: ((Long) -> Unit)?,
) {
    var showMore by remember(item.id) { mutableStateOf(false) }
    Box {
        IconButton(onClick = { showMore = true }, modifier = Modifier.size(48.dp)) {
            Icon(
                Icons.Outlined.MoreVert,
                contentDescription = "更多操作 ${item.fileName}",
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        DropdownMenu(expanded = showMore, onDismissRequest = { showMore = false }) {
            if (onDetails != null) {
                DropdownMenuItem(text = { Text("任务详情") }, onClick = {
                    showMore = false
                    onDetails(item.id)
                })
            }
            if (install) {
                DropdownMenuItem(text = { Text("打开文件") }, onClick = {
                    showMore = false
                    onOpen(item.id)
                })
            }
            if (item.isCompleted && item.hasSavedFile && onCheckHash != null) {
                DropdownMenuItem(
                    text = { Text("校验文件哈希") },
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.VerifiedUser,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                        )
                    },
                    onClick = {
                        showMore = false
                        onCheckHash(item.id)
                    },
                )
            }
            DropdownMenuItem(text = { Text("删除任务") }, onClick = {
                showMore = false
                onRemove(item.id)
            })
        }
    }
}

internal data class DownloadCompletionHint(
    val title: String,
    val detail: String,
    val available: Boolean,
)

internal fun downloadCompletionHint(fileName: String, hasSavedFile: Boolean): DownloadCompletionHint {
    if (!hasSavedFile) {
        return DownloadCompletionHint(
            title = "任务已完成，但本地文件已不存在",
            detail = "可删除这条记录；需要文件时请重新添加来源",
            available = false,
        )
    }
    return when {
        fileName.endsWith(".apk", ignoreCase = true) -> DownloadCompletionHint(
            title = "下载完成，可以安装",
            detail = "安装包已保存到本地",
            available = true,
        )
        PreviewTypes.kindOf(fileName) == PreviewKind.VIDEO -> DownloadCompletionHint(
            title = "下载完成，可以预览",
            detail = "视频文件已保存到本地",
            available = true,
        )
        else -> DownloadCompletionHint(
            title = "下载完成，可以打开",
            detail = "文件已保存到本地",
            available = true,
        )
    }
}

@Composable
private fun DownloadCompletionBanner(item: DownloadTaskListItem) {
    val hint = remember(item.fileName, item.hasSavedFile) {
        downloadCompletionHint(item.fileName, item.hasSavedFile)
    }
    val container = if (hint.available) {
        MaterialTheme.colorScheme.tertiaryContainer
    } else {
        MaterialTheme.colorScheme.surfaceContainerHigh
    }
    val content = if (hint.available) {
        MaterialTheme.colorScheme.onTertiaryContainer
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }
    Surface(
        modifier = Modifier.fillMaxWidth(),
        color = container,
        contentColor = content,
        shape = RoundedCornerShape(10.dp),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
            horizontalArrangement = Arrangement.spacedBy(9.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(
                imageVector = Icons.Outlined.CheckCircle,
                contentDescription = null,
                modifier = Modifier.size(20.dp),
            )
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(hint.title, style = MaterialTheme.typography.titleSmall)
                Text(
                    hint.detail,
                    style = MaterialTheme.typography.bodySmall,
                    color = content.copy(alpha = 0.82f),
                )
            }
        }
    }
}

@Composable
internal fun DownloadTaskStatus(status: Int) {
    val colors = MaterialTheme.colorScheme
    val container by animateColorAsState(
        targetValue = when (status) {
            DownloadTaskEntity.STATUS_DOWNLOADING -> colors.primaryContainer
            DownloadTaskEntity.STATUS_FAILED -> colors.errorContainer
            DownloadTaskEntity.STATUS_COMPLETED -> colors.tertiaryContainer
            else -> colors.surfaceContainerHigh
        },
        animationSpec = effectsDefault(),
        label = "downloadStatusContainer",
    )
    val foreground by animateColorAsState(
        targetValue = when (status) {
            DownloadTaskEntity.STATUS_DOWNLOADING -> colors.onPrimaryContainer
            DownloadTaskEntity.STATUS_FAILED -> colors.onErrorContainer
            DownloadTaskEntity.STATUS_COMPLETED -> colors.onTertiaryContainer
            else -> colors.onSurfaceVariant
        },
        animationSpec = effectsFast(),
        label = "downloadStatusForeground",
    )
    Surface(color = container, contentColor = foreground, shape = RoundedCornerShape(6.dp)) {
        AnimatedContent(
            targetState = status,
            transitionSpec = {
                (fadeIn(effectsDefault()) + scaleIn(spatialFast(), initialScale = 0.94f))
                    .togetherWith(fadeOut(effectsFast()))
                    .using(SizeTransform { _, _ -> spatialDefault() })
            },
            label = "downloadStatus",
        ) { displayedStatus ->
            Text(
                text = DownloadTaskEntity.statusText(displayedStatus),
                style = MaterialTheme.typography.labelMedium,
                modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
            )
        }
    }
}

@Immutable
private data class TaskProgress(
    val total: Long,
    val downloaded: Long,
    val averageSpeed: Long,
    val error: String,
    val pipelineStage: String,
)

private fun DownloadTaskEntity.progressSnapshot() = TaskProgress(
    total = totalSize.coerceAtLeast(0),
    downloaded = downloadedSize.coerceAtLeast(0),
    averageSpeed = avgSpeed,
    error = errorMsg,
    pipelineStage = pipelineStage,
)

/** 字节更新仅重组这一块；动画值在进度条绘制 lambda 内读取，不逐帧重组任务行。 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun DownloadTaskProgress(
    id: Long,
    status: Int,
    tasksById: StateFlow<Map<Long, DownloadTaskEntity>>,
    stats: StateFlow<Map<Long, DownloadStats>>,
) {
    val progressFlow = remember(tasksById, id) {
        tasksById.map { index -> index[id]?.progressSnapshot() }.distinctUntilChanged()
    }
    val snapshot by progressFlow.collectAsState(
        initial = tasksById.value[id]?.progressSnapshot(),
    )
    val progress = snapshot ?: return
    val completed = status == DownloadTaskEntity.STATUS_COMPLETED
    val shown = if (progress.total > 0) {
        progress.downloaded.coerceAtMost(progress.total)
    } else progress.downloaded
    val fraction = when {
        completed -> 1f
        progress.total > 0 -> (shown.toDouble() / progress.total).toFloat().coerceIn(0f, 1f)
        else -> 0f
    }
    val animatedProgress = animateFloatAsState(
        targetValue = fraction,
        animationSpec = effectsDefault(),
        label = "downloadProgress",
    )
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        if (progress.total == 0L && status == DownloadTaskEntity.STATUS_DOWNLOADING) {
            com.yunget.app.ui.components.YunGetWavyLoading(modifier = Modifier.fillMaxWidth())
        } else if (!completed) {
            val barColor = when (status) {
                DownloadTaskEntity.STATUS_FAILED -> MaterialTheme.colorScheme.error
                DownloadTaskEntity.STATUS_PAUSED -> MaterialTheme.colorScheme.outline
                else -> MaterialTheme.colorScheme.primary
            }
            if (status == DownloadTaskEntity.STATUS_DOWNLOADING) {
                com.yunget.app.ui.components.YunGetWavyProgress(
                    progress = { animatedProgress.value.coerceIn(0f, 1f) },
                    modifier = Modifier.fillMaxWidth(),
                    color = barColor,
                    trackColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                    waving = true,
                )
            } else {
                LinearProgressIndicator(
                    progress = { animatedProgress.value.coerceIn(0f, 1f) },
                    modifier = Modifier.fillMaxWidth(),
                    color = barColor,
                    trackColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                    gapSize = 0.dp,
                    drawStopIndicator = {},
                )
            }
        }
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Text(
                text = when {
                    completed -> formatDownloadSize(progress.total.takeIf { it > 0 } ?: shown)
                    progress.total > 0 -> "${formatDownloadSize(shown)} / ${formatDownloadSize(progress.total)}"
                    else -> "已下载 ${formatDownloadSize(shown)} · 大小未知"
                },
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (!completed && progress.total > 0) {
                Text(
                    text = "${if (shown == progress.total) 100 else (fraction * 100).toInt().coerceAtMost(99)}%",
                    style = MaterialTheme.typography.labelLarge,
                    color = MaterialTheme.colorScheme.onSurface,
                )
            }
            if (completed && progress.averageSpeed > 0) {
                Text(
                    text = "平均 ${formatDownloadSpeed(progress.averageSpeed)}",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        if (status == DownloadTaskEntity.STATUS_DOWNLOADING) {
            DownloadLiveStatistics(id, progress.pipelineStage, stats)
        }
        if (status == DownloadTaskEntity.STATUS_FAILED && progress.error.isNotBlank()) {
            Text(
                text = progress.error,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.error,
                maxLines = 3,
                overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
            )
        }
    }
}

/** 独立订阅当前任务的统计，其他任务的速度变化不进入本任务的重组。 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun DownloadLiveStatistics(
    id: Long,
    pipelineStage: String,
    stats: StateFlow<Map<Long, DownloadStats>>,
) {
    val statsFlow = remember(stats, id) {
        stats.map { it[id] }.distinctUntilChanged()
    }
    val current by statsFlow.collectAsState(initial = stats.value[id])
    val value = current
    val stage = value?.stageLabel?.takeIf { it.isNotBlank() } ?: pipelineStage
    if (stage == "SAVING") {
        val total = value?.stageTotalBytes ?: 0L
        val copied = value?.stageCopiedBytes ?: 0L
        val pct = if (total > 0L) (copied * 100L / total).toInt().coerceIn(0, 100) else -1
        val title = if (pct >= 0) "正在保存到下载目录 · $pct%" else "正在保存到下载目录…"
        val copySpeed = value?.stageSpeedBytesPerSec ?: 0L
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.primary,
            )
            if (copySpeed > 0L) {
                Text(
                    text = formatDownloadSpeed(copySpeed),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            if (total > 0L && copied >= 0L) {
                Text(
                    text = "${formatDownloadSize(copied)} / ${formatDownloadSize(total)}",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        return
    }
    if (stage == "VERIFYING") {
        Text(
            text = "正在校验文件完整性…",
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.primary,
        )
        return
    }
    if (value == null || value.speed <= 0) {
        Text(
            text = "等待下载数据…",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        return
    }
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Text(
            text = formatDownloadSpeed(value.speed),
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.primary,
        )
        Text(
            text = "剩余 ${formatDownloadRemain(value.remainMillis)}",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(
            text = value.connectionSummary(),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun DownloadTaskActions(
    item: DownloadTaskListItem,
    onPause: (Long) -> Unit,
    onResume: (Long) -> Unit,
    onOpen: (Long) -> Unit,
    onInstall: (Long) -> Unit,
    onRemove: (Long) -> Unit,
    onDetails: ((Long) -> Unit)? = null,
    onCheckHash: ((Long) -> Unit)? = null,
) {
    val interactionSource = remember { MutableInteractionSource() }
    val pressed by interactionSource.collectIsPressedAsState()
    val scale = animateFloatAsState(
        targetValue = if (pressed) 0.98f else 1f,
        animationSpec = spatialFast(),
        label = "downloadActionPress",
    )
    val failed = item.status == DownloadTaskEntity.STATUS_FAILED
    val install = item.isCompleted && item.hasSavedFile && item.fileName.endsWith(".apk", ignoreCase = true)
    val preview = item.isCompleted && item.hasSavedFile && PreviewTypes.kindOf(item.fileName) == PreviewKind.VIDEO
    val container by animateColorAsState(
        targetValue = if (failed) MaterialTheme.colorScheme.errorContainer
        else MaterialTheme.colorScheme.primaryContainer,
        animationSpec = effectsDefault(),
        label = "downloadActionContainer",
    )
    val foreground by animateColorAsState(
        targetValue = if (failed) MaterialTheme.colorScheme.onErrorContainer
        else MaterialTheme.colorScheme.onPrimaryContainer,
        animationSpec = effectsFast(),
        label = "downloadActionForeground",
    )
    FlowRow(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        if (item.isActive || item.isResumable || (item.isCompleted && item.hasSavedFile)) FilledTonalButton(
            onClick = {
                when {
                    item.isActive -> onPause(item.id)
                    item.isResumable -> onResume(item.id)
                    install -> onInstall(item.id)
                    item.isCompleted -> onOpen(item.id)
                }
            },
            modifier = Modifier.heightIn(min = 48.dp).graphicsLayer {
                scaleX = scale.value
                scaleY = scale.value
            },
            shape = MaterialTheme.shapes.medium,
            colors = ButtonDefaults.filledTonalButtonColors(
                containerColor = container,
                contentColor = foreground,
            ),
            interactionSource = interactionSource,
        ) {
            AnimatedContent(
                targetState = item.status,
                transitionSpec = {
                    (fadeIn(effectsDefault()) + scaleIn(spatialFast(), initialScale = 0.92f))
                        .togetherWith(fadeOut(effectsFast()))
                        .using(SizeTransform { _, _ -> spatialDefault() })
                },
                label = "downloadPrimaryAction",
            ) { status ->
                val (icon, label) = when (status) {
                    DownloadTaskEntity.STATUS_DOWNLOADING,
                    DownloadTaskEntity.STATUS_PENDING -> Icons.Outlined.Pause to "暂停"
                    DownloadTaskEntity.STATUS_PAUSED -> Icons.Outlined.PlayArrow to "继续"
                    DownloadTaskEntity.STATUS_FAILED -> Icons.Outlined.Refresh to "重试"
                    else -> when {
                        install -> Icons.Outlined.SystemUpdate to "安装"
                        preview -> Icons.Outlined.PlayArrow to "预览"
                        else -> Icons.Outlined.OpenInNew to "打开"
                    }
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(icon, contentDescription = null, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.width(8.dp))
                    Text(label)
                }
            }
        }
        if (onDetails != null) {
            TextButton(
                onClick = { onDetails(item.id) },
                modifier = Modifier.heightIn(min = 48.dp),
                shape = RoundedCornerShape(8.dp),
            ) { Text("详情") }
        }
        TaskOverflow(item, install, onOpen, onRemove, onCheckHash, null)
    }
}

internal fun formatDownloadSize(bytes: Long): String {
    if (bytes <= 0) return "0 B"
    val units = arrayOf("B", "KB", "MB", "GB", "TB")
    var value = bytes.toDouble()
    var index = 0
    while (value >= 1024 && index < units.lastIndex) {
        value /= 1024
        index++
    }
    return String.format("%.1f %s", value, units[index])
}

internal fun formatDownloadSpeed(bytesPerSec: Long): String {
    if (bytesPerSec <= 0) return "0 B/s"
    return "${formatDownloadSize(bytesPerSec)}/s"
}

internal fun formatDownloadRemain(millis: Long): String {
    if (millis < 0) return "计算中"
    val seconds = millis / 1000
    return when {
        seconds < 60 -> "${seconds}秒"
        seconds < 3600 -> "${seconds / 60}分${seconds % 60}秒"
        else -> "${seconds / 3600}时${(seconds % 3600) / 60}分"
    }
}
