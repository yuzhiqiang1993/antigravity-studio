package com.yuzhiqiang.antigravity.services.settings

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.settings.SettingsService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyInspection
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/** Uses the existing stores and runtime; owns no background work. */
class DefaultSettingsService(
    private val configStore: ConfigRepository,
    override val configLoadError: kotlinx.coroutines.flow.StateFlow<String?>,
    override val configDirectoryPath: String,
    private val activityRepository: ActivityRepository,
    private val restartProxy: suspend (Int) -> Result<Int>,
    private val applyOutboundProxy: (OutboundProxyConfig) -> Unit,
    private val testProxy: suspend (OutboundProxyConfig) -> OutboundProxyTestResult,
    private val inspectProxy: (OutboundProxyConfig) -> OutboundProxyInspection,
    private val applyPricingSource: suspend (String?) -> Unit
) : SettingsService {
    override val config get() = configStore.configState
    private val proxyPortMutex = Mutex()

    private suspend fun update(transform: (AppConfig) -> AppConfig) = withContext(Dispatchers.IO) {
        configStore.updateConfig(transform)
    }

    override suspend fun updateLanguage(languageCode: String) = update { it.copy(language = languageCode) }
    override suspend fun updateThemeMode(themeMode: String) = update { it.copy(themeMode = themeMode) }
    override suspend fun updateReduceMotion(reduceMotion: Boolean) = update { it.copy(reduceMotion = reduceMotion) }
    override suspend fun updateThemePalette(themePalette: String) = update { it.copy(themePalette = themePalette) }
    override suspend fun updateAutoCheckUpdate(autoCheck: Boolean) = update { it.copy(autoCheckUpdate = autoCheck) }
    override suspend fun updateDefaultSwitchTarget(target: String) = update { it.copy(defaultSwitchTarget = target) }
    override suspend fun updateAiTitleModel(model: String) = update { it.copy(aiTitleModel = model) }
    override suspend fun updateDeveloperMode(enabled: Boolean) = update { it.copy(developerMode = enabled) }
    override suspend fun toggleDeveloperMode() = update { it.copy(developerMode = !it.developerMode) }

    override suspend fun updateProxyPort(port: Int): Result<Int> = withContext(Dispatchers.IO) {
        proxyPortMutex.withLock {
            require(port in 1024..65535)
            configStore.updateConfig { it.copy(proxyPort = port) }
            restartProxy(port)
        }
    }

    override suspend fun saveOutboundProxy(config: OutboundProxyConfig) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(outboundProxy = config) }
        applyOutboundProxy(configStore.currentConfig.outboundProxy)
    }

    override suspend fun testOutboundProxy(config: OutboundProxyConfig) = testProxy(config)
    override fun inspectOutboundProxy(config: OutboundProxyConfig) = inspectProxy(config)

    override suspend fun updateCustomPricingPath(path: String?) = withContext(Dispatchers.IO) {
        val trimmed = path?.trim()?.takeIf { it.isNotEmpty() }
        configStore.updateConfig { it.copy(customPricingPath = trimmed) }
        applyPricingSource(trimmed)
    }

    override suspend fun updateCollectNonChatLogs(collect: Boolean) = update { it.copy(collectNonChatLogs = collect) }

    override suspend fun updateActivityPersistenceEnabled(enabled: Boolean) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(activityPersistenceEnabled = enabled) }
        activityRepository.configurePersistence(enabled, configStore.currentConfig.activityRetentionDays)
    }

    override suspend fun updateActivityRetentionDays(days: Int) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(activityRetentionDays = days.coerceIn(1, 30)) }
        val saved = configStore.currentConfig
        activityRepository.configurePersistence(saved.activityPersistenceEnabled, saved.activityRetentionDays)
    }

    override suspend fun clearActivityHistoryDatabase() = activityRepository.clearAll()
    override suspend fun getDatabaseFileSizeFormatted() = activityRepository.getDatabaseFileSizeFormatted()
}
