package com.yuzhiqiang.antigravity.studio

import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.contracts.app.account.AccountAuthenticationService
import com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository
import com.yuzhiqiang.antigravity.contracts.app.account.AccountSwitchService
import com.yuzhiqiang.antigravity.contracts.app.account.ClaudeScreening
import com.yuzhiqiang.antigravity.contracts.app.account.HostAccountService
import com.yuzhiqiang.antigravity.contracts.app.account.TokenRenewalService
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.contracts.app.models.ModelService
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.quota.AccountQuotaRuntime
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.services.usage.UsageRuntime
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionDelegate
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionIntent
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.presentation.AccountDelegate
import com.yuzhiqiang.antigravity.ui.presentation.AccountViewModel
import com.yuzhiqiang.antigravity.ui.presentation.ActivityDelegate
import com.yuzhiqiang.antigravity.ui.presentation.AppBootstrapper
import com.yuzhiqiang.antigravity.ui.presentation.AppShellViewModel
import com.yuzhiqiang.antigravity.ui.presentation.BootstrapActions
import com.yuzhiqiang.antigravity.ui.presentation.HostLifecycleDelegate
import com.yuzhiqiang.antigravity.ui.presentation.ProviderModelDelegate
import com.yuzhiqiang.antigravity.ui.presentation.SettingCommandRunner
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.presentation.UpdateDelegate
import com.yuzhiqiang.antigravity.ui.presentation.UsageDelegate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.delay
import kotlin.time.Duration.Companion.milliseconds

