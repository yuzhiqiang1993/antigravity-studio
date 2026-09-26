package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertSame

class AccountHostContractTest {

    private lateinit var tempDir: File
    private lateinit var testScope: CoroutineScope
    private val service = FakeHostAccountService()
    private val observation = FakeHostObservationService()

    @Before
    fun setUp() {
        tempDir = File.createTempFile("account_delegate_grace_test_", "")
        tempDir.delete()
        tempDir.mkdirs()
        testScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    }

    @After
    fun tearDown() {
        testScope.cancel()
        tempDir.deleteRecursively()
    }

    @Test
    fun hostSyncAndActiveStateAreProvidedByService() = runBlocking {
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
            hostAccountService = service,
            hostObservationService = observation,
            isAccountSwitchingFlow = MutableStateFlow(false),
            isOAuthAuthorizingFlow = MutableStateFlow(false),
            oauthAuthUrlFlow = MutableStateFlow(null),
            onRefreshHostStatus = {},
            onFetchOfficialModels = { testScope.launch {} },
            activeAccountsProvider = { service.currentHostActiveAccounts() }
        )

        service.appCliActiveEmail.value = "app@example.com"
        service.ideActiveEmail.value = "ide@example.com"
        assertSame(service.appCliActiveEmail, delegate.appCliActiveEmailFlow)
        assertSame(service.ideActiveEmail, delegate.ideActiveEmailFlow)
        delegate.syncHostAccounts().join()
        assertEquals(1, service.syncCount)
        delegate.onWindowFocusGained()
        assertEquals(1, observation.focusCount)
        assertSame(service.activeAccounts, delegate.currentHostActiveAccounts())
    }
}
