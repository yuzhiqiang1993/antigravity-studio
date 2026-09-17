package com.yuzhiqiang.antigravity.ui.dialogs.activity

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.ui.utils.formatDuration

internal data class ActivityTimingBreakdown(
    val beforeContentMs: Long,
    val contentDeliveryMs: Long,
    val completionMs: Long
)

internal fun ActivityLog.timingBreakdown(): ActivityTimingBreakdown? {
    if (isPending || durationMs <= 0L) return null
    val first = firstTokenMs ?: return null
    val last = lastTokenMs ?: return null
    if (first < 0L || last < first || last > durationMs) return null
    return ActivityTimingBreakdown(first, last - first, durationMs - last)
}

@Composable
internal fun ActivityTimingBreakdown(log: ActivityLog) {
    val timing = log.timingBreakdown() ?: return
    val s = strings()
    val segments = listOf(
        Triple(s.activityTimingWait, timing.beforeContentMs, MaterialTheme.colorScheme.tertiary),
        Triple(s.activityTimingDelivery, timing.contentDeliveryMs, MaterialTheme.colorScheme.primary),
        Triple(s.activityTimingFinish, timing.completionMs, MaterialTheme.colorScheme.secondary)
    )
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(Modifier.fillMaxWidth().height(12.dp).clip(RoundedCornerShape(6.dp))) {
            segments.forEach { (_, duration, color) ->
                if (duration > 0L) {
                    Box(Modifier.weight((duration.toDouble() / log.durationMs).toFloat())
                        .fillMaxHeight().background(color))
                }
            }
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            segments.forEach { (label, duration, color) ->
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(label, style = MaterialTheme.typography.labelMedium, color = color)
                    Text(
                        if (duration == 0L) "0 ms" else formatDuration(duration),
                        style = MaterialTheme.typography.titleMedium
                    )
                }
            }
        }
        Text(s.activityTimingExplanation, style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
