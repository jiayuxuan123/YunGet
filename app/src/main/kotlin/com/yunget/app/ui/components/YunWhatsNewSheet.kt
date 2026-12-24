package com.yunget.app.ui.components

import com.yunget.app.ui.ModalSnackbarBox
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
 * 构建 2.8.18 完整更新条目列表（覆盖项目声明、赞赏直达、TurboDL v0.8.0 原生内核升级、
 * PR #26 社区贡献合入、双扩展名与外部打开方式修复、Android 16/17 流体云与百分比进度、
 * WebDAV 加密记忆与自选同步、收藏夹二次编辑、电池弹窗不再提示及迅雷/夸克自动换链修复）。
 */
internal fun buildV2815WhatsNewItems(
    onDismiss: () -> Unit,
    onOpenSupport: () -> Unit,
    onOpenAbout: () -> Unit,
    onOpenMigrationCenter: () -> Unit,
): List<WhatsNewEntry> = listOf(
    WhatsNewEntry(
        icon = Icons.Outlined.Bolt,
        title = "TurboDL v0.8.2-beta.3：修复 512 路夸克下载退化",
        description = "真实夸克 34 MiB 文件 512 连接实测定位到两个回归：旧预算把实际并发压到 409，且大并发正常排队连接被误判卡死而反复重连。新版修正连接缓冲预算与误重连门槛，追平 v0.7.1 的 12 秒级完成速度，并保留慢尾回收。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Shield,
        title = "关于页补齐贡献者、AGPL-3.0 与第三方组件许可",
        description = "双端关于页新增维护者、社区贡献者 @zihu12 等、上游 CYQawa/YunX 致谢，提供 AGPL-3.0 全文、NOTICE 与 CLAUDE.md 入口，并列明 TurboDL、Android/Kotlin、Go/MyGo、libcurl、libtorrent、FFmpeg、LibreSSL、nghttp2/3、ngtcp2、Boost、pugixml 等许可归属。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Tune,
        title = "修复抽屉与弹窗里的提示被遮挡、content:// 文件失效检查",
        description = "为任务详情、迅雷账号、下载引擎、外置网盘、插件编辑/市场/列表与更新内容抽屉补挂顶层提示宿主，提示不再弹到主页面被子窗口挡住；打开已保存文件前先检查 content:// URI 是否仍可读取，文件管理器删除后立即提示文件不存在。",
    ),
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
        title = "引擎升级至 TurboDL v0.8.2-beta.3",
        description = "双端原生内核与 SDK 同步升级至 TurboDL v0.8.2-beta.3：修复高并发慢连接长尾、空响应占用、已知大小首轮发现、任务限速令牌与 512 路夸克误重连；完整原生回归 140 项全部通过。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Build,
        title = "修复 .7z.zip 双扩展名、打开方式缺失与移动网盘误下网页",
        description = "精准按后缀映射 MediaStore MIME 类型，根治夸克等网盘下载 .7z/.rar/.mkv 出现双扩展名的问题；修复 Android 16/17 视频等文件「打开方式缺失」并在详情页与预览页新增「用其他应用打开」；补全移动网盘分享识别并拦截网盘分享页被误当直链下载。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Notifications,
        title = "适配 Android 16/17 流体云实时通知、百分比开关与电池弹窗不再提示",
        description = "升级静音高优先级实况通知渠道并接入系统 Promoted Live Updates（ProgressStyle + 胶囊短文本），修复一加/OPPO 等 Android 17 流体云不生效；新增「通知栏显示百分比进度」开关；「保持后台下载」电池弹窗新增「不再提示」记忆。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Backup,
        title = "WebDAV 加密记住口令与自选同步、收藏夹二次编辑",
        description = "WebDAV 同步支持本机硬件加密记住应用密码与备份口令，支持自选同步「网盘账号 / 收藏与主页快捷方式 / 下载设置」并增强服务端兼容；收藏夹支持直接编辑名称、链接、提取码与分类。",
        onClick = {
            onDismiss()
            onOpenMigrationCenter()
        },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Tune,
        title = "合入 PR #26、修复磁盘错误误分类与迅雷/夸克自动换链",
        description = "合入社区贡献 PR #26（感谢 @zihu12）修复桌面端删空最后一条任务重启复活；修复本地磁盘/目录写入失败被误归类为源端错误的问题；双端统一迅雷 HTTP 400/401 与夸克 HTTP 412 自动换链续传，优化天翼等外置网页登录缩放。",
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
        ModalSnackbarBox {
        YunWhatsNewSheetBody(
            versionName = versionName,
            versionCode = versionCode,
            items = items,
            onDismiss = onDismiss,
        )

        }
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
