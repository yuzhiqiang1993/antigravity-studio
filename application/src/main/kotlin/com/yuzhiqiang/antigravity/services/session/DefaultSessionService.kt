package com.yuzhiqiang.antigravity.services.session

import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withContext

/** Shares the repository and engine-owned refresh runtime with every page. */
class DefaultSessionService(
    repository: SessionRepository,
    private val configStore: ConfigRepository,
    private val refreshRuntime: SessionRefreshRuntime,
    override val accounts: StateFlow<List<AccountInfo>>,
    override val officialModels: StateFlow<List<OfficialCatalogModel>>
) : SessionService, SessionRepository by repository {
    override val config get() = configStore.configState
    override val autoRefreshInterval = refreshRuntime.autoRefreshInterval
    override val backgroundRefresh = refreshRuntime.backgroundRefresh
    override fun setAutoRefreshInterval(seconds: Int) = refreshRuntime.setAutoRefreshInterval(seconds)

    override suspend fun updateAiTitleModel(model: String) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(aiTitleModel = model) }
    }
}
