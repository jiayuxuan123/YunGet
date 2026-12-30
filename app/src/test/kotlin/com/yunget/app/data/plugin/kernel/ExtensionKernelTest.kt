package com.yunget.app.data.plugin.kernel

import com.yunget.app.data.plugin.PluginLevel
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.nio.file.Files
import java.security.KeyPairGenerator
import java.security.Signature
import java.util.Base64

class ExtensionKernelTest {

    @Test
    fun pluginLevelSupportsWasmWithoutBreakingJsDefault() {
        assertEquals(PluginLevel.JS, PluginLevel.parseOrDefault(null))
        assertEquals(PluginLevel.JS, PluginLevel.parse("js"))
        assertEquals(PluginLevel.WASM, PluginLevel.parse("wasm"))
        assertEquals(PluginLevel.WASM, PluginLevel.parse(" WASM "))
        assertNull(PluginLevel.parse("native"))
        assertTrue(PluginLevel.WASM.capabilityNote().contains("WASM"))
    }

    @Test
    fun casStoreOverrideAndCrashRecovery() {
        val root = Files.createTempDirectory("yg-cas-").toFile()
        try {
            val cas = CasStore(root)
            val original = "immutable-blob-v1".toByteArray()
            val digest = cas.put(original)
            cas.verifyAll()

            val overrideBytes = "inst-a-custom".toByteArray()
            cas.writeOverride("inst-a", "config.json", overrideBytes)
            val (gotA, isOverA) = cas.readEffective("inst-a", "config.json", digest)
            assertTrue(isOverA)
            assertArrayEquals(overrideBytes, gotA)

            val (gotB, isOverB) = cas.readEffective("inst-b", "config.json", digest)
            assertFalse(isOverB)
            assertArrayEquals(original, gotB)

            // Inject disk-full failure after writing temp file.
            cas.failWriteHook = { stage ->
                if (stage == "after_temp_write") throw IllegalStateException("simulated disk full")
            }
            val partial = "partial-crash-blob".toByteArray()
            val partialDigest = CasStore.sha256Hex(partial)
            val failed = runCatching { cas.put(partial) }
            assertTrue(failed.isFailure)
            cas.failWriteHook = null

            val reopened = CasStore(root)
            assertNull(reopened.blobPath(partialDigest))
            assertArrayEquals(original, reopened.get(digest))
            assertEquals(1, reopened.gc(emptySet()))
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun granterAndAliasIsolationEnforceLeastPrivilege() {
        val dir = Files.createTempDirectory("yg-fs-").toFile()
        val outside = Files.createTempDirectory("yg-out-").toFile()
        try {
            val granter = CapabilityGranter()
            granter.setPolicy(
                GrantPolicy(
                    pluginId = "provider.quark",
                    allowedHttpHosts = setOf(".quark.cn"),
                    allowedFsPaths = listOf(dir),
                    allowedAccounts = mapOf("quark" to setOf("acct-1")),
                )
            )
            assertTrue(granter.checkHttp("provider.quark", "https://drive-pc.quark.cn/list") is GrantDecision.Allow)
            assertTrue(granter.checkHttp("provider.quark", "https://evil.example.com") is GrantDecision.Deny)
            assertTrue(granter.checkHttp("provider.quark", "http://127.0.0.1:9000/") is GrantDecision.Deny)
            assertTrue(granter.checkHttp("provider.quark", "http://169.254.169.254/latest") is GrantDecision.Deny)
            assertTrue(granter.checkFs("provider.quark", File(dir, "sub/a.txt")) is GrantDecision.Allow)
            assertTrue(granter.checkFs("provider.quark", File(outside, "b.txt")) is GrantDecision.Deny)
            assertTrue(granter.checkAccount("provider.quark", "quark", "acct-1") is GrantDecision.Allow)
            assertTrue(granter.checkAccount("provider.quark", "quark", "acct-2") is GrantDecision.Deny)
            assertTrue(granter.checkAccount("provider.quark", "quark", "*") is GrantDecision.Deny)

            val aliases = AliasRegistry()
            aliases.register("thirdparty.quark", "provider.quark")
            assertEquals("provider.quark", aliases.resolveCanonical("thirdparty.quark"))
            val principal = aliases.resolveSecurityPrincipal("thirdparty.quark")
            assertEquals("thirdparty.quark", principal)
            assertTrue(granter.checkHttp(principal, "https://drive-pc.quark.cn/list") is GrantDecision.Deny)
            assertTrue(granter.checkAccount(principal, "quark", "acct-1") is GrantDecision.Deny)
        } finally {
            dir.deleteRecursively()
            outside.deleteRecursively()
        }
    }

    @Test
    fun fiberLifoRollbackAndSafeMode() {
        val log = ArrayList<String>()
        val runtime = FiberRuntime(safeMode = false)
        runtime.register(
            FiberSpec("ext.fail", listOf("onCommand:boom")) { act ->
                act.registerEffect("e1") { log.add("undo-e1") }
                act.registerEffect("e2") { log.add("undo-e2") }
                error("boom")
            }
        )
        runtime.register(
            FiberSpec("ext.lazy", listOf("onProvider:quark")) { act ->
                log.add("start-lazy")
                act.registerEffect("route") { log.add("undo-route") }
            }
        )
        assertTrue(runtime.emitEvent("onProvider:other").isEmpty())
        assertEquals(FiberState.IDLE, runtime.state("ext.lazy"))
        assertEquals(listOf("ext.lazy"), runtime.emitEvent("onProvider:quark"))
        assertEquals(FiberState.ACTIVE, runtime.state("ext.lazy"))
        assertTrue(runtime.activate("ext.fail").isFailure)
        assertEquals(FiberState.FAILED, runtime.state("ext.fail"))
        assertEquals(listOf("start-lazy", "undo-e2", "undo-e1"), log)
        runtime.deactivate("ext.lazy")
        assertEquals("undo-route", log.last())
        assertEquals(FiberState.IDLE, runtime.state("ext.lazy"))

        val safeDir = Files.createTempDirectory("yg-safe-").toFile()
        try {
            assertFalse(SafeModeGate.isActive(safeDir))
            SafeModeGate.enable(safeDir, "crash_loop")
            assertTrue(SafeModeGate.isActive(safeDir))
            assertNotNull(SafeModeGate.readReason(safeDir))
            SafeModeGate.clear(safeDir)
            assertFalse(SafeModeGate.isActive(safeDir))
        } finally {
            safeDir.deleteRecursively()
        }
    }

    @Test
    fun packRegistryV2CancelUnlinkManualAndOrphanDeps() {
        val root = Files.createTempDirectory("yg-pack-").toFile()
        try {
            val cas = CasStore(root)
            val reg = PackRegistryV2(root, cas)
            val p1 = "console.log('quark-v1')".toByteArray()
            val dep = "console.log('dep')".toByteArray()
            val s1 = CasStore.sha256Hex(p1)
            val sd = CasStore.sha256Hex(dep)

            // Cancelled install leaves registry untouched.
            val cancelled = reg.installTransactional(
                "official.starter",
                "1.0.0",
                "k1",
                listOf(PackLockEntryV2("provider.quark", "Quark", "1.0.0", "js", s1, p1)),
                isCancelled = { true },
            )
            assertTrue(cancelled.isFailure)
            assertTrue(reg.entries().isEmpty())

            val ok1 = reg.installTransactional(
                "official.starter",
                "1.0.0",
                "k1",
                listOf(
                    PackLockEntryV2("provider.quark", "Quark", "1.0.0", "js", s1, p1, dependencies = listOf("lib.helper")),
                    PackLockEntryV2("lib.helper", "Helper", "1.0.0", "js", sd, dep, optional = true),
                    PackLockEntryV2("provider.manual", "Manual", "1.0.0", "js", "0".repeat(64), payload = null, manualDownloadUrl = "https://example.org/manual"),
                ),
                upgradeNotice = "欢迎使用整合包",
            )
            assertTrue(ok1.isSuccess)
            assertEquals(1, reg.pendingManualDownloads().size)
            assertEquals(1, reg.postUpgradeNotices().size)

            reg.unlinkFromPack("official.starter", "provider.quark")
            assertEquals(ExtensionOrigin.USER, reg.entries()["provider.quark"]?.origin)

            val p2 = "console.log('quark-v2')".toByteArray()
            val diff = reg.computePackDiff(
                "official.starter",
                "2.0.0",
                listOf(PackLockEntryV2("provider.quark", "Quark", "2.0.0", "js", CasStore.sha256Hex(p2), p2)),
            )
            assertEquals(listOf("provider.quark"), diff.skippedUnlinked)

            reg.upsertUserEntry(ExtensionEntryV3("lib.orphan", "Orphan", "1.0.0", "js", ExtensionOrigin.AUTO_DEP, sd))
            assertEquals(listOf("lib.orphan"), reg.findOrphanAutoDeps())
            assertEquals(listOf("lib.orphan"), reg.pruneOrphanAutoDeps())
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun revocationStoreVerifiesEd25519BlocksRevokedAndRejectsDowngrade() {
        val kp = KeyPairGenerator.getInstance("Ed25519").generateKeyPair()
        val spki = kp.public.encoded
        val rawPub = spki.copyOfRange(spki.size - 32, spki.size)
        val store = RevocationStore(mapOf("official-2026" to rawPub))

        fun sign(payload: ByteArray): String {
            val sig = Signature.getInstance("Ed25519").run {
                initSign(kp.private)
                update(payload)
                sign()
            }
            return Base64.getEncoder().encodeToString(sig)
        }

        val payloadV2 = """{"version":2,"revokedKeyIds":["bad-key"],"revokedSha256":["deadbeef"],"revokedPluginIds":["evil.ext"]}"""
            .toByteArray(Charsets.UTF_8)
        assertTrue(store.apply(SignedRevocationList("official-2026", payloadV2, sign(payloadV2))).isSuccess)

        assertTrue(store.checkAllowed("good.ext", "bad-key", "0000") is GrantDecision.Deny)
        assertTrue(store.checkAllowed("good.ext", "good-key", "deadbeef") is GrantDecision.Deny)
        assertTrue(store.checkAllowed("evil.ext", "good-key", "0000") is GrantDecision.Deny)
        assertTrue(store.checkAllowed("good.ext", "good-key", "1111") is GrantDecision.Allow)

        // Tampered payload must be rejected.
        val tampered = """{"version":99,"revokedKeyIds":[]}""".toByteArray(Charsets.UTF_8)
        assertTrue(store.apply(SignedRevocationList("official-2026", tampered, sign(payloadV2))).isFailure)

        // Version downgrade must be rejected.
        val payloadV1 = """{"version":1,"revokedKeyIds":[]}""".toByteArray(Charsets.UTF_8)
        assertTrue(store.apply(SignedRevocationList("official-2026", payloadV1, sign(payloadV1))).isFailure)
    }
}
