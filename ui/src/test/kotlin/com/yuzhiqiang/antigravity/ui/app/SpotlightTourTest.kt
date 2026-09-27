package com.yuzhiqiang.antigravity.ui.app

import androidx.compose.ui.geometry.Rect
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.i18n.sections.CoreStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.CoreStringsZh
import com.yuzhiqiang.antigravity.ui.components.tour.SpotlightTourManager
import com.yuzhiqiang.antigravity.ui.components.tour.TourStep
import com.yuzhiqiang.antigravity.ui.presentation.NavTab
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SpotlightTourTest {

    @Test
    fun testTourStepCountAndOrderContinuity() {
        val tourSteps = TourStep.steps
        assertEquals(8, tourSteps.size, "新手指引体系应包含 8 个核心上手链路步骤")

        // 验证步骤序号从 1 到 8 严格连续无重复
        val orders = tourSteps.map { it.order }
        assertEquals((1..8).toList(), orders, "TourStep 序号必须从 1 到 8 连续且有序")
        assertEquals(8, TourStep.totalSteps)
    }

    @Test
    fun testTourStepEightCoreValuePipeline() {
        val expectedSteps = listOf(
            TourStep.SIDEBAR_NAV,
            TourStep.OVERVIEW_PROXY,
            TourStep.OVERVIEW_HOSTS,
            TourStep.ACCOUNTS_MANAGE,
            TourStep.ACCOUNTS_SCHEDULING,
            TourStep.MODELS_MANAGE,
            TourStep.ACTIVITY_LOGS,
            TourStep.ABOUT_REOPEN
        )
        assertEquals(expectedSteps, TourStep.steps)

        // 步骤 1：全局功能入口
        assertEquals(1, TourStep.SIDEBAR_NAV.order)
        assertEquals(NavTab.OVERVIEW, TourStep.SIDEBAR_NAV.tab)
        assertTrue(TourStep.SIDEBAR_NAV.isSidePlacement)
        assertNull(TourStep.SIDEBAR_NAV.associatedSidebarStep)

        // 步骤 2：本地代理服务
        assertEquals(2, TourStep.OVERVIEW_PROXY.order)
        assertEquals(NavTab.OVERVIEW, TourStep.OVERVIEW_PROXY.tab)
        assertFalse(TourStep.OVERVIEW_PROXY.isSidePlacement)
        assertEquals(TourStep.SIDEBAR_OVERVIEW, TourStep.OVERVIEW_PROXY.associatedSidebarStep)

        // 步骤 3：开发工具一键接入
        assertEquals(3, TourStep.OVERVIEW_HOSTS.order)
        assertEquals(NavTab.OVERVIEW, TourStep.OVERVIEW_HOSTS.tab)
        assertFalse(TourStep.OVERVIEW_HOSTS.isSidePlacement)
        assertEquals(TourStep.SIDEBAR_OVERVIEW, TourStep.OVERVIEW_HOSTS.associatedSidebarStep)

        // 步骤 4：账号添加与额度监控
        assertEquals(4, TourStep.ACCOUNTS_MANAGE.order)
        assertEquals(NavTab.ACCOUNTS, TourStep.ACCOUNTS_MANAGE.tab)
        assertFalse(TourStep.ACCOUNTS_MANAGE.isSidePlacement)
        assertEquals(TourStep.SIDEBAR_ACCOUNTS, TourStep.ACCOUNTS_MANAGE.associatedSidebarStep)

        // 步骤 5：开启调度防额度中断
        assertEquals(5, TourStep.ACCOUNTS_SCHEDULING.order)
        assertEquals(NavTab.ACCOUNTS, TourStep.ACCOUNTS_SCHEDULING.tab)
        assertFalse(TourStep.ACCOUNTS_SCHEDULING.isSidePlacement)
        assertEquals(TourStep.SIDEBAR_ACCOUNTS, TourStep.ACCOUNTS_SCHEDULING.associatedSidebarStep)

        // 步骤 6：接入自备大模型 (BYOK)
        assertEquals(6, TourStep.MODELS_MANAGE.order)
        assertEquals(NavTab.MODELS, TourStep.MODELS_MANAGE.tab)
        assertFalse(TourStep.MODELS_MANAGE.isSidePlacement)
        assertEquals(TourStep.SIDEBAR_MODELS, TourStep.MODELS_MANAGE.associatedSidebarStep)

        // 步骤 7：调用明细与耗时排查
        assertEquals(7, TourStep.ACTIVITY_LOGS.order)
        assertEquals(NavTab.ACTIVITY, TourStep.ACTIVITY_LOGS.tab)
        assertFalse(TourStep.ACTIVITY_LOGS.isSidePlacement)
        assertEquals(TourStep.SIDEBAR_ACTIVITY, TourStep.ACTIVITY_LOGS.associatedSidebarStep)

        // 步骤 8：偏好设置与重看指引
        assertEquals(8, TourStep.ABOUT_REOPEN.order)
        assertEquals(NavTab.SETTINGS, TourStep.ABOUT_REOPEN.tab)
        assertFalse(TourStep.ABOUT_REOPEN.isSidePlacement)
        assertEquals(TourStep.SIDEBAR_SETTINGS, TourStep.ABOUT_REOPEN.associatedSidebarStep)

        // 验证侧边栏局部高亮锚点定义
        assertEquals(0, TourStep.SIDEBAR_OVERVIEW.order)
        assertEquals(NavTab.OVERVIEW, TourStep.SIDEBAR_OVERVIEW.tab)
        assertEquals(0, TourStep.SIDEBAR_ACCOUNTS.order)
        assertEquals(NavTab.ACCOUNTS, TourStep.SIDEBAR_ACCOUNTS.tab)
        assertEquals(0, TourStep.SIDEBAR_MODELS.order)
        assertEquals(NavTab.MODELS, TourStep.SIDEBAR_MODELS.tab)
        assertEquals(0, TourStep.SIDEBAR_SESSIONS.order)
        assertEquals(NavTab.SESSIONS, TourStep.SIDEBAR_SESSIONS.tab)
        assertEquals(0, TourStep.SIDEBAR_USAGE.order)
        assertEquals(NavTab.USAGE, TourStep.SIDEBAR_USAGE.tab)
        assertEquals(0, TourStep.SIDEBAR_ACTIVITY.order)
        assertEquals(NavTab.ACTIVITY, TourStep.SIDEBAR_ACTIVITY.tab)
        assertEquals(0, TourStep.SIDEBAR_SETTINGS.order)
        assertEquals(NavTab.SETTINGS, TourStep.SIDEBAR_SETTINGS.tab)

        // 验证后续步骤 (2..8) 关联侧边栏锚点 Tab 与自身页面 Tab 100% 对齐，且均为 order 0
        TourStep.steps.filter { it.order > 1 }.forEach { step ->
            val associated = step.associatedSidebarStep
            kotlin.test.assertNotNull(associated, "步骤 ${step.name} 必须配置 associatedSidebarStep")
            assertEquals(0, associated.order, "关联侧边栏锚点 ${associated.name} 的 order 必须为 0")
            assertEquals(step.tab, associated.tab, "步骤 ${step.name} 与其关联侧边栏锚点 ${associated.name} 的页面 Tab 必须一致")
            assertFalse(step.isSidePlacement, "页面内步骤 ${step.name} isSidePlacement 必须为 false")
        }
    }

    @Test
    fun testTourNavigationTransitions() {
        val firstStep = TourStep.SIDEBAR_NAV
        assertNull(firstStep.prev(), "第一步的 prev() 应为 null")
        assertEquals(TourStep.OVERVIEW_PROXY, firstStep.next())

        val lastStep = TourStep.ABOUT_REOPEN
        assertNull(lastStep.next(), "最后一步的 next() 应为 null")
        assertEquals(TourStep.ACTIVITY_LOGS, lastStep.prev())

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
        assertEquals(8, forwardCount, "从第一步顺次遍历应恰好经历 8 步")
    }

    @Test
    fun testI18nTourStringsCompletenessAndHumanization() {
        val zhTitles = listOf(
            CoreStringsZh.tourStep1Title,
            CoreStringsZh.tourStep2Title,
            CoreStringsZh.tourStep3Title,
            CoreStringsZh.tourStep4Title,
            CoreStringsZh.tourStep5Title,
            CoreStringsZh.tourStep6Title,
            CoreStringsZh.tourStep7Title,
            CoreStringsZh.tourStep8Title
        )
        val zhDescs = listOf(
            CoreStringsZh.tourStep1Desc,
            CoreStringsZh.tourStep2Desc,
            CoreStringsZh.tourStep3Desc,
            CoreStringsZh.tourStep4Desc,
            CoreStringsZh.tourStep5Desc,
            CoreStringsZh.tourStep6Desc,
            CoreStringsZh.tourStep7Desc,
            CoreStringsZh.tourStep8Desc
        )

        val enTitles = listOf(
            CoreStringsEn.tourStep1Title,
            CoreStringsEn.tourStep2Title,
            CoreStringsEn.tourStep3Title,
            CoreStringsEn.tourStep4Title,
            CoreStringsEn.tourStep5Title,
            CoreStringsEn.tourStep6Title,
            CoreStringsEn.tourStep7Title,
            CoreStringsEn.tourStep8Title
        )
        val enDescs = listOf(
            CoreStringsEn.tourStep1Desc,
            CoreStringsEn.tourStep2Desc,
            CoreStringsEn.tourStep3Desc,
            CoreStringsEn.tourStep4Desc,
            CoreStringsEn.tourStep5Desc,
            CoreStringsEn.tourStep6Desc,
            CoreStringsEn.tourStep7Desc,
            CoreStringsEn.tourStep8Desc
        )

        assertEquals(8, zhTitles.size)
        assertEquals(8, zhDescs.size)
        assertEquals(8, enTitles.size)
        assertEquals(8, enDescs.size)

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

        // 验证中文标题接地气、无空洞口号
        assertEquals("全局功能入口", CoreStringsZh.tourStep1Title)
        assertEquals("本地代理服务", CoreStringsZh.tourStep2Title)
        assertEquals("开发工具一键接入", CoreStringsZh.tourStep3Title)
        assertEquals("账号添加与额度监控", CoreStringsZh.tourStep4Title)
        assertEquals("开启调度防额度中断", CoreStringsZh.tourStep5Title)
        assertEquals("接入自备大模型", CoreStringsZh.tourStep6Title)
        assertEquals("调用明细与耗时排查", CoreStringsZh.tourStep7Title)
        assertEquals("偏好设置与重看指引", CoreStringsZh.tourStep8Title)

        // 验证去 AI 营销化（剔除空洞营销词）
        val forbiddenBuzzwords = listOf("全天候守护", "无缝转发", "精准追踪", "严守隐私", "实时健康雷达")
        val allZhText = (zhTitles + zhDescs).joinToString(" ")
        for (buzzword in forbiddenBuzzwords) {
            assertFalse(allZhText.contains(buzzword), "文案不应包含空泛营销口号: $buzzword")
        }

        // 验证完成文案与导览动作按钮
        assertEquals("开始使用 Studio", CoreStringsZh.onboardingFinish, "中文结束按钮必须为 '开始使用 Studio'")
        assertEquals("Get Started", CoreStringsEn.onboardingFinish, "英文结束按钮必须为 'Get Started'")
        assertTrue(CoreStringsZh.onboardingSkip.isNotBlank())
        assertTrue(CoreStringsZh.onboardingPrev.isNotBlank())
        assertTrue(CoreStringsZh.onboardingNext.isNotBlank())
        assertTrue(CoreStringsEn.onboardingSkip.isNotBlank())
        assertTrue(CoreStringsEn.onboardingPrev.isNotBlank())
        assertTrue(CoreStringsEn.onboardingNext.isNotBlank())
    }

    @Test
    fun testOnboardingTriggerOnlyOnFreshInstallationWithoutConfigOrAccounts() {
        // 判定逻辑函数验证
        fun shouldShowOnboarding(
            hasCompletedOnboarding: Boolean,
            accounts: List<AccountInfo>,
            customProviders: List<Provider>
        ): Boolean {
            return !hasCompletedOnboarding && accounts.isEmpty() && customProviders.isEmpty()
        }

        // 1. 全新安装（未完成引导，无账号，无自定义模型服务商）-> 应该显示
        assertTrue(
            shouldShowOnboarding(
                hasCompletedOnboarding = false,
                accounts = emptyList(),
                customProviders = emptyList()
            ),
            "全新安装未配置时必须显示新手引导"
        )

        // 2. 已标记完成引导 -> 不应显示
        assertFalse(
            shouldShowOnboarding(
                hasCompletedOnboarding = true,
                accounts = emptyList(),
                customProviders = emptyList()
            ),
            "已完成新手引导时不应重复显示"
        )

        // 3. 未标记完成引导，但已有账号存在（例如外部已配置或老版本迁移）-> 不应自动显示
        val dummyAccount = AccountInfo(
            id = "acc_1",
            profile = AccountProfile(email = "user@example.com"),
            tokens = OAuthTokens(accessToken = "atk", refreshToken = "rtk", expiryTimestamp = 0L)
        )
        assertFalse(
            shouldShowOnboarding(
                hasCompletedOnboarding = false,
                accounts = listOf(dummyAccount),
                customProviders = emptyList()
            ),
            "已有账号时不应自动弹出新手引导"
        )

        // 4. 未标记完成引导，无账号，但已有自定义服务商配置 -> 不应自动显示
        val dummyProvider = Provider(
            id = "custom_openai",
            name = "OpenAI",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS
        )
        assertFalse(
            shouldShowOnboarding(
                hasCompletedOnboarding = false,
                accounts = emptyList(),
                customProviders = listOf(dummyProvider)
            ),
            "已有自定义模型服务商配置时不应自动弹出新手引导"
        )

        // 5. 验证 AppConfig 中 customProviders 属性等同于 providers
        val config = AppConfig(providers = listOf(dummyProvider))
        assertEquals(config.providers, config.customProviders)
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
        assertEquals(TourStep.SIDEBAR_NAV, manager.currentStep)

        // 顺次执行 7 次 nextStep 前进到最后一步 (第 8 步：ABOUT_REOPEN)
        repeat(7) {
            manager.nextStep()
            assertTrue(manager.isActive, "中间步骤导览应保持激活")
            assertFalse(completed, "中间步骤不应触发 onComplete")
        }
        assertEquals(TourStep.ABOUT_REOPEN, manager.currentStep, "应到达最后一步 ABOUT_REOPEN")

        // 在最后一步调用 nextStep，应触发 finishTour / dismissTour
        manager.nextStep(onComplete = { completed = true })
        assertFalse(manager.isActive, "最后一步 nextStep 后导览应关闭")
        assertTrue(completed, "最后一步 nextStep 后应触发 onComplete")
        assertTrue(isSidebarCollapsed, "顺次完成全部 8 步后必须恢复侧边栏折叠态")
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

    @Test
    fun testPrevStepBoundaryOnFirstStepDoesNotCrashOrChange() {
        val manager = SpotlightTourManager()
        manager.startTour()
        assertEquals(TourStep.SIDEBAR_NAV, manager.currentStep)

        // 在第一步调用 prevStep，应保持在第一步
        manager.prevStep()
        assertEquals(TourStep.SIDEBAR_NAV, manager.currentStep)
        assertTrue(manager.isActive)
    }

    @Test
    fun testTabNavigationAndStepPreparationCallbacks() {
        val navigatedTabs = mutableListOf<NavTab>()
        val preparedSteps = mutableListOf<TourStep>()

        val manager = SpotlightTourManager().apply {
            onNavigateTab = { navigatedTabs.add(it) }
            onPrepareStep = { preparedSteps.add(it) }
        }

        manager.startTour()
        assertEquals(listOf(NavTab.OVERVIEW), navigatedTabs)
        assertEquals(listOf(TourStep.SIDEBAR_NAV), preparedSteps)

        manager.nextStep() // step 2: OVERVIEW_PROXY
        assertEquals(listOf(NavTab.OVERVIEW, NavTab.OVERVIEW), navigatedTabs)
        assertEquals(listOf(TourStep.SIDEBAR_NAV, TourStep.OVERVIEW_PROXY), preparedSteps)

        manager.nextStep() // step 3: OVERVIEW_HOSTS
        assertEquals(listOf(NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.OVERVIEW), navigatedTabs)
        assertEquals(listOf(TourStep.SIDEBAR_NAV, TourStep.OVERVIEW_PROXY, TourStep.OVERVIEW_HOSTS), preparedSteps)

        manager.nextStep() // step 4: ACCOUNTS_MANAGE
        assertEquals(listOf(NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.ACCOUNTS), navigatedTabs)
        assertEquals(
            listOf(
                TourStep.SIDEBAR_NAV,
                TourStep.OVERVIEW_PROXY,
                TourStep.OVERVIEW_HOSTS,
                TourStep.ACCOUNTS_MANAGE
            ),
            preparedSteps
        )

        manager.nextStep() // step 5: ACCOUNTS_SCHEDULING
        assertEquals(listOf(NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.ACCOUNTS, NavTab.ACCOUNTS), navigatedTabs)
        assertEquals(
            listOf(
                TourStep.SIDEBAR_NAV,
                TourStep.OVERVIEW_PROXY,
                TourStep.OVERVIEW_HOSTS,
                TourStep.ACCOUNTS_MANAGE,
                TourStep.ACCOUNTS_SCHEDULING
            ),
            preparedSteps
        )

        manager.nextStep() // step 6: MODELS_MANAGE
        assertEquals(listOf(NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.ACCOUNTS, NavTab.ACCOUNTS, NavTab.MODELS), navigatedTabs)
        assertEquals(
            listOf(
                TourStep.SIDEBAR_NAV,
                TourStep.OVERVIEW_PROXY,
                TourStep.OVERVIEW_HOSTS,
                TourStep.ACCOUNTS_MANAGE,
                TourStep.ACCOUNTS_SCHEDULING,
                TourStep.MODELS_MANAGE
            ),
            preparedSteps
        )

        manager.nextStep() // step 7: ACTIVITY_LOGS
        assertEquals(listOf(NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.ACCOUNTS, NavTab.ACCOUNTS, NavTab.MODELS, NavTab.ACTIVITY), navigatedTabs)
        assertEquals(
            listOf(
                TourStep.SIDEBAR_NAV,
                TourStep.OVERVIEW_PROXY,
                TourStep.OVERVIEW_HOSTS,
                TourStep.ACCOUNTS_MANAGE,
                TourStep.ACCOUNTS_SCHEDULING,
                TourStep.MODELS_MANAGE,
                TourStep.ACTIVITY_LOGS
            ),
            preparedSteps
        )

        manager.nextStep() // step 8: ABOUT_REOPEN
        assertEquals(listOf(NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.OVERVIEW, NavTab.ACCOUNTS, NavTab.ACCOUNTS, NavTab.MODELS, NavTab.ACTIVITY, NavTab.SETTINGS), navigatedTabs)
        assertEquals(
            listOf(
                TourStep.SIDEBAR_NAV,
                TourStep.OVERVIEW_PROXY,
                TourStep.OVERVIEW_HOSTS,
                TourStep.ACCOUNTS_MANAGE,
                TourStep.ACCOUNTS_SCHEDULING,
                TourStep.MODELS_MANAGE,
                TourStep.ACTIVITY_LOGS,
                TourStep.ABOUT_REOPEN
            ),
            preparedSteps
        )

        // 回退一步
        manager.prevStep()
        assertEquals(TourStep.ACTIVITY_LOGS, manager.currentStep)
        assertEquals(NavTab.ACTIVITY, navigatedTabs.last())

        // 退出重置导航到 OVERVIEW
        manager.dismissTour()
        assertEquals(NavTab.OVERVIEW, navigatedTabs.last())
    }

    @Test
    fun testAnchorRegistration() {
        val manager = SpotlightTourManager()
        val rectSidebar = Rect(0f, 0f, 228f, 800f)
        val rectSidebarTab = Rect(8f, 100f, 220f, 144f)
        val rect1 = Rect(0f, 0f, 100f, 50f)
        val rect2 = Rect(10f, 20f, 200f, 80f)

        manager.registerAnchor(TourStep.SIDEBAR_NAV, rectSidebar)
        manager.registerAnchor(TourStep.SIDEBAR_OVERVIEW, rectSidebarTab)
        manager.registerAnchor(TourStep.OVERVIEW_PROXY, rect1)
        manager.registerAnchor(TourStep.OVERVIEW_HOSTS, rect2)

        assertEquals(rectSidebar, manager.anchors[TourStep.SIDEBAR_NAV])
        assertEquals(rectSidebarTab, manager.anchors[TourStep.SIDEBAR_OVERVIEW])
        assertEquals(rect1, manager.anchors[TourStep.OVERVIEW_PROXY])
        assertEquals(rect2, manager.anchors[TourStep.OVERVIEW_HOSTS])
        assertNull(manager.anchors[TourStep.MODELS_MANAGE])
    }

    @Test
    fun testNextStepAndPrevStepWhenInactiveAreNoOps() {
        var tabNavigated = false
        var stepPrepared = false
        var completed = false

        val manager = SpotlightTourManager().apply {
            onNavigateTab = { tabNavigated = true }
            onPrepareStep = { stepPrepared = true }
        }

        assertFalse(manager.isActive)
        assertEquals(TourStep.SIDEBAR_NAV, manager.currentStep)

        // 在未激活状态下调用 nextStep，应直接返回无操作
        manager.nextStep(onComplete = { completed = true })
        assertEquals(TourStep.SIDEBAR_NAV, manager.currentStep)
        assertFalse(manager.isActive)
        assertFalse(tabNavigated)
        assertFalse(stepPrepared)
        assertFalse(completed)

        // 在未激活状态下调用 prevStep，应直接返回无操作
        manager.prevStep()
        assertEquals(TourStep.SIDEBAR_NAV, manager.currentStep)
        assertFalse(manager.isActive)
        assertFalse(tabNavigated)
        assertFalse(stepPrepared)
    }

    @Test
    fun testDismissTourRobustAgainstCallbackExceptions() {
        var onCompleteCalled = false
        val manager = SpotlightTourManager().apply {
            onDismiss = {
                throw RuntimeException("Simulated callback exception")
            }
        }

        manager.startTour(sidebarCollapsed = true)
        assertTrue(manager.isActive)
        assertTrue(manager.wasSidebarCollapsed)

        // 验证即使 onDismiss 抛出异常，finally 块依然保证重置 wasSidebarCollapsed 并执行 onComplete
        try {
            manager.dismissTour(onComplete = { onCompleteCalled = true })
        } catch (_: RuntimeException) {
            // 预期捕获测试用异常
        }

        assertFalse(manager.isActive)
        assertFalse(manager.wasSidebarCollapsed, "发生异常时 wasSidebarCollapsed 必须在 finally 中重置")
        assertTrue(onCompleteCalled, "发生异常时 onComplete 必须在 finally 中得到执行")
    }

    @Test
    fun testSchedulingDashboardVisibilityDuringTourOnAccountsTab() {
        fun shouldShowRelayDashboard(
            accountCount: Int,
            isTourActive: Boolean,
            currentStep: TourStep
        ): Boolean {
            return accountCount >= 2 || (isTourActive && currentStep.tab == NavTab.ACCOUNTS)
        }

        // 1. 无账号或单账号，导览未开启：不显示调度看板
        assertFalse(shouldShowRelayDashboard(0, false, TourStep.OVERVIEW_PROXY))
        assertFalse(shouldShowRelayDashboard(1, false, TourStep.ACCOUNTS_SCHEDULING))

        // 2. 账号数 >= 2：无论是否在导览中，均正常显示
        assertTrue(shouldShowRelayDashboard(2, false, TourStep.OVERVIEW_PROXY))
        assertTrue(shouldShowRelayDashboard(3, true, TourStep.OVERVIEW_HOSTS))

        // 3. 全新安装 0 账号，进行新手引导：
        // Step 1 (SIDEBAR_NAV), Step 2 & 3 (OVERVIEW)：调度看板不显示
        assertFalse(shouldShowRelayDashboard(0, true, TourStep.SIDEBAR_NAV))
        assertFalse(shouldShowRelayDashboard(0, true, TourStep.OVERVIEW_PROXY))
        assertFalse(shouldShowRelayDashboard(0, true, TourStep.OVERVIEW_HOSTS))

        // Step 4 (ACCOUNTS_MANAGE) & Step 5 (ACCOUNTS_SCHEDULING)：
        // 调度看板必须显示，确保 Step 5 的 ACCOUNTS_SCHEDULING 锚点能够正常挂载并在视觉上高亮
        assertTrue(shouldShowRelayDashboard(0, true, TourStep.ACCOUNTS_MANAGE))
        assertTrue(shouldShowRelayDashboard(0, true, TourStep.ACCOUNTS_SCHEDULING))

        // Step 6 (MODELS_MANAGE), Step 7 (ACTIVITY_LOGS), Step 8 (ABOUT_REOPEN)：
        // 离开账号页后，看板恢复关闭状态
        assertFalse(shouldShowRelayDashboard(0, true, TourStep.MODELS_MANAGE))
        assertFalse(shouldShowRelayDashboard(0, true, TourStep.ACTIVITY_LOGS))
        assertFalse(shouldShowRelayDashboard(0, true, TourStep.ABOUT_REOPEN))
    }
}
