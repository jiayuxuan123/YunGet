package com.yunget.app.data.account

import android.content.Context
import com.yunget.app.data.security.AndroidKeystoreCredentialCipher
import com.yunget.app.data.security.CredentialStore
import java.util.UUID
import javax.crypto.AEADBadTagException
import org.json.JSONArray
import org.json.JSONObject

data class StoredExternalAccount(
    val platform: String,
    val nickname: String,
    val payload: String,
    val id: String = DEFAULT_PRIMARY_ID,
    val remark: String = "",
    val isPrimary: Boolean = true,
    val updatedAt: Long = 0L,
) {
    val displayLabel: String
        get() = when {
            remark.isNotBlank() && nickname.isNotBlank() && remark != nickname -> "$remark ($nickname)"
            remark.isNotBlank() -> remark
            nickname.isNotBlank() -> nickname
            else -> "已登录账号"
        }

    companion object {
        const val DEFAULT_PRIMARY_ID = "primary"
    }
}

/**
 * Encrypted account storage for providers that use their own protocol instead
 * of Room tables. Supports both legacy single-account JSON and multi-account
 * lists seamlessly without requiring a Room database migration.
 */
class ExternalAccountStore(context: Context) {
    private val appContext = context.applicationContext
    private val prefs = appContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
    private val cipher = AndroidKeystoreCredentialCipher.shared

    fun loadAll(platform: String): List<StoredExternalAccount> {
        val raw = prefs.getString(key(platform), null) ?: return emptyList()
        return try {
            val plain = cipher.decrypt(raw, purpose(platform))
            decodeAccountList(platform, plain)
        } catch (error: Throwable) {
            if (CredentialStore.isKeyFailure(error)) {
                if (CredentialStore.isKeyLost(error)) {
                    delete(platform)
                    CredentialStore.markKeyLost(appContext)
                }
            } else {
                delete(platform)
                if (error is AEADBadTagException) {
                    CredentialStore.markKeyLost(appContext)
                }
            }
            emptyList()
        }
    }

    fun load(platform: String): StoredExternalAccount? {
        val all = loadAll(platform)
        return all.firstOrNull { it.isPrimary } ?: all.firstOrNull()
    }

    fun save(platform: String, nickname: String, payload: String) {
        saveAccount(
            platform = platform,
            nickname = nickname,
            payload = payload,
            addNew = false,
            makePrimary = true,
        )
    }

    fun saveAccount(
        platform: String,
        nickname: String,
        payload: String,
        addNew: Boolean = false,
        remark: String = "",
        accountId: String? = null,
        makePrimary: Boolean = true,
    ): StoredExternalAccount {
        require(platform.isNotBlank() && payload.isNotBlank())
        val existing = loadAll(platform)
        val (updatedList, saved) = upsertAccountInList(
            existing = existing,
            platform = platform,
            nickname = nickname,
            payload = payload,
            addNew = addNew,
            remark = remark,
            accountId = accountId,
            makePrimary = makePrimary,
            nowMs = System.currentTimeMillis(),
        )
        persistList(platform, updatedList)
        return saved
    }

    fun setPrimary(platform: String, accountId: String): Boolean {
        val existing = loadAll(platform)
        if (existing.none { it.id == accountId }) return false
        val updated = setPrimaryInList(existing, accountId)
        persistList(platform, updated)
        return true
    }

    fun updateRemark(platform: String, accountId: String, remark: String): Boolean {
        val existing = loadAll(platform)
        if (existing.none { it.id == accountId }) return false
        val cleanRemark = remark.trim().take(60)
        val updated = existing.map { acc ->
            if (acc.id == accountId) acc.copy(remark = cleanRemark) else acc
        }
        persistList(platform, updated)
        return true
    }

    fun deleteAccount(platform: String, accountId: String): Boolean {
        val existing = loadAll(platform)
        if (existing.none { it.id == accountId }) return false
        val remaining = removeAccountFromList(existing, accountId)
        if (remaining.isEmpty()) {
            delete(platform)
        } else {
            persistList(platform, remaining)
        }
        return true
    }

    fun delete(platform: String) {
        prefs.edit().remove(key(platform)).commit()
    }

    private fun persistList(platform: String, accounts: List<StoredExternalAccount>) {
        if (accounts.isEmpty()) {
            delete(platform)
            return
        }
        val plain = encodeAccountList(accounts)
        val encrypted = cipher.encrypt(plain, purpose(platform))
        check(prefs.edit().putString(key(platform), encrypted).commit()) {
            "无法保存账号信息"
        }
    }

