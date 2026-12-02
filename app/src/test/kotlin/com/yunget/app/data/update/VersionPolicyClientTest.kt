package com.yunget.app.data.update

import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.TimeUnit

class VersionPolicyClientTest {

    @Test
    fun `parses all five active policy levels and ok`() {
        val cases = listOf(
            "ok" to VersionPolicyStatus.OK,
            "optional" to VersionPolicyStatus.OPTIONAL,
            "warn" to VersionPolicyStatus.WARN,
            "restrict" to VersionPolicyStatus.RESTRICT,
            "block" to VersionPolicyStatus.BLOCK,
            "retire" to VersionPolicyStatus.RETIRE,
        )
        for ((wire, expected) in cases) {
            val json = """
                {
                  "status": "$wire",
                  "title": "安全修复更新",
                  "message": "请升级到 2.8.0",
                  "targetVersion": "2.8.0",
                  "downloadUrl": "https://yunget.yunl.us.ci/download/",
                  "allowBackupExport": true,
                  "ttlSeconds": 300
                }
            """.trimIndent()
            val verdict = VersionPolicyClient.parseVerdict(json)
            assertEquals("status=$wire", expected, verdict.status)
            assertEquals("安全修复更新", verdict.title)
            assertEquals("请升级到 2.8.0", verdict.message)
            assertEquals("2.8.0", verdict.targetVersion)
            assertEquals("https://yunget.yunl.us.ci/download/", verdict.downloadUrl)
            assertTrue(verdict.allowBackupExport)
            assertEquals(300L, verdict.ttlSeconds)
        }
    }

    @Test
    fun `applies safe defaults and ignores insecure download urls`() {
        val warnDefaults = VersionPolicyClient.parseVerdict("""{"status":"WARN"}""")
        assertEquals(VersionPolicyStatus.WARN, warnDefaults.status)
        assertEquals("", warnDefaults.title)
        assertEquals("", warnDefaults.message)
        assertEquals("", warnDefaults.targetVersion)
        assertEquals("", warnDefaults.downloadUrl)
        assertTrue(warnDefaults.allowBackupExport)
        assertEquals(VersionPolicyClient.DEFAULT_TTL_SECONDS, warnDefaults.ttlSeconds)
        assertEquals(VersionPolicyClient.DEFAULT_TITLE, warnDefaults.displayTitle())
        assertEquals(VersionPolicyClient.DEFAULT_DOWNLOAD_URL, warnDefaults.effectiveDownloadUrl())

        val blockWithHttp = VersionPolicyClient.parseVerdict(
            """{"status":"block","title":null,"downloadUrl":"http://insecure.example.com/a.apk","allowBackupExport":false,"ttlSeconds":5}"""
        )
        assertEquals(VersionPolicyStatus.BLOCK, blockWithHttp.status)
        assertEquals("", blockWithHttp.title)
        assertEquals("", blockWithHttp.downloadUrl)
        assertFalse(blockWithHttp.allowBackupExport)
        assertEquals(VersionPolicyClient.MIN_TTL_SECONDS, blockWithHttp.ttlSeconds)
    }

    @Test
    fun `malformed empty or unknown status degrades fail-open to OK`() {
        val invalidInputs = listOf(
            null,
            "",
            "   ",
            "not-json",
            "[]",
            """{"status":"unknown_level"}""",
            "{broken",
        )
        for (raw in invalidInputs) {
            val verdict = VersionPolicyClient.parseVerdict(raw)
            assertEquals("input=$raw", VersionPolicyStatus.OK, verdict.status)
            assertTrue(verdict.allowBackupExport)
            assertTrue(verdict.ttlSeconds >= VersionPolicyClient.MIN_TTL_SECONDS)
        }
    }

    @Test
    fun `endpoint sends expected query and headers and fails open on server error`() {
        val server = MockWebServer()
        server.start()
        try {
            server.enqueue(
                MockResponse()
                    .setResponseCode(200)
                    .setBody("""{"status":"restrict","title":"安全更新","message":"请更新","ttlSeconds":600}""")
            )
            val client = OkHttpClient.Builder()
                .connectTimeout(2, TimeUnit.SECONDS)
                .readTimeout(2, TimeUnit.SECONDS)
                .build()
            val base = server.url("").toString().trimEnd('/')

            val verdict = VersionPolicyClient.fetchFromEndpoint(
                baseUrl = base,
                versionName = "2.7.50",
                seed = "seed123",
                client = client,
            )
            assertEquals(VersionPolicyStatus.RESTRICT, verdict.status)
            assertEquals(600L, verdict.ttlSeconds)

            val req = server.takeRequest()
            assertEquals("/api/version-policy?platform=android&version=2.7.50&seed=seed123", req.path)
            assertEquals("android", req.getHeader("X-YunGet-Platform"))
            assertEquals("2.7.50", req.getHeader("X-YunGet-Version"))
            assertEquals("seed123", req.getHeader("X-YunGet-Seed"))

            server.enqueue(MockResponse().setResponseCode(503).setBody("unavailable"))
            val degraded = VersionPolicyClient.fetchFromEndpoint(
                baseUrl = base,
                versionName = "2.7.50",
                seed = "seed123",
                client = client,
            )
            assertEquals(VersionPolicyStatus.OK, degraded.status)
            assertTrue(degraded.allowBackupExport)
        } finally {
            server.shutdown()
        }
    }
}
