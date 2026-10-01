package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens

/** Mutation capabilities for account use cases, not the presentation API. */
interface AccountPersistence : AccountRepository {
    fun currentActiveAccount(): AccountInfo?
    suspend fun upsertAccount(account: AccountInfo): Result<Unit>
    suspend fun importAuthenticatedAccount(account: AccountInfo): Result<Unit>
    suspend fun updateTokens(email: String, tokens: OAuthTokens, name: String? = null, avatarUrl: String? = null): Result<Unit>
    suspend fun commitSwitchedAccount(account: AccountInfo): Result<AccountInfo>
    suspend fun markAccountError(email: String, errorMessage: String): Result<Unit>
    suspend fun updateGeminiStatus(accountId: String, status: com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus): Result<Unit>
    suspend fun updateGeminiStatuses(statuses: Map<String, com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus>): Result<Unit>
    suspend fun updateClaudeStatus(accountId: String, status: ClaudeStatus): Result<Unit>
    suspend fun updateClaudeStatuses(statuses: Map<String, ClaudeStatus>): Result<Unit>
    suspend fun updateAccountTier(accountId: String, tier: AccountTier): Result<Unit>
}
