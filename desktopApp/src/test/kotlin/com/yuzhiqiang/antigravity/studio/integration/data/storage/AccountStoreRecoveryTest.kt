package com.yuzhiqiang.antigravity.studio.integration.data.storage

import com.yuzhiqiang.antigravity.data.storage.*

import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.account.newAccountId
import java.io.File
import java.nio.file.Files
import java.nio.file.attribute.PosixFileAttributeView
import java.nio.file.attribute.PosixFilePermission
import kotlinx.coroutines.runBlocking
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** 仅操作隔离目录，不访问宿主凭据、网络或设备。 */
class AccountStoreRecoveryTest {
    private lateinit var root: File
    private val accountsFile get() = File(root, "accounts.v1.json")

    @BeforeTest
    fun setUp() {
        root = Files.createTempDirectory("account-recovery-").toFile()
    }

    @AfterTest
    fun tearDown() {
        root.deleteRecursively()
    }

    @Test
    fun corruptedBytesAreBackedUpBeforeImportAndWarningRemains(): Unit = runBlocking {
        val original = byteArrayOf(0xff.toByte(), 0x00, 0x7b)
        accountsFile.writeBytes(original)
        val store = AccountStore(root)
        assertNotNull(store.loadError.value)
        assertContentEquals(original, accountsFile.readBytes())

        store.importAuthenticatedAccount(account()).getOrThrow()
        val backup = backups().single()
        assertContentEquals(original, backup.readBytes())
        assertTrue(requireNotNull(store.loadError.value).contains(backup.absolutePath))
        assertOwnerOnly(backup)
        assertEquals("user@example.com", AccountStore(root).currentAccounts().single().email)
        store.updateAccountNote("legacy-id", "备注").getOrThrow()
        assertEquals(1, backups().size)
        assertNotNull(store.loadError.value)
    }

    @Test
    fun knownLoadFailureIsBackedUpByNonImportWrite(): Unit = runBlocking {
        val store = AccountStore(root)
        store.upsertAccount(account()).getOrThrow()
        accountsFile.writeText("{broken-secret")
        assertTrue(store.loadAccounts().isFailure)
        store.updateAccountNote("legacy-id", "更新").getOrThrow()
        assertEquals("{broken-secret", backups().single().readText())
        assertNotNull(store.loadError.value)
    }

    @Test
    fun invalidAccountFilteringAlsoPreservesOriginalFile() {
        val original = """{"accounts":[{"id":"bad","profile":{"email":"invalid"},"tokens":{"access_token":"a","refresh_token":"r","expiry_timestamp":0}}]}"""
        accountsFile.writeText(original)
        val store = AccountStore(root)
        assertTrue(store.currentAccounts().isEmpty())
        assertEquals(original, backups().single().readText())
        assertNotNull(store.loadError.value)
    }

    @Test
    fun backupFailureRefusesOverwriteAndKeepsMemory(): Unit = runBlocking {
        val store = AccountStore(root)
        store.upsertAccount(account()).getOrThrow()
        // 目录不可作为文件读取备份；无需依赖测试进程权限或 chmod 行为。
        assertTrue(accountsFile.delete())
        assertTrue(accountsFile.mkdir())
        val marker = File(accountsFile, "original").apply { writeText("保留") }
        assertTrue(store.loadAccounts().isFailure)
        assertTrue(store.updateAccountNote("legacy-id", "不能落盘").isFailure)
        assertTrue(accountsFile.isDirectory)
        assertEquals("保留", marker.readText())
        assertNull(store.currentAccounts().single().customNote)
        assertNotNull(store.loadError.value)
    }

    @Test
    fun authenticationKeepsLegacyIdentityAndLocalFieldsButUpdatesCredentials(): Unit = runBlocking {
        val store = AccountStore(root)
        val existing = account().copy(
            profile = AccountProfile("user@example.com", "旧名称", "旧头像", AccountTier.ULTRA, "付费计划"),
            customNote = "本地备注",
            proxyConfig = AccountProxyConfig(enabled = true, host = "localhost"),
            isPinned = true,
            sortOrder = 9,
            addedAt = 42,
            claudeStatus = ClaudeStatus.AVAILABLE
        )
        store.upsertAccount(existing).getOrThrow()
        val incoming = account(newAccountId(existing.email), " USER@EXAMPLE.COM ").copy(
            profile = AccountProfile(" USER@EXAMPLE.COM ", name = "新名称"),
            tokens = OAuthTokens("new-access", "", 9999),
            status = AccountStatus.ACTIVE
        )
        store.importAuthenticatedAccount(incoming).getOrThrow()
        val saved = store.currentAccounts().single()
        assertEquals(existing.id, saved.id)
        assertEquals(existing.email, saved.email)
        assertEquals(existing.customNote, saved.customNote)
        assertEquals(existing.proxyConfig, saved.proxyConfig)
        assertEquals(existing.isPinned, saved.isPinned)
        assertEquals(existing.sortOrder, saved.sortOrder)
        assertEquals(existing.addedAt, saved.addedAt)
        assertEquals(existing.claudeStatus, saved.claudeStatus)
        assertEquals(existing.profile.tier, saved.profile.tier)
        assertEquals(existing.profile.planName, saved.profile.planName)
        assertEquals(existing.profile.avatarUrl, saved.profile.avatarUrl)
        assertEquals("新名称", saved.profile.name)
        assertEquals("new-access", saved.tokens.accessToken)
        assertEquals(existing.tokens.refreshToken, saved.tokens.refreshToken)
        assertEquals(existing.id, AccountStore(root).currentAccounts().single().id)
    }

