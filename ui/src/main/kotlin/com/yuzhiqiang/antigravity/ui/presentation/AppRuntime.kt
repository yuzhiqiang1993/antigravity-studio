package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.contracts.app.models.ModelService
import com.yuzhiqiang.antigravity.contracts.app.update.UpdateService
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService
import com.yuzhiqiang.antigravity.services.usage.UsageRuntime
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.contracts.app.account.HostAccountService
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.services.quota.AccountQuotaRuntime
import com.yuzhiqiang.antigravity.services.events.HostEvent
import com.yuzhiqiang.antigravity.services.events.HostEventHub
import com.yuzhiqiang.antigravity.services.events.HostFileWatcher
import com.yuzhiqiang.antigravity.services.events.HostProcessWatcher
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionIntent
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionDelegate
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*

/** 应用运行期间唯一的领域状态与后台任务持有者，页面只借用，不负责关闭。 */
class AppRuntime(
    val configStore: ConfigStore,
    val accountStore: AccountStore,
    val googleAuthService: GoogleAuthService,
    val accountPoolManager: AccountPoolManager,
    val proxyServer: LocalProxyServer,
    val quotaPoller: QuotaPoller,
    val accountQuotaRuntime: AccountQuotaRuntime,
    val hostAccountService: HostAccountService,
    val usageService: UsageService,
    val usageRuntime: UsageRuntime,
    val sessionService: SessionService,
    private val startSessionRefresh: () -> Unit,
    val activityRepository: com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository,
    val activityService: com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService,
    val updateService: UpdateService,
    val modelService: ModelService,
    val hostService: HostService,
    val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
) : AutoCloseable {

    private var started = false
    private var closed = false
    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings
    val config = configStore.configState
    val actualProxyPort = proxyServer.actualPort

    val hotSwitchCoordinator = HotSwitchCoordinator(
        accountStore = accountStore,
        customHostPathsProvider = { configStore.currentConfig.customHostPaths },
        proxyPortProvider = { actualProxyPort.value },
        googleAuthService = googleAuthService
    )
    val tokenRenewalManager = TokenRenewalManager(accountStore, googleAuthService, scope)

    val activityDelegate = ActivityDelegate(scope, activityService)
    val updateDelegate = UpdateDelegate(scope, updateService)

    val appCliActiveEmail: StateFlow<String?> get() = hostAccountService.appCliActiveEmail

    // App 与 CLI 共用同一运行态账号来源，保留现有公开访问入口。
    val appActiveEmail: StateFlow<String?> get() = appCliActiveEmail
    val cliActiveEmail: StateFlow<String?> get() = appCliActiveEmail

    val ideActiveEmail: StateFlow<String?> get() = hostAccountService.ideActiveEmail

    private val _isAccountSwitching = MutableStateFlow(false)
    val isAccountSwitching: StateFlow<Boolean> = _isAccountSwitching.asStateFlow()


    val claudeScreeningService by lazy {
        com.yuzhiqiang.antigravity.services.account.ClaudeScreeningService(accountStore, googleAuthService)
    }

    private val _isOAuthAuthorizing = MutableStateFlow(false)

    val isOAuthAuthorizing: StateFlow<Boolean> = _isOAuthAuthorizing.asStateFlow()


    private val _oauthAuthUrl = MutableStateFlow<String?>(null)
    val oauthAuthUrl: StateFlow<String?> = _oauthAuthUrl.asStateFlow()


    val providerModelDelegate = ProviderModelDelegate(
        scope = scope,
        service = modelService
    )

    val hostDelegate = HostLifecycleDelegate(
        scope = scope,
        service = hostService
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


    val accountDelegate = AccountDelegate(
        scope = scope,
        configStore = configStore,
        accountStore = accountStore,
        googleAuthService = googleAuthService,
        hotSwitchCoordinator = hotSwitchCoordinator,
        tokenRenewalManager = tokenRenewalManager,
        quotaPoller = quotaPoller,
        hostAccountService = hostAccountService,
        isAccountSwitchingFlow = _isAccountSwitching,
        isOAuthAuthorizingFlow = _isOAuthAuthorizing,
        oauthAuthUrlFlow = _oauthAuthUrl,
        onRefreshHostStatus = { hostDelegate.refreshHostStatus(actualProxyPort.value) },
        onFetchOfficialModels = providerModelDelegate::fetchOfficialModels,
        activeAccountsProvider = accountQuotaRuntime::currentActiveAccounts
    )

    val sessionDelegate = SessionDelegate(
        scope = scope,
        sessionService = sessionService,
        dispatchers = DefaultAppDispatchers()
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
                configureNetwork = { PlatformNetworkConfig.applyOutboundProxy(configStore.currentConfig.outboundProxy) },
                startWatchers = ::startSystemWatchers,
                syncAccounts = {
                    accountDelegate.syncHostAccounts().join()
                    accountDelegate.startHostAccountDetectionLoop()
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
        HostFileWatcher.start()
        HostProcessWatcher.start()
        scope.launch(Dispatchers.IO) {
            HostEventHub.events.collect { event ->
                when (event) {
                    is HostEvent.FileModified -> accountDelegate.syncHostAccounts()
                    is HostEvent.ProcessExited -> hostDelegate.refreshHostStatus(actualProxyPort.value)
                }
            }
        }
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
        tokenRenewalManager.stop()
        scope.cancel()
    }
}
