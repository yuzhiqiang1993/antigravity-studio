package com.yuzhiqiang.antigravity.services.activity

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.contracts.port.LiveActivityBuffer
import com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.HostToolExecution
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withContext

/**
 * 请求活动日志与实时监控服务默认实现。
 *
 * 整合底层 [ActivityRepository] 历史持久化存储、[LiveActivityBuffer] 内存环形活跃缓冲区、
 * [SessionActivityProbe] 宿主工具调用探针以及定价计算逻辑，向 UI 层提供实时调用流与历史活动日志检索。
 *
 * 采用 Kotlin 接口委托（`by repository`）实现仓储能力的轻量复用，CPU 密集型成本估算统一派发至 [Dispatchers.Default]。
 *
 * @param repository 活动日志持久化仓储
 * @param configStore 配置仓储
 * @param officialModels 官方模型状态流
 * @param liveActivityBuffer 实时活动环形内存缓冲区
 * @param sessionActivityProbe 宿主会话工具调用探测器
 * @param pricingRevisions 价格版本变更流
 * @param estimateCost 单条活动成本估算函数
 */
class DefaultActivityService(
    repository: ActivityRepository,
    private val configStore: ConfigRepository,
    override val officialModels: StateFlow<List<OfficialCatalogModel>>,
    private val liveActivityBuffer: LiveActivityBuffer,
    private val sessionActivityProbe: SessionActivityProbe = SessionActivityProbe.NO_OP,
    override val pricingRevisions: Flow<Long> = flowOf(0L),
    private val estimateCost: (ActivityLog) -> ActivityCostEstimate? = { null }
) : ActivityService, ActivityRepository by repository {
    override suspend fun estimateCosts(logs: List<ActivityLog>) = withContext(Dispatchers.Default) {
        buildMap {
            for (log in logs) estimateCost(log)?.let { put(log.id, it) }
        }
    }

    override val config get() = configStore.configState
    override val liveLogCapacity get() = liveActivityBuffer.capacity

    override suspend fun readToolExecutions(log: ActivityLog): List<HostToolExecution>? {
        val sessionId = log.sessionId ?: return null
        val ids = log.toolCalls.filter { it.deliveredAtMillis != null }.mapNotNull { it.id }.toSet()
        if (ids.isEmpty()) return emptyList()
        return sessionActivityProbe.readToolExecutions(sessionId, ids, log.timestamp)
    }

    override suspend fun setAutoScroll(enabled: Boolean) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(activityAutoScroll = enabled) }
    }
}
