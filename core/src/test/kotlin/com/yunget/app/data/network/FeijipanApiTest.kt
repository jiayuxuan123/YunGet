package com.yunget.app.data.network

import kotlinx.coroutines.runBlocking
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class FeijipanApiTest {
    @Test
    fun `url encoding works with UTF-8 charset name and special characters`() = runBlocking {
        val capturedUrls = mutableListOf<String>()
        val fakeClient = OkHttpClient.Builder()
            .addInterceptor(Interceptor { chain ->
                val url = chain.request().url.toString()
                capturedUrls += url
                val body = when {
                    url.contains("/ws/getUuid") -> """{"code":200,"uuid":"dev_uuid_123456"}"""
                    url.contains("/ws/recommend/list") -> """{"code":200,"status":0,"list":[]}"""
                    else -> """{"code":200}"""
                }
                Response.Builder()
                    .request(chain.request())
                    .protocol(Protocol.HTTP_1_1)
                    .code(200)
                    .message("OK")
                    .body(body.toResponseBody("application/json".toMediaType()))
                    .build()
            })
            .build()

        val api = FeijipanApi { fakeClient }
        val result = api.open(shareId = "share123", code = "ab cd+中")
        assertEquals(200, result.optInt("code"))
        val listUrl = capturedUrls.first { it.contains("/ws/recommend/list") }
        assertTrue(
            "Expected UTF-8 percent-encoded code in URL, got: $listUrl",
            listUrl.contains("code=ab+cd%2B%E4%B8%AD") || listUrl.contains("code=ab%20cd%2B%E4%B8%AD"),
        )
    }
}
