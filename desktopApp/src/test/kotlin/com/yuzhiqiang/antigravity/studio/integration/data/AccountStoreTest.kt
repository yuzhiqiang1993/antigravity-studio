package com.yuzhiqiang.antigravity.studio.integration.data

import com.yuzhiqiang.antigravity.data.*

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import com.yuzhiqiang.antigravity.data.storage.AccountStoreData
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.runBlocking
import java.io.File
import kotlin.test.*

class AccountStoreTest {

    private lateinit var tempDir: File
    private lateinit var accountStore: AccountStore
    private lateinit var credentials: OfficialCredentialsStore

    @BeforeTest
    fun setUp() {
        tempDir = File.createTempFile("account_store_test_", "_dir").apply {
            delete()
            mkdirs()
        }
        credentials = OfficialCredentialsStore(customRootDir = tempDir)
        accountStore = AccountStore(customRootDir = tempDir, readExternalAccount = credentials::importAccount)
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
        val reloadedStore = AccountStore(customRootDir = tempDir, readExternalAccount = credentials::importAccount)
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
    fun testRefreshResultPreservesMissingIdentityTokens() {
        val current = OAuthTokens(
            accessToken = "old-access",
            refreshToken = "old-refresh",
            expiryTimestamp = 1_000L,
            idToken = "old-id"
        )
        val refreshed = OAuthTokens(
            accessToken = "new-access",
            refreshToken = "",
            expiryTimestamp = 2_000L,
            idToken = null
        )

        val merged = current.mergeRefreshResult(refreshed)

        assertEquals("new-access", merged.accessToken)
        assertEquals("old-refresh", merged.refreshToken)
        assertEquals("old-id", merged.idToken)
        assertEquals(2_000L, merged.expiryTimestamp)
    }

    @Test
    fun testUpdateTokensUsesRefreshMergeRules() = runBlocking {
        val account = AccountInfo(
            id = "acc_update_tokens",
            profile = AccountProfile("update@example.com"),
            tokens = OAuthTokens(
                accessToken = "old-access",
                refreshToken = "old-refresh",
                expiryTimestamp = 1_000L,
                idToken = "old-id"
            ),
            isActive = true
        )
        accountStore.upsertAccount(account).getOrThrow()

        accountStore.updateTokens(
            email = account.email,
            tokens = OAuthTokens(
                accessToken = "new-access",
                refreshToken = "",
                expiryTimestamp = 2_000L,
                tokenType = "",
                idToken = ""
            )
        ).getOrThrow()

        val updated = accountStore.currentActiveAccount()!!
        assertEquals("new-access", updated.tokens.accessToken)
        assertEquals("old-refresh", updated.tokens.refreshToken)
        assertEquals("Bearer", updated.tokens.tokenType)
        assertEquals("old-id", updated.tokens.idToken)
    }

    @Test
    fun testCommitSwitchedAccountUpdatesTokensAndActiveStateOnce() = runBlocking {
        val first = AccountInfo(
            id = "acc_first",
            profile = AccountProfile("first@example.com"),
            tokens = OAuthTokens("first-access", "first-refresh", 1_000L),
            isActive = true
        )
        val target = AccountInfo(
            id = "acc_target",
            profile = AccountProfile("target@example.com", name = "Target"),
            tokens = OAuthTokens("old-access", "old-refresh", 1_000L, idToken = "old-id"),
            isPinned = true,
            customNote = "保留备注"
        )
        accountStore.upsertAccount(first).getOrThrow()
        accountStore.upsertAccount(target).getOrThrow()

        val refreshedTarget = target.copy(
            tokens = OAuthTokens(
                accessToken = "new-access",
                refreshToken = "",
                expiryTimestamp = 2_000L,
                idToken = null
            )
        )
        val committed = accountStore.commitSwitchedAccount(refreshedTarget).getOrThrow()

        assertEquals("acc_target", accountStore.currentActiveAccount()?.id)
        assertEquals("new-access", committed.tokens.accessToken)
        assertEquals("old-refresh", committed.tokens.refreshToken)
        assertEquals("old-id", committed.tokens.idToken)
        assertTrue(committed.isPinned)
        assertEquals("保留备注", committed.customNote)
        assertEquals(1, accountStore.currentAccounts().count { it.isActive })

        val reloaded = AccountStore(customRootDir = tempDir, readExternalAccount = credentials::importAccount)
        assertEquals("acc_target", reloaded.currentActiveAccount()?.id)
        assertEquals("new-access", reloaded.currentActiveAccount()?.tokens?.accessToken)
    }

    @Test
    fun testOfficialCredentialSnapshotRestoresExactBytes() {
        val credentialFile = credentials.primaryFile()
        val originalBytes = byteArrayOf(0x7B, 0x0A, 0x20, 0x7D)
        credentialFile.parentFile.mkdirs()
        credentialFile.writeBytes(originalBytes)
        val snapshot = credentials.captureSnapshot().getOrThrow()
        val account = AccountInfo(
            id = "acc_credentials",
            profile = AccountProfile("credentials@example.com"),
            tokens = OAuthTokens("access", "refresh", 3_000L, idToken = "id-token")
        )

        assertTrue(credentials.sync(account, snapshot))
        assertTrue(credentialFile.readText().contains("credentials@example.com"))
        assertTrue(credentials.restoreSnapshot(snapshot))
        assertContentEquals(originalBytes, credentialFile.readBytes())
    }

    @Test
    fun testOfficialCredentialSnapshotRestoresCompleteWritePlan() {
        val officialFile = credentials.primaryFile()
        val mirrorDirectory = File(tempDir, "mirrors").apply { mkdirs() }
        val existingMirror = File(mirrorDirectory, "existing.json").apply {
            writeBytes(byteArrayOf(1, 2, 3, 4))
        }
        val newMirror = File(mirrorDirectory, "new.json")
        officialFile.writeText("{\"marker\":\"official\"}")
        val officialBytes = officialFile.readBytes()
        val mirrorBytes = existingMirror.readBytes()
        val snapshot = credentials.captureSnapshot(
            listOf(officialFile, existingMirror, newMirror, File(existingMirror.absolutePath))
        ).getOrThrow()
        val account = AccountInfo(
            id = "acc_credentials",
            profile = AccountProfile("credentials@example.com"),
            tokens = OAuthTokens("access", "refresh", 3_000L, idToken = "id-token")
        )

        assertEquals(3, snapshot.files.size)
        assertTrue(credentials.sync(account, snapshot))
        snapshot.files.forEach { fileSnapshot ->
            assertTrue(fileSnapshot.file.readText().contains("credentials@example.com"))
        }
        assertTrue(credentials.restoreSnapshot(snapshot))
        assertContentEquals(officialBytes, officialFile.readBytes())
        assertContentEquals(mirrorBytes, existingMirror.readBytes())
        assertFalse(newMirror.exists())
        snapshot.close()
    }

    @Test
    fun testOfficialCredentialSnapshotDeletesNewFileOnRollback() {
        val credentialFile = credentials.primaryFile()
        assertFalse(credentialFile.exists())
        val snapshot = credentials.captureSnapshot().getOrThrow()
        val account = AccountInfo(
            id = "acc_credentials",
            profile = AccountProfile("credentials@example.com"),
            tokens = OAuthTokens("access", "refresh", 3_000L)
        )

        assertTrue(credentials.sync(account, snapshot))
        assertTrue(credentialFile.exists())
        assertTrue(credentials.restoreSnapshot(snapshot))
        assertFalse(credentialFile.exists())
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

    @Test
    fun testActiveAccountSnapshotSerialization() = runBlocking {
        val acc = AccountInfo(
            id = "test_acc_123",
            profile = AccountProfile("test_user@example.com"),
            tokens = OAuthTokens("access", "refresh", System.currentTimeMillis() / 1000L + 3600L),
            isActive = true,
            status = AccountStatus.ACTIVE
        )
        accountStore.upsertAccount(acc)
        accountStore.commitSwitchedAccount(acc)

        val snapshotFile = File(tempDir, "active-account.json")
        assertTrue(snapshotFile.exists(), "active-account.json should exist")
        val content = snapshotFile.readText()
        assertTrue(content.contains("test_acc_123"))
        assertTrue(content.contains("test_user@example.com"))
        assertTrue(content.contains("antigravity-studio"))
    }

    @Test
    fun testImportOfficialCredentialsWithValidEmail() {
        val credFile = credentials.primaryFile()
        credFile.parentFile.mkdirs()
        credFile.writeText(
            """
            {
                "access_token": "valid_token",
                "refresh_token": "valid_refresh",
                "email": "real_user@example.com",
                "name": "Real User"
            }
            """.trimIndent()
        )

        val freshStore = AccountStore(customRootDir = tempDir, readExternalAccount = credentials::importAccount)
        assertEquals(1, freshStore.currentAccounts().size)
        val loaded = freshStore.currentAccounts().first()
        assertEquals("real_user@example.com", loaded.email)
        assertEquals("Real User", loaded.profile.name)
        assertTrue(loaded.isActive)
    }

    @Test
    fun testImportOfficialCredentialsExtractsEmailFromIdTokenJwt() {
        val credFile = credentials.primaryFile()
        credFile.parentFile.mkdirs()
        val payload = java.util.Base64.getUrlEncoder().withoutPadding().encodeToString(
            """{"email":"jwt_user@example.com","name":"JWT User"}""".toByteArray()
        )
        val dummyJwt = "eyJhbGciOiJub25lIn0.$payload.sig"
        credFile.writeText(
            """
            {
                "access_token": "valid_access_token",
                "refresh_token": "valid_refresh_token",
                "id_token": "$dummyJwt"
            }
            """.trimIndent()
        )

        val freshStore = AccountStore(customRootDir = tempDir, readExternalAccount = credentials::importAccount)
        assertEquals(1, freshStore.currentAccounts().size)
        val loaded = freshStore.currentAccounts().first()
        assertEquals("jwt_user@example.com", loaded.email)
        assertEquals("JWT User", loaded.profile.name)
    }

    @Test
    fun testImportOfficialCredentialsMissingOrDummyEmailDoesNotLoad() {
        val credFile = credentials.primaryFile()
        credFile.parentFile.mkdirs()

        // 场景 1: 缺少 email 且无可用 id_token
        credFile.writeText(
            """
            {
                "access_token": "valid_access_token",
                "refresh_token": "valid_refresh_token"
            }
            """.trimIndent()
        )
        assertNull(credentials.importAccount())

        // 场景 2: 包含旧版的 default-user@antigravity 兜底假邮箱
        credFile.writeText(
            """
            {
                "access_token": "valid_access_token",
                "refresh_token": "valid_refresh_token",
                "email": "default-user@antigravity"
            }
            """.trimIndent()
        )
        assertNull(credentials.importAccount())

        // 验证新建 Store 时宁可不加载，也绝不生成错误账号
        val freshStore = AccountStore(customRootDir = tempDir, readExternalAccount = credentials::importAccount)
        assertTrue(freshStore.currentAccounts().isEmpty())
        assertNull(freshStore.currentActiveAccount())
    }

    @Test
    fun testLoadAccountsCleansExistingDirtyPlaceholderAccounts() = runBlocking {
        val accountsFile = File(tempDir, "accounts.v1.json")
        accountsFile.parentFile.mkdirs()
        val dirtyAccount = AccountInfo(
            id = "acc_dirty",
            profile = AccountProfile(email = "default-user@antigravity", name = "Dirty"),
            tokens = OAuthTokens(accessToken = "at", refreshToken = "rt", expiryTimestamp = 2000000000L),
            isActive = true,
            status = AccountStatus.ACTIVE
        )
        val testData = AccountStoreData(version = 1, accounts = listOf(dirtyAccount), activeAccountId = "acc_dirty")
        accountsFile.writeText(kotlinx.serialization.json.Json.encodeToString(AccountStoreData.serializer(), testData))

        val store = AccountStore(customRootDir = tempDir, readExternalAccount = credentials::importAccount)
        // 验证自动清洗后，不再加载该错误账号
        assertTrue(store.currentAccounts().isEmpty())
        assertNull(store.currentActiveAccount())

        // 验证磁盘上的 accounts.v1.json 也被清洗覆盖
        val diskContent = accountsFile.readText()
        assertFalse(diskContent.contains("default-user@antigravity"))
    }

    @Test
    fun testUpsertAccountRejectsDummyOrInvalidEmail() = runBlocking {
        val dummyAccount = AccountInfo(
            id = "acc_dummy",
            profile = AccountProfile("default-user@antigravity"),
            tokens = OAuthTokens("access", "refresh", 2000000000L)
        )
        val result1 = accountStore.upsertAccount(dummyAccount)
        assertTrue(result1.isFailure)

        val invalidAccount = AccountInfo(
            id = "acc_invalid",
            profile = AccountProfile("invalid-email-without-at"),
            tokens = OAuthTokens("access", "refresh", 2000000000L)
        )
        val result2 = accountStore.upsertAccount(invalidAccount)
        assertTrue(result2.isFailure)
    }

    @Test
    fun testClaudeStatusManagementAndPersistence() = runBlocking {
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

        // 默认状态为 UNTESTED
        assertEquals(ClaudeStatus.UNTESTED, accountStore.currentAccounts().first { it.id == "acc_1" }.claudeStatus)
        assertEquals(ClaudeStatus.UNTESTED, accountStore.currentAccounts().first { it.id == "acc_2" }.claudeStatus)

        // 1. 单个更新 Claude 状态
        val updateRes = accountStore.updateClaudeStatus("acc_1", ClaudeStatus.AVAILABLE)
        assertTrue(updateRes.isSuccess)
        assertEquals(ClaudeStatus.AVAILABLE, accountStore.currentAccounts().first { it.id == "acc_1" }.claudeStatus)

        // 2. 批量更新 Claude 状态
        val batchRes = accountStore.updateClaudeStatuses(mapOf(
            "acc_1" to ClaudeStatus.AVAILABLE,
            "acc_2" to ClaudeStatus.RESTRICTED
        ))
        assertTrue(batchRes.isSuccess)
        assertEquals(ClaudeStatus.AVAILABLE, accountStore.currentAccounts().first { it.id == "acc_1" }.claudeStatus)
        assertEquals(ClaudeStatus.RESTRICTED, accountStore.currentAccounts().first { it.id == "acc_2" }.claudeStatus)

        // 3. 持久化校验：重新加载
        val reloadedStore = AccountStore(customRootDir = tempDir, readExternalAccount = credentials::importAccount)
        assertEquals(ClaudeStatus.AVAILABLE, reloadedStore.currentAccounts().first { it.id == "acc_1" }.claudeStatus)
        assertEquals(ClaudeStatus.RESTRICTED, reloadedStore.currentAccounts().first { it.id == "acc_2" }.claudeStatus)
    }

    @Test
    fun testAccountTagsManagement() = runBlocking {
        val account = AccountInfo(
            id = "acc_tag_1",
            profile = AccountProfile(email = "tagtest@example.com", name = "Tag User"),
            tokens = OAuthTokens("access", "refresh", System.currentTimeMillis() / 1000L + 3600L),
            isActive = true
        )
        accountStore.upsertAccount(account)

        // 1. 更新 tags 与 note
        val updateRes = accountStore.updateAccountTags("acc_tag_1", listOf("主力", "个人"), note = "特别账号")
        assertTrue(updateRes.isSuccess)
        val storedAcc = accountStore.currentAccounts().first { it.id == "acc_tag_1" }
        assertEquals(listOf("主力", "个人"), storedAcc.tags)
        assertEquals("特别账号", storedAcc.customNote)
        assertTrue(accountStore.currentCustomTags().containsAll(listOf("主力", "个人")))

        // 2. 创建自定义 tag
        accountStore.createCustomTag("备用池")
        assertTrue(accountStore.currentCustomTags().contains("备用池"))

        // 3. 重命名 tag
        val renameRes = accountStore.renameCustomTag("主力", "核心主力")
        assertTrue(renameRes.isSuccess)
        val renamedAcc = accountStore.currentAccounts().first { it.id == "acc_tag_1" }
        assertEquals(listOf("核心主力", "个人"), renamedAcc.tags)
        assertTrue(accountStore.currentCustomTags().contains("核心主力"))
        assertFalse(accountStore.currentCustomTags().contains("主力"))

        // 4. 删除 tag
        val deleteRes = accountStore.deleteCustomTag("个人")
        assertTrue(deleteRes.isSuccess)
        val accAfterDelete = accountStore.currentAccounts().first { it.id == "acc_tag_1" }
        assertEquals(listOf("核心主力"), accAfterDelete.tags)
        assertFalse(accountStore.currentCustomTags().contains("个人"))

        // 5. 重新加载持久化校验
        val reloadedStore = AccountStore(customRootDir = tempDir, readExternalAccount = credentials::importAccount)
        val reloadedAcc = reloadedStore.currentAccounts().first { it.id == "acc_tag_1" }
        assertEquals(listOf("核心主力"), reloadedAcc.tags)
        assertEquals("特别账号", reloadedAcc.customNote)
        assertTrue(reloadedStore.currentCustomTags().contains("核心主力"))
        assertTrue(reloadedStore.currentCustomTags().contains("备用池"))
    }
}

