package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.domain.model.account.*
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlin.test.*

class AccountAuthenticationServiceTest {
    private class Fixture {
        val account = AccountInfo("test", AccountProfile("test@example.com"), OAuthTokens("test", "test", 0))
        var authenticate: suspend (Boolean, (String) -> Unit) -> Result<AccountInfo> = { _, _ -> Result.success(account) }
        var token: suspend (String) -> Result<AccountInfo> = { Result.success(account) }
        var batch: suspend (String) -> List<Result<AccountInfo>> = { listOf(Result.success(account)) }
        var save: suspend (AccountInfo) -> Result<Unit> = { Result.success(Unit) }
        val saved = mutableListOf<AccountInfo>()
        var cancelCount = 0
        var callback: String? = null
        val service = DefaultAccountAuthenticationService(
            authenticate = { browser, url -> authenticate(browser, url) },
            importToken = { token(it) }, importAccounts = { batch(it) },
            saveAccount = { saved += it; save(it) },
            submitCallback = { callback = it; true },
            cancelAuthentication = { cancelCount++ },
            dispatcher = Dispatchers.Unconfined
        )
    }
    private fun withFixture(test: suspend CoroutineScope.(Fixture) -> Unit) = runBlocking {
        val f = Fixture()
        try { withTimeout(5.seconds) { test(f) } } finally { f.service.closeAndJoin() }
    }

    @Test
    fun authorizationPublishesUrlAndSavesBeforeReturning() = withFixture { f ->
        val release = CompletableDeferred<Unit>()
        f.authenticate = { browser, onUrl ->
            assertFalse(browser)
            onUrl("test-auth-url")
            release.await()
            Result.success(f.account)
        }
        val result = async(start = CoroutineStart.UNDISPATCHED) { f.service.authorize(false) }
        assertTrue(f.service.isAuthorizing.value)
        assertEquals("test-auth-url", f.service.authUrl.value)
        assertTrue(f.service.submitManualCallback("test-callback"))
        assertEquals("test-callback", f.callback)
        assertTrue(f.service.authorize(false).isFailure)
        release.complete(Unit)
        assertTrue(result.await().isSuccess)
        assertEquals(listOf(f.account), f.saved)
        assertFalse(f.service.isAuthorizing.value)
        assertNull(f.service.authUrl.value)
        assertFalse(f.service.submitManualCallback("unused"))
    }

    @Test
    fun persistenceFailureIsNotAuthenticationSuccess() = withFixture { f ->
        val error = IllegalStateException("cannot save")
        f.save = { Result.failure(error) }
        assertSame(error, f.service.authorize().exceptionOrNull())
        assertSame(error, f.service.importRefreshToken("test").exceptionOrNull())
        assertEquals(AccountImportSummary(0, 1), f.service.importBatch("test"))
    }

    @Test
    fun failedAuthenticationDoesNotPersist() = withFixture { f ->
        val error = IllegalStateException("auth rejected")
        f.authenticate = { _, _ -> Result.failure(error) }
        assertSame(error, f.service.authorize().exceptionOrNull())
        assertTrue(f.saved.isEmpty())
        assertFalse(f.service.isAuthorizing.value)
    }

    @Test
    fun batchCountsAuthenticationAndStorageFailuresSeparatelyFromSuccess() = withFixture { f ->
        val other = f.account.copy(id = "other")
        f.batch = { listOf(Result.success(f.account), Result.failure(IllegalStateException("bad token")), Result.success(other)) }
        f.save = { if (it.id == "other") Result.failure(IllegalStateException("cannot save")) else Result.success(Unit) }
        assertEquals(AccountImportSummary(1, 2), f.service.importBatch("test"))
        assertEquals(listOf(f.account, other), f.saved)
    }

    @Test
    fun wrappedCancellationNeverPersistsOrCountsAsFailure() = withFixture { f ->
        f.authenticate = { _, _ -> Result.failure(CancellationException("cancel")) }
        f.token = { Result.failure(CancellationException("cancel")) }
        f.batch = { listOf(Result.failure(CancellationException("cancel"))) }
        assertFailsWith<CancellationException> { f.service.authorize() }
        assertFailsWith<CancellationException> { f.service.importRefreshToken("test") }
        assertFailsWith<CancellationException> { f.service.importBatch("test") }
        assertTrue(f.saved.isEmpty())
        assertFalse(f.service.isAuthorizing.value)
    }

    @Test
    fun cancelWaitsForOldAuthorizationAndIgnoresItsLateCallbacks() = withFixture { f ->
        val release = CompletableDeferred<Unit>()
        lateinit var oldCallback: (String) -> Unit
        f.authenticate = { _, callback ->
            oldCallback = callback
            callback("first")
            withContext(NonCancellable) { release.await() }
            callback("late")
            Result.success(f.account)
        }
        val first = launch(start = CoroutineStart.UNDISPATCHED) { f.service.authorize() }
        f.service.cancelAuthorization()
        try {
            assertTrue(f.service.isAuthorizing.value)
            assertTrue(f.service.authorize().isFailure)
        } finally { release.complete(Unit) }
        first.join()
        assertTrue(first.isCancelled)
        assertTrue(f.saved.isEmpty())
        assertNull(f.service.authUrl.value)
        val secondRelease = CompletableDeferred<Unit>()
        f.authenticate = { _, callback ->
            callback("second")
            secondRelease.await()
            Result.success(f.account)
        }
        val second = async(start = CoroutineStart.UNDISPATCHED) { f.service.authorize() }
        oldCallback("late-after-restart")
        assertEquals("second", f.service.authUrl.value)
        secondRelease.complete(Unit)
        assertTrue(second.await().isSuccess)
    }

    @Test
    fun closeWaitsForImportAndRejectsLatePersistenceAndNewWork() = withFixture { f ->
        val release = CompletableDeferred<Unit>()
        f.token = {
            withContext(NonCancellable) { release.await() }
            Result.success(f.account)
        }
        val pending = launch(start = CoroutineStart.UNDISPATCHED) { f.service.importRefreshToken("test") }
        val closing = launch(start = CoroutineStart.UNDISPATCHED) { f.service.closeAndJoin() }
        try { assertFalse(closing.isCompleted) } finally { release.complete(Unit) }
        closing.join()
        pending.join()
        assertTrue(pending.isCancelled)
        assertTrue(f.saved.isEmpty())
        assertFailsWith<CancellationException> { f.service.authorize() }
        assertFailsWith<CancellationException> { f.service.importRefreshToken("test") }
        assertFailsWith<CancellationException> { f.service.importBatch("test") }
        f.service.closeAndJoin()
        assertEquals(1, f.cancelCount)
    }
}
