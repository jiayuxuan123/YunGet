package com.yunget.app.data.download

import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.OutputStream
import kotlinx.coroutines.CancellationException
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class DownloadSaverTest {
    @get:Rule
    val temp = TemporaryFolder()

    @Test
    fun `save commits after closing the output stream`() {
        val content = "downloaded payload".toByteArray()
        val source = temp.newFile("source.bin").apply { writeBytes(content) }
        val target = temp.newFile("target.bin")
        var streamClosed = false
        var committed = false
        var aborted = false
        val destination = DownloadDestination(
            path = target.absolutePath,
            openStream = { trackingStream(target) { streamClosed = true } },
            onCommit = {
                assertTrue("output stream must be closed before commit", streamClosed)
                committed = true
            },
            onAbort = {
                aborted = true
                target.delete()
            }
        )

        val saved = DownloadSaver.saveToDestination(destination, source) {
            fail("save should not fail: ${it.message}")
        }

        assertEquals(target.absolutePath, saved)
        assertTrue("commit must be called", committed)
        assertFalse("successful save must not abort", aborted)
        assertArrayEquals(content, target.readBytes())
    }

    @Test
    fun `commit exception reaches save and aborts the destination`() {
        val source = temp.newFile("source.bin").apply { writeText("partial payload") }
        val target = temp.newFile("target.bin").apply { writeText("half-written") }
        val unrelated = temp.newFile("existing.bin").apply { writeText("keep me") }
        val commitFailure = IOException("commit failed")
        var observedFailure: Exception? = null
        var aborted = false
        val destination = DownloadDestination(
            path = target.absolutePath,
            openStream = { FileOutputStream(target) },
            onCommit = { throw commitFailure },
            onAbort = {
                aborted = true
                target.delete()
            }
        )

        val saved = DownloadSaver.saveToDestination(destination, source) {
            observedFailure = it
        }

        assertNull("failed save must return null", saved)
        assertSame(commitFailure, observedFailure)
        assertTrue("commit failure must abort the target", aborted)
        assertFalse("the current target must be deleted", target.exists())
        assertTrue("other files must not be touched", unrelated.exists())
    }

    @Test
    fun `abort only removes its own destination`() {
        val target = temp.newFile("target.bin").apply { writeText("partial") }
        val unrelated = temp.newFile("existing.bin").apply { writeText("keep me") }
        val destination = DownloadDestination(
            path = target.absolutePath,
            openStream = { error("not used") },
            onCommit = { error("not used") },
            onAbort = { target.delete() }
        )

        destination.abort()

        assertFalse("abort must delete the current target", target.exists())
        assertTrue("abort must not delete other files", unrelated.exists())
    }

    @Test
    fun `open failure aborts and returns null`() {
        val source = temp.newFile("source.bin").apply { writeText("payload") }
        val target = temp.newFile("target.bin").apply { writeText("pending placeholder") }
        var observedFailure: Exception? = null
        var aborted = false
        val destination = DownloadDestination(
            path = target.absolutePath,
            openStream = { throw IOException("open failed") },
            onCommit = { fail("commit must not run when open fails") },
            onAbort = {
                aborted = true
                target.delete()
            }
        )

        val saved = DownloadSaver.saveToDestination(destination, source) {
            observedFailure = it
        }

        assertNull("open failure must return null", saved)
        assertTrue(observedFailure is IOException)
        assertTrue("open failure must abort the created target", aborted)
        assertFalse(target.exists())
    }

    @Test
    fun `cancellation before commit aborts without committing`() {
        val source = temp.newFile("source.bin").apply { writeText("payload") }
        val target = temp.newFile("target.bin").apply { writeText("partial") }
        var shouldContinue = true
        var committed = false
        var aborted = false
        val destination = DownloadDestination(
            path = target.absolutePath,
            openStream = {
                trackingStream(target) {
                    // Simulate the job becoming inactive after the copy but before commit.
                    shouldContinue = false
                }
            },
            onCommit = { committed = true },
            onAbort = {
                aborted = true
                target.delete()
            }
        )

        assertThrows(CancellationException::class.java) {
            DownloadSaver.saveToDestination(
                destination = destination,
                source = source,
                shouldContinue = { shouldContinue }
            ) {
                fail("cancellation must not be reported as an ordinary save failure")
            }
        }

        assertFalse("cancelled save must not commit", committed)
        assertTrue("cancelled save must abort the target", aborted)
        assertFalse(target.exists())
    }

    @Test
    fun `cancelled legacy overwrite preserves the original file`() {
        val root = temp.newFolder("overwrite-cancel")
        val existing = File(root, "demo.bin").apply { writeText("original") }
        val source = temp.newFile("replacement.bin").apply { writeText("replacement") }
        val destination = DownloadSaver.legacyDestinationInDir(root, "demo.bin", "", FileConflictPolicy.OVERWRITE)!!
        var copying = true

        assertThrows(CancellationException::class.java) {
            DownloadSaver.saveToDestination(
                destination, source,
                shouldContinue = { copying },
                onProgress = { copied, _ -> if (copied > 0) copying = false },
                onFailure = { fail("cancellation must propagate") },
            )
        }

        assertEquals("original", existing.readText())
        assertEquals(listOf("demo.bin"), root.list()!!.toList())
    }

    @Test
    fun `media store commit rejects zero updated rows`() {
        val failure = assertThrows(IOException::class.java) {
            DownloadSaver.ensureMediaStoreCommit(0)
        }

        assertTrue(failure.message.orEmpty().contains("0"))
        DownloadSaver.ensureMediaStoreCommit(1)
    }

    @Test
    fun `conflict policy handles rename skip and overwrite in destination directory`() {
        val root = temp.newFolder("downloads")
        val source = temp.newFile("new.bin").apply { writeText("new-content") }
        val existing = File(root, "demo.txt").apply { writeText("old-content") }

        // SKIP: 保留已有文件且不写入
        val skipDest = DownloadSaver.legacyDestinationInDir(root, "demo.txt", "", FileConflictPolicy.SKIP)!!
        assertTrue(skipDest.skipped)
        val skipPath = DownloadSaver.saveToDestination(skipDest, source) { fail("skip should not fail") }
        assertEquals(existing.absolutePath, skipPath)
        assertEquals("old-content", existing.readText())

        // RENAME: 自动另存新文件名，保留原文件
        val renameDest = DownloadSaver.legacyDestinationInDir(root, "demo.txt", "", FileConflictPolicy.RENAME)!!
        assertFalse(renameDest.skipped)
        val renamePath = DownloadSaver.saveToDestination(renameDest, source) { fail("rename should not fail") }!!
        assertTrue(renamePath != existing.absolutePath)
        assertEquals("old-content", existing.readText())
        assertEquals("new-content", File(renamePath).readText())

        // OVERWRITE: 覆盖原文件
        val overwriteDest = DownloadSaver.legacyDestinationInDir(root, "demo.txt", "", FileConflictPolicy.OVERWRITE) { staged, final ->
            java.nio.file.Files.move(staged.toPath(), final.toPath(), java.nio.file.StandardCopyOption.ATOMIC_MOVE)
        }!!
        assertFalse(overwriteDest.skipped)
        val overwritePath = DownloadSaver.saveToDestination(overwriteDest, source) { fail("overwrite should not fail") }
        assertEquals(existing.absolutePath, overwritePath)
        assertEquals("new-content", existing.readText())
    }

    @Test
    fun `category subdir applies only when relative directory is empty`() {
        val root = temp.newFolder("categorized")
        assertEquals("视频", DownloadSaver.resolveEffectiveSubDir("", "视频"))
        assertEquals("合集", DownloadSaver.resolveEffectiveSubDir("合集", "视频"))
        assertEquals("", DownloadSaver.resolveEffectiveSubDir("", ".."))

        val source = temp.newFile("clip.mp4").apply { writeText("video") }
        val subDir = DownloadSaver.resolveEffectiveSubDir("", DownloadCategoryRules.categoryFor("clip.mp4"))
        val dest = DownloadSaver.legacyDestinationInDir(root, "clip.mp4", subDir, FileConflictPolicy.RENAME)!!
        val saved = DownloadSaver.saveToDestination(dest, source) { fail("save failed: ${it.message}") }!!
        assertEquals(File(root, "视频/clip.mp4").canonicalPath, File(saved).canonicalPath)
    }

    @Test
    fun `conflict policy fromKey defaults safely to rename`() {
        assertEquals(FileConflictPolicy.SKIP, FileConflictPolicy.fromKey("skip"))
        assertEquals(FileConflictPolicy.OVERWRITE, FileConflictPolicy.fromKey("OVERWRITE"))
        assertEquals(FileConflictPolicy.RENAME, FileConflictPolicy.fromKey("rename"))
        assertEquals(FileConflictPolicy.RENAME, FileConflictPolicy.fromKey("unknown"))
        assertEquals(FileConflictPolicy.RENAME, FileConflictPolicy.fromKey(null))
    }

    @Test
    fun `saveToDestination reports progress up to total bytes`() {
        val payload = ByteArray(1024 * 128) { (it % 127).toByte() }
        val source = temp.newFile("progress-src.bin").apply { writeBytes(payload) }
        val target = temp.newFile("progress-dst.bin")
        val updates = mutableListOf<Pair<Long, Long>>()
        val destination = DownloadDestination(
            path = target.absolutePath,
            openStream = { FileOutputStream(target) },
            onCommit = {},
            onAbort = { target.delete() },
        )

        val saved = DownloadSaver.saveToDestination(
            destination = destination,
            source = source,
            onProgress = { copied, total -> updates += copied to total },
        ) {
            fail("save should not fail: ${it.message}")
        }

        assertEquals(target.absolutePath, saved)
        assertTrue(updates.isNotEmpty())
        assertEquals(payload.size.toLong() to payload.size.toLong(), updates.last())
    }

    private fun trackingStream(file: File, onClose: () -> Unit): OutputStream {
        val delegate = FileOutputStream(file)
        return object : OutputStream() {
            override fun write(b: Int) = delegate.write(b)

            override fun write(b: ByteArray, off: Int, len: Int) {
                delegate.write(b, off, len)
            }

            override fun flush() = delegate.flush()

            override fun close() {
                try {
                    delegate.close()
                } finally {
                    onClose()
                }
            }
        }
    }
}
