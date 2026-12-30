package com.yunget.app.data.linkbox

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class LinkBoxEngineTest {

    @Test
    fun directFastPathAndStagingTrayBehavior() {
        val fast = LinkBoxEngine.ingest("https://cdn.example.org/files/app.exe")
        assertEquals(RouteDecision.DIRECT_FAST_PATH, fast.decision)
        assertEquals(1, fast.items.size)

        val mixed = """
            https://pan.quark.cn/s/abc123?utm_source=share&pwd=9999#top
            https://pan.quark.cn/s/abc123?pwd=9999
            https://pan.baidu.com/s/1xyz
            https://cdn.example.org/movie.part01.rar
            https://cdn.example.org/movie.part02.rar
            https://cdn.example.org/CON.txt
            https://cdn.example.org/archive.7z.001
        """.trimIndent()
        val staged = LinkBoxEngine.ingest(mixed, installedProviders = setOf("provider.quark"))
        assertEquals(RouteDecision.LINKBOX_STAGING, staged.decision)
        assertEquals(1, staged.duplicatesDropped)
        assertEquals(6, staged.items.size)
        assertEquals(listOf("provider.baidu"), staged.missingPlugins.map { it.providerId })
        assertTrue(staged.items.any { it.sanitizedName == "_CON.txt" })
        assertEquals(2, staged.items.count { it.groupKey == "vol:movie" })

        staged.selectGroup("vol:movie", false)
        assertEquals(3, staged.commitSelected().size)
    }
}
