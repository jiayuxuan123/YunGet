package com.yunget.app.data.download

/**
 * 下载文件自动分类规则（纯函数）：按扩展名归类到子目录名，不匹配返回空串。
 */
object DownloadCategoryRules {

    private val videoExtensions = setOf("mp4", "mkv", "mov", "avi", "flv", "webm", "ts", "m4v")
    private val audioExtensions = setOf("mp3", "flac", "wav", "m4a", "aac", "ogg", "opus")
    private val archiveExtensions = setOf("zip", "rar", "7z", "tar", "gz", "xz")
    private val documentExtensions = setOf("pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "epub")
    private val installerExtensions = setOf("apk", "apks", "xapk", "exe", "msi", "dmg")
    private val imageExtensions = setOf("jpg", "jpeg", "png", "webp", "gif", "bmp", "heic", "avif")

    /**
     * 根据文件名（或相对路径）提取扩展名并返回分类子目录名；未命中分类返回 `""`。
     */
    fun categoryFor(fileName: String): String {
        val baseName = fileName
            .replace('\\', '/')
            .substringAfterLast('/')
            .trim()
        if (baseName.isEmpty()) return ""
        val lastDot = baseName.lastIndexOf('.')
        if (lastDot <= 0 || lastDot >= baseName.length - 1) return ""
        return when (baseName.substring(lastDot + 1).lowercase()) {
            in videoExtensions -> "视频"
            in audioExtensions -> "音乐"
            in archiveExtensions -> "压缩包"
            in documentExtensions -> "文档"
            in installerExtensions -> "安装包"
            in imageExtensions -> "图片"
            else -> ""
        }
    }

    /**
     * 当开启自动分类且路径本身不含子目录时返回分类目录名；已含目录结构的任务保持原目录不变。
     */
    fun resolveSubDirectory(fileName: String, enabled: Boolean): String {
        if (!enabled) return ""
        val normalized = fileName.replace('\\', '/').trim('/')
        if (normalized.contains('/')) return ""
        return categoryFor(normalized)
    }
}
