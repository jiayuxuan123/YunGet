package com.yunget.app.data.network

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Test

class ShareLinkParserBatchTest {

    @Test
    fun parsesNewC139DomainsAndPathsWithoutTruncatingShareId() {
        val cases = listOf(
            "https://caiyun.139.com/w/i/2i5AbCdEf123 提取码: abcd" to ("2i5AbCdEf123" to "abcd"),
            "https://yun.139.com/w/i/2i5XyZ789?pwd=9876" to ("2i5XyZ789" to "9876"),
            "https://caiyun.139.com/m/i?1A2B3C4D5E 提取码：qwer" to ("1A2B3C4D5E" to "qwer"),
            "https://yun.139.com/sharewap/#/m/i?9Z8Y7X6W 密码:1234" to ("9Z8Y7X6W" to "1234"),
            "https://yun.139.com/link/w/i/LinkId001" to ("LinkId001" to null),
        )
        for ((input, expected) in cases) {
            val parsed = ShareLinkParser.parse(input)
            assertNotNull("failed to parse c139 url: $input", parsed)
            assertEquals(SharePlatform.C139, parsed!!.platform)
            assertEquals("wrong shareId for $input", expected.first, parsed.shareId)
            assertEquals("wrong pwd for $input", expected.second, parsed.pwd)
        }
    }

    @Test
    fun parseAllExtractsDeduplicatesAndPairsPerLinkPasswordsWithoutCrossContamination() {
        val text = """
            合集分享：
            1) 夸克资源 https://pan.quark.cn/s/abc123456 提取码：q1w2
            2) 百度资料 https://pan.baidu.com/s/1xyz987654
            提取码: b3c4
            3) 重复的夸克 https://pan.quark.cn/s/abc123456
            4) 移动云盘 caiyun.139.com/w/i/2i5DemoKey 密码：m5n6
            5) 直链 https://example.com/archive.zip
        """.trimIndent()

        val items = ShareLinkParser.parseAll(text)
        assertEquals(4, items.size)

        assertEquals(SharePlatform.QUARK, items[0].share?.platform)
        assertEquals("q1w2", items[0].inferredPwd)

        assertEquals(SharePlatform.BAIDU, items[1].share?.platform)
        assertEquals("b3c4", items[1].inferredPwd)

        assertEquals(SharePlatform.C139, items[2].share?.platform)
        assertEquals("2i5DemoKey", items[2].share?.shareId)
        assertEquals("m5n6", items[2].inferredPwd)

        assertEquals("直链", items[3].platformLabel)
        assertEquals(null, items[3].inferredPwd)
    }
}
