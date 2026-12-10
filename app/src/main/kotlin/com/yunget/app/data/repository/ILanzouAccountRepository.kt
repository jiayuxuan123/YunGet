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

import com.yunget.app.data.db.ILanzouAccountDao
import com.yunget.app.data.db.ILanzouAccountEntity
import com.yunget.app.data.network.ILanzouApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first

/**
 * 蓝奏云优享版账号仓库（文档 §1.2/§2）：
 * 设备标识 uuid 首次获取后持久化；账号密码登录换取 appToken；
 * 密码登录时会同时保存 password，供 appToken 失效后自动重新登录。
 */
class ILanzouAccountRepository(
    private val dao: ILanzouAccountDao,
    private val api: ILanzouApi
) {

    fun observeAccount(): Flow<ILanzouAccountEntity?> = dao.observeAccount()

    suspend fun getAccount(): ILanzouAccountEntity? = dao.getAccount()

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


    suspend fun login(
        account: String,
        password: String,
        addNew: Boolean = false,
        remark: String = "",
    ): Result<ILanzouAccountEntity> = runCatching {
        val cleanAccount = account.trim()
        val cleanRemark = remark.trim().take(60)
        val all = dao.observeAll().first()
        val sameAccount = all.firstOrNull {
            it.account.equals(cleanAccount, ignoreCase = true)
        }
        val existingPrimary = dao.getAccount()
        val uuid: String = sameAccount?.uuid?.takeIf { isValidUuid(it) }
            ?: existingPrimary?.uuid?.takeIf { !addNew && isValidUuid(it) }
            ?: api.getUuid()
            ?: throw IllegalStateException("获取蓝奏优享设备标识失败，请稍后重试")
        val token = api.login(cleanAccount, password, uuid)
            ?: throw IllegalStateException("蓝奏优享登录失败，请检查账号密码")
        val info = api.fetchAccountInfo(token, uuid)
        val targetId = when {
            sameAccount != null -> sameAccount.id
            addNew && all.isNotEmpty() -> "ilanzou-${java.util.UUID.randomUUID().toString().take(8)}"
            else -> existingPrimary?.id ?: "ilanzou"
        }
        val isPrimary = when {
            sameAccount != null -> sameAccount.isPrimary || all.size <= 1
            addNew && all.isNotEmpty() -> true
            else -> true
        }
        if (isPrimary) dao.demoteAll()
        val entity = ILanzouAccountEntity(
            id = targetId,
            appToken = token,
            uuid = uuid,
            account = cleanAccount,
            password = password,
            userId = info?.userId.orEmpty(),
            nickname = info?.nickname.orEmpty().ifBlank { cleanAccount },
            remark = cleanRemark.ifBlank { sameAccount?.remark ?: if (!addNew) existingPrimary?.remark.orEmpty() else "" },
            isPrimary = isPrimary,
        )
        dao.upsert(entity)
        entity
    }

    /** 取有效 appToken：缺失或失效且保存了密码时自动重新登录。 */
    suspend fun ensureAppToken(): String? {
        val acc = dao.getAccount() ?: return null
        if (acc.appToken.isNotBlank()) return acc.appToken
        if (acc.password.isBlank()) return null
        val uuid = acc.uuid.takeIf { isValidUuid(it) } ?: return null
        val token = api.login(acc.account, acc.password, uuid) ?: return null
        dao.upsert(acc.copy(appToken = token, updatedAt = System.currentTimeMillis()))
        return token
    }

    /** 重新登录（appToken 失效时由云盘 VM 调用）；成功返回新 token。 */
    suspend fun relogin(): String? {
        val acc = dao.getAccount() ?: return null
        if (acc.password.isBlank()) return null
        val uuid = acc.uuid.takeIf { isValidUuid(it) } ?: api.getUuid()
        val token = api.login(acc.account, acc.password, uuid)
        dao.upsert(acc.copy(appToken = token, uuid = uuid, updatedAt = System.currentTimeMillis()))
        return token
    }

    /**
     * 取 userId（下载接口的 downloadId 需要 userId）：缺失时先请求账号信息并补库。
     */
    suspend fun ensureUserId(): String? {
        val acc = dao.getAccount() ?: return null
        if (acc.userId.isNotBlank()) return acc.userId
        val info = api.fetchAccountInfo(acc.appToken, acc.uuid) ?: return null
        if (info.userId.isBlank()) return null
        dao.upsert(
            acc.copy(
                userId = info.userId,
                nickname = acc.nickname.ifBlank { info.nickname },
                updatedAt = System.currentTimeMillis()
            )
        )
        return info.userId
    }

    suspend fun logout() {
        dao.clear()
    }

    private fun isValidUuid(uuid: String): Boolean = Regex("^[A-Za-z0-9_-]{8,128}$").matches(uuid)
}
