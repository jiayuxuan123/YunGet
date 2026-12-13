package com.yunget.app.ui.viewmodel

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import com.yunget.app.data.db.Pan123AccountEntity
import com.yunget.app.data.repository.Pan123AccountRepository
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/**
 * 123 云盘账号 ViewModel：账号+密码登录 → JWT 落库，暴露登录态供主页/登录页/解析页共享。
 */
class Pan123AccountViewModel(
    private val repository: Pan123AccountRepository
) : ViewModel() {

    val pan123Account: StateFlow<Pan123AccountEntity?> = repository.observeAccount()
        .stateIn(
            scope = viewModelScope,
            started = SharingStarted.WhileSubscribed(5_000),
            initialValue = null
        )

    /** 登录错误信息（登录页 Snackbar 提示） */
    var loginError by mutableStateOf<String?>(null)
        private set

    /** 登录中（按钮 loading） */
    var isLoggingIn by mutableStateOf(false)
        private set

    var addAsNewAccount by mutableStateOf(false)
        private set

    fun changeLoginMode(addNew: Boolean) {
        addAsNewAccount = addNew
    }

    fun consumeLoginError() {
        loginError = null
    }

    /** 账号密码登录；成功返回 true */
    fun login(account: String, password: String, addNew: Boolean = addAsNewAccount) {
        viewModelScope.launch {
            loginSuspend(account, password, addNew)
        }
    }

    /** 挂起式账号密码登录，供登录页等待结果并跳转返回 */
    suspend fun loginSuspend(account: String, password: String, addNew: Boolean = addAsNewAccount): Result<Unit> {
        loginError = null
        isLoggingIn = true
        return try {
            val ok = repository.login(account, password, addNew = addNew)
            if (ok) {
                addAsNewAccount = false
                Result.success(Unit)
            } else {
                val msg = "登录失败，请检查账号密码"
                loginError = msg
                Result.failure(IllegalStateException(msg))
            }
        } catch (e: Exception) {
            val msg = e.message ?: "登录失败，请检查账号密码"
            loginError = msg
            Result.failure(IllegalStateException(msg))
        } finally {
            isLoggingIn = false
        }
    }

    /**
     * 保存网页登录得到的 token（从 localStorage 的 `authorToken` 提取）。
     *
     * 与账号密码登录并列的**主路径**：用户不再向 App 提供密码，
     * 从而避免官方把「频繁调用 sign_in 接口」判定为异常客户端而风控。
     *
     * @return 校验并落库成功返回 true
     */
    suspend fun saveToken(token: String, addNew: Boolean = addAsNewAccount): Boolean {
        val ok = repository.saveToken(token, addNew = addNew)
        if (ok) addAsNewAccount = false
        return ok
    }

    fun logout() {
        viewModelScope.launch { repository.logout() }
    }


    /** 修改本平台账号的备注（空串 = 清除）。 */
    fun updateRemark(id: String, remark: String) {
        viewModelScope.launch { repository.updateRemark(id, remark) }
    }

    class Factory(
        private val repository: Pan123AccountRepository
    ) : ViewModelProvider.Factory {
        @Suppress("UNCHECKED_CAST")
        override fun <T : ViewModel> create(modelClass: Class<T>): T {
            require(modelClass.isAssignableFrom(Pan123AccountViewModel::class.java))
            return Pan123AccountViewModel(repository) as T
        }
    }

    /** 全部账号（多账号列表）。主账号排最前。 */
    val allAccounts: StateFlow<List<Pan123AccountEntity>> = repository.observeAll()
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