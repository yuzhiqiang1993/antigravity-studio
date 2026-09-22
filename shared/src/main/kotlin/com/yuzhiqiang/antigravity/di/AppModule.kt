package com.yuzhiqiang.antigravity.di

import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.doctor.engine.DoctorEngine
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.ui.presentation.AppViewModel
import org.koin.core.module.dsl.viewModel
import org.koin.dsl.module

import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager

val appModule = module {
    single<AppDispatchers> { DefaultAppDispatchers() }
    single { ConfigStore() }
    single { AccountStore() }
    single { UsageRepository() }
    single { GoogleAuthService() }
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
    single { LocalProxyServer(get(), get()) }
    single { DoctorEngine(get(), get()) }
    single<com.yuzhiqiang.antigravity.session.domain.repository.SessionRepository> {
        com.yuzhiqiang.antigravity.session.data.repository.SessionRepositoryImpl(
            dispatchers = get(),
            accountStore = get(),
            googleAuthService = get(),
            configStore = get()
        )
    }
    viewModel {
        AppViewModel(
            configStore = get(),
            accountPoolManager = get(),
            proxyServer = get(),
            doctorEngine = get(),
            accountStore = get(),
            googleAuthService = get(),
            quotaFetchService = get(),
            usageRepository = get(),
            sessionRepository = get()
        )
    }
    viewModel {
        com.yuzhiqiang.antigravity.ui.presentation.UsageViewModel(
            usageRepository = get(),
            configStore = get()
        )
    }
    viewModel {
        com.yuzhiqiang.antigravity.ui.presentation.ActivityViewModel(
            configStore = get()
        )
    }
    viewModel {
        com.yuzhiqiang.antigravity.ui.presentation.UpdateViewModel(
            configStore = get()
        )
    }
    viewModel {
        com.yuzhiqiang.antigravity.session.ui.presentation.SessionViewModel(
            sessionRepository = get()
        )
    }
    viewModel {
        com.yuzhiqiang.antigravity.ui.presentation.HostViewModel(
            configStore = get(),
            proxyServer = get()
        )
    }
    viewModel {
        com.yuzhiqiang.antigravity.ui.presentation.AccountViewModel(
            configStore = get(),
            accountStore = get(),
            googleAuthService = get(),
            accountPoolManager = get(),
            quotaFetchService = get()
        )
    }
    viewModel {
        com.yuzhiqiang.antigravity.ui.presentation.ModelViewModel(
            configStore = get(),
            accountStore = get(),
            googleAuthService = get()
        )
    }
}
