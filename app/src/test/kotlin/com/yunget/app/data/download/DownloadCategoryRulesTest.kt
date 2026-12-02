package com.yunget.app.data.download

import org.junit.Assert.assertEquals
import org.junit.Test

class DownloadCategoryRulesTest {

    @Test
    fun `maps every configured extension to expected category`() {
        val cases = listOf(
            "video.mp4" to "视频",
            "CLIP.MKV" to "视频",
            "a.mov" to "视频",
            "a.avi" to "视频",
            "a.flv" to "视频",
            "a.webm" to "视频",
            "a.ts" to "视频",
            "a.m4v" to "视频",
            "song.mp3" to "音乐",
            "lossless.FLAC" to "音乐",
            "a.wav" to "音乐",
            "a.m4a" to "音乐",
            "a.aac" to "音乐",
            "a.ogg" to "音乐",
            "a.opus" to "音乐",
            "bundle.zip" to "压缩包",
            "a.rar" to "压缩包",
            "a.7z" to "压缩包",
            "a.tar" to "压缩包",
            "a.gz" to "压缩包",
            "a.xz" to "压缩包",
            "paper.pdf" to "文档",
            "a.doc" to "文档",
            "a.docx" to "文档",
            "a.xls" to "文档",
            "a.xlsx" to "文档",
            "a.ppt" to "文档",
            "a.pptx" to "文档",
            "readme.txt" to "文档",
            "notes.md" to "文档",
            "book.epub" to "文档",
            "app.apk" to "安装包",
            "a.apks" to "安装包",
            "a.xapk" to "安装包",
            "setup.exe" to "安装包",
            "a.msi" to "安装包",
            "a.dmg" to "安装包",
            "photo.jpg" to "图片",
            "photo.JPEG" to "图片",
            "a.png" to "图片",
            "a.webp" to "图片",
            "a.gif" to "图片",
            "a.bmp" to "图片",
            "a.heic" to "图片",
            "a.avif" to "图片",
        )
        cases.forEach { (name, expected) ->
            assertEquals("category mismatch for $name", expected, DownloadCategoryRules.categoryFor(name))
        }
    }

    @Test
    fun `returns empty string for unknown or invalid extensions`() {
        listOf(
            "",
            "   ",
            "README",
            ".gitignore",
            "broken.",
            "data.bin",
            "archive.iso",
            "script.sh",
        ).forEach { name ->
            assertEquals("expected empty for $name", "", DownloadCategoryRules.categoryFor(name))
        }
    }

    @Test
    fun `extracts extension from path and respects enabled flag`() {
        assertEquals("视频", DownloadCategoryRules.categoryFor("folder/sub/movie.MP4 "))
        assertEquals("", DownloadCategoryRules.resolveSubDirectory("movie.mp4", enabled = false))
        assertEquals("视频", DownloadCategoryRules.resolveSubDirectory("movie.mp4", enabled = true))
        // 已有目录结构的文件夹下载不再拆分
        assertEquals("", DownloadCategoryRules.resolveSubDirectory("合集/movie.mp4", enabled = true))
    }
}
