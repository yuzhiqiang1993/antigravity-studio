package com.yuzhiqiang.antigravity.ui.dialogs.activity

import com.yuzhiqiang.antigravity.domain.model.ActivityLog

/**
 * 依据活动日志的时间戳与首尾 Token 耗时计算详细阶段耗时分解。
 */
internal fun ActivityLog.timingBreakdown(): ActivityTimingBreakdown? {
    if (isPending || durationMs <= 0L) return null
    val first = firstTokenMs ?: return null
    val last = lastTokenMs ?: return null
    if (first < 0L || last < first || last > durationMs) return null
    return ActivityTimingBreakdown(first, last - first, durationMs - last)
}
