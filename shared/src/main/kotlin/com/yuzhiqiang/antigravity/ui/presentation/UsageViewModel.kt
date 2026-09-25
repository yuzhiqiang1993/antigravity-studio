package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.domain.model.usage.CustomDateRange
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

class UsageViewModel(
    val usageRepository: UsageRepository,
    val configStore: ConfigStore,
    delegate: UsageDelegate? = null,
    private val runtime: AppRuntime? = null
) : ViewModel() {

    constructor(runtime: AppRuntime) : this(
        usageRepository = runtime.usageRepository,
        configStore = runtime.configStore,
        delegate = runtime.usageDelegate,
        runtime = runtime
    )

    private val delegate = delegate ?: UsageDelegate(
        scope = viewModelScope,
        usageRepository = usageRepository
    )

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
        if (runtime != null) {
            runtime.saveSetting {
                withContext(Dispatchers.IO) {
                    configStore.updateConfig { it.copy(customPricingPath = trimmed) }
                }
                usageRepository.pricingService.setCustomPricingSource(trimmed)
                delegate.recompute()
            }
        } else {
            viewModelScope.launch(Dispatchers.IO) {
                configStore.updateConfig { it.copy(customPricingPath = trimmed) }
                usageRepository.pricingService.setCustomPricingSource(trimmed)
                delegate.recompute()
            }
        }
    }
}
