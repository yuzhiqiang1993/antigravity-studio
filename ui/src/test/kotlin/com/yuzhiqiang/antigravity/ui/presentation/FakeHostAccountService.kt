package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.account.HostAccountService
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow

internal class FakeHostAccountService : HostAccountService {
    override val appCliActiveEmail = MutableStateFlow<String?>(null)
    override val ideActiveEmail = MutableStateFlow<String?>(null)
    var syncCount = 0
    var preparedTargets: Pair<Boolean, Boolean>? = null
    var activeAccounts = emptyList<AccountInfo>()
    override fun syncHostAccounts(): Job {
        syncCount++
        return Job().apply { complete() }
    }
    override fun prepareForSwitch(appCli: Boolean, ide: Boolean) {
        preparedTargets = appCli to ide
    }
    override fun currentHostActiveAccounts() = activeAccounts
}
