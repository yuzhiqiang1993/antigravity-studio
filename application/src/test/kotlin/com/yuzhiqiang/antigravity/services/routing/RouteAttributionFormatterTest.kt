package com.yuzhiqiang.antigravity.services.routing

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision
import com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class RouteAttributionFormatterTest {

    private fun createLog(
        clientSource: String = "Antigravity 2.0",
        accountEmail: String = "demo048@lab.test",
        decision: AccountSelectionDecision? = null,
        durationMs: Long = 1700L,
        outputTokens: Long? = 512L,
        totalTokens: Long? = 1000L,
        cacheReadTokens: Long? = 400L,
        isRelayed: Boolean = false,
        hostAccountEmail: String? = null
    ) = ActivityLog(
        id = "test-log-1",
        timestamp = System.currentTimeMillis(),
        method = "POST",
        path = "/v1/chat/completions",
        clientSource = clientSource,
        routedAccountEmail = accountEmail,
        hostAccountEmail = hostAccountEmail,
        selectionDecision = decision,
        durationMs = durationMs,
        outputTokens = outputTokens,
        totalTokens = totalTokens,
        cacheReadTokens = cacheReadTokens,
        isRelayed = isRelayed,
        modelIdentity = ActivityModelIdentity(displayName = "gemini-2.5-pro")
    )

    @Test
    fun testPreemptiveRelayNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "demo049@lab.test",
            category = DecisionCategory.PREEMPTIVE_RELAY,
            reasonSummary = "重置优先调度",
            detailExplanation = "分配至 demo049@lab.test，该账号 5 小时额度健康，周额度约 11 小时后清零，优先使用以免浪费",
            candidateCount = 3,
            winnerResetCountdownSec = 11 * 3600L,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 1700L,
            isRelayed = true
        )

        val summary = RouteAttributionFormatter.format(log)

        assertEquals(
            "来自 Antigravity 2.0 的会话，使用 gemini-2.5-pro 模型，当前策略是：重置优先，分配至 demo049@lab.test，该账号 5 小时额度健康，周额度约 11 小时后清零，优先使用以免浪费 · 耗时 1.7s · 512 token · 命中 40% 缓存",
            summary.singleLineHeadline
        )
    }

    @Test
    fun testEnglishNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "demo049@lab.test",
            category = DecisionCategory.PREEMPTIVE_RELAY,
            reasonSummary = "Reset First Dispatch",
            detailExplanation = "Routed to demo049@lab.test with healthy 5h quota; weekly quota resets in ~11h, prioritized to prevent waste",
            candidateCount = 3,
            winnerResetCountdownSec = 11 * 3600L,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 1700L,
            isRelayed = true
        )

        val summary = RouteAttributionFormatter.format(log, strings = com.yuzhiqiang.antigravity.i18n.StringsEn)

        assertEquals(
            "Session from Antigravity 2.0 using gemini-2.5-pro, strategy: Reset First. Routed to demo049@lab.test with healthy 5h quota; weekly quota resets in ~11h, prioritized to prevent waste · latency 1.7s · 512 tokens · 40% cache hit",
            summary.singleLineHeadline
        )
        assertEquals("Reset First", summary.strategyDisplayName)
    }


    @Test
    fun testResetFirstHostFastestNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-host",
            accountEmail = "demo054@lab.test",
            category = DecisionCategory.HOST_PRIMARY,
            reasonSummary = "重置优先服务",
            detailExplanation = "主号自身周额度最快重置，分配至主号：demo054@lab.test 优先使用以免浪费",
            candidateCount = 2,
            isRelayed = false
        )
        val log = createLog(
            clientSource = "Antigravity IDE",
            accountEmail = "demo054@lab.test",
            decision = decision,
            durationMs = 450L,
            outputTokens = null,
            totalTokens = null,
            cacheReadTokens = null,
            isRelayed = false
        ).copy(routingStrategy = AccountPoolRelayStrategy.RESET_FIRST)

        val summary = RouteAttributionFormatter.format(log)

        assertEquals(
            "来自 Antigravity IDE 的会话，使用 gemini-2.5-pro 模型，当前策略是：重置优先，主号自身周额度最快重置，分配至主号：demo054@lab.test 优先使用以免浪费 · 耗时 450ms",
            summary.singleLineHeadline
        )
    }

    @Test
    fun testHostPrimaryStableServiceNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-primary",
            accountEmail = "demo050@lab.test",
            category = DecisionCategory.HOST_PRIMARY,
            reasonSummary = "主号稳定服务",
            detailExplanation = "主号额度健康，分配至主号：demo050@lab.test",
            candidateCount = 1,
            isRelayed = false
        )
        val log = createLog(
            clientSource = "Antigravity CLI",
            accountEmail = "demo050@lab.test",
            decision = decision,
            durationMs = 500L,
            outputTokens = null,
            totalTokens = null,
            cacheReadTokens = null,
            isRelayed = false
        )

        val summary = RouteAttributionFormatter.format(log)

        assertEquals(
            "来自 Antigravity CLI 的会话，使用 gemini-2.5-pro 模型，当前策略是：故障转移，主号额度健康，分配至主号：demo050@lab.test · 耗时 500ms",
            summary.singleLineHeadline
        )
    }

    @Test
    fun testFailoverExhaustedNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "demo049@lab.test",
            category = DecisionCategory.FAILOVER_EXHAUSTED,
            reasonSummary = "主号额度告急接替",
            detailExplanation = "账号 demo050@lab.test 额度告急，已切换至 demo049@lab.test 接管",
            candidateCount = 2,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "VS Code 插件",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 850L,
            outputTokens = null,
            totalTokens = null,
            cacheReadTokens = null,
            isRelayed = true,
            hostAccountEmail = "demo050@lab.test"
        )

        val summary = RouteAttributionFormatter.format(log)

        assertEquals(
            "来自 VS Code 插件 的会话，使用 gemini-2.5-pro 模型，当前策略是：故障转移，账号 demo050@lab.test 额度告急，已切换至 demo049@lab.test 接管 · 耗时 850ms",
            summary.singleLineHeadline
        )
    }

    @Test
    fun testFailoverRateLimitNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "demo049@lab.test",
            category = DecisionCategory.FAILOVER_RATE_LIMIT,
            reasonSummary = "遇限流冷却避让",
            detailExplanation = "账号 demo050@lab.test 遭遇 429 限流正在冷却，已切换至 demo049@lab.test 接管",
            candidateCount = 2,
            isRelayed = true,
            triggeredByFailure = true
        )
        val log = createLog(
            clientSource = "Antigravity IDE",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 1200L,
            outputTokens = null,
            totalTokens = null,
            cacheReadTokens = null,
            isRelayed = true,
            hostAccountEmail = "demo050@lab.test"
        )

        val summary = RouteAttributionFormatter.format(log)

        assertEquals(
            "来自 Antigravity IDE 的会话，使用 gemini-2.5-pro 模型，当前策略是：故障转移，账号 demo050@lab.test 遭遇 429 限流正在冷却，已切换至 demo049@lab.test 接管 · 耗时 1.2s",
            summary.singleLineHeadline
        )
    }

    @Test
    fun testStickySessionNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "session-acc",
            accountEmail = "demo052@lab.test",
            category = DecisionCategory.STICKY_SESSION,
            reasonSummary = "粘性会话专属分发",
            detailExplanation = "当前窗口已绑定专属账号，分配至：demo052@lab.test 保持上下文稳定",
            candidateCount = 3,
            isRelayed = false
        )
        val log = createLog(
            clientSource = "Antigravity IDE",
            accountEmail = "demo052@lab.test",
            decision = decision,
            durationMs = 600L,
            outputTokens = null,
            totalTokens = null,
            cacheReadTokens = null,
            isRelayed = false
        ).copy(routingStrategy = AccountPoolRelayStrategy.STICKY_SESSION)

        val summary = RouteAttributionFormatter.format(log)

        assertEquals(
            "来自 Antigravity IDE 的会话，使用 gemini-2.5-pro 模型，当前策略是：粘性会话，当前窗口已绑定专属账号，分配至：demo052@lab.test 保持上下文稳定 · 耗时 600ms",
            summary.singleLineHeadline
        )
    }

    @Test
    fun testRoundRobinNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "rr-acc",
            accountEmail = "demo053@lab.test",
            category = DecisionCategory.ROUND_ROBIN,
            reasonSummary = "负载均衡轮流分发",
            detailExplanation = "请求轮流均摊，分配至当前轮次账号：demo053@lab.test",
            candidateCount = 4,
            isRelayed = false
        )
        val log = createLog(
            clientSource = "Antigravity CLI",
            accountEmail = "demo053@lab.test",
            decision = decision,
            durationMs = 400L,
            outputTokens = null,
            totalTokens = null,
            cacheReadTokens = null,
            isRelayed = false
        ).copy(routingStrategy = AccountPoolRelayStrategy.ROUND_ROBIN)

        val summary = RouteAttributionFormatter.format(log)

        assertEquals(
            "来自 Antigravity CLI 的会话，使用 gemini-2.5-pro 模型，当前策略是：负载均衡，请求轮流均摊，分配至当前轮次账号：demo053@lab.test · 耗时 400ms",
            summary.singleLineHeadline
        )
    }

    @Test
    fun testLastGaspFallbackNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-last",
            accountEmail = "demo051@lab.test",
            category = DecisionCategory.LAST_GASP_FALLBACK,
            reasonSummary = "全池见底·低额保底",
            detailExplanation = "池内账号额度均已见底，分配至余量最多的账号尽量保底：demo051@lab.test",
            candidateCount = 3,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo051@lab.test",
            decision = decision,
            durationMs = 2100L,
            outputTokens = null,
            totalTokens = null,
            cacheReadTokens = null,
            isRelayed = true
        )

        val summary = RouteAttributionFormatter.format(log)

        assertEquals(
            "来自 Antigravity 2.0 的会话，使用 gemini-2.5-pro 模型，当前策略是：故障转移，池内账号额度均已见底，分配至余量最多的账号尽量保底：demo051@lab.test · 耗时 2.1s",
            summary.singleLineHeadline
        )
    }

    @Test
    fun testSoleActiveNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-sole",
            accountEmail = "demo055@lab.test",
            category = DecisionCategory.SOLE_ACTIVE,
            reasonSummary = "唯一可用号",
            detailExplanation = "池内仅有一个可用账号，直接分配至：demo055@lab.test",
            candidateCount = 1,
            isRelayed = false
        )
        val log = createLog(
            clientSource = "Antigravity IDE",
            accountEmail = "demo055@lab.test",
            decision = decision,
            durationMs = 300L,
            outputTokens = null,
            totalTokens = null,
            cacheReadTokens = null,
            isRelayed = false
        )

        val summary = RouteAttributionFormatter.format(log)

        assertEquals(
            "来自 Antigravity IDE 的会话，使用 gemini-2.5-pro 模型，当前策略是：故障转移，池内仅有一个可用账号，直接分配至：demo055@lab.test · 耗时 300ms",
            summary.singleLineHeadline
        )
    }

    @Test
    fun testPrivacyModeMasksEmailInHeadlineAndExplanation() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "developer@company.com",
            category = DecisionCategory.PREEMPTIVE_RELAY,
            reasonSummary = "重置优先调度",
            detailExplanation = "分配至 developer@company.com，该账号 5 小时额度健康，周额度约 11 小时后清零，优先使用以免浪费",
            candidateCount = 2,
            winnerResetCountdownSec = 11 * 3600L,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "developer@company.com",
            decision = decision,
            isRelayed = true
        )

        val summary = RouteAttributionFormatter.format(log, privacyMode = true)

        assertFalse(
            summary.singleLineHeadline.contains("developer@company.com"),
            "隐私模式下邮箱必须脱敏"
        )
        assertTrue(
            summary.singleLineHeadline.contains("d***@company.com") || summary.singleLineHeadline.contains("***@company.com"),
            "隐私模式必须包含脱敏邮箱"
        )
    }

    @Test
    fun testFallbackDecisionUsesRefinedNarrative() {
        val relayedLog = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo049@lab.test",
            decision = null,
            isRelayed = true,
            hostAccountEmail = "demo050@lab.test"
        )
        val directLog = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo050@lab.test",
            decision = null,
            isRelayed = false
        )

        val relayedSummary = RouteAttributionFormatter.format(relayedLog)
        val directSummary = RouteAttributionFormatter.format(directLog)

        assertEquals(DecisionCategory.FAILOVER_EXHAUSTED, relayedSummary.category)
        assertTrue(
            relayedSummary.singleLineHeadline.contains("账号 demo050@lab.test 额度告急，已切换至 demo049@lab.test 接管"),
            "接力 fallback 决策必须显示具体限流账号和切换目标，实际为: ${relayedSummary.singleLineHeadline}"
        )

        assertEquals(DecisionCategory.HOST_PRIMARY, directSummary.category)
        assertTrue(
            directSummary.singleLineHeadline.contains("主号额度健康，分配至主号：demo050@lab.test"),
            "直连 fallback 决策必须使用'主号额度健康，分配至主号'，实际为: ${directSummary.singleLineHeadline}"
        )
    }

    @Test
    fun testReconcileFailoverWhenLogRelayedMismatch() {
        val staleHostDecision = AccountSelectionDecision(
            accountId = "acc-primary",
            accountEmail = "demo050@lab.test",
            category = DecisionCategory.HOST_PRIMARY,
            reasonSummary = "主号稳定服务",
            detailExplanation = "主号额度在安全线以上，稳定提供服务",
            candidateCount = 2,
            isRelayed = false
        )
        val logAfterFailover = createLog(
            clientSource = "Antigravity IDE",
            accountEmail = "demo049@lab.test",
            decision = staleHostDecision,
            durationMs = 900L,
            outputTokens = null,
            totalTokens = null,
            cacheReadTokens = null,
            isRelayed = true,
            hostAccountEmail = "demo050@lab.test"
        )

        val summary = RouteAttributionFormatter.format(logAfterFailover)

        assertEquals(DecisionCategory.FAILOVER_RATE_LIMIT, summary.category, "当日志已发生换号时，旧决策必须对齐为避让限流")
        assertTrue(summary.isRelayed, "isRelayed 必须保持为 true")
        assertEquals(
            "来自 Antigravity IDE 的会话，使用 gemini-2.5-pro 模型，当前策略是：故障转移，账号 demo050@lab.test 遭遇 429 限流正在冷却，已切换至 demo049@lab.test 接管 · 耗时 900ms",
            summary.singleLineHeadline
        )
    }

    @Test
    fun testFallbackDecisionForStickyAndRoundRobin() {
        val stickyLog = createLog(
            clientSource = "Antigravity IDE",
            accountEmail = "demo052@lab.test",
            decision = null,
            isRelayed = false
        ).copy(routingStrategy = AccountPoolRelayStrategy.STICKY_SESSION)

        val rrLog = createLog(
            clientSource = "Antigravity CLI",
            accountEmail = "demo053@lab.test",
            decision = null,
            isRelayed = false
        ).copy(routingStrategy = AccountPoolRelayStrategy.ROUND_ROBIN)

        val stickySummary = RouteAttributionFormatter.format(stickyLog)
        val rrSummary = RouteAttributionFormatter.format(rrLog)

        assertEquals(DecisionCategory.STICKY_SESSION, stickySummary.category)
        assertTrue(stickySummary.singleLineHeadline.contains("当前策略是：粘性会话，当前窗口已绑定专属账号，分配至：demo052@lab.test 保持上下文稳定"))

        assertEquals(DecisionCategory.ROUND_ROBIN, rrSummary.category)
        assertTrue(rrSummary.singleLineHeadline.contains("当前策略是：负载均衡，请求轮流均摊，分配至当前轮次账号：demo053@lab.test"))
    }

    @Test
    fun testFailoverRateLimitTakesPrecedenceEvenUnderResetFirstStrategy() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "demo049@lab.test",
            category = DecisionCategory.FAILOVER_RATE_LIMIT,
            reasonSummary = "遇限流冷却避让",
            detailExplanation = "账号 demo050@lab.test 遭遇 429 限流正在冷却，已切换至 demo049@lab.test 接管",
            candidateCount = 2,
            isRelayed = true,
            triggeredByFailure = true
        )
        val log = createLog(
            clientSource = "Antigravity IDE",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 900L,
            isRelayed = true,
            hostAccountEmail = "demo050@lab.test"
        ).copy(routingStrategy = AccountPoolRelayStrategy.RESET_FIRST)

        val summary = RouteAttributionFormatter.format(log)

        assertTrue(
            summary.singleLineHeadline.contains("当前策略是：故障转移，账号 demo050@lab.test 遭遇 429 限流正在冷却，已切换至 demo049@lab.test 接管"),
            "在重置优先策略下若遭遇429限流换号，横幅必须准确揭示故障转移与429限流接管：${summary.singleLineHeadline}"
        )
    }

    @Test
    fun testExtractResetHoursFromMinutesAndZeroCountdown() {
        // 场景 1: countdown 为 0 秒
        val decisionZeroSec = AccountSelectionDecision(
            accountId = "acc-b",
            accountEmail = "demo056@lab.test",
            category = DecisionCategory.PREEMPTIVE_RELAY,
            reasonSummary = "重置优先调度",
            detailExplanation = "分配至 demo056@lab.test，该账号 5 小时额度健康，周额度即将清零",
            candidateCount = 2,
            winnerResetCountdownSec = 0L,
            isRelayed = true
        )
        val logZero = createLog(accountEmail = "demo056@lab.test", decision = decisionZeroSec, isRelayed = true)
        val summaryZero = RouteAttributionFormatter.format(logZero)
        assertTrue(summaryZero.singleLineHeadline.contains("周额度约 1 小时后清零"))

        // 场景 2: detailExplanation 中为分钟
        val decisionMinutes = AccountSelectionDecision(
            accountId = "acc-b",
            accountEmail = "demo056@lab.test",
            category = DecisionCategory.PREEMPTIVE_RELAY,
            reasonSummary = "重置优先调度",
            detailExplanation = "分配至 demo056@lab.test，该账号 5 小时额度健康，周额度约 30 分钟后清零，优先使用以免浪费",
            candidateCount = 2,
            winnerResetCountdownSec = null,
            isRelayed = true
        )
        val logMinutes = createLog(accountEmail = "demo056@lab.test", decision = decisionMinutes, isRelayed = true)
        val summaryMinutes = RouteAttributionFormatter.format(logMinutes)
        assertTrue(summaryMinutes.singleLineHeadline.contains("周额度约 1 小时后清零"))
    }

    @Test
    fun testPreemptiveRelayFormattedDaysAndHoursHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "demo049@lab.test",
            category = DecisionCategory.PREEMPTIVE_RELAY,
            reasonSummary = "重置优先调度",
            detailExplanation = "当前处于重置优先模式，周额度约 71 小时后清零，优先调用它抢先消耗，拒绝浪费。",
            candidateCount = 3,
            winnerResetCountdownSec = 71 * 3600L,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 1700L,
            isRelayed = true
        )

        val summary = RouteAttributionFormatter.format(log)

        assertTrue(
            summary.singleLineHeadline.contains("周额度约 2 天 23 小时后清零"),
            "超过24小时的倒计时必须格式化为'X 天 Y 小时'格式便于人类阅读，实际为: ${summary.singleLineHeadline}"
        )
        assertEquals("2 天 23 小时", summary.singleLineHeadline.substringAfter("周额度约 ").substringBefore("后清零"))
    }

    @Test
    fun testPreemptiveRelayFormattedHoursAndMinutesHeadline() {
        // 场景 1: 2小时 30分钟 (9000秒)
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "demo049@lab.test",
            category = DecisionCategory.PREEMPTIVE_RELAY,
            reasonSummary = "重置优先调度",
            detailExplanation = "分配至 demo049@lab.test，该账号 5 小时额度健康，周额度约 2 小时 30 分钟后清零，优先使用以免浪费",
            candidateCount = 3,
            winnerResetCountdownSec = 2 * 3600L + 30 * 60L,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 1700L,
            isRelayed = true
        )

        val summary = RouteAttributionFormatter.format(log)

        assertTrue(
            summary.singleLineHeadline.contains("周额度约 2 小时 30 分钟后清零"),
            "2小时30分钟倒计时必须精确展示小时与分钟，杜绝错误四舍五入为整小时，实际为: ${summary.singleLineHeadline}"
        )
        assertEquals("分配至 demo049@lab.test · 周额度约 2 小时 30 分钟 后重置", summary.compactReasonText)

        // 场景 2: winnerResetCountdownSec 为 null，从 detailExplanation 提取小时和分钟
        val fallbackDecision = decision.copy(winnerResetCountdownSec = null)
        val fallbackLog = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo049@lab.test",
            decision = fallbackDecision,
            durationMs = 1700L,
            isRelayed = true
        )
        val fallbackSummary = RouteAttributionFormatter.format(fallbackLog)
        assertEquals("分配至 demo049@lab.test · 周额度约 2 小时 30 分钟 后重置", fallbackSummary.compactReasonText)
    }

    @Test
    fun testCompactReasonOutputTokenTelemetryAndRequestedModelMapping() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "demo049@lab.test",
            category = DecisionCategory.PREEMPTIVE_RELAY,
            reasonSummary = "重置优先调度",
            detailExplanation = "分配至 demo049@lab.test，该账号 5 小时额度健康，周额度约 11 小时后清零，优先使用以免浪费",
            candidateCount = 3,
            winnerResetCountdownSec = 11 * 3600L,
            isRelayed = true
        )
        val completedLog = createLog(
            clientSource = "VS Code 插件",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 1700L,
            outputTokens = 109L,
            totalTokens = 1000L,
            cacheReadTokens = 950L,
            isRelayed = true
        ).copy(
            sessionId = "sess-123456",
            modelIdentity = ActivityModelIdentity(
                requestedModelId = "gpt-4o",
                runtimeModelId = "gemini-3.8-flash-high",
                displayName = "gemini-3.8-flash-high"
            )
        )

        val summary = RouteAttributionFormatter.format(completedLog)
        assertEquals("gpt-4o", summary.requestedModelName)
        assertEquals("gemini-3.8-flash-high", summary.modelDisplayName)
        assertEquals("分配至 demo049@lab.test · 周额度约 11 小时 后重置", summary.compactReasonText)
        assertTrue(summary.telemetryMetricText.contains("输出 109 Token"))
        assertFalse(summary.isPending)
        assertEquals("sess-123456", summary.sessionId)

        val pendingLog = completedLog.copy(isPending = true)
        val pendingSummary = RouteAttributionFormatter.format(pendingLog)
        assertTrue(pendingSummary.isPending)
        assertEquals("", pendingSummary.telemetryMetricText)
    }

    @Test
    fun testResponseModelNamePreservedObjectivelyWithoutHeuristicAlerts() {
        val officialVariantLog = createLog().copy(
            modelIdentity = ActivityModelIdentity(
                requestedModelId = "gemini-3.8-flash-high",
                runtimeModelId = "gemini-3.8-flash-high",
                responseModelId = "gemini-3.8-flash-n",
                displayName = "gemini-3.8-flash-high"
            )
        )
        val officialSummary = RouteAttributionFormatter.format(officialVariantLog)
        assertEquals("gemini-3.8-flash-n", officialSummary.responseModelName)
        assertEquals(null, officialSummary.modelAuditAlertText)

        val mismatchedLog = createLog().copy(
            modelIdentity = ActivityModelIdentity(
                requestedModelId = "claude-opus-4-6-thinking",
                runtimeModelId = "claude-opus-4-6-thinking",
                responseModelId = "gemini-2.5-flash",
                displayName = "claude-opus-4-6-thinking"
            )
        )
        val mismatchedSummary = RouteAttributionFormatter.format(mismatchedLog)
        assertEquals("gemini-2.5-flash", mismatchedSummary.responseModelName)
        assertEquals(null, mismatchedSummary.modelAuditAlertText)
    }

    @Test
    fun testByokModelSurfacesFriendlyNameInsteadOfInternalId() {
        val internalId = "byok-deepseek-deepseek-flash-385ccae4-max"
        val byokLog = createLog().copy(
            modelIdentity = ActivityModelIdentity(
                requestedModelId = internalId,
                runtimeModelId = internalId,
                providerConfigId = "p_deepseek",
                providerModelId = "deepseek-flash",
                bindingId = "b_deepseek_max",
                displayName = "DeepSeek V4.1 Flash"
            )
        )

        val summary = RouteAttributionFormatter.format(byokLog)

        // 展示层统一走用户可读名称，内部 id 不应出现在任何面向用户的文案里
        assertEquals("DeepSeek V4.1 Flash (Max)", summary.modelDisplayName)
        assertEquals(summary.modelDisplayName, summary.requestedModelName)
        assertFalse(summary.singleLineHeadline.contains(internalId))
        assertFalse(summary.requestMappingText.contains(internalId))
        assertFalse(summary.performanceMetricsText.contains(internalId))
    }

    @Test
    fun testUpstreamModelAlwaysSurfacedWhenReported() {
        fun logWithResponse(responseModelId: String?) = createLog().copy(
            modelIdentity = ActivityModelIdentity(
                requestedModelId = "DeepSeek V4.1 Flash",
                runtimeModelId = "deepseek-chat",
                responseModelId = responseModelId,
                displayName = "DeepSeek V4.1 Flash"
            )
        )

        // 上游回执与运行模型一致：无条件展示（模型名 vs 模型 ID 均有信息量）
        val sameModel = RouteAttributionFormatter.format(logWithResponse("deepseek-chat"))
        assertTrue(sameModel.isUpstreamModelReported)
        assertEquals("deepseek-chat", sameModel.upstreamModelName)

        // 上游实际跑的是别的版本：保留原始回执供展示层常驻
        val differentModel = RouteAttributionFormatter.format(logWithResponse("deepseek-reasoner"))
        assertTrue(differentModel.isUpstreamModelReported)
        assertEquals("deepseek-reasoner", differentModel.upstreamModelName)

        // 请求尚未收尾或上游没报告模型：标记为未确认，展示层据此保留历史结论
        val pendingModel = RouteAttributionFormatter.format(logWithResponse(null))
        assertFalse(pendingModel.isUpstreamModelReported)
        assertNull(pendingModel.upstreamModelName)
    }

    @Test
    fun testAttributionDistinguishesOfficialFromThirdPartyProvider() {
        val thirdParty = RouteAttributionFormatter.format(createLog().copy(providerName = "Magpie"))
        assertFalse(thirdParty.isOfficialRequest)
        assertEquals("Magpie", thirdParty.providerName)

        val official = RouteAttributionFormatter.format(
            createLog().copy(providerName = "Official Cloud Code", isOfficialPassthrough = true)
        )
        assertTrue(official.isOfficialRequest)
        assertEquals("Official Cloud Code", official.providerName)
    }
}
