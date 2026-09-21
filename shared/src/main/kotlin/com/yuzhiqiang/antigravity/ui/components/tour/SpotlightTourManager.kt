package com.yuzhiqiang.antigravity.ui.components.tour

import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import com.yuzhiqiang.antigravity.ui.presentation.NavTab

/**
 * 聚光灯新手引导步骤与锚点枚举
 *
 * @param order 步骤序号 (1..8 为导览步骤，0 为侧边栏局部高亮锚点)
 * @param tab 所在页面导航 Tab
 * @param isSidePlacement 是否停靠在侧边栏右侧（第 1 步侧边栏主导航为 true）
 * @param associatedSidebarStep 阶段二关联的侧边栏导航条目步骤锚点
 */
enum class TourStep(
    val order: Int,
    val tab: NavTab,
    val isSidePlacement: Boolean = false,
    val associatedSidebarStep: TourStep? = null
) {
    // 侧边栏条目局部锚点 (order = 0，不参与主导览顺次流转，用于各页面双重挖孔同步高亮左侧入口)
    SIDEBAR_OVERVIEW(0, NavTab.OVERVIEW),
    SIDEBAR_ACCOUNTS(0, NavTab.ACCOUNTS),
    SIDEBAR_MODELS(0, NavTab.MODELS),
    SIDEBAR_SESSIONS(0, NavTab.SESSIONS),
    SIDEBAR_USAGE(0, NavTab.USAGE),
    SIDEBAR_ACTIVITY(0, NavTab.ACTIVITY),
    SIDEBAR_SETTINGS(0, NavTab.SETTINGS),

    // 步骤 1：全局功能入口（侧边栏整体导航）
    SIDEBAR_NAV(1, NavTab.OVERVIEW, isSidePlacement = true),
    // 步骤 2：本地代理服务
    OVERVIEW_PROXY(2, NavTab.OVERVIEW, associatedSidebarStep = SIDEBAR_OVERVIEW),
    // 步骤 3：开发工具一键接入
    OVERVIEW_HOSTS(3, NavTab.OVERVIEW, associatedSidebarStep = SIDEBAR_OVERVIEW),
    // 步骤 4：账号添加与额度监控
    ACCOUNTS_MANAGE(4, NavTab.ACCOUNTS, associatedSidebarStep = SIDEBAR_ACCOUNTS),
    // 步骤 5：开启调度防额度中断
    ACCOUNTS_SCHEDULING(5, NavTab.ACCOUNTS, associatedSidebarStep = SIDEBAR_ACCOUNTS),
    // 步骤 6：接入自备大模型 (BYOK)
    MODELS_MANAGE(6, NavTab.MODELS, associatedSidebarStep = SIDEBAR_MODELS),
    // 步骤 7：调用明细与耗时排查
    ACTIVITY_LOGS(7, NavTab.ACTIVITY, associatedSidebarStep = SIDEBAR_ACTIVITY),
    // 步骤 8：偏好设置与重看指引
    ABOUT_REOPEN(8, NavTab.SETTINGS, associatedSidebarStep = SIDEBAR_SETTINGS);

    fun next(): TourStep? {
        val nextOrder = order + 1
        return entries.firstOrNull { it.order == nextOrder && it.order > 0 }
    }

    fun prev(): TourStep? {
        val prevOrder = order - 1
        if (prevOrder <= 0) return null
        return entries.firstOrNull { it.order == prevOrder }
    }

    companion object {
        val totalSteps: Int get() = entries.count { it.order > 0 }
        val steps: List<TourStep> get() = entries.filter { it.order > 0 }.sortedBy { it.order }
    }
}

/**
 * 聚光灯新手引导全局状态调度器（支持跨页面平滑漫游联动）
 */
class SpotlightTourManager {
    var isActive by mutableStateOf(false)
        private set

    var currentStep by mutableStateOf(TourStep.SIDEBAR_NAV)
        private set

    var wasSidebarCollapsed by mutableStateOf(false)

    var onNavigateTab: ((NavTab) -> Unit)? = null
    var onPrepareStep: ((TourStep) -> Unit)? = null
    var onDismiss: (() -> Unit)? = null

    val anchors = mutableStateMapOf<TourStep, Rect>()

    fun startTour(sidebarCollapsed: Boolean = wasSidebarCollapsed) {
        wasSidebarCollapsed = sidebarCollapsed
        currentStep = TourStep.SIDEBAR_NAV
        isActive = true
        onPrepareStep?.invoke(TourStep.SIDEBAR_NAV)
        onNavigateTab?.invoke(TourStep.SIDEBAR_NAV.tab)
    }

    fun nextStep(onComplete: () -> Unit = {}) {
        if (!isActive) return
        val next = currentStep.next()
        if (next != null) {
            currentStep = next
            onPrepareStep?.invoke(next)
            onNavigateTab?.invoke(next.tab)
        } else {
            finishTour(onComplete)
        }
    }

    fun prevStep() {
        if (!isActive) return
        val prev = currentStep.prev()
        if (prev != null) {
            currentStep = prev
            onPrepareStep?.invoke(prev)
            onNavigateTab?.invoke(prev.tab)
        }
    }

    fun dismissTour(onComplete: () -> Unit = {}) {
        if (!isActive) return
        isActive = false
        onNavigateTab?.invoke(NavTab.OVERVIEW)
        try {
            onDismiss?.invoke()
        } finally {
            wasSidebarCollapsed = false
            onComplete()
        }
    }

    fun finishTour(onComplete: () -> Unit = {}) {
        dismissTour(onComplete)
    }

    fun skipTour(onComplete: () -> Unit = {}) {
        dismissTour(onComplete)
    }

    fun registerAnchor(step: TourStep, rect: Rect) {
        anchors[step] = rect
    }
}

val LocalSpotlightTourManager = compositionLocalOf<SpotlightTourManager> {
    error("No SpotlightTourManager provided")
}

/**
 * 为组件注册聚光灯目标坐标的便捷 Modifier
 */
fun Modifier.tourAnchor(step: TourStep, manager: SpotlightTourManager): Modifier {
    return this.onGloballyPositioned { coordinates ->
        val bounds = coordinates.boundsInRoot()
        if (bounds.width > 0 && bounds.height > 0) {
            manager.registerAnchor(step, bounds)
        }
    }
}