/** 应用运行期间唯一的领域状态与后台任务持有者，页面只借用，不负责关闭。 */
class AppRuntime(
    val platform: DesktopPlatform,
    val configStore: ConfigRepository,
    val accountStore: AccountRepository,
    val authenticationService: AccountAuthenticationService,
    val hotSwitchCoordinator: AccountSwitchService,
    val tokenRenewalManager: TokenRenewalService,
    val accountPoolManager: AccountPoolManager,
    val proxyServer: LocalProxyServer,
    val quotaPoller: QuotaPoller,
    val accountQuotaRuntime: AccountQuotaRuntime,
    val hostAccountService: HostAccountService,
    val hostObservationService: HostObservationService,
    val claudeScreeningService: ClaudeScreening,
    val accountWakeService: com.yuzhiqiang.antigravity.contracts.app.account.AccountWakeServiceContract? = null,
    val usageService: UsageService,
    val usageRuntime: UsageRuntime,
    val sessionService: SessionService,
    private val startSessionRefresh: () -> Unit,
    private val configureNetwork: () -> Unit,
    val activityRepository: ActivityRepository,
    val activityService: ActivityService,
    val updateService: com.yuzhiqiang.antigravity.contracts.app.update.UpdateService,
    val modelService: ModelService,
    val hostService: HostService,
    val parentSessionQuery: com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery? = null,
    val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
) : AutoCloseable {

    private var started = false
    private var closed = false
    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings
    val config = configStore.configState
    val actualProxyPort = proxyServer.actualPort

    val activityDelegate = ActivityDelegate(scope, activityService)
    val updateDelegate = UpdateDelegate(scope, updateService, platform)

    val appCliActiveEmail: StateFlow<String?> get() = hostAccountService.appCliActiveEmail

    // App 与 CLI 共用同一运行态账号来源，保留现有公开访问入口。
    val appActiveEmail: StateFlow<String?> get() = appCliActiveEmail
    val cliActiveEmail: StateFlow<String?> get() = appCliActiveEmail

    val ideActiveEmail: StateFlow<String?> get() = hostAccountService.ideActiveEmail

    private val _isAccountSwitching = MutableStateFlow(false)
    val isAccountSwitching: StateFlow<Boolean> = _isAccountSwitching.asStateFlow()

    val isOAuthAuthorizing get() = authenticationService.isAuthorizing
    val oauthAuthUrl get() = authenticationService.authUrl

    val providerModelDelegate = ProviderModelDelegate(
        scope = scope,
        service = modelService
    )

    val hostDelegate = HostLifecycleDelegate(
        scope = scope,
        service = hostService,
        platform = platform,
        observationService = hostObservationService
    )

    val isIdeHostActive: StateFlow<Boolean> = hostDelegate.isIdeHostActive
    val isIdeRunning: StateFlow<Boolean> = hostDelegate.isIdeRunning
    val isIdeInstalled: StateFlow<Boolean> = hostDelegate.isIdeInstalled
    val isAppHostActive: StateFlow<Boolean> = hostDelegate.isAppHostActive
    val isAppRunning: StateFlow<Boolean> = hostDelegate.isAppRunning
    val isAppInstalled: StateFlow<Boolean> = hostDelegate.isAppInstalled
    val isCliInstalled: StateFlow<Boolean> = hostDelegate.isCliInstalled
    val isCliHostActive: StateFlow<Boolean> = hostDelegate.isCliHostActive
    val isExtensionInstalled: StateFlow<Boolean> = hostDelegate.isExtensionInstalled
    val isExtensionHostActive: StateFlow<Boolean> = hostDelegate.isExtensionHostActive
    val isExtensionRunning: StateFlow<Boolean> = hostDelegate.isExtensionRunning

    val usageDelegate by lazy {
        UsageDelegate(
            scope = scope,
            usageService = usageService
        )
    }

    val routeTopologyCoordinator by lazy {
        com.yuzhiqiang.antigravity.services.routing.RouteTopologyCoordinator(
            activityRepository = activityRepository,
            hostService = hostService,
            configRepository = configStore,
            quotaService = quotaPoller,
            hostObservationService = hostObservationService,
            parentSessionQuery = parentSessionQuery,
            sampleIntervalMs = 100L,
            sharingStarted = kotlinx.coroutines.flow.SharingStarted.WhileSubscribed(stopTimeoutMillis = 5000L),
            externalScope = scope
        )
    }

    val accountDelegate = AccountDelegate(
        platform = platform,
        scope = scope,
        configStore = configStore,
        accountStore = accountStore,
        authenticationService = authenticationService,
        hotSwitchCoordinator = hotSwitchCoordinator,
        tokenRenewalManager = tokenRenewalManager,
        quotaService = quotaPoller,
        hostAccountService = hostAccountService,
        hostObservationService = hostObservationService,
        _isAccountSwitchingFlow = _isAccountSwitching,
        onRefreshHostStatus = { hostDelegate.refreshHostStatus(actualProxyPort.value) },
        onFetchOfficialModels = providerModelDelegate::fetchOfficialModels,
        activeAccountsProvider = accountQuotaRuntime::currentActiveAccounts
    )

    val sessionDelegate = SessionDelegate(
        platform = platform,
        scope = scope,
        sessionService = sessionService,
        dispatchers = DefaultAppDispatchers()
    )

    fun createAppShellViewModel(): AppShellViewModel = AppShellViewModel(
        platform = platform,
        configStore = configStore,
        hostService = hostService,
        hostLifecycleDelegate = hostDelegate,
        updateDelegate = updateDelegate,
        sessionDelegate = sessionDelegate,
        accountDelegate = accountDelegate,
        proxyPortProvider = { actualProxyPort.value },
        onStart = ::start
    )

    fun createAccountViewModel(testProxy: suspend (com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig) -> com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult): AccountViewModel = AccountViewModel(
        configStore = configStore,
        accountStore = accountStore,
        authenticationService = authenticationService,
        accountPoolService = accountPoolManager,
        hotSwitchCoordinator = hotSwitchCoordinator,
        tokenRenewalManager = tokenRenewalManager,
        quotaService = quotaPoller,
        accountDelegate = accountDelegate,
        sessionRepository = sessionService,
        claudeScreeningService = claudeScreeningService,
        accountWakeService = accountWakeService,
        testProxy = testProxy,
        saveRelayConfig = ::saveRelayConfig
    )

    @Synchronized
    fun start(onCheckForUpdates: suspend () -> Unit, onShowOnboarding: () -> Unit) {
        if (started || closed) return
        started = true
        val bootstrapper = AppBootstrapper(
            scope = scope,
            configStore = configStore,
            accountStore = accountStore,
            actions = BootstrapActions(
                configureNetwork = configureNetwork,
                startWatchers = ::startSystemWatchers,
                syncAccounts = {
                    accountDelegate.syncHostAccounts().join()
                    hostObservationService.startPolling()
                },
                startTokenRenewal = { tokenRenewalManager.start() },
                startQuotaPolling = accountQuotaRuntime::start,
                startProxy = { proxyServer.start(configStore.currentConfig.proxyPort).getOrThrow() },
                refreshHostStatus = { hostDelegate.refreshHostStatus(actualProxyPort.value) },
                fetchOfficialModels = { providerModelDelegate.fetchOfficialModels().join() },
                warmUsage = usageRuntime::start,
                refreshSessions = {
                    startSessionRefresh()
                    sessionDelegate.onIntent(SessionIntent.Refresh())
                }
            ),
            onCheckForUpdates = onCheckForUpdates,
            onShowOnboarding = onShowOnboarding,
            activityRepository = activityRepository
        )
        bootstrapper.bootstrap()
    }

    private fun startSystemWatchers() {
        var lastHandledRevision = 0L
        var isRefreshing = false
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            hostObservationService.statusRefreshRevision.collect { revision ->
                if (revision <= 0L || revision <= lastHandledRevision) return@collect
                if (isRefreshing) return@collect
                isRefreshing = true
                try {
                    hostDelegate.refreshHostStatus(actualProxyPort.value).join()
                    // 记录执行完成后的最新 revision，杜绝 refreshHostStatus 内部自增再次引起自激回环
                    lastHandledRevision = hostObservationService.statusRefreshRevision.value
                } finally {
                    delay(2000.milliseconds) // 2秒静默防抖窗口
                    isRefreshing = false
                }
            }
        }
        hostObservationService.startWatching()
    }

    val hostPathDialogState get() = hostDelegate.hostPathDialogState
    fun openHostPathDialog(hostKey: String, hostTitle: String) = hostDelegate.openHostPathDialog(hostKey, hostTitle)
    fun closeHostPathDialog() = hostDelegate.closeHostPathDialog()
    fun saveCustomHostPath(hostKey: String, path: String?) = hostDelegate.saveCustomHostPath(hostKey, path)

    private val settingCommands = SettingCommandRunner(scope) { error ->
        UiEventBus.showNotice(error.message ?: s.commonUnknown, NoticeKind.ERROR)
    }

    /** 从 UI 顺序提交设置；锁覆盖保存及后续动作，失败不提前反馈成功。 */
    fun saveSetting(action: suspend () -> Unit): Job = settingCommands.submit(action)

    fun saveRelayConfig(transform: (AccountPoolRelayConfig) -> AccountPoolRelayConfig): Job = saveSetting {
        var wasEnabled = false
        var enabled = false
        withContext(Dispatchers.IO) {
            configStore.updateConfig { current ->
                wasEnabled = current.accountPoolRelayConfig.enabled
                val next = transform(current.accountPoolRelayConfig)
                enabled = next.enabled
                current.copy(accountPoolRelayConfig = next)
            }
            accountPoolManager.checkAndRestoreHostRelay()
        }
        val notice = when {
            wasEnabled && !enabled -> s.accountsRelayDisabledNotice
            !wasEnabled && enabled -> s.accountsRelayEnabledNotice
            else -> s.accountsRelayConfigSaved
        }
        UiEventBus.showNotice(notice, NoticeKind.SUCCESS)
    }

    /** 退出必须等切号事务的 NonCancellable 回滚结束；调用方不得阻塞 UI 线程。 */
    suspend fun closeAndJoin() {
        close()
        scope.coroutineContext[Job]?.join()
    }

    @Synchronized
    override fun close() {
        if (closed) return
        closed = true
        scope.cancel()
    }
}
