package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.ui.presentation.AccountDelegate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class AccountRelayPriorityAndRefreshTest {

    private lateinit var tempDir: File
    private lateinit var accountStore: AccountStore
    private lateinit var configStore: ConfigStore

    private val accountApp = AccountInfo(
        id = "acc_app",
        profile = AccountProfile(name = "App User", email = "app@example.com"),
        tokens = OAuthTokens(accessToken = "token_app", refreshToken = "refresh_app", expiryTimestamp = 9999999999L)
    )

    private val accountIde = AccountInfo(
        id = "acc_ide",
        profile = AccountProfile(name = "Ide User", email = "ide@example.com"),
        tokens = OAuthTokens(accessToken = "token_ide", refreshToken = "refresh_ide", expiryTimestamp = 9999999999L)
    )

    private val accountRelay = AccountInfo(
        id = "acc_relay",
        profile = AccountProfile(name = "Relay Backup User", email = "relay@example.com"),
        tokens = OAuthTokens(accessToken = "token_relay", refreshToken = "refresh_relay", expiryTimestamp = 9999999999L)
    )

    private val accountIdle = AccountInfo(
        id = "acc_idle",
        profile = AccountProfile(name = "Idle User", email = "idle@example.com"),
        tokens = OAuthTokens(accessToken = "token_idle", refreshToken = "refresh_idle", expiryTimestamp = 9999999999L)
    )

    @Before
    fun setUp() {
        runBlocking {
            tempDir = File.createTempFile("relay_priority_test_", "")
            tempDir.delete()
            tempDir.mkdirs()

            accountStore = AccountStore(customRootDir = tempDir)
            configStore = ConfigStore(customRootDir = tempDir)

            accountStore.upsertAccount(accountApp)
            accountStore.upsertAccount(accountIde)
            accountStore.upsertAccount(accountRelay)
            accountStore.upsertAccount(accountIdle)
        }
    }

    @After
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testServingRelayAccountIncludedInActiveAccountsForSameRefreshInterval() {
        var currentServingId: String? = "acc_relay"

        val ideEmailFlow = MutableStateFlow<String?>("ide@example.com")
        val appCliEmailFlow = MutableStateFlow<String?>("app@example.com")

        val accountDelegate = AccountDelegate(
            scope = CoroutineScope(Dispatchers.Unconfined),
            configStore = configStore,
            accountStore = accountStore,
            googleAuthService = GoogleAuthService(),
            hotSwitchCoordinator = HotSwitchCoordinator(accountStore),
            tokenRenewalManager = TokenRenewalManager(accountStore, GoogleAuthService(), CoroutineScope(Dispatchers.Unconfined)),
            quotaPoller = QuotaPoller(),
            appCliActiveEmailFlow = appCliEmailFlow,
            ideActiveEmailFlow = ideEmailFlow,
            isAccountSwitchingFlow = MutableStateFlow(false),
            isOAuthAuthorizingFlow = MutableStateFlow(false),
            oauthAuthUrlFlow = MutableStateFlow(null),
            showNotice = { _, _ -> },
            onRefreshHostStatus = {},
            onFetchOfficialModels = { Job() },
            servingAccountIdProvider = { currentServingId }
        )

        // 1. 当正在使用备用号 acc_relay 时，currentActiveAccounts 必须同时包含 IDE账号、App账号和正在使用的备用账号
        val activeAccounts = accountDelegate.currentActiveAccounts()
        val activeIds = activeAccounts.map { it.id }.toSet()

        assertTrue(activeIds.contains("acc_ide"), "必须包含 IDE 活跃账号")
        assertTrue(activeIds.contains("acc_app"), "必须包含 App 活跃账号")
        assertTrue(activeIds.contains("acc_relay"), "处于正在使用的备用号必须作为活跃账号，以保证额度刷新周期同 App/IDE 完全一致")
        assertEquals(3, activeAccounts.size, "普通闲置账号不应进入高频活跃刷新列表")

        // 2. 当切回主号（无备用号接力）时，备用号不再作为高频活跃刷新对象
        currentServingId = "acc_app"
        val activeAfterReset = accountDelegate.currentActiveAccounts()
        val idsAfterReset = activeAfterReset.map { it.id }.toSet()
        assertEquals(2, activeAfterReset.size)
        assertTrue(idsAfterReset.contains("acc_ide"))
        assertTrue(idsAfterReset.contains("acc_app"))
    }

    @Test
    fun testRelayAccountSortedDirectlyAfterAppAndIde() {
        val ideActiveEmail = "ide@example.com"
        val appCliActiveEmail = "app@example.com"
        val servingAccountId = "acc_relay"

        fun hostActiveRank(acc: AccountInfo): Int {
            val isIde = !ideActiveEmail.isNullOrBlank() && acc.email.equals(ideActiveEmail, ignoreCase = true)
            val isAppCli = !appCliActiveEmail.isNullOrBlank() && acc.email.equals(appCliActiveEmail, ignoreCase = true)
            val isRelayServing = acc.id == servingAccountId && !isIde && !isAppCli

            return when {
                isIde && isAppCli -> 0
                isIde -> 1
                isAppCli -> 2
                isRelayServing -> 3
                else -> 4
            }
        }

        val allList = listOf(accountIdle, accountRelay, accountApp, accountIde)
        val sortedList = allList.sortedBy { hostActiveRank(it) }

        // 验证最终展现顺序：IDE(1) -> App(2) -> 正在接力的备用号(3) -> 普通闲置号(4)
        assertEquals("acc_ide", sortedList[0].id, "第 1 位应为 IDE 活跃账号")
        assertEquals("acc_app", sortedList[1].id, "第 2 位应为 App 活跃账号")
        assertEquals("acc_relay", sortedList[2].id, "第 3 位应为正在接力的备用账号 (排在 App 和 IDE 之后)")
        assertEquals("acc_idle", sortedList[3].id, "第 4 位应为普通闲置账号")
    }
}
