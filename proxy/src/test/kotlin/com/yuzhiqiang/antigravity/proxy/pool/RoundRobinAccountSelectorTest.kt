package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class RoundRobinAccountSelectorTest {

    private fun createAccount(id: String, email: String): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = email),
            tokens = OAuthTokens(accessToken = "token_$id", refreshToken = "refresh_$id", expiryTimestamp = 9999999999L),
            claudeStatus = ClaudeStatus.UNTESTED
        )
    }

    private fun createSnapshot(account: AccountInfo, pct: Int): AccountQuotaSnapshot {
        return AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-5h",
                            displayName = "五小时额度",
                            family = "gemini",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = pct / 100.0,
                            percentage = pct
                        )
                    )
                )
            )
        )
    }

    @Test
    fun testRoundRobinRotationAcrossHealthyPool() {
        val acc1 = createAccount("acc1", "acc1@example.com")
        val acc2 = createAccount("acc2", "acc2@example.com")
        val acc3 = createAccount("acc3", "acc3@example.com")
        val allAccounts = listOf(acc1, acc2, acc3)

        val quotas = mapOf(
            acc1.id to createSnapshot(acc1, 100),
            acc2.id to createSnapshot(acc2, 100),
            acc3.id to createSnapshot(acc3, 100)
        )
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()
        val selector = RoundRobinAccountSelector()

        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = acc1,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        // 验证 3 次请求依次轮询到 pool 内的 3 个账号
        val res1 = selector.selectAccount(context, tracker, evaluator)
        val res2 = selector.selectAccount(context, tracker, evaluator)
        val res3 = selector.selectAccount(context, tracker, evaluator)

        assertNotNull(res1)
        assertNotNull(res2)
        assertNotNull(res3)
        val selectedIds = setOf(res1.id, res2.id, res3.id)
        assertEquals(3, selectedIds.size, "3 次轮询请求应均分覆盖 3 个健康账号")
    }

    @Test
    fun testOpenAccountsAreExcludedAndRecoveredAccountsRejoin() {
        val first = createAccount("first", "first@example.com")
        val second = createAccount("second", "second@example.com")
        var clock = 10_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 1,
            baseBackoffMs = 5_000L,
            jitterRatio = 0.0,
            timeProvider = { clock },
            randomProvider = { 0.0 }
        )
        val tracker = AccountCooldownTracker(circuitBreaker = breaker)
        val evaluator = AccountQuotaEvaluator()
        val selector = RoundRobinAccountSelector()
        val context = AccountSelectionContext(
            allAccounts = listOf(first, second),
            effectiveHost = first,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = mapOf(first.id to createSnapshot(first, 100), second.id to createSnapshot(second, 100)),
            effectiveCooldownMs = 0L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        breaker.recordFailure(first.id, "gemini", 500)
        assertEquals(second.id, selector.selectAccount(context, tracker, evaluator)?.id)
        breaker.recordFailure(second.id, "gemini", 429)
        assertNull(selector.selectAccount(context, tracker, evaluator))

        clock = 15_000L
        assertTrue(breaker.canAcquireLease(first.id, "gemini"))
        assertTrue(tracker.isAccountRateLimited(first.id, "gemini", 0L))
        breaker.recordSuccess(first.id, "gemini")
        assertEquals(first.id, selector.selectAccount(context, tracker, evaluator)?.id)
    }

    @Test
    fun testSubagentFollowsParentSessionAccount() {
        val parentMap = mutableMapOf<String, String>()
        val query = com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery { parentMap[it] }
        val stickySelector = StickySessionAccountSelector(parentSessionQuery = query)
        val selector = RoundRobinAccountSelector(stickySelector, parentSessionQuery = query)

        val host = createAccount("host", "host@example.com")
        val backup = createAccount("backup", "backup@example.com")
        val allAccounts = listOf(host, backup)

        val quotas = mapOf(
            host.id to createSnapshot(host, 100),
            backup.id to createSnapshot(backup, 100)
        )
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val parentSid = "parent_task_999"
        val subagentSid = "${parentSid}_subagent_1"
        parentMap[subagentSid] = parentSid

        val parentContext = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = host,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = parentSid
        )

        // 父会话发起请求，得到一个分配账号并记录在 stickySelector 中
        val parentSelected = selector.selectAccount(parentContext, tracker, evaluator)
        assertNotNull(parentSelected)

        // 子代理多次请求，必须均跟随父会话分配到的账号，不参与轮询漂移
        val subagentContext = parentContext.copy(sessionId = subagentSid)
        val subagentSelected1 = selector.selectAccount(subagentContext, tracker, evaluator)
        val subagentSelected2 = selector.selectAccount(subagentContext, tracker, evaluator)

        assertEquals(parentSelected.id, subagentSelected1?.id, "子代理第 1 次必须复用父会话账号")
        assertEquals(parentSelected.id, subagentSelected2?.id, "子代理第 2 次必须复用父会话账号")
    }

    @Test
    fun testSelectNextAfterFailureRotatesAndClearsStickyBinding() {
        val stickySelector = StickySessionAccountSelector()
        val selector = RoundRobinAccountSelector(stickySelector)

        val acc1 = createAccount("acc1", "acc1@example.com")
        val acc2 = createAccount("acc2", "acc2@example.com")
        val acc3 = createAccount("acc3", "acc3@example.com")
        val allAccounts = listOf(acc1, acc2, acc3)

        // 模拟 acc1 曾绑定在 stickySelector 中
        stickySelector.bindSession("sess_abc:gemini", acc1.id)
        assertEquals(acc1.id, stickySelector.getBoundAccountId("sess_abc:gemini"))

        val quotas = mapOf(
            acc1.id to createSnapshot(acc1, 100),
            acc2.id to createSnapshot(acc2, 100),
            acc3.id to createSnapshot(acc3, 100)
        )
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = acc1,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = "sess_abc"
        )

        // acc1 发生 429
        val next = selector.selectNextAfterFailure("acc1", context, tracker, evaluator)
        assertNotNull(next)
        assertTrue(next.id != "acc1", "故障转移必须选择非故障账号")

        // 验证 stickySelector 中 acc1 的旧绑定已被清洗，且 sess_abc 已更新为新账号
        assertEquals(next.id, stickySelector.getBoundAccountId("sess_abc:gemini"), "失败后会话必须重新绑定到新账号")
    }

    @Test
    fun testAdaptiveRoundRobinFavorsUrgentSprintAccount() {
        val accUrgent = createAccount("acc_urgent", "urgent@example.com")
        val accNormal = createAccount("acc_normal", "normal@example.com")
        val allAccounts = listOf(accUrgent, accNormal)

        val now = System.currentTimeMillis() / 1000L
        val urgentSnapshot = AccountQuotaSnapshot(
            accountId = accUrgent.id,
            email = accUrgent.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "5h", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 0.9, percentage = 90, resetTimeEpochSeconds = now + 10000),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "Weekly", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.6, percentage = 60, resetTimeEpochSeconds = now + 3600)
                    )
                )
            )
        )
        val normalSnapshot = AccountQuotaSnapshot(
            accountId = accNormal.id,
            email = accNormal.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "5h", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100, resetTimeEpochSeconds = now + 14400),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "Weekly", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.9, percentage = 90, resetTimeEpochSeconds = now + 5 * 86400)
                    )
                )
            )
        )

        val quotas = mapOf(accUrgent.id to urgentSnapshot, accNormal.id to normalSnapshot)
        val selector = RoundRobinAccountSelector()
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = accNormal,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN, candidateMinPercent = 5),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        // 发起 3 次独立请求，自适应轮询应向临期账号倾斜流量 (2:1 权重)
        val picks = (1..3).map {
            selector.selectAccount(context, tracker, evaluator)!!.id
        }
        val urgentCount = picks.count { it == accUrgent.id }
        val normalCount = picks.count { it == accNormal.id }

        assertEquals(2, urgentCount, "急迫临期冲刺账号应获得倾斜的轮询权重以优先抢救临期配额")
        assertEquals(1, normalCount, "普通正常账号依然参与并发分摊，保持负载均衡稳定性")
    }

    @Test
    fun testAdaptiveRoundRobinIncorporatesTelemetryHealthScore() {
        val accHealthy = createAccount("acc_healthy", "healthy@example.com")
        val accDegraded = createAccount("acc_degraded", "degraded@example.com")
        val allAccounts = listOf(accHealthy, accDegraded)

        val quotas = mapOf(
            accHealthy.id to createSnapshot(accHealthy, 100),
            accDegraded.id to createSnapshot(accDegraded, 100)
        )

        val telemetryTracker = AccountTelemetryTracker()
        // accHealthy 保持极佳健康度
        telemetryTracker.recordObservation(accHealthy.id, latencyMs = 300L, isSuccess = true)
        // accDegraded 遭遇高延迟与连续失败
        repeat(10) {
            telemetryTracker.recordObservation(accDegraded.id, latencyMs = 3000L, isSuccess = false)
        }

        val selector = RoundRobinAccountSelector(telemetryTracker = telemetryTracker)
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = accHealthy,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        val picks = (1..11).map {
            selector.selectAccount(context, tracker, evaluator)!!.id
        }
        val healthyCount = picks.count { it == accHealthy.id }
        val degradedCount = picks.count { it == accDegraded.id }

        assertTrue(healthyCount >= 9, "健康优质账号应获得绝大多数分摊流量 (实际: $healthyCount/11)")
        assertTrue(degradedCount <= 2, "高延迟劣化账号应被 SWRR 自适应降权 (实际: $degradedCount/11)")
    }
}
