package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.updateAndGet

open class FakeConfigRepository(
    initialConfig: AppConfig = AppConfig()
) : ConfigRepository {
    private val _configState = MutableStateFlow(initialConfig)
    override val configState: StateFlow<AppConfig> = _configState.asStateFlow()
    override val currentConfig: AppConfig get() = _configState.value

    override fun updateConfig(transform: (AppConfig) -> AppConfig) {
        _configState.value = transform(_configState.value)
    }

    fun saveConfig(newConfig: AppConfig) {
        _configState.value = newConfig
    }
}

class FakePoolAccountOperations(
    accounts: List<AccountInfo> = emptyList(),
    activeAccount: AccountInfo? = null
) : PoolAccountOperations {
    private val _accounts = mutableListOf<AccountInfo>().apply { addAll(accounts) }
    private var _activeAccount: AccountInfo? = activeAccount ?: accounts.firstOrNull()
    private val _ideActiveEmail = MutableStateFlow<String?>(null)
    private val _appCliActiveEmail = MutableStateFlow<String?>(null)

    override fun currentAccounts(): List<AccountInfo> = _accounts.toList()
    override fun currentActiveAccount(): AccountInfo? = _activeAccount
    override val ideActiveEmail: StateFlow<String?> = _ideActiveEmail.asStateFlow()
    override val appCliActiveEmail: StateFlow<String?> = _appCliActiveEmail.asStateFlow()

    fun updateIdeActiveEmail(email: String?) { _ideActiveEmail.value = email }
    fun updateAppCliActiveEmail(email: String?) { _appCliActiveEmail.value = email }
    fun setActiveAccount(id: String): Result<Unit> {
        _activeAccount = _accounts.firstOrNull { it.id == id }
        return Result.success(Unit)
    }

    fun upsertAccount(account: AccountInfo): Result<Unit> {
        _accounts.removeAll { it.id == account.id }
        _accounts.add(account)
        return Result.success(Unit)
    }

    override fun resolveActiveHostAccounts(): List<AccountInfo> {
        val ideEmail = _ideActiveEmail.value
        val appEmail = _appCliActiveEmail.value
        val active = mutableListOf<AccountInfo>()
        if (!ideEmail.isNullOrBlank()) {
            _accounts.firstOrNull { it.email.equals(ideEmail, ignoreCase = true) }?.let { active.add(it) }
        }
        if (!appEmail.isNullOrBlank()) {
            _accounts.firstOrNull { it.email.equals(appEmail, ignoreCase = true) }?.let {
                if (it !in active) active.add(it)
            }
        }
        if (active.isEmpty()) {
            _activeAccount?.let { active.add(it) }
        }
        return active
    }

    override suspend fun refreshAccessToken(refreshToken: String, accountId: String?): Result<OAuthTokens> {
        return Result.success(OAuthTokens(accessToken = "refreshed_$refreshToken", refreshToken = refreshToken, expiryTimestamp = Long.MAX_VALUE))
    }

    override suspend fun updateTokens(email: String, tokens: OAuthTokens, name: String?, avatarUrl: String?): Result<Unit> {
        val idx = _accounts.indexOfFirst { it.email == email }
        if (idx >= 0) {
            _accounts[idx] = _accounts[idx].copy(tokens = tokens)
        }
        return Result.success(Unit)
    }

    override suspend fun updateClaudeStatus(accountId: String, status: ClaudeStatus): Result<Unit> {
        val idx = _accounts.indexOfFirst { it.id == accountId }
        if (idx >= 0) {
            _accounts[idx] = _accounts[idx].copy(claudeStatus = status)
        }
        return Result.success(Unit)
    }
}
