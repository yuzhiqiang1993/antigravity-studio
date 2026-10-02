package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.domain.model.proxy.normalizedNeutralUsage

/** 费用按当前价格目录估算，不代表上游账单；null 金额表示无法定价。 */
data class ActivityCostEstimate(
    val costUsd: Double?,
    val lowerBound: Boolean = false,
    val lowConfidence: Boolean = false
)

val ActivityLog.displayTotalTokens: Long?
    get() = totalTokens?.takeIf { it >= 0L } ?: normalizedNeutralUsage(
        inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens, reasoningTokens, unattributedTokens
    )?.totalTokens
