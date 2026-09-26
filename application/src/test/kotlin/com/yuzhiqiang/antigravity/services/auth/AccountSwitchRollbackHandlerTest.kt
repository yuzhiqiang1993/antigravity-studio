package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.FakeAccountSwitchCredentialOperations
import com.yuzhiqiang.antigravity.contracts.port.NoOpAccountSwitchHostOperations
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class AccountSwitchRollbackHandlerTest {

    @Test
    fun restoresSharedCredentialsWithoutAnAccountRepository() = runBlocking {
        val fakeOps = FakeAccountSwitchCredentialOperations()
        val handler = AccountSwitchRollbackHandler(fakeOps, NoOpAccountSwitchHostOperations)
        val errors = handler.rollbackNonCancellable(
            request(), OriginalState(AutoCloseable {}),
            false, false, AppliedChanges(sharedCredentialsWriteAttempted = true)
        )
        assertTrue(errors.isEmpty())
        assertTrue(fakeOps.sharedRestored)
    }

    @Test
    fun missingSharedSnapshotReportsIncompleteRollback() = runBlocking {
        val fakeOps = object : FakeAccountSwitchCredentialOperations() {
            override fun restoreSharedCredentials(snapshot: AutoCloseable): Result<Unit> {
                return Result.failure(IllegalStateException("App & CLI 共享凭据恢复失败"))
            }
        }
        val handler = AccountSwitchRollbackHandler(fakeOps, NoOpAccountSwitchHostOperations)
        val errors = handler.rollbackNonCancellable(
            request(), OriginalState(AutoCloseable {}),
            false, false, AppliedChanges(sharedCredentialsWriteAttempted = true)
        )
        assertEquals(listOf("App & CLI 共享凭据恢复失败"), errors)
    }

    @Test
    fun restoresSystemCredentialAfterMutationAttempt() = runBlocking {
        val fakeOps = FakeAccountSwitchCredentialOperations()
        val handler = AccountSwitchRollbackHandler(fakeOps, NoOpAccountSwitchHostOperations)

        val errors = handler.rollbackNonCancellable(
            request = request(),
            originalState = OriginalState(AutoCloseable {}),
            ideWasRunning = false,
            appWasRunning = false,
            changes = AppliedChanges(systemCredentialWriteAttempted = true)
        )

        assertTrue(errors.isEmpty())
        assertTrue(fakeOps.systemRestored)
    }

    @Test
    fun reportsSystemCredentialRestoreFailureWithoutStoppingOtherRollback() = runBlocking {
        val fakeOps = object : FakeAccountSwitchCredentialOperations() {
            override fun restoreSystemCredentials(snapshot: AutoCloseable): Result<Unit> {
                return Result.failure(IllegalStateException("restore failed"))
            }
        }
        val handler = AccountSwitchRollbackHandler(fakeOps, NoOpAccountSwitchHostOperations)

        val errors = handler.rollbackNonCancellable(
            request = request(),
            originalState = OriginalState(AutoCloseable {}),
            ideWasRunning = false,
            appWasRunning = false,
            changes = AppliedChanges(systemCredentialWriteAttempted = true)
        )

        assertEquals(listOf("系统安全凭据恢复失败"), errors)
    }

    private fun request(): AccountSwitchSession.Request {
        return AccountSwitchSession.Request(
            targetAccount = AccountInfo(
                id = "acc_target",
                profile = AccountProfile("target@example.com"),
                tokens = OAuthTokens("access", "refresh", 5_000L)
            ),
            applyToIde = false,
            applyToAppCli = true,
            restartIde = false,
            restartApp = false,
            ideInstallationPath = null,
            appInstallationPath = null,
            proxyPort = null,
            progressCallback = null
        )
    }
}
