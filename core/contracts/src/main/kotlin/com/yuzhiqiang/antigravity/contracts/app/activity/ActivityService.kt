package com.yuzhiqiang.antigravity.contracts.app.activity

import com.yuzhiqiang.antigravity.domain.model.HostToolExecution
import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.StateFlow

/** Activity-page capabilities sharing the application's existing log state. */
interface ActivityService : ActivityRepository {
    suspend fun readToolExecutions(log: ActivityLog):
        List<HostToolExecution>? = null

    val pricingRevisions: Flow<Long> get() = flowOf(0L)
    suspend fun estimateCosts(logs: List<ActivityLog>): Map<String, ActivityCostEstimate> = emptyMap()

    val config: StateFlow<AppConfig>
    val officialModels: StateFlow<List<OfficialCatalogModel>>
    /** Stable maximum number of records retained in liveLogs; larger pages query history. */
    val liveLogCapacity: Int

    suspend fun setAutoScroll(enabled: Boolean)
}
