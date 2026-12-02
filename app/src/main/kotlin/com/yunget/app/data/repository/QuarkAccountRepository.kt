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
import com.yunget.app.data.db.QuarkAccountDao
import com.yunget.app.data.db.QuarkAccountEntity
import com.yunget.app.data.network.QuarkApi
import com.yunget.app.data.network.QuarkConstants
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/**
 * 夸克账号数据仓库：Room 持久化 + 网络验证 + __puus 会话刷新（修复 AlistGo/alist#830 下载 412）。
 * __puus 约 3 小时过期，是下载直链签名校验的关键字段；下载前惰性刷新 + 响应 Set-Cookie 自动回写双保险。
 */
class QuarkAccountRepository(
    private val dao: QuarkAccountDao,
    private val api: QuarkApi
) {

    /** 上次主动刷新 __puus 的时间戳（进程内；跨进程重启后首次下载会因间隔超时触发刷新） */
    private val lastRefreshByAccount = java.util.concurrent.ConcurrentHashMap<String, Long>()
    private val refreshLocks = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.sync.Mutex>()

    /** cookieSink 落库用独立作用域（非 UI 线程，避免阻塞 API 调用链） */
    private val sinkScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    init {
        // 每次 API 响应若带 Set-Cookie（__puus/__pus），自动合并并落库，保持会话始终新鲜
        api.cookieSink = { merged, requestCookie ->
            sinkScope.launch {
                val target = dao.observeAll().first().firstOrNull { it.cookie == requestCookie }
                    ?: return@launch
                val lock = refreshLocks.getOrPut(target.id) { kotlinx.coroutines.sync.Mutex() }
                lock.withLock {
                    val current = dao.getById(target.id) ?: return@withLock
                    // 防止旧请求响应覆写新登录或复活已注销账号
                    if (current.cookie != requestCookie) return@withLock
                    if (current.cookie != merged) {
                        dao.upsert(current.copy(cookie = merged, updatedAt = System.currentTimeMillis()))
                    }
                }
            }
        }
    }

    fun observeAccount(): Flow<QuarkAccountEntity?> = dao.observeAccount()

    suspend fun getAccount(): QuarkAccountEntity? = dao.getAccount()

    /** 修改账号备注（空串 = 清除）。备注不是凭证，不参与加解密。 */
    suspend fun updateRemark(id: String, remark: String) = dao.updateRemark(id, remark)

    /**
     * 返回「保证 __puus 未过期」的 Cookie（下载前调用）：
     * - 距上次刷新超过 PUUS_REFRESH_INTERVAL_MS 时，先 refreshSession 再落库；
     * - 刷新失败则回退返回当前 Cookie（不让下载直接崩）。
     */
    suspend fun getFreshCookie(): String? {
        val acc = dao.getAccount() ?: return null
        return getFreshCookie(acc.id)
    }

    /** Refresh the task's original owner, even after the primary account changes. */
    suspend fun getFreshCookie(accountId: String, force: Boolean = false): String? {
        val lock = refreshLocks.getOrPut(accountId) { kotlinx.coroutines.sync.Mutex() }
        lock.lock()
        try {
            val acc = dao.getById(accountId) ?: return null
            val now = System.currentTimeMillis()
            if (!force && now - (lastRefreshByAccount[accountId] ?: 0L) <= QuarkConstants.PUUS_REFRESH_INTERVAL_MS) {
                return acc.cookie
            }
            val refreshed = api.refreshSession(acc.cookie) ?: return acc.cookie
            val current = dao.getById(accountId) ?: return null
            // A late refresh must not resurrect a logged-out account or overwrite a new login.
            if (current.cookie != acc.cookie) return current.cookie
            dao.upsert(current.copy(cookie = refreshed, updatedAt = now))
            lastRefreshByAccount[accountId] = now
            return refreshed
        } finally {
            lock.unlock()
        }
    }

    /** 退出登录：清理 WebView Cookie + 清除本地记录 */
    suspend fun logoutQuark() {


        withContext(Dispatchers.IO) {
            runCatching {
                WebCookieCleaner.clearDomains(listOf("pan.quark.cn", "drive-pc.quark.cn", "uop.quark.cn", "quark.cn"))
            }
        }
        dao.clear()
    }

    /**
     * 校验 Cookie 有效性；有效则拉取昵称并落库，返回 true；无效返回 false。
     */
    /**
     * 保存登录结果。
     *
     * @param addNew true = **新增一个账号**；false = 覆盖当前主账号（日常重登）。
     *
     * ## 为什么用参数而不是让调用方自己决定 id
     *
     * id 的生成规则（首账号沿用平台常量、后续用时间戳）与"是否设为主账号"
     * 是同一个决策的两面，分开写迟早会不一致 —— 比如调用方传了平台常量
     * 但想新增，结果覆盖掉了原账号。
     */
    suspend fun saveQuarkAccount(cookie: String, addNew: Boolean = false): Boolean {
        if (!QuarkConstants.isValidCookie(cookie)) return false
        val nickname = api.fetchNickname(cookie) ?: "夸克用户"

        val existing = dao.count()
        // 首个账号沿用平台常量主键（与老数据同形，导出/导入兼容）；
        // 之后每加一个用 `<platform>-<时间戳36进制>`，天然唯一且可读。
        val isFirst = existing == 0
        val id = when {
            isFirst -> "quark"
            addNew -> "quark-${System.currentTimeMillis().toString(36)}"
            else -> dao.getAccount()?.id ?: "quark"
        }
        // 首个账号必然是主账号；新增的不抢主账号；覆盖时保持原主账号身份
        val primary = isFirst || !addNew

        dao.upsert(
            QuarkAccountEntity(
                id = id,
                cookie = cookie,
                nickname = nickname,
                isPrimary = primary,
            )
        )
        if (primary) dao.setPrimary(id)
        // 重置刷新计时：新登录的 __puus 是新鲜的，避免立刻触发一次无谓刷新
        lastRefreshByAccount[id] = System.currentTimeMillis()
        return true
    }

    /** 观察全部夸克账号（多账号列表）。 */
    fun observeAll() = dao.observeAll()

    /** 切换主账号。 */
    suspend fun setPrimary(id: String) = dao.setPrimary(id)

    /**
     * 从列表里移除一个账号。
     *
     * 删的若是主账号，必须把剩下的某一个升为主账号 —— 否则该平台就没有主账号，
     * 列目录/转存/上传全部失效。选"更新时间最新的那个"：多账号场景下
     * 最新登录的通常正是用户当下在用的。
     */
    suspend fun removeAccount(id: String) {
        val wasPrimary = dao.getById(id)?.isPrimary == true
        dao.deleteById(id)
        lastRefreshByAccount.remove(id)
        if (!wasPrimary) return
        if (dao.getAccount()?.isPrimary == true) return   // 还有别的主账号，无需处理
        // 主账号被删且没有其它主账号：把剩下最新的提上来
        dao.demoteAll()
        dao.promoteLatest()
    }

    /** 退出指定账号。若是主账号且还有其它账号，自动把最新那个升为主账号，并清理 WebView Cookie。 */
    suspend fun logout(id: String) {
        val wasPrimary = dao.getById(id)?.isPrimary == true
        dao.deleteById(id)
        lastRefreshByAccount.remove(id)
        withContext(Dispatchers.IO) {
            runCatching {
                WebCookieCleaner.clearDomains(listOf("pan.quark.cn", "drive-pc.quark.cn", "uop.quark.cn", "quark.cn"))
            }
        }
        if (wasPrimary && dao.getAccount()?.isPrimary != true) {
            dao.demoteAll()
            dao.promoteLatest()
        }
    }
    suspend fun refreshIfPrimary(credential: String): String =
        if (dao.getAccount()?.cookie == credential) getFreshCookie() ?: credential else credential
    suspend fun allCredentials(): List<String> = dao.observeAll().first().map { it.cookie }
}
