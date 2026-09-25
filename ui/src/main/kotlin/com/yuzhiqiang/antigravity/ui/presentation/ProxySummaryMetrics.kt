package com.yuzhiqiang.antigravity.ui.presentation

import androidx.compose.runtime.Immutable

@Immutable
data class ProxySummaryMetrics(
    val totalRequests: Int = 0,
    val successRateText: String = "100%",
    val avgLatencyText: String = "--"
)
