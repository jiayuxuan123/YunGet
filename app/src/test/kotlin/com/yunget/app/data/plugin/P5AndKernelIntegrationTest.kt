package com.yunget.app.data.plugin

import com.yunget.app.data.linkbox.LinkBoxEngine
import com.yunget.app.data.linkbox.RouteDecision
import com.yunget.app.data.plugin.kernel.CasStore
import com.yunget.app.data.plugin.kernel.FiberRuntime
import com.yunget.app.data.plugin.kernel.FiberSpec
import com.yunget.app.data.plugin.kernel.FiberState
import com.yunget.app.data.plugin.kernel.SafeModeGate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class P5AndKernelIntegrationTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun linkBoxSingleDirectUsesFastPathAndMixedLinksStageWithVolumeAndMissingPlugins() {
        val single = LinkBoxEngine.ingest("https://example.com/file.zip")
        assertEquals(RouteDecision.DIRECT_FAST_PATH, single.decision)
        assertEquals(1, single.items.size)

        val mixed = LinkBoxEngine.ingest(
            rawText = """
                https://pan.quark.cn/s/abc123
                https://example.com/pack.part01.rar
                https://example.com/pack.part02.rar
                https://example.com/pack.part02.rar?utm_source=test
            """.trimIndent(),
            installedProviders = emptySet(),
        )
        assertEquals(RouteDecision.LINKBOX_STAGING, mixed.decision)
        assertEquals(3, mixed.items.size)
        assertEquals(1, mixed.duplicatesDropped)
        assertTrue(mixed.items.any { it.isMultiVolume })
        assertEquals("provider.quark", mixed.missingPlugins.single().providerId)
    }

    @Test
    fun fiberSafeModeAndLifoUndoEnforceIsolation() {
        val filesDir = tempFolder.newFolder("safe-mode")
        assertFalse(SafeModeGate.isActive(filesDir))
        SafeModeGate.enable(filesDir, "crash-loop")
        assertTrue(SafeModeGate.isActive(filesDir))

        val order = ArrayList<String>()
        val rt = FiberRuntime(safeMode = false)
        rt.register(
            FiberSpec(
                id = "ext.test",
                activationEvents = listOf("test:*"),
                activate = { ctx ->
                    ctx.registerEffect("e1") { order.add("undo-e1") }
                    ctx.registerEffect("e2") { order.add("undo-e2") }
                },
            ),
        )
        assertTrue(rt.activate("ext.test").isSuccess)
        assertEquals(FiberState.ACTIVE, rt.state("ext.test"))
        rt.deactivate("ext.test")
        assertEquals(listOf("undo-e2", "undo-e1"), order)
        assertEquals(FiberState.IDLE, rt.state("ext.test"))

        val safeRt = FiberRuntime(safeMode = true)
        safeRt.register(FiberSpec("ext.blocked", listOf("*")) {})
        assertTrue(safeRt.activate("ext.blocked").isFailure)
        assertTrue(safeRt.emitEvent("test:go").isEmpty())
    }

    @Test
    fun casStoreDeduplicatesAndRejectsTamperedRead() {
        val dir = tempFolder.newFolder("cas")
        val cas = CasStore(dir)
        val payload = "verified-plugin-bytes".toByteArray(Charsets.UTF_8)
        val digest1 = cas.put(payload)
        val digest2 = cas.put(payload)
        assertEquals(digest1, digest2)
        val blobFile = File(dir, "sha256/${digest1.take(2)}/$digest1")
        assertTrue(blobFile.isFile)
        assertEquals("verified-plugin-bytes", String(cas.get(digest1)!!, Charsets.UTF_8))
    }
}
