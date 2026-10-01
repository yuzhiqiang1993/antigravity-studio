package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

open class FakeAccountPersistence(
    initialAccounts: List<AccountInfo> = emptyList()
) : AccountPersistence {
    private val _accountsState = MutableStateFlow(initialAccounts)
    override val accountsState: StateFlow<List<AccountInfo>> = _accountsState.asStateFlow()

    private val _activeAccountState = MutableStateFlow(initialAccounts.firstOrNull { it.isActive })
    override val activeAccountState: StateFlow<AccountInfo?> = _activeAccountState.asStateFlow()

    private val _loadError = MutableStateFlow<String?>(null)
    override val loadError: StateFlow<String?> = _loadError.asStateFlow()

    private val _customTagsState = MutableStateFlow<List<String>>(emptyList())
    override val customTagsState: StateFlow<List<String>> = _customTagsState.asStateFlow()

    override fun currentAccounts(): List<AccountInfo> = _accountsState.value

    override fun currentActiveAccount(): AccountInfo? = _accountsState.value.firstOrNull { it.isActive }

    override fun currentCustomTags(): List<String> = _customTagsState.value

    override suspend fun upsertAccount(account: AccountInfo): Result<Unit> {
        _accountsState.update { list ->
            val mutable = list.toMutableList()
            val idx = mutable.indexOfFirst { it.id == account.id || it.email.equals(account.email, ignoreCase = true) }
            if (idx >= 0) {
                mutable[idx] = account
            } else {
                mutable.add(account)
            }
            mutable
        }
        if (account.isActive) {
            _activeAccountState.value = account
        }
        return Result.success(Unit)
    }

    override suspend fun importAuthenticatedAccount(account: AccountInfo): Result<Unit> = upsertAccount(account)

    override suspend fun updateTokens(email: String, tokens: OAuthTokens, name: String?, avatarUrl: String?): Result<Unit> {
        _accountsState.update { list ->
            val mutable = list.toMutableList()
            val idx = mutable.indexOfFirst { it.email.equals(email, ignoreCase = true) }
            if (idx >= 0) {
                val curr = mutable[idx]
                val updated = curr.copy(
                    tokens = tokens,
                    lastErrorMessage = null,
                    profile = curr.profile.copy(
                        name = name ?: curr.profile.name,
                        avatarUrl = avatarUrl ?: curr.profile.avatarUrl
                    )
                )
                mutable[idx] = updated
                if (updated.isActive) {
                    _activeAccountState.value = updated
                }
            }
            mutable
        }
        return Result.success(Unit)
    }

    override suspend fun commitSwitchedAccount(account: AccountInfo): Result<AccountInfo> {
        val target = account.copy(isActive = true)
        _accountsState.update { list ->
            val updated = list.map {
                it.copy(isActive = it.id == account.id || it.email.equals(account.email, ignoreCase = true))
            }
            val idx = updated.indexOfFirst { it.id == target.id || it.email.equals(target.email, ignoreCase = true) }
            if (idx >= 0) {
                updated.toMutableList().apply { set(idx, target) }
            } else {
                updated + target
            }
        }
        _activeAccountState.value = target
        return Result.success(target)
    }

    override suspend fun markAccountError(email: String, errorMessage: String): Result<Unit> {
        _accountsState.update { list ->
            val mutable = list.toMutableList()
            val idx = mutable.indexOfFirst { it.email.equals(email, ignoreCase = true) }
            if (idx >= 0) {
                val curr = mutable[idx]
                val updated = curr.copy(lastErrorMessage = errorMessage)
                mutable[idx] = updated
                if (updated.isActive) {
                    _activeAccountState.value = updated
                }
            }
            mutable
        }
        return Result.success(Unit)
    }

    override suspend fun updateGeminiStatus(accountId: String, status: com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus): Result<Unit> {
        _accountsState.update { list ->
            val mutable = list.toMutableList()
            val idx = mutable.indexOfFirst { it.id == accountId || it.email.equals(accountId, ignoreCase = true) }
            if (idx >= 0) {
                val updated = mutable[idx].copy(geminiStatus = status)
                mutable[idx] = updated
                if (updated.isActive) {
                    _activeAccountState.value = updated
                }
            }
            mutable
        }
        return Result.success(Unit)
    }

    override suspend fun updateGeminiStatuses(statuses: Map<String, com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus>): Result<Unit> {
        for ((id, status) in statuses) {
            updateGeminiStatus(id, status)
        }
        return Result.success(Unit)
    }

    override suspend fun updateClaudeStatus(accountId: String, status: ClaudeStatus): Result<Unit> {
        _accountsState.update { list ->
            val mutable = list.toMutableList()
            val idx = mutable.indexOfFirst { it.id == accountId || it.email.equals(accountId, ignoreCase = true) }
            if (idx >= 0) {
                val updated = mutable[idx].copy(claudeStatus = status)
                mutable[idx] = updated
                if (updated.isActive) {
                    _activeAccountState.value = updated
                }
            }
            mutable
        }
        return Result.success(Unit)
    }

    override suspend fun updateClaudeStatuses(statuses: Map<String, ClaudeStatus>): Result<Unit> {
        for ((id, status) in statuses) {
            updateClaudeStatus(id, status)
        }
        return Result.success(Unit)
    }

    override suspend fun updateAccountTier(accountId: String, tier: AccountTier): Result<Unit> {
        val list = _accountsState.value.toMutableList()
        val idx = list.indexOfFirst { it.id == accountId || it.email.equals(accountId, ignoreCase = true) }
        if (idx >= 0) {
            val curr = list[idx]
            val updated = curr.copy(profile = curr.profile.copy(tier = tier))
            list[idx] = updated
            _accountsState.value = list
            if (updated.isActive) {
                _activeAccountState.value = updated
            }
        }
        return Result.success(Unit)
    }

    override suspend fun removeAccount(idOrEmail: String): Result<Unit> {
        _accountsState.value = _accountsState.value.filterNot { it.id == idOrEmail || it.email.equals(idOrEmail, ignoreCase = true) }
        return Result.success(Unit)
    }

    override suspend fun updateAccountNote(id: String, note: String?): Result<Unit> = Result.success(Unit)
    override suspend fun updateAccountTags(id: String, tags: List<String>, note: String?): Result<Unit> {
        val list = _accountsState.value.toMutableList()
        val idx = list.indexOfFirst { it.id == id }
        if (idx >= 0) {
            val curr = list[idx]
            list[idx] = curr.copy(
                tags = tags,
                customNote = if (note != null) note.trim().takeIf { it.isNotEmpty() } else curr.customNote
            )
            _accountsState.value = list
            _customTagsState.value = (_customTagsState.value + tags).distinct()
        }
        return Result.success(Unit)
    }

    override suspend fun createCustomTag(tag: String): Result<Unit> {
        _customTagsState.value = (_customTagsState.value + tag.trim()).distinct()
        return Result.success(Unit)
    }

    override suspend fun renameCustomTag(oldTag: String, newTag: String): Result<Unit> {
        _customTagsState.value = _customTagsState.value.map { if (it == oldTag) newTag else it }.distinct()
        _accountsState.value = _accountsState.value.map { acc ->
            if (acc.tags.contains(oldTag)) {
                acc.copy(tags = acc.tags.map { if (it == oldTag) newTag else it }.distinct())
            } else acc
        }
        return Result.success(Unit)
    }

    override suspend fun deleteCustomTag(tag: String): Result<Unit> {
        _customTagsState.value = _customTagsState.value.filterNot { it == tag }
        _accountsState.value = _accountsState.value.map { acc ->
            if (acc.tags.contains(tag)) {
                acc.copy(tags = acc.tags.filterNot { it == tag })
            } else acc
        }
        return Result.success(Unit)
    }

    override suspend fun togglePinAccount(id: String): Result<Unit> = Result.success(Unit)
    override suspend fun updateAccountProxyConfig(id: String, proxyConfig: AccountProxyConfig?): Result<Unit> = Result.success(Unit)
    override suspend fun cleanInvalidAccounts(): Result<Int> = Result.success(0)
    override fun exportAccountsJson(): String = "[]"
}
