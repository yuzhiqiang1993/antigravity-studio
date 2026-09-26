package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchReport
import kotlinx.coroutines.flow.StateFlow

interface AccountSwitchService {
    val isSwitching: StateFlow<Boolean>
    val ideActiveAccount: StateFlow<AccountInfo?>

    suspend fun switchAccountWithRestart(
        targetAccount: AccountInfo,
        applyToIde: Boolean = true,
        applyToAppCli: Boolean = true,
        restartIde: Boolean = true,
        restartApp: Boolean = true,
        progressCallback: ((phase: String) -> Unit)? = null
    ): Result<AccountSwitchReport>
}
