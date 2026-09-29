package com.yuzhiqiang.antigravity.proxy.pool

import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class AccountTelemetryTrackerTest {

    @Test
    fun testInitialHealthScoreIsOne() {
        val tracker = AccountTelemetryTracker()
        val accountId = "acc_telemetry_new"

        assertEquals(1.0, tracker.getHealthScore(accountId), "未记录遥测数据的账号默认健康分为 1.0")
        val snapshot = tracker.getTelemetrySnapshot(accountId)
        assertEquals(400.0, snapshot.ewmaLatencyMs)
        assertEquals(1.0, snapshot.ewmaSuccessRate)
    }

    @Test
    fun testEwmaLatencyDecayOverTime() {
        var simulatedTime = 100_000L
        val tracker = AccountTelemetryTracker(
            decayTauSeconds = 60.0,
            baselineLatencyMs = 400.0,
            minAlpha = 0.05,
            maxAlpha = 0.5,
            timeProvider = { simulatedTime }
        )
        val accountId = "acc_latency_test"

        // Observation 1: 高延迟 1000ms (初次观测 dt 极小，取 minAlpha 0.05)
        tracker.recordObservation(accountId, latencyMs = 1000L, isSuccess = true)
        val s1 = tracker.getTelemetrySnapshot(accountId)
        // 0.05 * 1000 + 0.95 * 400 = 430.0
        assertEquals(430.0, s1.ewmaLatencyMs, 0.5)

        // 经过 60 秒 (dt = tau = 60s, alpha = 1 - exp(-1) ≈ 0.632 -> clamped to maxAlpha 0.5)
        simulatedTime += 60_000L
        tracker.recordObservation(accountId, latencyMs = 2000L, isSuccess = true)
        val s2 = tracker.getTelemetrySnapshot(accountId)
        // 0.5 * 2000 + 0.5 * 430 = 1215.0
        assertEquals(1215.0, s2.ewmaLatencyMs, 1.0)
        assertTrue(s2.ewmaLatencyMs > s1.ewmaLatencyMs, "持续高延迟应拉高 EWMA 延迟")
    }

    @Test
    fun testSuccessRateUpdates() {
        var simulatedTime = 100_000L
        val tracker = AccountTelemetryTracker(
            minAlpha = 0.2,
            maxAlpha = 0.5,
            timeProvider = { simulatedTime }
        )
        val accountId = "acc_sr_test"

        // 遭遇失败 (isSuccess = false)
        tracker.recordObservation(accountId, latencyMs = 400L, isSuccess = false)
        val s1 = tracker.getTelemetrySnapshot(accountId)
        assertTrue(s1.ewmaSuccessRate < 1.0, "失败事件应降低成功率")
        assertTrue(tracker.getHealthScore(accountId) < 1.0, "失败事件应导致健康分下降")

        // 随后连续多次成功，成功率应逐步回升
        for (i in 1..10) {
            simulatedTime += 2_000L
            tracker.recordObservation(accountId, latencyMs = 300L, isSuccess = true)
        }
        val sRecovered = tracker.getTelemetrySnapshot(accountId)
        assertTrue(sRecovered.ewmaSuccessRate > s1.ewmaSuccessRate, "持续成功应使成功率平滑回升")
        assertTrue(tracker.getHealthScore(accountId) > s1.healthScore, "持续成功应使健康分回升")
    }

    @Test
    fun testHealthScoreCalculations() {
        val tracker = AccountTelemetryTracker(
            baselineLatencyMs = 400.0,
            minAlpha = 0.5,
            maxAlpha = 0.5
        )
        val accountId = "acc_math_test"

        // 初始健康分为 1.0
        assertEquals(1.0, tracker.getHealthScore(accountId))

        // 场景 1: 延迟由 400ms 攀升至 800ms，成功率保持 100%
        // snapshot: latency = 0.5 * 800 + 0.5 * 400 = 600ms
        tracker.recordObservation(accountId, latencyMs = 800L, isSuccess = true)
        val scoreLat = tracker.getHealthScore(accountId)
        // latFactor = 400 / 600 ≈ 0.6667, srFactor = 1.0^2 = 1.0 -> score ≈ 0.6667
        assertEquals(400.0 / 600.0, scoreLat, 0.01)

        // 场景 2: 极低成功率 (连续遭遇 429/5xx)
        tracker.recordObservation(accountId, latencyMs = 3000L, isSuccess = false)
        tracker.recordObservation(accountId, latencyMs = 3000L, isSuccess = false)
        val degradedScore = tracker.getHealthScore(accountId)
        assertTrue(degradedScore < 0.2, "高延迟与低成功率叠加应产生平方级衰减的健康分: $degradedScore")
        assertTrue(degradedScore >= 0.01, "健康分应有保底下限 0.01")
    }

    @Test
    fun testAccountIsolationAndReset() {
        val tracker = AccountTelemetryTracker()
        val acc1 = "acc_iso_1"
        val acc2 = "acc_iso_2"

        repeat(10) {
            tracker.recordObservation(acc1, latencyMs = 2000L, isSuccess = false)
        }
        assertTrue(tracker.getHealthScore(acc1) < 0.5, "连续 10 次高延迟失败后健康分应低于 0.5: ${tracker.getHealthScore(acc1)}")
        assertEquals(1.0, tracker.getHealthScore(acc2), "未受影响的账号健康分保持 1.0")

        // 重置单个账号
        tracker.reset(acc1)
        assertEquals(1.0, tracker.getHealthScore(acc1), "重置后恢复默认健康分 1.0")

        // resetAll
        repeat(10) {
            tracker.recordObservation(acc1, latencyMs = 2000L, isSuccess = false)
            tracker.recordObservation(acc2, latencyMs = 2000L, isSuccess = false)
        }
        tracker.resetAll()
        assertEquals(1.0, tracker.getHealthScore(acc1))
        assertEquals(1.0, tracker.getHealthScore(acc2))
    }
}
