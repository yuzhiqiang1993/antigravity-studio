package com.yuzhiqiang.antigravity.contracts.app.usage

import com.yuzhiqiang.antigravity.domain.model.usage.CustomDateRange
import com.yuzhiqiang.antigravity.domain.model.usage.DeepUsageStats
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import kotlinx.coroutines.flow.StateFlow

interface UsageRepository {
    val usageStats: StateFlow<DeepUsageStats>
    val isRefreshing: StateFlow<Boolean>
    val isInitialLoading: StateFlow<Boolean>
    val selectedTimeRange: StateFlow<UsageTimeRange>
    val customDateRange: StateFlow<CustomDateRange?>
    val selectedSources: StateFlow<Set<String>>
    val selectedModel: StateFlow<String?>
    suspend fun refresh(force: Boolean = false): Result<DeepUsageStats>
    suspend fun setTimeRange(timeRange: UsageTimeRange, customRange: CustomDateRange? = null)
    suspend fun setSelectedSources(sources: Set<String>)
    suspend fun setSelectedModel(model: String?)
    suspend fun recomputeStats()
}
