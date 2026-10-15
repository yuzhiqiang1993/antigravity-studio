package com.yuzhiqiang.antigravity.studio.presentation

import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.ui.presentation.*

import com.yuzhiqiang.antigravity.contracts.fixtures.*

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.data.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.data.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionViewModel
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.studio.AppRuntime
import com.yuzhiqiang.antigravity.ui.screens.AccountModelTab
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode
import java.nio.file.Files
import kotlin.test.*

class AppRuntimeTest {
    private fun AccountViewModel(runtime: AppRuntime) = runtime.createAccountViewModel {
        fail("This test must not probe the network")
    }

    @Test
    fun accountProxyTestUsesInjectedCapability() = runBlocking {
        withRuntime { runtime ->
            val config = com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig()
            val expected = com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult(true, 12L)
            val page = runtime.createAccountViewModel {
                assertSame(config, it)
                expected
            }
            assertSame(expected, page.testOutboundProxy(config))
        }
    }

    private suspend fun withRuntime(test: suspend (AppRuntime) -> Unit) {
        val root = Files.createTempDirectory("app-runtime-test-").toFile()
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
            proxyServer = LocalProxyServer(config, modelRegistryPort = com.yuzhiqiang.antigravity.contracts.port.FakeModelRegistry()),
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
        try {
            // 不启动 Bootstrapper：不得启动真实宿主探测、OAuth 或代理监听。
            test(runtime)
        } finally {
            runtime.closeAndJoin()
            quotaRuntime.closeAndJoin()
            usageRuntime.closeAndJoin()
            pool.closeAndJoin()
            quotaPoller.stop()
            pollerScope.cancel()
            activityRepo.close()
            auth.close()
            UiEventBus.dismissNotice()
            root.deleteRecursively()
        }
    }

    @Test
    fun accountProxyUpdateFailureDoesNotShowSuccess() = runBlocking {
        withRuntime { runtime ->
            val page = AccountViewModel(runtime)
            page.updateAccountProxyConfig("missing-account", null)
            withTimeout(5.seconds) {
                while (UiEventBus.notice.value == null) yield()
            }
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
            assertTrue(UiEventBus.notice.value?.message.orEmpty().contains("missing-account"))
        }
    }

    @Test
    fun accountPageUsesAuthenticationStateAndReportsStorageFailure() = runBlocking {
        withRuntime { runtime ->
            val service = runtime.authenticationService as FakeAccountAuthenticationService
            val page = AccountViewModel(runtime)
            assertSame(service.isAuthorizing, page.isOAuthAuthorizing)
            assertSame(service.authUrl, page.oauthAuthUrl)
            service.importResult = Result.failure(IllegalStateException("storage failure"))
            val finished = CompletableDeferred<Boolean>()
            page.importAccountViaRefreshToken("test-token") { finished.complete(it) }
            assertFalse(withTimeout(5.seconds) { finished.await() })
            assertEquals("test-token", service.importedToken)
            assertTrue(page.submitManualOAuthCallback("test-callback"))
            assertEquals("test-callback", service.manualCallback)
            page.cancelOAuthFlow()
            assertEquals(1, service.cancellationCount)
        }
    }

    @Test
    fun accountPageRefreshesTokenThroughSharedContract() = runBlocking {
        withRuntime { runtime ->
            val service = runtime.tokenRenewalManager as FakeTokenRenewalService
            val page = AccountViewModel(runtime)
            assertSame(service, page.tokenRenewalManager)
            page.refreshAccountTokens("test@example.com")
            assertEquals("test@example.com", withTimeout(5.seconds) { service.requestedEmail.await() })
        }
    }

    @Test
    fun accountPageForwardsSwitchTargetsThroughSharedContract() = runBlocking {
        withRuntime { runtime ->
            runtime.configStore.updateConfig { it.copy(desktopNotificationsEnabled = false) }
            val switching = runtime.hotSwitchCoordinator as FakeAccountSwitchService
            val page = AccountViewModel(runtime)
            val account = AccountInfo("test", AccountProfile("test@example.com"),
                OAuthTokens("test", "test", 9999999999L))
            assertSame(switching.ideActiveAccount, page.ideActiveAccount)
            page.switchAccount(account, applyToIde = false, applyToAppCli = true,
                restartIde = false, restartApp = false)
            assertEquals(listOf(account, false, true, false, false), withTimeout(5.seconds) { switching.request.await() })
            withTimeout(5.seconds) {
                while (page.isAccountSwitching.value) yield()
            }
            assertFalse(page.isAccountSwitching.value)
        }
    }

