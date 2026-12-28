package com.yunget.app.data.plugin

import com.yunget.app.data.download.EngineLayerPipeline
import dev.turbodl.plugin.js.JsCapability
import dev.turbodl.plugin.runtime.ext.ProviderAdapter
import dev.turbodl.plugin.runtime.ext.ProviderDescriptor
import dev.turbodl.plugin.runtime.ext.WebViewScriptContribution
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class PluginM2GuardTest {

    @get:Rule
    val tmp = TemporaryFolder()

    @Test
    fun `grant store keeps minimal defaults and isolates per-plugin opt-in grants`() {
        val store = PluginGrantStore(File(tmp.root, "grants.json"))
        val defaultsA = store.effectiveGrants("plugin.a")
        assertEquals(PluginGrantStore.MINIMAL_GRANTS, defaultsA)
        assertFalse(JsCapability.STORAGE in defaultsA)
        assertFalse(JsCapability.TIMER in defaultsA)
        assertFalse(JsCapability.ACCOUNT in defaultsA)
        assertFalse(JsCapability.STRATEGY in defaultsA)

        // Approving storage + strategy for plugin.a MUST NOT leak to plugin.b or enable ENV
        store.setGrant("plugin.a", JsCapability.STORAGE, true)
        store.setGrant("plugin.a", JsCapability.STRATEGY, true)
        store.setGrant("plugin.a", JsCapability.ENV, true)

        val grantedA = store.effectiveGrants("plugin.a")
        assertTrue(JsCapability.STORAGE in grantedA)
        assertTrue(JsCapability.STRATEGY in grantedA)
        assertFalse(JsCapability.ENV in grantedA)
        assertEquals(PluginGrantStore.MINIMAL_GRANTS, store.effectiveGrants("plugin.b"))

        // Pending capabilities reports only ungranted opt-in items
        val pending = store.pendingCapabilities("plugin.a", listOf("http", "storage", "account", "ui"))
        assertEquals(listOf(JsCapability.ACCOUNT, JsCapability.UI), pending)
    }

    @Test
    fun `cloud provider registry enforces pureHost mode and plugin priority override`() {
        val fakePlugin = object : ProviderAdapter {
            override val descriptor = ProviderDescriptor(
                id = "quark",
                name = "夸克插件版",
                matchPatterns = listOf("https://pan.quark.cn/s/*"),
                capabilities = setOf("share", "noSaveDirect"),
            )
            override fun invokeOperation(operation: String, payload: Map<String, Any?>): Map<String, Any?> = emptyMap()
        }

        val pure = CloudProviderRegistry(pureHostMode = true, pluginAdaptersProvider = { listOf(fakePlugin) })
        pure.registerBuiltin(CloudProviderRegistry.BuiltinProviderSpec("baidu", "百度内置", listOf("https://pan.baidu.com/s/*")))
        assertNull("PureHost must ignore built-in providers", pure.findById("baidu"))
        assertEquals("夸克插件版", pure.matchByUrl("https://pan.quark.cn/s/abc123")?.name)

        val compat = CloudProviderRegistry(pureHostMode = false, pluginAdaptersProvider = { listOf(fakePlugin) })
        compat.registerBuiltin(CloudProviderRegistry.BuiltinProviderSpec("quark", "夸克内置", listOf("https://pan.quark.cn/s/*")))
        compat.registerBuiltin(CloudProviderRegistry.BuiltinProviderSpec("baidu", "百度内置", listOf("https://pan.baidu.com/s/*")))
        val matchedQuark = compat.matchByUrl("https://pan.quark.cn/s/xyz")
        assertNotNull(matchedQuark)
        assertTrue("Plugin must override builtin with same id/pattern", matchedQuark!!.fromPlugin)
        assertEquals("夸克插件版", matchedQuark.name)
        assertFalse(compat.findById("baidu")!!.fromPlugin)
    }

    @Test
    fun `webview userscript bridge enforces match rules ssrf guard and global kill switch`() {
        val ext = object : WebViewScriptContribution {
            override val pluginId = "test.plugin"
            override val id = "helper.demo"
            override val matches = listOf("https://pan.example.com/s/*")
            override val runAt = "document-end"
            override val script = "window.__demo = 1;"
            override fun onBridgeMessage(payload: Map<String, Any?>): Map<String, Any?> =
                mapOf("echo" to payload["k"])
        }
        val bridge = WebViewUserScriptBridge(scriptsProvider = { listOf(ext) })
        WebViewUserScriptBridge.setGlobalEnabled(true)

        assertEquals(1, bridge.matchingScripts("https://pan.example.com/s/123", "document-end").size)
        assertEquals(0, bridge.matchingScripts("https://other.example.com/s/123", "document-end").size)
        assertEquals(0, bridge.matchingScripts("http://127.0.0.1/s/123", "document-end").size)
        assertEquals("ok", bridge.dispatchBridgeMessage("helper.demo", """{"k":"ok"}""")?.get("echo"))

        WebViewUserScriptBridge.setGlobalEnabled(false)
        assertEquals(0, bridge.matchingScripts("https://pan.example.com/s/123", "document-end").size)
        assertEquals("", bridge.buildInjectionBundle("https://pan.example.com/s/123", "document-end"))
        assertNull(bridge.dispatchBridgeMessage("helper.demo", """{"k":"ok"}"""))
        WebViewUserScriptBridge.setGlobalEnabled(true)
    }

    @Test
    fun `engine layer pipeline rejects loopback private and non-http urls`() {
        assertTrue(EngineLayerPipeline.isAllowedHttpUrl("https://cdn.example.com/file.bin"))
        assertFalse(EngineLayerPipeline.isAllowedHttpUrl("file:///etc/passwd"))
        assertFalse(EngineLayerPipeline.isAllowedHttpUrl("http://127.0.0.1:8080/a"))
        assertFalse(EngineLayerPipeline.isAllowedHttpUrl("http://localhost/a"))
        assertFalse(EngineLayerPipeline.isAllowedHttpUrl("http://192.168.1.2/a"))
        assertFalse(EngineLayerPipeline.isAllowedHttpUrl("http://10.0.0.5/a"))
        assertFalse(EngineLayerPipeline.isAllowedHttpUrl("http://172.16.0.9/a"))
    }
}
