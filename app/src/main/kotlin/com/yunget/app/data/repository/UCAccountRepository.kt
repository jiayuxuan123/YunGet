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
import com.yunget.app.data.db.UCAccountDao
import com.yunget.app.data.db.UCAccountEntity
import com.yunget.app.data.network.UCApi
import com.yunget.app.data.network.UCConstants
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * UC 账号数据仓库：Room 持久化 + 网络验证 + __puus 会话刷新（与夸克同源，修复取链/直链过期失败）。
 * __puus 约 3 小时过期，是取链接口（/file/download 等）必须携带的有效会话字段；
 * 取链前惰性刷新 + 响应 Set-Cookie 自动回写双保险。
 */
class UCAccountRepository(
    private val dao: UCAccountDao,
    private val api: UCApi
) {

    /** 按账号 ID 维护 __puus 刷新时间戳与互斥锁，避免并发取链互刷导致 403/412 */
    private val lastRefreshTsByAccount = java.util.concurrent.ConcurrentHashMap<String, Long>()
    private val refreshLocks = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.sync.Mutex>()

    /** cookieSink 落库用独立作用域（非 UI 线程，避免阻塞 API 调用链） */
    private val sinkScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    init {
        // 每次 API 响应若带 Set-Cookie（__puus/__pus），自动合并并落库，保持会话始终新鲜
        api.cookieSink = { merged, requestCookie ->
            sinkScope.launch {
                val target = dao.observeAll().first().firstOrNull { it.cookie == requestCookie }
                    ?: return@launch
                val lock = refreshLocks.computeIfAbsent(target.id) { kotlinx.coroutines.sync.Mutex() }
                lock.lockAndRun {
                    val current = dao.getById(target.id) ?: return@lockAndRun
                    if (current.cookie != requestCookie) return@lockAndRun
                    if (current.cookie != merged) {
                        dao.upsert(current.copy(cookie = merged, updatedAt = System.currentTimeMillis()))
                    }
                }
            }
        }
    }

    fun observeAccount(): Flow<UCAccountEntity?> = dao.observeAccount()

    suspend fun getAccount(): UCAccountEntity? = dao.getAccount()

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
        lastRefreshTsByAccount.remove(id)
        if (!wasPrimary) return
        if (dao.getAccount()?.isPrimary == true) return      // 还有别的主账号，无需处理
        dao.demoteAll()
        dao.promoteLatest()
    }


    /** 修改账号备注（空串 = 清除）。备注不是凭证，不参与加解密。 */
    suspend fun updateRemark(id: String, remark: String) = dao.updateRemark(id, remark)

    /**
     * 返回「保证 __puus 未过期」的 Cookie（取链/下载前调用）：
     * - 距上次刷新超过 PUUS_REFRESH_INTERVAL_MS 时，先 refreshSession 再落库；
     * - 刷新失败则回退返回当前 Cookie（不让取链/下载直接崩）。
     */
    suspend fun getFreshCookie(): String? {
        val acc = dao.getAccount() ?: return null
        val lock = refreshLocks.computeIfAbsent(acc.id) { kotlinx.coroutines.sync.Mutex() }
        return lock.lockAndRun {
            val latest = dao.getById(acc.id) ?: acc
            val lastTs = lastRefreshTsByAccount[latest.id] ?: 0L
            val need = System.currentTimeMillis() - lastTs > UCConstants.PUUS_REFRESH_INTERVAL_MS
            if (!need) return@lockAndRun latest.cookie
            val refreshed = api.refreshSession(latest.cookie)
            if (refreshed != null) {
                dao.upsert(latest.copy(cookie = refreshed, updatedAt = System.currentTimeMillis()))
                lastRefreshTsByAccount[latest.id] = System.currentTimeMillis()
                refreshed
            } else {
                latest.cookie
            }
        }
    }

    private suspend inline fun <T> kotlinx.coroutines.sync.Mutex.lockAndRun(block: () -> T): T {
        lock()
        return try {
            block()
        } finally {
            unlock()
        }
    }

    suspend fun logoutUC() {


        withContext(Dispatchers.IO) {
            runCatching {
                WebCookieCleaner.clearDomains(listOf("drive.uc.cn", "fast.uc.cn", "pc-api.uc.cn", "uc.cn"))
            }
        }
        lastRefreshTsByAccount.clear()
        dao.clear()
    }

    /** 退出指定账号。若是主账号且还有其它账号，自动把最新那个升为主账号，并清理 WebView Cookie。 */
    suspend fun logout(id: String) {
        val wasPrimary = dao.getById(id)?.isPrimary == true
        dao.deleteById(id)
        lastRefreshTsByAccount.remove(id)
        withContext(Dispatchers.IO) {
            runCatching {
                WebCookieCleaner.clearDomains(listOf("drive.uc.cn", "fast.uc.cn", "pc-api.uc.cn", "uc.cn"))
            }
        }
        if (wasPrimary && dao.getAccount()?.isPrimary != true) {
            dao.demoteAll()
            dao.promoteLatest()
        }
    }

    suspend fun saveUCAccount(cookie: String, addNew: Boolean = false): Boolean {
        if (!UCConstants.isValidCookie(cookie)) return false
        val nickname = api.fetchNickname(cookie) ?: "UC用户"
        val isFirst = dao.count() == 0
        val id = when {
            isFirst -> "uc"
            addNew -> "uc-${System.currentTimeMillis().toString(36)}"
            else -> dao.getAccount()?.id ?: "uc"
        }
        val primary = isFirst || !addNew
        dao.upsert(
            UCAccountEntity(
                id = id,
                cookie = cookie,
                nickname = nickname,
                isPrimary = primary,
            )
        )
        if (primary) dao.setPrimary(id)
        // 重置刷新计时：新登录的 __puus 是新鲜的，避免立刻触发一次无谓刷新
        lastRefreshTsByAccount[id] = System.currentTimeMillis()
        return true
    }
    suspend fun refreshIfPrimary(credential: String): String =
        if (dao.getAccount()?.cookie == credential) getFreshCookie() ?: credential else credential
    suspend fun allCredentials(): List<String> = dao.observeAll().first().map { it.cookie }
}