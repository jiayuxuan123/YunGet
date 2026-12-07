package com.yunget.app.data.update

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.security.MessageDigest

class DeltaPatcherTest {

    @get:Rule
    val tmp = TemporaryFolder()

    @Test
    fun roundTripProducesByteIdenticalNewApkAndRejectsTamperedBase() {
        val oldBytes = ByteArray(256 * 1024) { i -> ((i * 31 + (i ushr 8) * 17) and 0xFF).toByte() }
        val newBytes = oldBytes.copyOf()
        val patchedSegment = "YUNGET_ANDROID_2_8_6_DEX_PATCH_".repeat(120).toByteArray()
        System.arraycopy(patchedSegment, 0, newBytes, 64 * 1024, patchedSegment.size)

        val patchBytes = DeltaPatcher.createPatchBytes(oldBytes, newBytes)
        assertTrue(
            "patch (${patchBytes.size}) should be much smaller than full (${newBytes.size})",
            patchBytes.size < newBytes.size / 4,
        )

        val oldFile = File(tmp.root, "base.apk").apply { writeBytes(oldBytes) }
        val patchFile = File(tmp.root, "delta.ygdp").apply { writeBytes(patchBytes) }
        val outFile = File(tmp.root, "merged.apk")

        val expectedSha = MessageDigest.getInstance("SHA-256").digest(newBytes).joinToString("") { "%02x".format(it) }
        val actualSha = DeltaPatcher.applyPatch(oldFile, patchFile, outFile, expectedTargetSha256 = expectedSha)
        assertEquals(expectedSha, actualSha)
        assertArrayEquals(newBytes, outFile.readBytes())

        // 基线旧包被修改时必须拒绝合并
        val tamperedOld = File(tmp.root, "tampered.apk").apply {
            val copy = oldBytes.copyOf()
            copy[128] = (copy[128].toInt() xor 0xFF).toByte()
            writeBytes(copy)
        }
        val failed = runCatching {
            DeltaPatcher.applyPatch(tamperedOld, patchFile, File(tmp.root, "should-not-exist.apk"))
        }.isFailure
        assertTrue("tampered old APK must be rejected", failed)
    }

    @Test
    fun selectDeltaPatchRespectsExactAbiVersionPairAndSizeThreshold() {
        val fullApk = UpdateChecker.Asset(name = "app-arm64-v8a-release.apk", downloadUrl = "https://example.com/full.apk", size = 15_000_000)
        val goodDelta = UpdateChecker.Asset(name = "app-arm64-v8a-2.8.5-to-2.8.6.apk.ygdp", downloadUrl = "https://example.com/d.ygdp", size = 2_100_000)
        val oversizedDelta = UpdateChecker.Asset(name = "app-arm64-v8a-2.8.4-to-2.8.6.apk.ygdp", downloadUrl = "https://example.com/big.ygdp", size = 13_000_000)
        val rel = UpdateChecker.Release(
            tagName = "v2.8.6",
            body = "",
            assets = listOf(fullApk, goodDelta, oversizedDelta),
            publishedAt = "",
        )
        assertNotNull(UpdateChecker.selectDeltaPatch(rel, fullApk, "2.8.5"))
        // 差分包 >= 全量 80% 时自动放弃差分，走全量包
        assertNull(UpdateChecker.selectDeltaPatch(rel, fullApk, "2.8.4"))
        assertNull(UpdateChecker.selectDeltaPatch(rel, fullApk, "2.8.3"))
    }
}
