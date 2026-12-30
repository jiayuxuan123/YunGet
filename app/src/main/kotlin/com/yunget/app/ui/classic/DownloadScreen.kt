package com.yunget.app.ui.classic

import com.yunget.app.ui.screens.*

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.outlined.Checklist
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.ExpandLess
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.InsertDriveFile
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Pause
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.SystemUpdate
import androidx.compose.material.icons.outlined.VerifiedUser
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBarScrollBehavior
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.core.content.FileProvider
import androidx.compose.runtime.rememberCoroutineScope
import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.download.DownloadStats
import com.yunget.app.data.download.TaskTransferPolicies
import com.yunget.app.ui.screens.installApk as installVerifiedApk
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.components.SpeedChart
import com.yunget.app.ui.viewmodel.DownloadViewModel
import java.io.File
import com.yunget.app.ui.theme.ThemeController
import com.yunget.app.ui.theme.effectsDefault
import com.yunget.app.ui.theme.effectsFast
import com.yunget.app.ui.theme.spatialDefault
import com.yunget.app.ui.theme.spatialFast
import kotlinx.coroutines.delay
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.TextButton

/**
 * 下载页：任务列表（分片多线程下载 / 断点续传）、进度展示、暂停/继续/删除/打开。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DownloadScreen(
    scrollBehavior: TopAppBarScrollBehavior,
    viewModel: DownloadViewModel,
    modifier: Modifier = Modifier,
    activeTabRequest: Int = 0,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val tasks by viewModel.tasks.collectAsState()
    val stats by viewModel.stats.collectAsState()
    val speedSeries by viewModel.speedSeries.collectAsState()
    val (rootTasks, folderGroups) = remember(tasks) {
        val (folders, roots) = tasks.partition { it.fileName.contains('/') }
        roots to folders.groupBy { it.fileName.substringBefore('/') }
    }
    val listState = rememberLazyListState()
    var handledActiveTabRequest by rememberSaveable { mutableStateOf(0) }
    var detailId by remember { mutableStateOf<Long?>(null) }
    var showAddDialog by remember { mutableStateOf(false) }
    var pendingDelete by remember { mutableStateOf<DownloadTaskEntity?>(null) }
    var showDeleteAllConfirm by remember { mutableStateOf(false) }
    var showEmptyState by remember { mutableStateOf(false) }
    var selectionMode by rememberSaveable { mutableStateOf(false) }
    var selectedIds by rememberSaveable { mutableStateOf(emptyList<Long>()) }
    var showBatchDeleteConfirm by rememberSaveable { mutableStateOf(false) }
    var hashTarget by remember { mutableStateOf<DownloadTaskEntity?>(null) }
    val selectedSet = remember(selectedIds) { selectedIds.toSet() }

    BackHandler(enabled = selectionMode) {
        selectionMode = false
        selectedIds = emptyList()
    }

    LaunchedEffect(activeTabRequest) {
        if (shouldSwitchToActiveDownloadTab(activeTabRequest, handledActiveTabRequest)) {
            handledActiveTabRequest = activeTabRequest
            selectionMode = false
            selectedIds = emptyList()
            if (tasks.isNotEmpty()) {
                listState.scrollToItem(0)
            }
        }
    }

    LaunchedEffect(tasks) {
        val valid = tasks.map { it.id }.toSet()
        val pruned = selectedIds.filter { it in valid }
        if (pruned.size != selectedIds.size) {
            selectedIds = pruned
        }
        if (selectionMode && tasks.isEmpty()) {
            selectionMode = false
        }
    }

    LaunchedEffect(tasks.isEmpty()) {
        if (tasks.isEmpty()) {
            delay(250)
            showEmptyState = tasks.isEmpty()
        } else {
            showEmptyState = false
        }
    }

    // Android 9- 写公共目录需要 WRITE_EXTERNAL_STORAGE
    val needLegacyPermission = Build.VERSION.SDK_INT < Build.VERSION_CODES.Q
    val permissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        if (granted) showAddDialog = true
        else SnackbarController.show("需要存储权限才能保存到下载目录")
    }

    // 手动添加下载：先确认存储权限（Android 9- 需要），再开对话框
    val requestAddDownload = {
        if (!needLegacyPermission || ContextCompat.checkSelfPermission(
                context, Manifest.permission.WRITE_EXTERNAL_STORAGE
            ) == PackageManager.PERMISSION_GRANTED
        ) {
            showAddDialog = true
        } else {
            permissionLauncher.launch(Manifest.permission.WRITE_EXTERNAL_STORAGE)
        }
    }

    Box(modifier = modifier.fillMaxSize()) {
        if (showEmptyState) {
            EmptyDownloadState(
                onAdd = requestAddDownload,
                modifier = Modifier.align(Alignment.Center)
            )
        } else if (tasks.isEmpty()) {
            CircularProgressIndicator(modifier = Modifier.align(Alignment.Center))
        } else {
            Column(modifier = Modifier.fillMaxSize()) {
                if (selectionMode) {
                    val allIds = tasks.map { it.id }
                    val allSelected = allIds.isNotEmpty() && allIds.all { it in selectedSet }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 8.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        IconButton(onClick = {
                            selectionMode = false
                            selectedIds = emptyList()
                        }) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "退出多选")
                        }
                        Text(
                            text = "已选 ${selectedIds.size} 项",
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier.weight(1f),
                        )
                        TextButton(
                            enabled = allIds.isNotEmpty(),
                            onClick = {
                                selectedIds = if (allSelected) emptyList() else allIds
                            },
                        ) {
                            Text(if (allSelected) "取消全选" else "全选")
                        }
                    }
                } else {
                    // 批量操作栏：全部暂停 / 全部开始 / 删除全部 / 多选（并发任务多时附带合计速度）
                    DownloadBatchBar(
                        hasActive = tasks.any {
                            it.status == DownloadTaskEntity.STATUS_DOWNLOADING ||
                                it.status == DownloadTaskEntity.STATUS_PENDING
                        },
                        hasResumable = tasks.any {
                            it.status == DownloadTaskEntity.STATUS_PAUSED ||
                                it.status == DownloadTaskEntity.STATUS_FAILED
                        },
                        // 合计速度：只在有任务真的在跑时有意义，否则显示"0 B/s"反而像卡住了
                        totalSpeed = stats.values.sumOf { it.speed },
                        activeCount = tasks.count { it.status == DownloadTaskEntity.STATUS_DOWNLOADING },
                        onPauseAll = { viewModel.pauseAll() },
                        onResumeAll = { viewModel.resumeAll() },
                        onDeleteAll = { showDeleteAllConfirm = true },
                        onEnterMultiSelect = {
                            selectionMode = true
                            selectedIds = emptyList()
                        },
                    )
                }
                LazyColumn(
                    state = listState,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .nestedScroll(scrollBehavior.nestedScrollConnection),
                    contentPadding = PaddingValues(
                        start = 16.dp,
                        end = 16.dp,
                        top = 8.dp,
                        bottom = if (selectionMode) 24.dp else 96.dp,
                    ),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    items(rootTasks, key = { it.id }) { task ->
                        Box(Modifier.animateItem()) {
                        DownloadTaskCard(
                            task = task,
                            stats = stats[task.id],
                            speedSamples = speedSeries[task.id].orEmpty(),
                            selectionMode = selectionMode,
                            selected = task.id in selectedSet,
                            onEnterSelection = {
                                selectionMode = true
                                if (task.id !in selectedIds) selectedIds = selectedIds + task.id
                            },
                            onToggleSelect = {
                                selectedIds = if (task.id in selectedIds) {
                                    selectedIds - task.id
                                } else {
                                    selectedIds + task.id
                                }
                            },
                            onPause = { viewModel.pause(task.id) },
                            onResume = { viewModel.resume(task.id) },
                            onRemove = { pendingDelete = task },
                            onDetails = { detailId = task.id },
                            onCheckHash = { hashTarget = task },
                        )
                        }
                    }

                    folderGroups.forEach { (folder, groupTasks) ->
                        item(key = "folder_$folder") {
                            Box(Modifier.animateItem()) {
                            FolderDownloadGroup(
                                folder = folder,
                                tasks = groupTasks,
                                stats = stats,
                                selectionMode = selectionMode,
                                selectedIds = selectedSet,
                                onEnterSelection = { id ->
                                    selectionMode = true
                                    if (id !in selectedIds) selectedIds = selectedIds + id
                                },
                                onToggleSelect = { id ->
                                    selectedIds = if (id in selectedIds) {
                                        selectedIds - id
                                    } else {
                                        selectedIds + id
                                    }
                                },
                                onPause = { viewModel.pause(it) },
                                onResume = { viewModel.resume(it) },
                                onRemove = { pendingDelete = it },
                                onDetails = { detailId = it },
                                onCheckHash = { hashTarget = it },
                            )
                            }
                        }
                    }
                }
                AnimatedVisibility(
                    visible = selectionMode,
                    enter = fadeIn(effectsDefault()) + expandVertically(spatialDefault()),
                    exit = fadeOut(effectsFast()) + shrinkVertically(spatialFast()),
                ) {
                    val selectedTasks = tasks.filter { it.id in selectedSet }
                    val activeSelected = selectedTasks.filter {
                        it.status == DownloadTaskEntity.STATUS_DOWNLOADING ||
                            it.status == DownloadTaskEntity.STATUS_PENDING
                    }.map { it.id }
                    val pausedSelected = selectedTasks.filter {
                        it.status == DownloadTaskEntity.STATUS_PAUSED
                    }.map { it.id }
                    val failedSelected = selectedTasks.filter {
                        it.status == DownloadTaskEntity.STATUS_FAILED
                    }.map { it.id }
                    DownloadMultiSelectBottomBar(
                        selectedCount = selectedTasks.size,
                        activeCount = activeSelected.size,
                        pausedCount = pausedSelected.size,
                        failedCount = failedSelected.size,
                        onBatchPause = { activeSelected.forEach { viewModel.pause(it) } },
                        onBatchResume = { pausedSelected.forEach { viewModel.resume(it) } },
                        onBatchRetry = { failedSelected.forEach { viewModel.resume(it) } },
                        onBatchDelete = { showBatchDeleteConfirm = true },
                    )
                }
            }
        }

        // 手动添加下载：右下角常驻按钮（多选态隐藏避免遮挡批量操作栏）
        if (!selectionMode) {
            FloatingActionButton(
                onClick = requestAddDownload,
                modifier = Modifier
                    .align(Alignment.BottomEnd)
                    .padding(20.dp)
            ) {
                Icon(Icons.Filled.Add, contentDescription = "添加下载任务")
            }
        }
    }

    detailId?.let { id ->
        com.yunget.app.ui.screens.DownloadTaskDetails(
            id, viewModel.tasks, viewModel.stats, viewModel.speedSeries,
            onDismiss = { detailId = null }, onPause = { viewModel.pause(it) },
            onResume = { viewModel.resume(it) },
            onOpen = { taskId -> tasks.firstOrNull { it.id == taskId }?.let { openSavedFile(context, it.savePath, it.fileName) } },
            onInstall = { taskId ->
                tasks.firstOrNull { it.id == taskId }?.let { task ->
                    installVerifiedApk(
                        context = context,
                        scope = scope,
                        savePath = task.savePath,
                        fileName = task.fileName,
                        expectedSha256 = TaskTransferPolicies.expectedSha256(task.transferPolicyJson),
                    )
                }
            },
            onRemove = { taskId -> pendingDelete = tasks.firstOrNull { it.id == taskId }; detailId = null },
            onRename = { taskId, newName ->
                viewModel.renameCompletedTask(taskId, newName) { res ->
                    res.onSuccess { updated -> SnackbarController.show("已重命名为 $updated") }
                        .onFailure { err -> SnackbarController.show("重命名失败：${err.message ?: "未知错误"}") }
                }
            },
            onFinishRecording = viewModel::finishRecording,
        )
    }
    if (showAddDialog) {
        AddDownloadDialog(
            onDismiss = { showAddDialog = false },
            onConfirm = { url, name ->
                showAddDialog = false
                viewModel.enqueue(url, name)
            }
        )
    }

    // 删除二次确认（可选同时删除本地文件）
    pendingDelete?.let { task ->
        DeleteConfirmDialog(
            task = task,
            onDismiss = { pendingDelete = null },
            onConfirm = { deleteLocal ->
                pendingDelete = null
                viewModel.remove(task.id, deleteLocal)
            }
        )
    }

    // 删除全部任务二次确认（可选同时删除本地文件）
    if (showDeleteAllConfirm) {
        var deleteAllLocal by remember { mutableStateOf(false) }
        val hasCompletedFile = tasks.any {
            it.status == DownloadTaskEntity.STATUS_COMPLETED && it.savePath.isNotBlank()
        }
        AlertDialog(
            onDismissRequest = { showDeleteAllConfirm = false },
            title = { Text("删除全部任务") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(
                        text = "确定删除所有下载任务吗？删除后任务记录将被清除，且不可恢复。",
                        style = MaterialTheme.typography.bodyMedium
                    )
                    if (hasCompletedFile) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Checkbox(
                                checked = deleteAllLocal,
                                onCheckedChange = { deleteAllLocal = it }
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = "同时删除本地文件",
                                style = MaterialTheme.typography.bodyMedium
                            )
                        }
                        Text(
                            text = "勾选后将一并删除所有已下载到 Download 目录的文件，且不可恢复。",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        showDeleteAllConfirm = false
                        viewModel.removeAll(deleteAllLocal)
                    },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error
                    )
                ) { Text("全部删除") }
            },
            dismissButton = {
                TextButton(onClick = { showDeleteAllConfirm = false }) { Text("取消") }
            }
        )
    }
    if (showBatchDeleteConfirm && selectedIds.isNotEmpty()) {
        val selectedTasks = tasks.filter { it.id in selectedSet }
        val hasCompletedFile = selectedTasks.any {
            it.status == DownloadTaskEntity.STATUS_COMPLETED && it.savePath.isNotBlank()
        }
        BatchDeleteConfirmDialog(
            count = selectedTasks.size,
            hasCompletedFile = hasCompletedFile,
            onDismiss = { showBatchDeleteConfirm = false },
            onConfirm = { deleteLocal ->
                showBatchDeleteConfirm = false
                viewModel.removeBatch(selectedIds, deleteLocal)
                selectionMode = false
                selectedIds = emptyList()
            },
        )
    }
    hashTarget?.let { target ->
        FileHashCheckDialog(
            fileName = target.fileName,
            savePath = target.savePath,
            onDismiss = { hashTarget = null },
        )
    }
}

/**
 * 批量操作栏：全部暂停 / 全部开始 / 删除全部。
 *
 * 并发多个任务时在中间显示**合计速度** —— 每个任务卡上都有各自的速度，但"现在一共跑多快"
 * 得自己加，而下载页最常被问的就是这个问题。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun DownloadBatchBar(
    hasActive: Boolean,
    hasResumable: Boolean,
    totalSpeed: Long,
    activeCount: Int,
    onPauseAll: () -> Unit,
    onResumeAll: () -> Unit,
    onDeleteAll: () -> Unit,
    onEnterMultiSelect: () -> Unit = {},
) {
    FlowRow(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 2.dp),
        horizontalArrangement = Arrangement.spacedBy(4.dp),
        verticalArrangement = Arrangement.spacedBy(2.dp),
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        TextButton(onClick = onPauseAll, enabled = hasActive) {
            Icon(
                imageVector = Icons.Outlined.Pause,
                contentDescription = null,
                modifier = Modifier.size(16.dp)
            )
            Spacer(modifier = Modifier.width(4.dp))
            Text("全部暂停")
        }
        TextButton(onClick = onResumeAll, enabled = hasResumable) {
            Icon(
                imageVector = Icons.Outlined.PlayArrow,
                contentDescription = null,
                modifier = Modifier.size(16.dp)
            )
            Spacer(modifier = Modifier.width(4.dp))
            Text("全部开始")
        }
        // 合计速度：只在一个以上任务同时下载时出现（单任务时卡片上已经有了，重复显示是噪音）
        if (activeCount > 1 && totalSpeed > 0) {
            Text(
                text = "合计 ${formatSpeed(totalSpeed)}",
                style = MaterialTheme.typography.labelMedium,
                fontWeight = FontWeight.Medium,
                color = MaterialTheme.colorScheme.primary
            )
        }
        TextButton(onClick = onDeleteAll) {
            Icon(
                imageVector = Icons.Outlined.Delete,
                contentDescription = null,
                modifier = Modifier.size(16.dp),
                tint = MaterialTheme.colorScheme.error
            )
            Spacer(modifier = Modifier.width(4.dp))
            Text("删除全部", color = MaterialTheme.colorScheme.error)
        }
        TextButton(onClick = onEnterMultiSelect) {
            Icon(
                imageVector = Icons.Outlined.Checklist,
                contentDescription = null,
                modifier = Modifier.size(16.dp),
            )
            Spacer(modifier = Modifier.width(4.dp))
            Text("多选")
        }
    }
}

@Composable
private fun DeleteConfirmDialog(
    task: DownloadTaskEntity,
    onDismiss: () -> Unit,
    onConfirm: (deleteLocal: Boolean) -> Unit
) {
    var deleteLocal by remember { mutableStateOf(false) }
    val hasLocalFile = task.status == DownloadTaskEntity.STATUS_COMPLETED && task.savePath.isNotBlank()

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("删除下载任务") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    text = "确定删除「${task.fileName}」吗？",
                    style = MaterialTheme.typography.bodyMedium
                )
                if (hasLocalFile) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Checkbox(
                            checked = deleteLocal,
                            onCheckedChange = { deleteLocal = it }
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        Text(
                            text = "同时删除本地文件",
                            style = MaterialTheme.typography.bodyMedium
                        )
                    }
                }
                Text(
                    text = if (hasLocalFile) {
                        "勾选后将一并删除已下载到 Download 目录的文件，且不可恢复。"
                    } else if (task.status == DownloadTaskEntity.STATUS_COMPLETED) {
                        "该任务没有已完成的本地文件。"
                    } else {
                        "该任务尚未完成，删除后将同时清除已下载的临时文件，且不可恢复。"
                    },
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(deleteLocal) },
                colors = ButtonDefaults.buttonColors(
                    containerColor = MaterialTheme.colorScheme.error
                )
            ) { Text("删除") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        }
    )
}

@Composable
private fun EmptyDownloadState(
    onAdd: () -> Unit,
    modifier: Modifier = Modifier
) {
    Column(
        modifier = modifier.padding(32.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Surface(
            modifier = Modifier.size(64.dp),
            shape = CircleShape,
            color = MaterialTheme.colorScheme.surfaceContainerHighest
        ) {
            Box(contentAlignment = Alignment.Center) {
                Icon(
                    imageVector = Icons.Outlined.Download,
                    contentDescription = null,
                    modifier = Modifier.size(28.dp),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        }
        Spacer(modifier = Modifier.height(16.dp))
        Text(
            text = "暂无下载任务",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.Medium
        )
        Spacer(modifier = Modifier.height(6.dp))
        Text(
            text = "解析分享后点击文件即可加入下载队列",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center
        )
        Spacer(modifier = Modifier.height(16.dp))
        // 引导文案指向的按钮就在右下角，这里再给一个直接入口，省得用户去找
        FilledTonalButton(onClick = onAdd) {
            Icon(
                imageVector = Icons.Filled.Add,
                contentDescription = null,
                modifier = Modifier.size(18.dp)
            )
            Spacer(modifier = Modifier.width(8.dp))
            Text("手动添加下载")
        }
    }
}

/**
 * 文件夹下载组：同一「顶级目录」下的所有任务合并为一个可展开卡片。
 * 收起时显示文件夹名 + 统计 + 总体进度；展开后显示子任务（含子文件夹内文件）紧凑列表。
 */
