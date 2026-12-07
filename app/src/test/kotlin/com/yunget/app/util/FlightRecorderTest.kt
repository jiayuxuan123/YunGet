package com.yunget.app.util

import com.yunget.app.data.analytics.analyticsRefinedErrorCategory
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.io.EOFException
import java.net.SocketException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import javax.net.ssl.SSLHandshakeException

class FlightRecorderTest {

    private class MemoryQuotaStore : BlackboxQuotaStore {
        var data: String? = null
        override fun read(): String? = data
        override fun write(value: String) {
            data = value
        }
        override fun clear() {
            data = null
        }
    }

    @Before
    fun setUp() {
        FlightRecorder.clearForTest()
    }

    @Test
    fun dedupsIdenticalBucketWithinFiveMinutesAndAllowsAfterWindow() {
        var now = 1_000_000L
        val gate = BlackboxQuotaGate(MemoryQuotaStore()) { now }

        assertTrue(gate.shouldEmit("task_anomaly", "quark", "network", "stuck_99"))
        // 5 分钟窗口内同桶去重
        now += 60_000L
        assertFalse(gate.shouldEmit("task_anomaly", "quark", "network", "stuck_99"))
        // 跨出 5 分钟窗口后重新放行
        now += 5 * 60_000L
        assertTrue(gate.shouldEmit("task_anomaly", "quark", "network", "stuck_99"))
        assertEquals(2, gate.currentDailyCount())
    }

    @Test
    fun enforcesDailyHardLimit30WithPriorityReservationAndPersistence() {
        var now = 10_000_000L
        val store = MemoryQuotaStore()
        val gate = BlackboxQuotaGate(store) { now }

        // 先用 http_anomaly（每次需 5 次触发阈值）灌满其配额上限 18 条
        var httpAccepted = 0
        for (i in 0 until 25) {
            val err = "http_${400 + i}"
            repeat(BlackboxQuotaGate.HTTP_NOISE_THRESHOLD - 1) {
                assertFalse(gate.shouldEmit("http_anomaly", "quark", "http_wire", err, 400 + i))
            }
            if (gate.shouldEmit("http_anomaly", "quark", "http_wire", err, 400 + i)) {
                httpAccepted++
            }
        }
        assertEquals(BlackboxQuotaGate.HTTP_ANOMALY_CEILING, httpAccepted)
        assertEquals(18, gate.currentDailyCount())

        // 模拟应用重启：用同一个 store 重建 Gate，日计数持久化生效
        val restartedGate = BlackboxQuotaGate(store) { now }
        assertEquals(18, restartedGate.currentDailyCount())
        // 低优先级 http_anomaly 已被截断，不再消耗高优先级配额
        repeat(BlackboxQuotaGate.HTTP_NOISE_THRESHOLD) {
            assertFalse(restartedGate.shouldEmit("http_anomaly", "baidu", "http_wire", "http_502", 502))
        }

        // 高优先级 task_anomaly / ui_freeze / app_crash 仍保留配额
        assertTrue(restartedGate.shouldEmit("task_anomaly", "quark", "network", "stuck_99"))
        assertTrue(restartedGate.shouldEmit("ui_freeze", "unknown", "ui", "anr_freeze"))

        // 剩余全部用最高优先级 app_crash 填到硬上限 30 条，第 31 条起一律拒绝
        var crashAccepted = 0
        for (i in 0 until 20) {
            if (restartedGate.shouldEmit("app_crash", "unknown", "startup", "crash_npe_$i")) {
                crashAccepted++
            }
        }
        assertEquals(10, crashAccepted)
        assertEquals(BlackboxQuotaGate.DAILY_HARD_LIMIT, restartedGate.currentDailyCount())
        assertFalse(restartedGate.shouldEmit("app_crash", "unknown", "startup", "oom"))

        // 超过 24 小时后配额自动重置
        now += BlackboxQuotaGate.DAY_WINDOW_MS + 1_000L
        assertTrue(restartedGate.shouldEmit("app_crash", "unknown", "startup", "oom"))
        assertEquals(1, restartedGate.currentDailyCount())
    }

