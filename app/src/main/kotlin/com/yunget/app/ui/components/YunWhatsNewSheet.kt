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
 * 构建 2.8.17 完整更新条目列表（覆盖项目声明、赞赏直达、TurboDL v0.7.1 跨代内核大升级、
 * 极速收尾与崩溃低重传、4 连接满槽并发与高并发零多余回源、JVM 桥接零空闲池瘦身及统计/公告缓存优化）。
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
        icon = Icons.Outlined.Bolt,
        title = "TurboDL v0.7.1 跨代引擎大升级：单路提速至 4.5×、CPU 降 76%",
        description = "重写零分配异步写盘通道、乒乓双缓冲内联回收与唤醒合并，同步放开内核 TCP 接收窗自适应；实测单连接最高突破 1.16 GiB/s，高并发吞吐最高提升 3.5×，全面反超主流命令行下载器。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Memory,
        title = "高并发内存直降 9×~30×，收尾提速 32× 且多余回源归零",
        description = "引入原生 uint64 XXH64 块摘要、分层缓冲预算与背压感知尾段调度：64~256 并发峰值内存由 146~194 MiB 压降至 8~18 MiB；跳过无校验请求的冗余全盘复读，95%→完成提速 32×，高并发多余回源流量降至 0%。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Tune,
        title = "修复 4 连接仅跑 3 连接问题，崩溃续传重传直降 6.3×",
        description = "连接完成即刻释放并发槽位并按总槽位公平切分首波分片，4 线程稳跑 4/4 满并发；加密检查点频率并新增预分配，95% 强杀续传重传由 16.50 MiB 降至 2.62 MiB；同步修复 416、源端修复后重试与局部 0.50 MiB 精准修复。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Build,
        title = "Android JVM 桥接零空闲池与匿名统计/公告请求减负",
        description = "同步升级至 TurboDL SDK 0.7.1，原生下载路径不再初始化旧版 OkHttp 线程池；双端匿名统计改为 60 秒批量防抖上报并本地缓存公告，大幅降低后台网络唤醒与社区服务负载。",
        onClick = {
            onDismiss()
            onOpenAbout()
        },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.SystemUpdate,
        title = "桌面端任务队列 O(1) 索引与持久化写入合并",
        description = "Windows 端任务事件匹配升级为常数级索引、拦截过期换链竞态并合并轮询进度落盘，大批量任务场景更流畅省盘；同步延续低打扰更新与迁移快照能力。",
        onClick = {
            onDismiss()
            onOpenMigrationCenter()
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
