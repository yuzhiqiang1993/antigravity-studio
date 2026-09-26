package com.yuzhiqiang.antigravity.services.session

import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withContext

/** Transitional composition with no additional repository, collector or lifecycle. */
class DefaultSessionService(
    repository: SessionRepository,
    private val configStore: ConfigStore,
    override val accounts: StateFlow<List<AccountInfo>>,
    override val officialModels: StateFlow<List<OfficialCatalogModel>>
) : SessionService, SessionRepository by repository {
    override val config get() = configStore.configState

    override suspend fun updateAiTitleModel(model: String) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(aiTitleModel = model) }
    }
}