    @Test
    fun suppressesHttpAnomalyUntilThreeOccurrencesWithinTwoMinutes() {
        var now = 5_000_000L
        val gate = BlackboxQuotaGate(MemoryQuotaStore()) { now }

        // 第 1、2 次抖动不上报
        assertFalse(gate.shouldEmit("http_anomaly", "xunlei", "http_wire", "timeout"))
        now += 30_000L
        assertFalse(gate.shouldEmit("http_anomaly", "xunlei", "http_wire", "timeout"))

        // 超过 2 分钟窗口后第 1 次被清零，重新计为第 1 次 -> 仍不触发
        now += BlackboxQuotaGate.HTTP_NOISE_WINDOW_MS + 1_000L
        assertFalse(gate.shouldEmit("http_anomaly", "xunlei", "http_wire", "timeout"))

        // 2 分钟内补满 5 次 -> 第 5 次放行 1 条
        repeat(BlackboxQuotaGate.HTTP_NOISE_THRESHOLD - 2) {
            now += 10_000L
            assertFalse(gate.shouldEmit("http_anomaly", "xunlei", "http_wire", "timeout"))
        }
        now += 10_000L
        assertTrue(gate.shouldEmit("http_anomaly", "xunlei", "http_wire", "timeout"))
        assertEquals(1, gate.currentDailyCount())
    }

    @Test
    fun classifiesHttpExceptionsStatusesAndSlowRequestsInInterceptor() {
        assertEquals("timeout", FlightRecorder.classifyHttpException(SocketTimeoutException("connect timed out")))
        assertEquals("dns", FlightRecorder.classifyHttpException(UnknownHostException("Unable to resolve host")))
        assertEquals("tls", FlightRecorder.classifyHttpException(SSLHandshakeException("Handshake failed")))
        assertEquals("eof", FlightRecorder.classifyHttpException(EOFException("unexpected end of stream")))
        assertEquals("reset", FlightRecorder.classifyHttpException(SocketException("Connection reset by peer")))
        assertEquals("http_502", FlightRecorder.classifyHttpStatus(502))

        // 验证拦截器对 502、timeout 和 >8000ms 慢请求的捕捉与脱敏
        var fakeNano = 1_000_000_000L
        var stepAdvanceNs = 0L
        var mode = "502"
        val client = OkHttpClient.Builder()
            .addInterceptor(FlightRecorder.httpInterceptor { fakeNano })
            .addInterceptor { chain ->
                fakeNano += stepAdvanceNs
                when (mode) {
                    "502" -> Response.Builder()
                        .request(chain.request())
                        .protocol(Protocol.HTTP_1_1)
                        .code(502)
                        .message("Bad Gateway")
                        .body("".toResponseBody())
                        .build()
                    "slow" -> Response.Builder()
                        .request(chain.request())
                        .protocol(Protocol.HTTP_1_1)
                        .code(200)
                        .message("OK")
                        .body("ok".toResponseBody())
                        .build()
                    else -> throw SocketTimeoutException("read timed out")
                }
            }
            .build()

        client.newCall(Request.Builder().url("https://pan.quark.cn/secret/file.zip?token=supersecret123").build()).execute().close()
        mode = "slow"
        stepAdvanceNs = 8_500_000_000L
        client.newCall(Request.Builder().url("https://d.pcs.baidu.com/file?bduss=mysecretcookie").build()).execute().close()
        mode = "timeout"
        stepAdvanceNs = 100_000_000L
        runCatching {
            client.newCall(Request.Builder().url("https://api.xunlei.com/v1/list").build()).execute()
        }

        val records = FlightRecorder.snapshot()
        assertEquals(3, records.size)
        assertEquals("http_502", records[0].error)
        assertEquals(502, records[0].httpStatus)
        assertEquals("quark", records[0].source)
        assertFalse(records[0].detail.contains("supersecret123"))
        assertFalse(records[0].detail.contains("file.zip"))

        assertEquals(BlackboxCategory.HTTP_SLOW, records[1].category)
        assertEquals("slow_http", records[1].error)
        assertEquals("baidu", records[1].source)
        assertFalse(records[1].detail.contains("mysecretcookie"))

        assertEquals(BlackboxCategory.HTTP_ERR, records[2].category)
        assertEquals("timeout", records[2].error)
        assertEquals("xunlei", records[2].source)
    }

