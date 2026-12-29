package com.yunget.app.data.search

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class SettingsSearchIndexTest {

    @Test
    fun `search resolves chinese aliases english keywords and pinyin initials`() {
        val cases = listOf(
            "token" to "net_github_token",
            "整合包" to "plugin_modpack",
            "ygpack" to "plugin_modpack",
            "gopeed" to "dl_engine",
            "yunui" to "ui_theme",
            "zhbdryaz" to "plugin_modpack",
            "追更" to "collection_watch",
        )
        for ((q, want) in cases) {
            val hits = SettingsSearchIndex.search(q)
            assertTrue("Query '$q' should match", hits.isNotEmpty())
            assertEquals("Query '$q' top hit", want, hits.first().entry.id)
        }
    }
}
