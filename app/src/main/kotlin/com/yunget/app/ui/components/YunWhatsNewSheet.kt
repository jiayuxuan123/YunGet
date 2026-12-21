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
 * 构建 2.8.16 完整更新条目列表（覆盖项目声明、赞赏直达、YunUI 0.7.0 视觉重塑与全域动效、
 * TurboDL 0.6.4 尾段防掉速与存储减重、内存与缓存瘦身、混合多链接预检、3.11× 更小差分包及 9 项真机/网盘修复）。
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
        description = "云取与 TurboDL 双仓均坚持 CLAUDE.md、PR 贡献保证与附加条款，明确拒绝 Claude 参与开发与贡献；项目由维护者与 DeepSeek、ChatGPT、Gemini 协作打磨。",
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
        icon = Icons.Outlined.Palette,
        title = "YunUI 0.7.0 双端视觉焕新：告别 MD3 灰蓝雾与底部大胶囊",
        description = "浅色采用纯中性浅灰底托起无框纯白卡片，深色采用极净炭黑底与清晰抬升层级，全面提升主/次按钮对比度；现代模式底部导航栏去除厚重药丸底，同步补齐设置页缺失图标并消除标题孤字折行。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Bolt,
        title = "全应用统一弹簧转场与 Android 14+ 预测性返回",
        description = "引入统一 YunSubpageOverlay 无过冲弹簧容器，将引擎切换、引擎高级参数、插件管理/市场、社区、外置插件、分享详情与全部 11 个网盘登录页一次性迁入，彻底告别“只有新页面有动效、老页面硬切”。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Memory,
        title = "TurboDL v0.6.4 全面升级：修复 60%~70% 尾段掉速、WAL 缩小 6.1 倍",
        description = "修复高并发任务后半程线程衰减导致掉速的问题（实测 32 线程锁稳至 80%+）；新增共享 4 MiB Slab 缓冲池、跨任务 CURL 句柄复用、写入队列背压与 SQLite WAL 自动截断，同时动态同步应用内引擎版本号。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Tune,
        title = "2.9 前瞻：混合多链接智能识别去重与双端内存/磁盘瘦身",
        description = "粘贴包含夸克、百度、139、GitHub 等多段杂糅文本时自动分类去重并按行绑定提取码不串码；Android 远程图改为 24 MiB 字节上限 LRU 并启动异步清理过期缓存；Windows 新增脏检测防抖写盘。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Build,
        title = "6 项真机高频问题与 3 项网盘解析故障集中根治",
        description = "彻底修复 Android 检查更新点击无反应（Snackbar 队列死锁）、升级迁移页顶部灰条与标题折行、左右滑动卡半页、Windows 启动期手动查更被吞、115 我的网盘 403、移动云盘 c139 误下网页及 PC 夸克失败残留临时目录。",
        onClick = {
            onDismiss()
            onOpenMigrationCenter()
        },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.SystemUpdate,
        title = "YGDP 增量差分引擎升级：Windows 差分更新包缩小 3.11 倍",
        description = "YGDP v1 差分锚点步长升级为 128B 并启用 OP_DIFF 增量编码，实测 Windows 更新包体积再降 67.9%，兼容三端现有客户端无缝校验升级。",
        onClick = {
            onDismiss()
            onOpenAbout()
        },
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
