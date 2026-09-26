package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.account.AccountSwitchService
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchReport
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.MutableStateFlow

internal class FakeAccountSwitchService : AccountSwitchService {
    override val isSwitching = MutableStateFlow(false)
    override val ideActiveAccount = MutableStateFlow<AccountInfo?>(null)
    val request = CompletableDeferred<List<Any>>()

    override suspend fun switchAccountWithRestart(
        targetAccount: AccountInfo,
        applyToIde: Boolean,
        applyToAppCli: Boolean,
        restartIde: Boolean,
        restartApp: Boolean,
        progressCallback: ((String) -> Unit)?
    ): Result<AccountSwitchReport> {
        request.complete(listOf(targetAccount, applyToIde, applyToAppCli, restartIde, restartApp))
        return Result.failure(IllegalStateException("test switch failure"))
    }
}
