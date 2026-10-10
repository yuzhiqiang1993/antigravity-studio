package com.yuzhiqiang.antigravity.studio.presentation

import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.ui.presentation.*

import com.yuzhiqiang.antigravity.contracts.fixtures.*

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import java.io.File
import kotlin.test.*

class AccountDelegateQuotaNoticeTest {

    private lateinit var tempDir: File
    private lateinit var testScope: CoroutineScope
    private val notices = mutableListOf<Pair<String, NoticeKind>>()

    @BeforeTest
    fun setUp() {
        tempDir = File.createTempFile("acc_del_notice_test_", ".dir").apply {
            delete()
            mkdirs()
        }
        testScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        notices.clear()
        UiEventBus.reset()
    }

    @AfterTest
    fun tearDown() {
        UiEventBus.reset()
        testScope.cancel()
        tempDir.deleteRecursively()
    }

    @Test
    fun testRefreshSingleAccountQuotaSilencesNoticeWhenNotManual() = runBlocking {
        val configStore = ConfigStore(tempDir)
        val accountStore = AccountStore(tempDir)
        val hotSwitchCoordinator = FakeAccountSwitchService()
        val tokenRenewalManager = FakeTokenRenewalService()
        val quotaPoller = QuotaPoller(snapshotStore = com.yuzhiqiang.antigravity.contracts.port.InMemoryQuotaSnapshotStore(), quotaFetchService = com.yuzhiqiang.antigravity.data.quota.QuotaFetchService(), coroutineScope = testScope)

        val account = AccountInfo(
            id = "acc_test",
            profile = AccountProfile(email = "test@example.com"),
            tokens = OAuthTokens(accessToken = "at", refreshToken = "rt", expiryTimestamp = 2000000000L),
            isActive = true
        )
        accountStore.upsertAccount(account).getOrThrow()

        val delegate = AccountDelegate(
            platform = FakeDesktopPlatform(),
            scope = testScope,
            configStore = configStore,
            accountStore = accountStore,
            authenticationService = FakeAccountAuthenticationService(),
            hotSwitchCoordinator = hotSwitchCoordinator,
            tokenRenewalManager = tokenRenewalManager,
            quotaService = quotaPoller,
            hostAccountService = FakeHostAccountService(),
            hostObservationService = FakeHostObservationService(),
            _isAccountSwitchingFlow = MutableStateFlow(false),
            onRefreshHostStatus = {},
            onFetchOfficialModels = { testScope.launch {} },
            activeAccountsProvider = accountStore::currentAccounts
        )

        // 1. 自动/定时/静默调用 (isManual = false)
        UiEventBus.dismissNotice()
        val finishLatch1 = kotlinx.coroutines.CompletableDeferred<Unit>()
        delegate.refreshSingleAccountQuota("acc_test", isManual = false) { finishLatch1.complete(Unit) }
        finishLatch1.await()
        assertTrue(UiEventBus.notice.value == null, "自动或定时刷新配额时，绝对不能弹出任何通知")

        // 2. 手动调用 (isManual = true)
        UiEventBus.dismissNotice()
        val finishLatch2 = kotlinx.coroutines.CompletableDeferred<Unit>()
        delegate.refreshSingleAccountQuota("acc_test", isManual = true) { finishLatch2.complete(Unit) }
        finishLatch2.await()
        assertTrue(UiEventBus.notice.value != null, "手动刷新配额时，必须弹出对应通知")
        UiEventBus.dismissNotice()
    }

    @Test
    fun testRefreshAllQuotasSilencesNoticeWhenNotManual() = runBlocking {
        val configStore = ConfigStore(tempDir)
        val accountStore = AccountStore(tempDir)
        val hotSwitchCoordinator = FakeAccountSwitchService()
        val tokenRenewalManager = FakeTokenRenewalService()
        val quotaPoller = QuotaPoller(snapshotStore = com.yuzhiqiang.antigravity.contracts.port.InMemoryQuotaSnapshotStore(), quotaFetchService = com.yuzhiqiang.antigravity.data.quota.QuotaFetchService(), coroutineScope = testScope)

        val delegate = AccountDelegate(
            platform = FakeDesktopPlatform(),
            scope = testScope,
            configStore = configStore,
            accountStore = accountStore,
            authenticationService = FakeAccountAuthenticationService(),
            hotSwitchCoordinator = hotSwitchCoordinator,
            tokenRenewalManager = tokenRenewalManager,
            quotaService = quotaPoller,
            hostAccountService = FakeHostAccountService(),
            hostObservationService = FakeHostObservationService(),
            _isAccountSwitchingFlow = MutableStateFlow(false),
            onRefreshHostStatus = {},
            onFetchOfficialModels = { testScope.launch {} },
            activeAccountsProvider = accountStore::currentAccounts
        )

        // 1. 自动调用 (isManual = false)
        UiEventBus.dismissNotice()
        val finishLatchAll1 = kotlinx.coroutines.CompletableDeferred<Unit>()
        delegate.refreshAllQuotas(isManual = false) { finishLatchAll1.complete(Unit) }
        finishLatchAll1.await()
        assertTrue(UiEventBus.notice.value == null, "自动刷新全部配额时，绝对不能弹出通知")

        // 2. 手动调用 (isManual = true)
        UiEventBus.dismissNotice()
        val finishLatchAll2 = kotlinx.coroutines.CompletableDeferred<Unit>()
        delegate.refreshAllQuotas(isManual = true) { finishLatchAll2.complete(Unit) }
        finishLatchAll2.await()
        assertTrue(UiEventBus.notice.value != null, "手动刷新全部配额时，必须弹出通知")
        UiEventBus.dismissNotice()
    }
}
