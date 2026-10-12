package com.yuzhiqiang.antigravity.studio.di

import com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort
import com.yuzhiqiang.antigravity.contracts.port.UpdateDownloaderPort
import com.yuzhiqiang.antigravity.contracts.port.UsageScannerPort
import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.core.lifecycle.AppCloseable
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository
import com.yuzhiqiang.antigravity.data.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.data.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.data.session.title.SessionAiTitleService
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.storage.WindowStateStore
import com.yuzhiqiang.antigravity.data.update.AppUpdateDownloader
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import org.koin.dsl.module

val dataModule = module {
    single<AppDispatchers> { DefaultAppDispatchers() }

    single {
        ConfigStore(
            onConfigChanged = get<ModelRegistryPort>()::updateConfig
        )
    }
    single<ConfigRepository> { get<ConfigStore>() }

    single {
        WindowStateStore(
            fallbackInitialState = get<ConfigStore>().currentConfig.windowState
        )
    }

    single {
        AccountStore(
            readExternalAccount = get<OfficialCredentialsStore>()::importAccount
        )
    }
    single<AccountRepository> { get<AccountStore>() }
    single<AccountPersistence> { get<AccountStore>() }

    single {
        val registry = get<ModelRegistryPort>()
        UsageRepository(
            scanner = get<UsageScannerPort>(),
            identityRegistryProvider = registry::snapshot,
            identityRegistryRevisionProvider = { registry.revision }
        )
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
        GoogleAuthService(openBrowser = { url ->
            com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService.openBrowser(url)
        }).also { service ->
            AppLifecycle.register(
                AppCloseable.of("GoogleAuthService", priority = 50, timeoutMs = 2000L) {
                    service.close()
                }
            )
        }
    }
    single<AccountTokenRefresher> { get<GoogleAuthService>() }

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
            },
            claudeStatusUpdateCallback = { accountId, status ->
                accountStore.updateClaudeStatus(accountId, status)
            }
        )
    }

    single {
        SessionAiTitleService(
            accountStore = get(),
            googleAuthService = get(),
            configStore = get(),
            readExternalAccount = get<OfficialCredentialsStore>()::importAccount
        )
    }

    single<UpdateDownloaderPort> {
        AppUpdateDownloader
    }
}
