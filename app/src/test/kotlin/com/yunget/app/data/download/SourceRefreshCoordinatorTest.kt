package com.yunget.app.data.download

import com.yunget.app.data.db.DownloadTaskEntity
import com.yunget.app.data.network.model.DownloadLink
import com.yunget.app.data.plugin.CloudProviderRegistry
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.atomic.AtomicInteger

class SourceRefreshCoordinatorTest {

    private fun task(
        id: Long = 1L,
        url: String = "https://cdn-a.example.com/file.bin?sig=old",
        platform: String = "quark",
        accountId: String = "acct-1",
        totalSize: Long = 1024L,
    ) = DownloadTaskEntity(
        id = id,
        url = url,
        fileName = "file.bin",
        totalSize = totalSize,
        downloadedSize = 256L,
        status = DownloadTaskEntity.STATUS_DOWNLOADING,
        platform = platform,
        sourceAccountId = accountId,
    )

    @Test
    fun concurrentMultiSegment403TriggersSingleflightRefreshOnce() = runBlocking {
        val coord = SourceRefreshCoordinator()
        val calls = AtomicInteger(0)
        val results = (1..6).map {
            async {
                coord.refreshSingleflight(
                    taskId = 42L,
                    previousUrl = "https://cdn-a.example.com/f?sig=1",
                    previousHeaders = mapOf("Authorization" to "Bearer old"),
                    httpStatus = 403,
                    reason = "token expired",
                ) {
                    calls.incrementAndGet()
                    delay(40L)
                    RefreshOutcome.Success(
                        url = "https://cdn-a.example.com/f?sig=2",
                        headers = emptyMap(),
                        source = "fixture",
                        link = DownloadLink("fid", "f", "https://cdn-a.example.com/f?sig=2", 1024L),
                    )
                }
            }
        }.awaitAll()

        assertEquals(1, calls.get())
        assertTrue(results.all { it is RefreshOutcome.Success && it.url.endsWith("sig=2") })
    }

    @Test
    fun duplicateUrlStopsImmediatelyAfterOne() = runBlocking {
        val coord = SourceRefreshCoordinator()
        val oldUrl = "https://cdn.example.com/stale.bin"
        val out = coord.refreshSingleflight(
            taskId = 7L,
            previousUrl = oldUrl,
            previousHeaders = emptyMap(),
            httpStatus = 403,
            reason = "expired",
        ) {
            RefreshOutcome.Success(
                url = oldUrl,
                headers = emptyMap(),
                source = "fixture",
                link = DownloadLink("fid", "f", oldUrl, 100L),
            )
        }
        assertTrue(out is RefreshOutcome.DuplicateUrl)
    }

    @Test
    fun crossOriginRefreshStripsSensitiveHeaders() {
        val out = SourceRefreshCoordinator.sanitizeHeadersForOrigin(
            oldUrl = "https://origin-a.example.com/a",
            newUrl = "https://origin-b.example.net/b",
            oldHeaders = mapOf(
                "Authorization" to "Bearer secret",
                "Cookie" to "sid=abc",
                "Proxy-Authorization" to "Basic xyz",
                "User-Agent" to "YunGet/test",
            ),
            returnedHeaders = emptyMap(),
        )
        assertFalse(out.containsKey("Authorization"))
        assertFalse(out.containsKey("Cookie"))
        assertFalse(out.containsKey("Proxy-Authorization"))
        assertEquals("YunGet/test", out["User-Agent"])
    }

    @Test
    fun partialDeletionIsBlockedAfterReplaceOrNonZeroBytesAcross10MiBBoundaries() {
        val coord = SourceRefreshCoordinator()
        // Fresh 0-byte unreplaced task may still downgrade.
        assertTrue(coord.canDeletePartialForFallback(1L, 0L))
        // Non-zero bytes: never delete (< / = / > 10 MiB).
        assertFalse(coord.canDeletePartialForFallback(1L, 2L * 1024 * 1024))
        assertFalse(coord.canDeletePartialForFallback(1L, 10L * 1024 * 1024))
        assertFalse(coord.canDeletePartialForFallback(1L, 12L * 1024 * 1024))
        // Even 0-byte task after source replacement must not delete.
        coord.markSourceReplaced(2L)
        assertFalse(coord.canDeletePartialForFallback(2L, 0L))
    }

    @Test
    fun retryAfter60sPrevents1500msFastRetry() {
        val coord = SourceRefreshCoordinator()
        val parsed = DownloadFailureClassifier.parseRetryAfterMs("Source rate limited (retry_after=60s); saved bytes retained")
        assertEquals(60_000L, parsed)
        assertFalse(coord.shouldFastRetryRateLimit(parsed, 1))
        assertTrue(coord.shouldFastRetryRateLimit(0L, 1))
        assertFalse(coord.shouldFastRetryRateLimit(0L, 2))
    }

