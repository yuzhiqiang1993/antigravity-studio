package com.yuzhiqiang.antigravity.proxy.pool

import java.util.concurrent.ConcurrentHashMap
import kotlin.math.exp

/**
 * 账号遥测追踪器：基于时间衰减 EWMA (指数加权移动平均) 评估账号近窗响应延迟与成功率。
 *
 * 核心数学模型：
 * 1. 时间平滑因子: alpha = (1 - exp(-dt / tau)).coerceIn(minAlpha, maxAlpha)，随经过时间自动衰减历史数据；
 * 2. 延迟 EWMA: EWMA_lat = alpha * Latency_obs + (1 - alpha) * EWMA_lat；
 * 3. 成功率 EWMA: EWMA_sr = alpha * Success_obs + (1 - alpha) * EWMA_sr；
 * 4. 动态健康分: HealthScore = (BaselineLatency / max(BaselineLatency, EWMA_lat)) * (EWMA_sr)^2。
 */
class AccountTelemetryTracker(
    val decayTauSeconds: Double = DEFAULT_DECAY_TAU_SECONDS,
    val baselineLatencyMs: Double = DEFAULT_BASELINE_LATENCY_MS,
    val minAlpha: Double = DEFAULT_MIN_ALPHA,
    val maxAlpha: Double = DEFAULT_MAX_ALPHA,
    private val timeProvider: () -> Long = { System.currentTimeMillis() }
) {
    companion object {
        const val DEFAULT_DECAY_TAU_SECONDS = 60.0
        const val DEFAULT_BASELINE_LATENCY_MS = 400.0
        const val DEFAULT_MIN_ALPHA = 0.05
        const val DEFAULT_MAX_ALPHA = 0.5
    }

    data class TelemetrySnapshot(
        val ewmaLatencyMs: Double = DEFAULT_BASELINE_LATENCY_MS,
        val ewmaSuccessRate: Double = 1.0,
        val lastUpdateEpochMs: Long = System.currentTimeMillis(),
        val baselineLatencyMs: Double = DEFAULT_BASELINE_LATENCY_MS
    ) {
        val healthScore: Double
            get() {
                val latFactor = (baselineLatencyMs / maxOf(baselineLatencyMs, ewmaLatencyMs)).coerceIn(0.1, 1.0)
                val srFactor = (ewmaSuccessRate * ewmaSuccessRate).coerceIn(0.01, 1.0)
                return (latFactor * srFactor).coerceIn(0.01, 1.0)
            }
    }

    private val metrics = ConcurrentHashMap<String, TelemetrySnapshot>()

    fun recordObservation(accountId: String, latencyMs: Long, isSuccess: Boolean) {
        val now = timeProvider()
        metrics.compute(accountId) { _, current ->
            val prev = current ?: TelemetrySnapshot(
                ewmaLatencyMs = baselineLatencyMs,
                ewmaSuccessRate = 1.0,
                lastUpdateEpochMs = now,
                baselineLatencyMs = baselineLatencyMs
            )
            val dtSeconds = maxOf(0.001, (now - prev.lastUpdateEpochMs) / 1000.0)
            val alpha = (1.0 - exp(-dtSeconds / decayTauSeconds)).coerceIn(minAlpha, maxAlpha)

            val obsLatency = maxOf(0.0, latencyMs.toDouble())
            val newLat = alpha * obsLatency + (1.0 - alpha) * prev.ewmaLatencyMs
            val obsSuccess = if (isSuccess) 1.0 else 0.0
            val newSr = alpha * obsSuccess + (1.0 - alpha) * prev.ewmaSuccessRate

            TelemetrySnapshot(
                ewmaLatencyMs = newLat,
                ewmaSuccessRate = newSr,
                lastUpdateEpochMs = now,
                baselineLatencyMs = baselineLatencyMs
            )
        }
    }

    fun getHealthScore(accountId: String): Double {
        return metrics[accountId]?.healthScore ?: 1.0
    }

    fun getTelemetrySnapshot(accountId: String): TelemetrySnapshot {
        return metrics[accountId] ?: TelemetrySnapshot(
            ewmaLatencyMs = baselineLatencyMs,
            ewmaSuccessRate = 1.0,
            lastUpdateEpochMs = timeProvider(),
            baselineLatencyMs = baselineLatencyMs
        )
    }

    fun reset(accountId: String) {
        metrics.remove(accountId)
    }

    fun resetAll() {
        metrics.clear()
    }
}
