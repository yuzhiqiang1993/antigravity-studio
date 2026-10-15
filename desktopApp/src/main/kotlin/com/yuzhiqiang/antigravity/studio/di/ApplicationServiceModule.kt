package com.yuzhiqiang.antigravity.studio.di

import com.yuzhiqiang.antigravity.contracts.app.account.AccountAuthenticationService
import com.yuzhiqiang.antigravity.contracts.app.account.AccountSwitchService
import com.yuzhiqiang.antigravity.contracts.app.account.ClaudeScreening
import com.yuzhiqiang.antigravity.contracts.app.account.HostAccountService
import com.yuzhiqiang.antigravity.contracts.app.account.QuotaService
import com.yuzhiqiang.antigravity.contracts.app.account.TokenRenewalService
import com.yuzhiqiang.antigravity.data.usage.estimateActivityCost
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.contracts.app.models.ModelService
import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.contracts.app.settings.SettingsService
import com.yuzhiqiang.antigravity.contracts.app.update.UpdateService
import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService
import com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort
import com.yuzhiqiang.antigravity.contracts.port.PoolAccountOperations
import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.core.lifecycle.AppCloseable
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.data.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.data.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.data.quota.FileQuotaSnapshotStore
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.domain.model.ModelConnectionResult
import com.yuzhiqiang.antigravity.domain.model.ProviderCatalogResult
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import com.yuzhiqiang.antigravity.host.events.HostEventHub
import com.yuzhiqiang.antigravity.host.events.HostFileWatcher
import com.yuzhiqiang.antigravity.host.events.HostProcessWatcher
import com.yuzhiqiang.antigravity.host.lifecycle.CrossProcessAccountSwitchLock
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.adapters.AdapterFactory
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.proxy.network.ConnectionTester
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.account.ClaudeScreeningService
import com.yuzhiqiang.antigravity.services.account.DefaultPoolAccountOperations
import com.yuzhiqiang.antigravity.services.activity.DefaultActivityService
import com.yuzhiqiang.antigravity.services.auth.DefaultAccountAuthenticationService
import com.yuzhiqiang.antigravity.services.auth.DefaultHostAccountService
import com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.host.DefaultHostService
import com.yuzhiqiang.antigravity.services.host.HostObservationRuntime
import com.yuzhiqiang.antigravity.services.models.DefaultModelService
import com.yuzhiqiang.antigravity.services.models.ModelIdentityRegistryHolder
import com.yuzhiqiang.antigravity.services.quota.AccountQuotaRuntime
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.services.quota.selectActiveQuotaAccounts
import com.yuzhiqiang.antigravity.services.session.DefaultSessionService
import com.yuzhiqiang.antigravity.services.session.SessionRefreshRuntime
import com.yuzhiqiang.antigravity.services.settings.DefaultSettingsService
import com.yuzhiqiang.antigravity.services.update.DefaultUpdateService
import com.yuzhiqiang.antigravity.services.usage.DefaultUsageService
import com.yuzhiqiang.antigravity.services.usage.UsageRuntime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import org.koin.dsl.module
import java.net.URI

