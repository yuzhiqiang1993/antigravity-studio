package com.yuzhiqiang.antigravity.studio.presentation

import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.ui.presentation.*

import com.yuzhiqiang.antigravity.contracts.fixtures.*

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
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
            hostAccountService = service,
            hostObservationService = observation,
            _isAccountSwitchingFlow = MutableStateFlow(false),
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
