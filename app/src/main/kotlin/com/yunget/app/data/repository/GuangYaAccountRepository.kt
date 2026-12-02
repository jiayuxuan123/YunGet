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

import com.yunget.app.data.db.GuangYaAccountDao
import com.yunget.app.data.db.GuangYaAccountEntity
import com.yunget.app.data.network.GuangYaApi
import com.yunget.app.data.network.GuangYaConstants
import com.yunget.app.data.network.GuangYaDevice
import com.yunget.app.data.network.GuangYaSmsChallenge
import com.yunget.app.data.network.GuangYaTokens
import kotlinx.coroutines.flow.Flow

/**
 * 光鸭云盘账号仓库：账号密码登录 → access/refresh token + 设备标识落库（文档 §2）。
 * 设备标识首次登录生成一次并持久化；access 过期时用 refresh 续期。
 */
class GuangYaAccountRepository(
    private val dao: GuangYaAccountDao,
    private val api: GuangYaApi
) {

    fun observeAccount(): Flow<GuangYaAccountEntity?> = dao.observeAccount()

    /**
     * 最近一次读到的 deviceId 缓存：供 [com.yunget.app.data.network.GuangYaApi.deviceIdProvider]
     * 同步取用（业务 API 的 did 头需要同步值，而 getAccount 是挂起函数）。
     */
    @Volatile
    private var cachedDeviceId: String? = null

    fun cachedDeviceId(): String? = cachedDeviceId

    /**
     * access token 的本地到期时间（毫秒，0 = 未知）。冷启动为 0，会在首次 ensureAccessToken 时
     * 用 refresh_token 换一次新 token（对齐参考实现 wenxi 的 sessions.fresh 语义）。
     */
    @Volatile
    private var accessExpiresAt: Long = 0L

    suspend fun getAccount(): GuangYaAccountEntity? = dao.getAccount().also { cachedDeviceId = it?.deviceId }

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
        if (wasPrimary && dao.getAccount()?.isPrimary != true) {
            dao.demoteAll()
            dao.promoteLatest()
        }
        val next = dao.getAccount()
        cachedDeviceId = next?.deviceId
        if (next == null) accessExpiresAt = 0L
    }

    /** 退出指定账号。若是主账号且还有其它账号，自动把最新那个升为主账号。 */
    suspend fun logout(id: String) = removeAccount(id)


    /** 账号密码登录并落库；返回最终写入的实体。 */
    suspend fun login(account: String, password: String, addNew: Boolean = false): Result<GuangYaAccountEntity> = runCatching {
        val isFirst = dao.count() == 0
        val existing = if (addNew) null else dao.getAccount()
        val device = deviceOf(existing)
        cachedDeviceId = device.deviceId
        val tokens = api.signIn(account, password, device)
        accessExpiresAt = expiryOf(tokens)
        val info = api.fetchAccountInfo(tokens.accessToken, device)
        val id = when {
            isFirst -> "guangya"
            addNew -> "guangya-${System.currentTimeMillis().toString(36)}"
            else -> existing?.id ?: "guangya"
        }
        val primary = isFirst || !addNew
        val entity = GuangYaAccountEntity(
            id = id,
            accessToken = tokens.accessToken,
            refreshToken = tokens.refreshToken.ifBlank { existing?.refreshToken.orEmpty() },
            deviceId = device.deviceId,
            deviceSign = device.deviceSign,
            account = account.trim(),
            nickname = info?.nickname.orEmpty().ifBlank { account.trim() },
            isPrimary = primary,
        )
        dao.upsert(entity)
        if (primary) dao.setPrimary(id)
        entity
    }

    /** 发送短信验证码（文档 §2.6）：手机号规范化为 "+86 xxx" 后请求。 */
    suspend fun sendSms(phoneNumber: String): Result<GuangYaSmsChallenge> = runCatching {
        val device = deviceOf(dao.getAccount())
        api.sendSmsCode(api.normalizeAccount(phoneNumber), device)
    }

    /**
     * 短信验证码登录 / 注册（文档 §2.7/§2.8）：先校验验证码换 verification_token，
     * 老用户走 signin、新用户走 signup，成功后拉取账号信息并落库。
     */
    suspend fun smsLogin(
        phoneNumber: String,
        verificationId: String,
        code: String,
        isUser: Boolean,
        addNew: Boolean = false,
    ): Result<GuangYaAccountEntity> = runCatching {
        val isFirst = dao.count() == 0
        val existing = if (addNew) null else dao.getAccount()
        val device = deviceOf(existing)
        cachedDeviceId = device.deviceId
        val normalized = api.normalizeAccount(phoneNumber)
        val verificationToken = api.verifySmsCode(verificationId, code, device)
        val tokens = if (isUser) {
            api.smsSignIn(normalized, code, verificationToken, device)
        } else {
            api.smsSignUp(normalized, smsName(normalized), code, verificationToken, device)
        }
        accessExpiresAt = expiryOf(tokens)
        val info = api.fetchAccountInfo(tokens.accessToken, device)
        val id = when {
            isFirst -> "guangya"
            addNew -> "guangya-${System.currentTimeMillis().toString(36)}"
            else -> existing?.id ?: "guangya"
        }
        val primary = isFirst || !addNew
        val entity = GuangYaAccountEntity(
            id = id,
            accessToken = tokens.accessToken,
            refreshToken = tokens.refreshToken.ifBlank { existing?.refreshToken.orEmpty() },
            deviceId = device.deviceId,
            deviceSign = device.deviceSign,
            account = normalized,
            nickname = info?.nickname.orEmpty().ifBlank { normalized },
            isPrimary = primary,
        )
        dao.upsert(entity)
        if (primary) dao.setPrimary(id)
        entity
    }

    private val refreshLock = kotlinx.coroutines.sync.Mutex()

    /** 取有效 access token：加互斥锁防并发重复刷新导致 refresh_token 失效。 */
    suspend fun ensureAccessToken(): String? {
        refreshLock.lock()
        return try {
            val acc = dao.getAccount() ?: return null
            cachedDeviceId = acc.deviceId
            val now = System.currentTimeMillis()
            if (acc.accessToken.isNotBlank() && accessExpiresAt > now + 60_000L) return acc.accessToken
            if (acc.refreshToken.isBlank()) return acc.accessToken.takeIf { it.isNotBlank() }
            val refreshed = try {
                api.refreshToken(acc.refreshToken, deviceOf(acc))
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                throw cancelled
            } catch (e: Exception) {
                android.util.Log.w("GuangYaAccountRepo", "冷启动刷新令牌异常，回退已有令牌：${e.message}")
                null
            } ?: return acc.accessToken.takeIf { it.isNotBlank() }
            accessExpiresAt = expiryOf(refreshed)
            dao.upsert(
                acc.copy(
                    accessToken = refreshed.accessToken,
                    refreshToken = refreshed.refreshToken.ifBlank { acc.refreshToken },
                    updatedAt = now
                )
            )
            refreshed.accessToken
        } finally {
            refreshLock.unlock()
        }
    }

    suspend fun logout() {
        cachedDeviceId = null
        accessExpiresAt = 0L
        dao.clear()
    }

    /** 令牌到期时间（毫秒）；expiresIn<=0 表示未知（记 0，下次会尝试刷新）。 */
    private fun expiryOf(tokens: GuangYaTokens): Long =
        if (tokens.expiresIn > 0) System.currentTimeMillis() + tokens.expiresIn * 1000L else 0L

    /** 新用户昵称规则（文档 §2.8）：手机号前 3 位 + **** + 后 4 位。 */
    private fun smsName(normalizedPhone: String): String {
        val local = normalizedPhone.filter { it.isDigit() }.removePrefix("86")
        return if (local.length >= 11) local.take(3) + "****" + local.takeLast(4) else "光鸭用户"
    }

    private fun deviceOf(entity: GuangYaAccountEntity?): GuangYaDevice {
        val id = entity?.deviceId.orEmpty().ifBlank { GuangYaConstants.newDeviceId() }
        val sign = entity?.deviceSign.orEmpty().ifBlank { GuangYaConstants.newDeviceSign(id) }
        return GuangYaDevice(deviceId = id, deviceSign = sign)
    }
}
