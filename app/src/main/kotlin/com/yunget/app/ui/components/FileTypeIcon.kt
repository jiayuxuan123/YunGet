package com.yunget.app.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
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
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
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

/** 按文件名扩展名分类，用于生成与桌面端一致的折角文档（带底部扩展名色标）/ 双层文件夹图标。 */
object FileTypeIcons {
    private val videoExts = setOf("mp4", "mkv", "avi", "mov", "webm", "flv", "ts", "m4v", "m4s", "wmv", "rmvb", "3gp", "m3u8", "mpd")
    private val audioExts = setOf("mp3", "flac", "wav", "aac", "m4a", "ogg", "opus", "wma", "ape", "alac", "amr")
    private val imageExts = setOf("jpg", "jpeg", "png", "webp", "gif", "bmp", "svg", "heic", "heif", "avif", "ico", "psd", "raw")
    private val archiveExts = setOf("zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz", "zst", "iso", "cab", "jar")
    private val diskImageExts = setOf("iso", "img", "dmg")
    private val androidAppExts = setOf("apk", "apks", "xapk", "aab", "apkm")
    private val desktopAppExts = setOf("exe", "msi", "dmg", "pkg", "deb", "rpm", "appimage", "msix")
    private val documentExts = setOf("doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "markdown", "rtf", "csv", "epub", "mobi", "azw3", "wps")
    private val codeExts = setOf("kt", "kts", "java", "py", "go", "js", "mjs", "cjs", "ts", "tsx", "jsx", "json", "xml", "yaml", "yml", "toml", "html", "htm", "css", "scss", "c", "cc", "cpp", "h", "hpp", "rs", "sh", "ps1", "bat", "sql", "gradle", "properties")
    private val torrentExts = setOf("torrent", "metalink", "meta4", "nzb")

    private fun extLower(fileName: String): String {
        val clean = fileName.trim().substringAfterLast('/').substringAfterLast('\\')
        val dot = clean.lastIndexOf('.')
        if (dot <= 0 || dot == clean.lastIndex) return ""
        return clean.substring(dot + 1).lowercase(Locale.ROOT)
    }

    fun extensionTag(fileName: String): String {
        val ext = extLower(fileName)
        return when (ext) {
            "" -> "FILE"
            "jpeg" -> "JPG"
            "markdown" -> "MD"
            "torrent" -> "BT"
            "metalink", "meta4" -> "META"
            "appimage" -> "APP"
            "properties" -> "CFG"
            else -> ext.filter { it in 'a'..'z' || it in '0'..'9' }
                .take(4)
                .uppercase(Locale.ROOT)
                .ifEmpty { "FILE" }
        }
    }

    fun kindOf(fileName: String, isDir: Boolean = false): FileVisualKind {
        if (isDir) return FileVisualKind.FOLDER
        val ext = extLower(fileName)
        if (ext.isEmpty()) return FileVisualKind.OTHER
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

    fun tagColorFor(fileName: String, dark: Boolean): Color {
        val ext = extLower(fileName)
        if (ext in diskImageExts) {
            return if (dark) Color(0xFF5376AA) else Color(0xFF3B5B8A)
        }
        return when (kindOf(fileName, isDir = false)) {
            FileVisualKind.VIDEO -> if (dark) Color(0xFFCF4D6B) else Color(0xFFBE3455)
            FileVisualKind.AUDIO -> if (dark) Color(0xFF8661C2) else Color(0xFF6D46A8)
            FileVisualKind.IMAGE -> if (dark) Color(0xFF2B9480) else Color(0xFF1B7A68)
            FileVisualKind.ARCHIVE -> if (dark) Color(0xFFC96F30) else Color(0xFFB4581B)
            FileVisualKind.ANDROID_APP -> if (dark) Color(0xFF38965F) else Color(0xFF287D4B)
            FileVisualKind.DESKTOP_APP -> if (dark) Color(0xFF328596) else Color(0xFF1F6B7A)
            FileVisualKind.PDF -> if (dark) Color(0xFFCF4848) else Color(0xFFB92E2E)
            FileVisualKind.DOCUMENT -> if (dark) Color(0xFF467BC7) else Color(0xFF295DA8)
            FileVisualKind.CODE -> if (dark) Color(0xFF6370C2) else Color(0xFF4854A3)
            FileVisualKind.TORRENT -> if (dark) Color(0xFF338FA8) else Color(0xFF1E738A)
            FileVisualKind.FOLDER -> if (dark) Color(0xFFC79238) else Color(0xFFD49535)
            FileVisualKind.OTHER -> if (dark) Color(0xFF697A94) else Color(0xFF56657A)
        }
    }

    fun visualFor(fileName: String, isDir: Boolean = false): FileTypeVisual = when (kindOf(fileName, isDir)) {
        FileVisualKind.FOLDER -> FileTypeVisual(
            kind = FileVisualKind.FOLDER,
            icon = Icons.Outlined.Folder,
            lightBg = Color(0xFFF2C05C),
            lightFg = Color(0xFFD49535),
            darkBg = Color(0xFFC79238),
            darkFg = Color(0xFF9E6E24),
        )
        FileVisualKind.VIDEO -> FileTypeVisual(
            kind = FileVisualKind.VIDEO,
            icon = Icons.Outlined.Movie,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFFBE3455),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFFCF4D6B),
        )
        FileVisualKind.AUDIO -> FileTypeVisual(
            kind = FileVisualKind.AUDIO,
            icon = Icons.Outlined.MusicNote,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFF6D46A8),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFF8661C2),
        )
        FileVisualKind.IMAGE -> FileTypeVisual(
            kind = FileVisualKind.IMAGE,
            icon = Icons.Outlined.Image,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFF1B7A68),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFF2B9480),
        )
        FileVisualKind.ARCHIVE -> FileTypeVisual(
            kind = FileVisualKind.ARCHIVE,
            icon = Icons.Outlined.FolderZip,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFFB4581B),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFFC96F30),
        )
        FileVisualKind.ANDROID_APP -> FileTypeVisual(
            kind = FileVisualKind.ANDROID_APP,
            icon = Icons.Outlined.Android,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFF287D4B),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFF38965F),
        )
        FileVisualKind.DESKTOP_APP -> FileTypeVisual(
            kind = FileVisualKind.DESKTOP_APP,
            icon = Icons.Outlined.Apps,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFF1F6B7A),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFF328596),
        )
        FileVisualKind.PDF -> FileTypeVisual(
            kind = FileVisualKind.PDF,
            icon = Icons.Outlined.PictureAsPdf,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFFB92E2E),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFFCF4848),
        )
        FileVisualKind.DOCUMENT -> FileTypeVisual(
            kind = FileVisualKind.DOCUMENT,
            icon = Icons.Outlined.Description,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFF295DA8),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFF467BC7),
        )
        FileVisualKind.CODE -> FileTypeVisual(
            kind = FileVisualKind.CODE,
            icon = Icons.Outlined.Code,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFF4854A3),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFF6370C2),
        )
        FileVisualKind.TORRENT -> FileTypeVisual(
            kind = FileVisualKind.TORRENT,
            icon = Icons.Outlined.Link,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFF1E738A),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFF338FA8),
        )
        FileVisualKind.OTHER -> FileTypeVisual(
            kind = FileVisualKind.OTHER,
            icon = Icons.Outlined.InsertDriveFile,
            lightBg = Color(0xFFFFFFFF),
            lightFg = Color(0xFF56657A),
            darkBg = Color(0xFF283345),
            darkFg = Color(0xFF697A94),
        )
    }
}

