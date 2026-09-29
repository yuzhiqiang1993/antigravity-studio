package com.yuzhiqiang.antigravity.proxy.pool

import org.junit.Test
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ConcurrentLinkedQueue
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/**
 * AccountCircuitBreaker 工业级高并发压力与对抗性测试套件。
 *
 * 验证目标：
 * 1. CLOSED 状态下的高并发线程安全性 (零竞争、高吞吐)
 * 2. HALF_OPEN 状态下的极端并发探测保证：严格仅放行恰好 1 个试探请求，其余并发全数拒绝
 * 3. 429 与 5xx 故障触发熔断与阈值边界判定，2xx 成功重置
 * 4. 探针成功/失败自愈闭环与状态机多周期重入测试
 * 5. 对抗性场景挖掘：已 OPEN 状态下的在途并发失败/成功边界行为与半开状态挂起分析
 */
class AccountCircuitBreakerStressTest {

    @Test
    fun testHighConcurrencyLeaseAcquisitionInClosedState() {
        val breaker = AccountCircuitBreaker()
        val numThreads = 64
        val iterationsPerThread = 500
        val accounts = listOf("acc_stress_1", "acc_stress_2", "acc_stress_3", "acc_stress_4")
        val families = listOf("gemini", "claude", "default")

        val executor = Executors.newFixedThreadPool(numThreads)
        val startLatch = CountDownLatch(1)
        val doneLatch = CountDownLatch(numThreads)
        val failureCount = AtomicInteger(0)

        for (i in 0 until numThreads) {
            executor.submit {
                startLatch.await()
                try {
                    for (j in 0 until iterationsPerThread) {
                        val acc = accounts[(i + j) % accounts.size]
                        val fam = families[j % families.size]
                        val leased = breaker.canAcquireLease(acc, fam)
                        if (!leased) {
                            failureCount.incrementAndGet()
                        }
                    }
                } finally {
                    doneLatch.countDown()
                }
            }
        }

        startLatch.countDown()
        assertTrue(doneLatch.await(10, TimeUnit.SECONDS), "并发压测在 10s 内未完成")
        executor.shutdown()

        assertEquals(0, failureCount.get(), "CLOSED 状态下所有并发请求均应成功获取租约")
        accounts.forEach { acc ->
            families.forEach { fam ->
                assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(acc, fam))
            }
        }
    }

    @Test
    fun testHalfOpenStrictlyPermitsExactlyOneProbeUnderMassiveParallelAccess() {
        // 重复测试多次以提高捕获瞬态并发竞态的概率
        val repeatRounds = 20
        val threadCount = 100

        for (round in 1..repeatRounds) {
            val currentTime = AtomicLong(10_000L)
            val breaker = AccountCircuitBreaker(
                failureThreshold = 1,
                baseBackoffMs = 5000L,
                jitterRatio = 0.0,
                timeProvider = { currentTime.get() },
                randomProvider = { 0.0 }
            )
            val accountId = "acc_half_open_stress_$round"
            val family = "gemini"

            // 触发熔断至 OPEN (nextRetry = 15,000L)
            breaker.recordFailure(accountId, family, 429)
            assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId, family))

            // 时间推移至退避时间刚好到期时刻 (15,000L)
            currentTime.set(15_000L)

            val executor = Executors.newFixedThreadPool(threadCount)
            val startBarrierLatch = CountDownLatch(1)
            val completionLatch = CountDownLatch(threadCount)
            val grantedCount = AtomicInteger(0)
            val rejectedCount = AtomicInteger(0)

            for (t in 0 until threadCount) {
                executor.submit {
                    startBarrierLatch.await()
                    try {
                        val acquired = breaker.canAcquireLease(accountId, family)
                        if (acquired) {
                            grantedCount.incrementAndGet()
                        } else {
                            rejectedCount.incrementAndGet()
                        }
                    } finally {
                        completionLatch.countDown()
                    }
                }
            }

            // 瞬间放行 100 个线程全力抢占
            startBarrierLatch.countDown()
            assertTrue(completionLatch.await(5, TimeUnit.SECONDS), "并发抢占超时")
            executor.shutdown()

            assertEquals(
                1,
                grantedCount.get(),
                "第 $round 轮: 在 HALF_OPEN 抢占瞬间，必须且仅有恰好 1 个线程获得探测许可证"
            )
            assertEquals(
                threadCount - 1,
                rejectedCount.get(),
                "第 $round 轮: 其余 ${threadCount - 1} 个并发线程必须全部被拒绝"
            )
            assertEquals(
                AccountCircuitBreaker.State.HALF_OPEN,
                breaker.getState(accountId, family),
                "状态必须处于 HALF_OPEN"
            )

            // 额外验证：在探测请求执行期间（未调用 recordSuccess / recordFailure），后续任何并发请求仍必须被拒绝
            val followUpGranted = AtomicInteger(0)
            val followUpThreads = 30
            val followUpExecutor = Executors.newFixedThreadPool(followUpThreads)
            val followUpLatch = CountDownLatch(followUpThreads)
            for (f in 0 until followUpThreads) {
                followUpExecutor.submit {
                    if (breaker.canAcquireLease(accountId, family)) {
                        followUpGranted.incrementAndGet()
                    }
                    followUpLatch.countDown()
                }
            }
            assertTrue(followUpLatch.await(5, TimeUnit.SECONDS))
            followUpExecutor.shutdown()
            assertEquals(0, followUpGranted.get(), "探测在途中，后续任何请求均不得获取租约")
        }
    }

    @Test
    fun testHalfOpenProbeSuccessCycleUnderConcurrency() {
        val currentTime = AtomicLong(10_000L)
        val breaker = AccountCircuitBreaker(
            failureThreshold = 2,
            baseBackoffMs = 5000L,
            jitterRatio = 0.0,
            timeProvider = { currentTime.get() },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_probe_success_stress"
        val family = "default"

        // 连续 2 次 500 熔断
        breaker.recordFailure(accountId, family, 500)
        breaker.recordFailure(accountId, family, 503)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId, family))

        // 退避到期
        currentTime.set(15_000L)
        assertTrue(breaker.canAcquireLease(accountId, family), "首个探测线程获取许可证")
        assertEquals(AccountCircuitBreaker.State.HALF_OPEN, breaker.getState(accountId, family))

        // 探测成功并恢复
        breaker.recordSuccess(accountId, family)
        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId, family))

        // 恢复后并发访问验证
        val threadCount = 50
        val executor = Executors.newFixedThreadPool(threadCount)
        val doneLatch = CountDownLatch(threadCount)
        val successCount = AtomicInteger(0)

        for (i in 0 until threadCount) {
            executor.submit {
                if (breaker.canAcquireLease(accountId, family)) {
                    successCount.incrementAndGet()
                }
                doneLatch.countDown()
            }
        }
        assertTrue(doneLatch.await(5, TimeUnit.SECONDS))
        executor.shutdown()

        assertEquals(threadCount, successCount.get(), "恢复 CLOSED 后所有请求均应放行")
        val state = breaker.getBreakerState(accountId, family)
        assertEquals(0, state.consecutiveFailures)
        assertEquals(0, state.tripCount)
    }

    @Test
    fun testHalfOpenProbeFailureTripsBackWithExponentialBackoff() {
        val currentTime = AtomicLong(10_000L)
        val breaker = AccountCircuitBreaker(
            failureThreshold = 1,
            baseBackoffMs = 5000L,
            jitterRatio = 0.0,
            timeProvider = { currentTime.get() },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_probe_failure_stress"

        // 第 1 次熔断: tripCount = 1, backoff = 5000ms -> nextRetry = 15,000L
        breaker.recordFailure(accountId, null, 429)
        assertEquals(1, breaker.getBreakerState(accountId).tripCount)
        assertEquals(15_000L, breaker.getBreakerState(accountId).nextRetryTimeEpochMs)

        // 到期探测
        currentTime.set(15_000L)
        assertTrue(breaker.canAcquireLease(accountId), "探测请求获取许可证")

        // 探测失败 (502 Bad Gateway) -> 重新熔断，tripCount 应递增为 2
        breaker.recordFailure(accountId, null, 502)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId))
        val stateTrip2 = breaker.getBreakerState(accountId)
        assertEquals(2, stateTrip2.tripCount, "探测失败应递增 tripCount 至 2")
        // tripCount = 2: backoff = 5000 * 2^(2-1) = 10,000ms -> nextRetry = 15,000 + 10,000 = 25,000L
        assertEquals(25_000L, stateTrip2.nextRetryTimeEpochMs)

        // 在 25,000L 之前所有请求均应拒绝
        currentTime.set(24_999L)
        assertFalse(breaker.canAcquireLease(accountId))

        // 到期再次探测
        currentTime.set(25_000L)
        assertTrue(breaker.canAcquireLease(accountId), "第 2 次探测请求获取许可证")

        // 第 2 次探测再次失败 (504 Gateway Timeout) -> tripCount 应递增为 3
        breaker.recordFailure(accountId, null, 504)
        val stateTrip3 = breaker.getBreakerState(accountId)
        assertEquals(3, stateTrip3.tripCount)
        // tripCount = 3: backoff = 5000 * 2^(3-1) = 20,000ms -> nextRetry = 25,000 + 20,000 = 45,000L
        assertEquals(45_000L, stateTrip3.nextRetryTimeEpochMs)
    }

    @Test
    fun testStatusCodeSensitivityAndBoundary() {
        val breaker = AccountCircuitBreaker(failureThreshold = 3)
        val accountId = "acc_status_test"

        // 验证非目标错误码不触发失败计数 (400, 401, 403, 404, 405)
        val nonTargetCodes = listOf(200, 201, 204, 301, 400, 401, 403, 404, 405, 422)
        for (code in nonTargetCodes) {
            breaker.recordFailure(accountId, "gemini", code)
            assertEquals(0, breaker.getBreakerState(accountId, "gemini").consecutiveFailures)
            assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId, "gemini"))
        }

        // 验证 429 触发失败计数
        breaker.recordFailure(accountId, "gemini", 429)
        assertEquals(1, breaker.getBreakerState(accountId, "gemini").consecutiveFailures)

        // 验证 5xx 全范围触发失败计数 (500, 502, 503, 504, 599)
        breaker.recordFailure(accountId, "gemini", 500)
        assertEquals(2, breaker.getBreakerState(accountId, "gemini").consecutiveFailures)

        // 达到 threshold = 3 时熔断
        breaker.recordFailure(accountId, "gemini", 599)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId, "gemini"))
        assertEquals(1, breaker.getBreakerState(accountId, "gemini").tripCount)
        assertFalse(breaker.canAcquireLease(accountId, "gemini"))
    }

    @Test
    fun testSuccessResetsConsecutiveFailuresInClosedState() {
        val breaker = AccountCircuitBreaker(failureThreshold = 3)
        val accountId = "acc_reset_failures"

        breaker.recordFailure(accountId, "claude", 429)
        breaker.recordFailure(accountId, "claude", 500)
        assertEquals(2, breaker.getBreakerState(accountId, "claude").consecutiveFailures)

        // 2xx 成功调用 recordSuccess，应清零累计失败计数
        breaker.recordSuccess(accountId, "claude")
        assertEquals(0, breaker.getBreakerState(accountId, "claude").consecutiveFailures)
        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId, "claude"))

        // 后续再有失败需重新从 1 累计
        breaker.recordFailure(accountId, "claude", 429)
        assertEquals(1, breaker.getBreakerState(accountId, "claude").consecutiveFailures)
        assertTrue(breaker.canAcquireLease(accountId, "claude"))
    }

    /**
     * 对抗性测试 1: 验证熔断已切入 OPEN 时，在途并发请求陆续失败造成的 TripCount 膨胀现象。
     *
     * 场景：高并发下 10 个在途请求。前 3 个失败已将断路器置为 OPEN (tripCount=1)。
     * 剩下的 7 个在途请求陆续返回 429/500。
     * 审查点：在已 OPEN 的状态下，recordFailure 是否会继续无休止自增 tripCount 并指数延长退避时间？
     */
    @Test
    fun testAdversarialConcurrentInFlightFailuresWhileOpenTripInflation() {
        var currentTime = 10_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 3,
            baseBackoffMs = 5000L,
            jitterRatio = 0.0,
            timeProvider = { currentTime },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_trip_inflation_test"

        // 3 次失败将断路器切至 OPEN (tripCount = 1, nextRetry = 15,000L)
        breaker.recordFailure(accountId, null, 500)
        breaker.recordFailure(accountId, null, 500)
        breaker.recordFailure(accountId, null, 500)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId))
        assertEquals(1, breaker.getBreakerState(accountId).tripCount)
        assertEquals(15_000L, breaker.getBreakerState(accountId).nextRetryTimeEpochMs)

        // 此时断路器已经处于 OPEN。假设有 7 个之前就在途的并发请求陆续返回 500:
        for (i in 4..10) {
            breaker.recordFailure(accountId, null, 500)
        }

        val stateAfterInFlightFailures = breaker.getBreakerState(accountId)
        println("TripCount after in-flight failures while OPEN: ${stateAfterInFlightFailures.tripCount}")
        println("nextRetryTimeEpochMs: ${stateAfterInFlightFailures.nextRetryTimeEpochMs}")

        // 验证修复后行为：OPEN 状态下在途失败不得导致 tripCount 膨胀，退避时间不被延长
        val didInflate = stateAfterInFlightFailures.tripCount > 1
        println("Is tripCount inflated by late in-flight failures while already OPEN? $didInflate")
        assertFalse(didInflate, "OPEN 状态下并发在途失败不得递增 tripCount 或延长退避时间")
        assertEquals(1, stateAfterInFlightFailures.tripCount, "tripCount 应保持为 1")
        assertEquals(15_000L, stateAfterInFlightFailures.nextRetryTimeEpochMs, "退避时间不得被在途失败延长")
    }

    /**
     * 对抗性测试 2: 验证在途请求成功对已 OPEN 状态断路器的覆盖冲击。
     *
     * 场景：断路器因 3 次连续失败切入 OPEN。
     * 但先前在途的某一个慢请求最终返回 200 OK 并调用了 recordSuccess。
     * 审查点：recordSuccess 是否会盲目地将已 OPEN 的断路器重置回 CLOSED，使得故障账号重新暴露给海量流量？
     */
    @Test
    fun testAdversarialStaleInFlightSuccessOverwritingOpenState() {
        var currentTime = 10_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 3,
            baseBackoffMs = 5000L,
            jitterRatio = 0.0,
            timeProvider = { currentTime },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_stale_success_test"

        // 3 次失败熔断切入 OPEN
        breaker.recordFailure(accountId, null, 500)
        breaker.recordFailure(accountId, null, 500)
        breaker.recordFailure(accountId, null, 500)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId))

        // 在途旧请求成功返回 200，调用 recordSuccess
        breaker.recordSuccess(accountId, null)

        val stateAfterSuccess = breaker.getState(accountId)
        println("State after recordSuccess while OPEN: $stateAfterSuccess")

        // 验证修复后行为：处于 OPEN 状态时，在途慢成功绝不得冲刷 OPEN 状态为 CLOSED
        val wasOverwritten = stateAfterSuccess == AccountCircuitBreaker.State.CLOSED
        println("Was OPEN state prematurely reset to CLOSED by stale in-flight success? $wasOverwritten")
        assertFalse(wasOverwritten, "在途慢成功绝不得冲刷已处于 OPEN 状态的断路器")
        assertEquals(AccountCircuitBreaker.State.OPEN, stateAfterSuccess, "断路器必须维持 OPEN 隔离状态")
    }

    /**
     * 对抗性测试 3: 验证半开状态下探针被取消或异常退出（未上报状态）导致账号永久死锁挂起。
     *
     * 场景：断路器退避到期，第 1 个线程成功获取租约进入 HALF_OPEN。
     * 但该线程因协程取消 (CancellationException) 或意外异常退出，未能调用 recordSuccess 或 recordFailure。
     * 审查点：断路器是否具备超时自愈机制？还是会永久阻塞在 HALF_OPEN？
     */
    @Test
    fun testAdversarialProbeHungOrCancelledInHalfOpenState() {
        var currentTime = 10_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 1,
            baseBackoffMs = 5000L,
            jitterRatio = 0.0,
            timeProvider = { currentTime },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_hung_probe_test"

        breaker.recordFailure(accountId, null, 429)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId))

        // 到期并获取探针
        currentTime = 15_000L
        assertTrue(breaker.canAcquireLease(accountId))
        assertEquals(AccountCircuitBreaker.State.HALF_OPEN, breaker.getState(accountId))

        // 探针线程异常崩溃/被取消，未调用 recordSuccess 或 recordFailure
        // 探针在途且未超时期间（例如 10 秒后），后续请求仍被拒绝
        currentTime = 15_000L + 10_000L
        assertFalse(breaker.canAcquireLease(accountId), "探针在途未超时期间不得获取租约")

        // 经过超时时间后（例如 30 秒后，此处 1 小时）
        currentTime = 15_000L + 3600_000L

        // 后续新请求尝试获取租约
        val canAcquireLater = breaker.canAcquireLease(accountId)
        println("Can acquire lease 1 hour after hung probe in HALF_OPEN? $canAcquireLater")

        val stateLater = breaker.getState(accountId)
        println("Breaker state 1 hour later: $stateLater")

        // 修复后验证：半开探针超时后应具备自愈能力，允许新探针获取租约
        assertTrue(canAcquireLater, "半开探针超时后应具备自愈能力，允许新探针获取租约")
        assertEquals(AccountCircuitBreaker.State.HALF_OPEN, stateLater, "状态应保持为 HALF_OPEN")
    }
}
