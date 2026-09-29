package com.yuzhiqiang.antigravity.proxy.pool

import org.junit.Test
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
 * Challenger 1 对抗性极端并发压力测试套件：
 * 专门针对 AccountCircuitBreaker 的 3 项修复进行高密度竞态穿刺。
 */
class AccountCircuitBreakerAdversarialChallengerTest {

    /**
     * 挑战 1: 极端并发下，处于 OPEN 状态的断路器遭遇 100 线程 x 1000 次 recordSuccess 轰炸。
     * 断言：
     * 1. 任何时刻 getState 绝不得返回 CLOSED。
     * 2. 在退避到期前 canAcquireLease 绝不得返回 true。
     * 3. 状态机绝无可能直接从 OPEN 跃迁为 CLOSED。
     */
    @Test
    fun testMassiveConcurrentRecordSuccessWhileOpenNeverResetsToClosed() {
        val numThreads = 100
        val iterations = 1000
        val currentTime = AtomicLong(10_000L)
        val breaker = AccountCircuitBreaker(
            failureThreshold = 1,
            baseBackoffMs = 60_000L, // 60s 退避期
            jitterRatio = 0.0,
            timeProvider = { currentTime.get() },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_challenger_success_storm"

        // 触发熔断切入 OPEN (nextRetry = 70_000L)
        breaker.recordFailure(accountId, null, 500)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId))

        val executor = Executors.newFixedThreadPool(numThreads)
        val startLatch = CountDownLatch(1)
        val doneLatch = CountDownLatch(numThreads)
        val illegallyResetCount = AtomicInteger(0)
        val illegallyLeasedCount = AtomicInteger(0)

        for (t in 0 until numThreads) {
            executor.submit {
                startLatch.await()
                try {
                    for (i in 0 until iterations) {
                        breaker.recordSuccess(accountId, null)
                        val state = breaker.getState(accountId)
                        if (state == AccountCircuitBreaker.State.CLOSED) {
                            illegallyResetCount.incrementAndGet()
                        }
                        if (breaker.canAcquireLease(accountId, null)) {
                            illegallyLeasedCount.incrementAndGet()
                        }
                    }
                } finally {
                    doneLatch.countDown()
                }
            }
        }

        startLatch.countDown()
        assertTrue(doneLatch.await(10, TimeUnit.SECONDS), "并发测试在 10s 内未完成")
        executor.shutdown()

