package com.yunget.app.data.backup

import kotlinx.coroutines.runBlocking
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import javax.crypto.AEADBadTagException

class WebDavBackupTest {
    private data class RecordedRequest(
        val method: String,
        val ifMatch: String?,
        val ifNoneMatch: String?,
        val ifUnmodifiedSince: String?,
    )

    private fun snapshot(label: String = "a"): JSONObject = JSONObject()
        .put("app", "yunget_auth_backup")
        .put("version", 1)
        .put("accounts", JSONArray().put(label))

    private fun fakeClient(
        handler: (RecordedRequest) -> Pair<Int, Pair<Map<String, String>, String>>,
    ): Pair<OkHttpClient, MutableList<RecordedRequest>> {
        val requests = mutableListOf<RecordedRequest>()
        val client = OkHttpClient.Builder()
            .addInterceptor(Interceptor { chain ->
                val req = chain.request()
                val rec = RecordedRequest(
                    method = req.method,
                    ifMatch = req.header("If-Match"),
                    ifNoneMatch = req.header("If-None-Match"),
                    ifUnmodifiedSince = req.header("If-Unmodified-Since"),
                )
                requests += rec
                val (code, headersAndBody) = handler(rec)
                val (headers, body) = headersAndBody
                val builder = Response.Builder()
                    .request(req)
                    .protocol(Protocol.HTTP_1_1)
                    .code(code)
                    .message("HTTP $code")
                    .body(body.toResponseBody("application/octet-stream".toMediaType()))
                headers.forEach { (k, v) -> builder.header(k, v) }
                builder.build()
            })
            .build()
        return client to requests
    }

    @Test
    fun `shared crypto round trips a synthetic snapshot with fresh salts`() {
        val snapshot = """{"app":"yunget_auth_backup","version":1,"accounts":[]}"""
        val first = AuthCrypto.encrypt(snapshot, "example-passphrase")
        val second = AuthCrypto.encrypt(snapshot, "example-passphrase")
        assertNotEquals(first, second)
        assertTrue(AuthCrypto.isEncrypted(first))
        assertFalse(first.contains("accounts"))
        assertEquals(snapshot, AuthCrypto.decrypt(first, "example-passphrase"))
        assertThrows(AEADBadTagException::class.java) { AuthCrypto.decrypt(first, "different-passphrase") }
    }

    @Test
    fun `requires a complete HTTPS file URL with credentials supplied separately`() {
        assertThrows(IllegalArgumentException::class.java) { WebDavBackup("http://example.com/file", "", "") }
        assertThrows(IllegalArgumentException::class.java) { WebDavBackup("https://user@example.com/file", "", "") }
        assertThrows(IllegalArgumentException::class.java) { WebDavBackup("https://example.com/folder/", "", "") }
        WebDavBackup("https://example.com/folder/backup", "user", "test")
    }

    @Test
    fun `uploads safely when server omits ETag like Nutstore`() = runBlocking {
        val encryptedExisting = AuthCrypto.encrypt(snapshot("old").toString(), "test-pass-123")
        val (client, requests) = fakeClient { req ->
            when (req.method) {
                "GET" -> 200 to (emptyMap<String, String>() to encryptedExisting)
                "PUT" -> 204 to (emptyMap<String, String>() to "")
                else -> error("unexpected method ${req.method}")
            }
        }
        val backup = WebDavBackup("https://dav.example.com/yunget/backup.enc", "user", "pass", client)
        backup.upload(snapshot("new"), "test-pass-123")
        assertEquals(2, requests.size)
        assertEquals("PUT", requests[1].method)
        assertNull(requests[1].ifMatch)
        assertNull(requests[1].ifUnmodifiedSince)
    }

    @Test
    fun `uses If-Unmodified-Since when ETag is absent and Last-Modified is present`() = runBlocking {
        val encryptedExisting = AuthCrypto.encrypt(snapshot("old").toString(), "test-pass-123")
        val lastMod = "Wed, 21 Oct 2015 07:28:00 GMT"
        val (client, requests) = fakeClient { req ->
            when (req.method) {
                "GET" -> 200 to (mapOf("Last-Modified" to lastMod) to encryptedExisting)
                "PUT" -> 200 to (emptyMap<String, String>() to "")
                else -> error("unexpected method ${req.method}")
            }
        }
        val backup = WebDavBackup("https://dav.example.com/yunget/backup.enc", "user", "pass", client)
        backup.upload(snapshot("new"), "test-pass-123")
        assertEquals(2, requests.size)
        assertNull(requests[1].ifMatch)
        assertEquals(lastMod, requests[1].ifUnmodifiedSince)
    }