    @Test
    fun accountPageUsesSharedScreeningContractForCommandsAndNotices() = runBlocking {
        withRuntime { runtime ->
            val screening = runtime.claudeScreeningService as FakeClaudeScreening
            val page = AccountViewModel(runtime)
            val accounts = listOf(AccountInfo("test", AccountProfile(email = "test@example.com"),
                OAuthTokens("test", "test", 9999999999L)))
            val models = listOf(ClaudeModelOption("claude-test", "Test"))
            assertSame(screening, page.claudeScreeningService)
            page.startClaudeScreening(accounts, models, 4)
            assertEquals(Triple(accounts, models, 4), screening.request)
            screening.completion!!.invoke(1, 0)
            assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
            page.stopClaudeScreening()
            assertEquals(1, screening.stopCount)
            assertEquals(NoticeKind.INFO, UiEventBus.notice.value?.kind)
        }
    }

    @Test
    fun pagesShareStateInsteadOfCreatingDelegates() = runBlocking {
        withRuntime { runtime ->
            val account = AccountViewModel(runtime)
            val host = HostViewModel(runtime.hostService, runtime.hostDelegate, runtime.activityRepository)
            val models = ModelViewModel(runtime.providerModelDelegate)
            val usage = UsageViewModel(runtime.usageDelegate)
            val activity = ActivityViewModel(runtime.activityService, runtime.scope, runtime.activityDelegate)
            val sessions = SessionViewModel(
                platform = FakeDesktopPlatform(),
                sessionService = runtime.sessionService,
                delegate = runtime.sessionDelegate
            )
            assertSame(runtime.accountDelegate, account.accountDelegate)
            assertSame(runtime.quotaPoller.quotaSnapshots, account.accountQuotas)
            assertSame(account.accountQuotas.value, runtime.accountPoolManager.quotaSnapshots.value)
            assertSame(runtime.proxyServer.actualPort, runtime.actualProxyPort)
            assertSame(runtime.hostDelegate, host.hostDelegate)
            assertSame(runtime.hostDelegate.isInitialDetecting, host.isInitialHostDetecting)
            assertSame(runtime.providerModelDelegate.officialModels, models.officialModels)
            assertSame(runtime.sessionDelegate.uiState, sessions.uiState)
            assertSame(runtime.usageDelegate.autoRefreshInterval, usage.autoRefreshInterval)
            usage.setAutoRefreshInterval(0)
            assertEquals(0, runtime.usageDelegate.autoRefreshInterval.value)
            activity.togglePrivacyMode()
            assertTrue(runtime.activityDelegate.isPrivacyMode.value)
            host.openHostPathDialog("app", "App")
            assertSame(runtime.hostPathDialogState, host.hostPathDialogState)
            assertEquals("app", runtime.hostPathDialogState.value?.hostKey)
            runtime.closeHostPathDialog()
            assertNull(host.hostPathDialogState.value)
        }
    }

    @Test
    fun closingRuntimeIsIdempotentAndPreventsRestart() = runBlocking {
        withRuntime { runtime ->
            runtime.close()
            runtime.close()
            runtime.start(onCheckForUpdates = { fail("关闭后不能检查更新") }, onShowOnboarding = { fail("关闭后不能启动") })
            assertFalse(runtime.scope.isActive)
            assertFalse(runtime.proxyServer.isRunning.value)
        }
    }

    @Test
    fun closeWaitsForNonCancellableTransactionCleanup() = runBlocking {
        withRuntime { runtime ->
            val entered = CompletableDeferred<Unit>()
            val rollingBack = CompletableDeferred<Unit>()
            val releaseRollback = CompletableDeferred<Unit>()
            runtime.scope.launch {
                try { entered.complete(Unit); awaitCancellation() }
                finally { withContext(NonCancellable) { rollingBack.complete(Unit); releaseRollback.await() } }
            }
            entered.await()
            val closing = async { runtime.closeAndJoin() }
            rollingBack.await()
            assertFalse(closing.isCompleted)
            releaseRollback.complete(Unit)
            closing.await()
            assertFalse(runtime.scope.isActive)
        }
    }

