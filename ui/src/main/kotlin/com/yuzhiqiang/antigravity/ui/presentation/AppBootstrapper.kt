package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*

/** 所有宿主、网络和后台服务副作用由运行时提供，启动测试不接触真实宿主。 */
class BootstrapActions(
    val configureNetwork: () -> Unit,
    val startWatchers: () -> Unit,
    val syncAccounts: suspend () -> Unit,
    val startTokenRenewal: () -> Unit,
    val startQuotaPolling: () -> Unit,
    val startProxy: suspend () -> Unit,
    val refreshHostStatus: () -> Unit,
    val fetchOfficialModels: suspend () -> Unit,
    val warmUsage: suspend () -> Unit,
    val refreshSessions: () -> Unit
)

/** 顺序启动核心服务，非关键预热独立运行；单个服务失败不阻断其他服务。 */
class AppBootstrapper(
    private val scope: CoroutineScope,
    private val configStore: ConfigRepository,
    private val accountStore: AccountRepository,
    private val actions: BootstrapActions,
    private val onCheckForUpdates: suspend () -> Unit,
    private val onShowOnboarding: () -> Unit,
    private val activityRepository: ActivityRepository? = null
) {
    fun bootstrap(): Job = scope.launch(Dispatchers.IO) {
        I18nManager.currentLanguage = AppLanguage.fromCode(configStore.currentConfig.language)
        attempt("配置网络") { actions.configureNetwork() }
        attempt("初始化活动日志") {
            val config = configStore.currentConfig
            activityRepository?.configurePersistence(config.activityPersistenceEnabled, config.activityRetentionDays)
            activityRepository?.preloadInitialLogs(100)
        }
        attempt("启动系统监听") { actions.startWatchers() }
        attempt("同步宿主账号") { actions.syncAccounts() }
        attempt("启动 Token 续期") { actions.startTokenRenewal() }
        attempt("启动配额轮询") { actions.startQuotaPolling() }
        attempt("启动本地代理") { actions.startProxy() }
        attempt("刷新宿主状态") { actions.refreshHostStatus() }

        launch { attempt("更新官方模型") { actions.fetchOfficialModels() } }
        launch { attempt("预热用量") { actions.warmUsage() } }
        launch {
            if (configStore.currentConfig.autoCheckUpdate) {
                attempt("检查更新") { onCheckForUpdates() }
            }
        }
        launch { attempt("刷新会话") { actions.refreshSessions() } }

        if (!configStore.currentConfig.hasCompletedOnboarding &&
            accountStore.currentAccounts().isEmpty() &&
            configStore.currentConfig.customProviders.isEmpty()
        ) {
            onShowOnboarding()
        }
    }

    private suspend fun attempt(name: String, action: suspend () -> Unit) {
        currentCoroutineContext().ensureActive()
        try {
            withTimeout(5_000.milliseconds) {
                action()
            }
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (error: Throwable) {
            AppLog.w("AppBootstrapper", error) { "$name 失败" }
        }
    }
}
