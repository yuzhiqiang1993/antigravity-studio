package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.FakeAccountPersistence
import com.yuzhiqiang.antigravity.domain.model.account.*
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.Channel
import kotlin.test.*

class TokenRenewalManagerTest {
    private class Fixture {
        val store = FakeAccountPersistence()
        val next = Channel<Unit>(Channel.UNLIMITED)
        val requests = mutableListOf<String>()
        val intervals = mutableListOf<Long>()
        var externalReads = 0
        var external: AccountInfo? = null
        var refresh: suspend (String) -> Result<OAuthTokens> = {
            Result.success(OAuthTokens("renewed", it, 9999999999L))
        }
        val service = TokenRenewalManager(
            accountStore = store,
            refreshTokens = { requests += it; refresh(it) },
            readExternalAccount = { externalReads++; external },
            dispatcher = Dispatchers.Unconfined,
            waitForNext = { intervals += it; next.receive() }
        )
        suspend fun add(id: String = "one", expiresAt: Long = 0, refreshToken: String = id): AccountInfo {
            val account = AccountInfo(id, AccountProfile("$id@example.com"),
                OAuthTokens("original", refreshToken, expiresAt))
            store.upsertAccount(account).getOrThrow()
            return account
        }
    }

    private fun withFixture(test: suspend CoroutineScope.(Fixture) -> Unit) = runBlocking {
        val fixture = Fixture()
        try { withTimeout(5.seconds) { test(fixture) } }
        finally {
            fixture.service.closeAndJoin()
        }
    }

    @Test
    fun constructionIsIdleAndPollingIsIdempotentAndExpiryLimited() = withFixture { f ->
        f.add()
        f.add("valid", expiresAt = 9999999999L)
        f.add("empty", refreshToken = "")
        assertTrue(f.requests.isEmpty())
        f.service.start()
        f.service.start()
        assertEquals(listOf("one"), f.requests)
        assertEquals(listOf(60000L), f.intervals)
        f.next.send(Unit)
        assertEquals(2, f.intervals.size)
        assertEquals(listOf("one"), f.requests)
    }

    @Test
    fun manualRefreshIgnoresExpiryAndMatchesEmailWithoutCase() = withFixture { f ->
        val account = f.add(expiresAt = 9999999999L)
        assertTrue(f.service.refreshAccount(account.email.uppercase()).isSuccess)
        assertEquals("renewed", f.store.currentAccounts().single().tokens.accessToken)
        assertEquals(0, f.externalReads)
    }

    @Test
    fun missingOrTokenlessAccountDoesNotCallAuthentication() = withFixture { f ->
        val account = f.add(refreshToken = "")
        assertTrue(f.service.refreshAccount("missing@example.com").isFailure)
        assertTrue(f.service.refreshAccount(account.email).isFailure)
        assertEquals(0, f.service.refreshAllNow().getOrThrow())
        assertTrue(f.requests.isEmpty())
    }

    @Test
    fun refreshFailureRecoversOnlyChangedCredentialsForSameAccount() = withFixture { f ->
        val account = f.add()
        f.refresh = { Result.failure(IllegalStateException("expired")) }
        for (external in listOf(account, account.copy(profile = AccountProfile("other@example.com"),
                tokens = OAuthTokens("external", "different", 9999999999L)))) {
            f.external = external
            assertTrue(f.service.refreshAccount(account.email).isFailure)
            assertEquals("original", f.store.currentAccounts().single().tokens.accessToken)
        }
        f.external = account.copy(profile = AccountProfile(account.email.uppercase()),
            tokens = OAuthTokens("external", "different", 9999999999L))
        assertTrue(f.service.refreshAccount(account.email).isSuccess)
        assertEquals("external", f.store.currentAccounts().single().tokens.accessToken)
        assertNull(f.store.currentAccounts().single().lastErrorMessage)
    }

    @Test
    fun batchCountsSuccessAndKeepsProcessingAfterFailure() = withFixture { f ->
        f.add("bad")
        f.add("good")
        f.add("empty", refreshToken = "")
        f.refresh = {
            if (it == "bad") Result.failure(IllegalStateException("test failure"))
            else Result.success(OAuthTokens("renewed", it, 9999999999L))
        }
        assertEquals(1, f.service.refreshAllNow().getOrThrow())
        assertEquals("test failure", f.store.currentAccounts().first { it.id == "bad" }.lastErrorMessage)
    }

    @Test
    fun wrappedCancellationDoesNotRecoverOrMarkAccountError() = withFixture { f ->
        val account = f.add()
        f.refresh = { Result.failure(CancellationException("test cancellation")) }
        assertFailsWith<CancellationException> { f.service.refreshAccount(account.email) }
        assertFailsWith<CancellationException> { f.service.refreshAllNow() }
        assertEquals(0, f.externalReads)
        assertNull(f.store.currentAccounts().single().lastErrorMessage)
        assertEquals("original", f.store.currentAccounts().single().tokens.accessToken)
    }

