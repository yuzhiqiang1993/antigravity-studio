package com.yuzhiqiang.antigravity.services.activity

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.contracts.port.LiveActivityBuffer
import com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.HostToolExecution
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withContext

/** Transitional composition; owns no additional recorder, database or background job. */
class DefaultActivityService(
    repository: ActivityRepository,
    private val configStore: ConfigRepository,
    override val officialModels: StateFlow<List<OfficialCatalogModel>>,
    private val liveActivityBuffer: LiveActivityBuffer,
    private val sessionActivityProbe: SessionActivityProbe = SessionActivityProbe.NO_OP
) : ActivityService, ActivityRepository by repository {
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
