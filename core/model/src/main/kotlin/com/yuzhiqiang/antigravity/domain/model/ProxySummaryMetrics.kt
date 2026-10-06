package com.yuzhiqiang.antigravity.domain.model

import kotlin.math.round

data class ProxySummaryMetrics(
    val totalRequests: Int = 0,
    val successRateText: String = "100%",
    val avgLatencyText: String = "--"
)

fun formatDuration(durationMs: Long?): String {
    if (durationMs == null) return "--"
    if (durationMs < 0L) return "0 ms"
    if (durationMs < 1000L) {
        return "$durationMs ms"
    }
    if (durationMs < 60_000L) {
        val seconds = durationMs / 1000.0
        val rounded = round(seconds * 10) / 10.0
        return if (rounded == rounded.toLong().toDouble()) {
            "${rounded.toLong()}s"
        } else {
            "${rounded}s"
        }
    }
    val minutes = durationMs / 60_000L
    val remainingSeconds = (durationMs % 60_000L) / 1000L
    return if (remainingSeconds > 0L) {
        "${minutes}m ${remainingSeconds}s"
    } else {
        "${minutes}m"
    }
}

fun calculateProxySummaryMetrics(logs: List<ActivityLog>): ProxySummaryMetrics {
    if (logs.isEmpty()) return ProxySummaryMetrics()
    val total = logs.size
    val failedCount = logs.count { it.statusCode >= 400 }
    val rate = ((total - failedCount) * 100f / total).toInt()
    val completed = logs.filter { !it.isPending && it.durationMs > 0 }
    val avgLatencyText = if (completed.isEmpty()) "--" else formatDuration(completed.map { it.durationMs }.average().toLong())
    return ProxySummaryMetrics(
        totalRequests = total,
        successRateText = "$rate%",
        avgLatencyText = avgLatencyText
    )
}
