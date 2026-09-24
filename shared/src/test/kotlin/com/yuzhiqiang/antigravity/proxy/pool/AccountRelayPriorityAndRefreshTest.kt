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
        var currentServingIds = setOf(accountRelay.id)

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
            onRefreshHostStatus = {},
            onFetchOfficialModels = { Job() },
            servingAccountIdsProvider = { currentServingIds },
            backupAccountsProvider = { listOf(accountRelay) }
        )

        // 1. 接力账号和当前登录账号必须都包含在 currentActiveAccounts 中，刷新周期保持一致
        val activeAccounts = accountDelegate.currentActiveAccounts()
        val activeIds = activeAccounts.map { it.id }.toSet()

        assertTrue(activeIds.contains("acc_ide"), "必须包含 IDE 活跃账号")
        assertTrue(activeIds.contains("acc_app"), "必须包含 App 活跃账号")
        assertTrue(activeIds.contains("acc_relay"), "处于正在使用的备用号必须作为活跃账号，以保证额度刷新周期同 App/IDE 完全一致")
        assertEquals(3, activeAccounts.size, "普通闲置账号不应进入高频活跃刷新列表")

        // 多宿主使用不同接力出口时，所有出口都必须参与活跃刷新；与宿主、候选重叠时仍只保留一份。
        currentServingIds = setOf(accountRelay.id, accountIdle.id, accountApp.id)
        val multipleServingAccounts = accountDelegate.currentActiveAccounts()
        assertEquals(setOf(accountApp.id, accountIde.id, accountRelay.id, accountIdle.id), multipleServingAccounts.map { it.id }.toSet())
        assertEquals(4, multipleServingAccounts.size)

        // 一个出口解除接力后，只移除该出口，另一接力出口和两个宿主仍保持活跃。
        currentServingIds = setOf(accountRelay.id)
        assertEquals(setOf(accountApp.id, accountIde.id, accountRelay.id), accountDelegate.currentActiveAccounts().map { it.id }.toSet())

        // 验证：当会话中账号处于 ActivityRecorder 活跃服务态时，自动纳入高频活跃刷新列表
        val logId = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            sessionId = "session-test-active",
            routedAccountId = accountIdle.id
        )
        try {
            val accountsWithActiveServing = accountDelegate.currentActiveAccounts()
            assertTrue(accountsWithActiveServing.any { it.id == accountIdle.id }, "处于活跃会话中的账号必须作为活跃账号跟随高频周期刷新")
        } finally {
            com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder.finishActivity(
                id = logId,
                statusCode = 200,
                durationMs = 50L,
                sessionId = "session-test-active",
                routedAccountId = accountIdle.id
            )
            com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder.clear()
        }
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
        val displaySorted = com.yuzhiqiang.antigravity.ui.presentation.AccountDisplaySorter.calculateDisplayAccounts(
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
