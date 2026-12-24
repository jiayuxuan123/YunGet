package com.yunget.app.data.network

import com.yunget.app.data.download.ProviderDownloadPolicy
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class V2818CoreFixesTest {

    @Test
    fun `c139 parser handles m_s and s share variants`() {
        val cases = listOf(
            "https://caiyun.139.com/m/s/2i5AbCd1234 提取码: 9a8b" to ("2i5AbCd1234" to "9a8b"),
            "https://yun.139.com/s/2i5XyZ9876 密码：4321" to ("2i5XyZ9876" to "4321"),
            "https://caiyun.139.com/w/i/2i5DemoKey?pwd=abcd" to ("2i5DemoKey" to "abcd"),
        )
        for ((input, expected) in cases) {
            val parsed = ShareLinkParser.parse(input)
            assertNotNull("failed to parse: $input", parsed)
            assertEquals(SharePlatform.C139, parsed!!.platform)
            assertEquals(expected.first, parsed.shareId)
            assertEquals(expected.second, parsed.pwd)
        }
    }

    @Test
    fun `expired source failure covers xunlei 400 and quark 412`() {
        assertTrue(ProviderDownloadPolicy.isExpiredSourceFailure(400, "HTTP 400", "xunlei"))
        assertFalse(ProviderDownloadPolicy.isExpiredSourceFailure(400, "HTTP 400", "direct"))
        assertTrue(ProviderDownloadPolicy.isExpiredSourceFailure(412, "HTTP 412", "quark"))
        assertTrue(ProviderDownloadPolicy.isExpiredSourceFailure(412, "HTTP 412", "uc"))
        assertFalse(ProviderDownloadPolicy.isExpiredSourceFailure(412, "HTTP 412", "direct"))
        assertTrue(ProviderDownloadPolicy.isExpiredSourceFailure(401, "Unauthorized", "xunlei"))
    }
}
