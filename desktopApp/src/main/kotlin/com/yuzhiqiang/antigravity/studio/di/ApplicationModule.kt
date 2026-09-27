package com.yuzhiqiang.antigravity.studio.di

import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.core.lifecycle.AppCloseable
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.services.activity.DefaultActivityService
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.storage.WindowStateStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.contracts.app.doctor.DoctorService
import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import com.yuzhiqiang.antigravity.services.host.HostObservationRuntime
import com.yuzhiqiang.antigravity.host.events.HostEventHub
import com.yuzhiqiang.antigravity.contracts.port.HostOperations
import com.yuzhiqiang.antigravity.host.HostProcessOperations
import com.yuzhiqiang.antigravity.services.host.DefaultHostService
import com.yuzhiqiang.antigravity.services.doctor.DoctorEngine
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.data.network.AccountHttpClientRegistry
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.data.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.contracts.app.account.HostAccountService
import com.yuzhiqiang.antigravity.services.auth.DefaultHostAccountService
import com.yuzhiqiang.antigravity.host.credentials.HostAccountDetector
import com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder
import com.yuzhiqiang.antigravity.host.events.HostFileWatcher
import com.yuzhiqiang.antigravity.host.events.HostProcessWatcher
import com.yuzhiqiang.antigravity.data.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.services.quota.AccountQuotaRuntime
import com.yuzhiqiang.antigravity.services.quota.selectActiveQuotaAccounts
import com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.host.session.sync.SessionHostSyncService
import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.contracts.app.models.ModelService
import com.yuzhiqiang.antigravity.domain.model.ModelConnectionResult
import com.yuzhiqiang.antigravity.domain.model.ProviderCatalogResult
import com.yuzhiqiang.antigravity.services.models.DefaultModelService
import com.yuzhiqiang.antigravity.proxy.adapters.AdapterFactory
import com.yuzhiqiang.antigravity.services.session.SessionRefreshRuntime
import com.yuzhiqiang.antigravity.services.session.DefaultSessionService
import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService
import com.yuzhiqiang.antigravity.services.usage.DefaultUsageService
import com.yuzhiqiang.antigravity.services.usage.UsageRuntime
import com.yuzhiqiang.antigravity.contracts.app.update.UpdateService
import com.yuzhiqiang.antigravity.services.update.DefaultUpdateService
import com.yuzhiqiang.antigravity.contracts.app.settings.SettingsService
import com.yuzhiqiang.antigravity.services.settings.DefaultSettingsService
import com.yuzhiqiang.antigravity.proxy.network.ConnectionTester
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import org.koin.dsl.module

/**
 * 应用领域核心服务 Koin DI 模块。
 * 纯净模块定义，不含任何静态注册副作用。
 */
