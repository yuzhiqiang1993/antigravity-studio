package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.account.ClaudeScreening
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.*
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow

internal class FakeClaudeScreening : ClaudeScreening {
    var request: Triple<List<AccountInfo>, List<ClaudeModelOption>, Int>? = null
    var completion: ((Int, Int) -> Unit)? = null
    var stopCount = 0
    override val progress = MutableStateFlow(ClaudeScreeningProgress())
    override val catalogUpdates = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
    override fun getAvailableClaudeModels() = emptyList<ClaudeModelOption>()
    override suspend fun fetchOfficialClaudeModels(account: AccountInfo?) = Result.success(getAvailableClaudeModels())
    override fun prepareScreening(accounts: List<AccountInfo>, defaultRounds: Int, modelCount: Int) = Unit
    override fun toggleAccountSelection(accountId: String, isSelected: Boolean) = Unit
    override fun setAllSelected(selected: Boolean) = Unit
    override fun startScreening(accounts: List<AccountInfo>, selectedModels: List<ClaudeModelOption>,
                                rounds: Int, concurrency: Int,
                                onComplete: ((Int, Int) -> Unit)?): Job? {
        request = Triple(accounts, selectedModels, rounds)
        completion = onComplete
        return Job().apply { complete() }
    }
    override fun stopScreening() { stopCount++ }
    override suspend fun applyScreeningResults() = Result.success(0)
}
