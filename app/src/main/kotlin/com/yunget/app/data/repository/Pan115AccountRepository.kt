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

import kotlinx.coroutines.flow.first

import android.webkit.CookieManager
import android.webkit.WebStorage
import com.yunget.app.data.db.Pan115AccountDao
import com.yunget.app.data.db.Pan115AccountEntity
import com.yunget.app.data.network.Pan115Api
import com.yunget.app.data.network.Pan115Constants
import kotlinx.coroutines.flow.Flow

/**
 * 115 网盘账号仓库：网页登录 Cookie（115.com 域）→ 落库。
 *
 * 凭证就是整串 Cookie（UID/CID/SEID/KID，见 Agent.md §3.25）：
 * 个人盘、转存、创建分享、下载直链全都靠它，所以不做字段级拆解，原样存原样用。
 */
class Pan115AccountRepository(
    private val dao: Pan115AccountDao,
    private val api: Pan115Api
) {

    fun observeAccount(): Flow<Pan115AccountEntity?> = dao.observeAccount()

    suspend fun getAccount(): Pan115AccountEntity? = dao.getAccount()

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


    /**
     * 保存网页登录 Cookie：先用 `/user/info` 确认登录态有效并取昵称（脱敏手机号），成功才落库。
     * @param cookie WebView 登录 115.com 后 CookieManager 取到的完整 Cookie
     */
    suspend fun saveCookie(cookie: String, addNew: Boolean = false): Boolean {
        val value = cookie.trim()
        if (!Pan115Constants.hasLoginCookie(value)) return false
        val nickname = api.fetchNickname(value) ?: return false
        val isFirst = dao.count() == 0
        val id = when {
            isFirst -> "pan115"
            addNew -> "pan115-${System.currentTimeMillis().toString(36)}"
            else -> dao.getAccount()?.id ?: "pan115"
        }
        val primary = isFirst || !addNew
        dao.upsert(
            Pan115AccountEntity(
                id = id,
                cookie = value,
                nickname = nickname.ifBlank { "115用户" },
                isPrimary = primary,
            )
        )
        if (primary) dao.setPrimary(id)
        return true
    }

    /** 校验当前 Cookie 是否仍有效（失效自动清库，下次重新登录；115 无 refresh 接口） */
    suspend fun validate(): Boolean {
        val account = dao.getAccount() ?: return false
        val ok = api.fetchNickname(account.cookie) != null
        if (!ok) dao.clear()
        return ok
    }

    /**
     * 退出登录：清库 + 清理 WebView 登录态（Cookie 与 localStorage/DOM 存储）。
     * 网页登录态留在 WebView 里，不清理的话再进登录页会被自动登录直接登回旧账号。
     * WebView 存储方法须在带 Looper 的线程（主线程）调用——本方法由 viewModelScope（Main）执行。
     */
    suspend fun logout() {
        runCatching {
            WebCookieCleaner.clearDomains(listOf("115.com", "my.115.com", "webapi.115.com", "passportapi.115.com", "115cdn.com"), clearStorage = true)
        }
        dao.clear()
    }

    /** 退出指定账号。若是主账号且还有其它账号，自动把最新那个升为主账号，并清理 WebView 登录态。 */
    suspend fun logout(id: String) {
        val wasPrimary = dao.getById(id)?.isPrimary == true
        dao.deleteById(id)
        runCatching {
            WebCookieCleaner.clearDomains(listOf("115.com", "my.115.com", "webapi.115.com", "passportapi.115.com", "115cdn.com"), clearStorage = true)
        }
        if (wasPrimary && dao.getAccount()?.isPrimary != true) {
            dao.demoteAll()
            dao.promoteLatest()
        }
    }
    suspend fun allCredentials(): List<String> = dao.observeAll().first().map { it.cookie }
}
