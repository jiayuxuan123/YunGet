package com.yunget.app.data.plugin

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class P4AllPluginsInventoryTest {

    private fun resolvePluginsRoot(): File {
        val candidates = listOf(
            File("../YunGet-Plugins/plugins"),
            File("../../YunGet-Plugins/plugins"),
            File("c:/Users/38476/Desktop/yunluo/YunGet-Plugins/plugins"),
        )
        return candidates.firstOrNull { it.isDirectory }
            ?: error("YunGet-Plugins/plugins directory not found")
    }

    @Test
    fun inventoryMatchesExact32PluginsTaxonomyAndLevels() {
        val root = resolvePluginsRoot()
        val dirs = root.listFiles { f -> f.isDirectory }?.map { it.name }?.sorted().orEmpty()
        val providers = dirs.filter { it.startsWith("provider.") }
        val wasms = dirs.filter { it.startsWith("wasm.") }
        val companions = dirs.filter { !it.startsWith("provider.") && !it.startsWith("wasm.") }

        assertEquals(22, providers.size)
        assertEquals(8, companions.size)
        assertEquals(2, wasms.size)

        val pluginOnly = setOf("provider.gdrive", "provider.jianguoyun", "provider.mega", "provider.onedrive", "provider.terabox")
        val legacyMapped = providers.filterNot { it in pluginOnly }
        assertEquals(17, legacyMapped.size)
        assertTrue(providers.containsAll(pluginOnly))

        // Every JS directory has a non-empty .js entry.
        for (d in providers + companions) {
            val js = File(root, "$d/$d.js")
            assertTrue("missing js entry: ${js.path}", js.isFile && js.length() > 0)
        }
        // Every WASM directory has a valid manifest with level=wasm and non-empty plugin.wasm.
        for (d in wasms) {
            val manifestFile = File(root, "$d/manifest.json")
            assertTrue("missing manifest: ${manifestFile.path}", manifestFile.isFile)
            val m = JSONObject(manifestFile.readText(Charsets.UTF_8))
            val lvl = PluginLevel.parse(m.getString("level"))
            assertNotNull("invalid level for $d", lvl)
            assertEquals(PluginLevel.WASM, lvl)
            val bin = File(root, "$d/plugin.wasm")
            assertTrue("missing wasm binary: ${bin.path}", bin.isFile && bin.length() > 0)
        }
    }
}