    @Test
    fun shellAndPagesUseTheSameRuntimeEvenAfterRuntimeWasClosed() = runBlocking {
        withRuntime { runtime ->
            runtime.close() // 构造 Shell 时阻止真实启动链；测试只检查接线。
            val shell = runtime.createAppShellViewModel()
            assertSame(HostViewModel(runtime.hostService, runtime.hostDelegate, runtime.activityRepository).hostPathDialogState, shell.hostPathDialogState)
            assertSame(runtime.hostPathDialogState, shell.hostPathDialogState)
            assertFalse(runtime.scope.isActive)
        }
    }

    @Test
    fun settingCommandsWaitAndFailureDoesNotPublishSuccess() = runBlocking {
        withRuntime { runtime ->
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            val order = mutableListOf<Int>()
            val first = runtime.saveSetting { entered.complete(Unit); release.await(); order += 1 }
            entered.await()
            val second = runtime.saveSetting { order += 2 }
            assertTrue(order.isEmpty())
            release.complete(Unit)
            joinAll(first, second)
            assertEquals(listOf(1, 2), order)
            runtime.saveSetting { error("模拟写盘失败") }.join()
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
            assertEquals("模拟写盘失败", UiEventBus.notice.value?.message)
        }
    }

    @Test
    fun relaySavePublishesOnlyPersistedConfiguration() = runBlocking {
        withRuntime { runtime ->
            AccountViewModel(runtime).toggleAccountPoolRelay(true).join()
            assertTrue(runtime.configStore.currentConfig.accountPoolRelayConfig.enabled)
            assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
            val configFile = (runtime.configStore as ConfigStore).configFile
            configFile.delete()
            configFile.mkdir()
            AccountViewModel(runtime).toggleAccountPoolRelay(false).join()
            assertTrue(runtime.configStore.currentConfig.accountPoolRelayConfig.enabled)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        }
    }

    @Test
    fun relayStrategyChangeAndDisableClearBindingsImmediately() = runBlocking {
        withRuntime { runtime ->
            val page = AccountViewModel(runtime)
            page.toggleAccountPoolRelay(true).join()
            runtime.accountPoolManager.setHostServingAccount("host", "relay", "gemini")
            assertTrue(runtime.accountPoolManager.hostServingAccounts.value.isNotEmpty())
            page.updateRelayStrategy(AccountPoolRelayStrategy.STICKY_SESSION).join()
            assertTrue(runtime.accountPoolManager.hostServingAccounts.value.isEmpty())
            runtime.accountPoolManager.setHostServingAccount("host", "relay", "gemini")
            page.toggleAccountPoolRelay(false).join()
            assertTrue(runtime.accountPoolManager.hostServingAccounts.value.isEmpty())
        }
    }

    @Test
    fun fullRelaySaveReportsPersistenceFailure() = runBlocking {
        withRuntime { runtime ->
            val previous = runtime.configStore.currentConfig.accountPoolRelayConfig
            val file = (runtime.configStore as ConfigStore).configFile
            file.delete()
            file.mkdir()
            AccountViewModel(runtime).saveAccountPoolRelayConfig(previous.copy(enabled = !previous.enabled)).join()
            assertEquals(previous, runtime.configStore.currentConfig.accountPoolRelayConfig)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        }
    }

    @Test
    fun accountModelTabMaintainsSelectionAndUpdatesSortMode() = runBlocking {
        withRuntime { runtime ->
            val page = AccountViewModel(runtime)
            // 初始默认为 GEMINI，排序默认为 DEFAULT
            assertEquals(AccountModelTab.GEMINI, page.selectedModelTab.value)
            assertEquals(AccountsSortMode.DEFAULT, page.sortMode.value)

            // 切换到 CLAUDE，模型 Tab 保持，且联动将默认排序更新为 CLAUDE_PRIORITY
            page.selectModelTab(AccountModelTab.CLAUDE)
            assertEquals(AccountModelTab.CLAUDE, page.selectedModelTab.value)
            assertEquals(AccountsSortMode.CLAUDE_PRIORITY, page.sortMode.value)

            // 模拟离开账号页切换到其他 Tab 再切回：读取同一 ViewModel 实例的状态依然保持在 CLAUDE
            assertEquals(AccountModelTab.CLAUDE, page.selectedModelTab.value)

            // 切换回 GEMINI，联动将排序更新回 DEFAULT
            page.selectModelTab(AccountModelTab.GEMINI)
            assertEquals(AccountModelTab.GEMINI, page.selectedModelTab.value)
            assertEquals(AccountsSortMode.DEFAULT, page.sortMode.value)
        }
    }
}
