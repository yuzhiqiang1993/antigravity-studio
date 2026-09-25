package com.yuzhiqiang.antigravity.ui.screens.usage

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Path

/**
 * 依据连续采样点平滑追加三次贝塞尔曲线段。
 */
internal fun Path.appendSmoothSegments(points: List<Offset>) {
    for (index in 0 until points.lastIndex) {
        val start = points[index]
        val end = points[index + 1]
        val middleX = (start.x + end.x) / 2f
        cubicTo(middleX, start.y, middleX, end.y, end.x, end.y)
    }
}
