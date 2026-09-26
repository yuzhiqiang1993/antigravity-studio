package com.yuzhiqiang.antigravity.services.usage

import com.yuzhiqiang.antigravity.contracts.app.usage.UsageRepository
import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService

class DefaultUsageService(
    private val repository: UsageRepository,
    private val runtime: UsageRuntime,
    private val savePricing: suspend (String?) -> Unit
) : UsageService, UsageRepository by repository {
    override val autoRefreshInterval get() = runtime.autoRefreshInterval
    override fun setAutoRefreshInterval(seconds: Int) = runtime.setAutoRefreshInterval(seconds)
    override suspend fun refresh(force: Boolean) = runtime.refresh(force)

    override suspend fun updateCustomPricingPath(path: String?) {
        runtime.prepare()
        savePricing(path)
        repository.recomputeStats()
    }
}