    @Test
    fun callerCancellationCancelsManualRequestWithoutRecovery() = withFixture { f ->
        val account = f.add()
        val entered = CompletableDeferred<Unit>()
        val cancelled = CompletableDeferred<Unit>()
        f.refresh = {
            entered.complete(Unit)
            try { awaitCancellation() } finally { cancelled.complete(Unit) }
        }
        val request = launch { f.service.refreshAccount(account.email) }
        entered.await()
        request.cancelAndJoin()
        cancelled.await()
        assertEquals(0, f.externalReads)
        assertNull(f.store.currentAccounts().single().lastErrorMessage)
    }

    @Test
    fun closeWaitsForLateManualResultWithoutPersistingIt() = withFixture { f ->
        val account = f.add()
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        f.refresh = {
            entered.complete(Unit)
            withContext(NonCancellable) { release.await() }
            Result.success(OAuthTokens("late", it, 9999999999L))
        }
        val request = launch { f.service.refreshAccount(account.email) }
        entered.await()
        val closing = launch(start = CoroutineStart.UNDISPATCHED) { f.service.closeAndJoin() }
        try { assertFalse(closing.isCompleted) } finally { release.complete(Unit) }
        closing.join()
        request.join()
        assertTrue(request.isCancelled)
        assertEquals("original", f.store.currentAccounts().single().tokens.accessToken)
        assertEquals(0, f.externalReads)
        assertFailsWith<CancellationException> { f.service.refreshAccount(account.email) }
        f.service.start()
        assertEquals(1, f.requests.size)
    }

    @Test
    fun pollingFailureDoesNotPreventNextScheduledRefresh() = withFixture { f ->
        f.add()
        f.refresh = { throw IllegalStateException("temporary failure") }
        f.service.start()
        assertEquals("temporary failure", f.store.currentAccounts().single().lastErrorMessage)
        f.refresh = { Result.success(OAuthTokens("recovered", it, 9999999999L)) }
        f.next.send(Unit)
        assertEquals("recovered", f.store.currentAccounts().single().tokens.accessToken)
        assertNull(f.store.currentAccounts().single().lastErrorMessage)
    }

    @Test
    fun pollingCancellationDoesNotMarkAccountAndCanRestart() = withFixture { f ->
        f.add()
        f.refresh = { Result.failure(CancellationException("cancel polling")) }
        f.service.start()
        assertEquals(0, f.externalReads)
        assertTrue(f.intervals.isEmpty())
        assertNull(f.store.currentAccounts().single().lastErrorMessage)
        f.refresh = { Result.success(OAuthTokens("recovered", it, 9999999999L)) }
        f.service.start()
        assertEquals("recovered", f.store.currentAccounts().single().tokens.accessToken)
        assertEquals(listOf(60000L), f.intervals)
    }

    @Test
    fun closeCancelsPollingAndPreventsRestart() = withFixture { f ->
        f.add()
        f.service.start()
        f.service.closeAndJoin()
        f.service.closeAndJoin()
        f.next.send(Unit)
        f.service.start()
        assertEquals(1, f.intervals.size)
    }

    @Test
    fun refreshFailsWhenAccountStoreUpdateTokensFails() = runBlocking {
        val failingStore = object : FakeAccountPersistence() {
            override suspend fun updateTokens(email: String, tokens: OAuthTokens, name: String?, avatarUrl: String?): Result<Unit> {
                return Result.failure(IllegalStateException("Disk write failed"))
            }
        }
        val account = AccountInfo("acc_1", AccountProfile("acc_1@example.com"), OAuthTokens("old", "refresh", 1000L))
        failingStore.upsertAccount(account).getOrThrow()

        val service = TokenRenewalManager(
            accountStore = failingStore,
            refreshTokens = { Result.success(OAuthTokens("new", it, 9999999999L)) },
            readExternalAccount = { null },
            dispatcher = Dispatchers.Unconfined,
            waitForNext = { }
        )
        try {
            val result = service.refreshAccount(account.email)
            assertTrue(result.isFailure)
            assertEquals("Disk write failed", result.exceptionOrNull()?.message)
            assertEquals("Disk write failed", failingStore.currentAccounts().single().lastErrorMessage)

            val batchResult = service.refreshAllNow()
            assertTrue(batchResult.isSuccess)
            assertEquals(0, batchResult.getOrThrow())
        } finally {
            service.closeAndJoin()
        }
    }
}
