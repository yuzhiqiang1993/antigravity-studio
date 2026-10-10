package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class OfficialPassthroughForwarder429Test {

    @Test
    fun resolveMaxInPlace429RetriesAdaptsToBackupAndQuotaState() {
        // 1. 未启用接力池或无健康备号：保持 2 次原地重试（共 3 次尝试）
        assertEquals(
            2,
            OfficialPassthroughForwarder.resolveMaxInPlace429Retries(
                isRelayEnabled = false,
                hasHealthyBackup = true,
                isCurrentAccountLowOrDepleted = false,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
            )
        )
        assertEquals(
            2,
            OfficialPassthroughForwarder.resolveMaxInPlace429Retries(
                isRelayEnabled = true,
                hasHealthyBackup = false,
                isCurrentAccountLowOrDepleted = true,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
            )
        )

        // 2. 有健康备号且当前账号已处于低水位或耗尽：0 次原地等待，立即切号
        assertEquals(
            0,
            OfficialPassthroughForwarder.resolveMaxInPlace429Retries(
                isRelayEnabled = true,
                hasHealthyBackup = true,
                isCurrentAccountLowOrDepleted = true,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
            )
        )

        // 3. 负载均衡模式（ROUND_ROBIN）且有健康备号：0 次原地等待，立即切下一账号
        assertEquals(
            0,
            OfficialPassthroughForwarder.resolveMaxInPlace429Retries(
                isRelayEnabled = true,
                hasHealthyBackup = true,
                isCurrentAccountLowOrDepleted = false,
                strategy = AccountPoolRelayStrategy.ROUND_ROBIN
            )
        )

        // 4. 有健康备号且主号配额充裕：仅允许 1 次快速原地探测（吸收偶发并发毛刺），第 2 次 429 立即切号
        assertEquals(
            1,
            OfficialPassthroughForwarder.resolveMaxInPlace429Retries(
                isRelayEnabled = true,
                hasHealthyBackup = true,
                isCurrentAccountLowOrDepleted = false,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
            )
        )
    }

    @Test
    fun calculateInPlace429BackoffUsesShortResponsiveGradient() {
        // 有备号时的快速毛刺探测退避应在 250ms ~ 350ms 之间
        val fastProbeDelay = OfficialPassthroughForwarder.calculateInPlace429BackoffMs(
            attemptCount = 1,
            hasHealthyBackup = true,
            jitterMs = 50L
        )
        assertEquals(300L, fastProbeDelay)
        assertTrue(fastProbeDelay in 250L..400L)

        // 无备号时的第 1 次与第 2 次退避梯度
        val firstSingleDelay = OfficialPassthroughForwarder.calculateInPlace429BackoffMs(
            attemptCount = 1,
            hasHealthyBackup = false,
            jitterMs = 50L
        )
        val secondSingleDelay = OfficialPassthroughForwarder.calculateInPlace429BackoffMs(
            attemptCount = 2,
            hasHealthyBackup = false,
            jitterMs = 50L
        )
        assertEquals(350L, firstSingleDelay)
        assertEquals(750L, secondSingleDelay)
    }

    @Test
    fun resolveMaxInPlace429RetriesPreservesRetryBudgetWhenNoHealthyBackup() {
        // 当无健康备号可用时，即使当前账号处于低配额或 ROUND_ROBIN，也坚决保留 DEFAULT_MAX_IN_PLACE_429_RETRIES (2次) 重试
        assertEquals(
            OfficialPassthroughForwarder.DEFAULT_MAX_IN_PLACE_429_RETRIES,
            OfficialPassthroughForwarder.resolveMaxInPlace429Retries(
                isRelayEnabled = true,
                hasHealthyBackup = false,
                isCurrentAccountLowOrDepleted = true,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
            )
        )
        assertEquals(
            OfficialPassthroughForwarder.DEFAULT_MAX_IN_PLACE_429_RETRIES,
            OfficialPassthroughForwarder.resolveMaxInPlace429Retries(
                isRelayEnabled = true,
                hasHealthyBackup = false,
                isCurrentAccountLowOrDepleted = false,
                strategy = AccountPoolRelayStrategy.ROUND_ROBIN
            )
        )
    }
}
