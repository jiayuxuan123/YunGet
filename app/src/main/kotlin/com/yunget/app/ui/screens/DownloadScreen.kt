package com.yunget.app.ui.screens

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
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
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.SizeTransform
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.BorderStroke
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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Checklist
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Pause
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.OpenInNew
import androidx.compose.material.icons.outlined.VerifiedUser
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBarScrollBehavior
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.core.content.FileProvider
import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.download.DownloadDiagnostics
import com.yunget.app.data.download.DownloadStats
import com.yunget.app.data.download.FileHashChecker
import com.yunget.app.data.download.FileHashes
import com.yunget.app.data.download.TaskTransferPolicies
import com.yunget.app.data.update.UpdateChecker
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.ModalSnackbarBox
import com.yunget.app.ui.components.FileNameText
import com.yunget.app.ui.components.SpeedChart
import com.yunget.app.ui.components.YunGetLoading
import com.yunget.app.ui.items.DownloadLiveStatistics
import com.yunget.app.ui.items.DownloadTaskActions
import com.yunget.app.ui.items.DownloadTaskItem
import com.yunget.app.ui.items.DownloadTaskListItem
import com.yunget.app.ui.items.DownloadTaskStatus
import com.yunget.app.ui.items.formatDownloadSize
import com.yunget.app.ui.items.formatDownloadSpeed
import com.yunget.app.ui.items.toDownloadListItem
import com.yunget.app.ui.theme.LocalUiMetrics
import com.yunget.app.ui.theme.effectsDefault
import com.yunget.app.ui.theme.effectsFast
import com.yunget.app.ui.theme.spatialDefault
import com.yunget.app.ui.theme.spatialFast
import com.yunget.app.ui.viewmodel.DownloadViewModel
import java.io.File
import java.util.Locale
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

internal fun shouldSwitchToActiveDownloadTab(requestId: Int, handledRequestId: Int): Boolean =
    requestId > handledRequestId

