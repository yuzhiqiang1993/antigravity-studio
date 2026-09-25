package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.events.HostEvent
import com.yuzhiqiang.antigravity.services.events.HostEventHub
import com.yuzhiqiang.antigravity.services.events.HostFileWatcher
import com.yuzhiqiang.antigravity.services.events.HostProcessWatcher
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionDelegate
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionIntent
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.ensureActive

/**
 * 全局应用冷启动引导器 (AppBootstrapper)。
 *
 * 核心目标：
 * 1. 从巨石类 AppViewModel 中彻底剥离复杂的启动时序与协程调度，提升中枢内聚度；
 * 2. 结构化划分三阶段引导流水线（基座配置 -> 系统事件监听 -> 核心服务启动与后台异步预热）；
 * 3. 增强弱网与离线容错，非核心任务（更新检查、模型目录探测）并发并行预热，绝不阻塞本地用量与会话呈现。
 */
class AppBootstrapper(
    private val scope: CoroutineScope,
    private val configStore: ConfigStore,
    private val proxyServer: LocalProxyServer,
    private val accountStore: AccountStore,
    private val accountDelegate: AccountDelegate,
    private val tokenRenewalManager: TokenRenewalManager,
    private val quotaPoller: QuotaPoller,
    private val usageRepository: UsageRepository,
    private val usageDelegate: UsageDelegate,
    private val sessionDelegate: SessionDelegate,
    private val onOfficialModelsUpdated: (List<OfficialCatalogModel>) -> Unit,
    private val onFetchOfficialModels: suspend () -> Unit,
    private val onCheckForUpdates: suspend () -> Unit,
    private val onRefreshHostStatus: () -> Unit,
    private val onShowOnboarding: () -> Unit
) {
    companion object {
        private const val TAG = "AppBootstrapper"
    }

    /**
     * 执行完整的冷启动引导流水线
     */
    fun bootstrap(): Job {
        AppLog.i(TAG) { "启动系统冷启动引导流水线..." }

        // Phase 1: 基础环境同步就绪
        initBaseEnvironment()

        // Phase 2: 系统级事件与总线监听启动
        startSystemEventWatchers()

        // Phase 3: 核心业务服务启动与异步并发预热流水线
        return startCoreServicesPipeline()
    }

    /**
     * Phase 1: 同步初始化语言环境与底层网络动态代理
     */
    private fun initBaseEnvironment() {
        try {
            val initialLang = AppLanguage.fromCode(configStore.currentConfig.language)
            I18nManager.currentLanguage = initialLang
            PlatformNetworkConfig.applyOutboundProxy(configStore.currentConfig.outboundProxy)
            if (configStore.currentConfig.activityPersistenceEnabled) {
                com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager.initialize(
                    retentionDays = configStore.currentConfig.activityRetentionDays
                )
                scope.launch(Dispatchers.IO) {
                    val preloaded = com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager.getLogsPage(1, 100)
                    com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder.preloadLogs(preloaded)
                }
            }
            AppLog.d(TAG) { "Phase 1 完成: 语言=$initialLang, 出站代理与活动日志数据库已就绪" }

        } catch (e: Throwable) {
            AppLog.e(TAG, e) { "Phase 1 基础环境初始化异常: ${e.message}" }
        }
    }

    /**
     * Phase 2: 启动跨进程底层文件与进程监听器，并订阅全局事件总线
     */
    private fun startSystemEventWatchers() {
        try {
            HostFileWatcher.start()
            HostProcessWatcher.start()

            // 订阅跨进程事件流 (文件变更自动同步账号，进程退出刷新宿主状态)
            scope.launch(Dispatchers.IO) {
                HostEventHub.events.collect { event ->
                    when (event) {
                        is HostEvent.FileModified -> {
                            accountDelegate.syncHostAccounts()
                        }
                        is HostEvent.ProcessExited -> {
                            onRefreshHostStatus()
                        }
                    }
                }
            }

            // 订阅官方模型动态更新流
            scope.launch(Dispatchers.IO) {
                OfficialCatalogProbe.officialModelsFlow.collect { models ->
                    if (models.isNotEmpty()) {
                        onOfficialModelsUpdated(models)
                    }
                }
            }
            AppLog.d(TAG) { "Phase 2 完成: 系统级事件监听与模型流订阅就绪" }
        } catch (e: Throwable) {
            AppLog.e(TAG, e) { "Phase 2 事件监听器启动异常: ${e.message}" }
        }
    }

    /**
     * Phase 3: 异步串行拉起核心通信服务，并并行并发预热非关键数据
     */
    private fun startCoreServicesPipeline(): Job {
        return scope.launch(Dispatchers.IO) {
            val startMs = System.currentTimeMillis()
            AppLog.i(TAG) { "Phase 3 核心通信与运行态服务启动中..." }

            // 1. 账号首轮探测与运行态同步
            runCatching {
                accountDelegate.syncHostAccounts().join()
                accountDelegate.startHostAccountDetectionLoop()
            }.onFailure { e -> AppLog.w(TAG, e) { "账号同步流水线异常: ${e.message}" } }

            coroutineContext.ensureActive()

            // 2. Token 自动续期服务启动
            runCatching {
                tokenRenewalManager.start()
            }.onFailure { e -> AppLog.w(TAG, e) { "Token 续期管理器启动异常: ${e.message}" } }

            coroutineContext.ensureActive()

            // 3. 配额轮询器启动
            runCatching {
                quotaPoller.start(
                    accountsProvider = { accountStore.currentAccounts() },
                    activeAccountsProvider = { accountDelegate.currentActiveAccounts() },
                    configProvider = { configStore.currentConfig }
                )
            }.onFailure { e -> AppLog.w(TAG, e) { "配额轮询器启动异常: ${e.message}" } }

            coroutineContext.ensureActive()

            // 4. 本地代理服务器启动
            runCatching {
                proxyServer.start(configStore.currentConfig.proxyPort)
            }.onFailure { e -> AppLog.e(TAG, e) { "本地代理服务器启动异常: ${e.message}" } }

            coroutineContext.ensureActive()

            // 5. 初始刷新宿主连接状态
            runCatching {
                onRefreshHostStatus()
            }

            AppLog.i(TAG) { "Phase 3 核心运行态服务启动完毕 (耗时=${System.currentTimeMillis() - startMs}ms)，启动并发预热任务..." }

            // 6. 并发预热任务集群（互不阻塞，弱网/离线平滑降级）
            launch {
                runCatching { onFetchOfficialModels() }
            }

            launch {
                runCatching {
                    val savedCustomPricing = configStore.currentConfig.customPricingPath
                    if (!savedCustomPricing.isNullOrBlank()) {
                        usageRepository.pricingService.setCustomPricingSource(savedCustomPricing)
                    }
                    usageDelegate.recompute()
                    usageDelegate.startInitialRefresh()
                }
            }

            launch {
                runCatching {
                    if (configStore.currentConfig.autoCheckUpdate) {
                        onCheckForUpdates()
                    }
                }
            }

            launch {
                runCatching {
                    sessionDelegate.onIntent(SessionIntent.Refresh())
                }
            }

            coroutineContext.ensureActive()

            // 新手引导检测：仅针对首次全新安装（未完成指引、没有任何账号且没有任何自定义服务商配置）触发
            if (!configStore.currentConfig.hasCompletedOnboarding &&
                accountStore.currentAccounts().isEmpty() &&
                configStore.currentConfig.customProviders.isEmpty()
            ) {
                onShowOnboarding()
            }
        }
    }
}
