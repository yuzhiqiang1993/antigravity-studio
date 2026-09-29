package com.yuzhiqiang.antigravity.proxy.pool

import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import kotlin.random.Random

typealias CircuitState = AccountCircuitBreaker.State

/**
 * 账号三态自愈断路器 (Closed / Open / Half-Open)。
 *
 * 核心机制：
 * 1. CLOSED: 正常承接请求；
 * 2. 连续遭遇 429 或 5xx (500..599) 达到 failureThreshold 时熔断切入 OPEN；
 * 3. OPEN: 隔离故障账号，按指数退避 + Jitter 计算下一次探测时间；
 * 4. 退避到期后进入 HALF_OPEN，仅通过 AtomicBoolean 许可证发放单个试探请求；
 * 5. 试探成功重置为 CLOSED，试探失败重新进入 OPEN 且退避指数级翻倍。
 */
class AccountCircuitBreaker(
    val failureThreshold: Int = DEFAULT_FAILURE_THRESHOLD,
    val baseBackoffMs: Long = DEFAULT_BASE_BACKOFF_MS,
    val maxBackoffMs: Long = DEFAULT_MAX_BACKOFF_MS,
    val jitterRatio: Double = DEFAULT_JITTER_RATIO,
    val halfOpenProbeTimeoutMs: Long = DEFAULT_HALF_OPEN_PROBE_TIMEOUT_MS,
    private val timeProvider: () -> Long = { System.currentTimeMillis() },
    private val randomProvider: () -> Double = { Random.nextDouble(-1.0, 1.0) }
) {
    companion object {
        const val DEFAULT_FAILURE_THRESHOLD = 3
        const val DEFAULT_BASE_BACKOFF_MS = 5_000L
        const val DEFAULT_MAX_BACKOFF_MS = 300_000L
        const val DEFAULT_JITTER_RATIO = 0.2
        const val DEFAULT_HALF_OPEN_PROBE_TIMEOUT_MS = 30_000L
    }

    enum class State { CLOSED, OPEN, HALF_OPEN }

    data class BreakerState(
        val state: State = State.CLOSED,
        val consecutiveFailures: Int = 0,
        val tripCount: Int = 0,
        val nextRetryTimeEpochMs: Long = 0L
    )

    private val breakers = ConcurrentHashMap<String, AtomicReference<BreakerState>>()
    private val halfOpenPermits = ConcurrentHashMap<String, AtomicBoolean>()

    private fun resolveKey(accountId: String, family: String?): String =
        "$accountId:${family ?: "default"}"

    private fun getRef(key: String): AtomicReference<BreakerState> =
        breakers.computeIfAbsent(key) { AtomicReference(BreakerState(State.CLOSED)) }

    fun canAcquireLease(accountId: String, family: String? = null): Boolean {
        val key = resolveKey(accountId, family)
        val ref = getRef(key)
        val now = timeProvider()

        while (true) {
            val current = ref.get()
            when (current.state) {
                State.CLOSED -> return true
                State.OPEN -> {
                    if (now >= current.nextRetryTimeEpochMs) {
                        val next = current.copy(state = State.HALF_OPEN, nextRetryTimeEpochMs = now)
                        if (ref.compareAndSet(current, next)) {
                            val permit = halfOpenPermits.computeIfAbsent(key) { AtomicBoolean(false) }
                            permit.set(false)
                            return true
                        }
                    } else {
                        return false
                    }
                }
                State.HALF_OPEN -> {
                    // 若半开探针超时（例如 30 秒内既未 success 也未 failure，可能因客户端取消中断），允许下一轮探针尝试
                    if (now >= current.nextRetryTimeEpochMs + halfOpenProbeTimeoutMs) {
                        val next = current.copy(nextRetryTimeEpochMs = now)
                        if (ref.compareAndSet(current, next)) {
                            halfOpenPermits[key]?.set(false)
                            return true
                        }
                        continue
                    }
                    val permit = halfOpenPermits.computeIfAbsent(key) { AtomicBoolean(false) }
                    return permit.compareAndSet(true, false)
                }
            }
        }
    }

    fun recordSuccess(accountId: String, family: String? = null) {
        val key = resolveKey(accountId, family)
        val ref = getRef(key)
        while (true) {
            val current = ref.get()
            // 关键防护：若断路器当前已被熔断为 OPEN，在途迟滞成功的请求绝不得冲刷 OPEN 状态！
            if (current.state == State.OPEN) {
                return
            }
            val next = BreakerState(State.CLOSED, consecutiveFailures = 0, tripCount = 0, nextRetryTimeEpochMs = 0L)
            if (ref.compareAndSet(current, next)) {
                halfOpenPermits[key]?.set(false)
                break
            }
        }
    }

    fun recordFailure(accountId: String, family: String? = null, statusCode: Int) {
        val isTargetFailure = statusCode == 429 || statusCode in 500..599
        if (!isTargetFailure) return

        val key = resolveKey(accountId, family)
        val ref = getRef(key)
        val now = timeProvider()

        while (true) {
            val current = ref.get()
            // 关键防护：若已经处于 OPEN 状态，说明当前轮次已熔断，后续在途失败不再重复递增 tripCount，不重新延长退避时间
            if (current.state == State.OPEN) {
                return
            }
            val failures = current.consecutiveFailures + 1
            if (current.state == State.HALF_OPEN || failures >= failureThreshold) {
                val nextTrip = current.tripCount + 1
                val backoff = calculateBackoffMs(nextTrip, randomProvider())

                val next = BreakerState(
                    state = State.OPEN,
                    consecutiveFailures = failures,
                    tripCount = nextTrip,
                    nextRetryTimeEpochMs = now + backoff
                )
                if (ref.compareAndSet(current, next)) {
                    halfOpenPermits[key]?.set(false)
                    break
                }
            } else {
                val next = current.copy(consecutiveFailures = failures)
                if (ref.compareAndSet(current, next)) break
            }
        }
    }

    fun calculateBackoffMs(tripCount: Int, randomFactor: Double = 0.0): Long {
        val factor = 1L shl minOf(maxOf(tripCount - 1, 0), 30)
        val rawDelay = minOf(baseBackoffMs * factor, maxBackoffMs)
        val clampedRandom = randomFactor.coerceIn(-1.0, 1.0)
        val jitter = (rawDelay * jitterRatio * clampedRandom).toLong()
        return maxOf(1L, rawDelay + jitter)
    }

    fun getState(accountId: String, family: String? = null): State {
        val key = resolveKey(accountId, family)
        return breakers[key]?.get()?.state ?: State.CLOSED
    }

    fun getBreakerState(accountId: String, family: String? = null): BreakerState {
        val key = resolveKey(accountId, family)
        return breakers[key]?.get() ?: BreakerState()
    }

    fun isAnyOpen(accountId: String): Boolean {
        val now = timeProvider()
        return breakers.entries.any { (k, ref) ->
            (k == accountId || k.startsWith("$accountId:")) &&
                    ref.get().let { it.state == State.OPEN && now < it.nextRetryTimeEpochMs }
        }
    }

    fun armHalfOpenProbePermit(accountId: String, family: String? = null) {
        val key = resolveKey(accountId, family)
        getRef(key).set(BreakerState(State.HALF_OPEN))
        halfOpenPermits.computeIfAbsent(key) { AtomicBoolean(true) }.set(true)
    }

    fun reset(accountId: String, family: String? = null) {
        val key = resolveKey(accountId, family)
        breakers[key]?.set(BreakerState(State.CLOSED))
        halfOpenPermits[key]?.set(false)
    }

    fun resetAll() {
        breakers.clear()
        halfOpenPermits.clear()
    }
}