/** 页面只观察列表结构；任务进度、实时速度和曲线各自在使用处订阅。 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DownloadScreen(
    scrollBehavior: TopAppBarScrollBehavior,
    viewModel: DownloadViewModel,
    modifier: Modifier = Modifier,
    activeTabRequest: Int = 0,
) {
    if (com.yunget.app.ui.theme.LocalAppUiStyle.current == com.yunget.app.ui.theme.AppUiStyle.CLASSIC) {
        com.yunget.app.ui.classic.DownloadScreen(
            scrollBehavior = scrollBehavior,
            viewModel = viewModel,
            modifier = modifier,
            activeTabRequest = activeTabRequest,
        )
        return
    }

    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val listFlow = remember(viewModel) {
        viewModel.tasks.map { tasks -> tasks.map { it.toDownloadListItem() } }.distinctUntilChanged()
    }
    val listItems by listFlow.collectAsState(initial = viewModel.tasks.value.map { it.toDownloadListItem() })
    var showAddDialog by rememberSaveable { mutableStateOf(false) }
    var localActiveTabRequest by rememberSaveable { mutableStateOf(0) }
    var pendingDeleteId by rememberSaveable { mutableStateOf<Long?>(null) }
    var detailId by rememberSaveable { mutableStateOf<Long?>(null) }
    var hashTargetId by rememberSaveable { mutableStateOf<Long?>(null) }
    var showDeleteAllConfirm by rememberSaveable { mutableStateOf(false) }
    val permissionLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) showAddDialog = true
        else SnackbarController.show("需要存储权限才能保存到下载目录")
    }
    // Android 9 及更早的系统仍需先申请公共下载目录写权限。
    val requestAddDownload: () -> Unit = {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q ||
            ContextCompat.checkSelfPermission(context, Manifest.permission.WRITE_EXTERNAL_STORAGE) ==
            PackageManager.PERMISSION_GRANTED
        ) showAddDialog = true
        else permissionLauncher.launch(Manifest.permission.WRITE_EXTERNAL_STORAGE)
    }
    val onPause: (Long) -> Unit = remember(viewModel) { { viewModel.pause(it) } }
    val onResume: (Long) -> Unit = remember(viewModel) { { viewModel.resume(it) } }
    // 在操作发生时取最新实体，避免使用列表缓存的旧保存路径。
    val onOpen: (Long) -> Unit = remember(viewModel, context) {
        { id ->
            val task = viewModel.tasks.value.firstOrNull { it.id == id }
            if (task != null) openSavedFile(context, task.savePath, task.fileName)
        }
    }
    val onInstall: (Long) -> Unit = remember(viewModel, context, scope) {
        { id ->
            val task = viewModel.tasks.value.firstOrNull { it.id == id }
            if (task != null) {
                val expectedSha256 = TaskTransferPolicies.expectedSha256(task.transferPolicyJson)
                installApk(context, scope, task.savePath, task.fileName, expectedSha256)
            }
        }
    }
    val onDetails: (Long) -> Unit = { detailId = it }
    val onCheckHash: (Long) -> Unit = { hashTargetId = it }
    val onRemove: (Long) -> Unit = { detailId = null; pendingDeleteId = it }

    DownloadPageContent(
        listItems = listItems,
        tasks = viewModel.tasks,
        stats = viewModel.stats,
        onAdd = requestAddDownload,
        onPause = onPause,
        onResume = onResume,
        onOpen = onOpen,
        onInstall = onInstall,
        onDetails = onDetails,
        onCheckHash = onCheckHash,
        onRemove = onRemove,
        onPauseAll = { viewModel.pauseAll() },
        onResumeAll = { viewModel.resumeAll() },
        onRetryFailed = {
            val count = viewModel.retryFailed()
            if (count > 0) SnackbarController.show("已重新启动 $count 个失败任务")
        },
        onDeleteAll = { showDeleteAllConfirm = true },
        onBatchRemove = viewModel::removeBatch,
        onOpenDownloadFolder = { openDownloadFolder(context) },
        modifier = modifier.nestedScroll(scrollBehavior.nestedScrollConnection),
        activeTabRequest = activeTabRequest + localActiveTabRequest,
    )
    if (showAddDialog) {
        AddDownloadDialog(
            onDismiss = { showAddDialog = false },
            onConfirmBatch = { entries ->
                showAddDialog = false
                entries.forEach { (url, name) -> viewModel.enqueue(url, name) }
                if (entries.size > 1) {
                    SnackbarController.show("已批量添加 ${entries.size} 个下载任务")
                }
                localActiveTabRequest++
            },
        )
    }
    detailId?.let { id ->
        DownloadTaskDetails(
            id, viewModel.tasks, viewModel.stats, viewModel.speedSeries,
            onDismiss = { detailId = null },
            onPause = onPause, onResume = onResume, onOpen = onOpen,
            onInstall = onInstall, onRemove = onRemove,
            onRename = { taskId, newName ->
                viewModel.renameCompletedTask(taskId, newName) { res ->
                    res.onSuccess { updated -> SnackbarController.show("已重命名为 $updated") }
                        .onFailure { err -> SnackbarController.show("重命名失败：${err.message ?: "未知错误"}") }
                }
            },
            onFinishRecording = viewModel::finishRecording,
            terminalDiagnostics = viewModel::terminalDiagnostics,
            retryCooldownUntil = viewModel::retryCooldownUntil,
            onCancelWait = { taskId ->
                viewModel.cancelWaitAndRetry(taskId)
                SnackbarController.show("已取消等待，立即重试")
            },
            onReplaceLink = { taskId, newUrl ->
                viewModel.replaceTaskUrlInPlace(taskId, newUrl) { res ->
                    res.onSuccess { SnackbarController.show("已原位换链并从断点续传") }
                        .onFailure { err -> SnackbarController.show("换链失败：${err.message ?: "请检查链接"}") }
                }
            },
        )
    }
    hashTargetId?.let { id ->
        val target = viewModel.tasks.value.firstOrNull { it.id == id }
        if (target != null && target.savePath.isNotBlank()) {
            FileHashCheckDialog(
                fileName = target.fileName,
                savePath = target.savePath,
                onDismiss = { hashTargetId = null },
            )
        } else {
            LaunchedEffect(id) { hashTargetId = null }
        }
    }
    pendingDeleteId?.let { id ->
        DeleteTaskDialogHost(
            id = id,
            tasks = viewModel.tasks,
            onDismiss = { pendingDeleteId = null },
            onConfirm = { deleteLocal -> pendingDeleteId = null; viewModel.remove(id, deleteLocal) },
        )
    }
    if (showDeleteAllConfirm) {
        DeleteAllConfirmDialog(
            taskCount = listItems.size,
            hasCompletedFile = listItems.any { it.isCompleted && it.hasSavedFile },
            onDismiss = { showDeleteAllConfirm = false },
            onConfirm = { deleteLocal -> showDeleteAllConfirm = false; viewModel.removeAll(deleteLocal) },
        )
    }
}

/** 生产页和截图 Preview 共享此结构；只接收状态与回调，不依赖 ViewModel 或 Room。 */
@Composable
private fun DownloadPageContent(
    listItems: List<DownloadTaskListItem>,
    tasks: StateFlow<List<DownloadTaskEntity>>,
    stats: StateFlow<Map<Long, DownloadStats>>,
    onAdd: () -> Unit,
    onPause: (Long) -> Unit,
    onResume: (Long) -> Unit,
    onOpen: (Long) -> Unit,
    onInstall: (Long) -> Unit,
    onDetails: (Long) -> Unit,
    onRemove: (Long) -> Unit,
    onPauseAll: () -> Unit,
    onResumeAll: () -> Unit,
    onRetryFailed: () -> Unit = {},
    onDeleteAll: () -> Unit,
    onBatchRemove: (List<Long>, Boolean) -> Unit = { _, _ -> },
    onOpenDownloadFolder: () -> Unit = {},
    modifier: Modifier = Modifier,
    initialCompletedTab: Boolean = false,
    activeTabRequest: Int = 0,
    onCheckHash: (Long) -> Unit = {},
) {
    val ui = LocalUiMetrics.current
    val haptic = LocalHapticFeedback.current
    var handledActiveTabRequest by rememberSaveable { mutableStateOf(0) }
    val pendingActiveSwitch = shouldSwitchToActiveDownloadTab(activeTabRequest, handledActiveTabRequest)
    val pagerState = rememberPagerState(
        initialPage = if (pendingActiveSwitch) 0 else if (initialCompletedTab) 1 else 0,
        pageCount = { 2 },
    )
    val scope = rememberCoroutineScope()
    // 同一快照只建一次索引，任务卡片和目录进度按 ID 读取。
    val tasksById = remember(tasks, scope) {
        tasks.map { list -> list.associateBy { it.id } }
            .flowOn(Dispatchers.Default)
            .stateIn(scope, SharingStarted.WhileSubscribed(), tasks.value.associateBy { it.id })
    }
    var completedTab by rememberSaveable { mutableStateOf(if (pendingActiveSwitch) false else initialCompletedTab) }
    var collapsedFolders by rememberSaveable { mutableStateOf(emptyList<String>()) }
    var selectionMode by rememberSaveable { mutableStateOf(false) }
    var selectedIds by rememberSaveable { mutableStateOf(emptyList<Long>()) }
    var showBatchDeleteConfirm by rememberSaveable { mutableStateOf(false) }
    var showSearch by rememberSaveable { mutableStateOf(false) }
    var searchQuery by rememberSaveable { mutableStateOf("") }
    val filteredListItems = remember(listItems, searchQuery) {
        val kw = searchQuery.trim().lowercase()
        if (kw.isBlank()) listItems
        else listItems.filter { it.fileName.lowercase().contains(kw) }
    }
    val selectedSet = remember(selectedIds) { selectedIds.toSet() }
    val currentTabIds = remember(filteredListItems, completedTab) {
        filteredListItems.filter { it.isCompleted == completedTab }.map { it.id }
    }
    BackHandler(enabled = showSearch && !selectionMode) {
        showSearch = false
        searchQuery = ""
    }
    BackHandler(enabled = selectionMode) {
        selectionMode = false
        selectedIds = emptyList()
    }
    LaunchedEffect(listItems) {
        val valid = listItems.map { it.id }.toSet()
        val pruned = selectedIds.filter { it in valid }
        if (pruned.size != selectedIds.size) {
            selectedIds = pruned
        }
        if (selectionMode && listItems.isEmpty()) {
            selectionMode = false
        }
    }
    val activeListState = rememberLazyListState()
    val completedListState = rememberLazyListState()
    LaunchedEffect(searchQuery) {
        if (showSearch) {
            activeListState.scrollToItem(0)
            completedListState.scrollToItem(0)
        }
    }
    val completedCount = filteredListItems.count { it.isCompleted }
    val activeCount = filteredListItems.size - completedCount
    LaunchedEffect(activeTabRequest) {
        if (shouldSwitchToActiveDownloadTab(activeTabRequest, handledActiveTabRequest)) {
            handledActiveTabRequest = activeTabRequest
            completedTab = false
            if (pagerState.currentPage != 0 || pagerState.targetPage != 0) {
                pagerState.scrollToPage(0)
            }
        }
    }
    LaunchedEffect(pagerState) {
        snapshotFlow { pagerState.currentPage }.collect { page ->
            completedTab = page == 1
        }
    }
    Surface(modifier = modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Column(Modifier.fillMaxSize()) {
            if (selectionMode) {
                val allSelected = currentTabIds.isNotEmpty() && currentTabIds.all { it in selectedSet }
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = ui.space(8.dp), vertical = ui.space(4.dp)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    IconButton(
                        onClick = {
                            selectionMode = false
                            selectedIds = emptyList()
                        },
                        modifier = Modifier.size(48.dp),
                    ) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "退出多选")
                    }
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "已选 ${selectedIds.size} 项",
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.Medium,
                        )
                        Text(
                            text = if (allSelected) "当前列表已全选" else "点击或勾选任务进行批量操作",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    TextButton(
                        enabled = currentTabIds.isNotEmpty(),
                        onClick = {
                            selectedIds = if (allSelected) {
                                selectedIds.filterNot { it in currentTabIds }
                            } else {
                                (selectedIds + currentTabIds).distinct()
                            }
                        },
                    ) {
                        Text(if (allSelected) "取消全选" else "全选")
                    }
                }
            } else {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = ui.space(14.dp), vertical = ui.space(4.dp)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    DownloadTabs(
                        completedTab = completedTab,
                        activeCount = activeCount,
                        completedCount = completedCount,
                        onSelect = { completed ->
                            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                            scope.launch {
                                pagerState.animateScrollToPage(if (completed) 1 else 0)
                            }
                        },
                        modifier = Modifier.weight(1f),
                    )
                    FilledIconButton(
                        onClick = {
                            haptic.performHapticFeedback(HapticFeedbackType.Confirm)
                            onAdd()
                        },
                        modifier = Modifier.size(48.dp),
                        shape = com.yunget.app.ui.theme.yunUiButtonShape(),
                    ) {
                        Icon(Icons.Filled.Add, contentDescription = "添加下载任务")
                    }
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f))
                AnimatedVisibility(
                    visible = showSearch,
                    enter = fadeIn(effectsDefault()) + expandVertically(spatialDefault()),
                    exit = fadeOut(effectsFast()) + shrinkVertically(spatialFast()),
                ) {
                    OutlinedTextField(
                        value = searchQuery,
                        onValueChange = { searchQuery = it },
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = ui.space(14.dp), vertical = ui.space(4.dp)),
                        placeholder = { Text("按文件名搜索下载任务…") },
                        leadingIcon = { Icon(Icons.Outlined.Search, contentDescription = null) },
                        trailingIcon = {
                            IconButton(onClick = {
                                if (searchQuery.isEmpty()) showSearch = false else searchQuery = ""
                            }) {
                                Icon(Icons.Filled.Close, contentDescription = if (searchQuery.isEmpty()) "关闭搜索" else "清空搜索")
                            }
                        },
                        singleLine = true,
                        shape = RoundedCornerShape(14.dp),
                    )
                }
            }
            HorizontalPager(
                state = pagerState,
                modifier = Modifier.weight(1f).fillMaxWidth(),
                key = { it },
            ) {
                val pageCompleted = it == 1
                DownloadTaskPage(
                    listItems = filteredListItems,
                    showSearch = showSearch,
                    onSearch = {
                        showSearch = !showSearch
                        if (!showSearch) searchQuery = ""
                    },
                    onFolder = onOpenDownloadFolder,
                    completedTab = pageCompleted,
                    listState = if (pageCompleted) completedListState else activeListState,
                    collapsedFolders = collapsedFolders,
                    tasksById = tasksById,
                    stats = stats,
                    activeCount = activeCount,
                    completedCount = completedCount,
                    selectionMode = selectionMode,
                    selectedIds = selectedSet,
                    onEnterSelection = { id ->
                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        selectionMode = true
                        if (id !in selectedIds) selectedIds = selectedIds + id
                    },
                    onStartSelectionMode = {
                        haptic.performHapticFeedback(HapticFeedbackType.Confirm)
                        selectionMode = true
                        selectedIds = emptyList()
                    },
                    onToggleSelect = { id ->
                        selectedIds = if (id in selectedIds) selectedIds - id else selectedIds + id
                    },
                    onToggleFolder = { folder ->
                        collapsedFolders = if (folder in collapsedFolders) {
                            collapsedFolders - folder
                        } else {
                            collapsedFolders + folder
                        }
                    },
                    onSwitchTab = {
                        scope.launch { pagerState.animateScrollToPage(if (pageCompleted) 0 else 1) }
                    },
                    onAdd = onAdd,
                    onPause = onPause,
                    onResume = onResume,
                    onOpen = onOpen,
                    onInstall = onInstall,
                    onDetails = onDetails,
                    onCheckHash = onCheckHash,
                    onRemove = onRemove,
                    onPauseAll = onPauseAll,
                    onResumeAll = onResumeAll,
                    onRetryFailed = onRetryFailed,
                    onDeleteAll = onDeleteAll,
                )
            }
            AnimatedVisibility(
                visible = selectionMode,
                enter = fadeIn(effectsDefault()) + expandVertically(spatialDefault()),
                exit = fadeOut(effectsFast()) + shrinkVertically(spatialFast()),
            ) {
                val selectedItems = listItems.filter { it.id in selectedSet }
                val activeSelected = selectedItems.filter { it.isActive }.map { it.id }
                val pausedSelected = selectedItems.filter { it.status == DownloadTaskEntity.STATUS_PAUSED }.map { it.id }
                val failedSelected = selectedItems.filter { it.status == DownloadTaskEntity.STATUS_FAILED }.map { it.id }
                DownloadMultiSelectBottomBar(
                    selectedCount = selectedItems.size,
                    activeCount = activeSelected.size,
                    pausedCount = pausedSelected.size,
                    failedCount = failedSelected.size,
                    onBatchPause = { activeSelected.forEach(onPause) },
                    onBatchResume = { pausedSelected.forEach(onResume) },
                    onBatchRetry = { failedSelected.forEach(onResume) },
                    onBatchDelete = { showBatchDeleteConfirm = true },
                )
            }
        }
    }
    if (showBatchDeleteConfirm && selectedIds.isNotEmpty()) {
        val selectedItems = listItems.filter { it.id in selectedSet }
        val hasCompletedFile = selectedItems.any { it.isCompleted && it.hasSavedFile }
        BatchDeleteConfirmDialog(
            count = selectedItems.size,
            hasCompletedFile = hasCompletedFile,
            onDismiss = { showBatchDeleteConfirm = false },
            onConfirm = { deleteLocal ->
                showBatchDeleteConfirm = false
                onBatchRemove(selectedIds.toList(), deleteLocal)
                selectionMode = false
                selectedIds = emptyList()
            },
        )
    }
}

