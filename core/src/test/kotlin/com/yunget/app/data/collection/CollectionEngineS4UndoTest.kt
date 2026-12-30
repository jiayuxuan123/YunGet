package com.yunget.app.data.collection

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class CollectionEngineS4UndoTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun undoOrganizeCheckedRevertsUntouchedFileAndBlocksExternallyModifiedFile() {
        val root = tempFolder.newFolder("s4")
        val srcA = File(root, "alpha.txt").apply { writeText("alpha-original-content") }
        val srcB = File(root, "beta.txt").apply { writeText("beta-original-content") }
        val items = listOf(
            CollectionEngine.CollectionItem(id = "a", sourceUrl = "https://example.com/a", fileName = "alpha.txt", localPath = srcA.absolutePath),
            CollectionEngine.CollectionItem(id = "b", sourceUrl = "https://example.com/b", fileName = "beta.txt", localPath = srcB.absolutePath),
        )
        val preview = CollectionEngine.planOrganize(root, items, CollectionEngine.OrganizeRule(mode = CollectionEngine.OrganizeMode.BY_TYPE))
        assertTrue(preview.conflicts.isEmpty())
        assertEquals(0, preview.irreversibleCount)

        val journal = CollectionEngine.executeOrganize(preview).getOrThrow()
        assertEquals(2, journal.completed.size)
        assertTrue(journal.completed.all { it.sha256.length == 64 })

        val movedA = journal.completed.first { it.itemId == "a" }.to
        val movedB = journal.completed.first { it.itemId == "b" }.to
        assertTrue(movedA.isFile)
        assertTrue(movedB.isFile)

        // 模拟外部程序修改了 beta.txt，撤销时必须中止 beta 并保留用户新修改
        movedB.writeText("beta-modified-by-user-later")

        val undo = CollectionEngine.undoOrganizeChecked(journal)
        assertFalse(undo.allOk)
        assertEquals(1, undo.reverted.size)
        assertEquals("a", undo.reverted[0].itemId)
        assertTrue(srcA.isFile)
        assertEquals("alpha-original-content", srcA.readText())
        assertTrue(movedB.isFile)
        assertFalse(srcB.exists())
        assertEquals("beta-modified-by-user-later", movedB.readText())
        assertTrue(undo.conflicts.single().contains("SHA-256"))
    }

    @Test
    fun planOrganizeMarksExistingDestinationAsIrreversibleConflict() {
        val root = tempFolder.newFolder("s4-conflict")
        val src = File(root, "doc.txt").apply { writeText("new") }
        val otherDir = File(root, "文档").apply { mkdirs() }
        File(otherDir, "doc.txt").writeText("existing")
        val items = listOf(
            CollectionEngine.CollectionItem(id = "d", sourceUrl = "https://example.com/d", fileName = "doc.txt", localPath = src.absolutePath),
        )
        val preview = CollectionEngine.planOrganize(root, items, CollectionEngine.OrganizeRule(mode = CollectionEngine.OrganizeMode.BY_TYPE))
        assertEquals(1, preview.conflicts.size)
        assertEquals(1, preview.irreversibleCount)
        assertTrue(preview.moves.single().irreversible)
    }
}