@Composable
private fun FolderDownloadGroup(
    folder: String,
    tasks: List<DownloadTaskEntity>,
    stats: Map<Long, DownloadStats>,
    selectionMode: Boolean = false,
    selectedIds: Set<Long> = emptySet(),
    onEnterSelection: (Long) -> Unit = {},
    onToggleSelect: (Long) -> Unit = {},
    onPause: (Long) -> Unit,
    onResume: (Long) -> Unit,
    onRemove: (DownloadTaskEntity) -> Unit,
    onDetails: (Long) -> Unit = {},
    onCheckHash: (DownloadTaskEntity) -> Unit = {},
) {
    var expanded by remember { mutableStateOf(true) }
    val completed = tasks.count { it.status == DownloadTaskEntity.STATUS_COMPLETED }
    val totalSize = tasks.sumOf { it.totalSize }
    // 聚合显示钳制：任何单项竞态残留都不会让"已下载 > 总大小"
    val downloaded = minOf(tasks.sumOf { it.downloadedSize }, totalSize)
    val fraction = if (totalSize > 0) {
        (downloaded.toFloat() / totalSize).coerceIn(0f, 1f)
    } else 0f
    val done = completed == tasks.size

    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.large,
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainerLow
        )
    ) {
        Column {
            // 头部：点击展开/收起
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { expanded = !expanded }
                    .padding(start = 14.dp, end = 10.dp, top = 12.dp, bottom = 10.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 文件夹图标（圆角方块，主色容器）
                Surface(
                    modifier = Modifier.size(44.dp),
                    shape = RoundedCornerShape(14.dp),
                    color = MaterialTheme.colorScheme.primaryContainer
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(
                            imageVector = Icons.Outlined.Folder,
                            contentDescription = null,
                            modifier = Modifier.size(24.dp),
                            tint = MaterialTheme.colorScheme.onPrimaryContainer
                        )
                    }
                }
                Spacer(modifier = Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = folder,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    Spacer(modifier = Modifier.height(2.dp))
                    Text(
                        text = "${completed}/${tasks.size} 个文件 · ${classicDownloadSize(downloaded)} / ${classicDownloadSize(totalSize)}",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
                // 总体进度徽标
                Surface(
                    shape = RoundedCornerShape(50),
                    color = if (done) {
                        MaterialTheme.colorScheme.secondaryContainer
                    } else {
                        MaterialTheme.colorScheme.surfaceContainerHighest
                    }
                ) {
                    Text(
                        text = if (done) "已完成" else "${(fraction * 100).toInt()}%",
                        style = MaterialTheme.typography.labelMedium,
                        fontWeight = FontWeight.SemiBold,
                        color = if (done) {
                            MaterialTheme.colorScheme.onSecondaryContainer
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        },
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp)
                    )
                }
                Spacer(modifier = Modifier.width(2.dp))
                Icon(
                    imageVector = if (expanded) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore,
                    contentDescription = if (expanded) "收起" else "展开",
                    tint = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }

            // 展开区：总体进度条 + 子任务紧凑列表
            AnimatedVisibility(
                visible = expanded,
                enter = fadeIn(effectsDefault()) + expandVertically(
                    animationSpec = spatialDefault(),
                    expandFrom = Alignment.Top,
                ),
                exit = fadeOut(effectsFast()) + shrinkVertically(
                    animationSpec = spatialFast(),
                    shrinkTowards = Alignment.Top,
                )
            ) {
                Column {
                    // 总体进度条（细条，圆角）
                    LinearProgressIndicator(
                        progress = { fraction },
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 14.dp)
                            .height(4.dp)
                            .clip(RoundedCornerShape(2.dp)),
                        color = MaterialTheme.colorScheme.primary,
                        trackColor = MaterialTheme.colorScheme.surfaceContainerHighest
                    )
                    // 子任务列表（紧凑行，含子文件夹内文件）
                    Column(
                        modifier = Modifier.padding(10.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        tasks.forEach { task ->
                            DownloadSubTaskRow(
                                task = task,
                                stats = stats[task.id],
                                selectionMode = selectionMode,
                                selected = task.id in selectedIds,
                                onEnterSelection = { onEnterSelection(task.id) },
                                onToggleSelect = { onToggleSelect(task.id) },
                                onPause = { onPause(task.id) },
                                onResume = { onResume(task.id) },
                                onRemove = { onRemove(task) },
                                onDetails = { onDetails(task.id) },
                                onCheckHash = { onCheckHash(task) },
                            )
                        }
                    }
                }
            }
        }
    }
}

