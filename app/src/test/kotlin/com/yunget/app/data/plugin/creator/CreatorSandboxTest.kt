package com.yunget.app.data.plugin.creator

import com.yunget.app.data.plugin.kernel.CapabilityGranter
import com.yunget.app.data.plugin.kernel.GrantDecision
import com.yunget.app.data.plugin.kernel.GrantPolicy
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class CreatorSandboxTest {

    @Test
    fun gateDefaultsOffAndBlocksAllExternalBypasses() {
        val gate = CreatorModeGate()
        assertFalse(gate.isEnabled())
        for (src in listOf("plugin_manifest", "ygpack", "cli_flag", "env", "mcp_request", "chat_prompt")) {
            assertTrue(gate.tryOverrideFromExternal(src).isFailure)
        }
        assertFalse(gate.isEnabled())
    }

    @Test
    fun sandboxInterceptsRealAccountUntrustedNativeAndAliasInheritance() {
        val sandbox = CreatorSandbox()
        assertTrue(sandbox.fakeAccounts.all { it.synthetic })
        assertTrue(sandbox.readRealAccount("draft.ext", "quark", "real-1").isFailure)
        assertTrue(sandbox.executeNativeArtifact("draft.ext", "evil.so").isFailure)

        val granter = CapabilityGranter().apply {
            setPolicy(GrantPolicy(pluginId = "provider.quark", allowedAccounts = mapOf("quark" to setOf("real-1"))))
        }
        sandbox.aliases.register("redirect.quark", "provider.quark")
        val aliasDecision = sandbox.checkAliasAccess(granter, "redirect.quark", "quark", "real-1")
        assertTrue(aliasDecision is GrantDecision.Deny)

        assertEquals(3, sandbox.waterfall.summary()["denied"])
    }
}
