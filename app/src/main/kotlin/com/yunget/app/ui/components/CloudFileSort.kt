package com.yunget.app.ui.components

import androidx.compose.foundation.layout.Box
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Sort
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import com.yunget.app.data.network.model.ShareFile
import com.yunget.app.data.prefs.SettingsRepository
import java.text.Collator
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone

/**
 * 网盘与分享文件列表的 6 向排序选项（目录始终置顶）。
 */
enum class CloudFileSortOption(val key: String, val label: String) {
    NAME_ASC("name_asc", "名称 · 正序"),
    NAME_DESC("name_desc", "名称 · 倒序"),
    SIZE_ASC("size_asc", "大小 · 正序"),
    SIZE_DESC("size_desc", "大小 · 倒序"),
    TIME_ASC("time_asc", "时间 · 正序"),
    TIME_DESC("time_desc", "时间 · 倒序");

    companion object {
        fun fromKey(key: String?): CloudFileSortOption =
            entries.firstOrNull { it.key == key } ?: NAME_ASC
    }
}

private val ISO_UTC_PATTERNS = listOf(
    "yyyy-MM-dd'T'HH:mm:ss.SSS'Z'",
    "yyyy-MM-dd'T'HH:mm:ss'Z'",
)

private val LOCAL_TIME_PATTERNS = listOf(
    "yyyy-MM-dd'T'HH:mm:ssXXX",
    "yyyy-MM-dd'T'HH:mm:ss",
    "yyyy-MM-dd HH:mm:ss",
    "yyyy-MM-dd HH:mm",
    "yyyy/MM/dd HH:mm:ss",
    "yyyy/MM/dd HH:mm",
    "yyyy-MM-dd",
)

/**
 * 解析网盘条目的 modifyTime 字段为毫秒时间戳；解析失败返回 0。
 * 兼容 Unix 秒/毫秒、ISO-8601（带 Z 或偏移）以及常见 `yyyy-MM-dd HH:mm(:ss)` 字符串。
 */
internal fun parseShareFileTimeMillis(raw: String): Long {
    val text = raw.trim()
    if (text.isEmpty() || text.equals("null", ignoreCase = true)) return 0L
    text.toLongOrNull()?.let { numeric ->
        if (numeric <= 0L) return 0L
        return if (numeric < 100_000_000_000L) numeric * 1000L else numeric
    }
    for (pattern in ISO_UTC_PATTERNS) {
        val parsed = runCatching {
            SimpleDateFormat(pattern, Locale.ROOT).apply {
                isLenient = false
                timeZone = TimeZone.getTimeZone("UTC")
            }.parse(text)?.time
        }.getOrNull()
        if (parsed != null) return parsed
    }
    for (pattern in LOCAL_TIME_PATTERNS) {
        val parsed = runCatching {
            SimpleDateFormat(pattern, Locale.ROOT).apply {
                isLenient = false
            }.parse(text)?.time
        }.getOrNull()
        if (parsed != null) return parsed
    }
    return 0L
}

/**
 * 对网盘/分享文件列表按指定方式排序：文件夹始终排在文件前面，再按名称/大小/时间排序。
 */
fun sortShareFiles(files: List<ShareFile>, option: CloudFileSortOption): List<ShareFile> {
    if (files.size <= 1) return files
    val collator = Collator.getInstance(Locale.CHINA).apply {
        strength = Collator.PRIMARY
    }
    val timeCache = if (option == CloudFileSortOption.TIME_ASC || option == CloudFileSortOption.TIME_DESC) {
        HashMap<String, Long>(files.size).apply {
            for (f in files) {
                if (f.modifyTime.isNotBlank() && !containsKey(f.modifyTime)) {
                    put(f.modifyTime, parseShareFileTimeMillis(f.modifyTime))
                }
            }
        }
    } else {
        emptyMap()
    }

    fun compareNames(a: ShareFile, b: ShareFile): Int {
        val c = collator.compare(a.fname, b.fname)
        if (c != 0) return c
        val ci = a.fname.compareTo(b.fname, ignoreCase = true)
        if (ci != 0) return ci
        return a.fid.compareTo(b.fid)
    }

    return files.sortedWith { a, b ->
        if (a.isdir != b.isdir) return@sortedWith if (a.isdir) -1 else 1
        val primary = when (option) {
            CloudFileSortOption.NAME_ASC -> compareNames(a, b)
            CloudFileSortOption.NAME_DESC -> compareNames(b, a)
            CloudFileSortOption.SIZE_ASC -> a.fsize.compareTo(b.fsize)
            CloudFileSortOption.SIZE_DESC -> b.fsize.compareTo(a.fsize)
            CloudFileSortOption.TIME_ASC -> {
                val ta = timeCache[a.modifyTime] ?: 0L
                val tb = timeCache[b.modifyTime] ?: 0L
                ta.compareTo(tb)
            }
            CloudFileSortOption.TIME_DESC -> {
                val ta = timeCache[a.modifyTime] ?: 0L
                val tb = timeCache[b.modifyTime] ?: 0L
                tb.compareTo(ta)
            }
        }
        if (primary != 0) primary else compareNames(a, b)
    }
}

/**
 * 读取并持久化全局云盘文件排序方式。
 */
@Composable
fun rememberCloudFileSortOption(): Pair<CloudFileSortOption, (CloudFileSortOption) -> Unit> {
    val context = LocalContext.current
    val settings = remember(context) { SettingsRepository(context) }
    var current by remember(settings) {
        mutableStateOf(CloudFileSortOption.fromKey(settings.cloudFileSortOption))
    }
    return current to { next ->
        current = next
        settings.cloudFileSortOption = next.key
    }
}

/**
 * 统一的 6 向排序下拉菜单按钮。
 */
@Composable
fun CloudSortMenuButton(
    current: CloudFileSortOption,
    onSelect: (CloudFileSortOption) -> Unit,
) {
    var expanded by remember { mutableStateOf(false) }
    Box {
        IconButton(onClick = { expanded = true }) {
            Icon(
                imageVector = Icons.Outlined.Sort,
                contentDescription = "排序：${current.label}",
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        DropdownMenu(
            expanded = expanded,
            onDismissRequest = { expanded = false },
        ) {
            CloudFileSortOption.entries.forEach { option ->
                val selected = option == current
                DropdownMenuItem(
                    text = {
                        Text(
                            text = option.label,
                            color = if (selected) {
                                MaterialTheme.colorScheme.primary
                            } else {
                                MaterialTheme.colorScheme.onSurface
                            },
                        )
                    },
                    trailingIcon = if (selected) {
                        {
                            Icon(
                                imageVector = Icons.Outlined.Check,
                                contentDescription = "已选",
                                tint = MaterialTheme.colorScheme.primary,
                            )
                        }
                    } else null,
                    onClick = {
                        expanded = false
                        onSelect(option)
                    },
                )
            }
        }
    }
}
