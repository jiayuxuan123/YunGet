package com.yunget.app.data.account

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ExternalAccountStoreCodecTest {

    private fun feijipanPayload(userId: String, username: String, token: String): String =
        JSONObject()
            .put("userId", userId)
            .put("username", username)
            .put("token", token)
            .put("uuid", "uuid-$userId")
            .toString()

    @Test
    fun legacySingleAccountJsonDecodesAsPrimary() {
        val legacy = JSONObject()
            .put("nickname", "老账号")
            .put("payload", feijipanPayload("u1", "13800138000", "tok-1"))
            .toString()

        val decoded = ExternalAccountStore.decodeAccountList("feijipan", legacy)
        assertEquals(1, decoded.size)
        assertEquals(StoredExternalAccount.DEFAULT_PRIMARY_ID, decoded[0].id)
        assertEquals("老账号", decoded[0].nickname)
        assertTrue(decoded[0].isPrimary)
    }

    @Test
    fun multiAccountAddSwitchDedupRemarkAndDeleteWork() {
        val (list1, first) = ExternalAccountStore.upsertAccountInList(
            existing = emptyList(),
            platform = "feijipan",
            nickname = "主号昵称",
            payload = feijipanPayload("u1", "13800138000", "tok-1"),
            addNew = true,
            remark = "主号",
            accountId = null,
            makePrimary = true,
            nowMs = 100L,
        )
        assertEquals(1, list1.size)
        assertTrue(first.isPrimary)
        assertEquals("主号 (主号昵称)", first.displayLabel)

        // Add second account -> becomes primary, first remains in list
        val (list2, second) = ExternalAccountStore.upsertAccountInList(
            existing = list1,
            platform = "feijipan",
            nickname = "小号昵称",
            payload = feijipanPayload("u2", "13900139000", "tok-2"),
            addNew = true,
            remark = "小号",
            accountId = null,
            makePrimary = true,
            nowMs = 200L,
        )
        assertEquals(2, list2.size)
        assertEquals(second.id, list2[0].id)
        assertTrue(list2[0].isPrimary)
        assertFalse(list2[1].isPrimary)

        // Re-login with same userId u1 even with addNew=true updates u1 in place (no duplicate)
        val (list3, refreshedFirst) = ExternalAccountStore.upsertAccountInList(
            existing = list2,
            platform = "feijipan",
            nickname = "主号新昵称",
            payload = feijipanPayload("u1", "13800138000", "tok-1-new"),
            addNew = true,
            remark = "",
            accountId = null,
            makePrimary = true,
            nowMs = 300L,
        )
        assertEquals(2, list3.size)
        assertEquals(first.id, refreshedFirst.id)
        assertEquals("主号", refreshedFirst.remark)
        assertEquals("主号新昵称", refreshedFirst.nickname)
        assertTrue(list3.first { it.id == first.id }.isPrimary)

        // Switch primary back to second
        val switched = ExternalAccountStore.setPrimaryInList(list3, second.id)
        assertEquals(second.id, switched[0].id)
        assertTrue(switched[0].isPrimary)
        assertFalse(switched[1].isPrimary)

        // Encode/decode roundtrip preserves order, remarks, and primary flag
        val roundtrip = ExternalAccountStore.decodeAccountList(
            "feijipan",
            ExternalAccountStore.encodeAccountList(switched),
        )
        assertEquals(2, roundtrip.size)
        assertEquals(second.id, roundtrip[0].id)
        assertEquals("小号", roundtrip[0].remark)
        assertEquals("主号", roundtrip[1].remark)

        // Delete primary -> automatically promotes remaining account to primary
        val afterDeletePrimary = ExternalAccountStore.removeAccountFromList(roundtrip, second.id)
        assertEquals(1, afterDeletePrimary.size)
        assertEquals(first.id, afterDeletePrimary[0].id)
        assertTrue(afterDeletePrimary[0].isPrimary)

        // Delete last -> empty
        val afterDeleteLast = ExternalAccountStore.removeAccountFromList(afterDeletePrimary, first.id)
        assertTrue(afterDeleteLast.isEmpty())
    }

    @Test
    fun accountDetailMasksPhoneAndEmail() {
        val phonePayload = feijipanPayload("u1", "13812348888", "tok")
        assertEquals("138****8888", ExternalAccountStore.extractAccountDetail("feijipan", phonePayload))

        val emailPayload = feijipanPayload("u2", "alice@example.com", "tok")
        assertEquals("al***@example.com", ExternalAccountStore.extractAccountDetail("feijipan", emailPayload))
    }
}
