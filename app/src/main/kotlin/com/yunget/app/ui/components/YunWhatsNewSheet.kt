package com.yunget.app.ui.components

import android.content.Context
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
import androidx.compose.material.icons.outlined.AccountCircle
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
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

data class WhatsNewEntry(
    val icon: ImageVector,
    val title: String,
    val description: String,
    val onClick: (() -> Unit)? = null,
)

private fun mapWhatsNewIcon(name: String): ImageVector = when (name) {
    "heart" -> Icons.Outlined.FavoriteBorder
    "bolt" -> Icons.Outlined.Bolt
    "tune" -> Icons.Outlined.Tune
    "palette" -> Icons.Outlined.Palette
    "update" -> Icons.Outlined.SystemUpdate
    "account" -> Icons.Outlined.AccountCircle
    "backup" -> Icons.Outlined.Backup
    "shield" -> Icons.Outlined.Shield
    "memory" -> Icons.Outlined.Memory
    "notifications" -> Icons.Outlined.Notifications
    else -> Icons.Outlined.Build
}

internal fun parseWhatsNewItemsFromJson(
    rawJson: String,
    onDismiss: () -> Unit,
    onOpenSupport: () -> Unit,
    onOpenAbout: () -> Unit,
    onOpenMigrationCenter: () -> Unit,
    onStartTour: ((String) -> Unit)? = null,
): List<WhatsNewEntry> {
    val root = JSONObject(rawJson)
    val arr = root.optJSONArray("items") ?: return emptyList()
    val out = ArrayList<WhatsNewEntry>(arr.length())
    for (i in 0 until arr.length()) {
        val obj = arr.optJSONObject(i) ?: continue
        val platforms = obj.optJSONArray("platforms")
        if (platforms != null && platforms.length() > 0) {
            var matchAndroid = false
            for (p in 0 until platforms.length()) {
                if (platforms.optString(p) == "android") {
                    matchAndroid = true
                    break
                }
            }
            if (!matchAndroid) continue
        }
        val title = obj.optString("title").trim()
        val desc = obj.optString("description").trim()
        if (title.isEmpty()) continue
        val tourId = obj.optString("tourId").trim()
        val action: (() -> Unit)? = when {
            tourId.isNotEmpty() && onStartTour != null -> ({ onDismiss(); onStartTour(tourId) })
            obj.optString("action") == "support" -> ({ onDismiss(); onOpenSupport() })
            obj.optString("action") == "about" -> ({ onDismiss(); onOpenAbout() })
            obj.optString("action") == "migration" -> ({ onDismiss(); onOpenMigrationCenter() })
            else -> null
        }
        out.add(
            WhatsNewEntry(
                icon = mapWhatsNewIcon(obj.optString("icon")),
                title = title,
                description = desc,
                onClick = action,
            )
        )
    }
    return out
}

internal fun loadWhatsNewItemsFromAssets(
    context: Context?,
    onDismiss: () -> Unit,
    onOpenSupport: () -> Unit,
    onOpenAbout: () -> Unit,
    onOpenMigrationCenter: () -> Unit,
    onStartTour: ((String) -> Unit)? = null,
): List<WhatsNewEntry> {
    if (context != null) {
        val parsed = runCatching {
            context.assets.open("whatsnew.json").bufferedReader(Charsets.UTF_8).use { it.readText() }
        }.mapCatching { raw ->
            parseWhatsNewItemsFromJson(
                rawJson = raw,
                onDismiss = onDismiss,
                onOpenSupport = onOpenSupport,
                onOpenAbout = onOpenAbout,
                onOpenMigrationCenter = onOpenMigrationCenter,
                onStartTour = onStartTour,
            )
        }.getOrNull()
        if (!parsed.isNullOrEmpty()) return parsed
    }
    return buildV2815WhatsNewItems(
        onDismiss = onDismiss,
        onOpenSupport = onOpenSupport,
        onOpenAbout = onOpenAbout,
        onOpenMigrationCenter = onOpenMigrationCenter,
    )
}

internal fun buildV2815WhatsNewItems(
    onDismiss: () -> Unit,
    onOpenSupport: () -> Unit,
    onOpenAbout: () -> Unit,
    onOpenMigrationCenter: () -> Unit,
): List<WhatsNewEntry> = listOf(
    WhatsNewEntry(
        icon = Icons.Outlined.FavoriteBorder,
        title = "支持作者继续打磨云取",
        description = "如果云取对你有帮助，欢迎在赞赏页面支持维护，或前往 GitHub 点亮星标。",
        onClick = {
            onDismiss()
            onOpenSupport()
        },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Bolt,
        title = "TurboDL 0.8.3-beta.1 原生引擎：满并发直跑与尾段恢复",
        description = "修复高并发（64~512 路）连接数跑不满与吞吐回退；关闭慢启动和自适应后，HTTPS 下载严格按任务允许的连接数分配首轮分片；改进分片对齐与慢连接尾段接管。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Palette,
        title = "正式接入 YunUI 0.7.0 与自定义外观能力",
        description = "多套内置皮肤与纯中性高对比色板；开放自定义主题 JSON 导入/导出与首页 RenderIR 卡片布局。",
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.SystemUpdate,
        title = "根治 GitHub 每小时 60 次匿名配额耗尽",
        description = "检查更新改为镜像与 releases.atom 零配额并行比对；全面接入 ETag 304 缓存并支持设置个人 GitHub Token；支持一键下载源码包。",
        onClick = {
            onDismiss()
            onOpenMigrationCenter()
        },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Shield,
        title = "关于页焕新与界面减负",
        description = "实时同步 GitHub 贡献者头像与可搜索离线开源许可浏览器；精简多余提示，支持「显示设置说明」开关。",
        onClick = {
            onDismiss()
            onOpenAbout()
        },
    ),
)

/**
 * 清爽无套娃卡片的底部「更新内容」弹窗（YunUI 统一设计规范）。
 * 优先直接读取全端共享的 assets/whatsnew.json（源自根目录 changelog/whatsnew.json），避免多端漏改。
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
    onStartTour: ((String) -> Unit)? = null,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val context = LocalContext.current
    val items = remember(context) {
        loadWhatsNewItemsFromAssets(
            context = context,
            onDismiss = onDismiss,
            onOpenSupport = onOpenSupport,
            onOpenAbout = onOpenAbout,
            onOpenMigrationCenter = onOpenMigrationCenter,
            onStartTour = onStartTour,
        )
    }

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
                onStartPluginTour = if (onStartTour != null) {
                    {
                        onDismiss()
                        onStartTour("tour_v3_plugins")
                    }
                } else null,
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
    onStartPluginTour: (() -> Unit)? = null,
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
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (onStartPluginTour != null) {
                Surface(
                    onClick = onStartPluginTour,
                    modifier = Modifier
                        .weight(1.4f)
                        .heightIn(min = 48.dp),
                    shape = RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.primary,
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp, horizontal = 12.dp),
                        horizontalArrangement = Arrangement.Center,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = "开始 3.0 装插件引导 →",
                            fontSize = 14.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.onPrimary,
                        )
                    }
                }
            }
            Surface(
                onClick = onDismiss,
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = 48.dp),
                shape = RoundedCornerShape(12.dp),
                color = MaterialTheme.colorScheme.surfaceContainerHigh,
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp, horizontal = 12.dp),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = if (onStartPluginTour != null) "跳过 / 关闭" else "关闭",
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        color = MaterialTheme.colorScheme.onSurface,
                    )
                }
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
