package com.yunget.app.ui.components

import com.yunget.app.data.network.model.ShareFile
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class CloudFileSortTest {

    private fun entry(
        id: String,
        name: String,
        size: Long,
        dir: Boolean = false,
        time: String = "",
    ) = ShareFile(
        fid = id,
        fname = name,
        fsize = size,
        isdir = dir,
        pdirFid = "0",
        fidToken = "",
        modifyTime = time,
    )

    @Test
    fun foldersStayFirstAcrossAllSixSortOptions() {
        val items = listOf(
            entry("f1", "beta.zip", 500L, dir = false, time = "2026-01-02 10:00:00"),
            entry("d2", "z_dir", 0L, dir = true, time = "1700000000"),
            entry("f2", "alpha.mp4", 2000L, dir = false, time = "2026-03-01T12:00:00Z"),
            entry("d1", "a_dir", 0L, dir = true, time = "1710000000000"),
            entry("f3", "gamma.txt", 100L, dir = false, time = ""),
        )

        for (opt in CloudFileSortOption.entries) {
            val sorted = sortShareFiles(items, opt)
            assertTrue("Expected folders first for $opt", sorted[0].isdir && sorted[1].isdir)
            assertTrue("Expected files after folders for $opt", !sorted[2].isdir && !sorted[3].isdir && !sorted[4].isdir)
        }

        assertEquals(
            listOf("a_dir", "z_dir", "alpha.mp4", "beta.zip", "gamma.txt"),
            sortShareFiles(items, CloudFileSortOption.NAME_ASC).map { it.fname },
        )
        assertEquals(
            listOf("z_dir", "a_dir", "gamma.txt", "beta.zip", "alpha.mp4"),
            sortShareFiles(items, CloudFileSortOption.NAME_DESC).map { it.fname },
        )
        assertEquals(
            listOf("a_dir", "z_dir", "gamma.txt", "beta.zip", "alpha.mp4"),
            sortShareFiles(items, CloudFileSortOption.SIZE_ASC).map { it.fname },
        )
        assertEquals(
            listOf("a_dir", "z_dir", "alpha.mp4", "beta.zip", "gamma.txt"),
            sortShareFiles(items, CloudFileSortOption.SIZE_DESC).map { it.fname },
        )
        assertEquals(
            listOf("z_dir", "a_dir", "gamma.txt", "beta.zip", "alpha.mp4"),
            sortShareFiles(items, CloudFileSortOption.TIME_ASC).map { it.fname },
        )
        assertEquals(
            listOf("a_dir", "z_dir", "alpha.mp4", "beta.zip", "gamma.txt"),
            sortShareFiles(items, CloudFileSortOption.TIME_DESC).map { it.fname },
        )
    }

    @Test
    fun parsesMultipleTimestampFormatsSafely() {
        assertEquals(1_700_000_000_000L, parseShareFileTimeMillis("1700000000"))
        assertEquals(1_700_000_000_123L, parseShareFileTimeMillis("1700000000123"))
        assertTrue(parseShareFileTimeMillis("2026-05-01T08:30:00Z") > 0L)
        assertTrue(parseShareFileTimeMillis("2026-05-01 08:30:00") > 0L)
        assertTrue(parseShareFileTimeMillis("2026-05-01 08:30") > 0L)
        assertEquals(0L, parseShareFileTimeMillis(""))
        assertEquals(0L, parseShareFileTimeMillis("null"))
        assertEquals(0L, parseShareFileTimeMillis("invalid"))
    }
}