    private fun key(platform: String) = "account_${platform.replace(Regex("[^a-z0-9_]"), "_")}"
    private fun purpose(platform: String) = "external_account_$platform"

    companion object {
        private const val PREFS = "external_drive_accounts"
        private const val SCHEMA_VERSION = 2

        internal fun decodeAccountList(platform: String, plainJson: String): List<StoredExternalAccount> {
            val root = JSONObject(plainJson)
            val arr = root.optJSONArray("accounts")
            val parsed = if (arr != null) {
                buildList {
                    for (i in 0 until arr.length()) {
                        val item = arr.optJSONObject(i) ?: continue
                        val payload = item.optString("payload")
                        if (payload.isBlank()) continue
                        val id = item.optString("id").trim().ifBlank {
                            if (i == 0) StoredExternalAccount.DEFAULT_PRIMARY_ID else "$platform-$i"
                        }
                        add(
                            StoredExternalAccount(
                                platform = platform,
                                nickname = item.optString("nickname").ifBlank { "已登录账号" },
                                payload = payload,
                                id = id,
                                remark = item.optString("remark").trim(),
                                isPrimary = item.optBoolean("isPrimary", false),
                                updatedAt = item.optLong("updatedAt", 0L),
                            )
                        )
                    }
                }
            } else {
                val payload = root.optString("payload")
                if (payload.isBlank()) {
                    emptyList()
                } else {
                    listOf(
                        StoredExternalAccount(
                            platform = platform,
                            nickname = root.optString("nickname").ifBlank { "已登录账号" },
                            payload = payload,
                            id = StoredExternalAccount.DEFAULT_PRIMARY_ID,
                            remark = root.optString("remark").trim(),
                            isPrimary = true,
                            updatedAt = root.optLong("updatedAt", 0L),
                        )
                    )
                }
            }
            return normalizeAccountList(parsed)
        }

        internal fun encodeAccountList(accounts: List<StoredExternalAccount>): String {
            val normalized = normalizeAccountList(accounts)
            val arr = JSONArray()
            for (acc in normalized) {
                arr.put(
                    JSONObject()
                        .put("id", acc.id)
                        .put("nickname", acc.nickname.take(120))
                        .put("remark", acc.remark.take(60))
                        .put("payload", acc.payload)
                        .put("isPrimary", acc.isPrimary)
                        .put("updatedAt", acc.updatedAt)
                )
            }
            return JSONObject()
                .put("version", SCHEMA_VERSION)
                .put("accounts", arr)
                .toString()
        }

        internal fun normalizeAccountList(accounts: List<StoredExternalAccount>): List<StoredExternalAccount> {
            val valid = accounts.filter { it.payload.isNotBlank() }
            if (valid.isEmpty()) return emptyList()
            val primaryId = valid.firstOrNull { it.isPrimary }?.id ?: valid.first().id
            return valid
                .map { it.copy(isPrimary = it.id == primaryId) }
                .sortedWith(compareByDescending<StoredExternalAccount> { it.isPrimary }.thenByDescending { it.updatedAt })
        }

        internal fun upsertAccountInList(
            existing: List<StoredExternalAccount>,
            platform: String,
            nickname: String,
            payload: String,
            addNew: Boolean,
            remark: String,
            accountId: String?,
            makePrimary: Boolean,
            nowMs: Long,
        ): Pair<List<StoredExternalAccount>, StoredExternalAccount> {
            val cleanNickname = nickname.trim().ifBlank { "已登录账号" }.take(120)
            val cleanRemark = remark.trim().take(60)
            val requestedId = accountId?.trim()?.takeIf { it.isNotBlank() }
            val incomingIdentity = extractIdentity(platform, payload)

            val matchedIndex = when {
                requestedId != null -> existing.indexOfFirst { it.id == requestedId }
                incomingIdentity != null -> existing.indexOfFirst {
                    extractIdentity(platform, it.payload)?.equals(incomingIdentity, ignoreCase = true) == true
                }
                else -> -1
            }

            val updated = existing.toMutableList()
            val saved: StoredExternalAccount
            if (matchedIndex >= 0) {
                val cur = updated[matchedIndex]
                val becomesPrimary = makePrimary || cur.isPrimary || existing.size == 1
                if (becomesPrimary) {
                    for (i in updated.indices) {
                        updated[i] = updated[i].copy(isPrimary = false)
                    }
                }
                saved = cur.copy(
                    nickname = cleanNickname,
                    payload = payload,
                    remark = if (cleanRemark.isNotBlank()) cleanRemark else cur.remark,
                    isPrimary = becomesPrimary,
                    updatedAt = nowMs,
                )
                updated[matchedIndex] = saved
            } else if (addNew || updated.isEmpty()) {
                val becomesPrimary = makePrimary || updated.isEmpty()
                if (becomesPrimary) {
                    for (i in updated.indices) {
                        updated[i] = updated[i].copy(isPrimary = false)
                    }
                }
                val newId = requestedId ?: if (updated.isEmpty()) {
                    StoredExternalAccount.DEFAULT_PRIMARY_ID
                } else {
                    "$platform-${UUID.randomUUID().toString().take(8)}"
                }
                saved = StoredExternalAccount(
                    platform = platform,
                    nickname = cleanNickname,
                    payload = payload,
                    id = newId,
                    remark = cleanRemark,
                    isPrimary = becomesPrimary,
                    updatedAt = nowMs,
                )
                updated.add(saved)
            } else {
                val targetIndex = updated.indexOfFirst { it.isPrimary }.takeIf { it >= 0 } ?: 0
                val cur = updated[targetIndex]
                val becomesPrimary = makePrimary || cur.isPrimary
                if (becomesPrimary) {
                    for (i in updated.indices) {
                        updated[i] = updated[i].copy(isPrimary = false)
                    }
                }
                saved = cur.copy(
                    nickname = cleanNickname,
                    payload = payload,
                    remark = if (cleanRemark.isNotBlank()) cleanRemark else cur.remark,
                    isPrimary = becomesPrimary,
                    updatedAt = nowMs,
                )
                updated[targetIndex] = saved
            }
            val normalized = normalizeAccountList(updated)
            val finalSaved = normalized.firstOrNull { it.id == saved.id } ?: saved
            return normalized to finalSaved
        }

        internal fun setPrimaryInList(
            existing: List<StoredExternalAccount>,
            accountId: String,
        ): List<StoredExternalAccount> {
            val updated = existing.map { it.copy(isPrimary = it.id == accountId) }
            return normalizeAccountList(updated)
        }

        internal fun removeAccountFromList(
            existing: List<StoredExternalAccount>,
            accountId: String,
        ): List<StoredExternalAccount> {
            val filtered = existing.filterNot { it.id == accountId }
            return normalizeAccountList(filtered)
        }

        internal fun extractIdentity(platform: String, payload: String): String? {
            val obj = runCatching { JSONObject(payload) }.getOrNull() ?: return null
            val keys = when (platform) {
                "feijipan" -> listOf("userId", "username")
                "aliyun" -> listOf("user_id", "userId", "default_drive_id", "nick_name")
                "pikpak" -> listOf("sub", "user_id", "userId")
                "tianyi" -> listOf("account", "userId", "uid")
                "wopan" -> listOf("userId", "phone", "account")
                "weiyun" -> listOf("uin", "userId", "uid")
                "ctfile" -> listOf("userId", "uid", "username")
                else -> listOf("userId", "user_id", "uid", "sub", "account", "username")
            }
            for (k in keys) {
                val v = obj.optString(k).trim()
                if (v.isNotBlank()) return "$k:$v"
            }
            return null
        }

        fun extractAccountDetail(platform: String, payload: String): String {
            val obj = runCatching { JSONObject(payload) }.getOrNull() ?: return ""
            val raw = listOf("username", "account", "phone", "email", "uin")
                .firstNotNullOfOrNull { k -> obj.optString(k).trim().takeIf { it.isNotBlank() } }
                .orEmpty()
            if (raw.isBlank()) return ""
            return maskIdentifier(raw)
        }

        internal fun maskIdentifier(raw: String): String {
            val s = raw.trim()
            if (s.length >= 11 && s.all { it.isDigit() }) {
                return "${s.take(3)}****${s.takeLast(4)}"
            }
            val at = s.indexOf('@')
            if (at > 2) {
                return "${s.take(2)}***${s.substring(at)}"
            }
            return if (s.length > 6) "${s.take(2)}***${s.takeLast(2)}" else s
        }
    }
}
