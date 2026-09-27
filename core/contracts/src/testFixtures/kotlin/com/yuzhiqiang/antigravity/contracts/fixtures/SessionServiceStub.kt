package com.yuzhiqiang.antigravity.contracts.fixtures

import com.yuzhiqiang.antigravity.contracts.app.session.SessionRefreshState
import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.flow.MutableStateFlow

/** Adds inert application state to the legacy repository integration fixtures. */
class SessionServiceStub(repository: SessionRepository) : SessionService, SessionRepository by repository {
    override val config = MutableStateFlow(AppConfig())
    override val accounts = MutableStateFlow<List<AccountInfo>>(emptyList())
    override val officialModels = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
    override val autoRefreshInterval = MutableStateFlow(60)
    override val backgroundRefresh = MutableStateFlow(SessionRefreshState())
    override fun setAutoRefreshInterval(seconds: Int) { autoRefreshInterval.value = seconds.coerceAtLeast(0) }
    override suspend fun updateAiTitleModel(model: String) { config.value = config.value.copy(aiTitleModel = model) }
}
