package com.yuzhiqiang.antigravity.ui.session.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

/**
 * 会话管理主屏 ViewModel。
 * 通过 [SessionService] 消费应用能力，共享委托由装配入口注入。
 */
class SessionViewModel(
    val sessionService: SessionService,
    dispatchers: AppDispatchers = DefaultAppDispatchers(),
    platform: DesktopPlatform,
    delegate: SessionDelegate? = null,
    private val scope: CoroutineScope? = null
) : ViewModel() {

    private val delegate = delegate ?: SessionDelegate(
        scope = scope ?: viewModelScope,
        sessionService = sessionService,
        dispatchers = dispatchers,
        platform = platform
    )

    val uiState: StateFlow<SessionUiState> get() = delegate.uiState
    val config: StateFlow<AppConfig> get() = sessionService.config
    val accounts: StateFlow<List<AccountInfo>> get() = sessionService.accounts
    val officialModels: StateFlow<List<OfficialCatalogModel>> get() = sessionService.officialModels

    fun onIntent(intent: SessionIntent) = delegate.onIntent(intent)

    fun updateAiTitleModel(model: String) {
        (scope ?: viewModelScope).launch(Dispatchers.IO) {
            sessionService.updateAiTitleModel(model)
        }
    }
}
