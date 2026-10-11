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

/**
 * 应用全局设置管理服务默认实现。
 *
 * 负责应用级偏好设置（多语言、主题、动效减弱、开发者模式、更新检查开关）持久化，
 * 以及本地代理服务端口变更重载与上游出站代理（Outbound Proxy）连通性校验与配置分发。
 *
 * 线程安全设计：
 * - 端口动态切换受 [proxyPortMutex] 互斥保护，防止高频点击触发并发端口竞争。
 * - 所有配置落盘与重载逻辑派发至 [Dispatchers.IO]。
 *
 * @param configStore 配置仓储
 * @param configLoadError 配置文件异常状态流
 * @param configDirectoryPath 本地配置目录物理路径
 * @param activityRepository 历史活动记录仓储
 * @param restartProxy 代理服务器动态重启回调
 * @param applyOutboundProxy 上游代理生效回调
 * @param testProxy 上游代理可用性测试回调
 * @param inspectProxy 上游代理配置解析与静态检查回调
 * @param applyPricingSource 计费定价源生效回调
 */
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
    override suspend fun updateSubagentModelPolicy(
        policy: com.yuzhiqiang.antigravity.domain.model.SubagentModelPolicy
    ) = update { it.copy(subagentModelPolicy = policy) }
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