    @Test
    fun inspectsAllFourTaskInvariantsAndRecordsBoundedRing() {
        val now = 2_000_000L
        val snapshots = listOf(
            // stuck_99: >=99% 且超过 30s 无进展
            TaskInspectionSnapshot(
                taskId = 1,
                source = "quark",
                stage = "network",
                downloadedBytes = 995L,
                totalBytes = 1000L,
                activeSinceMs = now - 40_000L,
                lastByteAdvanceAtMs = now - 35_000L,
            ),
            // zero_progress: 活跃 >=65s 零字节增长（在 45s 自动恢复窗口之后仍停滞）
            TaskInspectionSnapshot(
                taskId = 2,
                source = "baidu",
                stage = "network",
                downloadedBytes = 0L,
                totalBytes = 1_500L,
                activeSinceMs = now - 70_000L,
                lastByteAdvanceAtMs = now - 66_000L,
            ),
            // retry_loop: 60s 内失败 >=3 次
            TaskInspectionSnapshot(
                taskId = 3,
                source = "xunlei",
                stage = "probing",
                downloadedBytes = 100L,
                totalBytes = 1_000L,
                activeSinceMs = now - 10_000L,
                lastByteAdvanceAtMs = now - 5_000L,
                recentFailureTimestampsMs = listOf(now - 40_000L, now - 20_000L, now - 5_000L),
            ),
            // enospc: 剩余字节超过可用空间
            TaskInspectionSnapshot(
                taskId = 4,
                source = "direct",
                stage = "network",
                downloadedBytes = 100L,
                totalBytes = 5_000L,
                activeSinceMs = now - 2_000L,
                lastByteAdvanceAtMs = now - 1_000L,
            ),
        )

        val hits = FlightRecorder.inspectActiveTasks(
            snapshots = snapshots,
            freeCacheBytes = 2_000L,
            freeExtBytes = 10_000L,
            nowMs = now,
        )
        val errorsByTask = hits.associate { it.taskId to it.error }
        assertEquals("stuck_99", errorsByTask[1L])
        assertEquals("zero_progress", errorsByTask[2L])
        assertEquals("retry_loop", errorsByTask[3L])
        assertEquals("enospc", errorsByTask[4L])

        // 环形缓冲固定容量 200 条不溢出
        repeat(250) { idx ->
            FlightRecorder.record(BlackboxCategory.HTTP_ERR, "quark", "http_wire", "http_502", 502, "seq=$idx")
        }
        val ring = FlightRecorder.snapshot()
        assertEquals(200, ring.size)
        assertTrue(ring.last().detail.contains("seq=249"))
    }

    @Test
    fun filtersNoisyLogcatFoldsConsecutiveDuplicatesAndRedactsSecrets() {
        val raw = listOf(
            "--------- beginning of main",
            "05-12 10:00:01.100 W/Choreographer(1234): Skipped 45 frames!",
            "05-12 10:00:02.100 W/OkHttp(1234): request failed https://pan.quark.cn/file?token=secret999 cookie=abcdef12345678",
            "05-12 10:00:03.200 W/OkHttp(1234): request failed https://pan.quark.cn/other?sign=xyz987 cookie=abcdef12345678",
            "05-12 10:00:04.300 E/YunGet(1234): com.yunget.app.TurboDownloadManager failure",
        )
        val result = FlightRecorder.filterAndFoldLogcatLines(raw, maxLines = 30)
        assertEquals(2, result.size)
        assertTrue(result[0].contains("[×2]"))
        assertFalse(result[0].contains("secret999"))
        assertFalse(result[0].contains("abcdef12345678"))
        assertTrue(result[1].contains("TurboDownloadManager"))
    }

    @Test
    fun refinesLowCardinalityDownloadErrorCodes() {
        assertEquals("timeout", analyticsRefinedErrorCategory("SocketTimeoutException: read timed out", "quark"))
        assertEquals("dns", analyticsRefinedErrorCategory("UnknownHostException: api.quark.cn", "quark"))
        assertEquals("tls", analyticsRefinedErrorCategory("TLS handshake failed", "direct"))
        assertEquals("eof", analyticsRefinedErrorCategory("EOFException: unexpected end of stream", "baidu"))
        assertEquals("reset", analyticsRefinedErrorCategory("Connection reset by peer", "xunlei"))
        assertEquals("enospc", analyticsRefinedErrorCategory("ENOSPC: No space left on device", "direct"))
        assertEquals("policy_302", analyticsRefinedErrorCategory("302 redirect blocked by policy", "quark", 302))
    }
}
