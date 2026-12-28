package com.yunget.app.data.collection

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.security.MessageDigest

class CollectionEngineTest {

    @get:Rule
    val tmp = TemporaryFolder()

    @Test
    fun `12 file roadmap flow covers idempotent merge move recovery partial snapshot guard and organize undo`() {
        val authDir = tmp.newFolder("Downloads")
        val movedDir = File(authDir, "Moved").apply { mkdirs() }

        val items = (1..12).map { i ->
            val name = "lesson_%02d.mp4".format(i)
            val payload = "video-%02d".format(i).toByteArray()
            val sha = MessageDigest.getInstance("SHA-256").digest(payload).joinToString("") { "%02x".format(it) }
            if (i <= 10) File(authDir, name).writeBytes(payload)
            CollectionEngine.CollectionItem(
                id = "it-$i",
                sourceUrl = "https://pan.example.com/s/c1?file=$i&token=SECRET&pwd=8888",
                providerId = "quark",
                remoteFileId = "fid-$i",
                fileName = name,
                expectedSize = payload.size.toLong(),
                expectedSha256 = sha,
            )
        }
        val col = CollectionEngine.Collection(id = "c1", name = "课程包", targetDir = authDir.absolutePath, items = items)

        // Export strips sensitive params & repeated merge produces 0 duplicates
        val exported = CollectionEngine.stripSensitiveForExport(col)
        assertEquals("https://pan.example.com/s/c1?file=1", exported.items[0].sourceUrl)
        val (m1, added1) = CollectionEngine.mergeIdempotent(null, exported)
        val (m2, added2) = CollectionEngine.mergeIdempotent(m1, exported)
        assertEquals(12, added1)
        assertEquals(0, added2)
        assertEquals(12, m2.items.size)

        // Move 1 file + complete missing 2 -> then delete 1 + add 2 upstream
        for (i in 11..12) File(authDir, "lesson_%02d.mp4".format(i)).writeBytes("video-%02d".format(i).toByteArray())
        File(authDir, "lesson_01.mp4").renameTo(File(movedDir, "lesson_01.mp4"))
        File(authDir, "lesson_02.mp4").delete()

        // Incomplete upstream snapshot never reports deletions
        val partial = CollectionEngine.diffUpstream(m2, CollectionEngine.UpstreamSnapshot(complete = false, items = m2.items.take(2)))
        assertTrue(partial.removedIds.isEmpty())

        val upstreamItems = m2.items + (13..14).map { i ->
            CollectionEngine.CollectionItem(
                id = "it-$i",
                sourceUrl = "https://pan.example.com/s/c1?file=$i",
                providerId = "quark",
                remoteFileId = "fid-$i",
                fileName = "lesson_%02d.mp4".format(i),
                expectedSize = 10L,
            )
        }
        val plan = CollectionEngine.planCheckAndComplete(
            collection = m2,
            localIndex = CollectionEngine.buildLocalIndex(listOf(authDir)),
            upstream = CollectionEngine.UpstreamSnapshot(complete = true, items = upstreamItems),
        )
        assertEquals(11, plan.reusable.size)
        assertEquals(CollectionEngine.ItemLocalState.MOVED, plan.reconciledCollection.items[0].localState)
        assertEquals(3, plan.toDownload.size)

        // Organize preview + execute + safe undo
        val preview = CollectionEngine.planOrganize(authDir, plan.reconciledCollection.items, CollectionEngine.OrganizeRule(mode = CollectionEngine.OrganizeMode.BY_TYPE, prefix = "课_"))
        assertTrue(preview.conflicts.isEmpty())
        assertTrue(preview.moves.isNotEmpty())
        val journal = CollectionEngine.executeOrganize(preview).getOrThrow()
        assertTrue(preview.moves[0].to.isFile)
        assertTrue(CollectionEngine.undoOrganize(journal))
        assertTrue(preview.moves[0].from.isFile)

        // Watch schedule gating
        val pol = CollectionEngine.WatchSchedulePolicy(enabled = true, wifiOnly = true, minBatteryPercent = 30)
        assertFalse(CollectionEngine.shouldRunWatchNow(pol, CollectionEngine.WatchRuntimeEnv(false, false, 80, 3, 10L shl 30)).first)
        assertTrue(CollectionEngine.shouldRunWatchNow(pol, CollectionEngine.WatchRuntimeEnv(true, false, 80, 3, 10L shl 30)).first)
    }
}
