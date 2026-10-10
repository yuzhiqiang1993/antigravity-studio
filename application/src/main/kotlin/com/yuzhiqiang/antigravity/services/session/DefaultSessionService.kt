package com.yuzhiqiang.antigravity.services.session

import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withContext

/**
 * 会话管理服务默认实现。
 *
 * 聚合底层 [SessionRepository] 会话持久化仓储与 [SessionRefreshRuntime] 定时刷新运行时，
 * 为 UI 表现层提供跨页面的会话数据源、自动刷新调度控制以及 AI 会话标题提炼模型配置。
 *
 * 架构特性：
 * - 采用 Kotlin 接口委托语法（`by repository`）实现仓储能力的透明转发与按需解耦。
 * - 异步修改配置派发至 [Dispatchers.IO]。
 *
 * @param repository 底层会话仓储
 * @param configStore 配置仓储
 * @param refreshRuntime 会话后台刷新运行时
 * @param accounts 账号列表状态流
 * @param officialModels 官方模型状态流
 */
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
