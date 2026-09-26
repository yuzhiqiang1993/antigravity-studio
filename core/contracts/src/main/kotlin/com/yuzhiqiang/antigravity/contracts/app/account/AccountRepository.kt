package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import kotlinx.coroutines.flow.StateFlow

interface AccountRepository {
    val accountsState: StateFlow<List<AccountInfo>>
    val activeAccountState: StateFlow<AccountInfo?>
    val loadError: StateFlow<String?>
    fun currentAccounts(): List<AccountInfo>
    suspend fun removeAccount(idOrEmail: String): Result<Unit>
    suspend fun updateAccountNote(id: String, note: String?): Result<Unit>
    suspend fun togglePinAccount(id: String): Result<Unit>
    suspend fun updateAccountProxyConfig(id: String, proxyConfig: AccountProxyConfig?): Result<Unit>
    suspend fun cleanInvalidAccounts(): Result<Int>
    fun exportAccountsJson(): String
}
