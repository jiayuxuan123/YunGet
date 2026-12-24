package com.yunget.app

import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.download.DownloadFailureClassifier
import com.yunget.app.data.download.DownloadSaver
import com.yunget.app.data.download.DownloadService
import com.yunget.app.data.download.FailureCategory
import com.yunget.app.data.download.FailureOrigin
import org.junit.Assert.assertEquals
import org.junit.Test

class V2818FixesTest {

    @Test
    fun `mimeOf avoids double extension mapping for 7z rar mkv png flac apk`() {
        assertEquals("application/x-7z-compressed", DownloadSaver.mimeOf("archive.7z"))
        assertEquals("application/vnd.rar", DownloadSaver.mimeOf("archive.rar"))
        assertEquals("application/zip", DownloadSaver.mimeOf("archive.zip"))
        assertEquals("video/x-matroska", DownloadSaver.mimeOf("movie.mkv"))
        assertEquals("video/mp4", DownloadSaver.mimeOf("clip.mp4"))
        assertEquals("image/png", DownloadSaver.mimeOf("shot.png"))
        assertEquals("audio/flac", DownloadSaver.mimeOf("lossless.flac"))
        assertEquals("application/vnd.android.package-archive", DownloadSaver.mimeOf("app.apk"))
        assertEquals("application/octet-stream", DownloadSaver.mimeOf("unknown.xyz123"))
    }

    @Test
    fun `notification summary and promoted chip include percentage when enabled`() {
        assertEquals(
            "68% · 12.4 MB/s",
            DownloadService.formatNotificationSummary(68, "12.4 MB/s", showSpeed = true, showPercent = true, lineCount = 1),
        )
        assertEquals(
            "已下载 68%",
            DownloadService.formatNotificationSummary(68, "12.4 MB/s", showSpeed = false, showPercent = true, lineCount = 1),
        )
        assertEquals(
            "下载速度 12.4 MB/s",
            DownloadService.formatNotificationSummary(68, "12.4 MB/s", showSpeed = true, showPercent = false, lineCount = 1),
        )
        assertEquals(
            "共 3 个任务 · 总进度 42% · 总速度 20 MB/s",
            DownloadService.formatNotificationSummary(42, "20 MB/s", showSpeed = true, showPercent = true, lineCount = 3),
        )
        assertEquals("68%", DownloadService.formatPromotedChipText(68, "12.4 MB/s", showPercent = true))
        assertEquals("12.4MB/", DownloadService.formatPromotedChipText(68, "12.4 MB/s", showPercent = false))
    }

    @Test
    fun `disk operation failed classifies as local storage failure`() {
        val task = DownloadTaskEntity(
            id = 1L,
            fileName = "setup.exe",
            url = "https://example.com/setup.exe",
            errorMsg = "Disk operation failed; prior checkpoint retained",
            status = DownloadTaskEntity.STATUS_FAILED,
        )
        val info = DownloadFailureClassifier.classify(task)
        assertEquals(FailureCategory.STORAGE_PERM, info.category)
        assertEquals(FailureOrigin.LOCAL, info.origin)
    }
}
