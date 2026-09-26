package com.yuzhiqiang.antigravity.data.storage

import com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository
import com.yuzhiqiang.antigravity.domain.model.account.*
import java.io.File
import java.nio.file.Files
import kotlinx.coroutines.*
import kotlin.test.*

class AccountRepositoryBoundaryTest {
    private fun withStore(test: suspend CoroutineScope.(File, AccountStore, AccountRepository) -> Unit) = runBlocking {
        val root = Files.createTempDirectory("account-repository-").toFile()
        try {
            val store = AccountStore(root)
            withTimeout(5000) { test(root, store, store) }
        } finally { root.deleteRecursively() }
    }

    private fun account() = AccountInfo("test", AccountProfile("test@example.com"),
        OAuthTokens("initial", "test-refresh", 9999999999L))
    private val proxy = AccountProxyConfig(enabled = true, host = "127.0.0.1", port = 12345)

    @Test
    fun proxyUpdatePreservesLatestAccountFieldsAndSurvivesReload() = withStore { root, store, repo ->
        store.upsertAccount(account()).getOrThrow()
        val initial = repo.currentAccounts().single()
        store.updateTokens(initial.email, initial.tokens.copy(accessToken = "refreshed")).getOrThrow()
        repo.updateAccountNote(initial.id, "latest note").getOrThrow()
        repo.togglePinAccount(initial.id).getOrThrow()
        val latest = repo.currentAccounts().single()

        repo.updateAccountProxyConfig(initial.id, proxy).getOrThrow()
        val expected = latest.copy(proxyConfig = proxy)
        assertEquals(expected, repo.currentAccounts().single())
        assertEquals(expected, repo.activeAccountState.value)
        assertEquals(expected, AccountStore(root).currentAccounts().single())
        repo.updateAccountProxyConfig(initial.id, null).getOrThrow()
        assertEquals(latest, repo.currentAccounts().single())
    }

    @Test
    fun concurrentProxyAndNoteUpdatesDoNotOverwriteEachOther() = withStore { _, store, repo ->
        store.upsertAccount(account()).getOrThrow()
        repeat(20) { index ->
            val config = proxy.copy(port = 12000 + index)
            val note = "note-$index"
            val writes = listOf(
                async(Dispatchers.Default) { repo.updateAccountProxyConfig("test", config).getOrThrow() },
                async(Dispatchers.Default) { repo.updateAccountNote("test", note).getOrThrow() }
            )
            writes.awaitAll()
            assertEquals(config, repo.currentAccounts().single().proxyConfig)
            assertEquals(note, repo.currentAccounts().single().customNote)
        }
    }

    @Test
    fun missingAccountFailsWithoutCreatingOne() = withStore { _, _, repo ->
        assertTrue(repo.updateAccountProxyConfig("missing", proxy).isFailure)
        assertTrue(repo.currentAccounts().isEmpty())
    }

    @Test
    fun failedPersistenceDoesNotPublishUpdatedProxy() = withStore { root, store, repo ->
        store.upsertAccount(account()).getOrThrow()
        val original = repo.currentAccounts().single()
        val target = File(root, "accounts.v1.json")
        assertTrue(target.delete())
        assertTrue(target.mkdir())
        File(target, "occupied").writeText("test")

        assertTrue(repo.updateAccountProxyConfig(original.id, proxy).isFailure)
        assertEquals(original, repo.currentAccounts().single())
        assertEquals(original, repo.activeAccountState.value)
    }
}
