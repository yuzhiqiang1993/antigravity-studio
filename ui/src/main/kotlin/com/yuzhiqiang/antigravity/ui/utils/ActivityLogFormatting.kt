package com.yuzhiqiang.antigravity.ui.utils

import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.displayTotalTokens
import com.yuzhiqiang.antigravity.i18n.Strings
import kotlin.math.floor
import kotlin.math.round

internal fun formatActivityTokens(total: Long): String = if (total >= 1_000L) {
    val div = total / 1000.0
    val rounded = round(div * 10.0) / 10.0
    if (rounded % 1.0 == 0.0) "${rounded.toLong()}k" else "${rounded}k"
} else {
    total.toString()
}

internal fun formatActivityCost(cost: ActivityCostEstimate, s: Strings): String {
    val value = cost.costUsd ?: return s.activityCostUnpriced
    val factor = 1000.0
    val rounded = if (cost.lowerBound) {
        floor(value * factor) / factor
    } else {
        round(value * factor) / factor
    }
    if (value > 0.0 && rounded == 0.0) return "<$0.001"
    val whole = rounded.toLong()
    val frac = round((rounded - whole) * factor).toLong().coerceIn(0L, 999L)
    val amount = "$whole.${frac.toString().padStart(3, '0')}"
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