/**
 * 文件夹组内子任务紧凑行：相对路径 + 状态 + 进度条 + 操作按钮。
 * 相比独立任务卡更轻量，适合嵌套在文件夹组内。
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun DownloadSubTaskRow(
    task: DownloadTaskEntity,
    stats: DownloadStats?,
    selectionMode: Boolean = false,
    selected: Boolean = false,
    onEnterSelection: () -> Unit = {},
    onToggleSelect: () -> Unit = {},
    onPause: () -> Unit,
    onResume: () -> Unit,
    onRemove: () -> Unit,
    onDetails: () -> Unit = {},
    onCheckHash: () -> Unit = {},
) {
    val context = LocalContext.current
    val isDownloading = task.status == DownloadTaskEntity.STATUS_DOWNLOADING ||
        task.status == DownloadTaskEntity.STATUS_PENDING
    val fraction = if (task.totalSize > 0) {
        (task.downloadedSize.toFloat() / task.totalSize).coerceIn(0f, 1f)
    } else 0f
    // 显示相对路径（去掉顶级目录前缀，如 "A/B/b.mp4" → "B/b.mp4"）
    val displayName = task.fileName.substringAfter('/')
    val animatedFraction by animateFloatAsState(
        targetValue = if (task.status == DownloadTaskEntity.STATUS_COMPLETED) 1f else fraction,
        animationSpec = effectsDefault(), label = "childDownloadProgress",
    )

    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .combinedClickable(
                onClick = { if (selectionMode) onToggleSelect() },
                onLongClick = { if (!selectionMode) onEnterSelection() else onToggleSelect() },
            ),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surfaceContainer
    ) {
        Column(modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (selectionMode) {
                    Checkbox(
                        checked = selected,
                        onCheckedChange = { onToggleSelect() },
                        modifier = Modifier.size(32.dp),
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                }
                // 文件分类图标
                com.yunget.app.ui.components.FileTypeIconBadge(
                    fileName = displayName,
                    isDir = false,
                    size = 32.dp,
                    iconSize = 16.dp,
                    shape = RoundedCornerShape(9.dp),
                )
                Spacer(modifier = Modifier.width(10.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = displayName,
                        style = MaterialTheme.typography.bodyMedium,
                        fontWeight = FontWeight.Medium,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                    val subStage = stats?.stageLabel?.takeIf { it.isNotBlank() } ?: task.pipelineStage
                    Text(
                        text = when {
                            isDownloading && subStage == "SAVING" -> {
                                val total = stats?.stageTotalBytes ?: 0L
                                val copied = stats?.stageCopiedBytes ?: 0L
                                val pct = if (total > 0L) (copied * 100L / total).toInt().coerceIn(0, 100) else -1
                                if (pct >= 0) "正在保存到下载目录 · $pct%" else "正在保存到下载目录…"
                            }
                            isDownloading && subStage == "VERIFYING" -> "正在校验文件完整性…"
                            isDownloading && stats != null && stats.speed > 0 ->
                                "${DownloadTaskEntity.statusText(task.status)} · ${formatSpeed(stats.speed)}"
                            else -> taskStatusLine(task)
                        },
                        style = MaterialTheme.typography.labelSmall,
                        color = if (task.status == DownloadTaskEntity.STATUS_FAILED) {
                            MaterialTheme.colorScheme.error
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        }
                    )
                }
            }
            // 细进度条
            LinearProgressIndicator(
                progress = { animatedFraction },
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 6.dp)
                    .height(3.dp)
                    .clip(RoundedCornerShape(1.5.dp)),
                color = if (task.status == DownloadTaskEntity.STATUS_FAILED) {
                    MaterialTheme.colorScheme.error
                } else {
                    MaterialTheme.colorScheme.primary
                },
                trackColor = MaterialTheme.colorScheme.surfaceContainerHighest
            )
            if (!selectionMode) {
                val compactPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp),
                ) {
                    when (task.status) {
                        DownloadTaskEntity.STATUS_DOWNLOADING,
                        DownloadTaskEntity.STATUS_PENDING -> TextButton(
                            onClick = onPause,
                            contentPadding = compactPadding,
                        ) {
                            Icon(Icons.Outlined.Pause, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("暂停", maxLines = 1, softWrap = false)
                        }
                        DownloadTaskEntity.STATUS_PAUSED -> TextButton(
                            onClick = onResume,
                            contentPadding = compactPadding,
                        ) {
                            Icon(Icons.Outlined.PlayArrow, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("继续", maxLines = 1, softWrap = false)
                        }
                        DownloadTaskEntity.STATUS_FAILED -> TextButton(
                            onClick = onResume,
                            contentPadding = compactPadding,
                            colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                        ) {
                            Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("重试", maxLines = 1, softWrap = false)
                        }
                        DownloadTaskEntity.STATUS_COMPLETED -> {
                            if (task.savePath.isNotBlank()) {
                                TextButton(
                                    onClick = { openSavedFile(context, task.savePath, task.fileName) },
                                    contentPadding = compactPadding,
                                ) {
                                    Icon(Icons.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(16.dp))
                                    Spacer(Modifier.width(4.dp))
                                    Text("打开", maxLines = 1, softWrap = false)
                                }
                            }
                        }
                    }
                    TextButton(
                        onClick = onDetails,
                        contentPadding = compactPadding,
                    ) {
                        Text("详情", maxLines = 1, softWrap = false)
                    }
                    if (task.status == DownloadTaskEntity.STATUS_COMPLETED && task.savePath.isNotBlank()) {
                        TextButton(
                            onClick = onCheckHash,
                            contentPadding = compactPadding,
                        ) {
                            Icon(Icons.Outlined.VerifiedUser, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("校验", maxLines = 1, softWrap = false)
                        }
                    }
                    Spacer(modifier = Modifier.weight(1f))
                    TextButton(
                        onClick = onRemove,
                        contentPadding = compactPadding,
                        colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                    ) {
                        Icon(Icons.Outlined.Delete, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("删除", maxLines = 1, softWrap = false)
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun DownloadTaskCard(
    task: DownloadTaskEntity,
    stats: DownloadStats?,
    speedSamples: List<Long>,
    selectionMode: Boolean = false,
    selected: Boolean = false,
    onEnterSelection: () -> Unit = {},
    onToggleSelect: () -> Unit = {},
    onPause: () -> Unit,
    onResume: () -> Unit,
    onRemove: () -> Unit,
    onDetails: () -> Unit = {},
    onCheckHash: () -> Unit = {},
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val isDownloading = task.status == DownloadTaskEntity.STATUS_DOWNLOADING ||
        task.status == DownloadTaskEntity.STATUS_PENDING
    val isActive = task.status == DownloadTaskEntity.STATUS_DOWNLOADING
    val fraction = if (task.totalSize > 0) {
        (task.downloadedSize.toFloat() / task.totalSize).coerceIn(0f, 1f)
    } else 0f
    val animatedFraction by animateFloatAsState(
        targetValue = if (task.status == DownloadTaskEntity.STATUS_COMPLETED) 1f else fraction,
        animationSpec = effectsDefault(), label = "downloadProgress",
    )

    Card(
        modifier = Modifier
            .fillMaxWidth()
            .combinedClickable(
                onClick = { if (selectionMode) onToggleSelect() },
                onLongClick = { if (!selectionMode) onEnterSelection() else onToggleSelect() },
            ),
        shape = MaterialTheme.shapes.large,
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainerLow
        )
    ) {
        Column(modifier = Modifier.padding(14.dp)) {
            // ---- 标题行：勾选框(多选态) + 图标 + 完整宽度文件名与状态 ----
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (selectionMode) {
                    Checkbox(
                        checked = selected,
                        onCheckedChange = { onToggleSelect() },
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                }
                com.yunget.app.ui.components.FileTypeIconBadge(
                    fileName = task.fileName,
                    isDir = false,
                    size = 40.dp,
                    iconSize = 20.dp,
                    shape = CircleShape,
                )
                Spacer(modifier = Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = task.fileName,
                        style = MaterialTheme.typography.bodyLarge,
                        fontWeight = FontWeight.Medium,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                    Spacer(modifier = Modifier.height(2.dp))
                    Text(
                        text = taskStatusLine(task, stats),
                        style = MaterialTheme.typography.bodyMedium,
                        color = if (task.status == DownloadTaskEntity.STATUS_FAILED) {
                            MaterialTheme.colorScheme.error
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        }
                    )
                }
            }

            // 失败原因（红色小字展示具体错误）
            if (task.status == DownloadTaskEntity.STATUS_FAILED && task.errorMsg.isNotBlank()) {
                Spacer(modifier = Modifier.height(10.dp))
                Text(
                    text = "失败原因：${task.errorMsg}",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.error,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
            }

            // ---- 速度曲线：只在真正下载中且攒够两个点时出现 ----
            // 暂停/失败/完成都不显示：那几秒的曲线没有信息量，留着只会让卡片高度跳来跳去。
            AnimatedVisibility(
                visible = isActive && speedSamples.size >= 2,
                enter = fadeIn(effectsDefault()) + expandVertically(spatialDefault()),
                exit = fadeOut(effectsFast()) + shrinkVertically(spatialFast()),
            ) {
                Column {
                Spacer(modifier = Modifier.height(10.dp))
                SpeedChart(
                    samples = speedSamples,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(CHART_AREA_HEIGHT)
                )
                }
            }

            Spacer(modifier = Modifier.height(12.dp))

            // ---- 实时统计：阶段提示 / 速度 / 剩余时间 / 线程数 ----
            val cardStage = stats?.stageLabel?.takeIf { it.isNotBlank() } ?: task.pipelineStage
            if (isDownloading && cardStage == "SAVING") {
                val total = stats?.stageTotalBytes ?: 0L
                val copied = stats?.stageCopiedBytes ?: 0L
                val pct = if (total > 0L) (copied * 100L / total).toInt().coerceIn(0, 100) else -1
                val speed = stats?.stageSpeedBytesPerSec ?: 0L
                val line = buildString {
                    append(if (pct >= 0) "正在保存到下载目录 · $pct%" else "正在保存到下载目录…")
                    if (speed > 0L) append(" · ").append(formatSpeed(speed))
                }
                Text(
                    text = line,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.primary
                )
                Spacer(modifier = Modifier.height(6.dp))
            } else if (isDownloading && cardStage == "VERIFYING") {
                Text(
                    text = "正在校验文件完整性…",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.primary
                )
                Spacer(modifier = Modifier.height(6.dp))
            } else if (isDownloading && stats != null && stats.speed > 0) {
                Text(
                    text = "${formatSpeed(stats.speed)} · 剩余 ${formatRemain(stats.remainMillis)} · ${stats.connectionSummary()}",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.primary
                )
                Spacer(modifier = Modifier.height(6.dp))
            }

            // ---- 进度条 ----
            LinearProgressIndicator(
                progress = { animatedFraction },
                modifier = Modifier.fillMaxWidth(),
                color = when (task.status) {
                    DownloadTaskEntity.STATUS_FAILED -> MaterialTheme.colorScheme.error
                    else -> MaterialTheme.colorScheme.primary
                },
                trackColor = MaterialTheme.colorScheme.surfaceContainerHighest
            )

            Spacer(modifier = Modifier.height(8.dp))

            Text(
                text = progressText(task),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.fillMaxWidth()
            )

            if (!selectionMode) {
                Spacer(modifier = Modifier.height(4.dp))
                val isCompletedWithFile = task.status == DownloadTaskEntity.STATUS_COMPLETED && task.savePath.isNotBlank()
                val isApk = isCompletedWithFile && task.fileName.endsWith(".apk", true)
                var showMore by remember(task.id) { mutableStateOf(false) }
                val compactPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp)

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp),
                ) {
                    when (task.status) {
                        DownloadTaskEntity.STATUS_DOWNLOADING,
                        DownloadTaskEntity.STATUS_PENDING -> TextButton(
                            onClick = onPause,
                            contentPadding = compactPadding,
                        ) {
                            Icon(Icons.Outlined.Pause, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("暂停", maxLines = 1, softWrap = false)
                        }
                        DownloadTaskEntity.STATUS_PAUSED -> TextButton(
                            onClick = onResume,
                            contentPadding = compactPadding,
                        ) {
                            Icon(Icons.Outlined.PlayArrow, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("继续", maxLines = 1, softWrap = false)
                        }
                        DownloadTaskEntity.STATUS_FAILED -> TextButton(
                            onClick = onResume,
                            contentPadding = compactPadding,
                            colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                        ) {
                            Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("重试", maxLines = 1, softWrap = false)
                        }
                        DownloadTaskEntity.STATUS_COMPLETED -> if (isCompletedWithFile) {
                            if (isApk) {
                                TextButton(
                                    onClick = {
                                        installVerifiedApk(
                                            context = context,
                                            scope = scope,
                                            savePath = task.savePath,
                                            fileName = task.fileName,
                                            expectedSha256 = TaskTransferPolicies.expectedSha256(task.transferPolicyJson),
                                        )
                                    },
                                    contentPadding = compactPadding,
                                ) {
                                    Icon(Icons.Outlined.SystemUpdate, contentDescription = null, modifier = Modifier.size(16.dp))
                                    Spacer(Modifier.width(4.dp))
                                    Text("安装", maxLines = 1, softWrap = false)
                                }
                            } else {
                                TextButton(
                                    onClick = { openSavedFile(context, task.savePath, task.fileName) },
                                    contentPadding = compactPadding,
                                ) {
                                    Icon(Icons.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(16.dp))
                                    Spacer(Modifier.width(4.dp))
                                    Text("打开", maxLines = 1, softWrap = false)
                                }
                            }
                        }
                    }
                    TextButton(
                        onClick = onDetails,
                        contentPadding = compactPadding,
                    ) {
                        Text("详情", maxLines = 1, softWrap = false)
                    }
                    if (isCompletedWithFile && !isApk) {
                        TextButton(
                            onClick = onCheckHash,
                            contentPadding = compactPadding,
                        ) {
                            Icon(Icons.Outlined.VerifiedUser, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("校验", maxLines = 1, softWrap = false)
                        }
                    }
                    Spacer(modifier = Modifier.weight(1f))
                    if (isApk) {
                        TextButton(
                            onClick = { openSavedFile(context, task.savePath, task.fileName) },
                            contentPadding = compactPadding,
                        ) {
                            Icon(Icons.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("打开", maxLines = 1, softWrap = false)
                        }
                        Box {
                            IconButton(onClick = { showMore = true }, modifier = Modifier.size(36.dp)) {
                                Icon(Icons.Outlined.MoreVert, contentDescription = "更多操作", modifier = Modifier.size(18.dp))
                            }
                            DropdownMenu(expanded = showMore, onDismissRequest = { showMore = false }) {
                                DropdownMenuItem(
                                    text = { Text("分享 / 交给第三方安装器") },
                                    leadingIcon = {
                                        Icon(Icons.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(18.dp))
                                    },
                                    onClick = {
                                        showMore = false
                                        com.yunget.app.ui.screens.shareSavedFile(context, task.savePath, task.fileName)
                                    },
                                )
                                DropdownMenuItem(
                                    text = { Text("校验文件哈希") },
                                    leadingIcon = {
                                        Icon(Icons.Outlined.VerifiedUser, contentDescription = null, modifier = Modifier.size(18.dp))
                                    },
                                    onClick = {
                                        showMore = false
                                        onCheckHash()
                                    },
                                )
                                DropdownMenuItem(
                                    text = { Text("删除任务", color = MaterialTheme.colorScheme.error) },
                                    leadingIcon = {
                                        Icon(
                                            Icons.Outlined.Delete,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.error,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    },
                                    onClick = {
                                        showMore = false
                                        onRemove()
                                    },
                                )
                            }
                        }
                    } else {
                        TextButton(
                            onClick = onRemove,
                            contentPadding = compactPadding,
                            colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                        ) {
                            Icon(Icons.Outlined.Delete, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("删除", maxLines = 1, softWrap = false)
                        }
                    }
                }
            }
        }
    }
}

/** 曲线占位高度：48dp 曲线 + 上下留白，卡片总高保持在「一眼能看两三张」的范围。 */
private val CHART_AREA_HEIGHT = 48.dp

