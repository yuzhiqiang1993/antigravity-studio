package com.yuzhiqiang.antigravity.services.account

import com.yuzhiqiang.antigravity.contracts.port.PoolAccountOperations
import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder
import kotlinx.coroutines.flow.StateFlow

class DefaultPoolAccountOperations(
    private val accountStore: AccountPersistence,
    private val googleAuthService: AccountTokenRefresher,
    private val hostActiveState: HostActiveStateHolder
) : PoolAccountOperations {
    override fun currentAccounts(): List<AccountInfo> = accountStore.currentAccounts()

    override fun currentActiveAccount(): AccountInfo? = accountStore.currentActiveAccount()

    override val ideActiveEmail: StateFlow<String?> get() = hostActiveState.ideActiveEmail

    override val appCliActiveEmail: StateFlow<String?> get() = hostActiveState.appCliActiveEmail

    override fun resolveActiveHostAccounts(): List<AccountInfo> =
        hostActiveState.resolveActiveHostAccounts(accountStore)

    override suspend fun refreshAccessToken(refreshToken: String, accountId: String?): Result<OAuthTokens> {
        val account = accountId?.let { id -> accountStore.currentAccounts().firstOrNull { it.id == id } }
        return googleAuthService.refreshAccessToken(refreshToken, account)
    }

    override suspend fun updateTokens(
        email: String,
        tokens: OAuthTokens,
        name: String?,
        avatarUrl: String?
    ): Result<Unit> = accountStore.updateTokens(email, tokens, name, avatarUrl)

    override suspend fun updateClaudeStatus(accountId: String, status: ClaudeStatus): Result<Unit> =
        accountStore.updateClaudeStatus(accountId, status)
}
