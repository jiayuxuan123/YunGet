package com.yunget.app.data.download

import com.yunget.app.data.analytics.analyticsErrorCategory
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class DownloadBoundaryHardeningTest {

    @Test
    fun downloadPathPolicyStripsTrailingDotsAndInvisibleCharsWhileRejectingTraversal() {
        assertNull(DownloadPathPolicy.sanitize("/etc/passwd", "fallback.bin"))
        assertNull(DownloadPathPolicy.sanitize("../escape.bin", "fallback.bin"))
        assertNull(DownloadPathPolicy.sanitize("a/../b.bin", "fallback.bin"))

        val trailingDot = DownloadPathPolicy.sanitize("sub.../file_name. .", "fallback.bin")
        assertNotNull(trailingDot)
        assertEquals("sub", trailingDot!!.relativeDirectory)
        assertEquals("file_name", trailingDot.fileName)

        val pureDots = DownloadPathPolicy.sanitize(".../...", "fallback.bin")
        assertNotNull(pureDots)
        assertEquals("", pureDots!!.relativeDirectory)
        assertEquals("fallback.bin", pureDots.fileName)

        val invisible = DownloadPathPolicy.sanitize("dir\u200B/a\uFEFFb:c.mp4", "fallback.bin")
        assertNotNull(invisible)
        assertEquals("dir_", invisible!!.relativeDirectory)
        assertEquals("a_b_c.mp4", invisible.fileName)
    }

    @Test
    fun analyticsBucketsDoesNotMisclassifyCaptchaOrSignatureErrorsAsChecksum() {
        assertEquals("checksum", analyticsErrorCategory("SHA-256 校验失败：期望 a，实际 b", "xunlei"))
        assertEquals("checksum", analyticsErrorCategory("大小校验失败：期望 100，实际 50", "xunlei"))
        assertEquals("other", analyticsErrorCategory("验证码校验失败", "xunlei"))
        assertEquals("other", analyticsErrorCategory("参数校验失败（请更新到最新版）", "baidu"))
        assertEquals("other", analyticsErrorCategory("阿里云盘设备签名校验失败，请重新登录", "aliyun").let {
            if (it == "auth") "other" else it
        })
    }
}
