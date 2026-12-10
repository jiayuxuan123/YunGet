/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
 * 本文件取自上游 YunX (https://github.com/CYQawa/YunX)
 * Copyright (C) 2026 CYQawa
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package com.yunget.app.data.repository

import com.yunget.app.data.db.LanzouAccountDao
import com.yunget.app.data.db.LanzouAccountEntity
import com.yunget.app.data.network.LanzouApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first

/**
 * 蓝奏云账号仓库：账号密码登录（官网 accounts.woozooo.com，含 acw_sc__v2 人机校验）→ 提取 Cookie
 * （ylogin + phpdisk_info）并校验 uid/vei 后落库。昵称蓝奏个人盘接口不返回，用账号名/占位。
 */
class LanzouAccountRepository(
    private val dao: LanzouAccountDao,
    private val api: LanzouApi
) {

    fun observeAccount(): Flow<LanzouAccountEntity?> = dao.observeAccount()

    suspend fun getAccount(): LanzouAccountEntity? = dao.getAccount()

    /**
     * 修改账号备注（空串 = 清除）。
     *
     * 备注是多账号的基础字段：平台昵称常常是一串数字或与账号无关的网名，
     * 同一平台有多个账号时完全分不出谁是谁。
     */
    suspend fun updateRemark(id: String, remark: String) = dao.updateRemark(id, remark)

    /** 观察全部账号（多账号列表）。主账号排最前。 */
    fun observeAll() = dao.observeAll()

    /** 切换主账号（同一事务内先降后升）。 */
    suspend fun setPrimary(id: String) = dao.setPrimary(id)
    /**
     * 从列表里移除一个账号。
     *
     * 删的若是主账号，必须把剩下的某一个升为主账号 —— 否则该平台就没有主账号，
     * 列目录/转存/上传全部失效。选"最新登录的那个"：多账号场景下
     * 最近登录的通常正是用户当下在用的。
     */
    suspend fun removeAccount(id: String) {
        val wasPrimary = dao.getById(id)?.isPrimary == true
        dao.deleteById(id)
        if (!wasPrimary) return
        if (dao.getAccount() != null) return      // 还有别的主账号，无需处理
        dao.demoteAll()
        dao.promoteLatest()
    }


    /**
     * 原生账号密码登录：调用官网登录接口（accounts.woozooo.com，含人机校验）换取 Cookie，
     * 再用 B1 校验 uid/vei，成功则落库。
     */
    suspend fun login(
        account: String,
        password: String,
        addNew: Boolean = false,
        remark: String = "",
    ): Result<LanzouAccountEntity> = runCatching {
        val cleanAccount = account.trim()
        val cleanRemark = remark.trim().take(60)
        val cookie = api.login(cleanAccount, password)
        val params = api.fetchLoginParams(cookie)
            ?: throw IllegalStateException("蓝奏云登录凭据校验失败，请重试")
        if (params.uid.isBlank() || params.vei.isBlank()) {
            throw IllegalStateException("蓝奏云登录凭据无效，请重试")
        }
        val all = dao.observeAll().first()
        val sameAccount = all.firstOrNull {
            cleanAccount.isNotBlank() && it.nickname.equals(cleanAccount, ignoreCase = true)
        }
        val existingPrimary = dao.getAccount()
        val targetId = when {
            sameAccount != null -> sameAccount.id
            addNew && all.isNotEmpty() -> "lanzou-${java.util.UUID.randomUUID().toString().take(8)}"
            else -> existingPrimary?.id ?: "lanzou"
        }
        dao.demoteAll()
        val entity = LanzouAccountEntity(
            id = targetId,
            cookie = cookie,
            nickname = cleanAccount.ifBlank { "蓝奏云用户" },
            remark = cleanRemark.ifBlank { sameAccount?.remark ?: if (!addNew) existingPrimary?.remark.orEmpty() else "" },
            isPrimary = true,
        )
        dao.upsert(entity)
        entity
    }

    /** 校验 Cookie 是否包含 ylogin 与 phpdisk_info 且能取得 uid/vei，成功则落库。 */
    suspend fun saveCookie(cookie: String, addNew: Boolean = false, remark: String = ""): Boolean {
        val c = cookie.trim()
        if (c.isBlank()) return false
        if (!c.contains("ylogin") || !c.contains("phpdisk_info")) return false
        val params = runCatching { api.fetchLoginParams(c) }.getOrNull() ?: return false
        if (params.uid.isBlank() || params.vei.isBlank()) return false
        val all = dao.observeAll().first()
        val existingPrimary = dao.getAccount()
        val targetId = if (addNew && all.isNotEmpty()) {
            "lanzou-${java.util.UUID.randomUUID().toString().take(8)}"
        } else {
            existingPrimary?.id ?: "lanzou"
        }
        dao.demoteAll()
        dao.upsert(
            LanzouAccountEntity(
                id = targetId,
                cookie = c,
                nickname = "蓝奏云用户",
                remark = remark.trim().take(60),
                isPrimary = true,
            )
        )
        return true
    }

    /** 校验当前 Cookie 是否仍有效（仅在明确失效时清库，避免网络抖动误删账号）。 */
    suspend fun validate(): Boolean {
        val acc = dao.getAccount() ?: return false
        return try {
            val params = api.fetchLoginParams(acc.cookie)
            val ok = params != null && params.uid.isNotBlank()
            if (!ok) dao.clear()
            ok
        } catch (_: java.io.IOException) {
            true
        } catch (_: Exception) {
            false
        }
    }

    /** 退出登录：清库（仅账号密码登录，无 WebView 登录态需清理）。 */
    suspend fun logout() {
        dao.clear()
    }
    suspend fun allCredentials(): List<String> = listOfNotNull(getAccount()?.cookie)
}