    @Test
    fun explicitImportedNoteOverridesExistingNote(): Unit = runBlocking {
        val store = AccountStore(root)
        store.upsertAccount(account().copy(customNote = "本地备注")).getOrThrow()
        store.importAuthenticatedAccount(account("new-id").copy(customNote = "导入备注")).getOrThrow()
        assertEquals("导入备注", store.currentAccounts().single().customNote)
        assertEquals("legacy-id", store.currentAccounts().single().id)
    }

    @Test
    fun symbolicLinkIsNeverOverwritten(): Unit = runBlocking {
        if (!Files.getFileStore(root.toPath()).supportsFileAttributeView(PosixFileAttributeView::class.java)) return@runBlocking
        val target = File(root, "original.json").apply { writeText("{broken") }
        Files.createSymbolicLink(accountsFile.toPath(), target.toPath())
        val store = AccountStore(root)
        assertTrue(store.importAuthenticatedAccount(account()).isFailure)
        assertTrue(Files.isSymbolicLink(accountsFile.toPath()))
        assertEquals("{broken", target.readText())
        assertTrue(store.currentAccounts().isEmpty())
        assertNotNull(store.loadError.value)
    }

    @Test
    fun unwritableBackupDirectoryRefusesRecovery(): Unit = runBlocking {
        if (!Files.getFileStore(root.toPath()).supportsFileAttributeView(PosixFileAttributeView::class.java)) return@runBlocking
        accountsFile.writeText("{broken")
        val store = AccountStore(root)
        val permissions = Files.getPosixFilePermissions(root.toPath())
        try {
            Files.setPosixFilePermissions(root.toPath(), setOf(PosixFilePermission.OWNER_READ, PosixFilePermission.OWNER_EXECUTE))
            // root 用户可能绕过只读目录权限，这类环境交给目录/符号链接用例保证拒写。
            if (Files.isWritable(root.toPath())) return@runBlocking
            assertTrue(store.importAuthenticatedAccount(account()).isFailure)
            assertEquals("{broken", accountsFile.readText())
            assertTrue(store.currentAccounts().isEmpty())
            assertNotNull(store.loadError.value)
        } finally {
            Files.setPosixFilePermissions(root.toPath(), permissions)
        }
    }

    @Test
    fun explicitUpsertCanClearLocalFieldsWithoutMigratingId(): Unit = runBlocking {
        val store = AccountStore(root)
        store.upsertAccount(account().copy(customNote = "备注", proxyConfig = AccountProxyConfig())).getOrThrow()
        store.upsertAccount(account(newAccountId("user@example.com"))).getOrThrow()
        val saved = store.currentAccounts().single()
        assertEquals("legacy-id", saved.id)
        assertNull(saved.customNote)
        assertNull(saved.proxyConfig)
    }

    @Test
    fun differentEmailWithSameIdNeverReplacesExistingAccount(): Unit = runBlocking {
        val store = AccountStore(root)
        store.upsertAccount(account()).getOrThrow()
        val original = accountsFile.readBytes()
        val collision = account(email = "other@example.com")
        assertTrue(store.upsertAccount(collision).isFailure)
        assertTrue(store.importAuthenticatedAccount(collision).isFailure)
        assertEquals("user@example.com", store.currentAccounts().single().email)
        assertContentEquals(original, accountsFile.readBytes())
    }

    @Test
    fun externalAccountSourceIsOnlyReadWhenLocalAccountsNeedRecovery() {
        var reads = 0
        val source = { reads++; account().copy(isActive = true) }
        val imported = AccountStore(root, readExternalAccount = source)
        assertEquals(1, reads)
        assertEquals("user@example.com", imported.currentAccounts().single().email)
        val reloaded = AccountStore(root, readExternalAccount = source)
        assertEquals(1, reads)
        assertEquals(imported.currentAccounts(), reloaded.currentAccounts())
    }

    @Test
    fun absentSourceDoesNotImplicitlyReadHostCredentials() {
        File(root, "oauth_credentials.json").writeText(
            """{"email":"user@example.com","access_token":"a","refresh_token":"r"}"""
        )
        assertTrue(AccountStore(root).currentAccounts().isEmpty())
    }

    @Test
    fun officialImportUsesSameNormalizedIdAsNewAuthentication() {
        File(root, "oauth_credentials.json").writeText(
            """{"email":" USER@EXAMPLE.COM ","access_token":"a","refresh_token":"r"}"""
        )
        val store = AccountStore(root, readExternalAccount = OfficialCredentialsStore(root)::importAccount)
        assertEquals(newAccountId("user@example.com"), store.currentAccounts().single().id)
        assertEquals(newAccountId(" USER@EXAMPLE.COM "), newAccountId("user@example.com"))
        assertNotEquals(newAccountId("user@example.com"), newAccountId("other@example.com"))
    }

    private fun account(id: String = "legacy-id", email: String = "user@example.com") = AccountInfo(
        id = id,
        profile = AccountProfile(email),
        tokens = OAuthTokens("access", "refresh", 9999)
    )

    private fun backups() = root.listFiles().orEmpty().filter { it.name.startsWith("accounts.v1.json.invalid.") }

    private fun assertOwnerOnly(file: File) {
        if (Files.getFileStore(file.toPath()).supportsFileAttributeView(PosixFileAttributeView::class.java)) {
            assertEquals(
                setOf(PosixFilePermission.OWNER_READ, PosixFilePermission.OWNER_WRITE),
                Files.getPosixFilePermissions(file.toPath())
            )
        }
    }
}

