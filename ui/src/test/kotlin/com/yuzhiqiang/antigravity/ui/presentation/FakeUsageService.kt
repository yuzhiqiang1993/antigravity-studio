package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService
import com.yuzhiqiang.antigravity.domain.model.usage.CustomDateRange
import com.yuzhiqiang.antigravity.domain.model.usage.DeepUsageStats
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import kotlinx.coroutines.flow.MutableStateFlow

internal class FakeUsageService : UsageService {
    override val usageStats = MutableStateFlow(DeepUsageStats())
    override val isRefreshing = MutableStateFlow(false)
    override val isInitialLoading = MutableStateFlow(true)
    override val selectedTimeRange = MutableStateFlow(UsageTimeRange.CALENDAR_TODAY)
    override val customDateRange = MutableStateFlow<CustomDateRange?>(null)
    override val selectedSources = MutableStateFlow(setOf("all"))
    override val selectedModel = MutableStateFlow<String?>("all")
    override val autoRefreshInterval = MutableStateFlow(60)
    var refreshes = mutableListOf<Boolean>()
    var prices = mutableListOf<String?>()
    var beforeSave: suspend () -> Unit = {}
    override suspend fun refresh(force: Boolean): Result<DeepUsageStats> {
        refreshes += force
        return Result.success(usageStats.value)
    }
    override suspend fun setTimeRange(timeRange: UsageTimeRange, customRange: CustomDateRange?) {
        selectedTimeRange.value = timeRange
        customDateRange.value = customRange
    }
    override suspend fun setSelectedSources(sources: Set<String>) { selectedSources.value = sources }
    override suspend fun setSelectedModel(model: String?) { selectedModel.value = model }
    override suspend fun recomputeStats() = Unit
    override fun setAutoRefreshInterval(seconds: Int) { autoRefreshInterval.value = seconds.coerceAtLeast(0) }
    override suspend fun updateCustomPricingPath(path: String?) {
        beforeSave()
        prices += path
    }
}
