package com.yuzhiqiang.antigravity.contracts.app.session

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.flow.StateFlow

/** Session-page capabilities backed by the application's existing state. */
interface SessionService : SessionRepository {
    val config: StateFlow<AppConfig>
    val accounts: StateFlow<List<AccountInfo>>
    val officialModels: StateFlow<List<OfficialCatalogModel>>

    suspend fun updateAiTitleModel(model: String)
}
