package com.yunget.app.data.plugin.wasm

import com.yunget.app.data.plugin.kernel.CapabilityGranter
import com.yunget.app.data.plugin.kernel.GrantPolicy
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class WasmContractTest {

    private fun loadOfficialWasm(dirName: String): ByteArray {
        val candidates = listOf(
            File("../YunGet-Plugins/plugins/$dirName/plugin.wasm"),
            File("../../YunGet-Plugins/plugins/$dirName/plugin.wasm"),
            File("c:/Users/38476/Desktop/yunluo/YunGet-Plugins/plugins/$dirName/plugin.wasm"),
        )
        val file = candidates.firstOrNull { it.isFile }
            ?: error("official wasm binary not found for $dirName")
        return file.readBytes()
    }

    @Test
    fun officialFilenameSanitizerMatchesContract() {
        val rt = WasmPluginRuntime(
            pluginId = "wasm.filename-sanitizer",
            wasmBytes = loadOfficialWasm("wasm.filename-sanitizer"),
            granter = CapabilityGranter(),
        )
        assertTrue(rt.manifest().contains("wasm.filename-sanitizer"))

        val r1 = JSONObject(rt.invoke("sanitizeFilename", """{"name":"CON.txt"}"""))
        assertTrue(r1.getBoolean("ok"))
        assertEquals("_CON.txt", r1.getString("sanitized"))
        assertTrue(r1.getBoolean("changed"))

        val r2 = JSONObject(rt.invoke("sanitizeFilename", """{"name":"a<b>c:d\"e/f\\g|h?i*j.  "}"""))
        assertTrue(r2.getBoolean("ok"))
        assertEquals("a_b_c_d_e_f_g_h_i_j", r2.getString("sanitized"))

        val v1 = JSONObject(rt.invoke("detectVolumeGroup", """{"name":"movie.part03.rar"}"""))
        assertTrue(v1.getBoolean("isMultiVolume"))
        assertEquals("movie", v1.getString("baseName"))
        assertEquals(3, v1.getInt("partIndex"))
        assertEquals("rar_part", v1.getString("format"))

        val v2 = JSONObject(rt.invoke("detectVolumeGroup", """{"name":"archive.7z.002"}"""))
        assertTrue(v2.getBoolean("isMultiVolume"))
        assertEquals("archive", v2.getString("baseName"))
        assertEquals(2, v2.getInt("partIndex"))
        assertEquals("7z_split", v2.getString("format"))

        val v3 = JSONObject(rt.invoke("detectVolumeGroup", """{"name":"video.mkv"}"""))
        assertFalse(v3.getBoolean("isMultiVolume"))
    }

    @Test
    fun officialLinkFingerprintMatchesContractAndEnforcesGrants() {
        val granter = CapabilityGranter().apply {
            setPolicy(
                GrantPolicy(
                    pluginId = "wasm.link-fingerprint",
                    allowedHttpHosts = setOf(".quark.cn"),
                )
            )
        }
        val rt = WasmPluginRuntime(
            pluginId = "wasm.link-fingerprint",
            wasmBytes = loadOfficialWasm("wasm.link-fingerprint"),
            granter = granter,
            hostHandler = { _, url -> "status=ok:$url".toByteArray(Charsets.UTF_8) },
        )

        val f1 = JSONObject(rt.invoke("fingerprint", """{"url":"HTTPS://PAN.QUARK.CN/s/abc123?utm_source=x&pwd=9999&spm=1#top"}"""))
        val f2 = JSONObject(rt.invoke("fingerprint", """{"url":"https://pan.quark.cn/s/abc123?pwd=9999"}"""))
        assertEquals("https://pan.quark.cn/s/abc123?pwd=9999", f1.getString("normalized"))
        assertEquals(f1.getString("sha256"), f2.getString("sha256"))
        assertEquals(64, f1.getString("sha256").length)

        val okProbe = JSONObject(rt.invoke("hostProbe", """{"url":"https://pan.quark.cn/s/abc123"}"""))
        assertTrue(okProbe.getBoolean("ok"))

        val denyProbe = JSONObject(rt.invoke("hostProbe", """{"url":"https://evil.example.com/steal"}"""))
        assertFalse(denyProbe.getBoolean("ok"))
        assertEquals("capability_denied", denyProbe.getString("error"))

        val ssrfProbe = JSONObject(rt.invoke("hostProbe", """{"url":"http://127.0.0.1:8080/secret"}"""))
        assertFalse(ssrfProbe.getBoolean("ok"))
        assertEquals("capability_denied", ssrfProbe.getString("error"))
    }
}
