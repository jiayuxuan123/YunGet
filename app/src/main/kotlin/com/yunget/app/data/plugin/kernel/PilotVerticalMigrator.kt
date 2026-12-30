package com.yunget.app.data.plugin.kernel

import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.security.SecureRandom
import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

data class PilotAccountRecord(
    val providerId: String,
    val accountId: String,
    val displayName: String,
    val cookie: String,
    val token: String = "",
)

data class PilotMigrationState(
    val providerId: String,
    val activeRoute: String, // "legacy" | "plugin"
    val backupFile: File,
    val legacyCount: Int,
    val migratedIds: List<String>,
    val reconciled: Boolean,
    val postRollbackKept: Int = 0,
)

/**
 * 夸克 / 蓝奏云纵向迁移试点控制器（Android）。
 * 使用 AES-256-GCM 加密备份旧多账号数据（绝不落盘明文 Cookie/Token），
 * 支持中断重跑幂等迁移、对账核验与回滚恢复（保留回滚后新增账号）。
 */
class PilotVerticalMigrator(
    private val dataDir: File,
    private val backupKey: SecretKey,
) {
    private val rng = SecureRandom()

    fun migrate(
        providerId: String,
        legacyAccounts: List<PilotAccountRecord>,
        putAccount: (providerId: String, accountId: String, rec: PilotAccountRecord) -> Unit,
        listAccounts: (providerId: String) -> List<PilotAccountRecord>,
        interruptAfter: Int = 0,
    ): Result<PilotMigrationState> = runCatching {
        val prov = providerId.trim().lowercase()
        val pilotDir = File(dataDir, "pilot_migrations/$prov").apply { mkdirs() }
        val backupFile = File(pilotDir, "${prov}_legacy.enc.json")

        val arr = JSONArray()
        for (a in legacyAccounts) {
            arr.put(
                JSONObject()
                    .put("providerId", prov)
                    .put("accountId", a.accountId)
                    .put("displayName", a.displayName)
                    .put("cookie", a.cookie)
                    .put("token", a.token)
            )
        }
        val plaintext = arr.toString().toByteArray(Charsets.UTF_8)
        // Idempotent re-run after interruption: preserve existing verified encrypted backup.
        val hasValidBackup = backupFile.isFile && runCatching {
            readEncryptedBackup(backupFile, "pilot:$prov").isNotEmpty()
        }.getOrDefault(false)
        if (!hasValidBackup) {
            writeEncryptedBackup(backupFile, "pilot:$prov", plaintext)
        }

        val seen = LinkedHashSet<String>()
        for ((idx, acct) in legacyAccounts.withIndex()) {
            if (interruptAfter > 0 && idx == interruptAfter) {
                error("simulated interruption after $idx accounts")
            }
            val id = acct.accountId.trim()
            if (id.isEmpty() || !seen.add(id)) continue
            putAccount(prov, id, acct)
        }
        val actual = listAccounts(prov)
        check(actual.size >= seen.size) {
            "reconciliation mismatch for $prov: got ${actual.size} < want ${seen.size}"
        }
        val state = PilotMigrationState(
            providerId = prov,
            activeRoute = "plugin",
            backupFile = backupFile,
            legacyCount = seen.size,
            migratedIds = seen.sorted(),
            reconciled = true,
        )
        saveState(File(pilotDir, "state.json"), state)
        state
    }

    fun rollback(
        providerId: String,
        postMigrationAccounts: List<PilotAccountRecord>,
    ): Result<Pair<List<PilotAccountRecord>, PilotMigrationState>> = runCatching {
        val prov = providerId.trim().lowercase()
        val pilotDir = File(dataDir, "pilot_migrations/$prov")
        val stateFile = File(pilotDir, "state.json")
        val backupFile = File(pilotDir, "${prov}_legacy.enc.json")
        val plaintext = readEncryptedBackup(backupFile, "pilot:$prov")
        val arr = JSONArray(String(plaintext, Charsets.UTF_8))
        val restored = ArrayList<PilotAccountRecord>()
        val seen = HashSet<String>()
        for (i in 0 until arr.length()) {
            val o = arr.getJSONObject(i)
            val rec = PilotAccountRecord(
                providerId = o.getString("providerId"),
                accountId = o.getString("accountId"),
                displayName = o.optString("displayName"),
                cookie = o.optString("cookie"),
                token = o.optString("token"),
            )
            if (seen.add(rec.accountId)) restored.add(rec)
        }
        var kept = 0
        for (extra in postMigrationAccounts) {
            if (seen.add(extra.accountId)) {
                restored.add(extra)
                kept++
            }
        }
        val old = JSONObject(stateFile.readText(Charsets.UTF_8))
        val ids = old.optJSONArray("migratedIds")?.let { a -> List(a.length()) { a.optString(it) } }.orEmpty()
        val next = PilotMigrationState(
            providerId = prov,
            activeRoute = "legacy",
            backupFile = backupFile,
            legacyCount = old.optInt("legacyCount", restored.size),
            migratedIds = ids,
            reconciled = true,
            postRollbackKept = kept,
        )
        saveState(stateFile, next)
        restored to next
    }

    private fun writeEncryptedBackup(file: File, aad: String, plaintext: ByteArray) {
        val iv = ByteArray(12).also { rng.nextBytes(it) }
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, backupKey, GCMParameterSpec(128, iv))
        cipher.updateAAD(aad.toByteArray(Charsets.UTF_8))
        val ct = cipher.doFinal(plaintext)
        val env = JSONObject()
            .put("format", "aes256gcm-v1")
            .put("scope", aad)
            .put("nonceB64", Base64.getEncoder().encodeToString(iv))
            .put("ciphertextB64", Base64.getEncoder().encodeToString(ct))
            .put("plaintextSha256", CasStore.sha256Hex(plaintext))
        val tmp = File("${file.absolutePath}.tmp")
        tmp.writeText(env.toString(2), Charsets.UTF_8)
        if (!tmp.renameTo(file)) {
            file.writeText(env.toString(2), Charsets.UTF_8)
            tmp.delete()
        }
        file.setWritable(false, false)
    }

    private fun readEncryptedBackup(file: File, expectedAad: String): ByteArray {
        val env = JSONObject(file.readText(Charsets.UTF_8))
        require(env.getString("format") == "aes256gcm-v1") { "unsupported backup format" }
        val iv = Base64.getDecoder().decode(env.getString("nonceB64"))
        val ct = Base64.getDecoder().decode(env.getString("ciphertextB64"))
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, backupKey, GCMParameterSpec(128, iv))
        cipher.updateAAD(expectedAad.toByteArray(Charsets.UTF_8))
        val pt = cipher.doFinal(ct)
        val actual = CasStore.sha256Hex(pt)
        require(actual.equals(env.getString("plaintextSha256"), ignoreCase = true)) {
            "encrypted backup SHA-256 mismatch"
        }
        return pt
    }

    private fun saveState(file: File, state: PilotMigrationState) {
        val obj = JSONObject()
            .put("providerId", state.providerId)
            .put("activeRoute", state.activeRoute)
            .put("legacyCount", state.legacyCount)
            .put("migratedIds", JSONArray(state.migratedIds))
            .put("reconciled", state.reconciled)
            .put("postRollbackKept", state.postRollbackKept)
        file.writeText(obj.toString(2), Charsets.UTF_8)
    }
}
