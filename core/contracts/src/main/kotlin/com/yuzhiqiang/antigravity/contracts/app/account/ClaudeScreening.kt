package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.*
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow

interface ClaudeScreening {
    val progress: StateFlow<ClaudeScreeningProgress>
    val catalogUpdates: StateFlow<List<OfficialCatalogModel>>
    fun getAvailableClaudeModels(): List<ClaudeModelOption>
    suspend fun fetchOfficialClaudeModels(account: AccountInfo? = null): Result<List<ClaudeModelOption>>
    fun prepareScreening(accounts: List<AccountInfo>, defaultRounds: Int = 3,
                         modelCount: Int = getAvailableClaudeModels().size.coerceAtLeast(1))
    fun toggleAccountSelection(accountId: String, isSelected: Boolean)
    fun setAllSelected(selected: Boolean)
    fun startScreening(accounts: List<AccountInfo>, selectedModels: List<ClaudeModelOption> = getAvailableClaudeModels(),
                       rounds: Int = 3, concurrency: Int = 2,
                       onComplete: ((successCount: Int, failedCount: Int) -> Unit)? = null): Job?
    fun stopScreening()
    suspend fun applyScreeningResults(): Result<Int>
}
