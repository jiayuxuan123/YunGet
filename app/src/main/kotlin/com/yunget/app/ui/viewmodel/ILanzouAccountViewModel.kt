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

package com.yunget.app.ui.viewmodel

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import com.yunget.app.data.db.ILanzouAccountEntity
import com.yunget.app.data.repository.ILanzouAccountRepository
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/**
 * 蓝奏云优享版账号 ViewModel：账号密码登录并落库。
 */
class ILanzouAccountViewModel(
    private val repository: ILanzouAccountRepository
) : ViewModel() {

    val ilanzouAccount: StateFlow<ILanzouAccountEntity?> = repository.observeAccount()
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

    /** 账号密码登录；返回 (是否成功, 提示文案)。 */
    suspend fun login(account: String, password: String, remark: String = ""): Pair<Boolean, String> {
        if (account.isBlank() || password.isBlank()) {
            return false to "请输入蓝奏优享账号和密码"
        }
        // repository.login 内部用 runCatching，返回 Result（不会抛异常），必须按 Result 判定成败
        return repository.login(
            account = account,
            password = password,
            addNew = addAsNewAccount,
            remark = remark,
        ).fold(
            onSuccess = { true to "登录成功" },
            onFailure = { false to (it.message ?: "蓝奏优享登录失败，请检查账号密码") }
        )
    }

    fun logout() {
        viewModelScope.launch { repository.logout() }
    }


    /** 修改本平台账号的备注（空串 = 清除）。 */
    fun updateRemark(id: String, remark: String) {
        viewModelScope.launch { repository.updateRemark(id, remark) }
    }

    class Factory(
        private val repository: ILanzouAccountRepository
    ) : ViewModelProvider.Factory {
        @Suppress("UNCHECKED_CAST")
        override fun <T : ViewModel> create(modelClass: Class<T>): T {
            require(modelClass.isAssignableFrom(ILanzouAccountViewModel::class.java))
            return ILanzouAccountViewModel(repository) as T
        }
    }

    /** 全部账号（多账号列表）。主账号排最前。 */
    val allAccounts: StateFlow<List<ILanzouAccountEntity>> = repository.observeAll()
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
