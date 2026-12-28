package com.yunget.app.data.batch

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MixedBatchSessionTest {

    @Test
    fun `single link keeps fast path untouched`() {
        assertTrue(MixedBatchSession.isSingleFastPath("https://cdn.example.com/app.apk"))
        assertTrue(MixedBatchSession.isSingleFastPath("分享链接 https://pan.quark.cn/s/abc123 提取码：8899"))
        assertFalse(
            MixedBatchSession.isSingleFastPath(
                "https://cdn.example.com/a.zip\nhttps://cdn.example.com/b.zip"
            )
        )
    }

    @Test
    fun `mixed chat message extracts codes deduplicates disambiguates names and checks plugins`() {
        val msg = """
            【资料打包】
            链接1：https://pan.quark.cn/s/share001
            提取码：ab12
            重复项：https://pan.quark.cn/s/share001
            直链A：https://mirror1.example.com/course.mp4
            直链B（同名异源）：https://mirror2.example.com/course.mp4
            插件源：https://my.custom.drive/f/999
            内网无效：http://127.0.0.1/secret.bin
        """.trimIndent()

        val plan = MixedBatchSession.buildPlan(
            rawInput = msg,
            pluginRules = listOf(
                MixedBatchSession.PluginPatternRule(
                    pluginId = "provider.custom",
                    displayName = "自定义插件盘",
                    matchPatterns = listOf("https://my.custom.drive/*"),
                )
            ),
            freeDiskBytes = 1024L * 1024L * 1024L, // 1 GB
            knownSizesByUrl = mapOf(
                "https://mirror1.example.com/course.mp4" to 600L * 1024L * 1024L,
                "https://mirror2.example.com/course.mp4" to 600L * 1024L * 1024L,
            ),
        )

        assertEquals(6, plan.items.size)
        // Code paired across line break
        assertEquals("ab12", plan.items[0].extractCode)
        // Exact duplicate skipped
        assertEquals(MixedBatchSession.ItemStatus.DUPLICATE_SKIPPED, plan.items[1].status)
        // Same filename from different sources kept as distinct save names
        assertEquals("course.mp4", plan.items[2].resolvedSaveName)
        assertEquals("course (2).mp4", plan.items[3].resolvedSaveName)
        // Plugin custom source matched
        assertEquals(MixedBatchSession.SourceKind.PLUGIN_CUSTOM, plan.items[4].sourceKind)
        assertEquals("自定义插件盘", plan.items[4].providerLabel)
        // Loopback rejected as INVALID
        assertEquals(MixedBatchSession.ItemStatus.INVALID, plan.items[5].status)
        // Disk space gauge catches insufficient space (1.2GB > 1GB)
        assertFalse(plan.space.sufficient)
    }

    @Test
    fun `head of line unblocking skips blocked provider and target path lock prevents collision`() {
        val plan = MixedBatchSession.buildPlan(
            "https://pan.quark.cn/s/1\nhttps://github.com/org/repo/releases/download/v1/app.zip"
        )
        val picked = MixedBatchSession.pickNextUnblocked(plan.items, blockedProviders = setOf("quark"))
        assertEquals("github", picked?.providerId)

        val lock = MixedBatchSession.TargetPathLock()
        assertTrue(lock.tryAcquire("C:/Downloads/a.zip"))
        assertFalse(lock.tryAcquire("c:/downloads/a.zip"))
        lock.release("C:/Downloads/a.zip")
        assertTrue(lock.tryAcquire("C:/Downloads/a.zip"))
    }
}
