package com.yunget.app.data.network

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class NativeExternalDriveApisTest {

    @Test
    fun registrySupportsAllSixFormerWebDrivesPlusFeijipan() {
        for (id in listOf("feijipan", "aliyun", "tianyi", "pikpak", "weiyun", "wopan", "ctfile")) {
            assertTrue("Expected $id to be native-supported", NativeExternalDriveRegistry.isNativeSupported(id))
        }
        for (id in listOf("aliyun", "tianyi", "pikpak", "weiyun", "wopan", "ctfile")) {
            assertNotNull("Expected native client for $id", NativeExternalDriveRegistry.clientFor(id))
        }
    }

    @Test
    fun weiyunGtkPrefersWyctokenAndFallsBackToSkeyHash() {
        assertEquals("abc123token", computeWeiyunGtk("uin=o12345; wyctoken=abc123token; skey=@xyz"))
        val derived = computeWeiyunGtk("uin=o12345; p_skey=testKey123")
        assertTrue(derived.toLongOrNull() != null && derived != "5381")
        assertEquals("5381", computeWeiyunGtk("uin=o12345"))
    }

    @Test
    fun lanzouAjaxFallbackConvertsAjaxfileToAjaxm() {
        val api = LanzouApi()
        assertEquals(
            "https://wwbit.lanzoul.com/ajaxm.php?file=12345",
            api.ajaxFallbackUrl("https://wwbit.lanzoul.com/ajaxfile.php?file=12345"),
        )
        assertEquals(
            "https://wwbit.lanzoul.com/ajaxm.php?file=12345",
            api.ajaxFallbackUrl("https://wwbit.lanzoul.com/ajaxfiles.php?file=12345"),
        )
        assertNull(api.ajaxFallbackUrl("https://wwbit.lanzoul.com/ajaxm.php?file=12345"))
        assertEquals(
            "https://wwa.lanzouj.com/ajaxm.php?file=777",
            api.resolveAjaxUrl("<html>no ajax</html>", "https://wwa.lanzouj.com", "777", withPwd = true),
        )
    }
}
