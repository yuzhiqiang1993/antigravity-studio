package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.port.FakePoolAccountOperations
import com.yuzhiqiang.antigravity.contracts.port.PoolAccountOperations
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.runBlocking
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class PoolTokenRefreshCoordinatorTest {

    private fun createTestAccount(
        id: String = "acc-1",
        email: String = "test@example.com",
        refreshToken: String = "valid-refresh"
    ): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(name = "Tester", email = email),
            tokens = OAuthTokens(accessToken = "old-access", refreshToken = refreshToken, expiryTimestamp = 1000L)
        )
    }

    @Test
    fun testRefreshSuccessUpdatesAndPersistsTokens() = runBlocking {
        val account = createTestAccount()
        val mockOps = FakePoolAccountOperations(accounts = listOf(account))
        val coordinator = PoolTokenRefreshCoordinator(mockOps)

        val result = coordinator.refreshAccountToken("acc-1")

        assertTrue(result.isSuccess)
        val updated = result.getOrThrow()
        assertEquals("refreshed_valid-refresh", updated.tokens.accessToken)
        assertEquals("refreshed_valid-refresh", mockOps.currentAccounts().first().tokens.accessToken)
    }

    @Test
    fun testRefreshFailsWhenAccountNotFound() = runBlocking {
        val mockOps = FakePoolAccountOperations(accounts = emptyList())
        val coordinator = PoolTokenRefreshCoordinator(mockOps)

        val result = coordinator.refreshAccountToken("non-existent")

        assertTrue(result.isFailure)
        assertTrue(result.exceptionOrNull() is IllegalArgumentException)
    }

    @Test
    fun testRefreshFailsWhenRefreshTokenBlank() = runBlocking {
        val account = createTestAccount(refreshToken = "")
        val mockOps = FakePoolAccountOperations(accounts = listOf(account))
        val coordinator = PoolTokenRefreshCoordinator(mockOps)

        val result = coordinator.refreshAccountToken("acc-1")

        assertTrue(result.isFailure)
        assertTrue(result.exceptionOrNull() is IllegalStateException)
    }

    @Test
    fun testRefreshFailsWhenUpstreamRefreshFails() = runBlocking {
        val account = createTestAccount()
        val failingOps = object : PoolAccountOperations {
            override fun currentAccounts(): List<AccountInfo> = listOf(account)
            override fun currentActiveAccount(): AccountInfo? = account
            override val ideActiveEmail: StateFlow<String?> = MutableStateFlow(null)
            override val appCliActiveEmail: StateFlow<String?> = MutableStateFlow(null)
            override fun resolveActiveHostAccounts(): List<AccountInfo> = listOf(account)
            override suspend fun refreshAccessToken(refreshToken: String, accountId: String?): Result<OAuthTokens> =
                Result.failure(RuntimeException("Upstream 500 error"))
            override suspend fun updateTokens(email: String, tokens: OAuthTokens, name: String?, avatarUrl: String?): Result<Unit> =
                Result.success(Unit)
            override suspend fun updateClaudeStatus(accountId: String, status: ClaudeStatus): Result<Unit> =
                Result.success(Unit)
        }
        val coordinator = PoolTokenRefreshCoordinator(failingOps)

        val result = coordinator.refreshAccountToken("acc-1")

        assertTrue(result.isFailure)
        assertEquals("Upstream 500 error", result.exceptionOrNull()?.message)
    }
}
