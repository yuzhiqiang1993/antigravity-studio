package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import com.yuzhiqiang.antigravity.domain.model.usage.CustomDateRange
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange

class UsageViewModel(
    val delegate: UsageDelegate
) : ViewModel() {

    val usageStats get() = delegate.usageStats
    val isRefreshing get() = delegate.isRefreshing
    val isInitialLoading get() = delegate.isInitialLoading
    val selectedTimeRange get() = delegate.selectedTimeRange
    val customDateRange get() = delegate.customDateRange
    val selectedSources get() = delegate.selectedSources
    val selectedModel get() = delegate.selectedModel
    val autoRefreshInterval get() = delegate.autoRefreshInterval

    fun refresh(force: Boolean = true) = delegate.refresh(force)

    fun setTimeRange(timeRange: UsageTimeRange, customRange: CustomDateRange? = null) =
        delegate.setTimeRange(timeRange, customRange)

    fun toggleSource(source: String) = delegate.toggleSource(source)
    fun setSelectedModel(model: String?) = delegate.setSelectedModel(model)
    fun setAutoRefreshInterval(seconds: Int) = delegate.setAutoRefreshInterval(seconds)

    fun updateCustomPricingPath(path: String?) = delegate.updateCustomPricingPath(path)
}
