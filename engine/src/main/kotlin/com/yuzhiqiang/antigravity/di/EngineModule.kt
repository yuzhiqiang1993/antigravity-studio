package com.yuzhiqiang.antigravity.di

import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.core.lifecycle.AppCloseable
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.data.activity.ActivityRepository
import com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.storage.WindowStateStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.doctor.engine.DoctorEngine
import com.yuzhiqiang.antigravity.network.AccountHttpClientRegistry
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.events.HostFileWatcher
import com.yuzhiqiang.antigravity.services.events.HostProcessWatcher
import com.yuzhiqiang.antigravity.services.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.session.data.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.session.data.sync.SessionHostSyncService
import com.yuzhiqiang.antigravity.session.domain.repository.SessionRepository
import org.koin.dsl.module

/**
 * 引擎领域核心服务 Koin DI 模块。
 * 纯净模块定义，不含任何静态注册副作用。
 */
val engineModule = module {
    single<AppDispatchers> { DefaultAppDispatchers() }
    single { ConfigStore() }
    single {
        WindowStateStore(
            fallbackInitialState = get<ConfigStore>().currentConfig.windowState
        )
    }
    single { AccountStore() }
    single { UsageRepository() }
    single<ActivityRepository> { DefaultActivityRepository() }
    single {
        GoogleAuthService().also { service ->
            AppLifecycle.register(
                AppCloseable.of("GoogleAuthService", priority = 50) {
                    service.close()
                }
            )
        }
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
    single { AccountPoolManager(get(), get(), get()) }
    single {
        LocalProxyServer(get(), get()).also { server ->
            AppLifecycle.register(
                AppCloseable.of("LocalProxyServer", priority = 80, timeoutMs = 2000L) {
                    server.stop()
                }
            )
        }
    }
    single { DoctorEngine(get(), get()) }
    single<SessionRepository> {
        SessionRepositoryImpl(
            dispatchers = get(),
            accountStore = get(),
            googleAuthService = get(),
            configStore = get()
        )
    }
}

/**
 * 注册底层引擎全局资源清理钩子。
 * 独立于 Koin Module 初始化，显式调度，零副作用。
 */
fun registerEngineCloseables() {
    AppLifecycle.register(
        AppCloseable.of("HostFileWatcher", priority = 90) {
            HostFileWatcher.stop()
        }
    )
    AppLifecycle.register(
        AppCloseable.of("HostProcessWatcher", priority = 90) {
            HostProcessWatcher.stop()
        }
    )
    AppLifecycle.register(
        AppCloseable.of("ActivityStatisticsWorker", priority = 75, timeoutMs = 1000L) {
            ActivityStatisticsWorker.flush()
        }
    )
    AppLifecycle.register(
        AppCloseable.of("ActivityDatabaseManager", priority = 70, timeoutMs = 2000L) {
            ActivityDatabaseManager.close()
        }
    )
    AppLifecycle.register(
        AppCloseable.of("StudioHttpClientFactory", priority = 40) {
            StudioHttpClientFactory.closeAll()
        }
    )
    AppLifecycle.register(
        AppCloseable.of("AccountHttpClientRegistry", priority = 40) {
            AccountHttpClientRegistry.closeAll()
        }
    )
    AppLifecycle.register(
        AppCloseable.of("SessionHostSyncService", priority = 30) {
            SessionHostSyncService.close()
        }
    )
}

fun registerDefaultAppCloseables() = registerEngineCloseables()
