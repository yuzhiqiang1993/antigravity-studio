package com.yuzhiqiang.antigravity.ui.components.tour

import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned

/**
 * 为组件注册聚光灯目标坐标的便捷 Modifier 扩展函数。
 */
fun Modifier.tourAnchor(step: TourStep, manager: SpotlightTourManager): Modifier {
    return this.onGloballyPositioned { coordinates ->
        val bounds = coordinates.boundsInRoot()
        if (bounds.width > 0 && bounds.height > 0) {
            manager.registerAnchor(step, bounds)
        }
    }
}
