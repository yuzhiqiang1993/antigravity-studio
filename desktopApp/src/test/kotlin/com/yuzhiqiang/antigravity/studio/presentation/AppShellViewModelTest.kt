package com.yuzhiqiang.antigravity.studio.presentation

import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.ui.presentation.*

import com.yuzhiqiang.antigravity.contracts.fixtures.*

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.data.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.data.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.studio.AppRuntime
import kotlinx.coroutines.*
import java.nio.file.Files
import kotlin.test.*

class AppShellViewModelTest {

    private suspend fun withViewModel(test: suspend (AppShellViewModel, AppRuntime) -> Unit) {
        val root = Files.createTempDirectory("app-shell-vm-test-").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val config = ConfigStore(root)
        val accounts = AccountStore(root)
        val auth = GoogleAuthService(openBrowser = {})
        val hostActiveState = HostActiveStateHolder()
        val pollerScope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val quotaPoller = QuotaPoller(
            quotaFetchService = QuotaFetchService(),
            coroutineScope = pollerScope,
            snapshotStore = com.yuzhiqiang.antigravity.contracts.port.InMemoryQuotaSnapshotStore()
        )
        val pool = AccountPoolManager(
            accountOperations = com.yuzhiqiang.antigravity.services.account.DefaultPoolAccountOperations(
                accountStore = accounts,
                googleAuthService = auth,
                hostActiveState = hostActiveState
            ),
            configRepository = config,
            quotaSnapshots = quotaPoller.quotaSnapshots,
            parentSessionQuery = { null }
        )
        val proxy = LocalProxyServer(config, modelRegistryPort = com.yuzhiqiang.antigravity.contracts.port.FakeModelRegistry())
        val activityRepo = com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository(scope, liveActivityBuffer = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder)
        val quotaRuntime = com.yuzhiqiang.antigravity.services.quota.AccountQuotaRuntime(
            relayEvents = pool.relayEvents,
            quotaSnapshots = quotaPoller.quotaSnapshots,
            startPolling = { fail("UI wiring tests must not start polling") },
            stopPolling = quotaPoller::stop,
            refreshActiveAccounts = quotaPoller::refreshActiveAccountsNow,
            restoreHostRelay = pool::checkAndRestoreHostRelay,
            activeAccountsProvider = accounts::currentAccounts
        )
        val usageRuntime = com.yuzhiqiang.antigravity.services.usage.UsageRuntime(
            prepareUsage = { fail("UI wiring tests must not prepare usage") },
            refreshUsage = { fail("UI wiring tests must not scan usage") }
        )
        val runtime = AppRuntime(
            platform = FakeDesktopPlatform(),
            configStore = config,
            accountStore = accounts,
            authenticationService = FakeAccountAuthenticationService(),
            accountPoolManager = pool,
            hotSwitchCoordinator = FakeAccountSwitchService(),
            tokenRenewalManager = FakeTokenRenewalService(),
            proxyServer = proxy,
            quotaPoller = quotaPoller,
            accountQuotaRuntime = quotaRuntime,
            hostAccountService = FakeHostAccountService(),
            hostObservationService = FakeHostObservationService(),
            claudeScreeningService = FakeClaudeScreening(),
            usageService = FakeUsageService(),
            usageRuntime = usageRuntime,
            sessionService = SessionServiceStub(
                SessionRepositoryImpl(DefaultAppDispatchers(), customUserHome = root)
            ),
            configureNetwork = { fail("UI wiring tests must not configure network") },
            startSessionRefresh = { fail("UI wiring tests must not start session scanning") },
            activityRepository = activityRepo,
            activityService = com.yuzhiqiang.antigravity.services.activity.DefaultActivityService(
                activityRepo, config, kotlinx.coroutines.flow.MutableStateFlow(emptyList()),
                liveActivityBuffer = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
            ),
            updateService = FakeUpdateService(),
            modelService = FakeModelService(),
            hostService = FakeHostService(),
            scope = scope
        )
        runtime.close() // Close runtime background jobs for unit testing

        val viewModel = runtime.createAppShellViewModel()

        try {
            test(viewModel, runtime)
        } finally {
            runtime.closeAndJoin()
            quotaRuntime.closeAndJoin()
            usageRuntime.closeAndJoin()
            pool.closeAndJoin()
            quotaPoller.stop()
            pollerScope.cancel()
            activityRepo.close()
            auth.close()
            root.deleteRecursively()
        }
    }

    @Test
    fun tabNavigation_selectsCorrectTab() = runBlocking {
        withViewModel { viewModel, _ ->
            assertEquals(NavTab.OVERVIEW, viewModel.currentTab.value)
            viewModel.selectTab(NavTab.ACCOUNTS)
            assertEquals(NavTab.ACCOUNTS, viewModel.currentTab.value)
            viewModel.selectTab(NavTab.SETTINGS)
            assertEquals(NavTab.SETTINGS, viewModel.currentTab.value)

            viewModel.navigateToSession("session-12345")
            assertEquals(NavTab.SESSIONS, viewModel.currentTab.value)
        }
    }

    @Test
    fun sidebar_toggleExpandCollapse() = runBlocking {
        withViewModel { viewModel, _ ->
            assertFalse(viewModel.isSidebarCollapsed.value)
            viewModel.toggleSidebar()
            assertTrue(viewModel.isSidebarCollapsed.value)
            viewModel.expandSidebar()
            assertFalse(viewModel.isSidebarCollapsed.value)
            viewModel.collapseSidebar()
            assertTrue(viewModel.isSidebarCollapsed.value)
        }
    }

    @Test
    fun onboarding_openAndComplete() = runBlocking {
        withViewModel { viewModel, _ ->
            assertFalse(viewModel.showOnboardingDialog.value)
            viewModel.openOnboardingDialog()
            assertTrue(viewModel.showOnboardingDialog.value)
            viewModel.completeOnboarding()
            assertFalse(viewModel.showOnboardingDialog.value)
        }
    }

    @Test
    fun globalRefresh_broadcastsAndDelegates() = runBlocking {
        withViewModel { viewModel, _ ->
            var eventReceived = false
            val job = launch(Dispatchers.Unconfined) {
                UiEventBus.globalRefreshEvents.collect {
                    eventReceived = true
                }
            }
            try {
                viewModel.triggerGlobalRefresh()
                assertTrue(eventReceived)
            } finally {
                job.cancel()
            }
        }
    }
}
