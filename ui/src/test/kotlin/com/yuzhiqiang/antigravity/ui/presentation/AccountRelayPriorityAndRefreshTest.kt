package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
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
    fun activeAccountsAreProvidedByEngine() {
        var activeAccounts = listOf(accountApp, accountIde, accountRelay)

        val hostActiveState = HostActiveStateHolder().apply {
            updateIdeActiveEmail("ide@example.com")
            updateAppCliActiveEmail("app@example.com")
        }

        val accountDelegate = AccountDelegate(
            scope = CoroutineScope(Dispatchers.Unconfined),
            configStore = configStore,
            accountStore = accountStore,
            googleAuthService = GoogleAuthService(),
            hotSwitchCoordinator = HotSwitchCoordinator(accountStore),
            tokenRenewalManager = TokenRenewalManager(accountStore, GoogleAuthService(), CoroutineScope(Dispatchers.Unconfined)),
            quotaPoller = QuotaPoller(),
            hostActiveState = hostActiveState,
            isAccountSwitchingFlow = MutableStateFlow(false),
            isOAuthAuthorizingFlow = MutableStateFlow(false),
            oauthAuthUrlFlow = MutableStateFlow(null),
            onRefreshHostStatus = {},
            onFetchOfficialModels = { Job() },
            activeAccountsProvider = { activeAccounts }
        )

        assertEquals(activeAccounts, accountDelegate.currentActiveAccounts())
        activeAccounts = listOf(accountApp, accountIde, accountIdle)
        assertEquals(activeAccounts, accountDelegate.currentActiveAccounts())
    }

    @Test
    fun testRelayAccountSortedDirectlyAfterAppAndIde() {
        val ideActiveEmail = "ide@example.com"
        val appCliActiveEmail = "app@example.com"
        val currentRelayAccount = accountRelay
        val nextRelayAccount = accountIdle

        val hasExplicitHostLogin = !ideActiveEmail.isNullOrBlank() || !appCliActiveEmail.isNullOrBlank()

        fun hostActiveRank(acc: AccountInfo): Int {
            val isIde = !ideActiveEmail.isNullOrBlank() && acc.email.equals(ideActiveEmail, ignoreCase = true)
            val isAppCli = !appCliActiveEmail.isNullOrBlank() && acc.email.equals(appCliActiveEmail, ignoreCase = true)

            // 1. 优先展示 App&CLI, IDE 正在登录的账号
            if (isIde && isAppCli) return 0
            if (isIde) return 1
            if (isAppCli) return 2

            // 未登录账号绝不抢占接力账号的前排
            if (!hasExplicitHostLogin && acc.isActive) return 2

            // 2. 然后显示最高的接力账号，然后展示下一个待命接力账号
            if (acc.id == currentRelayAccount.id) return 3
            if (acc.id == nextRelayAccount.id) return 4

            // 3. 其他账号正常展示
            return 5
        }

        val allList = listOf(accountIdle, accountRelay, accountApp, accountIde)
        val sortedList = allList.sortedBy { hostActiveRank(it) }

        // 验证最终展现顺序：IDE(1) -> App(2) -> 最高接力账号(3) -> 下一个待命接力账号(4)
        assertEquals("acc_ide", sortedList[0].id, "第 1 位应为 IDE 正在登录账号")
        assertEquals("acc_app", sortedList[1].id, "第 2 位应为 App 正在登录账号")
        assertEquals("acc_relay", sortedList[2].id, "第 3 位应为最高接力账号")
        assertEquals("acc_idle", sortedList[3].id, "第 4 位应为下一个待命接力账号")

        // 验证 AccountDisplaySorter 生产排序逻辑与预期严格一致
        val displaySorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = allList,
            searchQuery = "",
            sortMode = com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = accountApp,
            ideActiveEmail = ideActiveEmail,
            appCliActiveEmail = appCliActiveEmail,
            isRelayEnabled = true,
            topRelayAccounts = listOf(nextRelayAccount),
            servingAccountIds = setOf(currentRelayAccount.id)
        )
        assertEquals("acc_ide", displaySorted[0].id, "DisplaySorter 第 1 位应为 IDE 正在登录账号")
        assertEquals("acc_app", displaySorted[1].id, "DisplaySorter 第 2 位应为 App 正在登录账号")
        assertEquals("acc_relay", displaySorted[2].id, "DisplaySorter 第 3 位应为正在执行接力消耗额度的账号")
        assertEquals("acc_idle", displaySorted[3].id, "DisplaySorter 第 4 位应为下一个待命接力账号")
    }
}
