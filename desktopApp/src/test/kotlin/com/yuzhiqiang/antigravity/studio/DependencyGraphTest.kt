package com.yuzhiqiang.antigravity.studio

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.studio.di.applicationModule
import com.yuzhiqiang.antigravity.ui.di.uiModule
import com.yuzhiqiang.antigravity.data.activity.db.ActivityDatabaseManager
import com.yuzhiqiang.antigravity.data.activity.db.coreDatabaseModule
import com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.contracts.app.settings.SettingsService
import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService
import com.yuzhiqiang.antigravity.services.usage.UsageRuntime
import com.yuzhiqiang.antigravity.contracts.app.update.UpdateService
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionViewModel
import com.yuzhiqiang.antigravity.ui.presentation.*
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import org.koin.dsl.koinApplication
import org.koin.dsl.module
import java.nio.file.Files
import kotlin.test.*

class DependencyGraphTest {
    @Test
    fun productionModulesResolveAllPagesWithOneRuntimeAndRepository() = runBlocking {
        val root = Files.createTempDirectory("studio-di-").toFile()
        AppLifecycle.resetForTesting()
        val app = koinApplication {
            modules(coreDatabaseModule, applicationModule, desktopRuntimeModule, uiModule, module {
                single { ConfigStore(root) }
                single { AccountStore(root) }
                single { UsageRepository(scanner = com.yuzhiqiang.antigravity.host.usage.UsageLogScanner(root), customRootDir = root, refreshPricingCatalog = false) }
                single<SessionRepository> { SessionRepositoryImpl(DefaultAppDispatchers(), customUserHome = root) }
            })
        }
        val pages = mutableListOf<ViewModel>()
        try {
            val runtime = app.koin.get<AppRuntime>()
            assertSame(app.koin.get<ConfigStore>(), app.koin.get<com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository>())
            assertSame(app.koin.get<ConfigStore>(), runtime.configStore)
            // Shell 构造会启动运行时，先关闭以隔离真实宿主、监听器和网络。
            runtime.closeAndJoin()
            val settings = app.koin.get<SettingsViewModel>()
            pages += settings
            val shell = app.koin.get<AppShellViewModel>()
            pages += shell
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.contracts.app.doctor.DoctorService>(), shell.doctorService)
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.services.doctor.DoctorEngine>(), shell.doctorService)
            val usage = app.koin.get<UsageViewModel>()
            pages += usage
            assertSame(runtime.usageDelegate, usage.delegate)
            assertSame(runtime.usageRuntime, app.koin.get<UsageRuntime>())
            assertSame(runtime.usageService, app.koin.get<UsageService>())
            assertSame(app.koin.get<UsageRepository>().usageStats, usage.usageStats)
            assertSame(runtime.usageRuntime.autoRefreshInterval, usage.autoRefreshInterval)
            val activity = app.koin.get<ActivityViewModel>()
            pages += activity
            pages += app.koin.get<UpdateViewModel>()
            val sessions = app.koin.get<SessionViewModel>()
            pages += sessions
            val host = app.koin.get<HostViewModel>()
            pages += host
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.contracts.app.host.HostService>(), host.service)
            assertSame(runtime.hostService, host.service)
            assertSame(runtime.hostDelegate, host.hostDelegate)
            assertSame(host.service, host.hostDelegate.service)
            assertSame(runtime.config, host.config)
            assertSame(runtime.proxyServer.isRunning, host.isProxyRunning)
            assertSame(runtime.proxyServer.actualPort, host.actualProxyPort)
            assertSame(runtime.hostPathDialogState, host.hostPathDialogState)
            val accounts = app.koin.get<AccountViewModel>()
            pages += accounts
            assertSame(runtime.configStore, accounts.configStore)
            assertSame(runtime.configStore, shell.configStore)
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository>(), accounts.accountStore)
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.data.storage.AccountStore>(), accounts.accountStore)
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.contracts.app.account.AccountAuthenticationService>(), runtime.authenticationService)
            assertSame(runtime.authenticationService, accounts.authenticationService)
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.contracts.app.account.TokenRenewalService>(), runtime.tokenRenewalManager)
            assertSame(runtime.tokenRenewalManager, accounts.tokenRenewalManager)
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.contracts.app.account.AccountSwitchService>(), runtime.hotSwitchCoordinator)
            assertSame(runtime.hotSwitchCoordinator, accounts.hotSwitchCoordinator)
            assertSame(runtime.claudeScreeningService, accounts.claudeScreeningService)
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.contracts.app.account.ClaudeScreening>(), accounts.claudeScreeningService)
            val hostAccounts = app.koin.get<com.yuzhiqiang.antigravity.contracts.app.account.HostAccountService>()
            assertSame(hostAccounts, runtime.hostAccountService)
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService>(), runtime.hostObservationService)
            assertSame(hostAccounts, accounts.accountDelegate.hostAccountService)
            val hostState = app.koin.get<com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder>()
            assertSame(hostState.appCliActiveEmail, hostAccounts.appCliActiveEmail)
            assertSame(hostState.ideActiveEmail, hostAccounts.ideActiveEmail)
            val models = app.koin.get<ModelViewModel>()
            pages += models
            assertSame(runtime.providerModelDelegate, models.providerModelDelegate)
            assertSame(runtime.modelService, models.modelService)
            assertSame(app.koin.get<com.yuzhiqiang.antigravity.contracts.app.models.ModelService>(), models.modelService)
            assertSame(runtime.config, models.config)
            assertSame(runtime.accountStore.accountsState, models.accounts)
            assertSame(runtime, app.koin.get<AppRuntime>())
            assertSame(runtime.accountQuotaRuntime, app.koin.get<com.yuzhiqiang.antigravity.services.quota.AccountQuotaRuntime>())
            assertSame(runtime.activityRepository, app.koin.get<ActivityRepository>())
            val settingsService = app.koin.get<SettingsService>()
            assertSame(settingsService, app.koin.get<SettingsService>())
            assertSame(runtime.config, settingsService.config)
            assertSame(settingsService.config, settings.config)
            assertSame(app.koin.get<ConfigStore>().loadError, settings.configLoadError)
            assertEquals(app.koin.get<ConfigStore>().configFile.parentFile.absolutePath, settings.configDirectoryPath)
            assertSame(app.koin.get<ActivityService>(), activity.activityService)
            assertSame(runtime.activityService, activity.activityService)
            assertSame(runtime.activityRepository.liveLogs, activity.activityService.liveLogs)
            assertSame(runtime.activityRepository.isPrivacyMode, activity.isPrivacyMode)
            assertSame(runtime.activityDelegate.activityLogs, activity.activityLogs)
            assertSame(runtime.config, activity.config)
            assertSame(app.koin.get<SessionService>(), sessions.sessionService)
            assertSame(runtime.sessionService, sessions.sessionService)
            val refreshRuntime = app.koin.get<com.yuzhiqiang.antigravity.services.session.SessionRefreshRuntime>()
            assertSame(refreshRuntime.backgroundRefresh, sessions.sessionService.backgroundRefresh)
            assertSame(runtime.sessionService.sessionsFlow, sessions.sessionService.sessionsFlow)
            assertSame(runtime.sessionDelegate.uiState, sessions.uiState)
            assertSame(runtime.config, sessions.config)
            assertSame(runtime.accountStore.accountsState, sessions.accounts)
            assertSame(activity.officialModels, sessions.officialModels)
            assertSame(com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe.officialModelsFlow, activity.officialModels)
            assertSame(runtime.updateDelegate, settings.updateDelegate)
            assertSame(app.koin.get<UpdateService>(), runtime.updateService)
            assertSame(runtime.config, runtime.updateService.config)
            assertSame(ActivityDatabaseManager, app.koin.get<ActivityDatabaseManager>())
            assertSame(runtime.accountPoolManager, app.koin.get<com.yuzhiqiang.antigravity.contracts.app.account.AccountPoolService>())
            assertSame(runtime.quotaPoller, app.koin.get<com.yuzhiqiang.antigravity.contracts.app.account.QuotaService>())
            assertNotNull(app.koin.get<com.yuzhiqiang.antigravity.data.storage.WindowStateStore>())
            assertNotNull(app.koin.get<com.yuzhiqiang.antigravity.data.session.title.SessionAiTitleService>())
            assertNotNull(app.koin.get<UiNotificationCenter>())
            assertFalse(runtime.proxyServer.isRunning.value)
            assertEquals(9, pages.size)
        } finally {
            pages.forEach { it.viewModelScope.cancel() }
            AppLifecycle.shutdown()
            app.close()
            AppLifecycle.resetForTesting()
            root.deleteRecursively()
        }
    }
}
