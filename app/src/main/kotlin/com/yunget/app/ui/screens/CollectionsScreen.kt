package com.yunget.app.ui.screens

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Environment
import android.text.format.Formatter
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Checklist
import androidx.compose.material.icons.outlined.ChevronRight
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.FolderOpen
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.outlined.Layers
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material.icons.outlined.Memory
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Restore
import androidx.compose.material.icons.outlined.School
import androidx.compose.material.icons.outlined.UploadFile
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.yunget.app.data.collection.CollectionEngine
import com.yunget.app.data.collection.CollectionRepository
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.theme.LocalUiMetrics
import com.yunget.app.ui.tour.TourController
import com.yunget.app.ui.tour.tourAnchor
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.util.UUID

/**
 * 云取清单页面（3.0 M5）：模板创建、导入导出、检查并补齐、整理预览与撤销、定期追更。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CollectionsScreen(
    onBack: () -> Unit,
    onEnqueueUrls: (List<Pair<String, String>>) -> Unit = {},
    tourController: TourController? = null,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val ui = LocalUiMetrics.current
    val repo = remember(context) { CollectionRepository(context) }

    var collections by remember { mutableStateOf(repo.list()) }
    var selectedId by remember { mutableStateOf<String?>(null) }
    var showCreateDialog by remember { mutableStateOf(false) }
    var showAddItemDialog by remember { mutableStateOf(false) }
    var showOrganizeDialog by remember { mutableStateOf(false) }
    var showDeleteConfirm by remember { mutableStateOf(false) }
    var checkingPlan by remember { mutableStateOf(false) }
    var activePlan by remember { mutableStateOf<Pair<CollectionEngine.Collection, CollectionEngine.CheckAndCompletePlan>?>(null) }

    val selected = selectedId?.let { id -> collections.firstOrNull { it.id == id } }

    fun reload() {
        collections = repo.list()
    }

    fun runCheckAndComplete(target: CollectionEngine.Collection) {
        if (checkingPlan) return
        scope.launch {
            checkingPlan = true
            try {
                val plan = withContext(Dispatchers.IO) {
                    val dirs = buildAuthorizedDirs(context, target.targetDir)
                    val index = CollectionEngine.buildLocalIndex(dirs)
                    CollectionEngine.planCheckAndComplete(target, index, upstream = null)
                }
                repo.upsert(plan.reconciledCollection)
                reload()
                activePlan = plan.reconciledCollection to plan
            } catch (t: Throwable) {
                SnackbarController.show("检查失败：${t.message ?: t::class.simpleName}")
            } finally {
                checkingPlan = false
            }
        }
    }

    val importLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument()
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            val text = withContext(Dispatchers.IO) {
                runCatching {
                    context.contentResolver.openInputStream(uri)?.bufferedReader(Charsets.UTF_8)?.use { it.readText() }
                }.getOrNull()
            }
            if (text.isNullOrBlank()) {
                SnackbarController.show("读取清单文件失败")
                return@launch
            }
            val result = withContext(Dispatchers.IO) { repo.importManifestJson(text) }
            result.onSuccess { (merged, added) ->
                reload()
                selectedId = merged.id
                SnackbarController.show("已导入「${merged.name}」，新增 $added 项")
            }.onFailure { e ->
                SnackbarController.show("导入失败：${e.message ?: "格式不正确"}")
            }
        }
    }

    BackHandler(enabled = selected != null) {
        selectedId = null
    }

    Scaffold(
        modifier = modifier.fillMaxSize(),
        topBar = {
            TopAppBar(
                title = {
                    Text(
                        text = selected?.name ?: "云取清单",
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                },
                navigationIcon = {
                    IconButton(onClick = {
                        if (selected != null) selectedId = null else onBack()
                    }) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    if (selected == null) {
                        TextButton(
                            onClick = {
                                runCatching {
                                    importLauncher.launch(arrayOf("application/json", "text/plain", "*/*"))
                                }.onFailure {
                                    SnackbarController.show("无法打开文件选择器")
                                }
                            },
                        ) {
                            Icon(Icons.Outlined.UploadFile, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("导入清单")
                        }
                        IconButton(onClick = { showCreateDialog = true }) {
                            Icon(Icons.Outlined.Add, contentDescription = "新建清单")
                        }
                    } else {
                        IconButton(onClick = {
                            val json = repo.exportManifestJson(selected, stripSensitive = true)
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                            cm.setPrimaryClip(ClipData.newPlainText("yunget-collection", json))
                            SnackbarController.show("已复制脱敏清单 JSON")
                        }) {
                            Icon(Icons.Outlined.ContentCopy, contentDescription = "导出清单")
                        }
                        IconButton(onClick = { showDeleteConfirm = true }) {
                            Icon(Icons.Outlined.Delete, contentDescription = "删除清单")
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
            if (selected == null) {
                if (collections.isEmpty()) {
                    CollectionsEmptyState(
                        onCreate = { showCreateDialog = true },
                        onImport = {
                            runCatching {
                                importLauncher.launch(arrayOf("application/json", "text/plain", "*/*"))
                            }.onFailure {
                                SnackbarController.show("无法打开文件选择器")
                            }
                        },
                        tourController = tourController,
                    )
                } else {
                    LazyColumn(
                        modifier = Modifier
                            .widthIn(max = 720.dp)
                            .fillMaxSize(),
                        contentPadding = PaddingValues(ui.space(14.dp)),
                        verticalArrangement = Arrangement.spacedBy(ui.space(10.dp)),
                    ) {
                        itemsIndexed(collections, key = { _, c -> c.id }) { index, col ->
                            CollectionSummaryCard(
                                collection = col,
                                checking = checkingPlan,
                                checkButtonModifier = if (index == 0) {
                                    Modifier.tourAnchor(tourController, "collection_check_btn")
                                } else {
                                    Modifier
                                },
                                onOpen = { selectedId = col.id },
                                onCheck = { runCheckAndComplete(col) },
                            )
                        }
                    }
                }
            } else {
                val undoJournal = remember(selected.id, collections) { repo.getUndoJournal(selected.id) }
                CollectionDetailContent(
                    collection = selected,
                    checking = checkingPlan,
                    hasUndoJournal = undoJournal != null,
                    tourController = tourController,
                    onCheckAndComplete = { runCheckAndComplete(selected) },
                    onOpenOrganize = { showOrganizeDialog = true },
                    onAddItem = { showAddItemDialog = true },
                    onUpdateWatchPolicy = { nextPolicy ->
                        val updated = selected.copy(watchPolicy = nextPolicy)
                        repo.upsert(updated)
                        reload()
                    },
                    onRemoveItem = { itemId ->
                        val updated = selected.copy(items = selected.items.filterNot { it.id == itemId })
                        repo.upsert(updated)
                        reload()
                    },
                    onUndoLastOrganize = {
                        val journal = repo.getUndoJournal(selected.id)
                        if (journal == null) {
                            SnackbarController.show("暂无可撤销的整理记录")
                        } else {
                            scope.launch {
                                val ok = withContext(Dispatchers.IO) { CollectionEngine.undoOrganize(journal) }
                                if (ok) {
                                    repo.clearUndoJournal(selected.id)
                                    val restoredMap = journal.completed.associate { it.itemId to it.from.absolutePath }
                                    val restoredItems = selected.items.map { item ->
                                        val prevPath = restoredMap[item.id]
                                        if (prevPath != null) item.copy(localPath = prevPath) else item
                                    }
                                    repo.upsert(selected.copy(items = restoredItems))
                                    reload()
                                    SnackbarController.show("已撤销上次整理")
                                } else {
                                    SnackbarController.show("部分文件无法恢复原路径，请检查目录权限")
                                }
                            }
                        }
                    },
                    onExportManifest = {
                        val json = repo.exportManifestJson(selected, stripSensitive = true)
                        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                        cm.setPrimaryClip(ClipData.newPlainText("yunget-collection", json))
                        SnackbarController.show("已导出脱敏清单到剪贴板")
                    },
                )
            }
        }
    }

    if (showCreateDialog) {
        CreateCollectionTemplateDialog(
            defaultTargetDir = defaultDownloadsDirPath(),
            onDismiss = { showCreateDialog = false },
            onCreate = { template, name, targetDir ->
                val created = repo.createFromTemplate(template, name, targetDir)
                reload()
                selectedId = created.id
                showCreateDialog = false
                SnackbarController.show("已创建清单「${created.name}」")
            },
        )
    }

    if (showAddItemDialog && selected != null) {
        AddCollectionItemDialog(
            onDismiss = { showAddItemDialog = false },
            onAdd = { url, fileName ->
                val safeName = fileName.trim().ifBlank {
                    url.substringAfterLast('/').substringBefore('?').ifBlank { "file" }
                }
                val item = CollectionEngine.CollectionItem(
                    id = "item-${UUID.randomUUID().toString().take(8)}",
                    sourceUrl = url.trim(),
                    fileName = safeName,
                    localState = CollectionEngine.ItemLocalState.MISSING,
                )
                repo.upsert(selected.copy(items = selected.items + item))
                reload()
                showAddItemDialog = false
                SnackbarController.show("已添加到「${selected.name}」")
            },
        )
    }

    activePlan?.let { (col, plan) ->
        CheckAndCompletePreviewDialog(
            collectionName = col.name,
            plan = plan,
            onDismiss = { activePlan = null },
            onEnqueueMissing = {
                val pairs = plan.toDownload
                    .filter { it.sourceUrl.isNotBlank() }
                    .map { it.sourceUrl to it.fileName }
                activePlan = null
                if (pairs.isEmpty()) {
                    SnackbarController.show("当前没有可补齐的下载链接")
                } else {
                    onEnqueueUrls(pairs)
                    SnackbarController.show("已加入 ${pairs.size} 个补齐任务")
                }
            },
        )
    }

    if (showOrganizeDialog && selected != null) {
        OrganizePreviewDialog(
            collection = selected,
            hasUndoJournal = repo.getUndoJournal(selected.id) != null,
            onDismiss = { showOrganizeDialog = false },
            onExecute = { rule, preview ->
                scope.launch {
                    val result = withContext(Dispatchers.IO) {
                        CollectionEngine.executeOrganize(preview)
                    }
                    result.onSuccess { journal ->
                        repo.saveUndoJournal(selected.id, journal)
                        val movedMap = journal.completed.associate { it.itemId to it.to.absolutePath }
                        val updatedItems = selected.items.map { item ->
                            val newPath = movedMap[item.id]
                            if (newPath != null) {
                                item.copy(localPath = newPath, localState = CollectionEngine.ItemLocalState.SAVED)
                            } else {
                                item
                            }
                        }
                        repo.upsert(selected.copy(organizeRule = rule, items = updatedItems))
                        reload()
                        showOrganizeDialog = false
                        SnackbarController.show("已整理 ${journal.completed.size} 个文件")
                    }.onFailure { e ->
                        SnackbarController.show(e.message ?: "整理失败")
                    }
                }
            },
            onUndo = {
                val journal = repo.getUndoJournal(selected.id) ?: return@OrganizePreviewDialog
                scope.launch {
                    val ok = withContext(Dispatchers.IO) { CollectionEngine.undoOrganize(journal) }
                    if (ok) {
                        repo.clearUndoJournal(selected.id)
                        val restoredMap = journal.completed.associate { it.itemId to it.from.absolutePath }
                        val updatedItems = selected.items.map { item ->
                            val prevPath = restoredMap[item.id]
                            if (prevPath != null) item.copy(localPath = prevPath) else item
                        }
                        repo.upsert(selected.copy(items = updatedItems))
                        reload()
                        showOrganizeDialog = false
                        SnackbarController.show("已撤销上次整理")
                    } else {
                        SnackbarController.show("撤销时部分文件未能移回原位置")
                    }
                }
            },
        )
    }

    if (showDeleteConfirm && selected != null) {
        AlertDialog(
            onDismissRequest = { showDeleteConfirm = false },
            title = { Text("删除清单") },
            text = { Text("确认删除「${selected.name}」？本地已下载的文件不会被删除。") },
            confirmButton = {
                TextButton(onClick = {
                    repo.delete(selected.id)
                    showDeleteConfirm = false
                    selectedId = null
                    reload()
                    SnackbarController.show("已删除清单")
                }) {
                    Text("删除", color = MaterialTheme.colorScheme.error)
                }
            },
            dismissButton = {
                TextButton(onClick = { showDeleteConfirm = false }) { Text("取消") }
            },
        )
    }
}