private fun taskStatusLine(task: DownloadTaskEntity, stats: DownloadStats? = null): String {
    val stage = stats?.stageLabel?.takeIf { it.isNotBlank() } ?: task.pipelineStage
    if (task.status == DownloadTaskEntity.STATUS_DOWNLOADING) {
        when (stage) {
            "SAVING" -> {
                val total = stats?.stageTotalBytes ?: 0L
                val copied = stats?.stageCopiedBytes ?: 0L
                val pct = if (total > 0L) (copied * 100L / total).toInt().coerceIn(0, 100) else -1
                return if (pct >= 0) "正在保存到下载目录 · $pct%" else "正在保存到下载目录…"
            }
            "VERIFYING" -> return "正在校验文件完整性…"
        }
    }
    val status = if (task.status == DownloadTaskEntity.STATUS_FAILED && task.pipelineStage == "SAVE_FAILED") {
        "保存失败"
    } else {
        DownloadTaskEntity.statusText(task.status)
    }
    val downloaded = task.downloadedSize.coerceAtLeast(0)
    return when {
        task.totalSize > 0 -> {
            // 显示值钳制到 total（防恢复竞态残留导致显示超总大小）
            val shown = minOf(downloaded, task.totalSize)
            "$status · ${classicDownloadSize(shown)} / ${classicDownloadSize(task.totalSize)}"
        }
        task.status == DownloadTaskEntity.STATUS_COMPLETED && downloaded > 0 ->
            "$status · ${classicDownloadSize(downloaded)}"
        else -> "$status · 已下载 ${classicDownloadSize(downloaded)} · 大小未知"
    }
}