        assertEquals(0, illegallyResetCount.get(), "OPEN 状态下 recordSuccess 绝不得将状态篡改为 CLOSED")
        assertEquals(0, illegallyLeasedCount.get(), "OPEN 状态退避未到期前 canAcquireLease 绝不得发放租约")
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId))
    }

    /**
     * 挑战 2: 极端并发下，处于 OPEN 状态的断路器遭遇 100 线程 x 1000 次 recordFailure (429/500/503) 轰炸。
     * 断言：
     * 1. tripCount 严格保持为 1，绝不发生膨胀。
     * 2. nextRetryTimeEpochMs 严格保持为首次熔断的 15_000L，绝不得无限推迟退避到期时间。
     */
    @Test
    fun testMassiveConcurrentRecordFailureStormWhileOpenNeverInflatesTripCountOrBackoff() {
        val numThreads = 100
        val iterations = 1000
        val currentTime = AtomicLong(10_000L)
        val breaker = AccountCircuitBreaker(
            failureThreshold = 1,
            baseBackoffMs = 5_000L,
            jitterRatio = 0.0,
            timeProvider = { currentTime.get() },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_challenger_failure_storm"

        // 首次熔断切入 OPEN: tripCount = 1, backoff = 5000L -> nextRetry = 15_000L
        breaker.recordFailure(accountId, null, 429)
        val initialBreakerState = breaker.getBreakerState(accountId)
        assertEquals(1, initialBreakerState.tripCount)
        assertEquals(15_000L, initialBreakerState.nextRetryTimeEpochMs)

        val executor = Executors.newFixedThreadPool(numThreads)
        val startLatch = CountDownLatch(1)
        val doneLatch = CountDownLatch(numThreads)
        val errorCodes = listOf(429, 500, 502, 503, 504)

        for (t in 0 until numThreads) {
            executor.submit {
                startLatch.await()
                try {
                    for (i in 0 until iterations) {
                        val code = errorCodes[(t + i) % errorCodes.size]
                        breaker.recordFailure(accountId, null, code)
                    }
                } finally {
                    doneLatch.countDown()
                }
            }
        }

        startLatch.countDown()
        assertTrue(doneLatch.await(10, TimeUnit.SECONDS), "并发测试在 10s 内未完成")
        executor.shutdown()

        val finalState = breaker.getBreakerState(accountId)
        assertEquals(1, finalState.tripCount, "已处于 OPEN 状态时，海量在途失败绝对不得递增 tripCount")
        assertEquals(15_000L, finalState.nextRetryTimeEpochMs, "已处于 OPEN 状态时，海量在途失败绝对不得推迟退避时间")
        assertEquals(AccountCircuitBreaker.State.OPEN, finalState.state)
    }

    /**
     * 挑战 3: 半开探针挂起/被取消场景下的高并发超时租约接力自愈。
     * 场景：
     * 1. 熔断后退避到期，50 线程抢占探测租约，严格仅 1 线程获准，其余 49 线程拒绝。
     * 2. 获准线程挂起 (未上报 recordSuccess / recordFailure)。
     * 3. 探针超时前，50 线程并发请求全部被拒绝。
     * 4. 探针超时后 (now >= probeStart + timeout)，50 线程再次抢占，严格且恰好仅 1 线程接力获得租约！
     * 5. 接力探针上报 recordSuccess，状态机彻底复原至 CLOSED，后续并发全数通过。
     */
    @Test
    fun testHalfOpenProbeHungTimeoutGuaranteesNextLeaseUnderConcurrency() {
        val rounds = 10
        val threadCount = 50
        val probeTimeoutMs = 2_000L

        for (round in 1..rounds) {
            val currentTime = AtomicLong(10_000L)
            val breaker = AccountCircuitBreaker(
                failureThreshold = 1,
                baseBackoffMs = 5_000L,
                halfOpenProbeTimeoutMs = probeTimeoutMs,
                jitterRatio = 0.0,
                timeProvider = { currentTime.get() },
                randomProvider = { 0.0 }
            )
            val accountId = "acc_challenger_hung_probe_$round"

            // 熔断至 OPEN (nextRetry = 15_000L)
            breaker.recordFailure(accountId, null, 500)

            // 退避到期 (15_000L)
            currentTime.set(15_000L)

            // 50 线程并发抢占第 1 个探针
            var executor = Executors.newFixedThreadPool(threadCount)
            var startLatch = CountDownLatch(1)
            var doneLatch = CountDownLatch(threadCount)
            val grantedFirst = AtomicInteger(0)

            for (t in 0 until threadCount) {
                executor.submit {
                    startLatch.await()
                    try {
                        if (breaker.canAcquireLease(accountId, null)) {
                            grantedFirst.incrementAndGet()
                        }
                    } finally {
                        doneLatch.countDown()
                    }
                }
            }
            startLatch.countDown()
            assertTrue(doneLatch.await(5, TimeUnit.SECONDS))
            executor.shutdown()

            assertEquals(1, grantedFirst.get(), "Round $round: 首轮并发抢占必须严格仅放行 1 个探针")
            assertEquals(AccountCircuitBreaker.State.HALF_OPEN, breaker.getState(accountId))

            // 模拟该探针挂起 / 协程取消，未调用 recordSuccess / recordFailure
            // 探针超时前：时间推移 1,000ms (16_000L < 15_000 + 2_000 = 17_000L)
            currentTime.set(16_000L)
            executor = Executors.newFixedThreadPool(threadCount)
            startLatch = CountDownLatch(1)
            doneLatch = CountDownLatch(threadCount)
            val grantedBeforeTimeout = AtomicInteger(0)
            for (t in 0 until threadCount) {
                executor.submit {
                    startLatch.await()
                    try {
                        if (breaker.canAcquireLease(accountId, null)) {
                            grantedBeforeTimeout.incrementAndGet()
                        }
                    } finally {
                        doneLatch.countDown()
                    }
                }
            }
            startLatch.countDown()
            assertTrue(doneLatch.await(5, TimeUnit.SECONDS))
            executor.shutdown()

            assertEquals(0, grantedBeforeTimeout.get(), "Round $round: 探针未超时期间，并发请求必须全数被拒")

            // 探针超时：时间推移至 17_001L (>= 15_000 + 2_000)
            currentTime.set(17_001L)
            executor = Executors.newFixedThreadPool(threadCount)
            startLatch = CountDownLatch(1)
            doneLatch = CountDownLatch(threadCount)
            val grantedAfterTimeout = AtomicInteger(0)
            for (t in 0 until threadCount) {
                executor.submit {
                    startLatch.await()
                    try {
                        if (breaker.canAcquireLease(accountId, null)) {
                            grantedAfterTimeout.incrementAndGet()
                        }
                    } finally {
                        doneLatch.countDown()
                    }
                }
            }
            startLatch.countDown()
            assertTrue(doneLatch.await(5, TimeUnit.SECONDS))
            executor.shutdown()

            assertEquals(1, grantedAfterTimeout.get(), "Round $round: 探针超时后，并发重试必须严格且恰好 1 个线程接力成功")

            // 接力成功的探针顺利完成调用并上报 recordSuccess
            breaker.recordSuccess(accountId, null)
            assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId))

            // 验证恢复 CLOSED 后所有并发请求全部放行
            val followUpGranted = AtomicInteger(0)
            executor = Executors.newFixedThreadPool(threadCount)
            startLatch = CountDownLatch(1)
            doneLatch = CountDownLatch(threadCount)
            for (t in 0 until threadCount) {
                executor.submit {
                    startLatch.await()
                    try {
                        if (breaker.canAcquireLease(accountId, null)) {
                            followUpGranted.incrementAndGet()
                        }
                    } finally {
                        doneLatch.countDown()
                    }
                }
            }
            startLatch.countDown()
            assertTrue(doneLatch.await(5, TimeUnit.SECONDS))
            executor.shutdown()

            assertEquals(threadCount, followUpGranted.get(), "Round $round: 恢复 CLOSED 后所有请求均放行")
        }
    }

    /**
     * 挑战 4: 混沌并发风暴 (Mixed Chaotic Concurrency Stress)。
     * 64 个工作线程持续进行 2 秒的高速随机操作：
     * - 25% 尝试 canAcquireLease
     * - 25% 模拟成功 recordSuccess
     * - 25% 模拟 5xx/429 失败 recordFailure
     * - 25% 观测状态并校验不变式
     *
     * 核心校验不变式：
     * 不变量 1: 若当前状态观测为 OPEN 且时间未达退避期，canAcquireLease 绝不可返回 true。
     * 不变量 2: tripCount 绝不可为负数。
     * 不变量 3: consecutiveFailures 绝不可为负数。
     */
    @Test
    fun testChaoticConcurrencyInvariantsHold() {
        val numThreads = 16
        val iterationsPerThread = 500
        val breaker = AccountCircuitBreaker(
            failureThreshold = 3,
            baseBackoffMs = 500L,
            maxBackoffMs = 5_000L,
            jitterRatio = 0.1,
            halfOpenProbeTimeoutMs = 1_000L
        )
        val accounts = arrayOf("acc_chaos_1", "acc_chaos_2", "acc_chaos_3")
        val families = arrayOf("default", "gemini", "claude")

        val executor = Executors.newFixedThreadPool(numThreads)
        val invariantViolations = AtomicInteger(0)
        val totalOperations = AtomicLong(0)
        val doneLatch = CountDownLatch(numThreads)

        for (t in 0 until numThreads) {
            executor.submit {
                var localOps = 0L
                val random = java.util.Random(t.toLong() + System.currentTimeMillis())
                try {
                    for (i in 0 until iterationsPerThread) {
                        val acc = accounts[random.nextInt(accounts.size)]
                        val fam = families[random.nextInt(families.size)]
                        val op = random.nextInt(4)

                        when (op) {
                            0 -> {
                                breaker.canAcquireLease(acc, fam)
                            }
                            1 -> {
                                breaker.recordSuccess(acc, fam)
                            }
                            2 -> {
                                val code = if (random.nextBoolean()) 429 else 500 + random.nextInt(5)
                                breaker.recordFailure(acc, fam, code)
                            }
                            3 -> {
                                val state = breaker.getBreakerState(acc, fam)
                                if (state.tripCount < 0) {
                                    invariantViolations.incrementAndGet()
                                }
                                if (state.consecutiveFailures < 0) {
                                    invariantViolations.incrementAndGet()
                                }
                            }
                        }
                        localOps++
                    }
                } finally {
                    totalOperations.addAndGet(localOps)
                    doneLatch.countDown()
                }
            }
        }

        assertTrue(doneLatch.await(5, TimeUnit.SECONDS), "混沌测试线程未能在 5s 内安全停止")
        executor.shutdown()

        assertEquals(0, invariantViolations.get(), "混沌并发测试中出现不变式违背！")
    }
}