@Composable
private fun CollectionsEmptyState(
    onCreate: () -> Unit,
    onImport: () -> Unit,
    tourController: TourController?,
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 28.dp, vertical = 48.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(
            imageVector = Icons.Outlined.Checklist,
            contentDescription = null,
            modifier = Modifier.size(48.dp),
            tint = MaterialTheme.colorScheme.primary,
        )
        Text(
            text = "还没有云取清单",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
        )
        Row(
            horizontalArrangement = Arrangement.spacedBy(10.dp),
            modifier = Modifier.tourAnchor(tourController, "collection_check_btn"),
        ) {
            Button(onClick = onCreate) {
                Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(6.dp))
                Text("从模板创建")
            }
            OutlinedButton(onClick = onImport) {
                Icon(Icons.Outlined.UploadFile, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(6.dp))
                Text("导入清单")
            }
        }
    }
}

@Composable
private fun CollectionSummaryCard(
    collection: CollectionEngine.Collection,
    checking: Boolean,
    checkButtonModifier: Modifier = Modifier,
    onOpen: () -> Unit,
    onCheck: () -> Unit,
) {
    val total = collection.items.size
    val saved = collection.items.count {
        it.localState == CollectionEngine.ItemLocalState.SAVED ||
            it.localState == CollectionEngine.ItemLocalState.MOVED
    }
    val moved = collection.items.count { it.localState == CollectionEngine.ItemLocalState.MOVED }
    val missing = collection.items.count { it.localState == CollectionEngine.ItemLocalState.MISSING }
    val ratio = if (total > 0) saved.toFloat() / total.toFloat() else 0f

    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onOpen),
        shape = RoundedCornerShape(16.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLow,
    ) {
        Column(
            modifier = Modifier.padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Icon(
                    imageVector = templateIcon(collection.template),
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.size(22.dp),
                )
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = collection.name,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = "已收齐 $saved/$total",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                if (collection.watchPolicy.enabled) {
                    StatusBadge(text = "追更中", color = MaterialTheme.colorScheme.primaryContainer, textColor = MaterialTheme.colorScheme.onPrimaryContainer)
                }
                Icon(Icons.Outlined.ChevronRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            LinearProgressIndicator(
                progress = { ratio },
                modifier = Modifier.fillMaxWidth(),
            )
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (moved > 0) {
                        StatusBadge(
                            text = "已移动 $moved",
                            color = MaterialTheme.colorScheme.secondaryContainer,
                            textColor = MaterialTheme.colorScheme.onSecondaryContainer,
                        )
                    }
                    if (missing > 0) {
                        StatusBadge(
                            text = "缺失 $missing",
                            color = MaterialTheme.colorScheme.errorContainer,
                            textColor = MaterialTheme.colorScheme.onErrorContainer,
                        )
                    }
                }
                FilledTonalButton(
                    onClick = onCheck,
                    enabled = !checking,
                    modifier = checkButtonModifier.heightIn(min = 36.dp),
                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp),
                ) {
                    Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("检查并补齐", style = MaterialTheme.typography.labelMedium)
                }
            }
        }
    }
}