private fun progressText(task: DownloadTaskEntity): String {
    val downloaded = task.downloadedSize.coerceAtLeast(0)
    if (task.totalSize <= 0) {
        return if (task.status == DownloadTaskEntity.STATUS_COMPLETED) {
            "已下载 ${classicDownloadSize(downloaded)}"
        } else {
            "已下载 ${classicDownloadSize(downloaded)} · 大小未知"
        }
    }
    // 显示值钳制到 total（防恢复竞态残留导致显示超总大小）
    val shown = minOf(downloaded, task.totalSize)
    val percent = (shown * 100 / task.totalSize).toInt().coerceIn(0, 100)
    return "已下载 ${classicDownloadSize(shown)} / ${classicDownloadSize(task.totalSize)} · $percent%"
}

private fun classicDownloadSize(bytes: Long): String {
    if (bytes <= 0) return "0 B"
    val units = arrayOf("B", "KB", "MB", "GB", "TB")
    var value = bytes.toDouble()
    var i = 0
    while (value >= 1024 && i < units.size - 1) {
        value /= 1024
        i++
    }
    return String.format("%.1f %s", value, units[i])
}

private fun formatSpeed(bytesPerSec: Long): String {
    if (bytesPerSec <= 0) return "0 B/s"
    val units = arrayOf("B/s", "KB/s", "MB/s", "GB/s")
    var value = bytesPerSec.toDouble()
    var i = 0
    while (value >= 1024 && i < units.size - 1) {
        value /= 1024
        i++
    }
    return String.format("%.1f %s", value, units[i])
}