@Composable
private fun DownloadTaskPage(
    showSearch: Boolean,
    onSearch: () -> Unit,
    onFolder: () -> Unit,
    listItems: List<DownloadTaskListItem>,
    completedTab: Boolean,
    listState: androidx.compose.foundation.lazy.LazyListState,
    collapsedFolders: List<String>,
    tasksById: StateFlow<Map<Long, DownloadTaskEntity>>,
    stats: StateFlow<Map<Long, DownloadStats>>,
    activeCount: Int,
    completedCount: Int,
    selectionMode: Boolean,
    selectedIds: Set<Long>,
    onEnterSelection: (Long) -> Unit,
    onStartSelectionMode: () -> Unit,
    onToggleSelect: (Long) -> Unit,
    onToggleFolder: (String) -> Unit,
    onSwitchTab: () -> Unit,
    onAdd: () -> Unit,
    onPause: (Long) -> Unit,
    onResume: (Long) -> Unit,
    onOpen: (Long) -> Unit,
    onInstall: (Long) -> Unit,
    onDetails: (Long) -> Unit,
    onRemove: (Long) -> Unit,
    onPauseAll: () -> Unit,
    onResumeAll: () -> Unit,
    onRetryFailed: () -> Unit = {},
    onDeleteAll: () -> Unit,
    onCheckHash: (Long) -> Unit = {},
) {
    val ui = LocalUiMetrics.current
    val (rootTasks, folderGroups) = remember(listItems, completedTab) {
        val visible = listItems.filter { it.isCompleted == completedTab }
        val (folders, roots) = visible.partition { it.fileName.contains('/') }
        roots to folders.groupBy { it.fileName.substringBefore('/') }
    }
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        state = listState,
        contentPadding = PaddingValues(
            start = ui.space(14.dp), end = ui.space(14.dp),
            top = ui.space(4.dp), bottom = ui.space(96.dp),
        ),
        verticalArrangement = Arrangement.spacedBy(if (completedTab) ui.space(8.dp) else ui.space(10.dp)),
    ) {
        if (!selectionMode || listItems.isNotEmpty()) {
            item(key = "download_overview", contentType = "overview") {
                DownloadOverview(
                    showSearch = showSearch, onSearch = onSearch, onFolder = onFolder,
                    listItems = listItems,
                    completedTab = completedTab,
                    stats = stats,
                    selectionMode = selectionMode,
                    onStartSelectionMode = onStartSelectionMode,
                    onPauseAll = onPauseAll,
                    onResumeAll = onResumeAll,
                    onRetryFailed = onRetryFailed,
                    onDeleteAll = onDeleteAll,
                )
            }
        }
        if (rootTasks.isEmpty() && folderGroups.isEmpty()) {
            item(key = "download_empty", contentType = "empty") {
                EmptyDownloadState(
                    completedTab = completedTab,
                    hasOtherTasks = if (completedTab) activeCount > 0 else completedCount > 0,
                    onSwitchTab = onSwitchTab,
                    onAdd = onAdd,
                )
            }
        }
        items(rootTasks, key = { "download:${it.id}" }, contentType = { "task" }) { task ->
            SelectableDownloadTaskWrapper(
                selectionMode = selectionMode,
                selected = task.id in selectedIds,
                onDetailsClick = { onDetails(task.id) },
                onEnterSelection = { onEnterSelection(task.id) },
                onToggleSelect = { onToggleSelect(task.id) },
                modifier = Modifier.animateItem(
                    fadeInSpec = null, fadeOutSpec = null, placementSpec = spatialDefault(),
                ),
            ) {
                DownloadTaskItem(
                    item = task, tasksById = tasksById, stats = stats,
                    onPause = onPause, onResume = onResume, onOpen = onOpen,
                    onInstall = onInstall, onDetails = onDetails, onRemove = onRemove,
                    onCheckHash = onCheckHash,
                )
            }
        }
        folderGroups.forEach { (folder, children) ->
            val expanded = folder !in collapsedFolders
            item(key = "folder:$folder", contentType = "folder") {
                DownloadFolderHeader(
                    folder = folder, children = children, tasksById = tasksById, expanded = expanded,
                    onToggle = { onToggleFolder(folder) },
                    modifier = Modifier.animateItem(
                        fadeInSpec = null, fadeOutSpec = null, placementSpec = spatialDefault(),
                    ),
                )
            }
            if (expanded) {
                // 子任务独立懒加载；展开大目录也不一次性组合全部任务。
                items(children, key = { "download:${it.id}" }, contentType = { "task" }) { task ->
                    SelectableDownloadTaskWrapper(
                        selectionMode = selectionMode,
                        selected = task.id in selectedIds,
                        onDetailsClick = { onDetails(task.id) },
                    onEnterSelection = { onEnterSelection(task.id) },
                        onToggleSelect = { onToggleSelect(task.id) },
                        modifier = Modifier.animateItem(
                            fadeInSpec = null, fadeOutSpec = null, placementSpec = spatialDefault(),
                        ),
                    ) {
                        DownloadTaskItem(
                            item = task, tasksById = tasksById, stats = stats,
                            onPause = onPause, onResume = onResume, onOpen = onOpen,
                            onInstall = onInstall, onDetails = onDetails, onRemove = onRemove,
                            inFolder = true,
                            onCheckHash = onCheckHash,
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun SelectableDownloadTaskWrapper(
    selectionMode: Boolean,
    selected: Boolean,
    onDetailsClick: () -> Unit,
    onEnterSelection: () -> Unit,
    onToggleSelect: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .combinedClickable(
                onClick = { if (selectionMode) onToggleSelect() else onDetailsClick() },
                onClickLabel = if (selectionMode) "切换选择" else "查看任务详情",
                onLongClick = { if (!selectionMode) onEnterSelection() else onToggleSelect() },
            ),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        AnimatedVisibility(visible = selectionMode) {
            Checkbox(
                checked = selected,
                onCheckedChange = { onToggleSelect() },
                modifier = Modifier.padding(end = 4.dp),
            )
        }
        Box(modifier = Modifier.weight(1f)) {
            content()
            if (selectionMode) {
                // 多选态拦截子项内部按钮点击，整张卡片单击直接切换勾选状态
                Box(
                    modifier = Modifier
                        .matchParentSize()
                        .clickable(onClick = onToggleSelect),
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun DownloadMultiSelectBottomBar(
    selectedCount: Int,
    activeCount: Int,
    pausedCount: Int,
    failedCount: Int,
    onBatchPause: () -> Unit,
    onBatchResume: () -> Unit,
    onBatchRetry: () -> Unit,
    onBatchDelete: () -> Unit,
) {
    Surface(
        color = MaterialTheme.colorScheme.surfaceContainerHigh,
        shadowElevation = 6.dp,
        modifier = Modifier.fillMaxWidth(),
    ) {
        val buttonPadding = PaddingValues(horizontal = 4.dp, vertical = 6.dp)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 8.dp, vertical = 6.dp),
            horizontalArrangement = Arrangement.spacedBy(4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            TextButton(
                onClick = onBatchPause,
                enabled = activeCount > 0,
                modifier = Modifier.weight(1f),
                contentPadding = buttonPadding,
            ) {
                Icon(Icons.Outlined.Pause, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(4.dp))
                Text("暂停", maxLines = 1, softWrap = false)
            }
            TextButton(
                onClick = onBatchResume,
                enabled = pausedCount > 0,
                modifier = Modifier.weight(1f),
                contentPadding = buttonPadding,
            ) {
                Icon(Icons.Outlined.PlayArrow, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(4.dp))
                Text("继续", maxLines = 1, softWrap = false)
            }
            TextButton(
                onClick = onBatchRetry,
                enabled = failedCount > 0,
                modifier = Modifier.weight(1f),
                contentPadding = buttonPadding,
            ) {
                Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(4.dp))
                Text("重试", maxLines = 1, softWrap = false)
            }
            TextButton(
                onClick = onBatchDelete,
                enabled = selectedCount > 0,
                modifier = Modifier.weight(1f),
                contentPadding = buttonPadding,
                colors = ButtonDefaults.textButtonColors(
                    contentColor = MaterialTheme.colorScheme.error,
                ),
            ) {
                Icon(Icons.Outlined.Delete, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(4.dp))
                Text("删除", maxLines = 1, softWrap = false)
            }
        }
    }
}

@Composable
internal fun BatchDeleteConfirmDialog(
    count: Int,
    hasCompletedFile: Boolean,
    onDismiss: () -> Unit,
    onConfirm: (Boolean) -> Unit,
) {
    var deleteLocal by rememberSaveable(count) { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = onDismiss,
        shape = RoundedCornerShape(24.dp),
        title = { Text("删除选中的 $count 项任务？") },
        text = {
            Column(
                modifier = Modifier.verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text("确定删除选中的 $count 个下载任务吗？未完成任务的临时文件也会被清除。")
                if (hasCompletedFile) {
                    DeleteLocalFileOption(deleteLocal) { deleteLocal = it }
                    Text(
                        "勾选后会同时删除已保存的本地文件或文件夹，无法恢复。",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(deleteLocal && hasCompletedFile) },
                modifier = Modifier.heightIn(min = 48.dp),
                shape = RoundedCornerShape(16.dp),
                colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
            ) { Text("批量删除") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, modifier = Modifier.heightIn(min = 48.dp)) { Text("取消") }
        },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DownloadTabs(
    completedTab: Boolean,
    activeCount: Int,
    completedCount: Int,
    onSelect: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = MaterialTheme.colorScheme
    val large = LocalDensity.current.fontScale > 1.3f
    Row(modifier.selectableGroup(), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        for (done in listOf(false, true)) {
            val selected = completedTab == done
            val count = if (done) completedCount else activeCount
            val label = if (done) "已完成" else "下载中"
            val tint = if (selected) colors.primary else colors.onSurfaceVariant
            Column(
                modifier = Modifier.weight(1f)
                    .selectable(selected = selected, role = Role.Tab, onClick = { onSelect(done) })
                    .heightIn(min = 48.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.CenterHorizontally),
                    modifier = Modifier.fillMaxWidth().padding(vertical = 10.dp),
                ) {
                    Text(
                        label, color = tint, modifier = Modifier.align(Alignment.CenterVertically),
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                    )
                    Surface(
                        color = if (selected) colors.primaryContainer else colors.surfaceContainerHigh,
                        shape = RoundedCornerShape(8.dp),
                        modifier = Modifier.align(Alignment.CenterVertically),
                    ) {
                        Text(
                            count.toString(), Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
                            style = if (large) MaterialTheme.typography.labelSmall else MaterialTheme.typography.labelMedium,
                            color = if (selected) colors.onPrimaryContainer else colors.onSurfaceVariant,
                        )
                    }
                }
                Box(Modifier.width(32.dp).height(3.dp).background(
                    if (selected) colors.primary else androidx.compose.ui.graphics.Color.Transparent,
                    RoundedCornerShape(2.dp),
                ))
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun DownloadOverview(
    showSearch: Boolean,
    onSearch: () -> Unit,
    onFolder: () -> Unit,
    listItems: List<DownloadTaskListItem>,
    completedTab: Boolean,
    stats: StateFlow<Map<Long, DownloadStats>>,
    selectionMode: Boolean,
    onStartSelectionMode: () -> Unit,
    onPauseAll: () -> Unit,
    onResumeAll: () -> Unit,
    onRetryFailed: () -> Unit = {},
    onDeleteAll: () -> Unit,
) {
    val ui = LocalUiMetrics.current
    val downloading = listItems.count { it.status == DownloadTaskEntity.STATUS_DOWNLOADING }
    val pending = listItems.count { it.status == DownloadTaskEntity.STATUS_PENDING }
    val paused = listItems.count { it.status == DownloadTaskEntity.STATUS_PAUSED }
    val failed = listItems.count { it.status == DownloadTaskEntity.STATUS_FAILED }
    val completed = listItems.count { it.isCompleted }
    var showActions by remember(completedTab) { mutableStateOf(false) }
    val activeIds = remember(listItems) {
        listItems.filter { it.status == DownloadTaskEntity.STATUS_DOWNLOADING }.map { it.id }.toSet()
    }
    val headline = when {
        completedTab -> if (showSearch) "匹配 $completed 项" else "已保存"
        listItems.isEmpty() -> "下载队列"
        downloading > 0 -> "$downloading 项正在下载"
        pending > 0 -> "$pending 项等待下载"
        failed > 0 -> "$failed 项下载需要重试"
        paused > 0 -> "$paused 项下载已暂停"
        else -> "下载队列已完成"
    }
    Row(
        Modifier.fillMaxWidth().padding(start = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Start,
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(headline, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (!completedTab && activeIds.size > 1) DownloadTotalSpeed(activeIds, stats)
            if (!completedTab) {
                val otherStates = listOfNotNull(
                    "等待 $pending".takeIf { downloading > 0 && pending > 0 },
                    "失败 $failed".takeIf { downloading + pending > 0 && failed > 0 },
                    "暂停 $paused".takeIf { downloading + pending + failed > 0 && paused > 0 },
                )
                if (otherStates.isNotEmpty()) Text(
                    otherStates.joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        val currentTabHasItems = if (completedTab) completed > 0 else (downloading + pending + paused + failed) > 0
        val toolbarIconTint = MaterialTheme.colorScheme.onSurfaceVariant
        if (!selectionMode) {
            IconButton(onClick = onSearch, modifier = Modifier.size(48.dp)) {
                Icon(
                    if (showSearch) Icons.Filled.Close else Icons.Outlined.Search,
                    contentDescription = if (showSearch) "关闭搜索" else "搜索下载任务",
                    tint = if (showSearch) MaterialTheme.colorScheme.primary else toolbarIconTint,
                )
            }
            IconButton(onClick = onFolder, modifier = Modifier.size(48.dp)) {
                Icon(
                    Icons.Outlined.Folder,
                    contentDescription = "打开下载文件夹",
                    tint = toolbarIconTint,
                )
            }
        }
        if (!selectionMode && currentTabHasItems && LocalDensity.current.fontScale <= 1.25f) {
            IconButton(onClick = onStartSelectionMode, modifier = Modifier.size(48.dp)) {
                Icon(
                    Icons.Outlined.Checklist,
                    contentDescription = "多选批量操作",
                    tint = toolbarIconTint,
                )
            }
        }
        if (!selectionMode && currentTabHasItems) Box {
            IconButton(onClick = { showActions = true }, modifier = Modifier.size(48.dp)) {
                Icon(
                    Icons.Outlined.MoreVert,
                    contentDescription = "批量操作",
                    tint = toolbarIconTint,
                )
            }
            DropdownMenu(expanded = showActions, onDismissRequest = { showActions = false }) {
                if (!selectionMode && currentTabHasItems) {
                    DropdownMenuItem(text = { Text("多选批量操作") }, onClick = {
                        showActions = false
                        onStartSelectionMode()
                    })
                }
                if (!completedTab && downloading + pending > 0) {
                    DropdownMenuItem(text = { Text("全部暂停") }, onClick = {
                        showActions = false
                        onPauseAll()
                    })
                }
                if (!completedTab && failed > 0) {
                    DropdownMenuItem(text = { Text("仅重试失败任务 ($failed)") }, onClick = {
                        showActions = false
                        onRetryFailed()
                    })
                }
                if (!completedTab && paused + failed > 0) {
                    DropdownMenuItem(text = { Text("全部开始") }, onClick = {
                        showActions = false
                        onResumeAll()
                    })
                }
                DropdownMenuItem(
                    text = { Text("删除全部任务") },
                    onClick = {
                        showActions = false
                        onDeleteAll()
                    },
                )
            }
        }
    }
}

@Composable
private fun DownloadTotalSpeed(activeIds: Set<Long>, stats: StateFlow<Map<Long, DownloadStats>>) {
    val speedFlow = remember(stats, activeIds) {
        stats.map { values -> activeIds.sumOf { values[it]?.speed?.coerceAtLeast(0) ?: 0L } }.distinctUntilChanged()
    }
    val speed by speedFlow.collectAsState(initial = activeIds.sumOf { stats.value[it]?.speed?.coerceAtLeast(0) ?: 0L })
    Text(
        text = "总速度 ${formatDownloadSpeed(speed)}",
        style = MaterialTheme.typography.titleSmall,
        color = MaterialTheme.colorScheme.primary,
    )
}

@Composable
private fun DownloadFolderHeader(
    folder: String,
    children: List<DownloadTaskListItem>,
    tasksById: StateFlow<Map<Long, DownloadTaskEntity>>,
    expanded: Boolean,
    onToggle: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val rotation = animateFloatAsState(
        targetValue = if (expanded) 180f else 0f,
        animationSpec = spatialFast(), label = "downloadFolderExpansion",
    )
    val description = if (expanded) "已展开，点按收起" else "已收起，点按展开"
    Surface(
        onClick = onToggle,
        modifier = modifier.fillMaxWidth().heightIn(min = 48.dp).semantics { stateDescription = description },
        shape = com.yunget.app.ui.theme.yunUiCardShape(),
        color = com.yunget.app.ui.theme.yunUiCardContainerColor(),
        border = com.yunget.app.ui.theme.yunUiCardBorder(),
        shadowElevation = com.yunget.app.ui.theme.yunUiCardShadowElevation(),
    ) {
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Outlined.Folder, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    FileNameText(folder, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                    Text(
                        text = "${children.size} 个文件 · ${children.count { it.isCompleted }} 个已完成",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Icon(
                    Icons.Outlined.ExpandMore, contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.graphicsLayer { rotationZ = rotation.value },
                )
            }
            DownloadFolderProgress(children, tasksById)
        }
    }
}

private data class FolderProgress(val downloaded: Long, val total: Long, val hasUnknownSize: Boolean)

@Composable
private fun DownloadFolderProgress(
    children: List<DownloadTaskListItem>,
    tasksById: StateFlow<Map<Long, DownloadTaskEntity>>,
) {
    val ids = remember(children) { children.map { it.id } }
    val progressFlow = remember(tasksById, ids) {
        tasksById.map { index -> folderProgress(ids.mapNotNull(index::get)) }.distinctUntilChanged()
    }
    val progress by progressFlow.collectAsState(initial = folderProgress(ids.mapNotNull(tasksById.value::get)))
    val fraction = if (!progress.hasUnknownSize && progress.total > 0) {
        (progress.downloaded.toDouble() / progress.total).toFloat().coerceIn(0f, 1f)
    } else 0f
    val animatedProgress = animateFloatAsState(
        targetValue = fraction, animationSpec = effectsDefault(), label = "downloadFolderProgress",
    )
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (!progress.hasUnknownSize && progress.total > 0) {
            com.yunget.app.ui.theme.YunUiProgressBar(
                progress = { animatedProgress.value.coerceIn(0f, 1f) },
                modifier = Modifier.fillMaxWidth(),
                trackColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                waving = children.any { it.isActive },
            )
        }
        Text(
            text = if (progress.hasUnknownSize) {
                "已下载 ${formatDownloadSize(progress.downloaded)} · 部分文件大小未知"
            } else "${formatDownloadSize(progress.downloaded)} / ${formatDownloadSize(progress.total)}",
            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

private fun folderProgress(tasks: List<DownloadTaskEntity>) = FolderProgress(
    downloaded = tasks.sumOf {
        if (it.totalSize > 0) it.downloadedSize.coerceIn(0, it.totalSize) else it.downloadedSize.coerceAtLeast(0)
    },
    total = tasks.sumOf { it.totalSize.coerceAtLeast(0) },
    hasUnknownSize = tasks.any { it.totalSize <= 0 },
)

@Composable
private fun EmptyDownloadState(
    completedTab: Boolean,
    hasOtherTasks: Boolean,
    onSwitchTab: () -> Unit,
    onAdd: () -> Unit,
) {
    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 24.dp, vertical = 40.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Icon(Icons.Outlined.Download, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(40.dp))
        Text(
            text = if (completedTab) "还没有已完成的文件" else "暂无下载任务",
            style = MaterialTheme.typography.titleMedium, textAlign = TextAlign.Center,
        )
        Text(
            text = if (completedTab) "下载完成后文件会显示在这里，可直接打开或预览"
            else "解析分享链接，或手动添加文件直链",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center,
        )
        FilledTonalButton(
            onClick = if (hasOtherTasks) onSwitchTab else onAdd,
            modifier = Modifier.heightIn(min = 48.dp),
            shape = com.yunget.app.ui.theme.yunUiButtonShape(),
            colors = ButtonDefaults.filledTonalButtonColors(
                containerColor = MaterialTheme.colorScheme.primaryContainer,
                contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
            ),
        ) {
            Text(if (hasOtherTasks) {
                if (completedTab) "查看下载任务" else "查看已完成"
            } else "手动添加下载")
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun DownloadTaskDetails(
    id: Long,
    tasks: StateFlow<List<DownloadTaskEntity>>,
    stats: StateFlow<Map<Long, DownloadStats>>,
    speedSeries: StateFlow<Map<Long, List<Long>>>,
    onDismiss: () -> Unit,
    onPause: (Long) -> Unit,
    onResume: (Long) -> Unit,
    onOpen: (Long) -> Unit,
    onInstall: (Long) -> Unit,
    onRemove: (Long) -> Unit,
    onRename: (Long, String) -> Unit = { _, _ -> },
    onFinishRecording: (Long) -> Unit = {},
    terminalDiagnostics: (Long) -> DownloadDiagnostics? = { null },
    retryCooldownUntil: (Long) -> Long? = { null },
    onCancelWait: (Long) -> Unit = {},
    onReplaceLink: (Long, String) -> Unit = { _, _ -> },
) {
    val taskFlow = remember(tasks, id) { tasks.map { it.firstOrNull { task -> task.id == id } }.distinctUntilChanged() }
    val task by taskFlow.collectAsState(initial = tasks.value.firstOrNull { it.id == id })
    val current = task
    if (current == null) {
        LaunchedEffect(id) { onDismiss() }
        return
    }
    var showHashDialog by rememberSaveable(id) { mutableStateOf(false) }
    var showRenameDialog by rememberSaveable(id) { mutableStateOf(false) }
    var showReplaceLinkDialog by rememberSaveable(id) { mutableStateOf(false) }
    val detailContext = LocalContext.current
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        shape = RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp),
        containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
    ) {
        ModalSnackbarBox {
        Column(
            modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState())
                .padding(start = 24.dp, end = 24.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Text("任务详情", style = MaterialTheme.typography.titleLarge)
            val pipelineStatusLabel = if (
                current.status == DownloadTaskEntity.STATUS_DOWNLOADING ||
                current.status == DownloadTaskEntity.STATUS_FAILED
            ) {
                when (current.pipelineStage) {
                    "PROCESSING" -> if (current.status == DownloadTaskEntity.STATUS_FAILED) "处理失败" else "处理中"
                    "SAVING" -> if (current.status == DownloadTaskEntity.STATUS_FAILED) "保存失败" else "保存中"
                    "SAVE_FAILED" -> "保存失败"
                    else -> null
                }
            } else {
                null
            }
            if (pipelineStatusLabel != null) {
                DownloadDetailStatus(current.status, pipelineStatusLabel)
            } else {
                DownloadTaskStatus(current.status)
            }
            DownloadDetailField("文件名", current.fileName)
            val shown = if (current.totalSize > 0) current.downloadedSize.coerceIn(0, current.totalSize)
            else current.downloadedSize.coerceAtLeast(0)
            DownloadDetailField(
                "下载进度",
                if (current.totalSize > 0) "${formatDownloadSize(shown)} / ${formatDownloadSize(current.totalSize)}"
                else "已下载 ${formatDownloadSize(shown)} · 大小未知",
            )
            if (current.status == DownloadTaskEntity.STATUS_DOWNLOADING) DownloadLiveStatistics(id, current.pipelineStage, stats)
            val recordingFlow = remember(stats, id) { stats.map { it[id]?.liveRecording == true }.distinctUntilChanged() }
            val recording by recordingFlow.collectAsState(initial = false)
            if (recording && current.status == DownloadTaskEntity.STATUS_DOWNLOADING) {
                TextButton(onClick = { onFinishRecording(id) }) { Text("结束录制并保存") }
            }
            DownloadDiagnosticsRows(id, stats, terminalDiagnostics(id))
            if (current.avgSpeed > 0) DownloadDetailField("平均速度", formatDownloadSpeed(current.avgSpeed))
            DownloadSpeedHistory(id, speedSeries)
            if (current.errorMsg.isNotBlank()) DownloadDetailField("失败原因", current.errorMsg, isError = true)
            if (current.status == DownloadTaskEntity.STATUS_FAILED) {
                val failDiag = terminalDiagnostics(id)
                val cooldownUntil = retryCooldownUntil(id)
                val failInfo = com.yunget.app.data.download.DownloadFailureClassifier.classify(
                    task = current,
                    diag = failDiag,
                    retryUntilMs = cooldownUntil,
                )
                DownloadDetailField(
                    "失败分类与定位",
                    "${failInfo.category.label}（${failInfo.origin.label}） · 阶段：${failInfo.stageLabel}",
                    isError = true,
                )
                DownloadDetailField("建议下一步", failInfo.actionHint)
                if (failInfo.retryAfterSec > 0) {
                    DownloadDetailField("下次重试等待", "约 ${failInfo.retryAfterSec} 秒后可继续")
                }
                if (failInfo.category == com.yunget.app.data.download.FailureCategory.STORAGE_SPACE ||
                    failInfo.category == com.yunget.app.data.download.FailureCategory.STORAGE_PERM
                ) {
                    val freeExt = runCatching { Environment.getExternalStorageDirectory().usableSpace }.getOrDefault(0L)
                    DownloadDetailField("外部存储可用空间", formatDownloadSize(freeExt))
                }
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    if (failInfo.retryAfterSec > 0) {
                        FilledTonalButton(onClick = { onCancelWait(id) }) {
                            Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("取消等待立即重试")
                        }
                    }
                    FilledTonalButton(onClick = { showReplaceLinkDialog = true }) {
                        Icon(Icons.Outlined.Edit, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("原位换链")
                    }
                    androidx.compose.material3.OutlinedButton(
                        onClick = {
                            val sanitized = com.yunget.app.data.download.DownloadFailureClassifier.sanitizedReason(
                                task = current,
                                diag = failDiag,
                                retryUntilMs = cooldownUntil,
                            )
                            val cm = detailContext.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                            cm.setPrimaryClip(ClipData.newPlainText("yunget-failure", sanitized))
                            SnackbarController.show("已复制脱敏失败原因（不含链接与文件名）")
                        },
                    ) {
                        Icon(Icons.Outlined.ContentCopy, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("复制脱敏原因")
                    }
                }
            }
            DownloadDetailField("保存位置", current.savePath.ifBlank { "完成后保存到设置的下载目录" })
            DownloadDetailField("下载地址", current.url)
            if (current.platform.isNotBlank()) DownloadDetailField("来源", current.platform)
            if (current.transferPolicyJson != "{}") {
                val policyLabel = remember(current.transferPolicyJson) { TaskTransferPolicies.label(current.transferPolicyJson) }
                DownloadDetailField("传输参数", policyLabel)
            }
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            if (current.status == DownloadTaskEntity.STATUS_COMPLETED && current.savePath.isNotBlank()) {
                FilledTonalButton(
                    onClick = { openSavedFile(detailContext, current.savePath, current.fileName, forceExternal = true) },
                    modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                    shape = RoundedCornerShape(14.dp),
                ) {
                    Icon(Icons.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text("用其他应用打开")
                }
                FilledTonalButton(
                    onClick = { shareSavedFile(detailContext, current.savePath, current.fileName) },
                    modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                    shape = RoundedCornerShape(14.dp),
                ) {
                    Icon(Icons.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text("分享 / 交给第三方安装器")
                }
                FilledTonalButton(
                    onClick = { showRenameDialog = true },
                    modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                    shape = RoundedCornerShape(14.dp),
                ) {
                    Icon(Icons.Outlined.Edit, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text("重命名本地文件")
                }
                FilledTonalButton(
                    onClick = { showHashDialog = true },
                    modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                    shape = RoundedCornerShape(14.dp),
                ) {
                    Icon(Icons.Outlined.VerifiedUser, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text("校验文件哈希（MD5 / SHA-1 / SHA-256）")
                }
            }
            DownloadTaskActions(
                item = current.toDownloadListItem(),
                onPause = onPause, onResume = onResume, onOpen = onOpen,
                onInstall = onInstall, onRemove = onRemove,
            )
            TextButton(
                onClick = onDismiss,
                modifier = Modifier.align(Alignment.End).heightIn(min = 48.dp),
                shape = RoundedCornerShape(16.dp),
            ) { Text("关闭") }
        }

        }
    }
    if (showHashDialog) {
        FileHashCheckDialog(
            fileName = current.fileName,
            savePath = current.savePath,
            onDismiss = { showHashDialog = false },
        )
    }
    if (showReplaceLinkDialog) {
        var newUrlInput by rememberSaveable(current.id) { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { showReplaceLinkDialog = false },
            shape = RoundedCornerShape(24.dp),
            title = { Text("原位换链续传") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "粘贴同一文件的新高速直链后，将在原任务原地替换下载地址并保留已下载断点继续传输：",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    OutlinedTextField(
                        value = newUrlInput,
                        onValueChange = { newUrlInput = it },
                        label = { Text("新的 http:// 或 https:// 直链") },
                        minLines = 2,
                        maxLines = 4,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        showReplaceLinkDialog = false
                        onReplaceLink(current.id, newUrlInput.trim())
                    },
                    enabled = newUrlInput.trim().startsWith("http://", ignoreCase = true) ||
                        newUrlInput.trim().startsWith("https://", ignoreCase = true),
                ) { Text("原位替换并续传") }
            },
            dismissButton = {
                TextButton(onClick = { showReplaceLinkDialog = false }) { Text("取消") }
            },
        )
    }
    if (showRenameDialog) {
        val baseFileName = remember(current.fileName) { current.fileName.substringAfterLast('/') }
        var renameInput by rememberSaveable(current.id, baseFileName) { mutableStateOf(baseFileName) }
        AlertDialog(
            onDismissRequest = { showRenameDialog = false },
            shape = RoundedCornerShape(24.dp),
            title = { Text("重命名本地文件") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "将直接重命名已保存的文件并同步更新任务记录（请保留正确后缀名）：",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    OutlinedTextField(
                        value = renameInput,
                        onValueChange = { renameInput = it },
                        label = { Text("新文件名") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                TextButton(
                    enabled = renameInput.trim().isNotBlank() && renameInput.trim() != baseFileName,
                    onClick = {
                        showRenameDialog = false
                        onRename(current.id, renameInput.trim())
                    },
                ) { Text("确认重命名") }
            },
            dismissButton = {
                TextButton(onClick = { showRenameDialog = false }) { Text("取消") }
            },
        )
    }
}

/**
 * 已完成任务文件哈希校验弹窗：流式计算 MD5 / SHA-1 / SHA-256，支持粘贴期望值实时比对与一键复制。
 */
@Composable
internal fun FileHashCheckDialog(
    fileName: String,
    savePath: String,
    onDismiss: () -> Unit,
) {
    val context = LocalContext.current
    var hashes by remember(savePath) { mutableStateOf<FileHashes?>(null) }
    var errorMsg by remember(savePath) { mutableStateOf<String?>(null) }
    var bytesRead by remember(savePath) { mutableLongStateOf(0L) }
    var retryTick by remember(savePath) { mutableIntStateOf(0) }
    var expectedHash by rememberSaveable(savePath) { mutableStateOf("") }

    LaunchedEffect(savePath, retryTick) {
        hashes = null
        errorMsg = null
        bytesRead = 0L
        try {
            hashes = FileHashChecker.compute(context, savePath) { read ->
                bytesRead = read
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (t: Throwable) {
            errorMsg = t.message ?: "计算文件哈希失败"
        }
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        shape = RoundedCornerShape(24.dp),
        title = {
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text("校验文件哈希")
                Text(
                    text = fileName,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                when {
                    errorMsg != null -> {
                        Surface(
                            color = MaterialTheme.colorScheme.errorContainer,
                            contentColor = MaterialTheme.colorScheme.onErrorContainer,
                            shape = RoundedCornerShape(12.dp),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(
                                modifier = Modifier.padding(12.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Text(errorMsg.orEmpty(), style = MaterialTheme.typography.bodyMedium)
                                TextButton(onClick = { retryTick++ }) { Text("重新计算") }
                            }
                        }
                    }
                    hashes == null -> {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                            modifier = Modifier.padding(vertical = 8.dp),
                        ) {
                            YunGetLoading(modifier = Modifier.size(24.dp))
                            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Text("正在计算 MD5 / SHA-1 / SHA-256…", style = MaterialTheme.typography.bodyMedium)
                                if (bytesRead > 0L) {
                                    Text(
                                        text = "已读取 ${formatDownloadSize(bytesRead)}",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                        }
                    }
                    else -> {
                        val result = hashes!!
                        HashValueRow("MD5", result.md5, context)
                        HashValueRow("SHA-1", result.sha1, context)
                        HashValueRow("SHA-256", result.sha256, context)

                        OutlinedTextField(
                            value = expectedHash,
                            onValueChange = { expectedHash = it },
                            modifier = Modifier.fillMaxWidth(),
                            label = { Text("期望哈希（MD5 / SHA-1 / SHA-256）") },
                            placeholder = { Text("粘贴官方提供的校验值") },
                            singleLine = true,
                            shape = RoundedCornerShape(14.dp),
                            trailingIcon = {
                                Row {
                                    if (expectedHash.isNotEmpty()) {
                                        IconButton(onClick = { expectedHash = "" }) {
                                            Icon(Icons.Filled.Close, contentDescription = "清空")
                                        }
                                    } else {
                                        IconButton(onClick = {
                                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                                            val clip = cm?.primaryClip?.getItemAt(0)?.text?.toString().orEmpty()
                                            if (clip.isNotBlank()) expectedHash = clip.trim()
                                        }) {
                                            Icon(Icons.Outlined.ContentPaste, contentDescription = "粘贴")
                                        }
                                    }
                                }
                            },
                        )

                        if (expectedHash.isNotBlank()) {
                            val matchedAlgo = result.matchedAlgorithm(expectedHash)
                            val matched = matchedAlgo != null
                            Surface(
                                color = if (matched) {
                                    MaterialTheme.colorScheme.primaryContainer
                                } else {
                                    MaterialTheme.colorScheme.errorContainer
                                },
                                contentColor = if (matched) {
                                    MaterialTheme.colorScheme.onPrimaryContainer
                                } else {
                                    MaterialTheme.colorScheme.onErrorContainer
                                },
                                shape = RoundedCornerShape(12.dp),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Icon(
                                        imageVector = if (matched) Icons.Outlined.CheckCircle else Icons.Outlined.ErrorOutline,
                                        contentDescription = null,
                                        modifier = Modifier.size(18.dp),
                                    )
                                    Text(
                                        text = if (matched) "✓ 校验一致（$matchedAlgo）" else "✗ 哈希不匹配",
                                        style = MaterialTheme.typography.bodyMedium,
                                        fontWeight = FontWeight.Medium,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            val result = hashes
            if (result != null) {
                TextButton(
                    onClick = {
                        val allText = buildString {
                            append("文件名：").append(fileName).append('\n')
                            append("MD5：").append(result.md5).append('\n')
                            append("SHA-1：").append(result.sha1).append('\n')
                            append("SHA-256：").append(result.sha256)
                        }
                        copyHashToClipboard(context, "file_hashes", allText, "三项哈希已复制")
                    },
                ) {
                    Icon(Icons.Outlined.ContentCopy, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("一键复制")
                }
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("关闭") }
        },
    )
}

@Composable
private fun HashValueRow(label: String, value: String, context: Context) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(label, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            IconButton(
                onClick = { copyHashToClipboard(context, label, value, "$label 已复制") },
                modifier = Modifier.size(28.dp),
            ) {
                Icon(Icons.Outlined.ContentCopy, contentDescription = "复制 $label", modifier = Modifier.size(16.dp))
            }
        }
        SelectionContainer {
            Text(
                text = value,
                style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
            )
        }
    }
}

private fun copyHashToClipboard(context: Context, label: String, text: String, toast: String) {
    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return
    runCatching {
        cm.setPrimaryClip(ClipData.newPlainText(label, text))
    }.onSuccess {
        SnackbarController.show(toast)
    }
}

@Composable
private fun DownloadDetailField(label: String, value: String, isError: Boolean = false) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(label, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        SelectionContainer {
            Text(
                value, style = MaterialTheme.typography.bodyMedium,
                color = if (isError) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface,
            )
        }
    }
}

@Composable
private fun DownloadDetailStatus(status: Int, text: String) {
    val colors = MaterialTheme.colorScheme
    val container by animateColorAsState(
        targetValue = when (status) {
            DownloadTaskEntity.STATUS_DOWNLOADING -> colors.primaryContainer
            DownloadTaskEntity.STATUS_FAILED -> colors.errorContainer
            DownloadTaskEntity.STATUS_COMPLETED -> colors.tertiaryContainer
            else -> colors.surfaceContainerHigh
        },
        animationSpec = effectsDefault(),
        label = "downloadDetailStatusContainer",
    )
    val foreground by animateColorAsState(
        targetValue = when (status) {
            DownloadTaskEntity.STATUS_DOWNLOADING -> colors.onPrimaryContainer
            DownloadTaskEntity.STATUS_FAILED -> colors.onErrorContainer
            DownloadTaskEntity.STATUS_COMPLETED -> colors.onTertiaryContainer
            else -> colors.onSurfaceVariant
        },
        animationSpec = effectsFast(),
        label = "downloadDetailStatusForeground",
    )
    Surface(color = container, contentColor = foreground, shape = RoundedCornerShape(6.dp)) {
        AnimatedContent(
            targetState = text,
            transitionSpec = {
                (fadeIn(effectsDefault()) + scaleIn(spatialFast(), initialScale = 0.94f))
                    .togetherWith(fadeOut(effectsFast()))
                    .using(SizeTransform { _, _ -> spatialDefault() })
            },
            label = "downloadDetailStatus",
        ) { displayedText ->
            Text(
                text = displayedText,
                style = MaterialTheme.typography.labelMedium,
                modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
            )
        }
    }
}

@Composable
private fun DownloadDiagnosticsRows(
    id: Long,
    stats: StateFlow<Map<Long, DownloadStats>>,
    terminal: DownloadDiagnostics?,
) {
    val diagnosticsFlow = remember(stats, id) {
        stats.map { it[id]?.diagnostics }.distinctUntilChanged()
    }
    val diagnostics by diagnosticsFlow.collectAsState(initial = stats.value[id]?.diagnostics)
    val current = diagnostics ?: terminal ?: return
    if (current.httpProtocolDescription.isNotEmpty()) {
        DownloadDetailField("实际 HTTP 协议", current.httpProtocolDescription)
    }
    current.lastHttpStatus?.let { DownloadDetailField("最近 HTTP 响应", it.toString()) }
    current.rangeRequests?.let { DownloadDetailField("累计请求", it.toString()) }
    current.peakRequests?.let { DownloadDetailField("峰值并发请求", it.toString()) }
    current.activeConnections?.takeIf { current.liveNetworkActive == true }?.let {
        DownloadDetailField("当前网络连接", it.toString())
    }
    current.tailHandoffs?.let { DownloadDetailField("尾段接管次数", it.toString()) }
    DownloadDetailField("开始接收", formatDiagnosticsDuration(current.firstByteMillis))
    DownloadDetailField("传输用时", formatDiagnosticsDuration(current.transferMillis))
}

private fun formatDiagnosticsDuration(millis: Long?): String {
    if (millis == null) return "--"
    val safeMillis = millis.coerceAtLeast(0L)
    if (safeMillis < 1_000L) return "$safeMillis ms"
    val seconds = String.format(Locale.ROOT, "%.1f", safeMillis / 1_000.0).removeSuffix(".0")
    return "$seconds 秒"
}

/** 曲线仅在详情打开时订阅和创建，不在长列表中常驻图表。 */
@Composable
private fun DownloadSpeedHistory(id: Long, speedSeries: StateFlow<Map<Long, List<Long>>>) {
    val seriesFlow = remember(speedSeries, id) { speedSeries.map { it[id].orEmpty() }.distinctUntilChanged() }
    val samples by seriesFlow.collectAsState(initial = speedSeries.value[id].orEmpty())
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text("最近一分钟速度", style = MaterialTheme.typography.labelLarge)
        if (samples.size >= 2) SpeedChart(samples = samples, modifier = Modifier.fillMaxWidth())
        else Text(
            "下载开始后会显示速度曲线",
            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun DeleteTaskDialogHost(
    id: Long,
    tasks: StateFlow<List<DownloadTaskEntity>>,
    onDismiss: () -> Unit,
    onConfirm: (Boolean) -> Unit,
) {
    val taskFlow = remember(tasks, id) { tasks.map { it.firstOrNull { task -> task.id == id } }.distinctUntilChanged() }
    val task by taskFlow.collectAsState(initial = tasks.value.firstOrNull { it.id == id })
    val current = task
    if (current == null) {
        LaunchedEffect(id) { onDismiss() }
        return
    }
    DeleteConfirmDialog(current, onDismiss, onConfirm)
}

@Composable
private fun DeleteAllConfirmDialog(
    taskCount: Int,
    hasCompletedFile: Boolean,
    onDismiss: () -> Unit,
    onConfirm: (Boolean) -> Unit,
) {
    var deleteLocal by rememberSaveable { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = onDismiss,
        shape = RoundedCornerShape(24.dp),
        title = { Text("删除全部 $taskCount 项任务？") },
        text = {
            Column(
                modifier = Modifier.verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text("这会删除「下载」和「已完成」中的全部任务记录，并清除未完成任务的临时文件。记录无法恢复。")
                if (hasCompletedFile) {
                    DeleteLocalFileOption(deleteLocal) { deleteLocal = it }
                    Text(
                        "勾选后会同时删除已保存的文件或整个文件夹，无法恢复。",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(deleteLocal && hasCompletedFile) },
                modifier = Modifier.heightIn(min = 48.dp),
                shape = RoundedCornerShape(16.dp),
                colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
            ) { Text("全部删除") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, modifier = Modifier.heightIn(min = 48.dp)) { Text("取消") }
        },
    )
}

@Composable
private fun DeleteLocalFileOption(checked: Boolean, onCheckedChange: (Boolean) -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)
            .toggleable(value = checked, role = Role.Checkbox, onValueChange = onCheckedChange),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Checkbox(checked = checked, onCheckedChange = null)
        Text("同时删除本地文件或文件夹", style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
    }
}

/** 截图演示数据只存在于此入口；无数据库、ViewModel、网络请求或下载启动。 */
@Composable
internal fun DownloadPreviewContent() {
    val demoTasks = remember {
        listOf(
            DownloadTaskEntity(
                id = 1, url = "https://example.com/film.mp4", fileName = "山野之间 · 旅行影像.mp4",
                totalSize = 1_610_612_736, downloadedSize = 612_032_840,
                status = DownloadTaskEntity.STATUS_DOWNLOADING, createTime = 0,
            ),
            DownloadTaskEntity(
                id = 2, url = "https://example.com/archive.zip", fileName = "设计资料与项目归档.zip",
                totalSize = 268_435_456, downloadedSize = 134_217_728,
                status = DownloadTaskEntity.STATUS_PAUSED, createTime = 0,
            ),
            DownloadTaskEntity(
                id = 3, url = "https://example.com/completed.mp4", fileName = "周末骑行记录.mp4",
                totalSize = 104_857_600, downloadedSize = 104_857_600,
                status = DownloadTaskEntity.STATUS_COMPLETED, savePath = "/preview/Download/周末骑行记录.mp4",
                avgSpeed = 8_388_608, createTime = 0,
            ),
        )
    }
    val tasks = remember { MutableStateFlow(demoTasks) }
    val stats = remember {
        MutableStateFlow(mapOf(1L to DownloadStats(speed = 12_582_912, remainMillis = 79_000, chunkCount = 8, connectionLimit = 16)))
    }
    DownloadPageContent(
        listItems = demoTasks.map { it.toDownloadListItem() }, tasks = tasks, stats = stats,
        onAdd = {}, onPause = {}, onResume = {}, onOpen = {}, onInstall = {},
        onDetails = {}, onRemove = {}, onPauseAll = {}, onResumeAll = {}, onDeleteAll = {},
    )
}

/** Completed-only preview verifies open, preview, details and remove actions remain reachable. */
@Composable
internal fun DownloadCompletedPreviewContent() {
    val completed = remember {
        listOf(
            DownloadTaskEntity(
                id = 11,
                url = "https://example.com/ride.mp4",
                fileName = "周末骑行记录.mp4",
                totalSize = 104_857_600,
                downloadedSize = 104_857_600,
                status = DownloadTaskEntity.STATUS_COMPLETED,
                savePath = "/preview/Download/周末骑行记录.mp4",
                avgSpeed = 8_388_608,
                createTime = 0,
            ),
            DownloadTaskEntity(
                id = 12,
                url = "https://example.com/app.apk",
                fileName = "示例应用.apk",
                totalSize = 28_311_552,
                downloadedSize = 28_311_552,
                status = DownloadTaskEntity.STATUS_COMPLETED,
                savePath = "/preview/Download/示例应用.apk",
                avgSpeed = 5_242_880,
                createTime = 0,
            ),
        )
    }
    val tasks = remember { MutableStateFlow(completed) }
    val stats = remember { MutableStateFlow(emptyMap<Long, DownloadStats>()) }
    DownloadPageContent(
        listItems = completed.map { it.toDownloadListItem() },
        tasks = tasks,
        stats = stats,
        onAdd = {}, onPause = {}, onResume = {}, onOpen = {}, onInstall = {},
        onDetails = {}, onRemove = {}, onPauseAll = {}, onResumeAll = {},
        onDeleteAll = {}, initialCompletedTab = true,
    )
}

@Composable
private fun DeleteConfirmDialog(
    task: DownloadTaskEntity,
    onDismiss: () -> Unit,
    onConfirm: (deleteLocal: Boolean) -> Unit
) {
    var deleteLocal by rememberSaveable(task.id) { mutableStateOf(false) }
    val hasLocalFile = task.status == DownloadTaskEntity.STATUS_COMPLETED && task.savePath.isNotBlank()

    AlertDialog(
        onDismissRequest = onDismiss,
        shape = RoundedCornerShape(24.dp),
        title = { Text("删除下载任务") },
        text = {
            Column(modifier = Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(
                    text = "确定删除「${task.fileName}」吗？",
                    style = MaterialTheme.typography.bodyMedium
                )
                if (hasLocalFile) {
                    DeleteLocalFileOption(deleteLocal) { deleteLocal = it }
                }
                Text(
                    text = if (hasLocalFile) {
                        "勾选后将一并删除已保存的本地文件或整个文件夹，且不可恢复。"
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
                onClick = { onConfirm(deleteLocal && hasLocalFile) },
                modifier = Modifier.heightIn(min = 48.dp),
                shape = RoundedCornerShape(16.dp),
                colors = ButtonDefaults.buttonColors(
                    containerColor = MaterialTheme.colorScheme.error
                )
            ) { Text("删除") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, modifier = Modifier.heightIn(min = 48.dp)) { Text("取消") }
        }
    )
}

/**
 * 将已保存的文件路径解析为可安全外部打开的 URI：
 * 对 APK 与 `content://com.android.externalstorage.documents/...` 优先映射到真实文件并经 FileProvider 暴露，
 * 若受分区存储限制不可直读则缓存至 `cacheDir/apk_open`（最多保留 3 份），避开部分定制系统（如 OriginOS 6）
 * 将 SAF URI 强制复制进系统安装器缓存并吞掉第三方安装器转发的行为。
 */
internal fun resolveOpenableFileUri(
    context: android.content.Context,
    savePath: String,
    fileName: String,
    preferFileProviderForApk: Boolean = true,
): Uri {
    val isApk = fileName.endsWith(".apk", ignoreCase = true)
    if (!savePath.startsWith("content://", ignoreCase = true)) {
        val file = File(savePath)
        check(file.isFile) { "文件不存在或已被删除" }
        return FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
    }
    val savedUri = Uri.parse(savePath)
    // 先校验原 SAF URI 是否可读
    context.contentResolver.openAssetFileDescriptor(savedUri, "r")?.close()
        ?: throw java.io.FileNotFoundException()
    if (!isApk || !preferFileProviderForApk) {
        return savedUri
    }
    // 尝试将 primary: 外部存储文档 URI 解析为真实 File -> FileProvider
    val docId = runCatching {
        if (android.provider.DocumentsContract.isDocumentUri(context, savedUri)) {
            android.provider.DocumentsContract.getDocumentId(savedUri)
        } else {
            ""
        }
    }.getOrDefault("")
    if (docId.startsWith("primary:") && savedUri.authority == "com.android.externalstorage.documents") {
        val relPath = docId.removePrefix("primary:").trimStart('/')
        if (relPath.isNotEmpty() && !relPath.contains("..")) {
            val realFile = File(Environment.getExternalStorageDirectory(), relPath)
            if (realFile.isFile && realFile.canRead()) {
                return FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", realFile)
            }
        }
    }
    // 兜底：复制一份至应用内部缓存 apk_open/，再经 FileProvider 暴露，彻底避免 SAF originUriForContent 劫持
    val cacheDir = File(context.cacheDir, "apk_open").apply { mkdirs() }
    val safeName = fileName.replace(Regex("""[\\/:*?"<>|]"""), "_").take(96).ifBlank { "package.apk" }
    val targetFile = File(cacheDir, if (safeName.endsWith(".apk", ignoreCase = true)) safeName else "$safeName.apk")
    val expectedSize = runCatching {
        context.contentResolver.openAssetFileDescriptor(savedUri, "r")?.use { it.length } ?: -1L
    }.getOrDefault(-1L)
    if (!targetFile.isFile || (expectedSize > 0L && targetFile.length() != expectedSize)) {
        val tmp = File(cacheDir, targetFile.name + ".tmp")
        context.contentResolver.openInputStream(savedUri)?.use { input ->
            tmp.outputStream().use { output -> input.copyTo(output, bufferSize = 64 * 1024) }
        } ?: throw java.io.FileNotFoundException()
        if (targetFile.exists()) targetFile.delete()
        if (!tmp.renameTo(targetFile)) {
            tmp.copyTo(targetFile, overwrite = true)
            tmp.delete()
        }
        // 最多保留 3 份最近缓存的 APK
        runCatching {
            val cached = cacheDir.listFiles { f -> f.isFile && f.name.endsWith(".apk", ignoreCase = true) }
                ?.sortedByDescending { it.lastModified() }
                .orEmpty()
            cached.drop(3).forEach { it.delete() }
        }
    }
    return FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", targetFile)
}

internal fun shareSavedFile(
    context: android.content.Context,
    savePath: String,
    fileName: String,
) {
    if (savePath.isBlank()) {
        SnackbarController.show("文件不存在或已被删除")
        return
    }
    runCatching {
        val uri = resolveOpenableFileUri(context, savePath, fileName, preferFileProviderForApk = true)
        val inferredMime = com.yunget.app.data.download.DownloadSaver.mimeOf(fileName)
        val effectiveMime = if (inferredMime != "application/octet-stream") inferredMime else "*/*"
        val shareIntent = Intent(Intent.ACTION_SEND).apply {
            type = effectiveMime
            putExtra(Intent.EXTRA_STREAM, uri)
            clipData = ClipData.newRawUri(fileName, uri)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        context.startActivity(Intent.createChooser(shareIntent, "分享 / 选择安装器"))
    }.onFailure {
        SnackbarController.show("文件不存在或无法分享")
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
            resolveOpenableFileUri(context, savePath, fileName, preferFileProviderForApk = true)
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
        openUriWithExternalApp(context, uri, effectiveMime, fileName)
    }.onFailure {
        SnackbarController.show("文件不存在或无法打开")
    }
}

internal fun openUriWithExternalApp(
    context: android.content.Context,
    uri: Uri,
    primaryMime: String,
    fileName: String,
) {
    val mimeCandidates = buildList {
        if (primaryMime.isNotBlank()) add(primaryMime)
        val prefix = primaryMime.substringBefore('/', "")
        if (prefix in setOf("video", "audio", "image", "text")) add("$prefix/*")
        add("*/*")
    }.distinct()
    val pm = context.packageManager
    val chosenMime = mimeCandidates.firstOrNull { candidate ->
        val probe = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, candidate)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        pm.queryIntentActivities(probe, 0).isNotEmpty()
    } ?: mimeCandidates.first()
    val intent = Intent(Intent.ACTION_VIEW).apply {
        setDataAndType(uri, chosenMime)
        clipData = ClipData.newRawUri(fileName, uri)
        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
    }
    context.startActivity(Intent.createChooser(intent, "选择打开方式"))
}

private fun openDownloadFolder(context: android.content.Context) {
    val candidates = listOf(
        Intent(android.app.DownloadManager.ACTION_VIEW_DOWNLOADS),
        Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(
                Uri.parse("content://com.android.externalstorage.documents/document/primary%3ADownload"),
                "vnd.android.document/directory",
            )
        },
        Intent(Intent.ACTION_GET_CONTENT).apply {
            type = "*/*"
            addCategory(Intent.CATEGORY_OPENABLE)
        },
    )
    for (intent in candidates) {
        val opened = runCatching {
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            context.startActivity(intent)
        }.isSuccess
        if (opened) return
    }
    SnackbarController.show("未能找到可用的系统文件管理器，请手动查看 Download 目录")
}

/** 安装 APK：检查「安装未知来源应用」权限（Android 8+），若带 expectedSha256 则先校验完整性再调起系统安装器 */
internal fun installApk(
    context: android.content.Context,
    scope: kotlinx.coroutines.CoroutineScope,
    savePath: String,
    fileName: String,
    expectedSha256: String? = null,
) {
    if (savePath.isBlank()) {
        SnackbarController.show("文件不存在")
        return
    }
    // Android 8+：需先授予「安装未知来源应用」
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
        !context.packageManager.canRequestPackageInstalls()
    ) {
        SnackbarController.show("请先允许安装未知来源应用")
        val intent = Intent(
            Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
            Uri.parse("package:${context.packageName}")
        )
        runCatching { context.startActivity(intent) }.onFailure {
            SnackbarController.show("无法打开设置")
        }
        return
    }
    val launchInstaller: () -> Unit = {
        runCatching {
            val uri = resolveOpenableFileUri(context, savePath, fileName, preferFileProviderForApk = true)
            val intent = Intent(Intent.ACTION_VIEW).apply {
                setDataAndType(uri, "application/vnd.android.package-archive")
                clipData = ClipData.newRawUri(fileName, uri)
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
            context.startActivity(Intent.createChooser(intent, "安装应用"))
        }.onFailure {
            SnackbarController.show("无法打开安装器")
        }
    }
    if (expectedSha256.isNullOrBlank()) {
        launchInstaller()
        return
    }
    scope.launch {
        val matched = UpdateChecker.verifyFileSha256(context, savePath, expectedSha256)
        if (!matched) {
            SnackbarController.show("安装包 SHA-256 校验失败，文件可能已损坏，已阻止安装")
            return@launch
        }
        launchInstaller()
    }
}

@Composable
private fun AddDownloadDialog(
    onDismiss: () -> Unit,
    onConfirmBatch: (List<Pair<String, String>>) -> Unit
) {
    var url by rememberSaveable { mutableStateOf("") }
    var name by rememberSaveable { mutableStateOf("") }
    val parsedLines = remember(url) {
        url.lineSequence()
            .map { it.trim() }
            .filter { it.isNotEmpty() }
            .distinct()
            .toList()
    }
    val isBatch = parsedLines.size > 1

    fun deriveName(link: String): String =
        if (com.yunget.app.data.download.MagnetLink.isMagnet(link)) {
            com.yunget.app.data.download.MagnetLink.displayName(link)
        } else {
            link.substringBefore('?').substringAfterLast('/').ifBlank { "download.bin" }.take(80)
        }

    AlertDialog(
        onDismissRequest = onDismiss,
        shape = RoundedCornerShape(24.dp),
        title = { Text(if (isBatch) "批量添加下载任务" else "添加下载任务") },
        text = {
            Column(modifier = Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(16.dp)) {
                val freeBytes = remember {
                    runCatching { Environment.getExternalStorageDirectory().usableSpace }.getOrDefault(0L)
                }
                Text(
                    text = if (isBatch) {
                        "已识别 ${parsedLines.size} 条链接，将自动推断文件名并批量入队。当前存储可用空间：${formatDownloadSize(freeBytes)}"
                    } else {
                        "保存到设置的下载目录（默认 ${Environment.DIRECTORY_DOWNLOADS}），当前存储可用空间：${formatDownloadSize(freeBytes)}。支持换行粘贴多条链接批量下载。"
                    },
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                OutlinedTextField(
                    value = url,
                    onValueChange = {
                        url = it
                        val lines = it.lineSequence().map { l -> l.trim() }.filter { l -> l.isNotEmpty() }.toList()
                        if (lines.size == 1 && name.isBlank()) {
                            name = deriveName(lines.first())
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                    label = { Text("文件、直播或磁力链接（可多行）") },
                    shape = RoundedCornerShape(16.dp),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                    minLines = 1,
                    maxLines = 4
                )
                if (!isBatch) {
                    OutlinedTextField(
                        value = name,
                        onValueChange = { name = it },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("保存文件名") },
                        shape = RoundedCornerShape(16.dp),
                        singleLine = true
                    )
                }
            }
        },
        confirmButton = {
            Button(
                onClick = {
                    val entries = if (isBatch) {
                        parsedLines.map { it to deriveName(it) }
                    } else {
                        val single = parsedLines.first()
                        listOf(single to name.trim().ifBlank { deriveName(single) })
                    }
                    onConfirmBatch(entries)
                },
                enabled = parsedLines.isNotEmpty() && (
                    isBatch || name.isNotBlank() || com.yunget.app.data.download.MagnetLink.isMagnet(parsedLines.first())
                    ),
                modifier = Modifier.heightIn(min = 48.dp),
                shape = RoundedCornerShape(16.dp)
            ) { Text(if (isBatch) "批量下载 (${parsedLines.size})" else "开始下载") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, modifier = Modifier.heightIn(min = 48.dp)) { Text("取消") }
        }
    )
}
