package com.yuzhiqiang.antigravity.studio.di

import com.yuzhiqiang.antigravity.contracts.app.account.AccountPoolService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.ClaudeScreeningPort
import com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter
import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.core.lifecycle.AppCloseable
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.data.network.AccountHttpClientRegistry
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.host.credentials.HostAccountDetector
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.screening.DefaultClaudeScreeningPort
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.contracts.port.AccountWakePort
import com.yuzhiqiang.antigravity.proxy.wake.DefaultAccountWakePort
import com.yuzhiqiang.antigravity.services.proxy.I18nProxyMessageFormatter
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import org.koin.dsl.module

val proxyModule = module {
    single<ClaudeScreeningPort> {
        DefaultClaudeScreeningPort(
            clientProvider = AccountHttpClientRegistry::getApiClient
        )
    }

    single<AccountWakePort> {
        DefaultAccountWakePort(
            clientProvider = AccountHttpClientRegistry::getApiClient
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
    single<AccountPoolService> { get<AccountPoolManager>() }

    single<ProxyMessageFormatter> {
        I18nProxyMessageFormatter(get<ConfigRepository>())
    }

    single {
        LocalProxyServer(
            configRepository = get<ConfigStore>(),
            modelRegistryPort = get(),
            accountPoolManager = get(),
            messageFormatter = get(),
            externalFallbackEmailProvider = {
                HostAccountDetector.detectSharedExternalProfile()?.email
            },
            gatewayClientProvider = AccountHttpClientRegistry::getGatewayClient
        ).also { server ->
            AppLifecycle.register(
                // drain(2s) + cleanupEngine(3s) 最坏需 5s；预算不足会被判定超时并跳过，导致引擎残留。
                AppCloseable.of("LocalProxyServer", priority = 80, timeoutMs = 6000L) {
                    server.stop()
                }
            )
        }
    }
}