private fun formatRemain(millis: Long): String {
    if (millis < 0) return "计算中"
    val sec = millis / 1000
    return when {
        sec < 60 -> "${sec}秒"
        sec < 3600 -> "${sec / 60}分${sec % 60}秒"
        else -> "${sec / 3600}时${(sec % 3600) / 60}分"
    }
}

private fun openSavedFile(
    context: android.content.Context,
    savePath: String,
    fileName: String,
    forceExternal: Boolean = false,
) {
    if (savePath.isBlank()) {
        SnackbarController.show("文件不存在或已被删除")
        return
    }
    runCatching {
        val uri = try {
            com.yunget.app.ui.screens.resolveOpenableFileUri(context, savePath, fileName, preferFileProviderForApk = true)
        } catch (_: java.io.FileNotFoundException) {
            SnackbarController.show("文件不存在或已被删除")
            return
        } catch (_: SecurityException) {
            SnackbarController.show("没有读取该文件的权限")
            return
        }
        val inferredMime = com.yunget.app.data.download.DownloadSaver.mimeOf(fileName)
        val resolverMime = context.contentResolver.getType(uri).orEmpty()
        val effectiveMime = when {
            inferredMime != "application/octet-stream" -> inferredMime
            resolverMime.isNotBlank() && resolverMime != "application/octet-stream" -> resolverMime
            else -> "*/*"
        }
        val kind = com.yunget.app.ui.preview.PreviewTypes.kindOf(fileName) ?: when {
            effectiveMime.startsWith("video/") -> com.yunget.app.ui.preview.PreviewKind.VIDEO
            effectiveMime.startsWith("audio/") -> com.yunget.app.ui.preview.PreviewKind.AUDIO
            effectiveMime.startsWith("image/") -> com.yunget.app.ui.preview.PreviewKind.IMAGE
            else -> null
        }
        if (!forceExternal && kind != null && kind != com.yunget.app.ui.preview.PreviewKind.TEXT) {
            com.yunget.app.ui.preview.PreviewLauncher.openMedia(listOf(
                com.yunget.app.ui.preview.PreviewMedia(uri.toString(), kind, title = fileName)
            ), title = fileName)
            return
        }
        com.yunget.app.ui.screens.openUriWithExternalApp(context, uri, effectiveMime, fileName)
    }.onFailure {
        SnackbarController.show("文件不存在或无法打开")
    }
}



