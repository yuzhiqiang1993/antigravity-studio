package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeProgress
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeTarget
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow

interface AccountWakeServiceContract {
    val progress: StateFlow<AccountWakeProgress>

    fun prepareWakeup(accounts: List<AccountInfo>)
    fun toggleAccountSelection(accountId: String, isSelected: Boolean)
    fun setAllSelected(selected: Boolean)
    fun setAccountsSelected(accountIds: Collection<String>, selected: Boolean)
    fun selectOnlyInactive(
        accounts: List<AccountInfo>,
        inactiveAccountIds: Set<String>,
        scopeAccountIds: Collection<String>? = null
    )

    fun startWakeup(
        accounts: List<AccountInfo>,
        targets: Set<AccountWakeTarget>,
        concurrency: Int,
        prompt: String = "hi，你是什么模型",
        geminiModel: String? = null,
        claudeModel: String? = null,
        onComplete: ((successCount: Int, failedCount: Int) -> Unit)? = null
    ): Job?

    fun stopWakeup()
}
