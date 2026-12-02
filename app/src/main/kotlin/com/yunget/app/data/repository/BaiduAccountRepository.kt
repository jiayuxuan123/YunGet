/*
 * YunX (云析) - A network drive share-link parser and high-speed downloader for Android.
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
import com.yunget.app.data.db.BaiduAccountDao
import com.yunget.app.data.db.BaiduAccountEntity
import com.yunget.app.data.network.BaiduApi
import com.yunget.app.data.network.BaiduConstants
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.withContext

/**
 * 百度账号数据仓库：Room 持久化 + 网络验证（gettemplatevariable 拿昵称）。
 */
class BaiduAccountRepository(
    private val dao: BaiduAccountDao,
    private val api: BaiduApi
) {

    fun observeAccount(): Flow<BaiduAccountEntity?> = dao.observeAccount()

    suspend fun getAccount(): BaiduAccountEntity? = dao.getAccount()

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


    /** 修改账号备注（空串 = 清除）。备注不是凭证，不参与加解密。 */
    suspend fun updateRemark(id: String, remark: String) = dao.updateRemark(id, remark)

    /** 退出登录：清理 WebView Cookie + 清除本地记录 */
    suspend fun logoutBaidu() {


        withContext(Dispatchers.IO) {
            runCatching {
                WebCookieCleaner.clearDomains(listOf("pan.baidu.com", "yun.baidu.com", "passport.baidu.com", "baidu.com"))
            }
        }
        dao.clear()
    }

    /** 退出指定账号。若是主账号且还有其它账号，自动把最新那个升为主账号，并清理 WebView Cookie。 */
    suspend fun logout(id: String) {
        val wasPrimary = dao.getById(id)?.isPrimary == true
        dao.deleteById(id)
        withContext(Dispatchers.IO) {
            runCatching {
                WebCookieCleaner.clearDomains(listOf("pan.baidu.com", "yun.baidu.com", "passport.baidu.com", "baidu.com"))
            }
        }
        if (wasPrimary && dao.getAccount()?.isPrimary != true) {
            dao.demoteAll()
            dao.promoteLatest()
        }
    }

    /**
     * 校验 Cookie 有效性（需含 BDUSS）；有效则拉取昵称并落库，返回 true；无效返回 false。
     */
    suspend fun saveBaiduAccount(cookie: String, addNew: Boolean = false): Boolean {
        if (!BaiduConstants.isValidCookie(cookie)) return false
        val nickname = api.fetchNickname(cookie) ?: "百度用户"
        val isFirst = dao.count() == 0
        val id = when {
            isFirst -> "baidu"
            addNew -> "baidu-${System.currentTimeMillis().toString(36)}"
            else -> dao.getAccount()?.id ?: "baidu"
        }
        val primary = isFirst || !addNew
        dao.upsert(
            BaiduAccountEntity(
                id = id,
                cookie = cookie,
                nickname = nickname,
                isPrimary = primary,
            )
        )
        if (primary) dao.setPrimary(id)
        return true
    }
    suspend fun allCredentials(): List<String> = dao.observeAll().first().map { it.cookie }
}