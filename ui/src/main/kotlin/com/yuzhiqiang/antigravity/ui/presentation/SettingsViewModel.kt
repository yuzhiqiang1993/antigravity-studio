package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.network.ConnectionTester
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.update.model.AppUpdateDownloadState
import com.yuzhiqiang.antigravity.update.model.ReleaseInfo
import com.yuzhiqiang.antigravity.update.model.UpdateState
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * 设置页专职 ViewModel。
 * 接管常规配置、代理设置、网络探测与历史记录清理，直接注入底层服务，彻底脱离 [AppViewModel]。
 */
class SettingsViewModel(
    val configStore: ConfigStore,
    val proxyServer: LocalProxyServer,
    val usageRepository: UsageRepository? = null,
    val notificationCenter: UiNotificationCenter? = null,
    val activityRepository: ActivityRepository? = null,
    updateDelegate: UpdateDelegate? = null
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

    val config: StateFlow<AppConfig> = configStore.configState
    val configLoadError: StateFlow<String?> = configStore.loadError

    val updateDelegate = updateDelegate ?: UpdateDelegate(
        scope = viewModelScope,
        configStore = configStore
    )

    val updateState: StateFlow<UpdateState> get() = updateDelegate.updateState
    val showUpdateDialog: StateFlow<Boolean> get() = updateDelegate.showUpdateDialog
    val showUpdateRestrictedDialog: StateFlow<Boolean> get() = updateDelegate.showUpdateRestrictedDialog
    val updateRestrictedError: StateFlow<String?> get() = updateDelegate.updateRestrictedError
    val hasNewVersionBadge: StateFlow<Boolean> get() = updateDelegate.hasNewVersionBadge
    val activeRelease: StateFlow<ReleaseInfo?> get() = updateDelegate.activeRelease
    val downloadState: StateFlow<AppUpdateDownloadState> get() = updateDelegate.downloadState

    private val _networkSettingsRequest = MutableStateFlow(0L)
    val networkSettingsRequest: StateFlow<Long> = _networkSettingsRequest.asStateFlow()

    private val _isTestingOutboundProxy = MutableStateFlow(false)
    val isTestingOutboundProxy: StateFlow<Boolean> = _isTestingOutboundProxy.asStateFlow()

    private val _outboundProxyTestResult = MutableStateFlow<ConnectionTester.OutboundProxyTestResult?>(null)
    val outboundProxyTestResult: StateFlow<ConnectionTester.OutboundProxyTestResult?> = _outboundProxyTestResult.asStateFlow()
    private var outboundProxyTestJob: Job? = null

    private val _databaseFileSizeFormatted = MutableStateFlow("0 B")
    val databaseFileSizeFormatted: StateFlow<String> = _databaseFileSizeFormatted.asStateFlow()

    init {
        refreshDatabaseFileSize()
    }

    fun refreshDatabaseFileSize() {
        viewModelScope.launch(Dispatchers.IO) {
            val formatted = activityRepository?.getDatabaseFileSizeFormatted() ?: "0 B"
            _databaseFileSizeFormatted.value = formatted
        }
    }

    fun updateLanguage(language: AppLanguage): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(language = language.code) }
        I18nManager.currentLanguage = language
    }

    fun updateThemeMode(themeMode: String): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(themeMode = themeMode) }
    }

    fun updateThemePalette(themePalette: String): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(themePalette = themePalette) }
    }

    fun updateAutoCheckUpdate(autoCheck: Boolean): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(autoCheckUpdate = autoCheck) }
    }

    fun updateDefaultSwitchTarget(target: String): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(defaultSwitchTarget = target) }
    }

    fun updateAiTitleModel(model: String): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(aiTitleModel = model) }
    }

    fun updateDeveloperMode(developerMode: Boolean): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(developerMode = developerMode) }
        showNotice(
            if (developerMode) s.settingsDeveloperModeEnabled else s.settingsDeveloperModeDisabled,
            NoticeKind.INFO
        )
    }

    fun toggleDeveloperMode(): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(developerMode = !it.developerMode) }
        showNotice(
            if (configStore.currentConfig.developerMode) s.settingsDeveloperModeEnabled else s.settingsDeveloperModeDisabled,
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
                configStore.updateConfig { current -> current.copy(proxyPort = port) }
                proxyServer.stop()
                val result = proxyServer.start(port)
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
            configStore.updateConfig { current -> current.copy(outboundProxy = proxyConfig) }
            PlatformNetworkConfig.applyOutboundProxy(configStore.currentConfig.outboundProxy)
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
                _outboundProxyTestResult.value = ConnectionTester.testOutboundProxy(proxyConfig)
            } finally {
                _isTestingOutboundProxy.value = false
            }
        }
    }

    fun clearOutboundProxyTestResult() {
        _outboundProxyTestResult.value = null
    }

    fun updateCustomPricingPath(path: String?) {
        val trimmed = path?.trim()?.takeIf { it.isNotEmpty() }
        settingCommands.submit {
            configStore.updateConfig { it.copy(customPricingPath = trimmed) }
            usageRepository?.pricingService?.setCustomPricingSource(trimmed)
        }
    }

    fun updateCollectNonChatLogs(collect: Boolean): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(collectNonChatLogs = collect) }
    }

    fun updateActivityPersistenceEnabled(enabled: Boolean): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(activityPersistenceEnabled = enabled) }
        activityRepository?.configurePersistence(enabled, configStore.currentConfig.activityRetentionDays)
        refreshDatabaseFileSize()
    }

    fun updateActivityRetentionDays(days: Int): Job = settingCommands.submit {
        configStore.updateConfig { it.copy(activityRetentionDays = days.coerceIn(1, 30)) }
        val saved = configStore.currentConfig
        activityRepository?.configurePersistence(saved.activityPersistenceEnabled, saved.activityRetentionDays)
        refreshDatabaseFileSize()
    }

    fun clearActivityHistoryDatabase(): Job = settingCommands.submit {
        activityRepository?.clearAll()
        refreshDatabaseFileSize()
        showNotice(s.settingsActivityHistoryCleared, NoticeKind.SUCCESS)
    }

    fun checkForUpdates(isManual: Boolean = true) = updateDelegate.checkForUpdates(isManual = isManual)
    fun openUpdateDialog() = updateDelegate.openUpdateDialog()
    fun triggerNetworkSettingsRequest() {
        _networkSettingsRequest.value += 1L
    }
}
