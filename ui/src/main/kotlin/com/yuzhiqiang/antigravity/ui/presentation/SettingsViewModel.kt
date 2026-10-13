package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.contracts.app.settings.SettingsService
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.domain.model.update.AppUpdateDownloadState
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import com.yuzhiqiang.antigravity.domain.model.update.UpdateState
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * 设置页专职 ViewModel。
 * 通过应用契约执行设置操作，负责交互状态、语言切换及结果提示。
 */
class SettingsViewModel(
    private val settingsService: SettingsService,
    val updateDelegate: UpdateDelegate,
    val notificationCenter: UiNotificationCenter? = null
) : ViewModel() {

    private val s get() = I18nManager.strings
    private val settingCommands = SettingCommandRunner(viewModelScope) { error ->
        showNotice(s.commonError + ": " + (error.message ?: s.commonUnknown), NoticeKind.ERROR)
    }

    private fun showNotice(message: String, kind: NoticeKind = NoticeKind.SUCCESS) {
        if (notificationCenter != null) {
            notificationCenter.showNotice(message, kind)
        } else {
            UiEventBus.showNotice(message, kind)
        }
    }

    val config: StateFlow<AppConfig> = settingsService.config
    val configLoadError: StateFlow<String?> = settingsService.configLoadError

    val configDirectoryPath: String get() = settingsService.configDirectoryPath

    val updateState: StateFlow<UpdateState> get() = updateDelegate.updateState
    val showUpdateDialog: StateFlow<Boolean> get() = updateDelegate.showUpdateDialog
    val showUpdateRestrictedDialog: StateFlow<Boolean> get() = updateDelegate.showUpdateRestrictedDialog
    val updateRestrictedError: StateFlow<String?> get() = updateDelegate.updateRestrictedError
    val hasNewVersionBadge: StateFlow<Boolean> get() = updateDelegate.hasNewVersionBadge
    val activeRelease: StateFlow<ReleaseInfo?> get() = updateDelegate.activeRelease
    val downloadState: StateFlow<AppUpdateDownloadState> get() = updateDelegate.downloadState

    private val _isTestingOutboundProxy = MutableStateFlow(false)
    val isTestingOutboundProxy: StateFlow<Boolean> = _isTestingOutboundProxy.asStateFlow()

    private val _outboundProxyTestResult = MutableStateFlow<OutboundProxyTestResult?>(null)
    val outboundProxyTestResult: StateFlow<OutboundProxyTestResult?> = _outboundProxyTestResult.asStateFlow()
    private var outboundProxyTestJob: Job? = null

    private val _databaseFileSizeFormatted = MutableStateFlow("0 B")
    val databaseFileSizeFormatted: StateFlow<String> = _databaseFileSizeFormatted.asStateFlow()

    private val _performanceSnapshot = MutableStateFlow(RuntimePerformanceTracker.currentSnapshot())
    val performanceSnapshot: StateFlow<RuntimePerformanceSnapshot> = _performanceSnapshot.asStateFlow()

    private val _memorySnapshot = MutableStateFlow(RuntimeMemoryTracker.currentSnapshot())
    val memorySnapshot: StateFlow<RuntimeMemorySnapshot> = _memorySnapshot.asStateFlow()

    private var perfMonitoringJob: Job? = null

    init {
        refreshDatabaseFileSize()
        refreshPerformanceSnapshot()
    }

    fun refreshDatabaseFileSize() {
        viewModelScope.launch(Dispatchers.IO) {
            val formatted = settingsService.getDatabaseFileSizeFormatted()
            _databaseFileSizeFormatted.value = formatted
        }
    }

    fun refreshMemorySnapshot() {
        refreshPerformanceSnapshot()
    }

    fun refreshPerformanceSnapshot() {
        val snapshot = RuntimePerformanceTracker.currentSnapshot()
        _performanceSnapshot.value = snapshot
        _memorySnapshot.value = snapshot.toMemorySnapshot()
    }

    fun startPerformanceMonitoring() {
        if (perfMonitoringJob?.isActive == true) return
        perfMonitoringJob = viewModelScope.launch(Dispatchers.Default) {
            while (isActive) {
                val snapshot = RuntimePerformanceTracker.currentSnapshot()
                _performanceSnapshot.value = snapshot
                _memorySnapshot.value = snapshot.toMemorySnapshot()
                delay(1200L)
            }
        }
    }

    fun stopPerformanceMonitoring() {
        perfMonitoringJob?.cancel()
        perfMonitoringJob = null
    }

    fun trimMemory() {
        val (snapshot, freedMb) = RuntimePerformanceTracker.trimMemory()
        _performanceSnapshot.value = snapshot
        _memorySnapshot.value = snapshot.toMemorySnapshot()
        val msg = if (freedMb > 0) {
            "${s.settingsMemoryTrimSuccess} (已即时释放 ${freedMb} MB)"
        } else {
            s.settingsMemoryTrimSuccess
        }
        showNotice(msg, NoticeKind.SUCCESS)
    }

    fun updateLanguage(language: AppLanguage): Job = settingCommands.submit {
        settingsService.updateLanguage(language.code)
        I18nManager.currentLanguage = language
    }

    fun updateThemeMode(themeMode: String): Job = settingCommands.submit {
        settingsService.updateThemeMode(themeMode)
    }

    fun updateReduceMotion(reduceMotion: Boolean): Job = settingCommands.submit {
        settingsService.updateReduceMotion(reduceMotion)
    }

    fun updateThemePalette(themePalette: String): Job = settingCommands.submit {
        settingsService.updateThemePalette(themePalette)
    }

    fun updateAutoCheckUpdate(autoCheck: Boolean): Job = settingCommands.submit {
        settingsService.updateAutoCheckUpdate(autoCheck)
    }

    fun updateDefaultSwitchTarget(target: String): Job = settingCommands.submit {
        settingsService.updateDefaultSwitchTarget(target)
    }

    fun updateAiTitleModel(model: String): Job = settingCommands.submit {
        settingsService.updateAiTitleModel(model)
    }

    fun updateSubagentModelPolicy(
        policy: com.yuzhiqiang.antigravity.domain.model.SubagentModelPolicy
    ): Job = settingCommands.submit {
        settingsService.updateSubagentModelPolicy(policy)
    }

    fun updateDeveloperMode(developerMode: Boolean): Job = settingCommands.submit {
        settingsService.updateDeveloperMode(developerMode)
        showNotice(
            if (developerMode) s.settingsDeveloperModeEnabled else s.settingsDeveloperModeDisabled,
            NoticeKind.INFO
        )
    }

    fun toggleDeveloperMode(): Job = settingCommands.submit {
        settingsService.toggleDeveloperMode()
        showNotice(
            if (config.value.developerMode) s.settingsDeveloperModeEnabled else s.settingsDeveloperModeDisabled,
            NoticeKind.INFO
        )
    }

    fun updateProxyPort(port: Int) {
        if (port !in 1024..65535) {
            showNotice(s.settingsPortInvalid, NoticeKind.ERROR)
            return
        }
        settingCommands.submit {
            try {
                val result = settingsService.updateProxyPort(port)
                if (result.isSuccess) {
                    showNotice(s.settingsPortUpdated(result.getOrThrow()), NoticeKind.SUCCESS)
                } else {
                    showNotice(
                        s.settingsPortRestartFailed(result.exceptionOrNull()?.message ?: s.commonUnknown),
                        NoticeKind.ERROR
                    )
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                showNotice(s.settingsPortUpdateFailed(error.message ?: s.commonUnknown), NoticeKind.ERROR)
            }
        }
    }

    fun saveOutboundProxy(proxyConfig: OutboundProxyConfig): Job = settingCommands.submit {
        try {
            settingsService.saveOutboundProxy(proxyConfig)
            _outboundProxyTestResult.value = null
            showNotice(s.settingsOutboundProxySaved, NoticeKind.SUCCESS)
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (error: Exception) {
            showNotice(
                s.settingsOutboundProxySaveFailed(error.message ?: s.commonUnknown),
                NoticeKind.ERROR
            )
        }
    }

    fun testOutboundProxy(proxyConfig: OutboundProxyConfig) {
        outboundProxyTestJob?.cancel()
        outboundProxyTestJob = viewModelScope.launch(Dispatchers.IO) {
            _isTestingOutboundProxy.value = true
            _outboundProxyTestResult.value = null
            try {
                _outboundProxyTestResult.value = settingsService.testOutboundProxy(proxyConfig)
            } finally {
                _isTestingOutboundProxy.value = false
            }
        }
    }

    fun inspectOutboundProxy(proxyConfig: OutboundProxyConfig) = settingsService.inspectOutboundProxy(proxyConfig)

    fun clearOutboundProxyTestResult() {
        _outboundProxyTestResult.value = null
    }

    fun updateCustomPricingPath(path: String?) {
        settingCommands.submit {
            settingsService.updateCustomPricingPath(path)
        }
    }

    fun updateCollectNonChatLogs(collect: Boolean): Job = settingCommands.submit {
        settingsService.updateCollectNonChatLogs(collect)
    }

    fun updateActivityPersistenceEnabled(enabled: Boolean): Job = settingCommands.submit {
        settingsService.updateActivityPersistenceEnabled(enabled)
        refreshDatabaseFileSize()
    }

    fun updateActivityRetentionDays(days: Int): Job = settingCommands.submit {
        settingsService.updateActivityRetentionDays(days)
        refreshDatabaseFileSize()
    }

    fun clearActivityHistoryDatabase(): Job = settingCommands.submit {
        settingsService.clearActivityHistoryDatabase()
        refreshDatabaseFileSize()
        showNotice(s.settingsActivityHistoryCleared, NoticeKind.SUCCESS)
    }

    fun checkForUpdates(isManual: Boolean = true) = updateDelegate.checkForUpdates(isManual = isManual)
    fun openUpdateDialog() = updateDelegate.openUpdateDialog()
}
