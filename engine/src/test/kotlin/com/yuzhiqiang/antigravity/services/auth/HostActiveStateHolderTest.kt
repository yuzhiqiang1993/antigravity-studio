package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class HostActiveStateHolderTest {

    private lateinit var tempDir: File
    private lateinit var accountStore: AccountStore
    private lateinit var holder: HostActiveStateHolder

    private fun buildAccount(id: String, email: String, isActive: Boolean = false): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(email = email),
            tokens = OAuthTokens("at", "rt", 2000000000L),
            isActive = isActive
        )
    }

    @Before
    fun setUp() {
        tempDir = File.createTempFile("host_active_test_", "")
        tempDir.delete()
        tempDir.mkdirs()
        accountStore = AccountStore(customRootDir = tempDir)
        holder = HostActiveStateHolder()
    }

    @After
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testUpdateEmailsUpdatesStateFlow() {
        assertEquals(null, holder.ideActiveEmail.value)
        assertEquals(null, holder.appCliActiveEmail.value)

        holder.updateIdeActiveEmail("ide@example.com")
        holder.updateAppCliActiveEmail("cli@example.com")

        assertEquals("ide@example.com", holder.ideActiveEmail.value)
        assertEquals("cli@example.com", holder.appCliActiveEmail.value)
    }

    @Test
    fun testResolveActiveHostAccountsCaseInsensitiveMatch() = runBlocking {
        val acc1 = buildAccount("id1", "User1@Example.COM", isActive = false)
        val acc2 = buildAccount("id2", "User2@Example.COM", isActive = false)
        accountStore.upsertAccount(acc1).getOrThrow()
        accountStore.upsertAccount(acc2).getOrThrow()

        holder.updateIdeActiveEmail("user1@example.com")
        holder.updateAppCliActiveEmail("USER2@EXAMPLE.COM")

        val result = holder.resolveActiveHostAccounts(accountStore)
        assertEquals(2, result.size)
        assertEquals(listOf("id1", "id2"), result.map { it.id })
    }

    @Test
    fun testResolveActiveHostAccountsFallbackToDefaultActive() = runBlocking {
        val acc1 = buildAccount("id1", "acc1@example.com", isActive = true)
        val acc2 = buildAccount("id2", "acc2@example.com", isActive = false)
        accountStore.upsertAccount(acc1).getOrThrow()
        accountStore.upsertAccount(acc2).getOrThrow()

        // appCliEmail 为空，应回退到 accountStore.currentActiveAccount() (即 acc1)
        holder.updateIdeActiveEmail(null)
        holder.updateAppCliActiveEmail(null)

        val result = holder.resolveActiveHostAccounts(accountStore)
        assertEquals(1, result.size)
        assertEquals("id1", result.first().id)
    }

    @Test
    fun testResolveActiveHostAccountsFallbackToFirstAccount() = runBlocking {
        val acc1 = buildAccount("id1", "acc1@example.com", isActive = false)
        val acc2 = buildAccount("id2", "acc2@example.com", isActive = false)
        accountStore.upsertAccount(acc1).getOrThrow()
        accountStore.upsertAccount(acc2).getOrThrow()

        // 既无匹配又无 active 账号，保底回退到首个账号
        holder.updateIdeActiveEmail("unmatched@example.com")
        holder.updateAppCliActiveEmail("unmatched2@example.com")

        val result = holder.resolveActiveHostAccounts(accountStore)
        assertEquals(1, result.size)
        assertEquals("id1", result.first().id)
    }

    @Test
    fun testResolveActiveHostAccountsDeduplicationById() = runBlocking {
        val acc1 = buildAccount("id1", "shared@example.com", isActive = true)
        accountStore.upsertAccount(acc1).getOrThrow()

        // IDE 和 CLI 命中同一个账号
        holder.updateIdeActiveEmail("shared@example.com")
        holder.updateAppCliActiveEmail("shared@example.com")

        val result = holder.resolveActiveHostAccounts(accountStore)
        assertEquals(1, result.size)
        assertEquals("id1", result.first().id)
    }

    @Test
    fun testResolveActiveHostAccountsEmptyWhenNoAccounts() {
        val result = holder.resolveActiveHostAccounts(accountStore)
        assertTrue(result.isEmpty())
    }
}
