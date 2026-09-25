package com.yuzhiqiang.antigravity.ui.utils

import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors

/**
 * 将延迟等级映射为当前主题的语义状态色彩
 */
@Composable
fun LatencyTier?.toColor(defaultColor: Color = MaterialTheme.colorScheme.onSurfaceVariant): Color {
    val statusColors = AppStatusColors
    return when (this) {
        LatencyTier.FAST -> statusColors.success
        LatencyTier.MODERATE -> statusColors.warning
        LatencyTier.SLOW -> statusColors.error
        null -> defaultColor
    }
}
