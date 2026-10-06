package com.yuzhiqiang.antigravity.services.routing

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision
import com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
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
        isRelayed: Boolean = false
    ) = ActivityLog(
        id = "test-log-1",
        timestamp = System.currentTimeMillis(),
        method = "POST",
        path = "/v1/chat/completions",
        clientSource = clientSource,
        routedAccountEmail = accountEmail,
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
            reasonSummary = "备用号临期抢跑",
            detailExplanation = "备用号周额度约 11 小时后清零，优先由它代跑消耗，免得浪费",
            candidateCount = 3,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 1700L
        )

        val summary = RouteAttributionFormatter.format(log)

        assertTrue(
            summary.singleLineHeadline.contains("Antigravity 2.0 调度至 demo049@lab.test：备用号周额度约 11 小时后清零，优先由它代跑消耗，免得浪费 · 耗时 1.7s"),
            "单行调度条文案必须为自然叙事格式，实际为: ${summary.singleLineHeadline}"
        )
        assertFalse(
            summary.singleLineHeadline.contains("临期优先"),
            "不再使用语意含糊的'临期优先'"
        )
    }

    @Test
    fun testFailoverExhaustedNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "demo049@lab.test",
            category = DecisionCategory.FAILOVER_EXHAUSTED,
            reasonSummary = "主号额度告急接替",
            detailExplanation = "主号额度已跌破安全线，由备用号接力响应",
            candidateCount = 2,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "VS Code 插件",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 850L
        )

        val summary = RouteAttributionFormatter.format(log)

        assertTrue(
            summary.singleLineHeadline.contains("VS Code 插件 调度至 demo049@lab.test：主号额度已跌破安全线，由备用号接力响应 · 耗时 850ms"),
            "主号额度不足时必须使用清晰的'主号额度告急接替'叙事，实际为: ${summary.singleLineHeadline}"
        )
        assertFalse(
            summary.singleLineHeadline.contains("智能接力"),
            "消除模糊的'智能接力'单行原因"
        )
    }

    @Test
    fun testFailoverRateLimitNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "demo049@lab.test",
            category = DecisionCategory.FAILOVER_RATE_LIMIT,
            reasonSummary = "遇限流冷却避让",
            detailExplanation = "主号遭遇限流，正在冷却避让中，由备用号临时顶替",
            candidateCount = 2,
            isRelayed = true,
            triggeredByFailure = true
        )
        val log = createLog(
            clientSource = "Antigravity IDE",
            accountEmail = "demo049@lab.test",
            decision = decision,
            durationMs = 1200L
        )

        val summary = RouteAttributionFormatter.format(log)

        assertTrue(
            summary.singleLineHeadline.contains("Antigravity IDE 调度至 demo049@lab.test：主号遭遇限流，正在冷却避让中，由备用号临时顶替 · 耗时 1.2s"),
            "遭遇限流时必须使用明确的'遇限流冷却避让'叙事，消除纯 429 代码困惑，实际为: ${summary.singleLineHeadline}"
        )
        assertFalse(
            summary.singleLineHeadline.contains("429 避让"),
            "不再使用生硬代码'429 避让'"
        )
    }

    @Test
    fun testHostPrimaryStableServiceNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-primary",
            accountEmail = "demo050@lab.test",
            category = DecisionCategory.HOST_PRIMARY,
            reasonSummary = "主号稳定服务",
            detailExplanation = "主号额度在安全线以上，稳定提供服务",
            candidateCount = 1,
            isRelayed = false
        )
        val log = createLog(
            clientSource = "Antigravity CLI",
            accountEmail = "demo050@lab.test",
            decision = decision,
            durationMs = 500L
        )

        val summary = RouteAttributionFormatter.format(log)

        assertTrue(
            summary.singleLineHeadline.contains("Antigravity CLI 调度至 demo050@lab.test：主号额度在安全线以上，稳定提供服务 · 耗时 500ms"),
            "主号正常服务时必须表达'主号稳定服务'，实际为: ${summary.singleLineHeadline}"
        )
    }

    @Test
    fun testLastGaspFallbackNarrativeHeadline() {
        val decision = AccountSelectionDecision(
            accountId = "acc-last",
            accountEmail = "demo051@lab.test",
            category = DecisionCategory.LAST_GASP_FALLBACK,
            reasonSummary = "全池见底·低额保底",
            detailExplanation = "全池账号额度均已见底，选择相对充裕的账号尽量保底响应",
            candidateCount = 3,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo051@lab.test",
            decision = decision,
            durationMs = 2100L
        )

        val summary = RouteAttributionFormatter.format(log)

        assertTrue(
            summary.singleLineHeadline.contains("全池账号额度均已见底，选择相对充裕的账号尽量保底响应"),
            "全池见底时必须清晰解释低额保底，实际为: ${summary.singleLineHeadline}"
        )
    }

    @Test
    fun testPrivacyModeMasksEmailInHeadlineAndExplanation() {
        val decision = AccountSelectionDecision(
            accountId = "acc-backup",
            accountEmail = "developer@company.com",
            category = DecisionCategory.PREEMPTIVE_RELAY,
            reasonSummary = "备用号临期抢跑",
            detailExplanation = "备用号 developer@company.com 周额度快过期，优先消耗",
            candidateCount = 2,
            isRelayed = true
        )
        val log = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "developer@company.com",
            decision = decision
        )

        val summary = RouteAttributionFormatter.format(log, privacyMode = true)

        assertFalse(
            summary.singleLineHeadline.contains("developer@company.com"),
            "隐私模式下邮箱必须脱敏"
        )
        assertTrue(
            summary.singleLineHeadline.contains("***@company.com") || summary.singleLineHeadline.contains("d***@company.com") || summary.singleLineHeadline.contains("d***@"),
            "隐私模式必须包含脱敏邮箱"
        )
    }

    @Test
    fun testFallbackDecisionUsesRefinedNarrative() {
        val relayedLog = createLog(
            clientSource = "Antigravity 2.0",
            accountEmail = "demo049@lab.test",
            decision = null,
            isRelayed = true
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
            relayedSummary.singleLineHeadline.contains("主号额度告急接替") || relayedSummary.selectionReasonText.contains("主号额度跌破安全线"),
            "接力 fallback 决策必须使用'主号额度告急接替'，实际为: ${relayedSummary.singleLineHeadline}"
        )

        assertEquals(DecisionCategory.HOST_PRIMARY, directSummary.category)
        assertTrue(
            directSummary.singleLineHeadline.contains("主号稳定服务") || directSummary.selectionReasonText.contains("主号额度健康"),
            "直连 fallback 决策必须使用'主号稳定服务'，实际为: ${directSummary.singleLineHeadline}"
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
        // 日志在后续因为 429 发生 failover，isRelayed 变为 true，routedAccountEmail 变为 backup
        val logAfterFailover = createLog(
            clientSource = "Antigravity IDE",
            accountEmail = "demo049@lab.test",
            decision = staleHostDecision,
            durationMs = 900L,
            isRelayed = true
        )

        val summary = RouteAttributionFormatter.format(logAfterFailover)

        assertEquals(DecisionCategory.FAILOVER_RATE_LIMIT, summary.category, "当日志已发生换号时，旧决策必须对齐为避让限流")
        assertTrue(summary.isRelayed, "isRelayed 必须保持为 true")
        assertTrue(
            summary.singleLineHeadline.contains("demo049@lab.test"),
            "快讯横幅必须显示接力后实际响应的账号"
        )
        assertTrue(
            summary.singleLineHeadline.contains("遇限流冷却避让") || summary.singleLineHeadline.contains("遭遇限流或异常"),
            "文案必须为限流避让叙事，实际为: ${summary.singleLineHeadline}"
        )
        assertFalse(
            summary.singleLineHeadline.contains("主号稳定服务"),
            "接力日志绝不能显示'主号稳定服务'"
        )
    }

    @Test
    fun testFallbackDecisionForStickyAndRoundRobin() {
        val stickyLog = createLog(
            clientSource = "Antigravity IDE",
            accountEmail = "demo052@lab.test",
            decision = null,
            isRelayed = false
        ).copy(routingStrategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION)

        val rrLog = createLog(
            clientSource = "Antigravity CLI",
            accountEmail = "demo053@lab.test",
            decision = null,
            isRelayed = false
        ).copy(routingStrategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN)

        val stickySummary = RouteAttributionFormatter.format(stickyLog)
        val rrSummary = RouteAttributionFormatter.format(rrLog)

        assertEquals(DecisionCategory.STICKY_SESSION, stickySummary.category)
        assertTrue(stickySummary.singleLineHeadline.contains("会话固定绑定"))

        assertEquals(DecisionCategory.ROUND_ROBIN, rrSummary.category)
        assertTrue(rrSummary.singleLineHeadline.contains("多号轮流分发"))
    }
}
