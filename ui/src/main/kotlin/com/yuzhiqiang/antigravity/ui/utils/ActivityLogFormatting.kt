package com.yuzhiqiang.antigravity.ui.utils

import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.displayTotalTokens
import com.yuzhiqiang.antigravity.i18n.Strings
import java.math.BigDecimal
import java.math.RoundingMode

internal fun formatActivityTokens(total: Long): String = if (total >= 1_000L) {
    "${BigDecimal.valueOf(total).movePointLeft(3).setScale(1, RoundingMode.HALF_UP).stripTrailingZeros().toPlainString()}k"
} else {
    total.toString()
}

internal fun formatActivityCost(cost: ActivityCostEstimate, s: Strings): String {
    val value = cost.costUsd ?: return s.activityCostUnpriced
    val amount = BigDecimal.valueOf(value).setScale(3, if (cost.lowerBound) RoundingMode.DOWN else RoundingMode.HALF_UP)
    if (value > 0.0 && amount.signum() == 0) return "<$0.001"
    return "${if (cost.lowerBound) "≥" else "≈"}$$amount"
}

internal fun activityCostTooltip(cost: ActivityCostEstimate, s: Strings): String = listOfNotNull(
    s.activityCostExplanation,
    s.activityCostLowerBound.takeIf { cost.lowerBound && cost.costUsd != null },
    s.activityCostLowConfidence.takeIf { cost.lowConfidence && cost.costUsd != null }
).joinToString("\n")

internal fun activityTokenDetails(log: ActivityLog, s: Strings): String = buildList {
    fun addToken(label: String, value: Long?) { add("$label: ${value?.let(::formatTokens) ?: "—"}") }
    addToken(s.activityTokenInput, log.inputTokens)
    addToken(s.activityTokenOutput, log.outputTokens)
    addToken(s.activityTokenThinking, log.reasoningTokens)
    addToken(s.activityTokenCache, log.cacheReadTokens)
    log.cacheWriteTokens?.let { addToken(s.activityCacheWriteLabel, it) }
    log.unattributedTokens?.let { addToken(s.activityDetailUnattributedTokens, it) }
    calculateCacheHitRate(log.cacheReadTokens, log.inputTokens, log.cacheWriteTokens)?.let {
        add("${s.activityDetailCacheHitRate}: ${formatHitRate(it)}")
    }
    addToken(s.activityTokenTotal, log.displayTotalTokens)
}.joinToString("\n")
