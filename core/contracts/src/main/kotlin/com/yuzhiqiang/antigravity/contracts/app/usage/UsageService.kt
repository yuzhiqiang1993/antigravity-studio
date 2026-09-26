package com.yuzhiqiang.antigravity.contracts.app.usage

import kotlinx.coroutines.flow.StateFlow

interface UsageService : UsageRepository {
    val autoRefreshInterval: StateFlow<Int>
    fun setAutoRefreshInterval(seconds: Int)
    suspend fun updateCustomPricingPath(path: String?)

    companion object {
        const val DEFAULT_AUTO_REFRESH_INTERVAL_SECONDS = 60
    }
}
