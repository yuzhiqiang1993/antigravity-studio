package com.yuzhiqiang.antigravity.host.credentials

import com.yuzhiqiang.antigravity.contracts.port.SystemCredentialOperations
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class DefaultAccountSwitchCredentialOperationsTest {

    private lateinit var tempDir: File
    private lateinit var credentialsStore: OfficialCredentialsStore
    private lateinit var operations: DefaultAccountSwitchCredentialOperations

    @BeforeTest
    fun setUp() {
        tempDir = File.createTempFile("default_credential_ops_", "_dir").apply {
            delete()
            mkdirs()
        }
        credentialsStore = OfficialCredentialsStore(customRootDir = tempDir)
        operations = DefaultAccountSwitchCredentialOperations(
            officialCredentialsStore = credentialsStore,
            systemCredentialStore = object : SystemCredentialOperations {
                override fun capture(): Result<AutoCloseable> = Result.success(AutoCloseable {})
                override fun inject(account: AccountInfo): Result<Unit> = Result.success(Unit)
                override fun restore(snapshot: AutoCloseable): Result<Unit> = Result.success(Unit)
            }
        )
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testCaptureAndRestoreSharedCredentials() {
        val file = credentialsStore.primaryFile()
        val bytes = byteArrayOf(123, 10, 32, 125)
        file.writeBytes(bytes)

        val snapshot = operations.captureOriginalState(applyToIde = false, applyToAppCli = true).getOrThrow()
        try {
            file.writeText("modified-credentials")
            val restoreResult = operations.restoreSharedCredentials(snapshot)
            assertTrue(restoreResult.isSuccess)
            kotlin.test.assertContentEquals(bytes, file.readBytes())
        } finally {
            snapshot.close()
        }
    }

    @Test
    fun testVerifyCredentialTokenMatches() {
        val file = credentialsStore.primaryFile()
        file.writeText("""{"refresh_token": "match-token-123"}""")

        val matchingAccount = AccountInfo(
            id = "acc_1",
            profile = AccountProfile("test@example.com"),
            tokens = OAuthTokens(accessToken = "access", refreshToken = "match-token-123", expiryTimestamp = 1000L)
        )
        val nonMatchingAccount = AccountInfo(
            id = "acc_2",
            profile = AccountProfile("test@example.com"),
            tokens = OAuthTokens(accessToken = "access", refreshToken = "other-token", expiryTimestamp = 1000L)
        )

        assertTrue(operations.verifyCredentialTokenMatches(matchingAccount))
        assertFalse(operations.verifyCredentialTokenMatches(nonMatchingAccount))
    }

    @Test
    fun testCaptureOriginalStateFailsWhenSystemCredentialStoreFails() {
        val failingStore = object : SystemCredentialOperations {
            override fun capture(): Result<AutoCloseable> = Result.failure(IllegalStateException("Keychain unavailable"))
            override fun inject(account: AccountInfo): Result<Unit> = Result.success(Unit)
            override fun restore(snapshot: AutoCloseable): Result<Unit> = Result.success(Unit)
        }
        val ops = DefaultAccountSwitchCredentialOperations(
            officialCredentialsStore = credentialsStore,
            systemCredentialStore = failingStore
        )

        val result = ops.captureOriginalState(applyToIde = false, applyToAppCli = true)
        assertTrue(result.isFailure)
        assertEquals("Keychain unavailable", result.exceptionOrNull()?.message)
    }
}
