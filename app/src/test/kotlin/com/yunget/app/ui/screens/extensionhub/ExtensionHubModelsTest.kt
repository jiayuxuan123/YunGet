package com.yunget.app.ui.screens.extensionhub

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ExtensionHubModelsTest {

    @Test
    fun mainListRowStripsTechnicalNoise() {
        val model = toZeroNoiseRowModel(
            id = "provider.quark",
            rawName = "provider.quark",
            version = "2.1.0",
            sourceKind = "modpack",
            trustLevel = "official",
            enabled = true,
        )
        val combined = "${model.displayName} ${model.sourceBadge} ${model.statusBadge} ${model.summary}"
        for (bad in listOf("provider.", "SHA-256", "sha-256", "storage", "account", "webview")) {
            assertFalse("row leaked $bad: $combined", combined.contains(bad))
        }
        assertEquals("夸克网盘", model.displayName)
        assertEquals("官方", model.sourceBadge)
        assertEquals("运行中", model.statusBadge)
    }

    @Test
    fun upgradeWarningFlagsNewDomainsAndHighRiskCaps() {
        val warn = computeUpgradeWarning(
            oldCaps = setOf("http"),
            newCaps = setOf("http", "account"),
            oldHosts = setOf("pan.quark.cn"),
            newHosts = setOf("pan.quark.cn", "extra.example.org"),
        )
        assertTrue(warn.requiresConfirmation)
        assertEquals(1, warn.addedCapabilities.size)
        assertEquals(listOf("extra.example.org"), warn.addedHosts)
    }

    @Test
    fun cancellableRunnerRollsBackOnCancel() {
        val runner = CancellableInstallRunner()
        var rolledBack = false
        val ok = runner.run(
            block = { isCancelled, log ->
                log("校验签名", "开始校验…")
                runner.cancel()
                assertTrue(isCancelled())
            },
            rollback = { rolledBack = true },
        )
        assertFalse(ok)
        assertTrue(rolledBack)
        assertEquals("已取消并还原", runner.state.stage)
    }

    @Test
    fun installPreviewClassifiesFormats() {
        assertTrue(inspectInstallPreview("official.ygpack").allowInstall)
        assertTrue(inspectInstallPreview("helper.wasm").allowInstall)
        assertFalse(inspectInstallPreview("native.so").allowInstall)
    }
}
