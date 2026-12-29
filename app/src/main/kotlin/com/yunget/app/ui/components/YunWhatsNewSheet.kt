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
    onOpenPlugins: (() -> Unit)? = null,
    onOpenCollections: (() -> Unit)? = null,
    onOpenEngine: (() -> Unit)? = null,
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
        val actionKey = obj.optString("action").trim()
        val action: (() -> Unit)? = when {
            tourId.isNotEmpty() && onStartTour != null -> ({ onDismiss(); onStartTour(tourId) })
            actionKey == "support" -> ({ onDismiss(); onOpenSupport() })
            actionKey == "about" -> ({ onDismiss(); onOpenAbout() })
            actionKey == "migration" -> ({ onDismiss(); onOpenMigrationCenter() })
            actionKey == "plugins" && onOpenPlugins != null -> ({ onDismiss(); onOpenPlugins() })
            actionKey == "collections" && onOpenCollections != null -> ({ onDismiss(); onOpenCollections() })
            actionKey == "engine" && onOpenEngine != null -> ({ onDismiss(); onOpenEngine() })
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
    onOpenPlugins: (() -> Unit)? = null,
    onOpenCollections: (() -> Unit)? = null,
    onOpenEngine: (() -> Unit)? = null,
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
                onOpenPlugins = onOpenPlugins,
                onOpenCollections = onOpenCollections,
                onOpenEngine = onOpenEngine,
            )
        }.getOrNull()
        if (!parsed.isNullOrEmpty()) return parsed
    }
    return buildV3WhatsNewItems(
        onDismiss = onDismiss,
        onOpenSupport = onOpenSupport,
        onOpenAbout = onOpenAbout,
        onOpenMigrationCenter = onOpenMigrationCenter,
        onOpenPlugins = onOpenPlugins,
        onOpenCollections = onOpenCollections,
    )
}

internal fun buildV3WhatsNewItems(
    onDismiss: () -> Unit,
    onOpenSupport: () -> Unit,
    onOpenAbout: () -> Unit,
    onOpenMigrationCenter: () -> Unit,
    onOpenPlugins: (() -> Unit)? = null,
    onOpenCollections: (() -> Unit)? = null,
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
        icon = Icons.Outlined.Tune,
        title = "云取 3.0 插件化架构与国内 CF 镜像源",
        description = "全部官方网盘解耦为跨端 JS 插件（ABI v2），支持按插件逐项授权、独立加密账号隔离仓与 .ygpack 签名整合包一键安装；国内优先走 Cloudflare Edge 镜像并本地 Ed25519 + SHA-256 验签。",
        onClick = onOpenPlugins?.let { open -> { onDismiss(); open() } },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Bolt,
        title = "混合批量一次确认 + 云取清单与检查补齐",
        description = "多条混排链接自动配对提取码、去重并评估磁盘空间；云取清单支持授权目录索引、一键检查补齐与按条件定期追更。",
        onClick = onOpenCollections?.let { open -> { onDismiss(); open() } },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Memory,
        title = "TurboDL 0.8.3 正式版原生引擎",
        description = "高并发下载满路直跑、分片对齐与尾段恢复升级，并与插件运行时硬解耦，插件异常不影响正在进行的大文件下载。",
        onClick = {
            onDismiss()
            onOpenMigrationCenter()
        },
    ),
    WhatsNewEntry(
        icon = Icons.Outlined.Shield,
        title = "设置全局搜索、跨设备配对与交互引导",
        description = "支持关键词与拼音首字母直达设置项、局域网 6 位配对码推送与回执取回，以及可跳过的实景聚光灯引导。",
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
    onOpenPlugins: (() -> Unit)? = null,
    onOpenCollections: (() -> Unit)? = null,
    onOpenEngine: (() -> Unit)? = null,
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
            onOpenPlugins = onOpenPlugins,
            onOpenCollections = onOpenCollections,
            onOpenEngine = onOpenEngine,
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
