package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakePoolAccountOperations
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * Empirical integration test suite challenging the orchestration between:
 * - AccountCircuitBreaker (3-state resilience)
 * - AccountTelemetryTracker (EWMA latency & success rate)
 * - RoundRobinAccountSelector (SWRR adaptive selection)
 * - AccountCooldownTracker & AccountPoolManager (cooldown & relay)
 */
class AccountRelayIntegrationEmpiricalTest {

    private fun createAccount(id: String): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = "$id@example.com"),
            tokens = OAuthTokens(accessToken = "token_$id", refreshToken = "refresh_$id", expiryTimestamp = 9999999999L),
            claudeStatus = ClaudeStatus.UNTESTED
        )
    }

    private fun createSnapshot(
        account: AccountInfo,
        pct: Int = 100,
        family: String = "gemini",
        fetchedAt: Long = System.currentTimeMillis()
    ): AccountQuotaSnapshot {
        return AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            fetchedAt = fetchedAt,
            groups = listOf(
                QuotaGroup(
                    family = family,
                    label = family,
                    displayName = family,
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "$family-5h",
                            displayName = "五小时额度",
                            family = family,
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = pct / 100.0,
                            percentage = pct
                        )
                    )
                )
            )
        )
    }

    /**
     * Challenge 1: Verify failing/open accounts are excluded from RoundRobin selection WITHOUT DELAY.
     * When an account trips into State.OPEN:
     * - canAcquireLease() immediately returns false.
     * - isAccountRateLimited() immediately returns true.
     * - RoundRobinAccountSelector excludes it from healthy pool immediately (0 picks).
     */
    @Test
    fun testFailingOpenAccountsExcludedFromSelectionWithoutDelay() {
        var simulatedClock = 100_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 3,
            baseBackoffMs = 5_000L,
            timeProvider = { simulatedClock }
        )
        val cooldownTracker = AccountCooldownTracker(circuitBreaker = breaker)
        val telemetry = AccountTelemetryTracker(timeProvider = { simulatedClock })
        val selector = RoundRobinAccountSelector(telemetryTracker = telemetry)
        val evaluator = AccountQuotaEvaluator()

        val acc1 = createAccount("acc_1")
        val acc2 = createAccount("acc_2")
        val acc3 = createAccount("acc_3")
        val accounts = listOf(acc1, acc2, acc3)
        val quotas = accounts.associate { it.id to createSnapshot(it) }

        val context = AccountSelectionContext(
            allAccounts = accounts,
            effectiveHost = acc1,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = quotas,
            effectiveCooldownMs = 0L, // Test 0ms cooldown to isolate circuit breaker effect
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        // 1. Pristine baseline: all 3 rotate evenly
        val initialPicks = (1..15).map { selector.selectAccount(context, cooldownTracker, evaluator)!!.id }
        assertEquals(5, initialPicks.count { it == acc1.id })
        assertEquals(5, initialPicks.count { it == acc2.id })
        assertEquals(5, initialPicks.count { it == acc3.id })

        // 2. Acc1 experiences 3 consecutive 429 failures -> CircuitBreaker trips to OPEN
        repeat(3) {
            breaker.recordFailure(acc1.id, "gemini", 429)
        }
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(acc1.id, "gemini"))
        assertFalse(breaker.canAcquireLease(acc1.id, "gemini"), "熔断后 canAcquireLease 必须立刻拒绝租约")

        // 3. Immediately verify isAccountRateLimited returns true without delay
        assertTrue(
            cooldownTracker.isAccountRateLimited(acc1.id, "gemini", 0L),
            "断路器 OPEN 状态下，isAccountRateLimited 必须立即判定为受限"
        )

        // 4. Over 20 consecutive selections, acc1 must receive EXACTLY 0 picks
        val postTripPicks = (1..20).map { selector.selectAccount(context, cooldownTracker, evaluator)!!.id }
        assertEquals(0, postTripPicks.count { it == acc1.id }, "熔断账号必须立即被完全剔除出选择池")
        assertEquals(10, postTripPicks.count { it == acc2.id }, "剩余流量应在 acc2 和 acc3 间平摊")
        assertEquals(10, postTripPicks.count { it == acc3.id }, "剩余流量应在 acc2 和 acc3 间平摊")
    }

    /**
     * Challenge 2: HALF_OPEN probe lease mechanics in integrated selector.
     * - Before backoff expiry, account remains excluded.
     * - At backoff expiry, exactly 1 probe lease is granted.
     * - Concurrent requests during probe are rejected and routed to other accounts.
     * - Successful probe restores account to CLOSED and healthy pool immediately.
     */
    @Test
    fun testHalfOpenProbePermitEnforcesSingleConcurrencyAndRecovery() {
        var simulatedClock = 100_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 2,
            baseBackoffMs = 10_000L,
            timeProvider = { simulatedClock },
            randomProvider = { 0.0 } // 0 jitter for deterministic timing
        )
        val cooldownTracker = AccountCooldownTracker(circuitBreaker = breaker)
        val telemetry = AccountTelemetryTracker(timeProvider = { simulatedClock })
        val selector = RoundRobinAccountSelector(telemetryTracker = telemetry)
        val evaluator = AccountQuotaEvaluator()

        val acc1 = createAccount("acc_probe_1")
        val acc2 = createAccount("acc_probe_2")
        val accounts = listOf(acc1, acc2)
        val quotas = accounts.associate { it.id to createSnapshot(it) }

        val context = AccountSelectionContext(
            allAccounts = accounts,
            effectiveHost = acc1,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = quotas,
            effectiveCooldownMs = 0L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        // Trip acc1
        breaker.recordFailure(acc1.id, "gemini", 500)
        breaker.recordFailure(acc1.id, "gemini", 500)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(acc1.id, "gemini"))

        // Clock +5s: still within 10s backoff -> cannot acquire
        simulatedClock += 5_000L
        assertFalse(cooldownTracker.isAccountRateLimited(acc1.id, "gemini", 0L).not())

        // Clock +10s (total 15s): backoff expired!
        simulatedClock += 5_000L

        // First attempt to acquire lease: transitions to HALF_OPEN and gets single permit
        val probeAcquired = breaker.canAcquireLease(acc1.id, "gemini")
        assertTrue(probeAcquired, "退避期满后第 1 次申请必须成功获得 HALF_OPEN 探测许可")
        assertEquals(AccountCircuitBreaker.State.HALF_OPEN, breaker.getState(acc1.id, "gemini"))

        // Subsequent requests while probe in flight: MUST BE REJECTED
        val concurrentAcquire = breaker.canAcquireLease(acc1.id, "gemini")
        assertFalse(concurrentAcquire, "探针在途期间，并发请求不得再次获得许可，防止惊群")

        // Therefore, during in-flight probe, isAccountRateLimited is true for concurrent callers
        assertTrue(cooldownTracker.isAccountRateLimited(acc1.id, "gemini", 0L))

        // When probe completes with 200 OK:
        breaker.recordSuccess(acc1.id, "gemini")
        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(acc1.id, "gemini"))
        assertFalse(cooldownTracker.isAccountRateLimited(acc1.id, "gemini", 0L), "探针成功后断路器闭合，立即重新纳管进入健康池")

        // Verify acc1 is immediately participating in SWRR again
        val postRecoveryPicks = (1..10).map { selector.selectAccount(context, cooldownTracker, evaluator)!!.id }
        assertTrue(postRecoveryPicks.contains(acc1.id), "恢复后 acc1 必须立即参与分摊")
    }

    /**
     * Challenge 3: EWMA Latency Decay & Smooth Degradation Penalization.
     * Verify that increasing latency smoothly penalizes degraded accounts without cliff drops.
     */
    @Test
    fun testEwmaLatencyDecayPenalizesDegradedAccountsSmoothly() {
        var clock = 10_000L
        val telemetry = AccountTelemetryTracker(timeProvider = { clock }, decayTauSeconds = 60.0)
        val selector = RoundRobinAccountSelector(telemetryTracker = telemetry)
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val accGood = createAccount("acc_good")
        val accDegraded = createAccount("acc_degraded")
        val accounts = listOf(accGood, accDegraded)
        val quotas = accounts.associate { it.id to createSnapshot(it) }
        val context = AccountSelectionContext(
            allAccounts = accounts,
            effectiveHost = accGood,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = quotas,
            effectiveCooldownMs = 0L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        // Baseline: equal 50/50
        val p0 = (1..20).map { selector.selectAccount(context, tracker, evaluator)!!.id }
        assertEquals(10, p0.count { it == accGood.id })
        assertEquals(10, p0.count { it == accDegraded.id })

        // Step 1: Mild degradation (800ms) on accDegraded
        repeat(5) {
            clock += 2_000L
            telemetry.recordObservation(accGood.id, latencyMs = 300L, isSuccess = true)
            telemetry.recordObservation(accDegraded.id, latencyMs = 800L, isSuccess = true)
        }
        val scoreMild = telemetry.getHealthScore(accDegraded.id)
        assertTrue(scoreMild in 0.60..0.85, "轻度延迟恶化时健康分应平滑降至 0.60~0.85 (实际: $scoreMild)")

        // Step 2: Moderate degradation (1800ms)
        repeat(5) {
            clock += 2_000L
            telemetry.recordObservation(accGood.id, latencyMs = 300L, isSuccess = true)
            telemetry.recordObservation(accDegraded.id, latencyMs = 1800L, isSuccess = true)
        }
        val scoreMod = telemetry.getHealthScore(accDegraded.id)
        assertTrue(scoreMod < scoreMild, "随延迟进一步增加，健康分应单调平滑下降")
        assertTrue(scoreMod in 0.30..0.60, "中度延迟恶化时健康分应降至 0.30~0.60 (实际: $scoreMod)")

        // Step 3: Severe degradation (5000ms)
        repeat(5) {
            clock += 2_000L
            telemetry.recordObservation(accGood.id, latencyMs = 300L, isSuccess = true)
            telemetry.recordObservation(accDegraded.id, latencyMs = 5000L, isSuccess = true)
        }
        val scoreSevere = telemetry.getHealthScore(accDegraded.id)
        assertTrue(scoreSevere < scoreMod, "重度延迟恶化时健康分应继续平滑下降")
        assertTrue(scoreSevere in 0.10..0.30, "重度延迟恶化时健康分应降至 0.10~0.30 (实际: $scoreSevere)")

        // Check SWRR selection traffic distribution:
        // accGood has weight 10, accDegraded has weight round(scoreSevere * 10) = 1 or 2
        val picks = (1..22).map { selector.selectAccount(context, tracker, evaluator)!!.id }
        val goodCount = picks.count { it == accGood.id }
        val degradedCount = picks.count { it == accDegraded.id }
        assertTrue(goodCount >= 18, "健康优质账号应获得绝大多数流量 (实际: $goodCount/22)")
        assertTrue(degradedCount in 1..4, "严重劣化账号流量应被压低但仍保留保底探测分摊 (实际: $degradedCount/22)")

        // Step 4: Recovery (250ms)
        repeat(60) {
            clock += 2_000L
            telemetry.recordObservation(accDegraded.id, latencyMs = 250L, isSuccess = true)
        }
        val scoreRecovered = telemetry.getHealthScore(accDegraded.id)
        assertTrue(scoreRecovered > 0.80, "恢复低延迟后健康分应平滑回升至 0.80 以上 (实际: $scoreRecovered)")
    }

    /**
     * Challenge 4: Forensic check on Failure Recording & 500 Cooldown Interaction.
     * Empirically observe how handle429AndSelectNext interacts with CooldownTracker and CircuitBreaker:
     * - Verify that handle429AndSelectNext records failure into CooldownTracker.
     * - Verify the consecutiveFailures behavior when both Forwarder and CooldownTracker record failures.
     * - Verify whether a 500 error causes 429-style cooldown in CooldownTracker.
     */
    @Test
    fun testForensicFailureRecordingInteraction() = runBlocking {
        val accountStore = FakePoolAccountOperations(
            accounts = listOf(createAccount("acc_a"), createAccount("acc_b")),
            activeAccount = createAccount("acc_a")
        )
        val configStore = FakeConfigRepository()
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.ROUND_ROBIN
                )
            )
        )
        val poolManager = AccountPoolManager(
            accountOperations = accountStore,
            configRepository = configStore,
            quotaSnapshots = MutableStateFlow<Map<String, AccountQuotaSnapshot>>(emptyMap())
        )
        poolManager.testCooldownMsOverride = 10_000L // 10s cooldown

        val breaker = poolManager.circuitBreaker

        // Initial state
        assertEquals(0, breaker.getBreakerState("acc_a", "gemini").consecutiveFailures)

        // When OfficialPassthroughForwarder handles a 500 upstream error:
        // 1. Forwarder records failure directly:
        breaker.recordFailure("acc_a", "gemini", 500)
        assertEquals(1, breaker.getBreakerState("acc_a", "gemini").consecutiveFailures)

        // 2. Forwarder triggers handle429AndSelectNext:
        val nextAccount = poolManager.handle429AndSelectNext(
            failedAccountId = "acc_a",
            hostAccountId = "acc_a",
            reason = RelayReason.Custom("上游服务错误 HTTP 500"),
            modelId = "gemini-2.5-pro"
        )
        assertNotNull(nextAccount)
        assertEquals("acc_b", nextAccount.id, "遇到故障时必须成功切至下一个备用账号")

        // Notice: handle429AndSelectNext calls cooldownTracker.record429("acc_a", "gemini", ...),
        // which calls circuitBreaker.recordFailure("acc_a", "gemini", 429)!
        val failuresAfter = breaker.getBreakerState("acc_a", "gemini").consecutiveFailures
        // Record this empirical finding:
        // Does it increment to 2?
        assertEquals(2, failuresAfter, "handle429AndSelectNext 内部调用了 cooldownTracker.record429，使得 failures 从 1 累加为 2")

        // Also check if acc_a is marked in rateLimitExpirations:
        assertTrue(
            poolManager.isAccountRateLimited("acc_a", "gemini"),
            "500 触发 handle429AndSelectNext 后，由于复用了 record429 机制，acc_a 被标记进入冷却"
        )

        poolManager.closeAndJoin()
    }

    /**
     * Challenge 5: All accounts tripped (Catastrophic pool exhaustion).
     * Verify that when all accounts in pool trip their circuit breakers,
     * selector cleanly returns null / fallback without hanging or crashing.
     */
    @Test
    fun testAllAccountsTrippedFallbackBehavior() {
        val breaker = AccountCircuitBreaker(failureThreshold = 1)
        val tracker = AccountCooldownTracker(circuitBreaker = breaker)
        val selector = RoundRobinAccountSelector()
        val evaluator = AccountQuotaEvaluator()

        val acc1 = createAccount("acc_all_1")
        val acc2 = createAccount("acc_all_2")
        val accounts = listOf(acc1, acc2)
        val quotas = accounts.associate { it.id to createSnapshot(it) }

        val context = AccountSelectionContext(
            allAccounts = accounts,
            effectiveHost = acc1,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        // Trip both accounts
        breaker.recordFailure(acc1.id, "gemini", 429)
        breaker.recordFailure(acc2.id, "gemini", 429)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(acc1.id, "gemini"))
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(acc2.id, "gemini"))

        // Select account must return null (or fallback) without throwing
        val selected = selector.selectAccount(context, tracker, evaluator)
        assertNull(selected, "全账号熔断且额度受限时，选择器必须安全返回 null，不得死锁或抛出异常")
    }

    /**
     * Challenge 6: Concurrent Traffic Routing under Sudden Account Failure.
     * Multi-threaded stress test: 8 threads concurrently selecting accounts.
     * Mid-way through, an account's circuit breaker trips to OPEN.
     * Verify zero race condition, zero exceptions, and immediate routing diversion.
     */
    @Test
    fun testConcurrentTrafficRoutingUnderSuddenAccountFailure() {
        val breaker = AccountCircuitBreaker(failureThreshold = 3)
        val tracker = AccountCooldownTracker(circuitBreaker = breaker)
        val telemetry = AccountTelemetryTracker()
        val selector = RoundRobinAccountSelector(telemetryTracker = telemetry)
        val evaluator = AccountQuotaEvaluator()

        val acc1 = createAccount("conc_acc_1")
        val acc2 = createAccount("conc_acc_2")
        val acc3 = createAccount("conc_acc_3")
        val accounts = listOf(acc1, acc2, acc3)
        val quotas = accounts.associate { it.id to createSnapshot(it) }

        val context = AccountSelectionContext(
            allAccounts = accounts,
            effectiveHost = acc1,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
            quotas = quotas,
            effectiveCooldownMs = 0L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        val threadCount = 8
        val opsPerThread = 2500
        val latch = CountDownLatch(threadCount)
        val exceptions = AtomicInteger(0)
        val picksAfterTripAcc1 = AtomicInteger(0)
        val tripped = java.util.concurrent.atomic.AtomicBoolean(false)

        repeat(threadCount) { threadIdx ->
            thread {
                try {
                    repeat(opsPerThread) { i ->
                        if (threadIdx == 0 && i == 1000) {
                            // Trip acc1 in the middle of execution
                            breaker.recordFailure(acc1.id, "gemini", 500)
                            breaker.recordFailure(acc1.id, "gemini", 500)
                            breaker.recordFailure(acc1.id, "gemini", 500)
                            tripped.set(true)
                        }
                        val wasTripped = tripped.get()
                        val picked = selector.selectAccount(context, tracker, evaluator)
                        assertNotNull(picked)
                        if (wasTripped && picked.id == acc1.id) {
                            picksAfterTripAcc1.incrementAndGet()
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
        assertTrue(completed, "多线程并发选号与熔断测试应在 15 秒内无锁死完成")
        assertEquals(0, exceptions.get(), "多线程并发熔断切流不得产生任何并发异常")
        assertEquals(0, picksAfterTripAcc1.get(), "熔断后 acc1 不得再被任何并发线程选中")
    }
}
