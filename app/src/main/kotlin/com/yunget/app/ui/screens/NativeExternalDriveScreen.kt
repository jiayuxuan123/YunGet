package com.yunget.app.ui.screens

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.combinedClickable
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.ManageAccounts
import androidx.compose.material.icons.outlined.RadioButtonUnchecked
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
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
import com.yunget.app.data.account.ExternalAccountStore
import com.yunget.app.data.account.StoredExternalAccount
import com.yunget.app.data.download.DownloadManager
import com.yunget.app.data.download.DownloadSubmissionContext
import com.yunget.app.data.network.FeijipanApi
import com.yunget.app.data.network.NativeExternalDriveRegistry
import com.yunget.app.data.network.model.ShareFile
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.ModalSnackbarBox
import com.yunget.app.ui.components.LazyColumnFastScrollbar
import com.yunget.app.ui.components.YunGetLoading
import com.yunget.app.ui.login.externalDrives
import kotlinx.coroutines.launch
import org.json.JSONObject

private val feijipanHeaders = mapOf(
    "User-Agent" to "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36",
    "Origin" to "https://www.feijipan.com",
    "Referer" to "https://www.feijipan.com/",
    "Accept-Language" to "zh-CN",
)

/**
 * 阿里云盘 / 天翼云盘 / PikPak / 腾讯微云 / 联通沃盘 / 城通网盘 / 小飞机网盘 统一原生文件浏览页。
 * 与夸克云盘一致：原生目录浏览、面包屑导航、搜索、多选批量下载，直连 TurboDL 原生高速引擎。
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun NativeExternalDriveScreen(
    platform: String,
    downloadManager: DownloadManager,
    onBack: () -> Unit,
    onDownloaded: () -> Unit,
    onRelogin: () -> Unit,
    onOpenWebFallback: (() -> Unit)? = null,
    onAddAccount: (() -> Unit)? = null,
    onAccountsChanged: (() -> Unit)? = null,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val store = remember(context) { ExternalAccountStore(context) }
    val driveMeta = externalDrives[platform]
    val driveTitle = driveMeta?.title ?: platform
    val nativeClient = remember(platform) { NativeExternalDriveRegistry.clientFor(platform) }
    val feijipanApi = remember(platform) { if (platform == "feijipan") FeijipanApi() else null }
    val supportsMultiAccount = true

    var accounts by remember(platform) { mutableStateOf(store.loadAll(platform)) }
    var stored by remember(platform) { mutableStateOf(accounts.firstOrNull { it.isPrimary } ?: accounts.firstOrNull()) }
    var showAccountSheet by remember(platform) { mutableStateOf(false) }
    var editingRemarkTarget by remember(platform) { mutableStateOf<StoredExternalAccount?>(null) }
    var editingRemarkInput by remember(platform) { mutableStateOf("") }
    val rootId = remember(platform) { nativeClient?.rootFolderId ?: "0" }
    val crumbs = remember(platform) { mutableStateListOf(rootId to driveTitle) }
    val currentFolderId = crumbs.lastOrNull()?.first ?: rootId
    val currentFolderName = crumbs.lastOrNull()?.second ?: driveTitle

    var files by remember(platform) { mutableStateOf<List<ShareFile>>(emptyList()) }
    var loading by remember(platform) { mutableStateOf(true) }
    var errorMsg by remember(platform) { mutableStateOf<String?>(null) }
    var reloadSeq by remember(platform) { mutableIntStateOf(0) }
    var showSearch by remember(platform) { mutableStateOf(false) }
    var searchQuery by remember(platform) { mutableStateOf("") }
    var menuOpen by remember(platform) { mutableStateOf(false) }
    var busyFileId by remember(platform) { mutableStateOf<String?>(null) }
    var batchDownloading by remember(platform) { mutableStateOf(false) }

    var multiSelect by remember(platform) { mutableStateOf(false) }
    val selected = remember(platform) { mutableStateMapOf<String, ShareFile>() }
    val listState = rememberLazyListState()

    fun reloadAccountsFromStore() {
        val loaded = store.loadAll(platform)
        accounts = loaded
        stored = loaded.firstOrNull { it.isPrimary } ?: loaded.firstOrNull()
    }

    fun switchToAccount(account: StoredExternalAccount) {
        if (account.id == stored?.id) return
        if (store.setPrimary(platform, account.id)) {
            reloadAccountsFromStore()
            crumbs.clear()
            crumbs.add(rootId to driveTitle)
            files = emptyList()
            selected.clear()
            multiSelect = false
            searchQuery = ""
            reloadSeq++
            onAccountsChanged?.invoke()
            SnackbarController.show("已切换账号：${account.displayLabel}")
        }
    }

    val quotaInfo = remember(stored) {
        runCatching {
            val j = JSONObject(stored?.payload.orEmpty())
            val used = j.optLong("used", 0L)
            val total = j.optLong("total", 0L)
            if (total > 0L) used to total else null
        }.getOrNull()
    }

    val (sortOption, setSortOption) = com.yunget.app.ui.components.rememberCloudFileSortOption()
    val displayFiles = remember(files, searchQuery, sortOption) {
        val q = searchQuery.trim()
        val filtered = if (q.isEmpty()) files else files.filter { it.fname.contains(q, ignoreCase = true) }
        com.yunget.app.ui.components.sortShareFiles(filtered, sortOption)
    }

    LaunchedEffect(platform, currentFolderId, reloadSeq) {
        reloadAccountsFromStore()
        val account = stored
        if (account == null || account.payload.isBlank()) {
            errorMsg = "尚未登录$driveTitle，请先登录后浏览个人文件"
            loading = false
            return@LaunchedEffect
        }
        loading = true
        errorMsg = null
        selected.clear()
        multiSelect = false
        runCatching {
            if (platform == "feijipan" && feijipanApi != null) {
                val obj = JSONObject(account.payload)
                feijipanApi.personalFiles(obj.optString("token"), obj.optString("uuid"), currentFolderId)
            } else if (nativeClient != null) {
                val res = nativeClient.listFiles(account.payload, currentFolderId)
                res.updatedPayloadJson?.let { updated ->
                    store.save(platform, account.nickname, updated)
                    stored = store.load(platform)
                }
                res.files
            } else {
                throw IllegalStateException("暂不支持该网盘原生接口")
            }
        }.onSuccess {
            files = it
        }.onFailure { err ->
            errorMsg = err.message ?: "读取$driveTitle 目录失败"
        }
        loading = false
    }

    suspend fun enqueueSingleFile(file: ShareFile): Result<Unit> = runCatching {
        val account = store.load(platform) ?: throw IllegalStateException("请先登录$driveTitle")
        if (platform == "feijipan" && feijipanApi != null) {
            val obj = JSONObject(account.payload)
            val link = feijipanApi.personalDownload(
                obj.optString("token"),
                obj.optString("uuid"),
                obj.optString("userId"),
                file.fid,
            )
            downloadManager.enqueue(
                url = link.downloadUrl,
                fileName = link.filename.ifBlank { file.fname },
                headers = feijipanHeaders,
                size = if (link.size > 0) link.size else file.fsize,
                platform = "feijipan",
                submission = DownloadSubmissionContext(
                    refreshReferenceJson = JSONObject()
                        .put("fileId", file.fid)
                        .put("folderId", currentFolderId)
                        .toString(),
                ),
            )
        } else if (nativeClient != null) {
            val res = nativeClient.getDownloadLink(account.payload, file)
            res.updatedPayloadJson?.let { updated ->
                store.save(platform, account.nickname, updated)
                stored = store.load(platform)
            }
            val finalSize = if (res.download.size > 0) res.download.size else file.fsize
            downloadManager.enqueue(
                url = res.download.url,
                fileName = res.download.fileName.ifBlank { file.fname },
                headers = res.download.headers,
                size = finalSize,
                platform = platform,
                submission = DownloadSubmissionContext(
                    refreshReferenceJson = com.yunget.app.data.download.TaskRefreshReference.forDrive(
                        platform = platform,
                        fileId = file.fid,
                        fileName = res.download.fileName.ifBlank { file.fname },
                        expectedSize = finalSize,
                        fidToken = file.fidToken,
                        extra = if (file.pdirFid.isNotBlank()) mapOf("parentId" to file.pdirFid) else emptyMap(),
                    ).encode(),
                ),
            )
        } else {
            throw IllegalStateException("不支持的网盘类型")
        }
    }

    fun navigateUp() {
        when {
            multiSelect -> {
                multiSelect = false
                selected.clear()
            }
            crumbs.size > 1 -> crumbs.removeAt(crumbs.lastIndex)
            else -> onBack()
        }
    }

    BackHandler { navigateUp() }

    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Column {
                        Text(
                            text = if (multiSelect) "已选 ${selected.size} 项" else currentFolderName,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        val subtitle = buildString {
                            stored?.displayLabel?.takeIf { it.isNotBlank() && it != driveTitle }?.let { append(it) }
                            if (supportsMultiAccount && accounts.size > 1) {
                                if (isNotEmpty()) append(" · ")
                                append("${accounts.size} 个账号")
                            }
                            quotaInfo?.let { (u, t) ->
                                if (isNotEmpty()) append(" · ")
                                append("${formatExternalSize(u)} / ${formatExternalSize(t)}")
                            }
                            if (isEmpty() && !loading) append("共 ${displayFiles.size} 项 · 原生 API")
                        }
                        if (subtitle.isNotBlank()) {
                            Text(
                                text = subtitle,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                },
                navigationIcon = {
                    IconButton(onClick = ::navigateUp) {
                        Icon(
                            if (multiSelect) Icons.Filled.Close else Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = "返回",
                        )
                    }
                },
                actions = {
                    if (multiSelect) {
                        val downloadable = displayFiles.filter { !it.isdir }
                        val allSelected = downloadable.isNotEmpty() && selected.size == downloadable.size
                        TextButton(
                            enabled = downloadable.isNotEmpty(),
                            onClick = {
                                if (allSelected) {
                                    selected.clear()
                                } else {
                                    downloadable.forEach { selected[it.fid] = it }
                                }
                            }
                        ) { Text(if (allSelected) "取消全选" else "全选") }
                    } else {
                        if (supportsMultiAccount) {
                            IconButton(onClick = { showAccountSheet = true }) {
                                Icon(Icons.Outlined.ManageAccounts, contentDescription = "切换或管理账号")
                            }
                        }
                        com.yunget.app.ui.components.CloudSortMenuButton(
                            current = sortOption,
                            onSelect = setSortOption
                        )
                        IconButton(onClick = { showSearch = !showSearch; if (!showSearch) searchQuery = "" }) {
                            Icon(Icons.Outlined.Search, contentDescription = "搜索文件")
                        }
                        IconButton(onClick = { reloadSeq++ }, enabled = !loading) {
                            Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
                        }
                        IconButton(onClick = { menuOpen = true }) {
                            Icon(Icons.Default.MoreVert, contentDescription = "更多操作")
                        }
                        DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                            if (supportsMultiAccount) {
                                DropdownMenuItem(text = { Text("切换 / 管理账号 (${accounts.size})") }, onClick = {
                                    menuOpen = false
                                    showAccountSheet = true
                                })
                                DropdownMenuItem(text = { Text("添加${driveTitle}账号") }, onClick = {
                                    menuOpen = false
                                    (onAddAccount ?: onRelogin).invoke()
                                })
                            }
                            DropdownMenuItem(text = { Text("多选批量下载") }, onClick = {
                                menuOpen = false
                                multiSelect = true
                            })
                            DropdownMenuItem(text = { Text("重新登录 / 更换凭证") }, onClick = {
                                menuOpen = false
                                onRelogin()
                            })
                            if (onOpenWebFallback != null) {
                                DropdownMenuItem(text = { Text("切换到官方网页视图") }, onClick = {
                                    menuOpen = false
                                    onOpenWebFallback()
                                })
                            }
                        }
                    }
                },
            )
        },
        bottomBar = {
            if (multiSelect && selected.isNotEmpty()) {
                Surface(tonalElevation = 4.dp, shadowElevation = 6.dp) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("已选 ${selected.size} 个文件", style = MaterialTheme.typography.bodyMedium)
                        Button(
                            enabled = !batchDownloading,
                            onClick = {
                                val targets = selected.values.filter { !it.isdir }.toList()
                                if (targets.isEmpty()) return@Button
                                batchDownloading = true
                                scope.launch {
                                    var ok = 0
                                    var lastErr: String? = null
                                    for (f in targets) {
                                        enqueueSingleFile(f)
                                            .onSuccess { ok++ }
                                            .onFailure { lastErr = it.message }
                                    }
                                    batchDownloading = false
                                    multiSelect = false
                                    selected.clear()
                                    if (ok > 0) {
                                        SnackbarController.show("已将 $ok 个文件加入高速下载队列")
                                        onDownloaded()
                                    } else {
                                        SnackbarController.show(lastErr ?: "批量下载失败")
                                    }
                                }
                            },
                        ) {
                            if (batchDownloading) {
                                CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                                Spacer(Modifier.width(8.dp))
                                Text("入队中…")
                            } else {
                                Icon(Icons.Outlined.Download, contentDescription = null, modifier = Modifier.size(18.dp))
                                Spacer(Modifier.width(6.dp))
                                Text("批量高速下载")
                            }
                        }
                    }
                }
            }
        },
    ) { padding ->
        Column(Modifier.fillMaxSize().padding(padding)) {
            if (supportsMultiAccount && accounts.size > 1) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .horizontalScroll(rememberScrollState())
                        .padding(horizontal = 16.dp, vertical = 6.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    accounts.forEach { acc ->
                        FilterChip(
                            selected = acc.id == stored?.id,
                            onClick = { switchToAccount(acc) },
                            label = {
                                Text(
                                    text = acc.displayLabel,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            },
                        )
                    }
                    AssistChip(
                        onClick = { (onAddAccount ?: onRelogin).invoke() },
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
                HorizontalDivider()
            }
            if (showSearch) {
                OutlinedTextField(
                    value = searchQuery,
                    onValueChange = { searchQuery = it },
                    placeholder = { Text("在当前目录中筛选文件名…") },
                    singleLine = true,
                    trailingIcon = {
                        if (searchQuery.isNotEmpty()) {
                            IconButton(onClick = { searchQuery = "" }) {
                                Icon(Icons.Filled.Close, contentDescription = "清除")
                            }
                        }
                    },
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp),
                )
            }
            if (crumbs.size > 1) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .horizontalScroll(rememberScrollState())
                        .padding(horizontal = 16.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    crumbs.forEachIndexed { idx, (_, label) ->
                        if (idx > 0) {
                            Text(" / ", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.labelMedium)
                        }
                        TextButton(
                            onClick = {
                                while (crumbs.size > idx + 1) crumbs.removeAt(crumbs.lastIndex)
                            },
                            contentPadding = PaddingValues(horizontal = 6.dp, vertical = 2.dp),
                        ) {
                            Text(
                                text = label,
                                fontWeight = if (idx == crumbs.lastIndex) FontWeight.SemiBold else FontWeight.Normal,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
                HorizontalDivider()
            }

            PullToRefreshBox(
                isRefreshing = loading,
                onRefresh = { reloadSeq++ },
                modifier = Modifier.fillMaxSize(),
            ) {
                when {
                    loading && files.isEmpty() -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        YunGetLoading()
                    }
                    errorMsg != null && files.isEmpty() -> Column(
                        modifier = Modifier.fillMaxSize().padding(24.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                    ) {
                        Text(errorMsg.orEmpty(), color = MaterialTheme.colorScheme.error)
                        Spacer(Modifier.height(14.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            Button(onClick = { reloadSeq++ }) { Text("重试") }
                            TextButton(onClick = onRelogin) { Text("重新登录") }
                            if (onOpenWebFallback != null) {
                                TextButton(onClick = onOpenWebFallback) { Text("网页视图") }
                            }
                        }
                    }
                    displayFiles.isEmpty() -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        Text(
                            if (searchQuery.isNotBlank()) "未找到匹配的文件" else "当前目录为空",
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    else -> Box(Modifier.fillMaxSize()) {
                        LazyColumn(
                            state = listState,
                            modifier = Modifier.fillMaxSize(),
                            contentPadding = PaddingValues(bottom = 84.dp),
                        ) {
                            itemsIndexed(displayFiles, key = { idx, f -> "${idx}_${f.fid}" }) { _, file ->
                                val isChecked = selected.containsKey(file.fid)
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .combinedClickable(
                                            enabled = busyFileId == null && !batchDownloading,
                                            onClick = {
                                                if (multiSelect) {
                                                    if (!file.isdir) {
                                                        if (isChecked) selected.remove(file.fid) else selected[file.fid] = file
                                                    }
                                                } else if (file.isdir) {
                                                    crumbs += file.fid to file.fname
                                                } else {
                                                    busyFileId = file.fid
                                                    scope.launch {
                                                        enqueueSingleFile(file)
                                                            .onSuccess {
                                                                SnackbarController.show("已加入高速下载队列")
                                                                onDownloaded()
                                                            }
                                                            .onFailure {
                                                                SnackbarController.show(it.message ?: "获取下载直链失败")
                                                            }
                                                        busyFileId = null
                                                    }
                                                }
                                            },
                                            onLongClick = {
                                                if (!file.isdir) {
                                                    multiSelect = true
                                                    selected[file.fid] = file
                                                }
                                            },
                                        )
                                        .padding(horizontal = 16.dp, vertical = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    if (multiSelect && !file.isdir) {
                                        Icon(
                                            if (isChecked) Icons.Filled.CheckCircle else Icons.Outlined.RadioButtonUnchecked,
                                            contentDescription = null,
                                            tint = if (isChecked) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                            modifier = Modifier.size(22.dp),
                                        )
                                        Spacer(Modifier.width(12.dp))
                                    }
                                    Icon(
                                        if (file.isdir) Icons.Outlined.Folder else Icons.Outlined.Description,
                                        contentDescription = null,
                                        tint = if (file.isdir) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(26.dp),
                                    )
                                    Spacer(Modifier.width(14.dp))
                                    Column(Modifier.weight(1f)) {
                                        Text(
                                            text = file.fname,
                                            style = MaterialTheme.typography.bodyLarge,
                                            fontWeight = if (file.isdir) FontWeight.Medium else FontWeight.Normal,
                                            maxLines = 2,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        if (!file.isdir) {
                                            Text(
                                                text = formatExternalSize(file.fsize) +
                                                    if (busyFileId == file.fid) " · 正在获取直链…" else "",
                                                style = MaterialTheme.typography.bodySmall,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            )
                                        }
                                    }
                                    if (!file.isdir && !multiSelect) {
                                        if (busyFileId == file.fid) {
                                            CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                                        } else {
                                            Icon(
                                                Icons.Outlined.Download,
                                                contentDescription = "下载",
                                                tint = MaterialTheme.colorScheme.primary,
                                                modifier = Modifier.size(20.dp),
                                            )
                                        }
                                    }
                                }
                                HorizontalDivider(modifier = Modifier.padding(start = 56.dp), thickness = 0.5.dp)
                            }
                        }
                        LazyColumnFastScrollbar(
                            listState = listState,
                            modifier = Modifier.align(Alignment.CenterEnd),
                        )
                    }
                }
            }
        }
    }

    if (supportsMultiAccount && showAccountSheet) {
        ModalBottomSheet(onDismissRequest = { showAccountSheet = false }) {
            ModalSnackbarBox {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 20.dp)
                    .padding(bottom = 28.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "${driveTitle}账号管理（${accounts.size}）",
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(
                        onClick = {
                            showAccountSheet = false
                            (onAddAccount ?: onRelogin).invoke()
                        }
                    ) {
                        Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("添加账号")
                    }
                }
                if (accounts.isEmpty()) {
                    Text(
                        text = "尚未登录任何${driveTitle}账号",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                } else {
                    accounts.forEach { acc ->
                        val isCurrent = acc.id == stored?.id
                        val detail = ExternalAccountStore.extractAccountDetail(platform, acc.payload)
                        Surface(
                            modifier = Modifier.fillMaxWidth(),
                            shape = MaterialTheme.shapes.medium,
                            color = if (isCurrent) {
                                MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f)
                            } else {
                                MaterialTheme.colorScheme.surfaceContainerLow
                            },
                            onClick = {
                                showAccountSheet = false
                                switchToAccount(acc)
                            },
                        ) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Icon(
                                    imageVector = if (isCurrent) Icons.Filled.CheckCircle else Icons.Outlined.RadioButtonUnchecked,
                                    contentDescription = null,
                                    tint = if (isCurrent) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.size(20.dp),
                                )
                                Spacer(Modifier.width(12.dp))
                                Column(Modifier.weight(1f)) {
                                    Text(
                                        text = acc.displayLabel,
                                        style = MaterialTheme.typography.bodyLarge,
                                        fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Normal,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    val meta = buildString {
                                        if (isCurrent) append("当前主账号")
                                        if (detail.isNotBlank()) {
                                            if (isNotEmpty()) append(" · ")
                                            append(detail)
                                        }
                                    }
                                    if (meta.isNotBlank()) {
                                        Text(
                                            text = meta,
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                }
                                IconButton(
                                    onClick = {
                                        editingRemarkTarget = acc
                                        editingRemarkInput = acc.remark
                                    }
                                ) {
                                    Icon(
                                        Icons.Outlined.Edit,
                                        contentDescription = "修改备注",
                                        modifier = Modifier.size(18.dp),
                                    )
                                }
                                IconButton(
                                    onClick = {
                                        val deletingCurrent = acc.id == stored?.id
                                        if (store.deleteAccount(platform, acc.id)) {
                                            reloadAccountsFromStore()
                                            onAccountsChanged?.invoke()
                                            SnackbarController.show("已移除账号：${acc.displayLabel}")
                                            if (accounts.isEmpty()) {
                                                showAccountSheet = false
                                                files = emptyList()
                                                errorMsg = "尚未登录$driveTitle，请先登录后浏览个人文件"
                                            } else if (deletingCurrent) {
                                                crumbs.clear()
                                                crumbs.add(rootId to driveTitle)
                                                files = emptyList()
                                                reloadSeq++
                                            }
                                        }
                                    }
                                ) {
                                    Icon(
                                        Icons.Outlined.Delete,
                                        contentDescription = "移除账号",
                                        tint = MaterialTheme.colorScheme.error,
                                        modifier = Modifier.size(18.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }

            }
        }
    }

    editingRemarkTarget?.let { target ->
        AlertDialog(
            onDismissRequest = { editingRemarkTarget = null },
            title = { Text("修改账号备注") },
            text = {
                OutlinedTextField(
                    value = editingRemarkInput,
                    onValueChange = { editingRemarkInput = it },
                    label = { Text("备注（留空清除）") },
                    placeholder = { Text("如：主力号 / 备用号") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        store.updateRemark(platform, target.id, editingRemarkInput)
                        reloadAccountsFromStore()
                        onAccountsChanged?.invoke()
                        editingRemarkTarget = null
                        SnackbarController.show("账号备注已更新")
                    }
                ) { Text("保存") }
            },
            dismissButton = {
                TextButton(onClick = { editingRemarkTarget = null }) { Text("取消") }
            },
        )
    }
}

private fun formatExternalSize(bytes: Long): String {
    if (bytes <= 0L) return "大小未知"
    val units = arrayOf("B", "KB", "MB", "GB", "TB")
    var v = bytes.toDouble()
    var i = 0
    while (v >= 1024 && i < units.lastIndex) {
        v /= 1024
        i++
    }
    return if (i == 0) "$bytes B" else String.format("%.1f %s", v, units[i])
}
