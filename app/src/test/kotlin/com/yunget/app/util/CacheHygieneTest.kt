package com.yunget.app.util

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class CacheHygieneTest {

    @get:Rule
    val tmp = TemporaryFolder()

    @Test
    fun prunesStaleUpdatesLogsAndOrphanMediaWithoutTouchingActiveOrFreshFiles() {
        val cache = tmp.newFolder("cache")
        val now = 10_000_000_000L
        val day = 24L * 60L * 60L * 1000L

        val updates = File(cache, "updates").apply { mkdirs() }
        val oldApk = File(updates, "old.apk").apply { writeBytes(ByteArray(4096)); setLastModified(now - 5 * day) }
        val freshApk = File(updates, "fresh.apk").apply { writeBytes(ByteArray(2048)); setLastModified(now - day) }

        val media = File(cache, "media-processing").apply { mkdirs() }
        val orphanDir = File(media, "42").apply { mkdirs() }
        File(orphanDir, "seg.ts").writeBytes(ByteArray(8192))
        orphanDir.setLastModified(now - 2 * day)

        val activeDir = File(media, "99").apply { mkdirs() }
        File(activeDir, "seg.ts").writeBytes(ByteArray(8192))
        activeDir.setLastModified(now - 2 * day)

        val report = CacheHygiene.pruneCacheDir(cache, activeTaskIds = setOf(99L), nowMs = now)

        assertFalse("stale update APK should be deleted", oldApk.exists())
        assertTrue("fresh update APK must be preserved", freshApk.exists())
        assertFalse("orphan media dir should be deleted", orphanDir.exists())
        assertTrue("active media task dir must NEVER be deleted", activeDir.exists())
        assertEquals(2, report.filesDeleted)
        assertEquals(4096L + 8192L, report.bytesReclaimed)
    }
}