    @Test
    fun implementedOnRefreshErrorIsNotSwallowedIntoGetDownloadLink() {
        var getLinkCalled = false
        val plugin = object : PluginProviderRefresher {
            override val providerId = "provider.quark"
            override fun isEnabled() = true
            override fun invoke(operation: String, payload: Map<String, Any?>): Map<String, Any?>? {
                if (operation == "onRefreshDownloadLink") {
                    throw RuntimeException("PERMANENT_REJECT: file deleted")
                }
                if (operation == "getDownloadLink") {
                    getLinkCalled = true
                }
                return null
            }
        }
        val out = SourceRefreshCoordinator.invokePluginRefresh(
            plugin = plugin,
            task = task(),
            ref = TaskRefreshReference(platform = "quark", mode = TaskRefreshReference.MODE_DRIVE, fileId = "f1"),
            previousHeaders = emptyMap(),
            httpStatus = 403,
            reason = "expired",
        )
        assertTrue(out is RefreshOutcome.PermanentReject)
        assertFalse(getLinkCalled)
    }

    @Test
    fun unimplementedOnRefreshReconstructsQuarkShareWithResolveShareAndBoundAccount() {
        val ops = mutableListOf<String>()
        var capturedAccount = ""
        val plugin = object : PluginProviderRefresher {
            override val providerId = "provider.quark"
            override fun isEnabled() = true
            override fun invoke(operation: String, payload: Map<String, Any?>): Map<String, Any?>? {
                ops.add(operation)
                return when (operation) {
                    "onRefreshDownloadLink" -> throw MethodNotImplementedException("does not implement 'onRefreshDownloadLink'")
                    "resolveShare" -> mapOf("stoken" to "fresh-stoken", "fidToken" to "fresh-fid-token")
                    "getDownloadLink" -> {
                        capturedAccount = payload["accountId"]?.toString().orEmpty()
                        assertEquals("fresh-stoken", payload["stoken"])
                        mapOf("downloadUrl" to "https://cdn.example.com/fresh.bin", "size" to 1024L)
                    }
                    else -> null
                }
            }
        }
        val out = SourceRefreshCoordinator.invokePluginRefresh(
            plugin = plugin,
            task = task(accountId = "acct-bound-7"),
            ref = TaskRefreshReference(
                platform = "quark",
                mode = TaskRefreshReference.MODE_SHARE,
                fileId = "f1",
                shareId = "s123",
                expectedSize = 1024L,
            ),
            previousHeaders = emptyMap(),
            httpStatus = 403,
            reason = "expired",
        )
        assertTrue(out is RefreshOutcome.Success)
        assertEquals(listOf("onRefreshDownloadLink", "resolveShare", "getDownloadLink"), ops)
        assertEquals("acct-bound-7", capturedAccount)
    }

    @Test
    fun legacyLanzouWithoutShareIdStopsWithMissingContextInsteadOfEchoingStaleUrl() {
        var getLinkCalled = false
        val plugin = object : PluginProviderRefresher {
            override val providerId = "provider.lanzou"
            override fun isEnabled() = true
            override fun invoke(operation: String, payload: Map<String, Any?>): Map<String, Any?>? {
                if (operation == "onRefreshDownloadLink") {
                    throw MethodNotImplementedException("does not implement 'onRefreshDownloadLink'")
                }
                getLinkCalled = true
                return null
            }
        }
        val out = SourceRefreshCoordinator.invokePluginRefresh(
            plugin = plugin,
            task = task(platform = "lanzou"),
            ref = TaskRefreshReference(platform = "lanzou", mode = TaskRefreshReference.MODE_SHARE, fileId = "f1", shareId = ""),
            previousHeaders = emptyMap(),
            httpStatus = 403,
            reason = "expired",
        )
        assertTrue(out is RefreshOutcome.MissingContext)
        assertFalse(getLinkCalled)
    }

    @Test
    fun disabledPluginStopsSafelyWithoutCallingInvoke() {
        var invoked = false
        val plugin = object : PluginProviderRefresher {
            override val providerId = "provider.quark"
            override fun isEnabled() = false
            override fun invoke(operation: String, payload: Map<String, Any?>): Map<String, Any?>? {
                invoked = true
                return null
            }
        }
        val out = SourceRefreshCoordinator.invokePluginRefresh(
            plugin = plugin,
            task = task(),
            ref = null,
            previousHeaders = emptyMap(),
            httpStatus = 403,
            reason = "expired",
        )
        assertTrue(out is RefreshOutcome.PluginUnavailable)
        assertFalse(invoked)
    }

    @Test
    fun ilanzouAndLanzouAliasGroupsAreSeparated() {
        val ilanzouAliases = CloudProviderRegistry.canonicalAliases("ilanzou")
        val lanzouAliases = CloudProviderRegistry.canonicalAliases("lanzou")
        assertFalse(ilanzouAliases.contains("lanzou"))
        assertFalse(ilanzouAliases.contains("provider.lanzou"))
        assertFalse(lanzouAliases.contains("ilanzou"))
        assertFalse(lanzouAliases.contains("provider.ilanzou"))
    }
}
