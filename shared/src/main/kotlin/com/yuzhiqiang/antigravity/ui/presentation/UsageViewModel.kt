package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import com.yuzhiqiang.antigravity.domain.model.usage.CustomDateRange
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange

class UsageViewModel(private val runtime: AppRuntime) : ViewModel() {
    private val usageRepository = runtime.usageRepository
    private val configStore = runtime.configStore
    private val delegate = runtime.usageDelegate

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

    fun updateCustomPricingPath(path: String?) {
        val trimmed = path?.trim()?.takeIf { it.isNotEmpty() }
        runtime.saveSetting {
            kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                configStore.updateConfig { it.copy(customPricingPath = trimmed) }
            }
            usageRepository.pricingService.setCustomPricingSource(trimmed)
            delegate.recompute()
        }
    }
}
