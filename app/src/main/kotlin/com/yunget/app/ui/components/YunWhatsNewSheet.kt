package com.yunget.app.ui.components

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Backup
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.Build
import androidx.compose.material.icons.outlined.ChevronRight
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.Memory
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Palette
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material.icons.outlined.SystemUpdate
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material3.BottomSheetDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

data class WhatsNewEntry(
    val icon: ImageVector,
    val title: String,
    val description: String,
    val onClick: (() -> Unit)? = null,
)

/**
 * 构建 2.8.15 完整更新条目列表（共 9 项，涵盖声明、赞赏直达、新引导与动效、设置收敛、
 * 20 项迁移准备、低打扰更新、TurboDL 0.6.3 引擎加固、多网盘故障修复与 YunUI 升级）。
 */
internal fun buildV2815WhatsNewItems(
    onDismiss: () -> Unit,
    onOpenSupport: () -> Unit,
    onOpenAbout: () -> Unit,
    onOpenMigrationCenter: () -> Unit,
): List<WhatsNewEntry> = listOf(
    WhatsNewEntry(
        icon = Icons.Outlined.Shield,
        title = "项目声明：正式拒绝 Claude 参与本项目",
        description = "云取与 TurboDL 双仓均已新增 CLAUDE.md、PR 贡献保证与附加条款，正式拒绝 Claude 参与代码贡献；项目由维护者与 DeepSeek、ChatGPT、Gemini 协作打磨。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.FavoriteBorder,
        title = "支持作者继续打磨应用",
        description = "如果云取对你有帮助，欢迎在赞赏页面支持维护，或前往 GitHub 点亮星标。",
        onClick = {
            onDismiss()
            onOpenSupport()
        },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Bolt,
        title = "全新 6 页图文引导、预测性返回与流畅动效",
        description = "大幅扩充首次引导页，用可视化卡片讲清 17+ 网盘、TurboDL 与本地加密；接入系统预测性返回手势与 M3E 波浪下载进度条，并修复狂点底部导航栏偶发卡在两页中间的 Bug。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Tune,
        title = "设置页收敛整合与全新「关于云取」",
        description = "设置项从 9 组收拢为 5 大清晰分类，查找更省心；新增独立「关于云取」与完整 AI 协作致谢，赞赏页下方新增双仓「求星标」一键入口。",
        onClick = {
            onDismiss()
            onOpenAbout()
        },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Backup,
        title = "大版本迁移准备中心（20 项升级保障）",
        description = "支持升级自检、历史任务核对、下载目录健康检测与一键修复、单任务本地文件重关联、严格排除 Cookie/Token 的 v2 本地快照导出与异常回滚、低空间保护及幂等跳过。",
        onClick = {
            onDismiss()
            onOpenMigrationCenter()
        },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Notifications,
        title = "低打扰更新控制与通道管理",
        description = "新增更新检查频率（每次启动 / 每天 / 每周 / 仅手动）、允许提醒时段（全天 / 白天 / 晚间）、跳过指定版本，以及测试版平滑退回正式版指引。",
        onClick = {
            onDismiss()
            onOpenMigrationCenter()
        },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Memory,
        title = "TurboDL v0.6.3 原生引擎加固与诊断升级",
        description = "C++20 四架构原生内核新增纯软 SHA-256 兜底、路径规范化防抛错与 td_last_error() 精准错误诊断；同步修复 Windows 提交任务 rc=6 异常并支持兜底引擎自动接管。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Build,
        title = "多网盘与客户端高频故障全面修复",
        description = "修复小飞机 Android 10 登录崩溃、坚果云 WebDAV 缺少 ETag 无法备份、迅雷 503 限流回退不足与 HTTP 400 过期直链自动刷新、夸克小文件游客降级及分享页多选底栏被导航栏遮挡。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.SystemUpdate,
        title = "APK 自动安装开关、YunUI 令牌与官网焕新",
        description = "新增「APK 下载完成自动唤起安装」可选开关（前台校验通过后触发）；修复自动识别剪贴板图标；双端与官网全面接入自研 YunUI 令牌并更新 2.8.15 实拍界面图。",
    ),
)

