package com.yuzhiqiang.antigravity.session.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.session.domain.repository.SessionRepository
import com.yuzhiqiang.antigravity.ui.presentation.AppRuntime
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

/**
 * 会话管理主屏 ViewModel。
 * 直接依赖 [SessionRepository]、[ConfigStore]、[AccountStore]，摆脱对 [AppViewModel] 的依赖。
 */
class SessionViewModel(
    val sessionRepository: SessionRepository,
    val configStore: ConfigStore,
    val accountStore: AccountStore,
    dispatchers: AppDispatchers = DefaultAppDispatchers(),
    delegate: SessionDelegate? = null,
    runtime: AppRuntime? = null
) : ViewModel() {

    constructor(runtime: AppRuntime) : this(
        sessionRepository = runtime.sessionRepository,
        configStore = runtime.configStore,
        accountStore = runtime.accountStore,
        delegate = runtime.sessionDelegate,
        runtime = runtime
    )

    private val delegate = delegate ?: SessionDelegate(
        scope = viewModelScope,
        sessionRepository = sessionRepository,
        dispatchers = dispatchers
    )

    val uiState: StateFlow<SessionUiState> get() = delegate.uiState
    val config: StateFlow<AppConfig> get() = configStore.configState
    val accounts: StateFlow<List<AccountInfo>> get() = accountStore.accountsState
    val officialModels: StateFlow<List<OfficialCatalogModel>> get() = OfficialCatalogProbe.officialModelsFlow

    fun onIntent(intent: SessionIntent) = delegate.onIntent(intent)

    fun updateAiTitleModel(model: String) {
        viewModelScope.launch(Dispatchers.IO) {
            configStore.updateConfig { it.copy(aiTitleModel = model) }
        }
    }
}
