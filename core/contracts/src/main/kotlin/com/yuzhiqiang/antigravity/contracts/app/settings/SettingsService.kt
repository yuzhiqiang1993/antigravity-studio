package com.yuzhiqiang.antigravity.contracts.app.settings

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyInspection
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult
import kotlinx.coroutines.flow.StateFlow

interface SettingsService {
    val config: StateFlow<AppConfig>
    val configLoadError: StateFlow<String?>
    val configDirectoryPath: String

    suspend fun updateLanguage(languageCode: String)
    suspend fun updateThemeMode(themeMode: String)
    suspend fun updateReduceMotion(reduceMotion: Boolean)
    suspend fun updateThemePalette(themePalette: String)
    suspend fun updateAutoCheckUpdate(autoCheck: Boolean)
    suspend fun updateDefaultSwitchTarget(target: String)
    suspend fun updateAiTitleModel(model: String)
    suspend fun updateDeveloperMode(enabled: Boolean)
    suspend fun toggleDeveloperMode()

    // Save first. The runtime keeps a running proxy on the same actual port, otherwise starts/restarts it.
    // Start failures are returned; save/stop exceptions and cancellation propagate.
    suspend fun updateProxyPort(port: Int): Result<Int>
    suspend fun saveOutboundProxy(config: OutboundProxyConfig)
    suspend fun testOutboundProxy(config: OutboundProxyConfig): OutboundProxyTestResult
    fun inspectOutboundProxy(config: OutboundProxyConfig): OutboundProxyInspection

    suspend fun updateCustomPricingPath(path: String?)
    suspend fun updateCollectNonChatLogs(collect: Boolean)
    suspend fun updateActivityPersistenceEnabled(enabled: Boolean)
    suspend fun updateActivityRetentionDays(days: Int)
    suspend fun clearActivityHistoryDatabase()
    suspend fun getDatabaseFileSizeFormatted(): String
}