    @Test
    fun `falls back to unconditional PUT when server rejects If-Unmodified-Since with 501`() = runBlocking {
        val encryptedExisting = AuthCrypto.encrypt(snapshot("old").toString(), "test-pass-123")
        val lastMod = "Wed, 21 Oct 2015 07:28:00 GMT"
        var putCalls = 0
        val (client, requests) = fakeClient { req ->
            when (req.method) {
                "GET" -> 200 to (mapOf("Last-Modified" to lastMod) to encryptedExisting)
                "PUT" -> {
                    putCalls++
                    if (putCalls == 1) 501 to (emptyMap<String, String>() to "")
                    else 204 to (emptyMap<String, String>() to "")
                }
                else -> error("unexpected method ${req.method}")
            }
        }
        val backup = WebDavBackup("https://dav.example.com/yunget/backup.enc", "user", "pass", client)
        backup.upload(snapshot("new"), "test-pass-123")
        assertEquals(3, requests.size)
        assertEquals(lastMod, requests[1].ifUnmodifiedSince)
        assertNull(requests[2].ifUnmodifiedSince)
    }

    @Test
    fun `reports conflict when If-Unmodified-Since returns 412`() {
        val encryptedExisting = AuthCrypto.encrypt(snapshot("old").toString(), "test-pass-123")
        val lastMod = "Wed, 21 Oct 2015 07:28:00 GMT"
        val (client, _) = fakeClient { req ->
            when (req.method) {
                "GET" -> 200 to (mapOf("Last-Modified" to lastMod) to encryptedExisting)
                "PUT" -> 412 to (emptyMap<String, String>() to "")
                else -> error("unexpected method ${req.method}")
            }
        }
        val backup = WebDavBackup("https://dav.example.com/yunget/backup.enc", "user", "pass", client)
        val err = assertThrows(IllegalStateException::class.java) {
            runBlocking { backup.upload(snapshot("new"), "test-pass-123") }
        }
        assertTrue(err.message.orEmpty().contains("远端备份已变化"))
    }

    @Test
    fun `refuses to overwrite remote backup without ETag when password is wrong`() {
        val encryptedExisting = AuthCrypto.encrypt(snapshot("old").toString(), "right-pw")
        val (client, requests) = fakeClient { req ->
            when (req.method) {
                "GET" -> 200 to (emptyMap<String, String>() to encryptedExisting)
                "PUT" -> error("PUT must not be executed when decryption fails")
                else -> error("unexpected method ${req.method}")
            }
        }
        val backup = WebDavBackup("https://dav.example.com/yunget/backup.enc", "user", "pass", client)
        assertThrows(AEADBadTagException::class.java) {
            runBlocking { backup.upload(snapshot("new"), "wrong-pw") }
        }
        assertEquals(1, requests.size)
        assertEquals("GET", requests[0].method)
    }

    @Test
    fun `keeps If-Match for strong ETag and retries unchanged weak ETag on 412`() = runBlocking {
        val encryptedExisting = AuthCrypto.encrypt(snapshot("old").toString(), "test-pass-123")
        var putCalls = 0
        val (strongClient, strongRequests) = fakeClient { req ->
            when (req.method) {
                "GET" -> 200 to (mapOf("ETag" to "\"abc123\"") to encryptedExisting)
                "PUT" -> 204 to (emptyMap<String, String>() to "")
                else -> error("unexpected method ${req.method}")
            }
        }
        WebDavBackup("https://dav.example.com/yunget/backup.enc", "user", "pass", strongClient)
            .upload(snapshot("new"), "test-pass-123")
        assertEquals("\"abc123\"", strongRequests[1].ifMatch)

        val (weakClient, weakRequests) = fakeClient { req ->
            when (req.method) {
                "GET" -> 200 to (mapOf("ETag" to "W/\"weak1\"") to encryptedExisting)
                "PUT" -> {
                    putCalls++
                    if (putCalls == 1) 412 to (emptyMap<String, String>() to "")
                    else 204 to (emptyMap<String, String>() to "")
                }
                else -> error("unexpected method ${req.method}")
            }
        }
        WebDavBackup("https://dav.example.com/yunget/backup.enc", "user", "pass", weakClient)
            .upload(snapshot("new"), "test-pass-123")
        assertEquals("W/\"weak1\"", weakRequests[1].ifMatch)
        assertNull(weakRequests[3].ifMatch)
    }
}
