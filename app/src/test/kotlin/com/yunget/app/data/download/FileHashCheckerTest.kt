package com.yunget.app.data.download

import java.io.ByteArrayInputStream
import java.io.FileNotFoundException
import java.io.InputStream
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class FileHashCheckerTest {

    @get:Rule
    val temp = TemporaryFolder()

    @Test
    fun `computes accurate md5 sha1 sha256 and verifies case and whitespace insensitively`() = runBlocking {
        val file = temp.newFile("sample.txt").apply {
            writeText("hello world", Charsets.UTF_8)
        }
        val progressSteps = mutableListOf<Long>()
        val hashes = FileHashChecker.compute(file) { progressSteps += it }

        assertEquals(11L, hashes.byteCount)
        assertEquals(listOf(11L), progressSteps)
        assertEquals("5eb63bbbe01eeed093cb22bb8f5acdc3", hashes.md5)
        assertEquals("2aae6c35c94fcfb415dbe95f408b9ce91ee846ed", hashes.sha1)
        assertEquals(
            "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9",
            hashes.sha256,
        )

        assertTrue(hashes.verify("  5EB63BBB E01EEED0\t93CB22BB\n8F5ACDC3  "))
        assertEquals("MD5", hashes.matchedAlgorithm("5EB63BBBE01EEED093CB22BB8F5ACDC3"))
        assertEquals("SHA-1", hashes.matchedAlgorithm("2AAE6C35C94FCFB415DBE95F408B9CE91EE846ED"))
        assertEquals(
            "SHA-256",
            hashes.matchedAlgorithm("B94D27B9934D3E08A52E52D7DA7DABFAC484EFE37A5380EE9088F7ACE2EFCDE9"),
        )
        assertFalse(hashes.verify(""))
        assertFalse(hashes.verify("   "))
        assertFalse(hashes.verify("00000000000000000000000000000000"))
        assertNull(hashes.matchedAlgorithm("deadbeef"))
    }

    @Test
    fun `streams multi-chunk payload across 64KB buffer boundary`() = runBlocking {
        val payload = ByteArray(200 * 1024) { (it % 251).toByte() }
        val file = temp.newFile("large.bin").apply { writeBytes(payload) }

        val fromFile = FileHashChecker.compute(file)
        val fromStream = FileHashChecker.compute(ByteArrayInputStream(payload))

        assertEquals(payload.size.toLong(), fromFile.byteCount)
        assertEquals(fromStream, fromFile)
    }

    @Test
    fun `rejects missing file and directory`() {
        val missing = temp.root.resolve("not-exists.bin")
        assertThrows(FileNotFoundException::class.java) {
            runBlocking { FileHashChecker.compute(missing) }
        }

        val dir = temp.newFolder("sub")
        assertThrows(IllegalArgumentException::class.java) {
            runBlocking { FileHashChecker.compute(dir) }
        }
    }

    @Test
    fun `respects coroutine cancellation while streaming`() = runBlocking {
        val reads = java.util.concurrent.atomic.AtomicInteger(0)
        val slowStream = object : InputStream() {
            override fun read(): Int = 0
            override fun read(b: ByteArray, off: Int, len: Int): Int {
                reads.incrementAndGet()
                Thread.sleep(10)
                b.fill(1, off, off + len)
                return len
            }
        }
        val job = launch(kotlinx.coroutines.Dispatchers.IO) {
            FileHashChecker.compute(slowStream)
        }
        while (reads.get() < 2) {
            kotlinx.coroutines.delay(5)
        }
        job.cancel(CancellationException("user cancelled"))
        job.join()
        assertTrue(job.isCancelled)
    }
}
