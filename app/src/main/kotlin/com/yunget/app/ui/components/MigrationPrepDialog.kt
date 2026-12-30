package com.yunget.app.ui.components

import android.content.Intent
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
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
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Backup
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.FolderOpen
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Restore
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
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
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.content.FileProvider
import com.yunget.app.data.backup.MigrationPrepManager
import com.yunget.app.data.db.AppDatabase
import com.yunget.app.data.prefs.SettingsRepository
import com.yunget.app.data.update.UpdateChecker
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.theme.ThemeController
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

/**
 * 2.8.15 升级准备、无凭证本地快照与低打扰更新控制中心（全屏清爽页面，覆盖 YG-2.8.15-001 ~ 020）。
 */
@Composable
fun MigrationPrepDialog(
    onDismiss: () -> Unit,
    onRepairDownloadDir: () -> Unit,
) {
    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            usePlatformDefaultWidth = false,
            decorFitsSystemWindows = false,
        ),
    ) {
        MigrationPrepScreen(
            onBack = onDismiss,
            onRepairDownloadDir = onRepairDownloadDir,
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MigrationPrepScreen(
    onBack: () -> Unit,
    onRepairDownloadDir: () -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val settingsRepo = remember { SettingsRepository(context) }
    val db = remember { AppDatabase.get(context) }
    val currentVersion = remember { UpdateChecker.currentVersion(context) }

    var report by remember { mutableStateOf<MigrationPrepManager.SelfCheckReport?>(null) }
    var busy by remember { mutableStateOf(false) }
    var statusBanner by remember { mutableStateOf<String?>(null) }
    var lastExportedFile by remember { mutableStateOf<File?>(null) }
    var reassociateTargetId by remember { mutableStateOf<Long?>(null) }
    var reassociateTargetName by remember { mutableStateOf("") }

    var frequency by remember { mutableStateOf(settingsRepo.updateCheckFrequency) }
    var remindWindow by remember { mutableStateOf(settingsRepo.updateRemindWindow) }
    var skippedVersion by remember { mutableStateOf(settingsRepo.skippedUpdateVersion) }
    var acceptPrerelease by remember { mutableStateOf(ThemeController.acceptPrereleaseUpdate) }

    fun refreshSelfCheck() {
        scope.launch {
            busy = true
            report = withContext(Dispatchers.IO) {
                val tasks = db.downloadTaskDao().getAllSafe()
                MigrationPrepManager.runUpgradeSelfCheck(context, currentVersion, tasks, settingsRepo)
            }
            busy = false
        }
    }

    LaunchedEffect(Unit) { refreshSelfCheck() }

    val reassociateLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument()
    ) { uri ->
        val taskId = reassociateTargetId ?: return@rememberLauncherForActivityResult
        if (uri != null) {
            runCatching {
                context.contentResolver.takePersistableUriPermission(
                    uri,
                    Intent.FLAG_GRANT_READ_URI_PERMISSION,
                )
            }
            scope.launch {
                withContext(Dispatchers.IO) {
                    db.downloadTaskDao().updateFileNameAndPath(taskId, reassociateTargetName, uri.toString())
                }
                SnackbarController.show("已重新关联本地文件：$reassociateTargetName")
                refreshSelfCheck()
            }
        }
        reassociateTargetId = null
    }

    val importSnapshotLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument()
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            val raw = withContext(Dispatchers.IO) {
                runCatching {
                    context.contentResolver.openInputStream(uri)?.bufferedReader(Charsets.UTF_8)?.use { it.readText() }
                }.getOrNull()
            }
            if (raw.isNullOrBlank()) {
                SnackbarController.show("无法读取所选快照文件")
                return@launch
            }
            val result = withContext(Dispatchers.IO) {
                MigrationPrepManager.restoreSettingsFromSnapshot(raw, settingsRepo)
            }
            if (result.ok) {
                frequency = settingsRepo.updateCheckFrequency
                remindWindow = settingsRepo.updateRemindWindow
                skippedVersion = settingsRepo.skippedUpdateVersion
                statusBanner = "已从本地快照恢复 ${result.restoredSettingCount} 项设置"
                SnackbarController.show("已从快照恢复 ${result.restoredSettingCount} 项设置")
            } else {
                statusBanner = result.errorMessage
                SnackbarController.show(result.errorMessage ?: "恢复失败，已自动回退")
            }
        }
    }

    val snackbarHostState = com.yunget.app.ui.rememberGlobalSnackbarHostState()

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        snackbarHost = { androidx.compose.material3.SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = {
                    Text(
                        text = "升级迁移与更新",
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                },
                navigationIcon = {
                    IconButton(onClick = onBack, modifier = Modifier.size(48.dp)) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    IconButton(onClick = { refreshSelfCheck() }, enabled = !busy) {
                        Icon(Icons.Outlined.Refresh, contentDescription = "重新核对")
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.background,
                ),
            )
        },
    ) { innerPadding ->
        Box(
            modifier = Modifier.fillMaxSize().padding(innerPadding),
            contentAlignment = Alignment.TopCenter,
        ) {
            LazyColumn(
                modifier = Modifier.widthIn(max = 720.dp).fillMaxSize(),
                contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                if (statusBanner != null) {
                    item(key = "status_banner") {
                        Surface(
                            color = MaterialTheme.colorScheme.primaryContainer,
                            shape = RoundedCornerShape(14.dp),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = statusBanner.orEmpty(),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onPrimaryContainer,
                                modifier = Modifier.padding(14.dp),
                            )
                        }
                    }
                }

                item(key = "self_check_card") {
                    val r = report
                    val healthy = r != null && r.downloadDirHealthy && !r.lowSpace && r.interruptedMigrationId == null
                    Surface(
                        color = MaterialTheme.colorScheme.surfaceContainerLow,
                        shape = RoundedCornerShape(18.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(
                            modifier = Modifier.padding(18.dp),
                            verticalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                Icon(
                                    imageVector = when {
                                        r == null -> Icons.Outlined.Refresh
                                        healthy -> Icons.Outlined.CheckCircle
                                        else -> Icons.Outlined.ErrorOutline
                                    },
                                    contentDescription = null,
                                    tint = if (r == null || healthy) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                                    modifier = Modifier.size(22.dp),
                                )
                                Column(Modifier.weight(1f)) {
                                    Text(
                                        text = "升级自检与历史核对",
                                        style = MaterialTheme.typography.titleMedium,
                                        fontWeight = FontWeight.SemiBold,
                                    )
                                    Text(
                                        text = if (r == null) "正在核对任务记录、目录权限与存储空间…" else "当前版本 v${r.appVersion} · ${r.lastBatchSummary}",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                            if (r != null) {
                                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                ) {
                                    AuditMetric("总任务", "${r.totalTasks}")
                                    AuditMetric("进行中", "${r.activeTasks}")
                                    AuditMetric("已暂停", "${r.pausedTasks}")
                                    AuditMetric("已完成", "${r.completedTasks}")
                                    AuditMetric("待重关联", "${r.missingFileTasks.size}")
                                }
                                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                ) {
                                    Row(
                                        modifier = Modifier.weight(1f),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    ) {
                                        Icon(
                                            Icons.Outlined.FolderOpen,
                                            contentDescription = null,
                                            modifier = Modifier.size(18.dp),
                                            tint = if (r.downloadDirHealthy) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.error,
                                        )
                                        Text(
                                            text = r.downloadDirSummary,
                                            style = MaterialTheme.typography.bodySmall,
                                            color = if (r.downloadDirHealthy) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.error,
                                        )
                                    }
                                    if (!r.downloadDirHealthy) {
                                        FilledTonalButton(onClick = {
                                            onBack()
                                            onRepairDownloadDir()
                                        }) { Text("立即修复") }
                                    }
                                }
                                if (r.lowSpace) {
                                    Text(
                                        text = "存储空间低于安全阈值（剩余 ${r.availableBytes / (1024 * 1024)} MB），迁移快照将自动中止以保护数据。",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.error,
                                    )
                                }
                                if (r.interruptedMigrationId != null) {
                                    Text(
                                        text = "检测到上次迁移进程意外中断（${r.interruptedMigrationId}），重新导出快照即可自动完成修复。",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.error,
                                    )
                                }
                                if (r.missingFileTasks.isNotEmpty()) {
                                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
                                    Text(
                                        text = "以下已完成任务的本地文件已移动或丢失，可逐项重新关联：",
                                        style = MaterialTheme.typography.labelMedium,
                                        color = MaterialTheme.colorScheme.primary,
                                    )
                                    r.missingFileTasks.take(8).forEach { missing ->
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                        ) {
                                            Column(Modifier.weight(1f)) {
                                                Text(
                                                    text = missing.displayName,
                                                    style = MaterialTheme.typography.bodyMedium,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis,
                                                )
                                                Text(
                                                    text = "${missing.stableId} · ${missing.sourcePlatform}",
                                                    style = MaterialTheme.typography.bodySmall,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                )
                                            }
                                            TextButton(onClick = {
                                                reassociateTargetId = missing.roomId
                                                reassociateTargetName = missing.displayName
                                                runCatching { reassociateLauncher.launch(arrayOf("*/*")) }
                                                    .onFailure { SnackbarController.show("无法打开文件选择器") }
                                            }) {
                                                Text("重新关联")
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                item(key = "snapshot_card") {
                    Surface(
                        color = MaterialTheme.colorScheme.surfaceContainerLow,
                        shape = RoundedCornerShape(18.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(
                            modifier = Modifier.padding(18.dp),
                            verticalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                Icon(Icons.Outlined.Backup, null, Modifier.size(22.dp), tint = MaterialTheme.colorScheme.primary)
                                Column(Modifier.weight(1f)) {
                                    Text("本地迁移快照与恢复", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                                    Text(
                                        "版本化格式 v${MigrationPrepManager.SCHEMA_VERSION} · 排除凭证与 Cookie · 重复导出自动跳过",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                FilledTonalButton(
                                    enabled = !busy,
                                    modifier = Modifier.weight(1f),
                                    onClick = {
                                        scope.launch {
                                            busy = true
                                            val res = withContext(Dispatchers.IO) {
                                                val tasks = db.downloadTaskDao().getAllSafe()
                                                val batchId = "v${currentVersion}-${tasks.size}"
                                                MigrationPrepManager.exportLocalSnapshot(
                                                    context = context,
                                                    appVersion = currentVersion,
                                                    tasks = tasks,
                                                    settingsRepo = settingsRepo,
                                                    migrationId = batchId,
                                                )
                                            }
                                            busy = false
                                            if (res.ok) {
                                                lastExportedFile = res.file
                                                statusBanner = if (res.skippedDuplicate) {
                                                    "当前批次快照已存在（幂等跳过，未重复重建）：${res.file?.name}"
                                                } else {
                                                    "已生成无凭证本地快照（${res.taskCount} 条任务）：${res.file?.name}"
                                                }
                                                refreshSelfCheck()
                                            } else {
                                                statusBanner = res.errorMessage
                                            }
                                        }
                                    },
                                ) { Text("导出本地快照") }
                                OutlinedButton(
                                    modifier = Modifier.weight(1f),
                                    onClick = {
                                        runCatching { importSnapshotLauncher.launch(arrayOf("application/json", "*/*")) }
                                            .onFailure { SnackbarController.show("无法打开文件选择器") }
                                    },
                                ) { Text("从快照恢复") }
                            }
                            if (lastExportedFile != null && lastExportedFile!!.exists()) {
                                OutlinedButton(
                                    modifier = Modifier.fillMaxWidth(),
                                    onClick = {
                                        val file = lastExportedFile ?: return@OutlinedButton
                                        runCatching {
                                            val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
                                            val share = Intent(Intent.ACTION_SEND).apply {
                                                type = "application/json"
                                                putExtra(Intent.EXTRA_STREAM, uri)
                                                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                                            }
                                            context.startActivity(Intent.createChooser(share, "分享云取迁移快照"))
                                        }.onFailure { SnackbarController.show("分享快照失败：${it.message}") }
                                    },
                                ) { Text("分享刚导出的快照文件") }
                            }
                            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Row(
                                    modifier = Modifier.weight(1f),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Icon(Icons.Outlined.Restore, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                                    Text(
                                        "恢复推荐默认设置（不影响已登录网盘账号）",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                TextButton(onClick = {
                                    settingsRepo.resetSafeSettingsToDefault()
                                    frequency = settingsRepo.updateCheckFrequency
                                    remindWindow = settingsRepo.updateRemindWindow
                                    skippedVersion = settingsRepo.skippedUpdateVersion
                                    statusBanner = "已将下载与更新设置恢复为推荐默认值（网盘登录态已保留）"
                                }) { Text("恢复默认") }
                            }
                        }
                    }
                }

                item(key = "update_control_card") {
                    Surface(
                        color = MaterialTheme.colorScheme.surfaceContainerLow,
                        shape = RoundedCornerShape(18.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(
                            modifier = Modifier.padding(18.dp),
                            verticalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                Icon(Icons.Outlined.Notifications, null, Modifier.size(22.dp), tint = MaterialTheme.colorScheme.primary)
                                Text("低打扰更新与预发布通道", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                            }
                            val freqLabel = when (frequency) {
                                "startup" -> "每次启动"
                                "weekly" -> "每周一次"
                                "manual" -> "仅手动检查"
                                else -> "每天一次"
                            }
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Column(Modifier.weight(1f)) {
                                    Text("版本提醒频率", style = MaterialTheme.typography.bodyLarge)
                                    Text("当前：$freqLabel", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                OutlinedButton(onClick = {
                                    val next = when (frequency) {
                                        "startup" -> "daily"
                                        "daily" -> "weekly"
                                        "weekly" -> "manual"
                                        else -> "startup"
                                    }
                                    frequency = next
                                    settingsRepo.updateCheckFrequency = next
                                }) { Text("切换") }
                            }
                            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
                            val winLabel = when (remindWindow) {
                                "daytime" -> "白天（09:00–21:00）"
                                "evening" -> "晚间（19:00–24:00）"
                                else -> "全天不限时段"
                            }
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Column(Modifier.weight(1f)) {
                                    Text("允许提醒时段", style = MaterialTheme.typography.bodyLarge)
                                    Text("当前：$winLabel", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                OutlinedButton(onClick = {
                                    val next = when (remindWindow) {
                                        "anytime" -> "daytime"
                                        "daytime" -> "evening"
                                        else -> "anytime"
                                    }
                                    remindWindow = next
                                    settingsRepo.updateRemindWindow = next
                                }) { Text("切换") }
                            }
                            if (skippedVersion.isNotBlank()) {
                                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                ) {
                                    Column(Modifier.weight(1f)) {
                                        Text("已跳过版本", style = MaterialTheme.typography.bodyLarge)
                                        Text(skippedVersion, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    }
                                    TextButton(onClick = {
                                        skippedVersion = ""
                                        settingsRepo.skippedUpdateVersion = ""
                                        SnackbarController.show("已清除跳过版本标记")
                                    }) { Text("恢复提醒") }
                                }
                            }
                            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Column(Modifier.weight(1f).padding(end = 12.dp)) {
                                    Text("接收预发布测试版", style = MaterialTheme.typography.bodyLarge)
                                    Text(
                                        if (acceptPrerelease) {
                                            "已开启测试通道。如需退出，直接关闭本开关即可，无需卸载，下个更高版本号的正式版将自动平滑接管。"
                                        } else {
                                            "已关闭（仅接收正式稳定版）。开启后可抢先体验测试版，随时可关闭平滑退回正式通道。"
                                        },
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                Switch(
                                    checked = acceptPrerelease,
                                    onCheckedChange = { checked ->
                                        acceptPrerelease = checked
                                        ThemeController.setAcceptPrereleaseUpdate(context, checked)
                                    },
                                )
                            }
                        }
                    }
                }
                item(key = "purehost_grayscale_card") {
                    var pureHostSet by remember { mutableStateOf(settingsRepo.pureHostOverrides) }
                    var confirmDestroyBackups by remember { mutableStateOf(false) }
                    var expL2b by remember { mutableStateOf(settingsRepo.experimentalL2bEnabled) }
                    var expCreator by remember { mutableStateOf(settingsRepo.experimentalCreatorEnabled) }
                    val services = listOf(
                        "provider.quark" to "夸克网盘",
                        "provider.lanzou" to "蓝奏云",
                        "provider.baidu" to "百度网盘",
                        "provider.uc" to "UC 网盘",
                        "provider.xunlei" to "迅雷云盘",
                        "provider.aliyun" to "阿里云盘",
                    )
                    Surface(
                        color = MaterialTheme.colorScheme.surfaceContainerLow,
                        shape = RoundedCornerShape(18.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(
                            modifier = Modifier.padding(18.dp),
                            verticalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Text("按服务灰度切换（PureHost）", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                            Text(
                                "仅对通过双端对等验收的服务开启纯插件路径；未开启的服务保留旧实现秒切回退。",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            services.forEach { (id, label) ->
                                val enabled = id in pureHostSet
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                ) {
                                    Text(label, style = MaterialTheme.typography.bodyMedium)
                                    Switch(
                                        checked = enabled,
                                        onCheckedChange = { on ->
                                            val next = if (on) pureHostSet + id else pureHostSet - id
                                            pureHostSet = next
                                            settingsRepo.pureHostOverrides = next
                                        },
                                    )
                                }
                            }
                            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Column(Modifier.weight(1f).padding(end = 12.dp)) {
                                    Text("实验：AI 创作沙箱（隔离假数据）", style = MaterialTheme.typography.bodyMedium)
                                    Text("默认关闭；仅在模拟夹具中试跑，禁读真实账号。", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                Switch(
                                    checked = expCreator,
                                    onCheckedChange = { on ->
                                        expCreator = on
                                        settingsRepo.experimentalCreatorEnabled = on
                                    },
                                )
                            }
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Column(Modifier.weight(1f).padding(end = 12.dp)) {
                                    Text("实验：原生扩展（L2b 桌面端适用）", style = MaterialTheme.typography.bodyMedium)
                                    Text("默认严格关闭；Android 仅使用 JS / WASM 沙箱。", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                Switch(checked = expL2b, onCheckedChange = { /* Android W^X 限制不开放 */ }, enabled = false)
                            }
                            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
                            OutlinedButton(
                                modifier = Modifier.fillMaxWidth(),
                                onClick = { confirmDestroyBackups = true },
                            ) { Text("立即销毁旧数据迁移备份") }
                        }
                    }
                    if (confirmDestroyBackups) {
                        AlertDialog(
                            onDismissRequest = { confirmDestroyBackups = false },
                            title = { Text("确认销毁旧数据备份？") },
                            text = { Text("将安全清理本地导出的历史迁移快照文件，且不可恢复；不会删除当前账号与下载任务。") },
                            confirmButton = {
                                TextButton(onClick = {
                                    confirmDestroyBackups = false
                                    scope.launch(Dispatchers.IO) {
                                        var removed = 0
                                        val dir = File(context.filesDir, "migration_snapshots")
                                        if (dir.isDirectory) {
                                            dir.listFiles()?.forEach { f ->
                                                if (f.isFile) {
                                                    runCatching { f.writeBytes(ByteArray(0)) }
                                                    if (f.delete()) removed++
                                                }
                                            }
                                        }
                                        lastExportedFile = null
                                        withContext(Dispatchers.Main) {
                                            statusBanner = if (removed > 0) "已安全销毁 $removed 份旧迁移备份" else "未发现可销毁的旧迁移备份"
                                        }
                                    }
                                }) { Text("确认销毁") }
                            },
                            dismissButton = {
                                TextButton(onClick = { confirmDestroyBackups = false }) { Text("取消") }
                            },
                        )
                    }
                }
                item(key = "bottom_pad") { Spacer(Modifier.height(16.dp)) }
            }
        }
    }
}

@Composable
private fun AuditMetric(label: String, value: String) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Text(value, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.onSurface)
        Text(label, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
