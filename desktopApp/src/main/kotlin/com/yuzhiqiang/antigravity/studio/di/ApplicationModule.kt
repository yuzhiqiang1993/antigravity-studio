package com.yuzhiqiang.antigravity.studio.di

import com.yuzhiqiang.antigravity.core.lifecycle.AppCloseable
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.data.network.AccountHttpClientRegistry
import com.yuzhiqiang.antigravity.host.session.sync.SessionHostSyncService
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import org.koin.dsl.module

/**
 * 应用领域核心服务 Koin 组合根模块。
 * 聚合 [dataModule]、[hostModule]、[proxyModule] 与 [applicationServiceModule]。
 */
val applicationModule = module {
    includes(
        dataModule,
        hostModule,
        proxyModule,
        applicationServiceModule
    )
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
    AppLifecycle.register(
        AppCloseable.of("PortHostTracker", priority = 72, timeoutMs = 1000L) {
            com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.close()
        }
    )
}

fun registerDefaultAppCloseables() = registerEngineCloseables()
