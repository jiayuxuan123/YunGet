package com.yunget.app.data.backup

import com.yunget.app.data.db.DownloadTaskEntity
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MigrationPrepManagerTest {

    @Test
    fun `stable id conversion, source split, and path normalization work for legacy versions`() {
        val legacyVersions = listOf("2.7.55", "2.8.0", "2.8.10", "2.8.13", "2.8.14-beta.1")
        legacyVersions.forEachIndexed { idx, ver ->
            val task = DownloadTaskEntity(
                id = (idx + 100).toLong(),
                url = "https://dl-pc-sz.drive.quark.cn/file.zip?auth_key=secret_token&token=abc",
                fileName = "archive-$ver.zip",
                status = DownloadTaskEntity.STATUS_COMPLETED,
                savePath = "file:///storage/emulated/0//Download/archive-$ver.zip",
                platform = "",
            )
            val audit = MigrationPrepManager.toAuditItem(task) { false }
            assertEquals("legacy-room-${idx + 100}", audit.stableId)
            assertEquals("quark", audit.sourcePlatform)
            assertEquals("/storage/emulated/0/Download/archive-$ver.zip", audit.localPath)
            assertTrue(audit.needsReassociate)
            assertEquals(
                "https://dl-pc-sz.drive.quark.cn/file.zip",
                MigrationPrepManager.sanitizeUrlForSnapshot(task.url),
            )
        }
    }

    @Test
    fun `snapshot excludes all credential keys and carries versioned checksum`() {
        val safeSettings = mapOf(
            "download_threads" to 16,
            "cookie_quark" to "SHOULD_BE_STRIPPED",
            "sftp_password" to "SHOULD_BE_STRIPPED",
            "access_token" to "SHOULD_BE_STRIPPED",
            "auth_secret" to "SHOULD_BE_STRIPPED",
            "update_check_frequency" to "weekly",
        )
        val (json, checksum) = MigrationPrepManager.buildSnapshotJson(
            appVersion = "2.8.15",
            snapshotId = "v2.8.15-test",
            createdAtMs = 1_700_000_000_000L,
            safeSettings = safeSettings,
            tasks = listOf(
                MigrationPrepManager.TaskAuditItem(
                    roomId = 1L,
                    stableId = "legacy-room-1",
                    displayName = "demo.iso",
                    sourcePlatform = "github",
                    localPath = "/storage/emulated/0/Download/demo.iso",
                    status = DownloadTaskEntity.STATUS_COMPLETED,
                    fileExists = true,
                    needsReassociate = false,
                )
            ),
        )
        assertFalse(json.contains("SHOULD_BE_STRIPPED"))
        val root = JSONObject(json)
        assertEquals(MigrationPrepManager.SCHEMA_VERSION, root.getInt("schemaVersion"))
        assertEquals(checksum, root.getString("checksum"))
        assertTrue(root.getJSONObject("payload").getBoolean("credentialsExcluded"))
    }

    @Test
    fun `update frequency, quiet window, and skipped version gating work as expected`() {
        val now = 1_700_000_000_000L
        assertFalse(MigrationPrepManager.shouldAutoCheckUpdate("manual", "anytime", 0L, now, 12))
        assertTrue(MigrationPrepManager.shouldAutoCheckUpdate("startup", "anytime", now - 1000L, now, 3))
        assertFalse(MigrationPrepManager.shouldAutoCheckUpdate("daily", "daytime", 0L, now, 2))
        assertTrue(MigrationPrepManager.shouldAutoCheckUpdate("daily", "daytime", 0L, now, 14))
        assertFalse(MigrationPrepManager.shouldAutoCheckUpdate("daily", "evening", 0L, now, 15))
        assertTrue(MigrationPrepManager.shouldAutoCheckUpdate("daily", "evening", 0L, now, 21))
        assertFalse(MigrationPrepManager.shouldAutoCheckUpdate("weekly", "anytime", now - 3 * 86_400_000L, now, 12))
        assertTrue(MigrationPrepManager.shouldAutoCheckUpdate("weekly", "anytime", now - 8 * 86_400_000L, now, 12))
        assertTrue(MigrationPrepManager.isVersionSkipped("v2.8.16", "2.8.16"))
        assertFalse(MigrationPrepManager.isVersionSkipped("v2.8.17", "2.8.16"))
    }
}
