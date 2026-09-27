package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

open class FakeAccountPersistence(
    initialAccounts: List<AccountInfo> = emptyList()
) : AccountPersistence {
    private val _accountsState = MutableStateFlow(initialAccounts)
    override val accountsState: StateFlow<List<AccountInfo>> = _accountsState.asStateFlow()

    private val _activeAccountState = MutableStateFlow(initialAccounts.firstOrNull { it.isActive })
    override val activeAccountState: StateFlow<AccountInfo?> = _activeAccountState.asStateFlow()

    private val _loadError = MutableStateFlow<String?>(null)
    override val loadError: StateFlow<String?> = _loadError.asStateFlow()

    override fun currentAccounts(): List<AccountInfo> = _accountsState.value

    override fun currentActiveAccount(): AccountInfo? = _accountsState.value.firstOrNull { it.isActive }

    override suspend fun upsertAccount(account: AccountInfo): Result<Unit> {
        val list = _accountsState.value.toMutableList()
        val idx = list.indexOfFirst { it.id == account.id || it.email.equals(account.email, ignoreCase = true) }
        if (idx >= 0) {
            list[idx] = account
        } else {
            list.add(account)
        }
        _accountsState.value = list
        if (account.isActive) {
            _activeAccountState.value = account
        }
        return Result.success(Unit)
    }

    override suspend fun importAuthenticatedAccount(account: AccountInfo): Result<Unit> = upsertAccount(account)

    override suspend fun updateTokens(email: String, tokens: OAuthTokens, name: String?, avatarUrl: String?): Result<Unit> {
        val list = _accountsState.value.toMutableList()
        val idx = list.indexOfFirst { it.email.equals(email, ignoreCase = true) }
        if (idx >= 0) {
            val curr = list[idx]
            val updated = curr.copy(
                tokens = tokens,
                lastErrorMessage = null,
                profile = curr.profile.copy(
                    name = name ?: curr.profile.name,
                    avatarUrl = avatarUrl ?: curr.profile.avatarUrl
                )
            )
            list[idx] = updated
            _accountsState.value = list
            if (updated.isActive) {
                _activeAccountState.value = updated
            }
        }
        return Result.success(Unit)
    }

    override suspend fun commitSwitchedAccount(account: AccountInfo): Result<AccountInfo> {
        val list = _accountsState.value.map {
            it.copy(isActive = it.id == account.id || it.email.equals(account.email, ignoreCase = true))
        }
        val target = account.copy(isActive = true)
        val idx = list.indexOfFirst { it.id == target.id || it.email.equals(target.email, ignoreCase = true) }
        val updatedList = if (idx >= 0) {
            list.toMutableList().apply { set(idx, target) }
        } else {
            list + target
        }
        _accountsState.value = updatedList
        _activeAccountState.value = target
        return Result.success(target)
    }

    override suspend fun markAccountError(email: String, errorMessage: String): Result<Unit> {
        val list = _accountsState.value.toMutableList()
        val idx = list.indexOfFirst { it.email.equals(email, ignoreCase = true) }
        if (idx >= 0) {
            val curr = list[idx]
            val updated = curr.copy(lastErrorMessage = errorMessage)
            list[idx] = updated
            _accountsState.value = list
            if (updated.isActive) {
                _activeAccountState.value = updated
            }
        }
        return Result.success(Unit)
    }

    override suspend fun updateClaudeStatus(accountId: String, status: ClaudeStatus): Result<Unit> {
        val list = _accountsState.value.toMutableList()
        val idx = list.indexOfFirst { it.id == accountId }
        if (idx >= 0) {
            list[idx] = list[idx].copy(claudeStatus = status)
            _accountsState.value = list
        }
        return Result.success(Unit)
    }

    override suspend fun updateClaudeStatuses(statuses: Map<String, ClaudeStatus>): Result<Unit> {
        for ((id, status) in statuses) {
            updateClaudeStatus(id, status)
        }
        return Result.success(Unit)
    }

    override suspend fun removeAccount(idOrEmail: String): Result<Unit> {
        _accountsState.value = _accountsState.value.filterNot { it.id == idOrEmail || it.email.equals(idOrEmail, ignoreCase = true) }
        return Result.success(Unit)
    }

    override suspend fun updateAccountNote(id: String, note: String?): Result<Unit> = Result.success(Unit)
    override suspend fun togglePinAccount(id: String): Result<Unit> = Result.success(Unit)
    override suspend fun updateAccountProxyConfig(id: String, proxyConfig: AccountProxyConfig?): Result<Unit> = Result.success(Unit)
    override suspend fun cleanInvalidAccounts(): Result<Int> = Result.success(0)
    override fun exportAccountsJson(): String = "[]"
}
