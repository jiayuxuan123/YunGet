package com.yunget.app.data.plugin

import com.yunget.app.data.db.MigrationV3Guard
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream

class ModpackAndMigrationGuardTest {

    @get:Rule
    val tmp = TemporaryFolder()

    @Test
    fun `modpack filters windows-only plugins and rejects sha256 tamper`() {
        val quarkJs = "plugin.defineMeta({ id: 'provider.quark', name: 'Quark', version: '2.0.0' });"
        val winJs = "plugin.defineMeta({ id: 'engine.aria2-bridge', name: 'Aria2', version: '2.0.0' });"
        val quarkSha = ModpackManager.sha256Hex(quarkJs.toByteArray(Charsets.UTF_8))
        val winSha = ModpackManager.sha256Hex(winJs.toByteArray(Charsets.UTF_8))

        val manifest = JSONObject().apply {
            put("schemaVersion", 1)
            put("id", "starter-power-pack")
            put("name", "云取推荐整合包")
            put("version", "26.12.28")
            put("author", "YunGet")
            put("trustTier", "community")
        }
        val lock = JSONObject().apply {
            put("lockVersion", 1)
            put("packId", "starter-power-pack")
            put("packVersion", "26.12.28")
            put("entries", JSONArray().apply {
                put(JSONObject().apply {
                    put("id", "provider.quark")
                    put("version", "2.0.0")
                    put("entryFile", "plugins/provider.quark.js")
                    put("sha256", quarkSha)
                    put("platforms", JSONArray(listOf("windows", "android")))
                })
                put(JSONObject().apply {
                    put("id", "engine.aria2-bridge")
                    put("version", "2.0.0")
                    put("entryFile", "plugins/engine.aria2-bridge.js")
                    put("sha256", winSha)
                    put("platforms", JSONArray(listOf("windows")))
                })
            })
        }

        val goodZip = buildZip(
            "manifest.json" to manifest.toString().toByteArray(Charsets.UTF_8),
            "lock.json" to lock.toString().toByteArray(Charsets.UTF_8),
            "plugins/provider.quark.js" to quarkJs.toByteArray(Charsets.UTF_8),
            "plugins/engine.aria2-bridge.js" to winJs.toByteArray(Charsets.UTF_8),
        )

        val preview = ModpackManager.inspectArchive(ByteArrayInputStream(goodZip)).getOrThrow()
        assertEquals(1, preview.compatiblePlugins.size)
        assertEquals("provider.quark", preview.compatiblePlugins[0].id)
        assertEquals(listOf("engine.aria2-bridge"), preview.skippedWindowsOnly)

        // Unsigned pack claiming trustTier=official (including trailing space) MUST be rejected
        val spoofedOfficial = JSONObject(manifest.toString()).apply { put("trustTier", "official ") }
        val spoofedZip = buildZip(
            "manifest.json" to spoofedOfficial.toString().toByteArray(Charsets.UTF_8),
            "lock.json" to lock.toString().toByteArray(Charsets.UTF_8),
            "plugins/provider.quark.js" to quarkJs.toByteArray(Charsets.UTF_8),
            "plugins/engine.aria2-bridge.js" to winJs.toByteArray(Charsets.UTF_8),
        )
        assertTrue(ModpackManager.inspectArchive(ByteArrayInputStream(spoofedZip)).isFailure)

        val tamperedZip = buildZip(
            "manifest.json" to manifest.toString().toByteArray(Charsets.UTF_8),
            "lock.json" to lock.toString().toByteArray(Charsets.UTF_8),
            "plugins/provider.quark.js" to "/* tampered */".toByteArray(Charsets.UTF_8),
            "plugins/engine.aria2-bridge.js" to winJs.toByteArray(Charsets.UTF_8),
        )
        assertTrue(ModpackManager.inspectArchive(ByteArrayInputStream(tamperedZip)).isFailure)
    }

    @Test
    fun `v3 migration guard keeps read-only backup and rolls back on reconciliation failure`() {
        val dataDir = tmp.newFolder("data")
        val legacy = File(dataDir, "legacy_prefs.json").apply { writeText("""{"count":3}""") }
        val guard = MigrationV3Guard(File(dataDir, "mig"))

        // Fail reconciliation -> must restore original file
        val failed = guard.runTransactional(
            fromSchema = "v2.8",
            toSchema = "v3.0",
            legacyFiles = listOf(legacy),
            execute = {
                legacy.writeText("""{"count":1}""")
                mapOf("items" to 1)
            },
            verify = { counts -> counts["items"] == 3 },
        )
        assertTrue(failed.isFailure)
        assertEquals("""{"count":3}""", legacy.readText())

        // Succeed reconciliation -> commits and retains read-only legacy backup
        val ok = guard.runTransactional(
            fromSchema = "v2.8",
            toSchema = "v3.0",
            legacyFiles = listOf(legacy),
            execute = {
                legacy.writeText("""{"schema":3,"count":3}""")
                mapOf("items" to 3)
            },
            verify = { counts -> counts["items"] == 3 },
        ).getOrThrow()
        assertEquals("""{"schema":3,"count":3}""", legacy.readText())
        assertTrue(File(ok.backupDir, "legacy_prefs.json").isFile)
    }

    @Test
    fun `market index accepts schemaVersion 2`() {
        val json = """
            {
              "schemaVersion": 2,
              "source": { "id": "official", "name": "官方源", "trustLevel": "official" },
              "plugins": []
            }
        """.trimIndent()
        val parsed = MarketIndex.parse(json).getOrThrow()
        assertEquals(2, parsed.schemaVersion)
    }

    private fun buildZip(vararg entries: Pair<String, ByteArray>): ByteArray {
        val baos = ByteArrayOutputStream()
        ZipOutputStream(baos).use { zos ->
            for ((name, bytes) in entries) {
                zos.putNextEntry(ZipEntry(name))
                zos.write(bytes)
                zos.closeEntry()
            }
        }
        return baos.toByteArray()
    }
}
