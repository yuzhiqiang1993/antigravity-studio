package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.services.events.HostEvent
import com.yuzhiqiang.antigravity.services.events.HostEventHub
import com.yuzhiqiang.antigravity.services.events.HostFileWatcher
import com.yuzhiqiang.antigravity.services.events.HostProcessWatcher
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionIntent
import com.yuzhiqiang.antigravity.session.domain.repository.SessionRepository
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
    val quotaFetchService: QuotaFetchService,
    val usageRepository: UsageRepository,
    val sessionRepository: SessionRepository,
    val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate),
    val activityRepository: com.yuzhiqiang.antigravity.data.activity.ActivityRepository = com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository(scope)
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
    val quotaPoller = QuotaPoller(quotaFetchService, scope, configStore.configFile.parentFile) { snapshot ->
        val acc = accountStore.currentAccounts().firstOrNull { it.id == snapshot.accountId }
        if (acc != null && acc.profile.tier != snapshot.tier && snapshot.tier != com.yuzhiqiang.antigravity.domain.model.account.AccountTier.FREE) {
            val updated = acc.copy(profile = acc.profile.copy(tier = snapshot.tier))
            scope.launch(kotlinx.coroutines.Dispatchers.IO) {
                accountStore.upsertAccount(updated)
            }
        }
    }

    val activityDelegate = ActivityDelegate(scope, configStore, activityRepository)
    val updateDelegate = UpdateDelegate(scope, configStore)
    private val _appCliActiveEmail = MutableStateFlow<String?>(null)
    val appCliActiveEmail: StateFlow<String?> = _appCliActiveEmail.asStateFlow()

    // App 与 CLI 共用同一运行态账号来源，保留现有公开访问入口。
    val appActiveEmail: StateFlow<String?> get() = appCliActiveEmail
    val cliActiveEmail: StateFlow<String?> get() = appCliActiveEmail

    private val _ideActiveEmail = MutableStateFlow<String?>(null)
    val ideActiveEmail: StateFlow<String?> = _ideActiveEmail.asStateFlow()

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
        configStore = configStore,
        accountStore = accountStore,
        googleAuthService = googleAuthService,
        configFlow = config
    )

    val hostDelegate = HostLifecycleDelegate(
        scope = scope,
        configStore = configStore,
        proxyServer = proxyServer
    )

    val isIdeHostActive: StateFlow<Boolean> = hostDelegate.ideDetailedStatus.map { it.isProxyActive }.stateIn(scope, SharingStarted.Eagerly, false)
    val isIdeRunning: StateFlow<Boolean> = hostDelegate.ideDetailedStatus.map { it.isRunning }.stateIn(scope, SharingStarted.Eagerly, false)
    val isIdeInstalled: StateFlow<Boolean> = hostDelegate.ideDetailedStatus.map { it.isInstalled }.stateIn(scope, SharingStarted.Eagerly, false)
    val isAppHostActive: StateFlow<Boolean> = hostDelegate.appDetailedStatus.map { it.isProxyActive }.stateIn(scope, SharingStarted.Eagerly, false)
    val isAppRunning: StateFlow<Boolean> = hostDelegate.appDetailedStatus.map { it.isRunning }.stateIn(scope, SharingStarted.Eagerly, false)
    val isAppInstalled: StateFlow<Boolean> = hostDelegate.appDetailedStatus.map { it.isInstalled }.stateIn(scope, SharingStarted.Eagerly, false)
    val isCliInstalled: StateFlow<Boolean> = hostDelegate.cliDetailedStatus.map { it.isInstalled }.stateIn(scope, SharingStarted.Eagerly, false)
    val isCliHostActive: StateFlow<Boolean> = hostDelegate.cliDetailedStatus.map { it.isProxyActive }.stateIn(scope, SharingStarted.Eagerly, false)
    val isExtensionInstalled: StateFlow<Boolean> = hostDelegate.extensionDetailedStatus.map { it.isInstalled }.stateIn(scope, SharingStarted.Eagerly, false)
    val isExtensionHostActive: StateFlow<Boolean> = hostDelegate.extensionDetailedStatus.map { it.isProxyActive }.stateIn(scope, SharingStarted.Eagerly, false)
    val isExtensionRunning: StateFlow<Boolean> = hostDelegate.extensionDetailedStatus.map { it.isRunning }.stateIn(scope, SharingStarted.Eagerly, false)

    val usageDelegate by lazy {
        UsageDelegate(
            scope = scope,
            usageRepository = usageRepository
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
        appCliActiveEmailFlow = _appCliActiveEmail,
        ideActiveEmailFlow = _ideActiveEmail,
        isAccountSwitchingFlow = _isAccountSwitching,
        isOAuthAuthorizingFlow = _isOAuthAuthorizing,
        oauthAuthUrlFlow = _oauthAuthUrl,
        onRefreshHostStatus = { hostDelegate.refreshHostStatus(actualProxyPort.value) },
        onFetchOfficialModels = providerModelDelegate::fetchOfficialModels,
        servingAccountIdsProvider = {
            val hostServing = accountPoolManager.hostServingAccounts.value.values.toSet()
            val sessionServing = accountPoolManager.sessionServingAccounts.value.values.toSet()
            val activeServing = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder.activeServingAccountIds.value
            hostServing + sessionServing + activeServing
        },
        backupAccountsProvider = { accountPoolManager.getTopRelayBackupAccounts(modelId = "gemini") }
    )

    val sessionDelegate = SessionDelegate(
        scope = scope,
        sessionRepository = sessionRepository,
        dispatchers = DefaultAppDispatchers()
    )
    init {
        accountPoolManager.quotasProvider = { quotaPoller.quotaSnapshots.value }
        accountPoolManager.activeHostAccountsProvider = { accountDelegate.currentHostActiveAccounts() }
        accountPoolManager.ideActiveEmailProvider = { _ideActiveEmail.value }
        accountPoolManager.appCliActiveEmailProvider = { _appCliActiveEmail.value }
    }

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
                startQuotaPolling = {
                    quotaPoller.start(
                        accountsProvider = { accountStore.currentAccounts() },
                        activeAccountsProvider = { accountDelegate.currentActiveAccounts() },
                        configProvider = { configStore.currentConfig }
                    )
                },
                startProxy = { proxyServer.start(configStore.currentConfig.proxyPort).getOrThrow() },
                refreshHostStatus = { hostDelegate.refreshHostStatus(actualProxyPort.value) },
                fetchOfficialModels = { providerModelDelegate.fetchOfficialModels().join() },
                warmUsage = {
                    configStore.currentConfig.customPricingPath?.takeIf { it.isNotBlank() }?.let {
                        usageRepository.pricingService.setCustomPricingSource(it)
                    }
                    usageDelegate.recompute()
                    usageDelegate.startInitialRefresh()
                },
                refreshSessions = { sessionDelegate.onIntent(SessionIntent.Refresh()) }
            ),
            onCheckForUpdates = onCheckForUpdates,
            onShowOnboarding = onShowOnboarding,
            activityRepository = activityRepository
        )
        scope.launch {
            accountPoolManager.relayEvents.collect { event ->
                // 静默透明容灾：发生切号或接力时，前台不弹出侵入式警告横幅打扰用户，仅立即对新备用号与活跃账号刷新一次配额
                quotaPoller.refreshActiveAccountsNow()
            }
        }
        // 监听配额变化：当主账号有额度或恢复额度时，及时解除接力并将状态调整为待命中
        scope.launch {
            quotaPoller.quotaSnapshots.collect {
                accountPoolManager.checkAndRestoreHostRelay()
            }
        }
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
        scope.launch(Dispatchers.IO) {
            OfficialCatalogProbe.officialModelsFlow.collect { models ->
                if (models.isNotEmpty()) providerModelDelegate.updateOfficialModels(models)
            }
        }
    }

    data class HostPathDialogState(
        val hostKey: String,
        val hostTitle: String,
        val currentPath: String
    )

    private val _hostPathDialogState = MutableStateFlow<HostPathDialogState?>(null)
    val hostPathDialogState: StateFlow<HostPathDialogState?> = _hostPathDialogState.asStateFlow()

    fun openHostPathDialog(hostKey: String, hostTitle: String) {
        val currentPath = configStore.currentConfig.customHostPaths[hostKey].orEmpty()
        _hostPathDialogState.value = HostPathDialogState(hostKey, hostTitle, currentPath)
    }

    fun closeHostPathDialog() {
        _hostPathDialogState.value = null
    }

    fun saveCustomHostPath(hostKey: String, path: String?) = saveSetting {
        val cleanPath = path?.trim()?.takeIf { it.isNotEmpty() }
        withContext(Dispatchers.IO) {
            configStore.updateConfig { current ->
                val updatedPaths = current.customHostPaths.toMutableMap()
                if (cleanPath != null) updatedPaths[hostKey] = cleanPath else updatedPaths.remove(hostKey)
                current.copy(customHostPaths = updatedPaths)
            }
        }
        hostDelegate.refreshHostStatus(actualProxyPort.value)
        UiEventBus.showNotice(if (cleanPath != null) s.hostPathSavedCustom else s.hostPathResetNotice, NoticeKind.SUCCESS)
        closeHostPathDialog()
    }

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
        quotaPoller.stop()
        scope.cancel()
    }
}
