package com.yunget.app.ui.components

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Android
import androidx.compose.material.icons.outlined.Apps
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.FolderZip
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.outlined.InsertDriveFile
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material.icons.outlined.MusicNote
import androidx.compose.material.icons.outlined.PictureAsPdf
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import java.util.Locale

enum class FileVisualKind {
    FOLDER,
    VIDEO,
    AUDIO,
    IMAGE,
    ARCHIVE,
    ANDROID_APP,
    DESKTOP_APP,
    PDF,
    DOCUMENT,
    CODE,
    TORRENT,
    OTHER,
}

data class FileTypeVisual(
    val kind: FileVisualKind,
    val icon: ImageVector,
    val lightBg: Color,
    val lightFg: Color,
    val darkBg: Color,
    val darkFg: Color,
)

/** 按文件名扩展名分类，用于统一生成带语义色彩的文件类型图标（响应 GitHub Issue #23）。 */
object FileTypeIcons {
    private val videoExts = setOf("mp4", "mkv", "avi", "mov", "webm", "flv", "ts", "m4v", "m4s", "wmv", "rmvb", "3gp", "m3u8", "mpd")
    private val audioExts = setOf("mp3", "flac", "wav", "aac", "m4a", "ogg", "opus", "wma", "ape", "alac", "amr")
    private val imageExts = setOf("jpg", "jpeg", "png", "webp", "gif", "bmp", "svg", "heic", "heif", "avif", "ico", "psd", "raw")
    private val archiveExts = setOf("zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz", "zst", "iso", "cab", "jar")
    private val androidAppExts = setOf("apk", "apks", "xapk", "aab", "apkm")
    private val desktopAppExts = setOf("exe", "msi", "dmg", "pkg", "deb", "rpm", "appimage", "msix")
    private val documentExts = setOf("doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "rtf", "csv", "epub", "mobi", "azw3", "wps")
    private val codeExts = setOf("kt", "kts", "java", "py", "go", "js", "mjs", "cjs", "ts", "tsx", "jsx", "json", "xml", "yaml", "yml", "toml", "html", "htm", "css", "scss", "c", "cc", "cpp", "h", "hpp", "rs", "sh", "ps1", "bat", "sql", "gradle", "properties")
    private val torrentExts = setOf("torrent", "metalink", "meta4", "nzb")

    fun kindOf(fileName: String, isDir: Boolean = false): FileVisualKind {
        if (isDir) return FileVisualKind.FOLDER
        val clean = fileName.trim().substringAfterLast('/').substringAfterLast('\\')
        val dot = clean.lastIndexOf('.')
        if (dot <= 0 || dot == clean.lastIndex) return FileVisualKind.OTHER
        val ext = clean.substring(dot + 1).lowercase(Locale.ROOT)
        return when (ext) {
            in videoExts -> FileVisualKind.VIDEO
            in audioExts -> FileVisualKind.AUDIO
            in imageExts -> FileVisualKind.IMAGE
            in archiveExts -> FileVisualKind.ARCHIVE
            in androidAppExts -> FileVisualKind.ANDROID_APP
            in desktopAppExts -> FileVisualKind.DESKTOP_APP
            "pdf" -> FileVisualKind.PDF
            in documentExts -> FileVisualKind.DOCUMENT
            in codeExts -> FileVisualKind.CODE
            in torrentExts -> FileVisualKind.TORRENT
            else -> FileVisualKind.OTHER
        }
    }

    fun visualFor(fileName: String, isDir: Boolean = false): FileTypeVisual = when (kindOf(fileName, isDir)) {
        FileVisualKind.FOLDER -> FileTypeVisual(
            kind = FileVisualKind.FOLDER,
            icon = Icons.Outlined.Folder,
            lightBg = Color(0xFFFEF3C7),
            lightFg = Color(0xFFB45309),
            darkBg = Color(0xFF452C07),
            darkFg = Color(0xFFFBBF24),
        )
        FileVisualKind.VIDEO -> FileTypeVisual(
            kind = FileVisualKind.VIDEO,
            icon = Icons.Outlined.Movie,
            lightBg = Color(0xFFFFE4E6),
            lightFg = Color(0xFFBE123C),
            darkBg = Color(0xFF4C0F1D),
            darkFg = Color(0xFFFB7185),
        )
        FileVisualKind.AUDIO -> FileTypeVisual(
            kind = FileVisualKind.AUDIO,
            icon = Icons.Outlined.MusicNote,
            lightBg = Color(0xFFF3E8FF),
            lightFg = Color(0xFF7E22CE),
            darkBg = Color(0xFF34144F),
            darkFg = Color(0xFFC084FC),
        )
        FileVisualKind.IMAGE -> FileTypeVisual(
            kind = FileVisualKind.IMAGE,
            icon = Icons.Outlined.Image,
            lightBg = Color(0xFFD1FAE5),
            lightFg = Color(0xFF047857),
            darkBg = Color(0xFF0B3A2C),
            darkFg = Color(0xFF34D399),
        )
        FileVisualKind.ARCHIVE -> FileTypeVisual(
            kind = FileVisualKind.ARCHIVE,
            icon = Icons.Outlined.FolderZip,
            lightBg = Color(0xFFFFEDD5),
            lightFg = Color(0xFFC2410C),
            darkBg = Color(0xFF4A2008),
            darkFg = Color(0xFFFB923C),
        )
        FileVisualKind.ANDROID_APP -> FileTypeVisual(
            kind = FileVisualKind.ANDROID_APP,
            icon = Icons.Outlined.Android,
            lightBg = Color(0xFFDCFCE7),
            lightFg = Color(0xFF15803D),
            darkBg = Color(0xFF0E3A1E),
            darkFg = Color(0xFF4ADE80),
        )
        FileVisualKind.DESKTOP_APP -> FileTypeVisual(
            kind = FileVisualKind.DESKTOP_APP,
            icon = Icons.Outlined.Apps,
            lightBg = Color(0xFFCCFBF1),
            lightFg = Color(0xFF0F766E),
            darkBg = Color(0xFF0C3836),
            darkFg = Color(0xFF2DD4BF),
        )
        FileVisualKind.PDF -> FileTypeVisual(
            kind = FileVisualKind.PDF,
            icon = Icons.Outlined.PictureAsPdf,
            lightBg = Color(0xFFFEE2E2),
            lightFg = Color(0xFFB91C1C),
            darkBg = Color(0xFF471212),
            darkFg = Color(0xFFF87171),
        )
        FileVisualKind.DOCUMENT -> FileTypeVisual(
            kind = FileVisualKind.DOCUMENT,
            icon = Icons.Outlined.Description,
            lightBg = Color(0xFFDBEAFE),
            lightFg = Color(0xFF1D4ED8),
            darkBg = Color(0xFF12284D),
            darkFg = Color(0xFF60A5FA),
        )
        FileVisualKind.CODE -> FileTypeVisual(
            kind = FileVisualKind.CODE,
            icon = Icons.Outlined.Code,
            lightBg = Color(0xFFE0E7FF),
            lightFg = Color(0xFF4338CA),
            darkBg = Color(0xFF1E1E4F),
            darkFg = Color(0xFF818CF8),
        )
        FileVisualKind.TORRENT -> FileTypeVisual(
            kind = FileVisualKind.TORRENT,
            icon = Icons.Outlined.Link,
            lightBg = Color(0xFFCFFAFE),
            lightFg = Color(0xFF0E7490),
            darkBg = Color(0xFF0A3442),
            darkFg = Color(0xFF22D3EE),
        )
        FileVisualKind.OTHER -> FileTypeVisual(
            kind = FileVisualKind.OTHER,
            icon = Icons.Outlined.InsertDriveFile,
            lightBg = Color.Unspecified,
            lightFg = Color.Unspecified,
            darkBg = Color.Unspecified,
            darkFg = Color.Unspecified,
        )
    }
}

@Composable
fun FileTypeIconBadge(
    fileName: String,
    isDir: Boolean = false,
    size: Dp = 40.dp,
    iconSize: Dp = 20.dp,
    shape: Shape = RoundedCornerShape(14.dp),
    modifier: Modifier = Modifier,
) {
    val visual = FileTypeIcons.visualFor(fileName, isDir)
    val dark = MaterialTheme.colorScheme.background.luminance() < 0.5f
    val containerColor = when {
        visual.kind == FileVisualKind.OTHER -> MaterialTheme.colorScheme.surfaceContainerHighest
        dark -> visual.darkBg
        else -> visual.lightBg
    }
    val contentColor = when {
        visual.kind == FileVisualKind.OTHER -> MaterialTheme.colorScheme.onSurfaceVariant
        dark -> visual.darkFg
        else -> visual.lightFg
    }
    Surface(
        modifier = modifier.size(size),
        shape = shape,
        color = containerColor,
    ) {
        Box(contentAlignment = Alignment.Center) {
            Icon(
                imageVector = visual.icon,
                contentDescription = null,
                modifier = Modifier.size(iconSize),
                tint = contentColor,
            )
        }
    }
}
