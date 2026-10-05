package com.yuzhiqiang.antigravity.proxy.pool

import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountCircuitBreakerTest {

    @Test
    fun testInitialStateIsClosedAndAllowsLease() {
        val breaker = AccountCircuitBreaker()
        val accountId = "acc_test_1"

        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId))
        assertTrue(breaker.canAcquireLease(accountId), "初始 CLOSED 状态必须允许获取租约")

        val state = breaker.getBreakerState(accountId)
        assertEquals(0, state.consecutiveFailures)
        assertEquals(0, state.tripCount)
    }

    @Test
    fun testConsecutiveFailuresTripToOpen() {
        val breaker = AccountCircuitBreaker(failureThreshold = 3, baseBackoffMs = 5000L)
        val accountId = "acc_test_2"

        // 1st failure (429)
        breaker.recordFailure(accountId, "gemini", 429)
        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId, "gemini"))
        assertTrue(breaker.canAcquireLease(accountId, "gemini"))
        assertEquals(1, breaker.getBreakerState(accountId, "gemini").consecutiveFailures)

        // 2nd failure (500)
        breaker.recordFailure(accountId, "gemini", 500)
        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId, "gemini"))
        assertTrue(breaker.canAcquireLease(accountId, "gemini"))
        assertEquals(2, breaker.getBreakerState(accountId, "gemini").consecutiveFailures)

        // Non-target status (e.g. 404 or 400) should be ignored
        breaker.recordFailure(accountId, "gemini", 404)
        assertEquals(2, breaker.getBreakerState(accountId, "gemini").consecutiveFailures)

        // 3rd failure (503) reaches threshold (3) -> trips to OPEN
        breaker.recordFailure(accountId, "gemini", 503)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId, "gemini"))
        assertFalse(breaker.canAcquireLease(accountId, "gemini"), "熔断后应立即拒绝租约")

        val state = breaker.getBreakerState(accountId, "gemini")
        assertEquals(3, state.consecutiveFailures)
        assertEquals(1, state.tripCount)
        assertTrue(state.nextRetryTimeEpochMs > System.currentTimeMillis())
    }

    @Test
    fun testSuccessResetsConsecutiveFailuresInClosedState() {
        val breaker = AccountCircuitBreaker(failureThreshold = 3)
        val accountId = "acc_reset_failures"
        breaker.recordFailure(accountId, "claude", 429)
        breaker.recordFailure(accountId, "claude", 500)
        breaker.recordSuccess(accountId, "claude")
        assertEquals(0, breaker.getBreakerState(accountId, "claude").consecutiveFailures)
        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId, "claude"))
        breaker.recordFailure(accountId, "claude", 429)
        assertEquals(1, breaker.getBreakerState(accountId, "claude").consecutiveFailures)
        assertTrue(breaker.canAcquireLease(accountId, "claude"))
    }

    @Test
    fun testBackoffCalculationWithJitter() {
        val breaker = AccountCircuitBreaker(
            baseBackoffMs = 5000L,
            maxBackoffMs = 300000L,
            jitterRatio = 0.2
        )

        // tripCount = 1: factor = 1 -> rawDelay = 5000ms
        assertEquals(5000L, breaker.calculateBackoffMs(1, randomFactor = 0.0))
        assertEquals(6000L, breaker.calculateBackoffMs(1, randomFactor = 1.0)) // +20%
        assertEquals(4000L, breaker.calculateBackoffMs(1, randomFactor = -1.0)) // -20%
        assertEquals(5500L, breaker.calculateBackoffMs(1, randomFactor = 0.5)) // +10%

        // tripCount = 2: factor = 2 -> rawDelay = 10000ms
        assertEquals(10000L, breaker.calculateBackoffMs(2, randomFactor = 0.0))
        assertEquals(12000L, breaker.calculateBackoffMs(2, randomFactor = 1.0))
        assertEquals(8000L, breaker.calculateBackoffMs(2, randomFactor = -1.0))

        // tripCount = 3: factor = 4 -> rawDelay = 20000ms
        assertEquals(20000L, breaker.calculateBackoffMs(3, randomFactor = 0.0))

        // tripCount large: capped at maxBackoffMs = 300000ms
        assertEquals(300000L, breaker.calculateBackoffMs(10, randomFactor = 0.0))
        assertEquals(360000L, breaker.calculateBackoffMs(10, randomFactor = 1.0))
        assertEquals(240000L, breaker.calculateBackoffMs(10, randomFactor = -1.0))
    }

    @Test
    fun testHalfOpenSinglePermitAllowsOnlyOneProbe() {
        var simulatedTime = 10_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 1,
            baseBackoffMs = 5000L,
            jitterRatio = 0.0,
            timeProvider = { simulatedTime },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_probe_test"

        // Trip to OPEN at simulatedTime = 10,000L (nextRetry = 15,000L)
        breaker.recordFailure(accountId, "gemini", 429)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId, "gemini"))

        // At 14,999L: still OPEN, lease rejected
        simulatedTime = 14_999L
        assertFalse(breaker.canAcquireLease(accountId, "gemini"), "退避期未过应拒绝租约")

        // At 15,000L: backoff expired -> first caller transitions to HALF_OPEN and wins permit
        simulatedTime = 15_000L
        assertTrue(breaker.canAcquireLease(accountId, "gemini"), "退避期满后第 1 个探测请求应成功获取租约")
        assertEquals(AccountCircuitBreaker.State.HALF_OPEN, breaker.getState(accountId, "gemini"))

        // Subsequent concurrent callers must be rejected
        assertFalse(breaker.canAcquireLease(accountId, "gemini"), "半开期间并发请求应被拒绝")
        assertFalse(breaker.canAcquireLease(accountId, "gemini"), "半开期间并发请求应被拒绝")
    }

    @Test
    fun testSuccessfulProbeResetsToClosed() {
        var simulatedTime = 10_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 1,
            baseBackoffMs = 5000L,
            jitterRatio = 0.0,
            timeProvider = { simulatedTime },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_reset_test"

        breaker.recordFailure(accountId, "gemini", 500)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId, "gemini"))

        // Expire backoff and acquire probe lease
        simulatedTime = 15_000L
        assertTrue(breaker.canAcquireLease(accountId, "gemini"))
        assertEquals(AccountCircuitBreaker.State.HALF_OPEN, breaker.getState(accountId, "gemini"))

        // Probe succeeds
        breaker.recordSuccess(accountId, "gemini")
        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId, "gemini"))

        val state = breaker.getBreakerState(accountId, "gemini")
        assertEquals(0, state.consecutiveFailures, "成功探测后失败计数归零")
        assertEquals(0, state.tripCount, "成功探测后熔断次数归零")
        assertTrue(breaker.canAcquireLease(accountId, "gemini"), "恢复后可正常承接后续流量")
    }

    @Test
    fun testFailedProbeTripsBackToOpenWithIncreasedTripCount() {
        var simulatedTime = 10_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 1,
            baseBackoffMs = 5000L,
            jitterRatio = 0.0,
            timeProvider = { simulatedTime },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_retrip_test"

        // Trip 1 (at 10,000L -> nextRetry = 15,000L, tripCount = 1)
        breaker.recordFailure(accountId, "gemini", 429)
        assertEquals(1, breaker.getBreakerState(accountId, "gemini").tripCount)

        // Advance to 15,000L, acquire probe permit
        simulatedTime = 15_000L
        assertTrue(breaker.canAcquireLease(accountId, "gemini"))
        assertEquals(AccountCircuitBreaker.State.HALF_OPEN, breaker.getState(accountId, "gemini"))

        // Probe fails with 503 -> immediately re-trips to OPEN with tripCount = 2
        breaker.recordFailure(accountId, "gemini", 503)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId, "gemini"))

        val state = breaker.getBreakerState(accountId, "gemini")
        assertEquals(2, state.tripCount, "探测失败后 tripCount 应递增为 2")
        // tripCount = 2 -> backoff is 10,000L -> nextRetry is 15,000L + 10,000L = 25,000L
        assertEquals(25_000L, state.nextRetryTimeEpochMs, "指数翻倍退避时间应为 25,000L")
        assertFalse(breaker.canAcquireLease(accountId, "gemini"), "重新熔断后应立即拒绝")
    }

    @Test
    fun testFamilyIsolationAndIsAnyOpen() {
        val breaker = AccountCircuitBreaker(failureThreshold = 1, baseBackoffMs = 5000L)
        val accountId = "acc_family_iso"

        breaker.recordFailure(accountId, "gemini", 429)

        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId, "gemini"))
        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId, "claude"))

        assertFalse(breaker.canAcquireLease(accountId, "gemini"), "Gemini 模型族应处于熔断状态")
        assertTrue(breaker.canAcquireLease(accountId, "claude"), "Claude 模型族未受影响，应正常放行")
        assertTrue(breaker.isAnyOpen(accountId), "任一模型族熔断时 isAnyOpen 应返回 true")

        // 重置后
        breaker.reset(accountId, "gemini")
        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId, "gemini"))
        assertFalse(breaker.isAnyOpen(accountId))
    }

    @Test
    fun testRecordSuccessWhileOpenDoesNotResetCircuitBreaker() {
        val breaker = AccountCircuitBreaker(failureThreshold = 1, baseBackoffMs = 5000L)
        val accountId = "acc_open_success_guard"

        breaker.recordFailure(accountId, "gemini", 500)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId, "gemini"))

        // 在途慢成功返回 200 OK
        breaker.recordSuccess(accountId, "gemini")

        // 验证：OPEN 状态绝不得被冲刷回 CLOSED
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId, "gemini"))
        assertFalse(breaker.canAcquireLease(accountId, "gemini"))
    }

    @Test
    fun testRecordFailureWhileOpenDoesNotIncrementTripCountOrExtendBackoff() {
        val simulatedTime = 10_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 1,
            baseBackoffMs = 5000L,
            jitterRatio = 0.0,
            timeProvider = { simulatedTime },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_open_failure_guard"

        // 首次失败熔断: tripCount = 1, nextRetry = 15,000L
        breaker.recordFailure(accountId, null, 429)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId))
        val initialTripCount = breaker.getBreakerState(accountId).tripCount
        val initialNextRetry = breaker.getBreakerState(accountId).nextRetryTimeEpochMs
        assertEquals(1, initialTripCount)
        assertEquals(15_000L, initialNextRetry)

        // 多个并发在途失败接连返回
        breaker.recordFailure(accountId, null, 500)
        breaker.recordFailure(accountId, null, 503)
        breaker.recordFailure(accountId, null, 429)

        val stateAfter = breaker.getBreakerState(accountId)
        assertEquals(1, stateAfter.tripCount, "在途失败不得虚增 tripCount")
        assertEquals(15_000L, stateAfter.nextRetryTimeEpochMs, "在途失败不得重新延长退避时间")
        assertEquals(AccountCircuitBreaker.State.OPEN, stateAfter.state)
    }

    @Test
    fun testHalfOpenProbeTimeoutAllowsNextProbe() {
        var simulatedTime = 10_000L
        val breaker = AccountCircuitBreaker(
            failureThreshold = 1,
            baseBackoffMs = 5000L,
            halfOpenProbeTimeoutMs = 30_000L,
            jitterRatio = 0.0,
            timeProvider = { simulatedTime },
            randomProvider = { 0.0 }
        )
        val accountId = "acc_half_open_timeout"

        // 熔断
        breaker.recordFailure(accountId, null, 500)
        assertEquals(AccountCircuitBreaker.State.OPEN, breaker.getState(accountId))

        // 到期探测 (15,000L)
        simulatedTime = 15_000L
        assertTrue(breaker.canAcquireLease(accountId), "退避期满后首个探针获取租约")
        assertEquals(AccountCircuitBreaker.State.HALF_OPEN, breaker.getState(accountId))

        // 探针在途悬挂或被取消 (未调用 recordSuccess / recordFailure)
        // 探针超时前 (例如 15,000 + 10,000 = 25,000L)
        simulatedTime = 25_000L
        assertFalse(breaker.canAcquireLease(accountId), "探针超时前后续请求必须拒绝")

        // 探针超时后 (例如 15,000 + 30,000 = 45,000L)
        simulatedTime = 45_000L
        assertTrue(breaker.canAcquireLease(accountId), "探针超时后允许下一轮探针自愈获取租约")

        // 新探针成功恢复
        breaker.recordSuccess(accountId)
        assertEquals(AccountCircuitBreaker.State.CLOSED, breaker.getState(accountId))
        assertTrue(breaker.canAcquireLease(accountId))
    }
}
