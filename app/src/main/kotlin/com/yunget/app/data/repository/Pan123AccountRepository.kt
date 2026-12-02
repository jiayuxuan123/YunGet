package com.yunget.app.data.repository

import kotlinx.coroutines.flow.first

import com.yunget.app.data.db.Pan123AccountDao
import com.yunget.app.data.db.Pan123AccountEntity
import com.yunget.app.data.network.Pan123Api
import kotlinx.coroutines.flow.Flow

/**
 * 123 云盘账号仓库。
 *
 * **凭证**：Bearer JWT（约 90 天过期），无 refresh 接口，失效后需重新登录。
 *
 * **登录方式**：以**网页登录**为主（用户在官方页面 `yun.123pan.cn` 完成认证，
 * App 从 localStorage 的 `authorToken` 取结果凭证），账号密码接口保留作兼容兜底。
 *
 * 【为什么改用网页登录】账号密码登录需向 `user.123pan.cn/api/user/sign_in` 提交
 * **明文密码**，这一行为容易被官方判定为异常客户端而触发风控。
 * 网页登录让 App 不再接触密码，且取到的 token 与旧接口的 `data.token`
 * **同源同形**（都是 Bearer JWT），后续校验与业务请求无需改动。
 */
class Pan123AccountRepository(
    private val dao: Pan123AccountDao,
    private val api: Pan123Api
) {

    fun observeAccount(): Flow<Pan123AccountEntity?> = dao.observeAccount()

    suspend fun getAccount(): Pan123AccountEntity? = dao.getAccount()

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
        if (dao.getAccount()?.isPrimary == true) return      // 还有别的主账号，无需处理
        dao.demoteAll()
        dao.promoteLatest()
    }


    /** 账号密码登录（POST user.123pan.cn/api/user/sign_in，无需签名）→ token 落库，返回 true */
    suspend fun login(account: String, password: String, addNew: Boolean = false): Boolean {
        val token = api.login(account.trim(), password)
        if (token.isBlank()) return false
        val nickname = api.fetchNickname(token)?.takeIf { it.isNotBlank() } ?: account.trim()
        val (id, primary) = resolveSaveTarget(addNew)
        dao.upsert(
            Pan123AccountEntity(
                id = id,
                accessToken = token,
                account = account.trim(),
                nickname = nickname,
                isPrimary = primary,
            )
        )
        if (primary) dao.setPrimary(id)
        return true
    }

    /**
     * 保存网页登录得到的 token（从 `yun.123pan.cn` 的 localStorage `authorToken` 提取）。
     *
     * 必须先用 `user/info` 校验再落库：localStorage 里可能残留过期值，
     * 或页面尚未完成登录时读到无关内容 —— 直接落库会让用户以为登录成功、实际全部请求 401。
     *
     * @return 校验通过并已落库返回 true；token 无效返回 false（不落库）
     */
    suspend fun saveToken(token: String, addNew: Boolean = false): Boolean {
        val trimmed = token.trim()
        if (trimmed.isBlank()) return false
        val nickname = api.fetchNickname(trimmed)?.takeIf { it.isNotBlank() } ?: return false
        val (id, primary) = resolveSaveTarget(addNew)
        dao.upsert(
            Pan123AccountEntity(
                id = id,
                accessToken = trimmed,
                account = nickname,
                nickname = nickname,
                isPrimary = primary,
            )
        )
        if (primary) dao.setPrimary(id)
        return true
    }

    private suspend fun resolveSaveTarget(addNew: Boolean): Pair<String, Boolean> {
        val isFirst = dao.count() == 0
        val id = when {
            isFirst -> "pan123"
            addNew -> "pan123-${System.currentTimeMillis().toString(36)}"
            else -> dao.getAccount()?.id ?: "pan123"
        }
        return id to (isFirst || !addNew)
    }

    /** 校验当前 token 是否仍有效（失败自动清库，下次重新登录） */
    suspend fun validate(): Boolean {
        val acc = dao.getAccount() ?: return false
        val ok = api.fetchNickname(acc.accessToken) != null
        if (!ok) dao.clear()
        return ok
    }

    /**
     * 退出登录。
     *
     * 【为什么必须同时清 WebView 存储】网页登录的凭证存在 WebView 的
     * localStorage（`authorToken`）与 Cookie 里。只清数据库的话，
     * 用户重新打开登录页时网页仍是登录态，会被自动检测逻辑**立刻登回旧账号** ——
     * 表现为「退出登录无效」或「换了账号却还是旧账号」。
     */
    suspend fun logout() {
        runCatching {
            WebCookieCleaner.clearDomains(
                listOf("yun.123pan.cn", "user.123pan.cn", "www.123pan.com", "www.123pan.cn", "www.123865.com", "123pan.cn", "123pan.com"),
                clearStorage = true,
            )
        }
        dao.clear()
    }

    /** 退出指定账号。若是主账号且还有其它账号，自动把最新那个升为主账号，并清理 WebView 登录态。 */
    suspend fun logout(id: String) {
        val wasPrimary = dao.getById(id)?.isPrimary == true
        dao.deleteById(id)
        runCatching {
            WebCookieCleaner.clearDomains(
                listOf("yun.123pan.cn", "user.123pan.cn", "www.123pan.com", "www.123pan.cn", "www.123865.com", "123pan.cn", "123pan.com"),
                clearStorage = true,
            )
        }
        if (wasPrimary && dao.getAccount()?.isPrimary != true) {
            dao.demoteAll()
            dao.promoteLatest()
        }
    }
    suspend fun allCredentials(): List<String> = dao.observeAll().first().map { it.accessToken }
}