package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeModelOption
import kotlinx.coroutines.flow.StateFlow

fun interface ClaudeTestExecutor {
    suspend fun executeRound(
        account: AccountInfo,
        model: ClaudeModelOption,
        round: Int,
        totalRounds: Int,
        token: String,
        projectId: String
    ): Result<Unit>
}

interface ClaudeScreeningPort {
    val officialModelsFlow: StateFlow<List<OfficialCatalogModel>>
    val lastParsedModels: List<OfficialCatalogModel>
    val testExecutor: ClaudeTestExecutor
    suspend fun fetchOfficialModels(
        account: AccountInfo,
        tokenRefreshCallback: suspend (String) -> Result<String>
    ): Result<List<OfficialCatalogModel>>
    suspend fun resolveProjectId(account: AccountInfo, token: String): String
}

