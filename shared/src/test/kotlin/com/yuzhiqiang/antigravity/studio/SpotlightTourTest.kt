package com.yuzhiqiang.antigravity.studio

import com.yuzhiqiang.antigravity.i18n.sections.CoreStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.CoreStringsZh
import com.yuzhiqiang.antigravity.ui.components.tour.SpotlightTourManager
import com.yuzhiqiang.antigravity.ui.components.tour.TourStep
import com.yuzhiqiang.antigravity.ui.presentation.NavTab
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SpotlightTourTest {

    @Test
    fun testTourStepCountAndOrderContinuity() {
        val entries = TourStep.entries
        assertEquals(16, entries.size, "新手指引体系应包含 16 个完整步骤")

        // 验证步骤序号从 1 到 16 严格连续无重复
        val orders = entries.map { it.order }
        assertEquals((1..16).toList(), orders, "TourStep 序号必须从 1 到 16 连续且有序")
    }

    @Test
    fun testTourStepTwoPhasesStructure() {
        val entries = TourStep.entries

        // 阶段一：前 7 步为侧边栏导航骨架漫游（严格依从侧边栏自上而下顺序）
        val phase1Steps = entries.take(7)
        assertEquals(
            listOf(
                TourStep.SIDEBAR_OVERVIEW,
                TourStep.SIDEBAR_ACCOUNTS,
                TourStep.SIDEBAR_MODELS,
                TourStep.SIDEBAR_SESSIONS,
                TourStep.SIDEBAR_USAGE,
                TourStep.SIDEBAR_ACTIVITY,
                TourStep.SIDEBAR_SETTINGS
            ),
            phase1Steps
        )
        phase1Steps.forEach { step ->
            assertTrue(step.isSidePlacement, "阶段一步骤 ${step.name} 必须为侧边栏停靠 (isSidePlacement = true)")
            assertNull(step.associatedSidebarStep, "阶段一步骤 ${step.name} 不应有 associatedSidebarStep")
        }

        // 阶段二：后 9 步为右侧页面核心功能深度聚焦（严格与阶段一顺序对称一致）
        val phase2Steps = entries.drop(7)
        assertEquals(
            listOf(
                TourStep.OVERVIEW_HERO_PROXY,
                TourStep.OVERVIEW_HOST_GRID,
                TourStep.ACCOUNTS_MANAGE,
                TourStep.MODELS_MANAGE,
                TourStep.SESSIONS_PANEL,
                TourStep.USAGE_PANEL,
                TourStep.ACTIVITY_PANEL,
                TourStep.SETTINGS_PANEL,
                TourStep.ABOUT_REOPEN_CARD
            ),
            phase2Steps
        )
        phase2Steps.forEach { step ->
            assertFalse(step.isSidePlacement, "阶段二步骤 ${step.name} 不应为侧边栏停靠 (isSidePlacement = false)")
            val associated = step.associatedSidebarStep
            assertNotNull(associated, "阶段二步骤 ${step.name} 必须关联一个左侧导航步骤")
            assertTrue(associated.isSidePlacement, "关联的步骤 ${associated.name} 必须是阶段一的侧边栏步骤")
            assertTrue(associated.order <= 7, "关联的步骤 ${associated.name} 序号必须处于阶段一 (1..7)")
        }

        // 验证 USAGE_PANEL 与 SIDEBAR_USAGE 的绑定
        assertEquals(NavTab.USAGE, TourStep.USAGE_PANEL.tab)
        assertEquals(TourStep.SIDEBAR_USAGE, TourStep.USAGE_PANEL.associatedSidebarStep)

        // 验证 SESSIONS_PANEL 与 SIDEBAR_SESSIONS 的绑定
        assertEquals(NavTab.SESSIONS, TourStep.SESSIONS_PANEL.tab)
        assertEquals(TourStep.SIDEBAR_SESSIONS, TourStep.SESSIONS_PANEL.associatedSidebarStep)
    }

    @Test
    fun testTourNavigationTransitions() {
        val firstStep = TourStep.SIDEBAR_OVERVIEW
        assertNull(firstStep.prev(), "第一步的 prev() 应为 null")
        assertEquals(TourStep.SIDEBAR_ACCOUNTS, firstStep.next())

        val lastStep = TourStep.ABOUT_REOPEN_CARD
        assertNull(lastStep.next(), "最后一步的 next() 应为 null")
        assertEquals(TourStep.SETTINGS_PANEL, lastStep.prev())

        // 验证整条链表的双向遍历一致性
        var current: TourStep? = firstStep
        var forwardCount = 0
        while (current != null) {
            forwardCount++
            val next = current.next()
            if (next != null) {
                assertEquals(current, next.prev(), "步进与回退应具有对称性")
            }
            current = next
        }
        assertEquals(16, forwardCount, "从第一步顺次遍历应恰好经历 16 步")
    }

    @Test
    fun testI18nTourStringsCompleteness() {
        val zhTitles = listOf(
            CoreStringsZh.tourStep1Title,
            CoreStringsZh.tourStep2Title,
            CoreStringsZh.tourStep3Title,
            CoreStringsZh.tourStepSessionsSidebarTitle,
            CoreStringsZh.tourStep4Title,
            CoreStringsZh.tourStep5Title,
            CoreStringsZh.tourStep6Title,
            CoreStringsZh.tourStep7Title,
            CoreStringsZh.tourStep8Title,
            CoreStringsZh.tourStep9Title,
            CoreStringsZh.tourStep10Title,
            CoreStringsZh.tourStepSessionsPanelTitle,
            CoreStringsZh.tourStep11Title,
            CoreStringsZh.tourStep12Title,
            CoreStringsZh.tourStep13Title,
            CoreStringsZh.tourStep14Title
        )
        val zhDescs = listOf(
            CoreStringsZh.tourStep1Desc,
            CoreStringsZh.tourStep2Desc,
            CoreStringsZh.tourStep3Desc,
            CoreStringsZh.tourStepSessionsSidebarDesc,
            CoreStringsZh.tourStep4Desc,
            CoreStringsZh.tourStep5Desc,
            CoreStringsZh.tourStep6Desc,
            CoreStringsZh.tourStep7Desc,
            CoreStringsZh.tourStep8Desc,
            CoreStringsZh.tourStep9Desc,
            CoreStringsZh.tourStep10Desc,
            CoreStringsZh.tourStepSessionsPanelDesc,
            CoreStringsZh.tourStep11Desc,
            CoreStringsZh.tourStep12Desc,
            CoreStringsZh.tourStep13Desc,
            CoreStringsZh.tourStep14Desc
        )

        val enTitles = listOf(
            CoreStringsEn.tourStep1Title,
            CoreStringsEn.tourStep2Title,
            CoreStringsEn.tourStep3Title,
            CoreStringsEn.tourStepSessionsSidebarTitle,
            CoreStringsEn.tourStep4Title,
            CoreStringsEn.tourStep5Title,
            CoreStringsEn.tourStep6Title,
            CoreStringsEn.tourStep7Title,
            CoreStringsEn.tourStep8Title,
            CoreStringsEn.tourStep9Title,
            CoreStringsEn.tourStep10Title,
            CoreStringsEn.tourStepSessionsPanelTitle,
            CoreStringsEn.tourStep11Title,
            CoreStringsEn.tourStep12Title,
            CoreStringsEn.tourStep13Title,
            CoreStringsEn.tourStep14Title
        )
        val enDescs = listOf(
            CoreStringsEn.tourStep1Desc,
            CoreStringsEn.tourStep2Desc,
            CoreStringsEn.tourStep3Desc,
            CoreStringsEn.tourStepSessionsSidebarDesc,
            CoreStringsEn.tourStep4Desc,
            CoreStringsEn.tourStep5Desc,
            CoreStringsEn.tourStep6Desc,
            CoreStringsEn.tourStep7Desc,
            CoreStringsEn.tourStep8Desc,
            CoreStringsEn.tourStep9Desc,
            CoreStringsEn.tourStep10Desc,
            CoreStringsEn.tourStepSessionsPanelDesc,
            CoreStringsEn.tourStep11Desc,
            CoreStringsEn.tourStep12Desc,
            CoreStringsEn.tourStep13Desc,
            CoreStringsEn.tourStep14Desc
        )

        assertEquals(16, zhTitles.size)
        assertEquals(16, zhDescs.size)
        assertEquals(16, enTitles.size)
        assertEquals(16, enDescs.size)

        zhTitles.forEachIndexed { index, title ->
            assertTrue(title.isNotBlank(), "中文步骤 ${index + 1} 标题不可为空白")
        }
        zhDescs.forEachIndexed { index, desc ->
            assertTrue(desc.isNotBlank(), "中文步骤 ${index + 1} 描述不可为空白")
        }
        enTitles.forEachIndexed { index, title ->
            assertTrue(title.isNotBlank(), "英文步骤 ${index + 1} 标题不可为空白")
        }
        enDescs.forEachIndexed { index, desc ->
            assertTrue(desc.isNotBlank(), "英文步骤 ${index + 1} 描述不可为空白")
        }
    }

    @Test
    fun testTourManagerRecordsInitialSidebarCollapsedState() {
        val manager = SpotlightTourManager()

        // 验证初始默认状态
        assertFalse(manager.wasSidebarCollapsed, "初始 wasSidebarCollapsed 应为 false")

        // 验证带参启动 (sidebarCollapsed = true)
        manager.startTour(sidebarCollapsed = true)
        assertTrue(manager.isActive, "startTour 后导览应处于激活状态")
        assertTrue(manager.wasSidebarCollapsed, "startTour(true) 必须正确记录 wasSidebarCollapsed 为 true")
        manager.dismissTour()
        assertFalse(manager.wasSidebarCollapsed, "dismissTour 后 wasSidebarCollapsed 必须重置为 false")

        // 验证带参启动 (sidebarCollapsed = false)
        manager.startTour(sidebarCollapsed = false)
        assertTrue(manager.isActive)
        assertFalse(manager.wasSidebarCollapsed, "startTour(false) 必须正确记录 wasSidebarCollapsed 为 false")
        manager.dismissTour()
        assertFalse(manager.wasSidebarCollapsed, "dismissTour 后 wasSidebarCollapsed 必须重置为 false")

        // 验证无参启动继承预设属性
        manager.wasSidebarCollapsed = true
        manager.startTour()
        assertTrue(manager.isActive)
        assertTrue(manager.wasSidebarCollapsed, "无参 startTour() 应继承此前设置的 wasSidebarCollapsed")
        manager.dismissTour()
        assertFalse(manager.wasSidebarCollapsed, "dismissTour 后 wasSidebarCollapsed 必须重置为 false")

        // 验证此前为 true 退出后，紧接着无参 startTour() 默认不泄漏历史折叠状态
        manager.startTour()
        assertFalse(manager.wasSidebarCollapsed, "无参 startTour() 不应继承上轮导览已结束的残留状态")
        manager.dismissTour()
    }

    @Test
    fun testDismissTourIdempotentWhenInactive() {
        var dismissCount = 0
        var completeCount = 0
        val manager = SpotlightTourManager().apply {
            onDismiss = { dismissCount++ }
        }

        // 未激活状态下调用 dismissTour，不应触发任何回调
        manager.dismissTour(onComplete = { completeCount++ })
        assertEquals(0, dismissCount, "未激活状态下 dismissTour 不应触发 onDismiss")
        assertEquals(0, completeCount, "未激活状态下 dismissTour 不应触发 onComplete")

        // 启动后激活并正常退出
        manager.startTour(sidebarCollapsed = true)
        manager.dismissTour(onComplete = { completeCount++ })
        assertEquals(1, dismissCount)
        assertEquals(1, completeCount)

        // 再次重复调用 dismissTour，应被幂等拦截
        manager.dismissTour(onComplete = { completeCount++ })
        assertEquals(1, dismissCount, "重复 dismissTour 不应再次触发 onDismiss")
        assertEquals(1, completeCount, "重复 dismissTour 不应再次触发 onComplete")
    }

    @Test
    fun testDismissTourRestoresSidebarWhenInitiallyCollapsed() {
        var isSidebarCollapsed = true
        var restoreSidebarCalled = false

        val manager = SpotlightTourManager().apply {
            onDismiss = {
                if (wasSidebarCollapsed) {
                    restoreSidebarCalled = true
                    isSidebarCollapsed = true
                }
            }
        }

        // 模拟 App.kt 流程：开始前记录折叠态，然后展开侧边栏
        val wasInitiallyCollapsed = isSidebarCollapsed
        isSidebarCollapsed = false // expandSidebar()
        manager.startTour(sidebarCollapsed = wasInitiallyCollapsed)

        assertTrue(manager.isActive)
        assertTrue(manager.wasSidebarCollapsed)
        assertFalse(isSidebarCollapsed, "导览进行期间侧边栏应保持展开态")

        // 退出导览 (dismissTour)
        manager.dismissTour()

        assertFalse(manager.isActive, "退出导览后 isActive 应为 false")
        assertTrue(restoreSidebarCalled, "必须触发侧边栏折叠态还原逻辑")
        assertTrue(isSidebarCollapsed, "初始为折叠态时，导览退出后侧边栏必须还原为折叠态")
        assertFalse(manager.wasSidebarCollapsed, "退出后 wasSidebarCollapsed 应被清理重置")
    }

    @Test
    fun testDismissTourRetainsSidebarWhenInitiallyExpanded() {
        var isSidebarCollapsed = false
        var restoreSidebarCalled = false

        val manager = SpotlightTourManager().apply {
            onDismiss = {
                if (wasSidebarCollapsed) {
                    restoreSidebarCalled = true
                    isSidebarCollapsed = true
                }
            }
        }

        // 模拟 App.kt 流程：开始前已处于展开态
        val wasInitiallyCollapsed = isSidebarCollapsed
        manager.startTour(sidebarCollapsed = wasInitiallyCollapsed)

        assertTrue(manager.isActive)
        assertFalse(manager.wasSidebarCollapsed)
        assertFalse(isSidebarCollapsed)

        // 退出导览 (dismissTour)
        manager.dismissTour()

        assertFalse(manager.isActive)
        assertFalse(restoreSidebarCalled, "初始为展开态时，不应触发折叠还原逻辑")
        assertFalse(isSidebarCollapsed, "初始为展开态时，导览退出后侧边栏应保持展开态")
    }

    @Test
    fun testFinishTourAndSkipTourDelegateToDismiss() {
        var isSidebarCollapsed = true
        var completedCount = 0

        val manager = SpotlightTourManager().apply {
            onDismiss = {
                if (wasSidebarCollapsed) {
                    isSidebarCollapsed = true
                }
            }
        }

        // 1. 验证 skipTour 触发 onDismiss 与 onComplete
        isSidebarCollapsed = false
        manager.startTour(sidebarCollapsed = true)
        manager.skipTour(onComplete = { completedCount++ })

        assertFalse(manager.isActive)
        assertTrue(isSidebarCollapsed, "skipTour 必须还原侧边栏折叠态")
        assertEquals(1, completedCount, "skipTour 必须执行 onComplete 回调")

        // 2. 验证 finishTour 触发 onDismiss 与 onComplete
        isSidebarCollapsed = false
        manager.startTour(sidebarCollapsed = true)
        manager.finishTour(onComplete = { completedCount++ })

        assertFalse(manager.isActive)
        assertTrue(isSidebarCollapsed, "finishTour 必须还原侧边栏折叠态")
        assertEquals(2, completedCount, "finishTour 必须执行 onComplete 回调")
    }

    @Test
    fun testFullTourSequenceThroughNextStepCallsDismissOnLastStep() {
        var isSidebarCollapsed = true
        var completed = false

        val manager = SpotlightTourManager().apply {
            onDismiss = {
                if (wasSidebarCollapsed) {
                    isSidebarCollapsed = true
                }
            }
        }

        isSidebarCollapsed = false
        manager.startTour(sidebarCollapsed = true)

        // 顺次执行 15 次 nextStep 前进到最后一步 (第 16 步)，同时验证默认参数 nextStep() 可无参调用
        repeat(15) {
            manager.nextStep()
            assertTrue(manager.isActive, "中间步骤导览应保持激活")
            assertFalse(completed, "中间步骤不应触发 onComplete")
        }
        assertEquals(TourStep.ABOUT_REOPEN_CARD, manager.currentStep, "应到达最后一步")

        // 在最后一步调用 nextStep，应触发 finishTour / dismissTour
        manager.nextStep(onComplete = { completed = true })
        assertFalse(manager.isActive, "最后一步 nextStep 后导览应关闭")
        assertTrue(completed, "最后一步 nextStep 后应触发 onComplete")
        assertTrue(isSidebarCollapsed, "顺次完成全部 16 步后必须恢复侧边栏折叠态")
    }

    @Test
    fun testMultipleTourLifecyclesRestoreCorrectly() {
        var isSidebarCollapsed = true

        val manager = SpotlightTourManager().apply {
            onDismiss = {
                if (wasSidebarCollapsed) {
                    isSidebarCollapsed = true
                }
            }
        }

        // 周期 1：折叠态启动 -> 跳过 -> 恢复折叠态
        var initial = isSidebarCollapsed
        isSidebarCollapsed = false
        manager.startTour(sidebarCollapsed = initial)
        manager.skipTour()
        assertTrue(isSidebarCollapsed, "周期 1 退出后应恢复折叠态")

        // 用户手动展开侧边栏
        isSidebarCollapsed = false

        // 周期 2：展开态下无参启动 startTour() -> 完成 -> 保持展开态（不被前一轮历史折叠残留污染）
        manager.startTour()
        manager.finishTour()
        assertFalse(isSidebarCollapsed, "周期 2 退出后应保持展开态")

        // 用户手动折叠侧边栏
        isSidebarCollapsed = true

        // 周期 3：折叠态启动 -> 顺次完成 -> 恢复折叠态
        initial = isSidebarCollapsed
        isSidebarCollapsed = false
        manager.startTour(sidebarCollapsed = initial)
        manager.dismissTour()
        assertTrue(isSidebarCollapsed, "周期 3 退出后应恢复折叠态")
    }
}