val applicationServiceModule = module {
    single<ModelRegistryPort>(createdAtStart = true) {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        ModelIdentityRegistryHolder().also { registry ->
            scope.launch {
                OfficialCatalogProbe.officialModelsFlow.collect { models ->
                    registry.updateOfficialModels(models)
                }
            }
        }
    }

    single<HostService> {
        val proxy = get<LocalProxyServer>()
        DefaultHostService(
            get(),
            get(),
            proxy.isRunning,
            proxy.actualPort,
            isPrimaryInstanceProvider = { com.yuzhiqiang.antigravity.studio.platform.AppInstanceLock.isLockHeld }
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
            AppLifecycle.register(
                AppCloseable.of("UsageRuntime", priority = 78, timeoutMs = 2000L) {
                    runtime.closeAndJoin()
                }
            )
        }
    }

    single<UsageService> {
        val settings = get<SettingsService>()
        DefaultUsageService(get<UsageRepository>(), get(), settings::updateCustomPricingPath)
    }

    single<ActivityService> {
        val pricing = get<UsageRepository>().pricingService
        val registry = get<ModelRegistryPort>()
        DefaultActivityService(
            get(),
            get(),
            OfficialCatalogProbe.officialModelsFlow,
            liveActivityBuffer = ActivityRecorder,
            sessionActivityProbe = get(),
            pricingRevisions = pricing.revisions,
            estimateCost = { pricing.estimateActivityCost(it, registry.snapshot()) }
        )
    }

    single<AccountAuthenticationService> {
        val auth = get<GoogleAuthService>()
        val accounts = get<AccountStore>()
        DefaultAccountAuthenticationService(
            authenticate = { openBrowser, onUrl -> auth.startOAuthFlow(openBrowser, onUrl) },
            importToken = { auth.importViaRefreshToken(it) },
            importAccounts = auth::importBatch,
            saveAccount = accounts::importAuthenticatedAccount,
            submitCallback = auth::submitManualCallback,
            cancelAuthentication = auth::cancelOAuthFlow,
            dispatcher = get<AppDispatchers>().io
        ).also { service ->
            AppLifecycle.register(
                AppCloseable.of("AccountAuthentication", priority = 82, timeoutMs = 2000L) {
                    service.closeAndJoin()
                }
            )
        }
    }

    single<TokenRenewalService> {
        val auth = get<GoogleAuthService>()
        val credentials = get<OfficialCredentialsStore>()
        TokenRenewalManager(
            accountStore = get(),
            refreshTokens = auth::refreshAccessToken,
            readExternalAccount = credentials::importAccount,
            dispatcher = get<AppDispatchers>().io
        ).also { service ->
            AppLifecycle.register(
                AppCloseable.of("TokenRenewal", priority = 83, timeoutMs = 2000L) {
                    service.closeAndJoin()
                }
            )
        }
    }

    single<AccountSwitchService> {
        val config = get<ConfigStore>()
        val proxy = get<LocalProxyServer>()
        HotSwitchCoordinator(
            accountStore = get(),
            credentialOperations = get(),
            customHostPathsProvider = { config.currentConfig.customHostPaths },
            proxyPortProvider = { proxy.actualPort.value },
            googleAuthService = get(),
            hostOperations = get(),
            crossProcessLock = CrossProcessAccountSwitchLock()
        )
    }

    single<ClaudeScreening> {
        ClaudeScreeningService(
            accountStore = get(),
            googleAuthService = get(),
            screeningPort = get(),
            dispatcher = get<AppDispatchers>().io
        ).also { service ->
            AppLifecycle.register(
                AppCloseable.of("ClaudeScreening", priority = 84, timeoutMs = 2000L) {
                    service.closeAndJoin()
                }
            )
        }
    }

    single<com.yuzhiqiang.antigravity.contracts.app.account.AccountWakeServiceContract> {
        com.yuzhiqiang.antigravity.services.account.AccountWakeService(
            googleAuthService = get(),
            wakePort = get(),
            quotaService = get<QuotaPoller>(),
            accountStore = get(),
            dispatcher = get<AppDispatchers>().io
        ).also { service ->
            AppLifecycle.register(
                AppCloseable.of("AccountWakeService", priority = 83, timeoutMs = 2000L) {
                    service.closeAndJoin()
                }
            )
        }
    }

    single<HostObservationService> {
        val accounts = get<HostAccountService>()
        val poller = get<QuotaPoller>()
        val host = get<HostService>()
        HostObservationRuntime(
            events = HostEventHub.events,
            startWatchers = { HostFileWatcher.start(); HostProcessWatcher.start() },
            stopWatchers = { try { HostFileWatcher.stop() } finally { HostProcessWatcher.stop() } },
            syncAccounts = { accounts.syncHostAccounts().join() },
            refreshActiveAccounts = poller::refreshActiveAccountsNow,
            hostService = host,
            onHostProcessExited = { ActivityRecorder.resetActiveSessions() },
            dispatcher = get<AppDispatchers>().io
        ).also { runtime ->
            AppLifecycle.register(
                AppCloseable.of("HostObservationRuntime", priority = 90, timeoutMs = 2000L) {
                    runtime.closeAndJoin()
                }
            )
        }
    }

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
            AppLifecycle.register(
                AppCloseable.of("HostAccountService", priority = 85, timeoutMs = 2000L) {
                    service.closeAndJoin()
                }
            )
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
            snapshotStore = FileQuotaSnapshotStore(configStore.configFile.parentFile),
            onAccountSnapshotUpdated = { snapshot ->
                if (snapshot.tier != AccountTier.FREE) {
                    pollerScope.launch(Dispatchers.IO) {
                        accountStore.updateAccountTier(snapshot.accountId, snapshot.tier)
                    }
                }
                if (snapshot.proChannelTier == com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.PROMO_GEMINI_ONLY) {
                    pollerScope.launch(Dispatchers.IO) {
                        accountStore.updateClaudeStatus(snapshot.accountId, com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RESTRICTED)
                    }
                } else if (snapshot.proChannelTier.hasClaudeAccess) {
                    pollerScope.launch(Dispatchers.IO) {
                        val currentAccount = accountStore.accountsState.value.firstOrNull { it.id == snapshot.accountId }
                        if (currentAccount?.claudeStatus == com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RESTRICTED) {
                            accountStore.updateClaudeStatus(snapshot.accountId, com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.AVAILABLE)
                        }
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
    single<QuotaService> { get<QuotaPoller>() }

    single<PoolAccountOperations> {
        DefaultPoolAccountOperations(
            accountStore = get(),
            googleAuthService = get(),
            hostActiveState = get()
        )
    }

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
            AppLifecycle.register(
                AppCloseable.of("AccountQuotaRuntime", priority = 77, timeoutMs = 2000L) {
                    runtime.closeAndJoin()
                }
            )
        }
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
            restartProxy = server::restart,
            applyOutboundProxy = { PlatformNetworkConfig.applyOutboundProxy(it) },
            testProxy = { ConnectionTester.testOutboundProxy(it) },
            inspectProxy = {
                PlatformNetworkConfig.inspectOutboundProxy(
                    it,
                    uri = URI("https://daily-cloudcode-pa.googleapis.com")
                )
            },
            applyPricingSource = { pricing.setCustomPricingSource(it) }
        )
    }

    single {
        val repository = get<SessionRepository>()
        SessionRefreshRuntime(
            syncSessions = { repository.syncSessions(false) },
            dispatcher = get<AppDispatchers>().io
        ).also { runtime ->
            AppLifecycle.register(
                AppCloseable.of("SessionRefreshRuntime", priority = 79, timeoutMs = 2000L) {
                    runtime.closeAndJoin()
                }
            )
        }
    }

    single<ModelService> {
        val accounts = get<AccountStore>()
        val auth = get<GoogleAuthService>()
        val hostActiveState = get<HostActiveStateHolder>()
        DefaultModelService(
            rawCatalog = OfficialCatalogProbe::getFormattedRawJson,
            modifiedCatalog = OfficialCatalogProbe::getFormattedModifiedJson,
            configStore = get(),
            accounts = accounts.accountsState,
            catalogUpdates = OfficialCatalogProbe.officialModelsFlow,
            activeAccount = {
                val hostEmail = hostActiveState.appCliActiveEmail.value
                    ?: hostActiveState.ideActiveEmail.value
                if (!hostEmail.isNullOrBlank()) {
                    accounts.accountsState.value.firstOrNull { it.email.equals(hostEmail, ignoreCase = true) }
                        ?: accounts.currentActiveAccount()
                } else {
                    accounts.currentActiveAccount()
                }
            },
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
        DefaultSessionService(
            get(),
            get(),
            get(),
            get<AccountStore>().accountsState,
            OfficialCatalogProbe.officialModelsFlow
        )
    }
}
