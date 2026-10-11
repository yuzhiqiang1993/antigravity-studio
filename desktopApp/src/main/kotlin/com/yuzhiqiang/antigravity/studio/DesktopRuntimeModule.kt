package com.yuzhiqiang.antigravity.studio

import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.studio.platform.JvmDesktopPlatform
import com.yuzhiqiang.antigravity.core.lifecycle.AppCloseable
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.services.session.SessionRefreshRuntime
import com.yuzhiqiang.antigravity.ui.presentation.ActivityViewModel
import com.yuzhiqiang.antigravity.ui.presentation.HostViewModel
import com.yuzhiqiang.antigravity.ui.presentation.ModelViewModel
import com.yuzhiqiang.antigravity.ui.presentation.SettingsViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UpdateViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UsageViewModel
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionViewModel
import org.koin.core.module.dsl.viewModel
import org.koin.dsl.module

/** Desktop is the composition root for engine capabilities and shared presentation state. */
val desktopRuntimeModule = module {
    single<DesktopPlatform> { JvmDesktopPlatform() }
    single {
        val sessionRefreshRuntime = get<SessionRefreshRuntime>()
        val config = get<com.yuzhiqiang.antigravity.data.storage.ConfigStore>()
        AppRuntime(
            platform = get(),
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
            accountWakeService = get(),
            usageService = get(),
            usageRuntime = get(),
            sessionService = get(),
            startSessionRefresh = sessionRefreshRuntime::start,
            configureNetwork = { com.yuzhiqiang.antigravity.network.PlatformNetworkConfig.applyOutboundProxy(config.currentConfig.outboundProxy) },
            activityRepository = get(),
            activityService = get(),
            updateService = get(),
            modelService = get(),
            hostService = get(),
            parentSessionQuery = getOrNull()
        ).also { runtime ->
            AppLifecycle.register(
                // 内部会 join 全部子协程，其中代理重启等路径含不可取消段，必须设上限避免退出被永久阻塞。
                AppCloseable.of("AppRuntime", priority = 100, timeoutMs = 6000L) {
                    runtime.closeAndJoin()
                }
            )
        }
    }

    viewModel {
        val runtime: AppRuntime = get()
        runtime.createAppShellViewModel()
    }

    viewModel {
        val runtime: AppRuntime = get()
        SettingsViewModel(
            settingsService = get(),
            updateDelegate = runtime.updateDelegate,
            notificationCenter = get()
        )
    }

    viewModel {
        val runtime: AppRuntime = get()
        UsageViewModel(delegate = runtime.usageDelegate)
    }

    viewModel {
        val runtime: AppRuntime = get()
        ActivityViewModel(
            activityService = get(),
            scope = runtime.scope,
            delegate = runtime.activityDelegate
        )
    }

    viewModel {
        val runtime: AppRuntime = get()
        UpdateViewModel(delegate = runtime.updateDelegate)
    }

    viewModel {
        val runtime: AppRuntime = get()
        SessionViewModel(
            platform = get(),
            sessionService = get(),
            delegate = runtime.sessionDelegate
        )
    }

    viewModel {
        val runtime: AppRuntime = get()
        HostViewModel(
            service = get(),
            hostDelegate = runtime.hostDelegate,
            activityRepository = get()
        )
    }

    viewModel {
        val runtime: AppRuntime = get()
        runtime.createAccountViewModel(get<com.yuzhiqiang.antigravity.contracts.app.settings.SettingsService>()::testOutboundProxy)
    }

    viewModel {
        val runtime: AppRuntime = get()
        ModelViewModel(providerModelDelegate = runtime.providerModelDelegate)
    }

    viewModel {
        val runtime: AppRuntime = get()
        com.yuzhiqiang.antigravity.ui.presentation.RouteTopologyViewModel(
            coordinator = runtime.routeTopologyCoordinator,
            activityRepository = runtime.activityRepository
        )
    }
}
