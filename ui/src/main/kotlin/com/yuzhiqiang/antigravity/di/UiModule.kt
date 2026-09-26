package com.yuzhiqiang.antigravity.di

import com.yuzhiqiang.antigravity.core.lifecycle.AppCloseable
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.ui.presentation.*
import org.koin.core.module.dsl.viewModel
import org.koin.dsl.module

/**
 * UI 表现层与 ViewModel Koin DI 模块。
 * 纯净模块定义，不含任何静态注册副作用，对底层持久化数据库零感知。
 */
val uiModule = module {
    single {
        UiNotificationCenter().also { center ->
            UiEventBus.initialize(center)
        }
    }
    single {
        AppRuntime(
            configStore = get(),
            accountStore = get(),
            googleAuthService = get(),
            accountPoolManager = get(),
            proxyServer = get(),
            quotaPoller = get(),
            accountQuotaRuntime = get(),
            hostActiveState = get(),
            usageRepository = get(),
            sessionRepository = get(),
            activityRepository = get(),
            activityService = get()
        ).also { runtime ->
            AppLifecycle.register(
                AppCloseable.of("AppRuntime", priority = 100) {
                    runtime.closeAndJoin()
                }
            )
        }
    }
    viewModel {
        val runtime: AppRuntime = get()
        AppShellViewModel(
            configStore = get(),
            doctorEngine = get(),
            runtime = runtime,
            updateDelegate = runtime.updateDelegate
        )
    }
    viewModel {
        val runtime: AppRuntime = get()
        SettingsViewModel(
            configStore = get(),
            proxyServer = get(),
            usageRepository = get(),
            notificationCenter = get(),
            activityRepository = get(),
            updateDelegate = runtime.updateDelegate
        )
    }
    viewModel {
        UsageViewModel(runtime = get())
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
        com.yuzhiqiang.antigravity.session.ui.presentation.SessionViewModel(
            sessionService = get(),
            delegate = get<AppRuntime>().sessionDelegate
        )
    }
    viewModel {
        HostViewModel(runtime = get())
    }
    viewModel {
        AccountViewModel(runtime = get())
    }
    viewModel {
        ModelViewModel(runtime = get())
    }
}
