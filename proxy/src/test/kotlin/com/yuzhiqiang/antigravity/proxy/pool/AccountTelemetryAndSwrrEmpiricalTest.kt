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
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

/**
 * Empirical challenger test suite for AccountTelemetryTracker and RoundRobinAccountSelector SWRR:
 * - Dynamic deweighting under latency degradation
 * - Success rate decay and quadratic penalty
 * - Strict account isolation and clean reset semantics
 * - Time travel / clock skew resilience
 * - Edge cases (all degraded, single candidate, sub-baseline latencies)
 * - Concurrent stress under parallel telemetry recording and SWRR selection
 */
class AccountTelemetryAndSwrrEmpiricalTest {

    private fun createAccount(id: String, email: String = "$id@example.com"): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = email),
            tokens = OAuthTokens(accessToken = "token_$id", refreshToken = "refresh_$id", expiryTimestamp = 9999999999L),
            claudeStatus = ClaudeStatus.UNTESTED
        )
    }

    private fun createSnapshot(account: AccountInfo, pct: Int = 100): AccountQuotaSnapshot {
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

    private fun createContext(
        accounts: List<AccountInfo>,
        quotas: Map<String, AccountQuotaSnapshot>
    ): AccountSelectionContext {
        return AccountSelectionContext(
            allAccounts = accounts,
            effectiveHost = accounts.first(),
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )
    }

    @Test
    fun testLatencyDegradationDynamicallyDeweightsSlowAccounts() {
        var clock = 10_000L
        val telemetry = AccountTelemetryTracker(timeProvider = { clock })
        val selector = RoundRobinAccountSelector(telemetryTracker = telemetry)
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val fastAcc = createAccount("fast_acc")
        val slowAcc = createAccount("slow_acc")
        val accounts = listOf(fastAcc, slowAcc)
        val quotas = accounts.associate { it.id to createSnapshot(it) }
        val context = createContext(accounts, quotas)

        // Baseline: both healthy, round robin alternates evenly
        val initialPicks = (1..20).map { selector.selectAccount(context, tracker, evaluator)!!.id }
        assertEquals(10, initialPicks.count { it == fastAcc.id }, "初始状态两账号应完全对半分摊")
        assertEquals(10, initialPicks.count { it == slowAcc.id }, "初始状态两账号应完全对半分摊")

        // Progressively degrade slowAcc latency: 6000ms
        telemetry.recordObservation(fastAcc.id, latencyMs = 250L, isSuccess = true)
        repeat(5) {
            clock += 2_000L
            telemetry.recordObservation(slowAcc.id, latencyMs = 6000L, isSuccess = true)
        }

        val fastScore = telemetry.getHealthScore(fastAcc.id)
        val slowScore = telemetry.getHealthScore(slowAcc.id)
        assertTrue(fastScore > 0.99, "正常账号健康分接近 1.0 (实际: $fastScore)")
        assertTrue(slowScore < 0.25, "高延迟账号健康分显著下降 (实际: $slowScore)")

        // SWRR weights: fastAcc = 10, slowAcc = round(0.20 * 10).coerceAtLeast(1) = 1 or 2
        // In 22 selections (approx 2 SWRR cycles of 11):
        val postDegradedPicks = (1..22).map { selector.selectAccount(context, tracker, evaluator)!!.id }
        val fastCount = postDegradedPicks.count { it == fastAcc.id }
        val slowCount = postDegradedPicks.count { it == slowAcc.id }

        assertTrue(fastCount >= 18, "快速账号应占绝大多数流量 (实际: $fastCount/22)")
        assertTrue(slowCount <= 4, "延迟恶化账号流量应被严重压缩至低位 (实际: $slowCount/22)")
        assertTrue(slowCount > 0, "延迟恶化账号不应完全饿死，需保留探针分摊流量 (实际: $slowCount/22)")
    }

    @Test
    fun testMultiAccountLatencyDegradationTieringSWRR() {
        val telemetry = AccountTelemetryTracker()
        val selector = RoundRobinAccountSelector(telemetryTracker = telemetry)

        val accFast = createAccount("tier_fast")
        val accMid = createAccount("tier_mid")
        val accSlow = createAccount("tier_slow")
        val candidates = listOf(accFast, accMid, accSlow)

        // Directly test SmoothWeightedRoundRobin mathematical invariants with configured weights:
        // fast: weight 10, mid: weight 3, slow: weight 1 -> total weight 14
        val weights = mapOf(accFast.id to 10, accMid.id to 3, accSlow.id to 1)

        // Execute 140 selections (10 full SWRR periods of 14)
        val selections = (1..140).map {
            selector.smoothWeightedRoundRobin(candidates, weights).id
        }

        val fastCount = selections.count { it == accFast.id }
        val midCount = selections.count { it == accMid.id }
        val slowCount = selections.count { it == accSlow.id }

        assertEquals(100, fastCount, "10个周期内 fastAcc(权重10) 应被精确选中 100 次")
        assertEquals(30, midCount, "10个周期内 midAcc(权重3) 应被精确选中 30 次")
        assertEquals(10, slowCount, "10个周期内 slowAcc(权重1) 应被精确选中 10 次")

        // Verify smoothness / non-burstiness: fastAcc should never be selected more than 4 times consecutively
        var maxConsecutiveFast = 0
        var currentStreak = 0
        for (id in selections) {
            if (id == accFast.id) {
                currentStreak++
                if (currentStreak > maxConsecutiveFast) maxConsecutiveFast = currentStreak
            } else {
                currentStreak = 0
            }
        }
        assertTrue(maxConsecutiveFast <= 4, "SWRR 必须保证流量平滑交错，不能出现突发垄断 (实际最大连续: $maxConsecutiveFast)")
    }

    @Test
    fun testSuccessRateDecayAndQuadraticPenalty() {
        var clock = 100_000L
        val telemetry = AccountTelemetryTracker(timeProvider = { clock })

        val accId = "acc_penalty_test"

        // 1. Initial pristine state
        assertEquals(1.0, telemetry.getHealthScore(accId))

        // 2. Continuous failures: 8 failures spaced by 5s (total 40s)
        repeat(8) {
            clock += 5_000L
            telemetry.recordObservation(accId, latencyMs = 500L, isSuccess = false)
        }

        val snapFailed = telemetry.getTelemetrySnapshot(accId)
        val scoreFailed = telemetry.getHealthScore(accId)
        assertTrue(snapFailed.ewmaSuccessRate < 0.60, "连续失败后成功率应衰减至 0.60 以下 (实际: ${snapFailed.ewmaSuccessRate})")
        // srFactor = (ewmaSuccessRate)^2 ensures quadratic penalty
        val expectedSrFactor = (snapFailed.ewmaSuccessRate * snapFailed.ewmaSuccessRate).coerceIn(0.01, 1.0)
        val latFactor = (400.0 / maxOf(400.0, snapFailed.ewmaLatencyMs)).coerceIn(0.1, 1.0)
        assertEquals(latFactor * expectedSrFactor, scoreFailed, 0.001, "健康分应精确遵循 latFactor * srFactor 模型")
        assertTrue(scoreFailed < 0.35, "二次方成功率衰减后健康分应跌破 0.35 (实际: $scoreFailed)")

        // 3. Rehabilitation: 50 successful requests at 300ms spaced by 2s
        repeat(50) {
            clock += 2_000L
            telemetry.recordObservation(accId, latencyMs = 300L, isSuccess = true)
        }

        val snapRecovered = telemetry.getTelemetrySnapshot(accId)
        val scoreRecovered = telemetry.getHealthScore(accId)
        assertTrue(snapRecovered.ewmaSuccessRate > 0.95, "经过 50 次成功恢复后成功率应恢复至 0.95 以上 (实际: ${snapRecovered.ewmaSuccessRate})")
        assertTrue(scoreRecovered > 0.90, "康复后健康分应平滑回升至 0.90 以上 (实际: $scoreRecovered)")
    }

    @Test
    fun testAccountIsolationStrictBoundary() {
        val telemetry = AccountTelemetryTracker()
        val badAcc = "bad_account"
        val pristineAcc1 = "pristine_acc_1"
        val pristineAcc2 = "pristine_acc_2"

        // Heavily degrade badAcc
        repeat(30) {
            telemetry.recordObservation(badAcc, latencyMs = 15_000L, isSuccess = false)
        }

        val badScore = telemetry.getHealthScore(badAcc)
        assertTrue(badScore <= 0.02, "极端劣化账号健康分应被截断至下限区间 <= 0.02 (实际: $badScore)")

        // Verify pristine accounts have zero cross-talk
        assertEquals(1.0, telemetry.getHealthScore(pristineAcc1), "未观测账号1健康分必须严格为 1.0")
        assertEquals(1.0, telemetry.getHealthScore(pristineAcc2), "未观测账号2健康分必须严格为 1.0")

        val pSnap1 = telemetry.getTelemetrySnapshot(pristineAcc1)
        assertEquals(400.0, pSnap1.ewmaLatencyMs, "未观测账号默认延迟应为 400.0ms")
        assertEquals(1.0, pSnap1.ewmaSuccessRate, "未观测账号默认成功率应为 1.0")
    }

    @Test
    fun testAccountResetAndResetAllSemantics() {
        val telemetry = AccountTelemetryTracker()
        val acc1 = "acc_rst_1"
        val acc2 = "acc_rst_2"

        repeat(10) {
            telemetry.recordObservation(acc1, latencyMs = 5000L, isSuccess = false)
            telemetry.recordObservation(acc2, latencyMs = 5000L, isSuccess = false)
        }
        assertTrue(telemetry.getHealthScore(acc1) < 0.2)
        assertTrue(telemetry.getHealthScore(acc2) < 0.2)

        // Reset single account
        telemetry.reset(acc1)
        assertEquals(1.0, telemetry.getHealthScore(acc1), "reset(acc1) 后 acc1 应立刻恢复默认 1.0")
        assertTrue(telemetry.getHealthScore(acc2) < 0.2, "reset(acc1) 不应影响 acc2 的劣化状态")

        // Reset non-existent account shouldn't throw
        telemetry.reset("non_existent_acc")

        // Reset all
        telemetry.resetAll()
        assertEquals(1.0, telemetry.getHealthScore(acc1))
        assertEquals(1.0, telemetry.getHealthScore(acc2))
    }

    @Test
    fun testSubBaselineLatencyDoesNotOverinflateHealth() {
        var clock = 10_000L
        val telemetry = AccountTelemetryTracker(timeProvider = { clock })
        val hyperFastAcc = "hyper_fast"

        // Extremely low latencies (e.g. 5ms) across 45 iterations spaced by 2s
        repeat(45) {
            clock += 2_000L
            telemetry.recordObservation(hyperFastAcc, latencyMs = 5L, isSuccess = true)
        }

        val snap = telemetry.getTelemetrySnapshot(hyperFastAcc)
        assertTrue(snap.ewmaLatencyMs < 50.0, "极速响应经时间平滑后应拉低 EWMA 延迟至 50ms 以下 (实际: ${snap.ewmaLatencyMs})")
        // Latency factor: 400.0 / maxOf(400.0, ewmaLatencyMs) -> 400.0 / 400.0 = 1.0
        val health = telemetry.getHealthScore(hyperFastAcc)
        assertEquals(1.0, health, 0.0001, "亚基线延迟 (<400ms) 不得将健康分过度通胀至 1.0 以上，避免垄断分摊池")
    }

    @Test
    fun testNegativeLatencyAndClockSkewResilience() {
        var clock = 500_000L
        val telemetry = AccountTelemetryTracker(timeProvider = { clock })
        val accId = "skew_acc"

        telemetry.recordObservation(accId, latencyMs = 400L, isSuccess = true)

        // 1. Negative latency input (e.g. caller measurement bug)
        telemetry.recordObservation(accId, latencyMs = -200L, isSuccess = true)
        val snapNegative = telemetry.getTelemetrySnapshot(accId)
        assertTrue(snapNegative.ewmaLatencyMs >= 0.0, "负数延迟应被 maxOf(0.0) 安全过滤，EWMA 不得为负")

        // 2. Backward time travel (e.g. NTP clock step backwards)
        clock -= 100_000L
        telemetry.recordObservation(accId, latencyMs = 350L, isSuccess = true)
        val snapSkew = telemetry.getTelemetrySnapshot(accId)
        assertTrue(!snapSkew.ewmaLatencyMs.isNaN(), "时钟回拨情况下 EWMA 延迟计算不得产生 NaN")
        assertTrue(!snapSkew.healthScore.isNaN(), "时钟回拨情况下健康分计算不得产生 NaN")
        assertTrue(snapSkew.healthScore in 0.01..1.0, "时钟回拨情况下健康分必须合法位于 [0.01, 1.0]")
    }

    @Test
    fun testSwrrAllDegradedAccountsFallbackToUniformRotation() {
        var clock = 10_000L
        val telemetry = AccountTelemetryTracker(timeProvider = { clock })
        val selector = RoundRobinAccountSelector(telemetryTracker = telemetry)
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val acc1 = createAccount("degraded_1")
        val acc2 = createAccount("degraded_2")
        val acc3 = createAccount("degraded_3")
        val accounts = listOf(acc1, acc2, acc3)
        val quotas = accounts.associate { it.id to createSnapshot(it) }
        val context = createContext(accounts, quotas)

        // All 3 accounts are catastrophically degraded over time
        accounts.forEach { acc ->
            repeat(15) {
                clock += 5_000L
                telemetry.recordObservation(acc.id, latencyMs = 10_000L, isSuccess = false)
            }
            assertTrue(telemetry.getHealthScore(acc.id) <= 0.05, "严重劣化账号健康分应 <= 0.05 (实际: ${telemetry.getHealthScore(acc.id)})")
        }

        // Each degraded account has health <= 0.05 -> weight = round(1.0 * health * 10).coerceAtLeast(1) = 1.
        // SWRR with equal weights (1, 1, 1) should rotate uniformly: acc1, acc2, acc3, acc1, acc2, acc3...
        val picks = (1..9).map { selector.selectAccount(context, tracker, evaluator)!!.id }
        assertEquals(3, picks.count { it == acc1.id }, "全员劣化时降级为均匀轮询，acc1 应分摊 3 次")
        assertEquals(3, picks.count { it == acc2.id }, "全员劣化时降级为均匀轮询，acc2 应分摊 3 次")
        assertEquals(3, picks.count { it == acc3.id }, "全员劣化时降级为均匀轮询，acc3 应分摊 3 次")
    }

    @Test
    fun testConcurrentTelemetryUpdatesAndSelection() {
        val telemetry = AccountTelemetryTracker()
        val selector = RoundRobinAccountSelector(telemetryTracker = telemetry)
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val accounts = (1..4).map { createAccount("concurrent_acc_$it") }
        val quotas = accounts.associate { it.id to createSnapshot(it) }
        val context = createContext(accounts, quotas)

        val threadCount = 8
        val opsPerThread = 2000
        val latch = CountDownLatch(threadCount)
        val exceptions = AtomicInteger(0)

        repeat(threadCount) { threadIdx ->
            thread {
                try {
                    val isRecorder = (threadIdx % 2 == 0)
                    repeat(opsPerThread) { i ->
                        val acc = accounts[i % accounts.size]
                        if (isRecorder) {
                            val latency = (100L + (i % 20) * 100L)
                            val success = (i % 5 != 0) // 80% success
                            telemetry.recordObservation(acc.id, latency, success)
                        } else {
                            val picked = selector.selectAccount(context, tracker, evaluator)
                            assertNotNull(picked)
                        }
                    }
                } catch (e: Throwable) {
                    e.printStackTrace()
                    exceptions.incrementAndGet()
                } finally {
                    latch.countDown()
                }
            }
        }

        val completed = latch.await(15, TimeUnit.SECONDS)
        assertTrue(completed, "多线程并发遥测更新与选号应在 15 秒内无死锁完成")
        assertEquals(0, exceptions.get(), "多线程并发压力下不得发生任何异常或锁竞争崩溃")

        // Verify final state of all accounts
        accounts.forEach { acc ->
            val snap = telemetry.getTelemetrySnapshot(acc.id)
            assertTrue(!snap.healthScore.isNaN())
            assertTrue(snap.healthScore in 0.01..1.0)
            assertTrue(snap.ewmaLatencyMs > 0.0)
            assertTrue(snap.ewmaSuccessRate in 0.0..1.0)
        }
    }

    @Test
    fun testUrgencyMultiplierOverriddenBySevereHealthDegradation() {
        val now = System.currentTimeMillis() / 1000L
        val accUrgent = createAccount("acc_urgent")
        val accNormal = createAccount("acc_normal")
        val allAccounts = listOf(accUrgent, accNormal)

        // accUrgent has high urgency: weekly quota reset soon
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
        var clock = 10_000L
        val telemetry = AccountTelemetryTracker(timeProvider = { clock })
        val selector = RoundRobinAccountSelector(telemetryTracker = telemetry)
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

        // Inject severe latency & failure into accUrgent
        repeat(15) {
            clock += 3_000L
            telemetry.recordObservation(accUrgent.id, latencyMs = 8_000L, isSuccess = false)
        }
        val urgentHealth = telemetry.getHealthScore(accUrgent.id)
        assertTrue(urgentHealth <= 0.05, "冲刺账号劣化后健康分跌入低谷 (实际: $urgentHealth)")

        // AccNormal is pristine (health = 1.0, weight = 10)
        // AccUrgent has baseMultiplier = 2.0, but health <= 0.05 -> weight = round(2.0 * 0.05 * 10) = 1
        // In 11 selections, accNormal should get ~10, accUrgent should get ~1
        val picks = (1..11).map { selector.selectAccount(context, tracker, evaluator)!!.id }
        val normalCount = picks.count { it == accNormal.id }
        val urgentCount = picks.count { it == accUrgent.id }

        assertTrue(normalCount >= 9, "健康普通账号应占据绝大多数流量 (实际: $normalCount/11)")
        assertTrue(urgentCount <= 2, "严重劣化的急迫账号即使有 2x 冲刺乘数，也必须被健康分压制 (实际: $urgentCount/11)")
    }

    @Test
    fun testSwrrCurrentWeightsMapPruningOnPoolChurn() {
        val selector = RoundRobinAccountSelector()

        // Generate 40 distinct temporary candidates
        val oldCandidates = (1..40).map { createAccount("churn_old_$it") }
        val oldWeights = oldCandidates.associate { it.id to 1 }

        // Select once to populate currentWeights with 40 entries
        selector.smoothWeightedRoundRobin(oldCandidates, oldWeights)

        // Now change candidate pool to a new small set of 2 accounts
        val activeCandidates = listOf(createAccount("active_1"), createAccount("active_2"))
        val activeWeights = activeCandidates.associate { it.id to 10 }

        // Select from activeCandidates multiple times to trigger the pruning condition:
        // if (currentWeights.size > candidates.size * 2 + 16) -> 40 > 2 * 2 + 16 = 20
        repeat(5) {
            selector.smoothWeightedRoundRobin(activeCandidates, activeWeights)
        }

        // After pruning, old keys should have been purged, keeping memory lean and avoiding leak
        val testPick = selector.smoothWeightedRoundRobin(activeCandidates, activeWeights)
        assertTrue(testPick.id in listOf("active_1", "active_2"))
    }

    @Test
    fun testSingleCandidatePoolImmediateBypass() {
        val selector = RoundRobinAccountSelector()
        val soloAcc = createAccount("solo")
        val weights = mapOf(soloAcc.id to 10)

        // Single candidate must return immediately
        val picked = selector.smoothWeightedRoundRobin(listOf(soloAcc), weights)
        assertEquals("solo", picked.id)
    }

    @Test
    fun testMissingWeightsFallbackToOneGracefully() {
        val selector = RoundRobinAccountSelector()
        val acc1 = createAccount("acc_w_missing")
        val acc2 = createAccount("acc_w_present")

        // Missing weight for acc1 defaults to 1; acc2 has weight 1
        val emptyWeights = emptyMap<String, Int>()
        val picks = (1..10).map {
            selector.smoothWeightedRoundRobin(listOf(acc1, acc2), emptyWeights).id
        }

        assertEquals(5, picks.count { it == acc1.id })
        assertEquals(5, picks.count { it == acc2.id })
    }
}
