package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchLock
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import com.yuzhiqiang.antigravity.contracts.port.FakeAccountPersistence
import com.yuzhiqiang.antigravity.contracts.port.FakeAccountSwitchCredentialOperations
import com.yuzhiqiang.antigravity.contracts.port.FakeAccountSwitchHostOperations
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchLockException
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertSame

class HotSwitchCoordinatorLockTest {
    private val account = AccountInfo("one", AccountProfile("one@example.com"), OAuthTokens("", "", 0))

    private fun coordinator(lock: AccountSwitchLock, credentials: FakeAccountSwitchCredentialOperations) =
        HotSwitchCoordinator(
            accountStore = FakeAccountPersistence(),
            credentialOperations = credentials,
            googleAuthService = object : AccountTokenRefresher {
                override suspend fun refreshAccessToken(refreshToken: String, account: AccountInfo?): Result<OAuthTokens> =
                    error("持锁前不应请求认证")
            },
            hostOperations = FakeAccountSwitchHostOperations(),
            crossProcessLock = lock
        )

    @Test
    fun lockFailureDoesNotStartTransactionAndResetsBusyState() = runBlocking {
        val failure = AccountSwitchLockException("其他进程持锁")
        var attempts = 0
        val lock = object : AccountSwitchLock {
            override suspend fun <T> withCrossProcessLock(owner: String, block: suspend () -> T): T {
                assertEquals("antigravity-studio", owner)
                attempts++
                throw failure
            }
        }
        val credentials = FakeAccountSwitchCredentialOperations()
        val coordinator = coordinator(lock, credentials)
        repeat(2) {
            val result = coordinator.switchAccountWithRestart(account, true, false, false, false, null)
            assertSame(failure, result.exceptionOrNull())
            assertFalse(coordinator.isSwitching.value)
        }
        assertEquals(2, attempts)
        assertNull(credentials.capturedState)
    }

    @Test
    fun lockCancellationPropagatesAndResetsBusyState() = runBlocking {
        val lock = object : AccountSwitchLock {
            override suspend fun <T> withCrossProcessLock(owner: String, block: suspend () -> T): T =
                throw CancellationException("取消等待锁")
        }
        val coordinator = coordinator(lock, FakeAccountSwitchCredentialOperations())
        assertFailsWith<CancellationException> {
            coordinator.switchAccountWithRestart(account, true, false, false, false, null)
        }
        assertFalse(coordinator.isSwitching.value)
    }
}
