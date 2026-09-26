package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder
import com.yuzhiqiang.antigravity.session.data.source.ParentSessionResolver
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

/** 门面回归：预览与真实请求的模型隔离，以及共享会话映射的策略生命周期。 */
class AccountPoolPreviewAndBindingTest {
    private lateinit var root: File
    private lateinit var accounts: AccountStore
    private lateinit var config: ConfigStore
    private lateinit var manager: AccountPoolManager
    private val host = account("host")
    private val backupA = account("backup-a")
    private val backupB = account("backup-b")
    private val quotasFlow = MutableStateFlow<Map<String, AccountQuotaSnapshot>>(emptyMap())
    private val quotas = object : LinkedHashMap<String, AccountQuotaSnapshot>() {
        override fun put(key: String, value: AccountQuotaSnapshot): AccountQuotaSnapshot? {
            val prev = super.put(key, value)
            quotasFlow.value = this.toMap()
            return prev
        }
    }
    private val hostActiveState = HostActiveStateHolder()

    @Before
    fun setUp() = runBlocking {
        root = kotlin.io.path.createTempDirectory("pool-preview-binding-").toFile()
        accounts = AccountStore(customRootDir = root)
        config = ConfigStore(customRootDir = root)
        listOf(host, backupA, backupB).forEach {
            accounts.upsertAccount(it)
            quotas[it.id] = quota(it, gemini = 100, claude = 100)
        }
        accounts.setActiveAccount(host.id)
        hostActiveState.updateIdeActiveEmail(host.email)
        setStrategy(AccountPoolRelayStrategy.FAILOVER_RELAY)
        manager = AccountPoolManager(
            accountStore = accounts,
            configStore = config,
            googleAuthService = GoogleAuthService(),
            quotaSnapshots = quotasFlow,
            hostActiveState = hostActiveState,
            parentSessionQuery = { com.yuzhiqiang.antigravity.session.data.source.ParentSessionResolver.resolveCached(it) }
        )
    }

    @After
    fun tearDown() {
        runBlocking {
            manager.closeAndJoin()
        }
        ParentSessionResolver.clearCache()
        root.deleteRecursively()
    }

    @Test
    fun previewAndRequestsUseTheirExplicitModelFamily() {
        quotas[host.id] = quota(host, gemini = 0, claude = 0)
        quotas[backupA.id] = quota(backupA, gemini = 100, claude = 0)
        quotas[backupB.id] = quota(backupB, gemini = 0, claude = 100)

        assertEquals(listOf(backupA.id), preview("gemini"))
        assertEquals(listOf(backupB.id), preview("claude"))
        assertEquals(backupA.id, manager.getOrSelectServingAccount(host, modelId = "gemini-2.5-pro")?.id)
        assertEquals(backupB.id, manager.getOrSelectServingAccount(host, modelId = "claude-sonnet-4")?.id)
    }

    @Test
    fun previewExcludesOnlyTheServingAccountForItsHostAndFamily() {
        quotas[host.id] = quota(host, gemini = 0, claude = 0)
        manager.setHostServingAccount(host.id, backupA.id, "gemini")
        manager.setHostServingAccount(host.id, backupB.id, "claude")

        repeat(3) {
            assertEquals(listOf(backupB.id), preview("gemini"))
            assertEquals(listOf(backupA.id), preview("claude"))
            // 未传宿主的后台刷新应解析到同一有效宿主，不能任取跨族压扁映射。
            assertEquals(listOf(backupB.id), manager.getTopRelayBackupAccounts(modelId = "gemini").map { it.id })
        }
    }

    @Test
    fun previewDoesNotExcludeAnotherHostsRelay() = runBlocking {
        val otherHost = account("other-host")
        accounts.upsertAccount(otherHost)
        quotas[host.id] = quota(host, gemini = 0, claude = 0)
        quotas[otherHost.id] = quota(otherHost, gemini = 0, claude = 0)
        hostActiveState.updateIdeActiveEmail(host.email)
        hostActiveState.updateAppCliActiveEmail(otherHost.email)
        manager.setHostServingAccount(host.id, backupA.id, "gemini")
        manager.setHostServingAccount(otherHost.id, backupB.id, "gemini")

        assertEquals(listOf(backupB.id), preview("gemini"))
        assertEquals(listOf(backupA.id), manager.getTopRelayBackupAccounts(otherHost.id, "gemini").map { it.id })
    }

    @Test
    fun roundRobinChildFollowsLatestParentAcrossRefreshAndOtherRequests() {
        setStrategy(AccountPoolRelayStrategy.ROUND_ROBIN)
        ParentSessionResolver.registerParent("child", "parent")
        val first = select("parent")
        assertNotEquals(first.id, select("unrelated").id)

        val counterBeforePreview = manager.roundRobinCounter.get()
        repeat(3) {
            manager.checkAndRestoreHostRelay()
            preview("gemini")
        }
        assertEquals(counterBeforePreview, manager.roundRobinCounter.get(), "候选预览不能推进轮询")
        assertEquals(first.id, select("child").id)
        assertEquals(counterBeforePreview, manager.roundRobinCounter.get(), "子请求不独立轮询")

        val latest = select("parent")
        assertNotEquals(first.id, latest.id)
        assertEquals(latest.id, select("child").id)
        assertEquals(latest.id, manager.sessionServingAccounts.value["parent:gemini"])
        assertTrue("child:gemini" !in manager.sessionServingAccounts.value)
    }