val applicationModule = module {
    single<AppDispatchers> { DefaultAppDispatchers() }
    single<com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort>(createdAtStart = true) {
        com.yuzhiqiang.antigravity.services.models.ModelIdentityRegistryHolder().also { registry ->
            ActivityRecorder.modelRegistryProvider = registry::snapshot
            OfficialCatalogProbe.onModelsChanged = registry::updateOfficialModels
        }
    }
    single { ConfigStore(onConfigChanged = get<com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort>()::updateConfig) }
    single<com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository> { get<ConfigStore>() }
    single<HostOperations> { HostProcessOperations() }
    single<HostService> {
        val proxy = get<LocalProxyServer>()
        DefaultHostService(get(), get(), proxy.isRunning, proxy.actualPort,
            start = { proxy.start(it); Unit }, stop = { proxy.stop() })
    }
    single {
        WindowStateStore(
            fallbackInitialState = get<ConfigStore>().currentConfig.windowState
        )
    }
    single { AccountStore(readExternalAccount = get<com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore>()::importAccount) }
    single { com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore() }
    single<com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository> { get<AccountStore>() }
    single<com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher> { get<GoogleAuthService>() }
    single<com.yuzhiqiang.antigravity.contracts.port.AccountPersistence> { get<AccountStore>() }
    single<com.yuzhiqiang.antigravity.contracts.port.UsageScannerPort> {
        com.yuzhiqiang.antigravity.host.usage.UsageLogScanner()
    }
    single {
        val registry = get<com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort>()
        UsageRepository(
            scanner = get(),
            identityRegistryProvider = registry::snapshot,
            identityRegistryRevisionProvider = { registry.revision }
        )
    }
    single {
        val repository = get<UsageRepository>()
        val config = get<ConfigStore>()
        UsageRuntime(
            prepareUsage = {
                config.currentConfig.customPricingPath?.takeIf { it.isNotBlank() }?.let {
                    repository.pricingService.setCustomPricingSource(it)
                }
                repository.recomputeStats()
            },
            refreshUsage = repository::refresh,
            dispatcher = get<AppDispatchers>().io
        ).also { runtime ->
            AppLifecycle.register(AppCloseable.of("UsageRuntime", priority = 78) {
                runtime.closeAndJoin()
            })
        }
    }
    single<UsageService> {
        val settings = get<SettingsService>()
        DefaultUsageService(get<UsageRepository>(), get(), settings::updateCustomPricingPath)
    }
    single<ActivityService> {
        DefaultActivityService(get(), get(), OfficialCatalogProbe.officialModelsFlow, liveActivityBuffer = ActivityRecorder)
    }
    single<ActivityRepository> {
        DefaultActivityRepository(liveActivityBuffer = ActivityRecorder).also { repository ->
            AppLifecycle.register(
                AppCloseable.of("ActivityRepository", priority = 70, timeoutMs = 2000L) {
                    repository.close()
                }
            )
        }
    }
    single {
        GoogleAuthService().also { service ->
            AppLifecycle.register(
                AppCloseable.of("GoogleAuthService", priority = 50) {
                    service.close()
                }
            )
        }
    }
    single<com.yuzhiqiang.antigravity.contracts.app.account.AccountAuthenticationService> {
        val auth = get<GoogleAuthService>()
        val accounts = get<AccountStore>()
        com.yuzhiqiang.antigravity.services.auth.DefaultAccountAuthenticationService(
            authenticate = { openBrowser, onUrl -> auth.startOAuthFlow(openBrowser, onUrl) },
            importToken = { auth.importViaRefreshToken(it) },
            importAccounts = auth::importBatch,
            saveAccount = accounts::importAuthenticatedAccount,
            submitCallback = auth::submitManualCallback,
            cancelAuthentication = auth::cancelOAuthFlow,
            dispatcher = get<AppDispatchers>().io
        ).also { service ->
            AppLifecycle.register(AppCloseable.of("AccountAuthentication", priority = 82) {
                service.closeAndJoin()
            })
        }
    }
    single<com.yuzhiqiang.antigravity.contracts.app.account.TokenRenewalService> {
        val auth = get<GoogleAuthService>()
        val credentials = get<com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore>()
        com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager(
            accountStore = get(),
            refreshTokens = auth::refreshAccessToken,
            readExternalAccount = credentials::importAccount,
            dispatcher = get<AppDispatchers>().io
        ).also { service ->
            AppLifecycle.register(AppCloseable.of("TokenRenewal", priority = 83) {
                service.closeAndJoin()
            })
        }
    }
    single<com.yuzhiqiang.antigravity.contracts.port.AccountSwitchHostOperations> {
        com.yuzhiqiang.antigravity.host.lifecycle.DefaultAccountSwitchHostOperations
    }
    single<com.yuzhiqiang.antigravity.contracts.port.AccountSwitchCredentialOperations> {
        com.yuzhiqiang.antigravity.host.credentials.DefaultAccountSwitchCredentialOperations(
            officialCredentialsStore = get()
        )
    }
    single<com.yuzhiqiang.antigravity.contracts.port.HostAccountProbePort> {
        com.yuzhiqiang.antigravity.host.credentials.DefaultHostAccountProbePort(
            officialCredentialsStore = get()
        )
    }
    single<com.yuzhiqiang.antigravity.contracts.app.account.AccountSwitchService> {
        val config = get<ConfigStore>()
        val proxy = get<LocalProxyServer>()
        com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator(
            accountStore = get(),
            credentialOperations = get(),
            customHostPathsProvider = { config.currentConfig.customHostPaths },
            proxyPortProvider = { proxy.actualPort.value },
            googleAuthService = get(),
            hostOperations = get()
        )
    }
    single {
        val googleAuthService = get<GoogleAuthService>()
        val accountStore = get<AccountStore>()
        QuotaFetchService(
            tokenRefreshCallback = { refreshToken ->
                val result = googleAuthService.refreshAccessToken(refreshToken)
                if (result.isSuccess) {
                    val newTokens = result.getOrThrow()
                    val targetAccount = accountStore.accountsState.value.firstOrNull {
                        it.tokens.refreshToken == refreshToken
                    }
                    if (targetAccount != null) {
                        accountStore.updateTokens(targetAccount.email, newTokens)
                    }
                    Result.success(newTokens.accessToken)
                } else {
                    Result.failure(result.exceptionOrNull() ?: IllegalStateException("Token 刷新失败"))
                }
            }
        )
    }
    single<com.yuzhiqiang.antigravity.contracts.port.ClaudeScreeningPort> {
        com.yuzhiqiang.antigravity.proxy.screening.DefaultClaudeScreeningPort(
            clientProvider = AccountHttpClientRegistry::getApiClient
        )
    }
    single<com.yuzhiqiang.antigravity.contracts.app.account.ClaudeScreening> {
        com.yuzhiqiang.antigravity.services.account.ClaudeScreeningService(
            accountStore = get(),
            googleAuthService = get(),
            screeningPort = get(),
            dispatcher = get<AppDispatchers>().io
        ).also { service ->
            AppLifecycle.register(AppCloseable.of("ClaudeScreening", priority = 84) {
                service.closeAndJoin()
            })
        }
    }
    single<HostObservationService> {
        val accounts = get<HostAccountService>()
        val poller = get<QuotaPoller>()
        HostObservationRuntime(
            events = HostEventHub.events,
            startWatchers = { HostFileWatcher.start(); HostProcessWatcher.start() },
            stopWatchers = { try { HostFileWatcher.stop() } finally { HostProcessWatcher.stop() } },
            syncAccounts = { accounts.syncHostAccounts().join() },
            refreshActiveAccounts = poller::refreshActiveAccountsNow,
            dispatcher = get<AppDispatchers>().io
        ).also { runtime ->
            AppLifecycle.register(AppCloseable.of("HostObservationRuntime", priority = 90) {
                runtime.closeAndJoin()
            })
        }
    }
    single { HostActiveStateHolder() }
    single<HostAccountService> {
        val poller = get<QuotaPoller>()
        val quotaRuntime = get<AccountQuotaRuntime>()
        DefaultHostAccountService(
            configStore = get(),
            accountStore = get(),
            hostActiveState = get(),
            probePort = get(),
            refreshAccount = { account, active -> poller.refreshSingle(account, active); Unit },
            refreshActiveAccounts = poller::refreshActiveAccountsNow,
            activeAccountsProvider = quotaRuntime::currentActiveAccounts,
            dispatcher = get<AppDispatchers>().io
        ).also { service ->
            AppLifecycle.register(AppCloseable.of("HostAccountService", priority = 85) {
                service.closeAndJoin()
            })
        }
    }
    single {
        val pollerJob = SupervisorJob()
        val pollerScope = CoroutineScope(Dispatchers.IO + pollerJob)
        val accountStore = get<AccountStore>()
        val configStore = get<ConfigStore>()
        val quotaFetchService = get<QuotaFetchService>()

        val poller = QuotaPoller(
            quotaFetchService = quotaFetchService,
            coroutineScope = pollerScope,
            customRootDir = configStore.configFile.parentFile,
            onAccountSnapshotUpdated = { snapshot ->
                val acc = accountStore.currentAccounts().firstOrNull { it.id == snapshot.accountId }
                if (acc != null && acc.profile.tier != snapshot.tier && snapshot.tier != AccountTier.FREE) {
                    val updated = acc.copy(profile = acc.profile.copy(tier = snapshot.tier))
                    pollerScope.launch(Dispatchers.IO) {
                        accountStore.upsertAccount(updated)
                    }
                }
            }
        )

        AppLifecycle.register(
            AppCloseable.of("QuotaPoller", priority = 74, timeoutMs = 2000L) {
                poller.stop()
                pollerJob.cancel()
                pollerJob.join()
            }
        )

        poller
    }
    single<com.yuzhiqiang.antigravity.contracts.app.account.QuotaService> { get<QuotaPoller>() }
    single<com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery> {
        val query = com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery {
            com.yuzhiqiang.antigravity.host.session.source.ParentSessionResolver.resolveCached(it)
        }
        com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder.parentSessionQuery = query
        com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.vsCodeSessionChecker = {
            com.yuzhiqiang.antigravity.host.session.source.IdeSessionStorageHelper
                .loadVsCodeSessionMap()
                .containsKey(it) ||
                    com.yuzhiqiang.antigravity.host.session.source.IdeSessionStorageHelper
                        .loadVsCodeExtensionSessionIds()
                        .contains(it)
        }
        query
    }
    single<com.yuzhiqiang.antigravity.contracts.port.PoolAccountOperations> {
        com.yuzhiqiang.antigravity.services.account.DefaultPoolAccountOperations(
            accountStore = get(),
            googleAuthService = get(),
            hostActiveState = get()
        )
    }
    single {
        val poller = get<QuotaPoller>()
        val manager = AccountPoolManager(
            accountOperations = get(),
            configRepository = get<ConfigStore>(),
            quotaSnapshots = poller.quotaSnapshots,
            dispatcher = get<AppDispatchers>().io,
            parentSessionQuery = get()
        )
        AppLifecycle.register(
            AppCloseable.of("AccountPoolManager", priority = 76, timeoutMs = 2000L) {
                manager.closeAndJoin()
            }
        )
        manager
    }
    single<com.yuzhiqiang.antigravity.contracts.app.account.AccountPoolService> { get<AccountPoolManager>() }
    single {
        val pool = get<AccountPoolManager>()
        val poller = get<QuotaPoller>()
        val accounts = get<AccountStore>()
        val config = get<ConfigStore>()
        val hostActiveState = get<HostActiveStateHolder>()
        val activeAccounts = {
            selectActiveQuotaAccounts(
                hosts = hostActiveState.resolveActiveHostAccounts(accounts),
                accounts = accounts.currentAccounts(),
                servingIds = pool.hostServingAccounts.value.values.toSet() +
                    pool.sessionServingAccounts.value.values.toSet() + ActivityRecorder.activeServingAccountIds.value,
                backups = pool.getTopRelayBackupAccounts(modelId = "gemini")
            )
        }
        AccountQuotaRuntime(
            relayEvents = pool.relayEvents,
            quotaSnapshots = poller.quotaSnapshots,
            startPolling = { poller.start(accounts::currentAccounts, activeAccounts) { config.currentConfig } },
            stopPolling = poller::stop,
            refreshActiveAccounts = poller::refreshActiveAccountsNow,
            restoreHostRelay = pool::checkAndRestoreHostRelay,
            activeAccountsProvider = activeAccounts,
            dispatcher = get<AppDispatchers>().io
        ).also { runtime ->
            AppLifecycle.register(AppCloseable.of("AccountQuotaRuntime", priority = 77, timeoutMs = 2000L) {
                runtime.closeAndJoin()
            })
        }
    }
    single<com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter> {
        com.yuzhiqiang.antigravity.services.proxy.I18nProxyMessageFormatter()
    }
    single {
        LocalProxyServer(
            configRepository = get<ConfigStore>(),
            modelRegistryPort = get(),
            accountPoolManager = get(),
            messageFormatter = get(),
            externalFallbackEmailProvider = {
                com.yuzhiqiang.antigravity.host.credentials.HostAccountDetector.detectSharedExternalProfile()?.email
            },
            gatewayClientProvider = AccountHttpClientRegistry::getGatewayClient
        ).also { server ->
            AppLifecycle.register(
                AppCloseable.of("LocalProxyServer", priority = 80, timeoutMs = 2000L) {
                    server.stop()
                }
            )
        }
    }
    single<com.yuzhiqiang.antigravity.contracts.port.DoctorProxyPort> {
        com.yuzhiqiang.antigravity.proxy.doctor.DefaultDoctorProxyPort(get())
    }
    single<com.yuzhiqiang.antigravity.contracts.port.DoctorNetworkPort> {
        com.yuzhiqiang.antigravity.proxy.doctor.DefaultDoctorNetworkPort()
    }
    single {
        DoctorEngine(
            configStore = get(),
            hostOperations = get(),
            proxyPort = get(),
            networkPort = get()
        )
    }
    single<DoctorService> { get<DoctorEngine>() }
    single {
        com.yuzhiqiang.antigravity.data.session.title.SessionAiTitleService(
            accountStore = get(),
            googleAuthService = get(),
            configStore = get(),
            readExternalAccount = get<com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore>()::importAccount
        )
    }
    single<SessionRepository> {
        val titleService = get<com.yuzhiqiang.antigravity.data.session.title.SessionAiTitleService>()
        SessionRepositoryImpl(
            dispatchers = get(),
            aiTitleSuggester = { sessionId, currentTitle, transcriptFile, taskFile, dbFile, cliHistoryFile, planFile, walkthroughFile, workspaceName, languageCode ->
                titleService.suggestTitle(
                    sessionId = sessionId,
                    currentTitle = currentTitle,
                    transcriptFile = transcriptFile,
                    taskFile = taskFile,
                    dbFile = dbFile,
                    cliHistoryFile = cliHistoryFile,
                    planFile = planFile,
                    walkthroughFile = walkthroughFile,
                    workspaceName = workspaceName,
                    isZh = languageCode.startsWith("zh", ignoreCase = true)
                )
            }
        )
    }
    single<com.yuzhiqiang.antigravity.contracts.port.UpdateDownloaderPort> {
        com.yuzhiqiang.antigravity.data.update.AppUpdateDownloader
    }
    single<com.yuzhiqiang.antigravity.contracts.port.UpdateInstallerPort> {
        com.yuzhiqiang.antigravity.studio.update.AppUpdateInstaller
    }
    single<UpdateService> {
        DefaultUpdateService(
            configStore = get(),
            downloader = get(),
            installer = get()
        )
    }
    single<SettingsService> {
        val server = get<LocalProxyServer>()
        val pricing = get<UsageRepository>().pricingService
        DefaultSettingsService(
            configStore = get(),
            configLoadError = get<ConfigStore>().loadError,
            configDirectoryPath = get<ConfigStore>().configFile.parentFile.absolutePath,
            activityRepository = get(),
            stopProxy = server::stop,
            startProxy = server::start,
            applyOutboundProxy = { PlatformNetworkConfig.applyOutboundProxy(it) },
            testProxy = { ConnectionTester.testOutboundProxy(it) },
            inspectProxy = { PlatformNetworkConfig.inspectOutboundProxy(it, uri = java.net.URI("https://daily-cloudcode-pa.googleapis.com")) },
            applyPricingSource = { pricing.setCustomPricingSource(it) }
        )
    }
    single {
        val repository = get<SessionRepository>()
        SessionRefreshRuntime(
            syncSessions = { repository.syncSessions(false) },
            dispatcher = get<AppDispatchers>().io
        ).also { runtime ->
            AppLifecycle.register(AppCloseable.of("SessionRefreshRuntime", priority = 79) {
                runtime.closeAndJoin()
            })
        }
    }
    single<ModelService> {
        val accounts = get<AccountStore>()
        val auth = get<GoogleAuthService>()
        DefaultModelService(
            rawCatalog = OfficialCatalogProbe::getFormattedRawJson,
            modifiedCatalog = OfficialCatalogProbe::getFormattedModifiedJson,
            configStore = get(),
            accounts = accounts.accountsState,
            catalogUpdates = OfficialCatalogProbe.officialModelsFlow,
            activeAccount = accounts::currentActiveAccount,
            fetchCatalog = { account, excluded ->
                OfficialCatalogProbe.fetchOfficialModels(
                    account,
                    tokenRefreshCallback = { token -> auth.refreshAccessToken(token).map { it.accessToken } },
                    excludedModelIds = excluded
                )
            },
            discoverModels = { provider ->
                val result = AdapterFactory.getAdapter(provider.protocol).fetchModelCatalog(provider)
                ProviderCatalogResult(result.models, result.rawBody, result.errorMessage)
            },
            probeModel = { provider, id, imageOnly ->
                val result = ConnectionTester.testProvider(provider, id, imageOnly)
                ModelConnectionResult(result.success, result.latencyMs, result.statusCode, result.error)
            }
        )
    }
    single<SessionService> {
        DefaultSessionService(get(), get(), get(), get<AccountStore>().accountsState, OfficialCatalogProbe.officialModelsFlow)
    }
}

/**
 * 注册底层引擎全局资源清理钩子。
 * 独立于 Koin Module 初始化，显式调度，零副作用。
 */
fun registerEngineCloseables() {
    AppLifecycle.register(
        AppCloseable.of("ActivityStatisticsWorker", priority = 75, timeoutMs = 1000L) {
            ActivityStatisticsWorker.flush()
        }
    )
    AppLifecycle.register(
        AppCloseable.of("StudioHttpClientFactory", priority = 40, timeoutMs = 1000L) {
            StudioHttpClientFactory.closeAll()
        }
    )
    AppLifecycle.register(
        AppCloseable.of("AccountHttpClientRegistry", priority = 40, timeoutMs = 1000L) {
            AccountHttpClientRegistry.closeAll()
        }
    )
    AppLifecycle.register(
        AppCloseable.of("SessionHostSyncService", priority = 30, timeoutMs = 1000L) {
            SessionHostSyncService.close()
        }
    )
}

fun registerDefaultAppCloseables() = registerEngineCloseables()

val engineModule = applicationModule