@Composable
private fun AddDownloadDialog(
    onDismiss: () -> Unit,
    onConfirm: (url: String, name: String) -> Unit
) {
    var url by remember { mutableStateOf("") }
    var name by remember { mutableStateOf("") }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("添加下载任务") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    text = "下载文件将保存到 ${Environment.DIRECTORY_DOWNLOADS} 目录",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                OutlinedTextField(
                    value = url,
                    onValueChange = {
                        url = it
                        if (name.isBlank()) name = it.substringAfterLast('/').take(80)
                    },
                    modifier = Modifier.fillMaxWidth(),
                    placeholder = { Text("文件直链 URL") },
                    singleLine = true
                )
                OutlinedTextField(
                    value = name,
                    onValueChange = { name = it },
                    modifier = Modifier.fillMaxWidth(),
                    placeholder = { Text("保存文件名") },
                    singleLine = true
                )
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(url.trim(), name.trim()) },
                enabled = url.isNotBlank() && name.isNotBlank()
            ) { Text("开始下载") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        }
    )
}

@Composable
internal fun ClassicDownloadPreview() {
    Column(Modifier.fillMaxSize()) {
        DownloadBatchBar(true, true, 12_582_912, 1, {}, {}, {})
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            DownloadTaskCard(
                DownloadTaskEntity(id = 1, url = "https://example.com/film.mp4", fileName = "山野之间 · 旅行影像.mp4",
                    totalSize = 1_610_612_736, downloadedSize = 612_032_840,
                    status = DownloadTaskEntity.STATUS_DOWNLOADING, createTime = 0),
                DownloadStats(speed = 12_582_912, remainMillis = 79_000, chunkCount = 8, connectionLimit = 16),
                emptyList(), false, false, {}, {}, {}, {}, {},
            )
            DownloadTaskCard(
                DownloadTaskEntity(id = 2, url = "https://example.com/archive.zip", fileName = "设计资料与项目归档.zip",
                    totalSize = 268_435_456, downloadedSize = 134_217_728,
                    status = DownloadTaskEntity.STATUS_PAUSED, createTime = 0),
                null, emptyList(), false, false, {}, {}, {}, {}, {},
            )
        }
    }
}
