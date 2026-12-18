package com.yunget.app.data.download

import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.network.GitHubLinkParser
import com.yunget.app.data.network.GitHubLinkType
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DownloadFailureClassifierTest {

    private fun sampleTask(
        status: Int = DownloadTaskEntity.STATUS_FAILED,
        platform: String = "quark",
        errorMsg: String = "",
        pipelineStage: String = "NETWORK",
        fileName: String = "private-archive.zip",
    ) = DownloadTaskEntity(
        id = 1L,
        url = "https://dl.quark.cn/file?token=secret123",
        fileName = fileName,
        savePath = "/storage/emulated/0/Download/$fileName",
        platform = platform,
        status = status,
        errorMsg = errorMsg,
        pipelineStage = pipelineStage,
    )

    @Test
    fun `classifies rate limit with server retry-after and exposes cancel wait`() {
        val task = sampleTask(
            platform = "xunlei",
            errorMsg = "Source rate limited (retry_after=90s); saved bytes retained",
        )
        val info = DownloadFailureClassifier.classify(
            task = task,
            diag = DownloadDiagnostics(null, 0, 0, lastHttpStatus = 429, failureStage = "transferring"),
            nowMs = 1_000_000L,
        )
        assertEquals(FailureCategory.RATE_LIMITED, info.category)
        assertEquals(FailureOrigin.REMOTE, info.origin)
        assertEquals("传输下载", info.stageLabel)
        assertEquals(FailureNextAction.CANCEL_WAIT, info.nextAction)
        assertEquals(90, info.retryAfterSec)
    }

    @Test
    fun `classifies storage permission failure as local and strips sensitive details`() {
        val task = sampleTask(
            pipelineStage = "SAVE_FAILED",
            errorMsg = "保存失败：存储权限不可用 https://dl.quark.cn/a?auth_key=xyz private-archive.zip",
        )
        val info = DownloadFailureClassifier.classify(task)
        assertEquals(FailureCategory.STORAGE_PERM, info.category)
        assertEquals(FailureOrigin.LOCAL, info.origin)
        assertEquals("写入保存", info.stageLabel)
        assertEquals(FailureNextAction.SWITCH_DIR, info.nextAction)

        val sanitized = DownloadFailureClassifier.sanitizedReason(task)
        assertFalse(sanitized.contains("private-archive.zip"))
        assertFalse(sanitized.contains("auth_key=xyz"))
        assertFalse(sanitized.contains("https://"))
    }

    @Test
    fun `parses retry-after seconds tag and http-date`() {
        val now = 1_700_000_000_000L
        assertEquals(120_000L, DownloadFailureClassifier.parseRetryAfterMs("120", now))
        assertEquals(45_000L, DownloadFailureClassifier.parseRetryAfterMs("rate limited (retry_after=45s)", now))
    }

    @Test
    fun `github link parser supports bare urls and archive codeload direct links`() {
        val bare = GitHubLinkParser.parse("github.com/jiayuxuan123/YunGet")
        assertTrue(bare is GitHubLinkType.Repository)

        val archive = GitHubLinkParser.parse("https://github.com/jiayuxuan123/YunGet/archive/refs/heads/main.zip")
        assertTrue(archive is GitHubLinkType.DirectFile)

        val latest = GitHubLinkParser.parse("https://github.com/jiayuxuan123/YunGet/releases/latest/download/app.apk")
        assertTrue(latest is GitHubLinkType.DirectFile)
    }
}
