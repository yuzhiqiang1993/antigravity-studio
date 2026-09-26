package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.account.TokenRenewalService
import kotlinx.coroutines.CompletableDeferred

internal class FakeTokenRenewalService : TokenRenewalService {
    val requestedEmail = CompletableDeferred<String>()
    override fun start() = Unit
    override suspend fun refreshAccount(email: String): Result<Unit> {
        requestedEmail.complete(email)
        return Result.success(Unit)
    }
    override suspend fun refreshAllNow(): Result<Int> = Result.success(0)
}