/**
 * 清爽无套娃卡片的底部「更新内容」弹窗（YunUI 统一设计规范）。
 * 顶部固定标题与版本号，中间独立滚动列表，仅可跳转条目带右侧箭头，底部单颗柔和圆角关闭按钮。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun YunWhatsNewSheet(
    versionName: String,
    versionCode: Int,
    onDismiss: () -> Unit,
    onOpenSupport: () -> Unit,
    onOpenAbout: () -> Unit,
    onOpenMigrationCenter: () -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val items = buildV2815WhatsNewItems(
        onDismiss = onDismiss,
        onOpenSupport = onOpenSupport,
        onOpenAbout = onOpenAbout,
        onOpenMigrationCenter = onOpenMigrationCenter,
    )

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        shape = RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp),
        containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
        dragHandle = { BottomSheetDefaults.DragHandle() },
    ) {
        YunWhatsNewSheetBody(
            versionName = versionName,
            versionCode = versionCode,
            items = items,
            onDismiss = onDismiss,
        )
    }
}

@Composable
internal fun YunWhatsNewSheetBody(
    versionName: String,
    versionCode: Int,
    items: List<WhatsNewEntry>,
    onDismiss: () -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .navigationBarsPadding()
            .padding(bottom = 16.dp),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 22.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = "更新内容",
                fontSize = 22.sp,
                fontWeight = FontWeight.Bold,
                color = MaterialTheme.colorScheme.onSurface,
            )
            Text(
                text = "v$versionName · $versionCode",
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        Spacer(Modifier.height(6.dp))
        HorizontalDivider(
            modifier = Modifier.padding(horizontal = 20.dp),
            color = MaterialTheme.colorScheme.outlineVariant,
        )

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f, fill = false)
                .verticalScroll(rememberScrollState()),
        ) {
            items.forEachIndexed { index, entry ->
                WhatsNewRow(entry)
                if (index < items.lastIndex) {
                    HorizontalDivider(
                        modifier = Modifier.padding(start = 56.dp, end = 20.dp),
                        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.65f),
                    )
                }
            }
        }

        HorizontalDivider(
            modifier = Modifier.padding(horizontal = 20.dp),
            color = MaterialTheme.colorScheme.outlineVariant,
        )
        Spacer(Modifier.height(8.dp))
        Text(
            text = "共 ${items.size} 项更新 · 上下滑动查看全部内容",
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 22.dp),
        )
        Spacer(Modifier.height(10.dp))
        Surface(
            onClick = onDismiss,
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp)
                .heightIn(min = 48.dp),
            shape = RoundedCornerShape(12.dp),
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
        ) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp),
                horizontalArrangement = Arrangement.Center,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = "关闭",
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Medium,
                    color = MaterialTheme.colorScheme.onSurface,
                )
            }
        }
    }
}

@Composable
private fun WhatsNewRow(entry: WhatsNewEntry) {
    val rowModifier = if (entry.onClick != null) {
        Modifier
            .fillMaxWidth()
            .clickable(onClick = entry.onClick)
            .padding(horizontal = 22.dp, vertical = 13.dp)
    } else {
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 22.dp, vertical = 13.dp)
    }
    Row(
        modifier = rowModifier,
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Icon(
            imageVector = entry.icon,
            contentDescription = null,
            modifier = Modifier.padding(top = 2.dp).size(22.dp),
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Text(
                text = entry.title,
                fontSize = 15.5.sp,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onSurface,
            )
            Text(
                text = entry.description,
                fontSize = 13.5.sp,
                lineHeight = 19.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (entry.onClick != null) {
            Icon(
                imageVector = Icons.Outlined.ChevronRight,
                contentDescription = null,
                modifier = Modifier.padding(top = 2.dp).size(20.dp),
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}
