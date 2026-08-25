package com.yuzhiqiang.antigravity.data

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.runBlocking
import java.io.File
import kotlin.test.*

class AccountStoreTest {

    private lateinit var tempDir: File
    private lateinit var accountStore: AccountStore

    @BeforeTest
    fun setUp() {
        tempDir = File.createTempFile("account_store_test_", "_dir").apply {
            delete()
            mkdirs()
        }
        accountStore = AccountStore(customRootDir = tempDir)
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testOAuthTokensExpiryCalculation() {
        val now = System.currentTimeMillis() / 1000L
        val expiredTokens = OAuthTokens(
            accessToken = "token1",
            refreshToken = "refresh1",
            expiryTimestamp = now - 10L
        )
        assertTrue(expiredTokens.isExpired())
        assertTrue(expiredTokens.isExpiringSoon(300L))
        assertEquals(0L, expiredTokens.remainingSeconds())

        val expiringSoonTokens = OAuthTokens(
            accessToken = "token2",
            refreshToken = "refresh2",
            expiryTimestamp = now + 120L // 2分钟后过期
        )
        assertFalse(expiringSoonTokens.isExpired())
        assertTrue(expiringSoonTokens.isExpiringSoon(300L))

        val healthyTokens = OAuthTokens(
            accessToken = "token3",
            refreshToken = "refresh3",
            expiryTimestamp = now + 3600L // 1小时后过期
        )
        assertFalse(healthyTokens.isExpired())
        assertFalse(healthyTokens.isExpiringSoon(300L))
        assertTrue(healthyTokens.remainingSeconds() > 3000L)
    }

    @Test
    fun testUpsertAndSwitchAccount() = runBlocking {
        val account1 = AccountInfo(
            id = "acc_1",
            profile = AccountProfile(
                email = "demo021@lab.test",
                name = "User One",
                tier = AccountTier.FREE
            ),
            tokens = OAuthTokens(
                accessToken = "access_1",
                refreshToken = "refresh_1",
                expiryTimestamp = System.currentTimeMillis() / 1000L + 3600L
            ),
            isActive = true
        )

        accountStore.upsertAccount(account1)
        assertEquals(1, accountStore.currentAccounts().size)
        assertEquals("demo021@lab.test", accountStore.currentActiveAccount()?.email)

        val account2 = AccountInfo(
            id = "acc_2",
            profile = AccountProfile(
                email = "demo022@lab.test",
                name = "User Two",
                tier = AccountTier.PRO
            ),
            tokens = OAuthTokens(
                accessToken = "access_2",
                refreshToken = "refresh_2",
                expiryTimestamp = System.currentTimeMillis() / 1000L + 7200L
            ),
            isActive = false
        )

        accountStore.upsertAccount(account2)
        assertEquals(2, accountStore.currentAccounts().size)
        assertEquals("demo021@lab.test", accountStore.currentActiveAccount()?.email)

        // 切换激活账号
        val switchResult = accountStore.setActiveAccount("acc_2")
        assertTrue(switchResult.isSuccess)
        assertEquals("demo022@lab.test", accountStore.currentActiveAccount()?.email)

        // 重新从磁盘加载校验持久化
        val reloadedStore = AccountStore(customRootDir = tempDir)
        assertEquals(2, reloadedStore.currentAccounts().size)
        assertEquals("demo022@lab.test", reloadedStore.currentActiveAccount()?.email)
    }

    @Test
    fun testRemoveAccount() = runBlocking {
        val account1 = AccountInfo(
            id = "acc_1",
            profile = AccountProfile(email = "demo021@lab.test"),
            tokens = OAuthTokens("a1", "r1", System.currentTimeMillis() / 1000L + 3600L),
            isActive = true
        )
        val account2 = AccountInfo(
            id = "acc_2",
            profile = AccountProfile(email = "demo022@lab.test"),
            tokens = OAuthTokens("a2", "r2", System.currentTimeMillis() / 1000L + 3600L),
            isActive = false
        )

        accountStore.upsertAccount(account1)
        accountStore.upsertAccount(account2)

        // 移除激活账号，验证自动降级到剩余账号
        accountStore.removeAccount("acc_1")
        assertEquals(1, accountStore.currentAccounts().size)
        assertEquals("demo022@lab.test", accountStore.currentActiveAccount()?.email)

        // 移除最后一个账号
        accountStore.removeAccount("acc_2")
        assertTrue(accountStore.currentAccounts().isEmpty())
        assertNull(accountStore.currentActiveAccount())
    }

    @Test
    fun testUpdateNoteAndTogglePin() = runBlocking {
        val account = AccountInfo(
            id = "acc_note",
            profile = AccountProfile(email = "demo023@lab.test", name = "Original Name"),
            tokens = OAuthTokens("a", "r", System.currentTimeMillis() / 1000L + 3600L)
        )
        accountStore.upsertAccount(account)

        // 初始备注为空，displayName 为 Original Name
        assertEquals("Original Name", accountStore.currentAccounts().first().displayName)
        assertFalse(accountStore.currentAccounts().first().isPinned)

        // 更新备注
        accountStore.updateAccountNote("acc_note", "开发主号")
        assertEquals("开发主号", accountStore.currentAccounts().first().displayName)
        assertEquals("开发主号", accountStore.currentAccounts().first().customNote)

        // 切换置顶
        accountStore.togglePinAccount("acc_note")
        assertTrue(accountStore.currentAccounts().first().isPinned)

        accountStore.togglePinAccount("acc_note")
        assertFalse(accountStore.currentAccounts().first().isPinned)
    }

    @Test
    fun testCleanInvalidAccountsAndExport() = runBlocking {
        val now = System.currentTimeMillis() / 1000L
        val activeAcc = AccountInfo(
            id = "acc_active",
            profile = AccountProfile("demo024@lab.test"),
            tokens = OAuthTokens("a1", "r1", now + 3600L),
            isActive = true,
            status = AccountStatus.ACTIVE
        )
        val expiredAcc = AccountInfo(
            id = "acc_expired",
            profile = AccountProfile("demo025@lab.test"),
            tokens = OAuthTokens("a2", "r2", now - 100L),
            isActive = false,
            status = AccountStatus.ACTIVE
        )
        val errorAcc = AccountInfo(
            id = "acc_error",
            profile = AccountProfile("demo026@lab.test"),
            tokens = OAuthTokens("a3", "r3", now + 3600L),
            isActive = false,
            status = AccountStatus.ERROR
        )

        accountStore.upsertAccount(activeAcc)
        accountStore.upsertAccount(expiredAcc)
        accountStore.upsertAccount(errorAcc)
        assertEquals(3, accountStore.currentAccounts().size)

        // 导出测试
        val jsonExport = accountStore.exportAccountsJson()
        assertTrue(jsonExport.contains("demo024@lab.test"))
        assertTrue(jsonExport.contains("demo025@lab.test"))

        // 清理失效与过期账号
        val cleanResult = accountStore.cleanInvalidAccounts()
        assertTrue(cleanResult.isSuccess)
        assertEquals(2, cleanResult.getOrThrow()) // 清理掉了 expired 和 error

        assertEquals(1, accountStore.currentAccounts().size)
        assertEquals("demo024@lab.test", accountStore.currentAccounts().first().email)
    }
}


