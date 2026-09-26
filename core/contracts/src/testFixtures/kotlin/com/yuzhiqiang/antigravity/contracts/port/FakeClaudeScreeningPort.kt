package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeModelOption
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

class FakeClaudeScreeningPort(
    initialModels: List<OfficialCatalogModel> = emptyList(),
    override var testExecutor: ClaudeTestExecutor = ClaudeTestExecutor { _, _, _, _, _, _ -> Result.success(Unit) }
) : ClaudeScreeningPort {
    val flow = MutableStateFlow(initialModels)
    override val officialModelsFlow: StateFlow<List<OfficialCatalogModel>> = flow
    override val lastParsedModels: List<OfficialCatalogModel> get() = flow.value

    override suspend fun fetchOfficialModels(
        account: AccountInfo,
        tokenRefreshCallback: suspend (String) -> Result<String>
    ): Result<List<OfficialCatalogModel>> = Result.success(flow.value)

    override suspend fun resolveProjectId(account: AccountInfo, token: String): String = "fake-project"
}

