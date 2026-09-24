package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.doctor.engine.DoctorEngine
import com.yuzhiqiang.antigravity.doctor.model.DoctorFixAction
import com.yuzhiqiang.antigravity.doctor.model.DoctorReport
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.network.ConnectionTester
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.components.NoticeState
import com.yuzhiqiang.antigravity.update.model.ReleaseInfo
import com.yuzhiqiang.antigravity.session.domain.repository.SessionRepository
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionIntent
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionUiState
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext


import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager

class AppViewModel(
    val configStore: ConfigStore,
    val accountStore: AccountStore,
    val googleAuthService: GoogleAuthService,
    val accountPoolManager: AccountPoolManager,
    val proxyServer: LocalProxyServer,
    val doctorEngine: DoctorEngine,
    val quotaFetchService: QuotaFetchService,
    val usageRepository: UsageRepository,
    val sessionRepository: SessionRepository,
    val runtime: AppRuntime
) : ViewModel() {


    val hotSwitchCoordinator = runtime.hotSwitchCoordinator
    val tokenRenewalManager = runtime.tokenRenewalManager
    val quotaPoller = runtime.quotaPoller

    val config: StateFlow<AppConfig> = configStore.configState
    val configLoadError: StateFlow<String?> = configStore.loadError
    val isProxyRunning: StateFlow<Boolean> = proxyServer.isRunning
    val actualProxyPort: StateFlow<Int> = proxyServer.actualPort

    val activityDelegate = runtime.activityDelegate

    val activityCurrentPage get() = activityDelegate.currentPage
    val activityPageSize get() = activityDelegate.pageSize
    val activityTotalCount get() = activityDelegate.totalCount
    val activityLogs get() = activityDelegate.activityLogs
    val proxySummaryMetrics get() = activityDelegate.proxySummaryMetrics
    val isPrivacyMode get() = activityDelegate.isPrivacyMode

    val accounts: StateFlow<List<AccountInfo>> = accountStore.accountsState
    val activeAccount: StateFlow<AccountInfo?> = accountStore.activeAccountState

    val appCliActiveEmail = runtime.appCliActiveEmail
    val appActiveEmail get() = appCliActiveEmail
    val cliActiveEmail get() = appCliActiveEmail
    val ideActiveEmail = runtime.ideActiveEmail

    val cliActiveAccount: StateFlow<AccountInfo?> = accountStore.activeAccountState
    val ideActiveAccount: StateFlow<AccountInfo?> = hotSwitchCoordinator.ideActiveAccount
    val isAccountSwitching = runtime.isAccountSwitching

    val accountQuotas: StateFlow<Map<String, AccountQuotaSnapshot>> get() = quotaPoller.quotaSnapshots
    val isRefreshingQuotas: StateFlow<Boolean> get() = quotaPoller.isRefreshing
    val refreshingAccountIds: StateFlow<Set<String>> get() = quotaPoller.refreshingAccountIds

    val claudeScreeningService get() = runtime.claudeScreeningService
    val isOAuthAuthorizing = runtime.isOAuthAuthorizing
    val oauthAuthUrl = runtime.oauthAuthUrl

    private val _currentTab = MutableStateFlow(NavTab.OVERVIEW)
    val currentTab: StateFlow<NavTab> = _currentTab.asStateFlow()

    private val _networkSettingsRequest = MutableStateFlow(0L)
    val networkSettingsRequest: StateFlow<Long> = _networkSettingsRequest.asStateFlow()

    private val _isTestingOutboundProxy = MutableStateFlow(false)
    val isTestingOutboundProxy: StateFlow<Boolean> = _isTestingOutboundProxy.asStateFlow()

    private val _outboundProxyTestResult = MutableStateFlow<ConnectionTester.OutboundProxyTestResult?>(null)
    val outboundProxyTestResult: StateFlow<ConnectionTester.OutboundProxyTestResult?> =
        _outboundProxyTestResult.asStateFlow()
    private var outboundProxyTestJob: Job? = null

    private val _openProviderEditorRequest = MutableStateFlow(false)
    val openProviderEditorRequest: StateFlow<Boolean> = _openProviderEditorRequest.asStateFlow()

    private val _doctorReport = MutableStateFlow<DoctorReport?>(null)
    val doctorReport: StateFlow<DoctorReport?> = _doctorReport.asStateFlow()

    private val _isDoctorRunning = MutableStateFlow(false)
    val isDoctorRunning: StateFlow<Boolean> = _isDoctorRunning.asStateFlow()

    private val _showDoctorDialog = MutableStateFlow(false)
    val showDoctorDialog: StateFlow<Boolean> = _showDoctorDialog.asStateFlow()

    val notice: StateFlow<NoticeState?> get() = UiEventBus.notice
    val confirmDialog: StateFlow<UiEventBus.ConfirmDialogState?> get() = UiEventBus.confirmDialog


    private val providerModelDelegate = runtime.providerModelDelegate

    val officialModels: StateFlow<List<OfficialCatalogModel>> get() = providerModelDelegate.officialModels
    val isFetchingOfficialModels: StateFlow<Boolean> get() = providerModelDelegate.isFetchingOfficialModels
    val officialModelsError: StateFlow<String?> get() = providerModelDelegate.officialModelsError
    val modelTestStatuses: StateFlow<Map<String, ModelTestStatus>> get() = providerModelDelegate.modelTestStatuses
    val providerTestingIds: StateFlow<Set<String>> get() = providerModelDelegate.providerTestingIds

    val hostDelegate = runtime.hostDelegate

    val ideDetailedStatus: StateFlow<com.yuzhiqiang.antigravity.host.model.HostDetailedStatus> get() = hostDelegate.ideDetailedStatus
    val appDetailedStatus: StateFlow<com.yuzhiqiang.antigravity.host.model.HostDetailedStatus> get() = hostDelegate.appDetailedStatus
    val cliDetailedStatus: StateFlow<com.yuzhiqiang.antigravity.host.model.HostDetailedStatus> get() = hostDelegate.cliDetailedStatus
    val extensionDetailedStatus: StateFlow<com.yuzhiqiang.antigravity.host.model.HostDetailedStatus> get() = hostDelegate.extensionDetailedStatus
    val ideHostError: StateFlow<String?> get() = hostDelegate.ideHostError

    val isIdeHostActive: StateFlow<Boolean> = runtime.isIdeHostActive
    val isIdeRunning: StateFlow<Boolean> = runtime.isIdeRunning
    val isIdeInstalled: StateFlow<Boolean> = runtime.isIdeInstalled

    val isAppHostActive: StateFlow<Boolean> = runtime.isAppHostActive
    val isAppRunning: StateFlow<Boolean> = runtime.isAppRunning
    val isAppInstalled: StateFlow<Boolean> = runtime.isAppInstalled

    val isCliInstalled: StateFlow<Boolean> = runtime.isCliInstalled
    val isCliHostActive: StateFlow<Boolean> = runtime.isCliHostActive

    val isExtensionInstalled: StateFlow<Boolean> = runtime.isExtensionInstalled
    val isExtensionHostActive: StateFlow<Boolean> = runtime.isExtensionHostActive
    val isExtensionRunning: StateFlow<Boolean> = runtime.isExtensionRunning
    val isInitialHostDetecting: StateFlow<Boolean> = hostDelegate.isInitialDetecting
    val operatingHostKeys: StateFlow<Set<String>> = hostDelegate.operatingHostKeys
    val refreshingHostKeys: StateFlow<Set<String>> = hostDelegate.refreshingHostKeys
    private val _isSidebarCollapsed = MutableStateFlow(false)
    val isSidebarCollapsed: StateFlow<Boolean> = _isSidebarCollapsed.asStateFlow()
    fun toggleSidebar() {
        _isSidebarCollapsed.value = !_isSidebarCollapsed.value
    }

    fun expandSidebar() {
        _isSidebarCollapsed.value = false
    }

    fun collapseSidebar() {
        _isSidebarCollapsed.value = true
    }

    val updateDelegate = UpdateDelegate(
        scope = viewModelScope,
        configStore = configStore
    )

    val updateState get() = updateDelegate.updateState
    val showUpdateDialog get() = updateDelegate.showUpdateDialog
    val showUpdateRestrictedDialog get() = updateDelegate.showUpdateRestrictedDialog
    val updateRestrictedError get() = updateDelegate.updateRestrictedError
    val hasNewVersionBadge get() = updateDelegate.hasNewVersionBadge
    val activeRelease get() = updateDelegate.activeRelease
    val downloadState get() = updateDelegate.downloadState

    private val _showOnboardingDialog = MutableStateFlow(false)
    val showOnboardingDialog: StateFlow<Boolean> = _showOnboardingDialog.asStateFlow()

    fun openOnboardingDialog() {
        _showOnboardingDialog.value = true
    }

    fun completeOnboarding() {
        _showOnboardingDialog.value = false
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            configStore.updateConfig { current ->
                current.copy(hasCompletedOnboarding = true)
            }
        }
    }

    private val usageDelegate get() = runtime.usageDelegate

    fun updateCustomPricingPath(path: String?) {
        val trimmed = path?.trim()?.takeIf { it.isNotEmpty() }
        runtime.saveSetting {
            withContext(Dispatchers.IO) { configStore.updateConfig { it.copy(customPricingPath = trimmed) } }
            usageRepository.pricingService.setCustomPricingSource(trimmed)
            usageDelegate.recompute()
        }
    }

    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings

    private val doctorDelegate by lazy {
        DoctorDelegate(
            scope = viewModelScope,
            doctorEngine = doctorEngine,
            isDoctorRunningFlow = _isDoctorRunning,
            doctorReportFlow = _doctorReport,
            showDoctorDialogFlow = _showDoctorDialog,
            onOpenAddProvider = {
                selectTab(NavTab.MODELS)
                requestOpenProviderEditor()
            },
            onOpenNetworkSettings = {
                openNetworkSettings()
            },
            onRefreshHostStatus = ::refreshHostStatus
        )
    }

    private val accountDelegate = runtime.accountDelegate

    fun getTopRelayBackupAccounts(hostAccountId: String? = null): List<AccountInfo> =
        accountPoolManager.getTopRelayBackupAccounts(hostAccountId)

    private val sessionDelegate = runtime.sessionDelegate
    val sessionUiState: StateFlow<SessionUiState> get() = sessionDelegate.uiState
    fun onSessionIntent(intent: SessionIntent) = sessionDelegate.onIntent(intent)

    init {
        runtime.start(
            onCheckForUpdates = { checkForUpdates(isManual = false) },
            onShowOnboarding = { _showOnboardingDialog.value = true }
        )
    }

    fun currentHostActiveAccounts(): List<AccountInfo> = accountDelegate.currentHostActiveAccounts()

    val hostServingAccounts: StateFlow<Map<String, String>> = accountPoolManager.hostServingAccounts
    val sessionServingAccounts: StateFlow<Map<String, String>> = accountPoolManager.sessionServingAccounts

    val isAccountPoolRelayEnabled: Boolean
        get() = configStore.currentConfig.accountPoolRelayConfig.enabled


    fun saveAccountPoolRelayConfig(relayConfig: AccountPoolRelayConfig) = runtime.saveRelayConfig { relayConfig }

    fun toggleAccountPoolRelay(enabled: Boolean) = runtime.saveRelayConfig { it.copy(enabled = enabled) }

    /**
     * 重置代理层出口，切回宿主当前主账号
     */
    fun resetRelayToHostActive() {
        accountPoolManager.resetToHostActive()
        quotaPoller.refreshActiveAccountsNow()
        showNotice(s.accountsRelayAutomaticRestored, NoticeKind.INFO)
    }

    fun syncHostAccounts(): Job = accountDelegate.syncHostAccounts()

    private fun startHostAccountDetectionLoop() {
        accountDelegate.startHostAccountDetectionLoop()
    }

    /**
     * 窗口获得焦点时由 UI 层调用，立即刷新宿主账号与运行状态。
     */
    fun onWindowFocusGained() {
        accountDelegate.onWindowFocusGained()
    }


    fun fetchOfficialModels(): Job = providerModelDelegate.fetchOfficialModels()
 
    fun fetchOfficialClaudeModels(account: AccountInfo? = null): Job {
        return viewModelScope.launch(Dispatchers.IO) {
            val res = claudeScreeningService.fetchOfficialClaudeModels(account)
            if (res.isFailure) {
                val err = res.exceptionOrNull()?.message ?: s.commonFetchFailed
                showNotice(s.claudeModelFetchFailed(err), NoticeKind.ERROR)
            } else {
                val count = res.getOrDefault(emptyList()).size
                if (count > 0) {
                    showNotice(s.claudeModelSyncSuccess(count), NoticeKind.SUCCESS)
                } else {
                    showNotice(s.claudeModelSyncEmpty, NoticeKind.WARNING)
                }
            }
        }
    }

    fun startClaudeScreening(
        accounts: List<AccountInfo>,
        selectedModels: List<com.yuzhiqiang.antigravity.services.account.ClaudeModelOption>,
        rounds: Int
    ) {
        claudeScreeningService.startScreening(
            scope = viewModelScope,
            accounts = accounts,
            selectedModels = selectedModels,
            rounds = rounds,
            onComplete = { successCount, _ ->
                val msg = if (successCount > 0) {
                    s.claudeScreeningCompleteSuccess(successCount)
                } else {
                    s.claudeScreeningCompleteNone
                }
                showNotice(msg, if (successCount > 0) NoticeKind.SUCCESS else NoticeKind.WARNING)
            }
        )
    }

    fun stopClaudeScreening() {
        claudeScreeningService.stopScreening()
        showNotice(s.claudeScreeningStopped, NoticeKind.INFO)
    }

    fun selectTab(tab: NavTab) {
        _currentTab.value = tab
        if (tab == NavTab.SESSIONS && sessionUiState.value.sessions.isEmpty()) {
            sessionDelegate.onIntent(SessionIntent.Refresh())
        }
    }

    fun navigateToSession(sessionId: String) {
        selectTab(NavTab.SESSIONS)
        onSessionIntent(SessionIntent.SelectSession(sessionId))
    }

    fun openNetworkSettings() {
        _showDoctorDialog.value = false
        _currentTab.value = NavTab.SETTINGS
        _networkSettingsRequest.value += 1L
    }

    fun saveOutboundProxy(config: OutboundProxyConfig) {
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            try {
                configStore.updateConfig { current -> current.copy(outboundProxy = config) }
                PlatformNetworkConfig.applyOutboundProxy(configStore.currentConfig.outboundProxy)
                _outboundProxyTestResult.value = null
                showNotice(s.settingsOutboundProxySaved, NoticeKind.SUCCESS)
            } catch (error: Exception) {
                showNotice(
                    s.settingsOutboundProxySaveFailed(error.message ?: s.commonUnknown),
                    NoticeKind.ERROR
                )
            }
        }
    }

    fun testOutboundProxy(config: OutboundProxyConfig) {
        outboundProxyTestJob?.cancel()
        outboundProxyTestJob = viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            _isTestingOutboundProxy.value = true
            _outboundProxyTestResult.value = null
            try {
                _outboundProxyTestResult.value = ConnectionTester.testOutboundProxy(config)
            } finally {
                _isTestingOutboundProxy.value = false
            }
        }
    }

    fun clearOutboundProxyTestResult() {
        _outboundProxyTestResult.value = null
    }

    fun requestOpenProviderEditor() {
        _openProviderEditorRequest.value = true
    }

    fun consumeOpenProviderEditorRequest() {
        _openProviderEditorRequest.value = false
    }

    fun openDoctorDialog() = doctorDelegate.openDoctorDialog()
    fun closeDoctorDialog() = doctorDelegate.closeDoctorDialog()
    fun runDoctor() = doctorDelegate.runDoctor()
    suspend fun runDoctorAutoFix(action: DoctorFixAction) = doctorDelegate.runDoctorAutoFix(action)
    fun runDoctorAutoFixAsync(action: DoctorFixAction) = viewModelScope.launch { doctorDelegate.runDoctorAutoFix(action) }

    val hostVersionUpdates = hostDelegate.hostVersionUpdates
    fun refreshHostStatus(forceVersionCheck: Boolean = false) = hostDelegate.refreshHostStatus(actualProxyPort.value, forceVersionCheck)
    fun refreshHost(hostKey: String, forceVersionCheck: Boolean = true) = hostDelegate.refreshHost(hostKey, actualProxyPort.value, forceVersionCheck)

    fun showNotice(message: String, kind: NoticeKind = NoticeKind.SUCCESS) {
        UiEventBus.showNotice(message, kind)
    }

    fun dismissNotice() {
        UiEventBus.dismissNotice()
    }

    val hostPathDialogState get() = runtime.hostPathDialogState
    fun openHostPathDialog(hostKey: String, hostTitle: String) = runtime.openHostPathDialog(hostKey, hostTitle)
    fun closeHostPathDialog() = runtime.closeHostPathDialog()
    fun saveCustomHostPath(hostKey: String, path: String?) = runtime.saveCustomHostPath(hostKey, path)

    fun updateDefaultSwitchTarget(target: String) {
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            configStore.updateConfig { current ->
                current.copy(defaultSwitchTarget = target)
            }
        }
    }

    fun saveLastSwitchChoice(applyToIde: Boolean, applyToAppCli: Boolean) {
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            configStore.updateConfig { current ->
                current.copy(
                    defaultSwitchTarget = DefaultSwitchTarget.REMEMBER_LAST.value,
                    lastSwitchApplyToIde = applyToIde,
                    lastSwitchApplyToAppCli = applyToAppCli
                )
            }
        }
    }

    fun showConfirmDialog(state: UiEventBus.ConfirmDialogState) {
        UiEventBus.showConfirmDialog(state)
    }

    fun dismissConfirmDialog() {
        UiEventBus.dismissConfirmDialog()
    }

    fun startProxy() {
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            val result = proxyServer.start(configStore.currentConfig.proxyPort)
            refreshHostStatus()
            if (result.isSuccess) {
                showNotice(s.proxyStarted(result.getOrThrow()), NoticeKind.SUCCESS)
            } else {
                showNotice(s.proxyStartFailed(result.exceptionOrNull()?.message ?: s.commonUnknown), NoticeKind.ERROR)
            }
        }
    }

    fun stopProxy() {
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            proxyServer.stop()
            refreshHostStatus()
            showNotice(s.proxyStopped, NoticeKind.SUCCESS)
        }
    }


    private suspend fun restartProxyInternal(): Result<Int> {
        proxyServer.stop()
        return proxyServer.start(configStore.currentConfig.proxyPort)
    }

    fun forceResetHost(hostKey: String) = hostDelegate.requestForceResetHost(hostKey, actualProxyPort.value)


    fun updateLanguage(lang: AppLanguage) {
        I18nManager.currentLanguage = lang
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            configStore.updateConfig { it.copy(language = lang.code) }
        }
    }

    fun updateThemeMode(mode: String) {
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            configStore.updateConfig { it.copy(themeMode = mode) }
        }
    }

    fun updateThemePalette(palette: String) {
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            configStore.updateConfig { it.copy(themePalette = palette) }
        }
    }

    fun updateAiTitleModel(model: String) = runtime.saveSetting {
        withContext(Dispatchers.IO) { configStore.updateConfig { it.copy(aiTitleModel = model) } }
    }

    fun updateAiTitleCloudEnabled(enabled: Boolean) = runtime.saveSetting {
        withContext(Dispatchers.IO) { configStore.updateConfig { it.copy(aiTitleCloudEnabled = enabled) } }
    }

    fun updateProxyPort(port: Int) {
        if (port !in 1024..65535) {
            showNotice(s.settingsPortInvalid, NoticeKind.ERROR)
            return
        }
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            try {
                configStore.updateConfig { current -> current.copy(proxyPort = port) }
                val result = restartProxyInternal()
                refreshHostStatus()
                if (result.isSuccess) {
                    showNotice(s.settingsPortUpdated(result.getOrThrow()), NoticeKind.SUCCESS)
                } else {
                    showNotice(
                        s.settingsPortRestartFailed(result.exceptionOrNull()?.message ?: s.commonUnknown),
                        NoticeKind.ERROR
                    )
                }
            } catch (error: Exception) {
                showNotice(s.settingsPortUpdateFailed(error.message ?: s.commonUnknown), NoticeKind.ERROR)
            }
        }
    }

    fun checkForUpdates(isManual: Boolean = true) = updateDelegate.checkForUpdates(isManual)

    fun dismissUpdateDialog() = updateDelegate.dismissUpdateDialog()

    fun dismissUpdateRestrictedDialog() = updateDelegate.dismissUpdateRestrictedDialog()

    fun openGithubRepo() =
        com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService.openBrowser(
            com.yuzhiqiang.antigravity.update.model.AppVersion.GITHUB_REPO_URL
        )

    fun openGithubReleases() =
        com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService.openBrowser(
            com.yuzhiqiang.antigravity.update.model.AppVersion.RELEASES_PAGE_URL
        )

    fun openUpdateDialog() = updateDelegate.openUpdateDialog()

    fun startDownloadUpdate(release: ReleaseInfo) = updateDelegate.startDownloadUpdate(release)

    fun cancelDownloadUpdate() = updateDelegate.cancelDownloadUpdate()

    fun installUpdate(artifact: com.yuzhiqiang.antigravity.update.engine.DownloadedUpdateArtifact) =
        updateDelegate.installUpdate(artifact)

    fun quitAppForInstallation() = updateDelegate.quitAppForInstallation()

    fun showDownloadedFileInFolder(file: java.io.File) = updateDelegate.showDownloadedFileInFolder(file)

    fun resetDownloadState() = updateDelegate.resetDownloadState()

    fun ignoreUpdateVersion(version: String) = updateDelegate.ignoreUpdateVersion(version)

    fun updateAutoCheckUpdate(enabled: Boolean) = updateDelegate.updateAutoCheckUpdate(enabled)

    fun updateIncludePrerelease(enabled: Boolean) = updateDelegate.updateIncludePrerelease(enabled)

    fun updateDeveloperMode(enabled: Boolean) = runtime.saveSetting {
        withContext(Dispatchers.IO) { configStore.updateConfig { it.copy(developerMode = enabled) } }
        showNotice(if (enabled) s.settingsDeveloperModeEnabled else s.settingsDeveloperModeDisabled, NoticeKind.INFO)
    }

    fun toggleDeveloperMode() {
        val current = configStore.currentConfig.developerMode
        updateDeveloperMode(!current)
    }

    fun updateCollectNonChatLogs(enabled: Boolean) = runtime.saveSetting {
        withContext(Dispatchers.IO) { configStore.updateConfig { it.copy(collectNonChatLogs = enabled) } }
    }

    fun updateActivityRetentionDays(days: Int) = runtime.saveSetting {
        val clamped = days.coerceIn(AppConfig.MIN_RETENTION_DAYS, AppConfig.MAX_RETENTION_DAYS)
        withContext(Dispatchers.IO) { configStore.updateConfig { it.copy(activityRetentionDays = clamped) } }
        viewModelScope.launch {
            com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager.pruneExpiredLogs(clamped)
        }
    }

    fun updateActivityPersistenceEnabled(enabled: Boolean) = runtime.saveSetting {
        withContext(Dispatchers.IO) { configStore.updateConfig { it.copy(activityPersistenceEnabled = enabled) } }
        if (enabled) withContext(Dispatchers.IO) {
            com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager.initialize(
                retentionDays = configStore.currentConfig.activityRetentionDays
            )
        }
    }

    fun clearActivityHistoryDatabase() {
        viewModelScope.launch {
            com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager.clearAll()
            showNotice(s.settingsActivityHistoryCleared, NoticeKind.SUCCESS)
        }
    }


    // --- 账号管理与 OAuth 交互方法 ---

    suspend fun shutdown() {
        withContext(Dispatchers.IO) {
            com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle.shutdown()
        }
    }


}

@androidx.compose.runtime.Immutable
data class ProxySummaryMetrics(
    val totalRequests: Int = 0,
    val successRateText: String = "100%",
    val avgLatencyText: String = "--"
)