@Composable
fun FileTypeIconBadge(
    fileName: String,
    isDir: Boolean = false,
    size: Dp = 40.dp,
    @Suppress("UNUSED_PARAMETER") iconSize: Dp = 20.dp,
    @Suppress("UNUSED_PARAMETER") shape: Shape = RoundedCornerShape(14.dp),
    modifier: Modifier = Modifier,
) {
    val dark = MaterialTheme.colorScheme.background.luminance() < 0.5f
    if (isDir) {
        val backColor = if (dark) Color(0xFF9E6E24) else Color(0xFFD49535)
        val frontColor = if (dark) Color(0xFFC79238) else Color(0xFFF2C05C)
        val edgeColor = if (dark) Color(0xFFDDA748) else Color(0xFFC48422)
        Canvas(modifier = modifier.size(size)) {
            val s = this.size.minDimension / 40f
            val back = Path().apply {
                moveTo(7f * s, 8.5f * s)
                lineTo(15.5f * s, 8.5f * s)
                lineTo(18.8f * s, 12.2f * s)
                lineTo(33f * s, 12.2f * s)
                arcTo(Rect(30f * s, 12.2f * s, 36f * s, 18.2f * s), -90f, 90f, false)
                lineTo(36f * s, 31f * s)
                arcTo(Rect(30f * s, 28f * s, 36f * s, 34f * s), 0f, 90f, false)
                lineTo(7f * s, 34f * s)
                arcTo(Rect(4f * s, 28f * s, 10f * s, 34f * s), 90f, 90f, false)
                lineTo(4f * s, 11.5f * s)
                arcTo(Rect(4f * s, 8.5f * s, 10f * s, 14.5f * s), 180f, 90f, false)
                close()
            }
            val front = Path().apply {
                moveTo(6.5f * s, 13f * s)
                lineTo(33.5f * s, 13f * s)
                arcTo(Rect(31f * s, 13f * s, 36f * s, 18f * s), -90f, 90f, false)
                lineTo(36f * s, 31f * s)
                arcTo(Rect(30f * s, 28f * s, 36f * s, 34f * s), 0f, 90f, false)
                lineTo(7f * s, 34f * s)
                arcTo(Rect(4f * s, 28f * s, 10f * s, 34f * s), 90f, 90f, false)
                lineTo(4f * s, 15.5f * s)
                arcTo(Rect(4f * s, 13f * s, 9f * s, 18f * s), 180f, 90f, false)
                close()
            }
            drawPath(back, color = backColor)
            drawPath(front, color = frontColor)
            drawPath(front, color = edgeColor, style = Stroke(width = 1.15f * s, join = StrokeJoin.Round))
        }
        return
    }

    val paperFill = if (dark) Color(0xFF283345) else Color(0xFFFFFFFF)
    val foldFill = if (dark) Color(0xFF3B4962) else Color(0xFFE3EAF4)
    val strokeColor = if (dark) Color(0xFF485874) else Color(0xFFC5D0E0)
    val lineColor = if (dark) Color(0xFF3D4B63) else Color(0xFFD9E2EF)
    val tag = FileTypeIcons.extensionTag(fileName)
    val tagBg = FileTypeIcons.tagColorFor(fileName, dark)

    // 标签字号随图标像素尺寸固定缩放，避免 200% 大字体下撑破标签
    val density = LocalDensity.current
    val tagFontSp = with(density) {
        val px = (size.toPx() * if (tag.length >= 4) 0.21f else 0.24f).coerceAtLeast(7.5.dp.toPx())
        px.toSp()
    }

    Box(modifier = modifier.size(size)) {
        Canvas(modifier = Modifier.fillMaxSize()) {
            val s = this.size.minDimension / 40f
            val r = 3.5f * s
            val sheet = Path().apply {
                moveTo(6f * s + r, 3f * s)
                lineTo(25.5f * s, 3f * s)
                lineTo(35f * s, 12.5f * s)
                lineTo(35f * s, 37f * s - r)
                arcTo(Rect(35f * s - 2f * r, 37f * s - 2f * r, 35f * s, 37f * s), 0f, 90f, false)
                lineTo(6f * s + r, 37f * s)
                arcTo(Rect(6f * s, 37f * s - 2f * r, 6f * s + 2f * r, 37f * s), 90f, 90f, false)
                lineTo(6f * s, 3f * s + r)
                arcTo(Rect(6f * s, 3f * s, 6f * s + 2f * r, 3f * s + 2f * r), 180f, 90f, false)
                close()
            }
            val foldR = 2f * s
            val fold = Path().apply {
                moveTo(25.5f * s, 3f * s)
                lineTo(25.5f * s, 12.5f * s - foldR)
                arcTo(Rect(25.5f * s, 12.5f * s - 2f * foldR, 25.5f * s + 2f * foldR, 12.5f * s), 180f, -90f, false)
                lineTo(35f * s, 12.5f * s)
                close()
            }
            val crease = Path().apply {
                moveTo(25.5f * s, 3f * s)
                lineTo(25.5f * s, 12.5f * s - foldR)
                arcTo(Rect(25.5f * s, 12.5f * s - 2f * foldR, 25.5f * s + 2f * foldR, 12.5f * s), 180f, -90f, false)
                lineTo(35f * s, 12.5f * s)
            }
            drawPath(sheet, color = paperFill)
            drawPath(fold, color = foldFill)
            drawRoundRect(
                color = lineColor,
                topLeft = Offset(10.5f * s, 10f * s),
                size = Size(10.5f * s, 2f * s),
                cornerRadius = CornerRadius(1f * s, 1f * s),
            )
            drawRoundRect(
                color = lineColor,
                topLeft = Offset(10.5f * s, 15f * s),
                size = Size(16.5f * s, 2f * s),
                cornerRadius = CornerRadius(1f * s, 1f * s),
            )
            val stroke = Stroke(width = 1.25f * s, join = StrokeJoin.Round)
            drawPath(sheet, color = strokeColor, style = stroke)
            drawPath(crease, color = strokeColor, style = stroke)
        }
        Box(
            modifier = Modifier
                .align(Alignment.BottomStart)
                .offset(x = size * 0.04f, y = -(size * 0.125f))
                .width(size * 0.78f)
                .height(size * 0.35f)
                .background(tagBg, RoundedCornerShape(size * 0.085f)),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = tag,
                color = Color.White,
                fontSize = tagFontSp,
                lineHeight = tagFontSp,
                fontWeight = FontWeight.Bold,
                textAlign = TextAlign.Center,
                maxLines = 1,
                softWrap = false,
            )
        }
    }
}
