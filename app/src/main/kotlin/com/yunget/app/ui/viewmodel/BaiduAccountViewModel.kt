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

package com.yunget.app.ui.viewmodel

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import com.yunget.app.data.db.BaiduAccountEntity
import com.yunget.app.data.repository.BaiduAccountRepository
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/**
 * 百度账号 ViewModel：暴露登录态，供主页与登录页共享。
 */
class BaiduAccountViewModel(
    private val repository: BaiduAccountRepository
) : ViewModel() {

    val baiduAccount: StateFlow<BaiduAccountEntity?> = repository.observeAccount()
        .stateIn(
            scope = viewModelScope,
            started = SharingStarted.WhileSubscribed(5_000),
            initialValue = null
        )

    var addAsNewAccount by mutableStateOf(false)
        private set

    fun changeLoginMode(addNew: Boolean) {
        addAsNewAccount = addNew
    }

    /** 保存百度 Cookie；返回是否保存成功 */
    suspend fun saveBaiduAccount(cookie: String, addNew: Boolean = addAsNewAccount): Boolean {
        val ok = repository.saveBaiduAccount(cookie, addNew = addNew)
        if (ok) addAsNewAccount = false
        return ok
    }

    /** 退出登录：清除本地 Cookie */
    fun logout() {
        viewModelScope.launch { repository.logoutBaidu() }
    }


    /** 修改本平台账号的备注（空串 = 清除）。 */
    fun updateRemark(id: String, remark: String) {
        viewModelScope.launch { repository.updateRemark(id, remark) }
    }

    class Factory(
        private val repository: BaiduAccountRepository
    ) : ViewModelProvider.Factory {
        @Suppress("UNCHECKED_CAST")
        override fun <T : ViewModel> create(modelClass: Class<T>): T {
            require(modelClass.isAssignableFrom(BaiduAccountViewModel::class.java))
            return BaiduAccountViewModel(repository) as T
        }
    }

    /** 全部账号（多账号列表）。主账号排最前。 */
    val allAccounts: StateFlow<List<BaiduAccountEntity>> = repository.observeAll()
        .stateIn(
            scope = viewModelScope,
            started = SharingStarted.WhileSubscribed(5_000),
            initialValue = emptyList(),
        )

    /** 删除指定账号（主账号被删时自动把剩下的最新一个升为主账号）。 */
    fun removeAccount(id: String) {
        viewModelScope.launch { repository.removeAccount(id) }
    }

    /** 切换主账号。 */
    fun setPrimary(id: String) {
        viewModelScope.launch { repository.setPrimary(id) }
    }

}