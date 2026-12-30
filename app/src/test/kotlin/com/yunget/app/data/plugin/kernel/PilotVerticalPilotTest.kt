package com.yunget.app.data.plugin.kernel

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.nio.file.Files
import java.security.SecureRandom
import javax.crypto.spec.SecretKeySpec

class PilotVerticalPilotTest {

    private fun randomAesKey(): SecretKeySpec {
        val raw = ByteArray(32).also { SecureRandom().nextBytes(it) }
        return SecretKeySpec(raw, "AES")
    }

    @Test
    fun quarkAndLanzouEncryptedBackupIdempotentMigrationAndRollback() {
        val cases = listOf(
            Triple(
                "quark",
                listOf(
                    PilotAccountRecord("quark", "q-1", "Quark Main", "SECRET_QUARK_COOKIE_1", "TOK_Q1"),
                    PilotAccountRecord("quark", "q-2", "Quark Alt", "SECRET_QUARK_COOKIE_2"),
                ),
                PilotAccountRecord("quark", "q-new", "Post-Mig Quark", "NEW_Q"),
            ),
            Triple(
                "lanzou",
                listOf(
                    PilotAccountRecord("lanzou", "l-1", "Lanzou Main", "SECRET_LANZOU_PHPDISK_1"),
                    PilotAccountRecord("lanzou", "l-2", "Lanzou Alt", "SECRET_LANZOU_PHPDISK_2"),
                ),
                PilotAccountRecord("lanzou", "l-new", "Post-Mig Lanzou", "NEW_L"),
            ),
        )

        for ((provider, accounts, extra) in cases) {
            val dir = Files.createTempDirectory("yg-pilot-$provider-").toFile()
            try {
                val migrator = PilotVerticalMigrator(dir, randomAesKey())
                val vault = LinkedHashMap<String, PilotAccountRecord>()

                // 1. Simulated interruption mid-migration.
                val interrupted = migrator.migrate(
                    provider,
                    accounts,
                    putAccount = { _, id, rec -> vault[id] = rec },
                    listAccounts = { vault.values.toList() },
                    interruptAfter = 1,
                )
                assertTrue(interrupted.isFailure)

                // 2. Idempotent re-run succeeds with exact count.
                val ok = migrator.migrate(
                    provider,
                    accounts,
                    putAccount = { _, id, rec -> vault[id] = rec },
                    listAccounts = { vault.values.toList() },
                ).getOrThrow()
                assertTrue(ok.reconciled)
                assertEquals("plugin", ok.activeRoute)
                assertEquals(2, ok.legacyCount)

                // 3. Raw encrypted backup must never contain plaintext cookie/token.
                val raw = ok.backupFile.readText(Charsets.UTF_8)
                assertFalse(raw.contains(accounts[0].cookie))
                if (accounts[0].token.isNotEmpty()) {
                    assertFalse(raw.contains(accounts[0].token))
                }

                // 4. Rollback restores legacy accounts and preserves post-migration additions.
                val (restored, rbState) = migrator.rollback(provider, listOf(extra)).getOrThrow()
                assertEquals("legacy", rbState.activeRoute)
                assertEquals(1, rbState.postRollbackKept)
                assertEquals(3, restored.size)
            } finally {
                dir.deleteRecursively()
            }
        }
    }
}
