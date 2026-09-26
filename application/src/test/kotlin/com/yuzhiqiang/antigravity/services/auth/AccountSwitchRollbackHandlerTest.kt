package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.NoOpAccountSwitchHostOperations
import com.yuzhiqiang.antigravity.contracts.port.SystemCredentialOperations
import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import java.io.File
import kotlinx.coroutines.runBlocking
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertSame
import kotlin.test.assertTrue

class AccountSwitchRollbackHandlerTest {

    private lateinit var tempDir: File
    private lateinit var credentials: OfficialCredentialsStore

    @BeforeTest
    fun setUp() {
        tempDir = File.createTempFile("account_switch_rollback_", "_dir").apply {
            delete()
            mkdirs()
        }
        credentials = OfficialCredentialsStore(customRootDir = tempDir)
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun restoresSharedCredentialsWithoutAnAccountRepository() = runBlocking {
        val file = credentials.primaryFile()
        val bytes = byteArrayOf(123, 10, 32, 125)
        file.writeBytes(bytes)
        val snapshot = credentials.captureSnapshot().getOrThrow()
        try {
            file.writeText("replacement")
            val handler = AccountSwitchRollbackHandler(credentials, FakeSystemCredentialStore(), NoOpAccountSwitchHostOperations)
            val errors = handler.rollbackNonCancellable(
                request(), originalState(AutoCloseable {}).copy(sharedCredentialsSnapshot = snapshot),
                false, false, AppliedChanges(sharedCredentialsWriteAttempted = true)
            )
            assertTrue(errors.isEmpty())
            kotlin.test.assertContentEquals(bytes, file.readBytes())
        } finally {
            snapshot.close()
        }
        assertTrue(snapshot.files.all { it.originalBytes.all { byte -> byte == 0.toByte() } })
    }

    @Test
    fun missingSharedSnapshotReportsIncompleteRollback() = runBlocking {
        val handler = AccountSwitchRollbackHandler(credentials, FakeSystemCredentialStore(), NoOpAccountSwitchHostOperations)
        val errors = handler.rollbackNonCancellable(
            request(), originalState(AutoCloseable {}),
            false, false, AppliedChanges(sharedCredentialsWriteAttempted = true)
        )
        assertEquals(listOf("App & CLI 共享凭据恢复失败"), errors)
    }

    @Test
    fun restoresSystemCredentialAfterMutationAttempt() = runBlocking {
        val snapshot = AutoCloseable {}
        val store = FakeSystemCredentialStore()
        val handler = AccountSwitchRollbackHandler(credentials, store, NoOpAccountSwitchHostOperations)

        val errors = handler.rollbackNonCancellable(
            request = request(),
            originalState = originalState(snapshot),
            ideWasRunning = false,
            appWasRunning = false,
            changes = AppliedChanges(systemCredentialWriteAttempted = true)
        )

        assertTrue(errors.isEmpty())
        assertSame(snapshot, store.restoredSnapshot)
    }

    @Test
    fun reportsSystemCredentialRestoreFailureWithoutStoppingOtherRollback() = runBlocking {
        val snapshot = AutoCloseable {}
        val store = FakeSystemCredentialStore(restoreFailure = IllegalStateException("restore failed"))
        val handler = AccountSwitchRollbackHandler(credentials, store, NoOpAccountSwitchHostOperations)

        val errors = handler.rollbackNonCancellable(
            request = request(),
            originalState = originalState(snapshot),
            ideWasRunning = false,
            appWasRunning = false,
            changes = AppliedChanges(systemCredentialWriteAttempted = true)
        )

        assertEquals(listOf("系统安全凭据恢复失败"), errors)
        assertSame(snapshot, store.restoredSnapshot)
    }

    private fun originalState(snapshot: AutoCloseable): OriginalState {
        return OriginalState(
            ideSnapshot = null,
            appDbSnapshot = null,
            sharedCredentialsSnapshot = null,
            jetskiTokenSnapshot = null,
            systemCredentialSnapshot = snapshot
        )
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

    private class FakeSystemCredentialStore(
        private val restoreFailure: Throwable? = null
    ) : SystemCredentialOperations {
        var restoredSnapshot: AutoCloseable? = null

        override fun capture(): Result<AutoCloseable> {
            return Result.success(AutoCloseable {})
        }

        override fun inject(account: AccountInfo): Result<Unit> {
            return Result.success(Unit)
        }

        override fun restore(snapshot: AutoCloseable): Result<Unit> {
            restoredSnapshot = snapshot
            return restoreFailure?.let(Result.Companion::failure) ?: Result.success(Unit)
        }
    }
}
