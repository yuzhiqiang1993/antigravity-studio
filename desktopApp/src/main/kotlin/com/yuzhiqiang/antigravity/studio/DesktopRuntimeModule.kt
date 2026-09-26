package com.yuzhiqiang.antigravity.studio

import com.yuzhiqiang.antigravity.core.lifecycle.AppCloseable
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.services.session.SessionRefreshRuntime
import com.yuzhiqiang.antigravity.ui.presentation.AppRuntime
import org.koin.dsl.module

/** Desktop is the composition root for engine capabilities and shared presentation state. */
val desktopRuntimeModule = module {
    single {
        val sessionRefreshRuntime = get<SessionRefreshRuntime>()
        val config = get<com.yuzhiqiang.antigravity.data.storage.ConfigStore>()
        AppRuntime(
            configStore = config,
            accountStore = get(),
            authenticationService = get(),
            hotSwitchCoordinator = get(),
            tokenRenewalManager = get(),
            accountPoolManager = get(),
            proxyServer = get(),
            quotaPoller = get(),
            accountQuotaRuntime = get(),
            hostAccountService = get(),
            hostObservationService = get(),
            claudeScreeningService = get(),
            usageService = get(),
            usageRuntime = get(),
            sessionService = get(),
            startSessionRefresh = sessionRefreshRuntime::start,
            configureNetwork = { com.yuzhiqiang.antigravity.network.PlatformNetworkConfig.applyOutboundProxy(config.currentConfig.outboundProxy) },
            activityRepository = get(),
            activityService = get(),
            updateService = get(),
            modelService = get(),
            hostService = get()
        ).also { runtime ->
            AppLifecycle.register(
                AppCloseable.of("AppRuntime", priority = 100) {
                    runtime.closeAndJoin()
                }
            )
        }
    }
}
