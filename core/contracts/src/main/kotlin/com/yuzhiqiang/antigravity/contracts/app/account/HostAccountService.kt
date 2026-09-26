package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow

interface HostAccountService {
    val appCliActiveEmail: StateFlow<String?>
    val ideActiveEmail: StateFlow<String?>
    fun syncHostAccounts(): Job
    fun prepareForSwitch(appCli: Boolean, ide: Boolean)
    fun currentHostActiveAccounts(): List<AccountInfo>
}
