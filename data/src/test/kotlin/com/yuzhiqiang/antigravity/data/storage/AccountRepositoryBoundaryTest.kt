package com.yuzhiqiang.antigravity.data.storage

import com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository
import com.yuzhiqiang.antigravity.domain.model.account.*
import java.io.File
import java.nio.file.Files
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlin.test.*

class AccountRepositoryBoundaryTest {
    private fun withStore(test: suspend CoroutineScope.(File, AccountStore, AccountRepository) -> Unit) = runBlocking {
        val root = Files.createTempDirectory("account-repository-").toFile()
        try {
            val store = AccountStore(root)
            withTimeout(5.seconds) { test(root, store, store) }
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

    @Test
    fun failedTagWritesKeepAllPublishedStateAndCanBeRetried() {
        val operations: List<suspend (AccountRepository) -> Result<Unit>> = listOf(
            { it.createCustomTag("new") },
            { it.updateAccountTags("test", listOf("new"), "new note") },
            { it.renameCustomTag("original", "renamed") },
            { it.deleteCustomTag("original") }
        )
        for (operation in operations) withStore { root, store, repo ->
            store.upsertAccount(account()).getOrThrow()
            repo.updateAccountTags("test", listOf("original"), "original note").getOrThrow()
            val originalAccounts = repo.currentAccounts()
            val originalActive = repo.activeAccountState.value
            val originalTags = repo.currentCustomTags()
            val target = File(root, "accounts.v1.json")
            val originalContent = target.readText()
            assertTrue(target.delete())
            assertTrue(target.mkdir())
            File(target, "occupied").writeText("test")

            assertTrue(operation(repo).isFailure)
            assertEquals(originalTags, repo.currentCustomTags())
            assertEquals(originalAccounts, repo.currentAccounts())
            assertEquals(originalActive, repo.activeAccountState.value)

            assertTrue(target.deleteRecursively())
            target.writeText(originalContent)
            operation(repo).getOrThrow()
            val reloaded = AccountStore(root)
            assertEquals(repo.currentCustomTags(), reloaded.currentCustomTags())
            assertEquals(repo.currentAccounts(), reloaded.currentAccounts())
            assertEquals(repo.activeAccountState.value, reloaded.activeAccountState.value)
            assertTrue(repo.currentCustomTags() != originalTags)
        }
    }

    @Test
    fun updateAccountTierPreservesConcurrentTokensAndNotes() = withStore { root, store, repo ->
        store.upsertAccount(account()).getOrThrow()
        repo.updateAccountNote("test", "special-note").getOrThrow()
        store.updateTokens("test@example.com", OAuthTokens("refreshed-tok", "ref-tok", 88888L)).getOrThrow()

        val updateResult = store.updateAccountTier("test", AccountTier.PRO)
        assertTrue(updateResult.isSuccess)

        val updated = repo.currentAccounts().single()
        assertEquals(AccountTier.PRO, updated.profile.tier)
        assertEquals("special-note", updated.customNote)
        assertEquals("refreshed-tok", updated.tokens.accessToken)
        assertEquals("ref-tok", updated.tokens.refreshToken)

        // 验证重新从磁盘加载依然一致
        val reloaded = AccountStore(root).currentAccounts().single()
        assertEquals(AccountTier.PRO, reloaded.profile.tier)
        assertEquals("special-note", reloaded.customNote)
        assertEquals("refreshed-tok", reloaded.tokens.accessToken)

        // 验证通过 email 更新订阅等级也能成功
        val updateByEmailResult = store.updateAccountTier("test@example.com", AccountTier.ULTRA)
        assertTrue(updateByEmailResult.isSuccess)
        assertEquals(AccountTier.ULTRA, repo.currentAccounts().single().profile.tier)
    }
}
