package com.yuzhiqiang.antigravity.contracts.fixtures

import com.yuzhiqiang.antigravity.contracts.app.account.AccountWakeServiceContract
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeProgress
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeTarget
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

class FakeAccountWakeService : AccountWakeServiceContract {
    override val progress = MutableStateFlow(AccountWakeProgress())
    var stopCount = 0
    var lastStartArgs: Triple<List<AccountInfo>, Set<AccountWakeTarget>, Int>? = null

    override fun prepareWakeup(accounts: List<AccountInfo>) = Unit
    override fun toggleAccountSelection(accountId: String, isSelected: Boolean) = Unit
    override fun setAllSelected(selected: Boolean) = Unit
    override fun setAccountsSelected(accountIds: Collection<String>, selected: Boolean) = Unit
    override fun selectOnlyInactive(
        accounts: List<AccountInfo>,
        inactiveAccountIds: Set<String>,
        scopeAccountIds: Collection<String>?
    ) = Unit

    override fun startWakeup(
        accounts: List<AccountInfo>,
        targets: Set<AccountWakeTarget>,
        concurrency: Int,
        prompt: String,
        geminiModel: String?,
        claudeModel: String?,
        onComplete: ((Int, Int) -> Unit)?
    ): Job? {
        lastStartArgs = Triple(accounts, targets, concurrency)
        onComplete?.invoke(accounts.size, 0)
        return Job().apply { complete() }
    }

    override fun stopWakeup() {
        stopCount++
    }
}