@Composable
private fun CollectionDetailContent(
    collection: CollectionEngine.Collection,
    checking: Boolean,
    hasUndoJournal: Boolean,
    tourController: TourController?,
    onCheckAndComplete: () -> Unit,
    onOpenOrganize: () -> Unit,
    onAddItem: () -> Unit,
    onUpdateWatchPolicy: (CollectionEngine.WatchSchedulePolicy) -> Unit,
    onRemoveItem: (String) -> Unit,
    onUndoLastOrganize: () -> Unit,
    onExportManifest: () -> Unit,
) {
    val context = LocalContext.current
    val total = collection.items.size
    val saved = collection.items.count {
        it.localState == CollectionEngine.ItemLocalState.SAVED ||
            it.localState == CollectionEngine.ItemLocalState.MOVED
    }
    val ratio = if (total > 0) saved.toFloat() / total.toFloat() else 0f

    LazyColumn(
        modifier = Modifier
            .widthIn(max = 720.dp)
            .fillMaxSize(),
        contentPadding = PaddingValues(14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "header") {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(16.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
            ) {
                Column(
                    modifier = Modifier.padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = "已收齐 $saved / $total",
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Text(
                            text = "${(ratio * 100).toInt()}%",
                            style = MaterialTheme.typography.labelLarge,
                            color = MaterialTheme.colorScheme.primary,
                        )
                    }
                    LinearProgressIndicator(
                        progress = { ratio },
                        modifier = Modifier.fillMaxWidth(),
                    )
                    if (collection.targetDir.isNotBlank()) {
                        Text(
                            text = "目录：${collection.targetDir}",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Button(
                            onClick = onCheckAndComplete,
                            enabled = !checking,
                            modifier = Modifier
                                .weight(1f)
                                .tourAnchor(tourController, "collection_check_btn"),
                        ) {
                            Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text(if (checking) "检查中…" else "检查并补齐", maxLines = 1)
                        }
                        FilledTonalButton(
                            onClick = onOpenOrganize,
                            modifier = Modifier.weight(1f),
                        ) {
                            Icon(Icons.Outlined.FolderOpen, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("整理预览", maxLines = 1)
                        }
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        OutlinedButton(onClick = onAddItem, modifier = Modifier.weight(1f)) {
                            Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("添加条目", maxLines = 1)
                        }
                        OutlinedButton(onClick = onExportManifest, modifier = Modifier.weight(1f)) {
                            Icon(Icons.Outlined.ContentCopy, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("导出清单", maxLines = 1)
                        }
                    }
                    if (hasUndoJournal) {
                        TextButton(onClick = onUndoLastOrganize, modifier = Modifier.align(Alignment.End)) {
                            Icon(Icons.Outlined.Restore, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("撤销上次整理")
                        }
                    }
                }
            }
        }

        item(key = "watch_policy") {
            WatchPolicyCard(
                policy = collection.watchPolicy,
                onChange = onUpdateWatchPolicy,
                modifier = Modifier.tourAnchor(tourController, "watch_policy"),
            )
        }

        item(key = "items_title") {
            Text(
                text = "清单条目 ($total)",
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp),
            )
        }

        if (collection.items.isEmpty()) {
            item(key = "empty_items") {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(14.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerLow,
                ) {
                    Text(
                        text = "暂无条目，点击上方「添加条目」或导入清单文件。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(16.dp),
                    )
                }
            }
        } else {
            items(collection.items, key = { it.id }) { item ->
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(14.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerLow,
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Icon(
                            imageVector = when (item.localState) {
                                CollectionEngine.ItemLocalState.SAVED -> Icons.Outlined.CheckCircle
                                CollectionEngine.ItemLocalState.MOVED -> Icons.Outlined.FolderOpen
                                CollectionEngine.ItemLocalState.INACCESSIBLE -> Icons.Outlined.Warning
                                else -> Icons.Outlined.Link
                            },
                            contentDescription = null,
                            tint = when (item.localState) {
                                CollectionEngine.ItemLocalState.SAVED -> MaterialTheme.colorScheme.primary
                                CollectionEngine.ItemLocalState.MOVED -> MaterialTheme.colorScheme.secondary
                                CollectionEngine.ItemLocalState.INACCESSIBLE -> MaterialTheme.colorScheme.error
                                else -> MaterialTheme.colorScheme.onSurfaceVariant
                            },
                            modifier = Modifier.size(20.dp),
                        )
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                text = item.fileName,
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            val sub = buildString {
                                append(localStateLabel(item.localState))
                                if (item.expectedSize > 0L) {
                                    append(" · ")
                                    append(Formatter.formatShortFileSize(context, item.expectedSize))
                                }
                            }
                            Text(
                                text = sub,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        IconButton(onClick = { onRemoveItem(item.id) }) {
                            Icon(Icons.Outlined.Delete, contentDescription = "移除条目", modifier = Modifier.size(18.dp))
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun WatchPolicyCard(
    policy: CollectionEngine.WatchSchedulePolicy,
    onChange: (CollectionEngine.WatchSchedulePolicy) -> Unit,
    modifier: Modifier = Modifier,
) {
    val intervalOptions = listOf(60 to "1小时", 360 to "6小时", 720 to "12小时", 1440 to "24小时")
    val batteryOptions = listOf(0 to "不限", 20 to "20%", 30 to "30%", 50 to "50%")
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLow,
    ) {
        Column(
            modifier = Modifier.padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("定期追更", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                Switch(
                    checked = policy.enabled,
                    onCheckedChange = { onChange(policy.copy(enabled = it)) },
                )
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("仅 Wi-Fi", style = MaterialTheme.typography.bodyMedium)
                Switch(
                    checked = policy.wifiOnly,
                    enabled = policy.enabled,
                    onCheckedChange = { onChange(policy.copy(wifiOnly = it)) },
                )
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("仅充电时", style = MaterialTheme.typography.bodyMedium)
                Switch(
                    checked = policy.chargingOnly,
                    enabled = policy.enabled,
                    onCheckedChange = { onChange(policy.copy(chargingOnly = it)) },
                )
            }
            Text("最低电量", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Row(
                modifier = Modifier.horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                batteryOptions.forEach { (pct, label) ->
                    FilterChip(
                        selected = policy.minBatteryPercent == pct,
                        enabled = policy.enabled,
                        onClick = { onChange(policy.copy(minBatteryPercent = pct)) },
                        label = { Text(label) },
                    )
                }
            }
            Text("检查间隔", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Row(
                modifier = Modifier.horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                intervalOptions.forEach { (mins, label) ->
                    FilterChip(
                        selected = policy.intervalMinutes == mins,
                        enabled = policy.enabled,
                        onClick = { onChange(policy.copy(intervalMinutes = mins)) },
                        label = { Text(label) },
                    )
                }
            }
        }
    }
}

@Composable
private fun CreateCollectionTemplateDialog(
    defaultTargetDir: String,
    onDismiss: () -> Unit,
    onCreate: (CollectionEngine.Collection, String, String) -> Unit,
) {
    val templates = remember { CollectionEngine.builtinTemplates() }
    var picked by remember { mutableStateOf(templates.first()) }
    var name by remember { mutableStateOf(picked.name) }
    var targetDir by remember { mutableStateOf(defaultTargetDir) }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("新建云取清单") },
        text = {
            Column(
                modifier = Modifier.verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text("选择模板", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                templates.forEach { tpl ->
                    val isSelected = picked.id == tpl.id
                    Surface(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                picked = tpl
                                name = tpl.name
                            },
                        shape = RoundedCornerShape(12.dp),
                        color = if (isSelected) MaterialTheme.colorScheme.primaryContainer
                        else MaterialTheme.colorScheme.surfaceContainerHighest,
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Icon(templateIcon(tpl.template), contentDescription = null, modifier = Modifier.size(20.dp))
                            Text(tpl.name, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
                        }
                    }
                }
                OutlinedTextField(
                    value = name,
                    onValueChange = { name = it },
                    label = { Text("清单名称") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = targetDir,
                    onValueChange = { targetDir = it },
                    label = { Text("目标目录（可选）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        },
        confirmButton = {
            Button(
                onClick = { onCreate(picked, name.ifBlank { picked.name }, targetDir) },
            ) { Text("创建") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        },
    )
}

@Composable
private fun AddCollectionItemDialog(
    onDismiss: () -> Unit,
    onAdd: (url: String, fileName: String) -> Unit,
) {
    var url by remember { mutableStateOf("") }
    var fileName by remember { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("添加清单条目") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedTextField(
                    value = url,
                    onValueChange = { url = it },
                    label = { Text("下载链接") },
                    placeholder = { Text("https://...") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = fileName,
                    onValueChange = { fileName = it },
                    label = { Text("文件名（可选）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        },
        confirmButton = {
            Button(
                onClick = { onAdd(url, fileName) },
                enabled = url.trim().startsWith("http://", ignoreCase = true) ||
                    url.trim().startsWith("https://", ignoreCase = true),
            ) { Text("添加") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        },
    )
}

@Composable
private fun CheckAndCompletePreviewDialog(
    collectionName: String,
    plan: CollectionEngine.CheckAndCompletePlan,
    onDismiss: () -> Unit,
    onEnqueueMissing: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("检查并补齐 · $collectionName") },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 380.dp)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                PlanBucketSection(
                    title = "可复用 (${plan.reusable.size})",
                    color = MaterialTheme.colorScheme.primary,
                    lines = plan.reusable.map { "${it.fileName}（${localStateLabel(it.localState)}）" },
                )
                HorizontalDivider()
                PlanBucketSection(
                    title = "需下载 (${plan.toDownload.size})",
                    color = MaterialTheme.colorScheme.secondary,
                    lines = plan.toDownload.map { it.fileName },
                )
                HorizontalDivider()
                PlanBucketSection(
                    title = "需确认 (${plan.needsConfirmation.size})",
                    color = MaterialTheme.colorScheme.error,
                    lines = plan.needsConfirmation.map { "${it.item.fileName}：${it.reason}" },
                )
            }
        },
        confirmButton = {
            Button(
                onClick = onEnqueueMissing,
                enabled = plan.toDownload.any { it.sourceUrl.isNotBlank() },
            ) {
                Icon(Icons.Outlined.Download, contentDescription = null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(4.dp))
                Text("补齐缺失项 (${plan.toDownload.size})")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("关闭") }
        },
    )
}

@Composable
private fun PlanBucketSection(
    title: String,
    color: Color,
    lines: List<String>,
) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(text = title, style = MaterialTheme.typography.titleSmall, color = color, fontWeight = FontWeight.SemiBold)
        if (lines.isEmpty()) {
            Text("无", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        } else {
            lines.take(30).forEach { line ->
                Text(
                    text = "• $line",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (lines.size > 30) {
                Text(
                    text = "…其余 ${lines.size - 30} 项",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}

@Composable
private fun OrganizePreviewDialog(
    collection: CollectionEngine.Collection,
    hasUndoJournal: Boolean,
    onDismiss: () -> Unit,
    onExecute: (CollectionEngine.OrganizeRule, CollectionEngine.OrganizePreview) -> Unit,
    onUndo: () -> Unit,
) {
    var mode by remember { mutableStateOf(collection.organizeRule.mode) }
    var prefix by remember { mutableStateOf(collection.organizeRule.prefix) }
    var numbering by remember { mutableStateOf(collection.organizeRule.numberingPrefix) }

    val targetRoot = remember(collection.targetDir) {
        if (collection.targetDir.isNotBlank()) File(collection.targetDir)
        else File(defaultDownloadsDirPath())
    }
    val rule = remember(mode, prefix, numbering) {
        CollectionEngine.OrganizeRule(mode = mode, prefix = prefix, numberingPrefix = numbering)
    }
    val preview = remember(targetRoot, collection.items, rule) {
        CollectionEngine.planOrganize(targetRoot, collection.items, rule)
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("整理预览") },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 420.dp)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(
                    modifier = Modifier.horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    listOf(
                        CollectionEngine.OrganizeMode.KEEP_ORIGINAL to "保留原目录",
                        CollectionEngine.OrganizeMode.BY_TYPE to "按类型",
                        CollectionEngine.OrganizeMode.BY_DATE to "按日期",
                        CollectionEngine.OrganizeMode.BY_SOURCE to "按来源",
                    ).forEach { (m, label) ->
                        FilterChip(
                            selected = mode == m,
                            onClick = { mode = m },
                            label = { Text(label) },
                        )
                    }
                }
                OutlinedTextField(
                    value = prefix,
                    onValueChange = { prefix = it },
                    label = { Text("文件名前缀（可选）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text("自动编号前缀（01_）", style = MaterialTheme.typography.bodyMedium)
                    Switch(checked = numbering, onCheckedChange = { numbering = it })
                }
                HorizontalDivider()
                Text(
                    text = "预计移动 ${preview.moves.size} 项",
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.SemiBold,
                )
                if (preview.conflicts.isNotEmpty()) {
                    Text(
                        text = "冲突警告 (${preview.conflicts.size})：\n" + preview.conflicts.take(5).joinToString("\n"),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                }
                if (preview.moves.isEmpty()) {
                    Text(
                        text = "没有需要移动的文件。",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                } else {
                    preview.moves.take(20).forEach { m ->
                        Text(
                            text = "${m.from.name} → ${m.to.parentFile?.name}/${m.to.name}",
                            style = MaterialTheme.typography.bodySmall,
                            color = if (m.conflict.isNotEmpty()) MaterialTheme.colorScheme.error
                            else MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
                if (hasUndoJournal) {
                    TextButton(onClick = onUndo) {
                        Icon(Icons.Outlined.Restore, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("撤销上次整理")
                    }
                }
            }
        },
        confirmButton = {
            Button(
                onClick = { onExecute(rule, preview) },
                enabled = preview.moves.isNotEmpty() && preview.conflicts.isEmpty(),
            ) { Text("执行整理") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        },
    )
}

@Composable
private fun StatusBadge(
    text: String,
    color: Color,
    textColor: Color,
) {
    Surface(color = color, shape = RoundedCornerShape(999.dp)) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelSmall,
            color = textColor,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
        )
    }
}

private fun templateIcon(template: String): ImageVector = when (template) {
    "course" -> Icons.Outlined.School
    "oss-release" -> Icons.Outlined.Memory
    "photos" -> Icons.Outlined.Image
    else -> Icons.Outlined.Layers
}

private fun localStateLabel(state: CollectionEngine.ItemLocalState): String = when (state) {
    CollectionEngine.ItemLocalState.SAVED -> "已保存"
    CollectionEngine.ItemLocalState.MOVED -> "已移动"
    CollectionEngine.ItemLocalState.INACCESSIBLE -> "暂不可访问"
    CollectionEngine.ItemLocalState.MISSING -> "缺失"
    CollectionEngine.ItemLocalState.UNKNOWN -> "未检查"
}

private fun defaultDownloadsDirPath(): String =
    runCatching {
        Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS).absolutePath
    }.getOrDefault("")

private fun buildAuthorizedDirs(context: Context, targetDir: String): List<File> {
    val dirs = ArrayList<File>()
    if (targetDir.isNotBlank()) dirs.add(File(targetDir))
    runCatching {
        Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS)
    }.getOrNull()?.let { dl ->
        if (dirs.none { it.absolutePath.equals(dl.absolutePath, ignoreCase = true) }) {
            dirs.add(dl)
        }
    }
    context.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS)?.let { appDl ->
        if (dirs.none { it.absolutePath.equals(appDl.absolutePath, ignoreCase = true) }) {
            dirs.add(appDl)
        }
    }
    return dirs
}