    @Test
    fun roundRobinParentBindingsRemainIsolatedByModelFamily() {
        setStrategy(AccountPoolRelayStrategy.ROUND_ROBIN)
        ParentSessionResolver.registerParent("child", "parent")
        val gemini = select("parent", "gemini-2.5-pro")
        val claude = select("parent", "claude-sonnet-4")
        assertNotEquals(gemini.id, claude.id)
        assertEquals(gemini.id, select("child", "gemini-2.5-pro").id)
        assertEquals(claude.id, select("child", "claude-sonnet-4").id)
    }

    @Test
    fun switchingBetweenBindingStrategiesClearsPreviousModeOnlyOnce() {
        val modes = listOf(
            AccountPoolRelayStrategy.ROUND_ROBIN,
            AccountPoolRelayStrategy.STICKY_SESSION,
            AccountPoolRelayStrategy.ROUND_ROBIN
        )
        modes.forEachIndexed { index, strategy ->
            setStrategy(strategy)
            manager.checkAndRestoreHostRelay()
            assertTrue(manager.sessionServingAccounts.value.isEmpty(), "切换策略不能继承上一模式绑定")
            val session = "mode-$index"
            val selected = select(session)
            manager.checkAndRestoreHostRelay()
            assertEquals(mapOf("$session:gemini" to selected.id), manager.sessionServingAccounts.value)
        }
    }

    @Test
    fun enteringFailoverAndDisablingRelayClearSessionBindings() {
        setStrategy(AccountPoolRelayStrategy.ROUND_ROBIN)
        select("round-robin-parent")
        setStrategy(AccountPoolRelayStrategy.FAILOVER_RELAY)
        manager.checkAndRestoreHostRelay()
        assertTrue(manager.sessionServingAccounts.value.isEmpty())

        quotas[host.id] = quota(host, gemini = 0, claude = 0)
        manager.setHostServingAccount(host.id, backupA.id, "gemini")
        setStrategy(AccountPoolRelayStrategy.STICKY_SESSION)
        select("sticky-parent")
        assertTrue(manager.allServingAccountIds.value.isEmpty(), "切换离开智能接力必须清理旧宿主映射")

        config.updateConfig { it.copy(accountPoolRelayConfig = it.accountPoolRelayConfig.copy(enabled = false)) }
        manager.checkAndRestoreHostRelay()
        assertTrue(manager.sessionServingAccounts.value.isEmpty())
        assertTrue(manager.allServingAccountIds.value.isEmpty())
    }

    @Test
    fun failureEntryAfterStrategySwitchDropsOldBindingsAndKeepsNewParentBinding() {
        setStrategy(AccountPoolRelayStrategy.STICKY_SESSION)
        val failed = select("old-session")
        setStrategy(AccountPoolRelayStrategy.ROUND_ROBIN)
        ParentSessionResolver.registerParent("new-child", "new-parent")
        val replacement = assertNotNull(manager.handle429AndSelectNext(
            failedAccountId = failed.id,
            hostAccountId = host.id,
            modelId = "gemini-2.5-pro",
            sessionId = "new-parent"
        ))
        assertEquals(mapOf("new-parent:gemini" to replacement.id), manager.sessionServingAccounts.value)
        assertEquals(replacement.id, select("new-child").id)
    }

    @Test
    fun failureWithoutHostHintKeepsRelayOwnerBeforeHealthRestoration() {
        // 宿主快照已恢复，但接力请求此刻失败；归属回推必须先读取已有接力映射。
        manager.setHostServingAccount(host.id, backupA.id, "gemini")
        val replacement = manager.handle429AndSelectNext(
            failedAccountId = backupA.id,
            modelId = "gemini-2.5-pro"
        )
        assertEquals(backupB.id, replacement?.id)
        assertEquals(backupB.id, manager.getHostServingAccount(host.id, "gemini"))
        assertEquals(null, manager.getHostServingAccount(backupA.id, "gemini"))
    }

    private fun setStrategy(strategy: AccountPoolRelayStrategy) {
        config.updateConfig {
            it.copy(accountPoolRelayConfig = AccountPoolRelayConfig(
                enabled = true,
                strategy = strategy,
                enablePreemptiveRelay = true,
                preemptiveThresholdPercent = 5
            ))
        }
    }

    private fun preview(modelId: String): List<String> =
        manager.getTopRelayBackupAccounts(host.id, modelId).map { it.id }

    private fun select(sessionId: String, modelId: String = "gemini-2.5-pro"): AccountInfo =
        assertNotNull(manager.getOrSelectServingAccount(host, modelId = modelId, sessionId = sessionId))

    private fun account(id: String) = AccountInfo(
        id = id,
        profile = AccountProfile(email = "$id@example.com", name = id),
        tokens = OAuthTokens(accessToken = "test-access-$id", refreshToken = "test-refresh-$id", expiryTimestamp = Long.MAX_VALUE)
    )

    private fun quota(account: AccountInfo, gemini: Int, claude: Int) = AccountQuotaSnapshot(
        accountId = account.id,
        email = account.email,
        fetchedAt = 1L,
        groups = listOf("gemini" to gemini, "claude" to claude).map { (family, percentage) ->
            QuotaGroup(
                family = family,
                label = family,
                displayName = family,
                buckets = listOf(ModelQuotaInfo(
                    id = "$family-5h",
                    family = family,
                    displayName = family,
                    window = QuotaWindow.FIVE_HOUR,
                    remainingFraction = percentage / 100.0,
                    percentage = percentage
                ))
            )
        }
    )
}
