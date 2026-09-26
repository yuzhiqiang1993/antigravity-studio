package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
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
        val googleAuthService = GoogleAuthService()
        val hotSwitchCoordinator = HotSwitchCoordinator(accountStore = accountStore)
        val tokenRenewalManager = TokenRenewalManager(accountStore, googleAuthService, testScope)
        val quotaPoller = QuotaPoller(coroutineScope = testScope)

        val account = AccountInfo(
            id = "acc_test",
            profile = AccountProfile(email = "test@example.com"),
            tokens = OAuthTokens(accessToken = "at", refreshToken = "rt", expiryTimestamp = 2000000000L),
            isActive = true
        )
        accountStore.upsertAccount(account).getOrThrow()

        val delegate = AccountDelegate(
            scope = testScope,
            configStore = configStore,
            accountStore = accountStore,
            googleAuthService = googleAuthService,
            hotSwitchCoordinator = hotSwitchCoordinator,
            tokenRenewalManager = tokenRenewalManager,
            quotaPoller = quotaPoller,
            hostAccountService = FakeHostAccountService(),
            hostObservationService = FakeHostObservationService(),
            isAccountSwitchingFlow = MutableStateFlow(false),
            isOAuthAuthorizingFlow = MutableStateFlow(false),
            oauthAuthUrlFlow = MutableStateFlow(null),
            onRefreshHostStatus = {},
            onFetchOfficialModels = { testScope.launch {} },
            activeAccountsProvider = accountStore::currentAccounts
        )

        // 1. 自动/定时/静默调用 (isManual = false)
        UiEventBus.dismissNotice()
        delegate.refreshSingleAccountQuota("acc_test", isManual = false)
        delay(600)
        assertTrue(UiEventBus.notice.value == null, "自动或定时刷新配额时，绝对不能弹出任何通知")

        // 2. 手动调用 (isManual = true)
        UiEventBus.dismissNotice()
        delegate.refreshSingleAccountQuota("acc_test", isManual = true)
        var waited = 0
        while (UiEventBus.notice.value == null && waited < 6000) {
            delay(50)
            waited += 50
        }
        assertTrue(UiEventBus.notice.value != null, "手动刷新配额时，必须弹出对应通知")
        UiEventBus.dismissNotice()
    }

    @Test
    fun testRefreshAllQuotasSilencesNoticeWhenNotManual() = runBlocking {
        val configStore = ConfigStore(tempDir)
        val accountStore = AccountStore(tempDir)
        val googleAuthService = GoogleAuthService()
        val hotSwitchCoordinator = HotSwitchCoordinator(accountStore = accountStore)
        val tokenRenewalManager = TokenRenewalManager(accountStore, googleAuthService, testScope)
        val quotaPoller = QuotaPoller(coroutineScope = testScope)

        val delegate = AccountDelegate(
            scope = testScope,
            configStore = configStore,
            accountStore = accountStore,
            googleAuthService = googleAuthService,
            hotSwitchCoordinator = hotSwitchCoordinator,
            tokenRenewalManager = tokenRenewalManager,
            quotaPoller = quotaPoller,
            hostAccountService = FakeHostAccountService(),
            hostObservationService = FakeHostObservationService(),
            isAccountSwitchingFlow = MutableStateFlow(false),
            isOAuthAuthorizingFlow = MutableStateFlow(false),
            oauthAuthUrlFlow = MutableStateFlow(null),
            onRefreshHostStatus = {},
            onFetchOfficialModels = { testScope.launch {} },
            activeAccountsProvider = accountStore::currentAccounts
        )

        // 1. 自动调用 (isManual = false)
        UiEventBus.dismissNotice()
        delegate.refreshAllQuotas(isManual = false)
        delay(600)
        assertTrue(UiEventBus.notice.value == null, "自动刷新全部配额时，绝对不能弹出通知")

        // 2. 手动调用 (isManual = true)
        UiEventBus.dismissNotice()
        delegate.refreshAllQuotas(isManual = true)
        var waited = 0
        while (UiEventBus.notice.value == null && waited < 6000) {
            delay(50)
            waited += 50
        }
        assertTrue(UiEventBus.notice.value != null, "手动刷新全部配额时，必须弹出通知")
        UiEventBus.dismissNotice()
    }
}
