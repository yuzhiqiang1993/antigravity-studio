package com.yuzhiqiang.antigravity.domain.model.proxy

import com.yuzhiqiang.antigravity.domain.util.nonNegativeOrNull

/**
 * 收口 Provider usage 的非负校验与总量守恒。
 * 上报总量大于已知分项时，差额保留为未归因 Token；不能静默伪装成任一计费维度。
 */
fun normalizedNeutralUsage(
    inputTokens: Long? = null,
    outputTokens: Long? = null,
    cacheReadTokens: Long? = null,
    cacheWriteTokens: Long? = null,
    reasoningTokens: Long? = null,
    unattributedTokens: Long? = null,
    reportedTotalTokens: Long? = null
): NeutralUsage? {
    val input = inputTokens.nonNegativeOrNull()
    val output = outputTokens.nonNegativeOrNull()
    val cacheRead = cacheReadTokens.nonNegativeOrNull()
    val cacheWrite = cacheWriteTokens.nonNegativeOrNull()
    val reasoning = reasoningTokens.nonNegativeOrNull()
    val explicitUnattributed = unattributedTokens.nonNegativeOrNull()
    val reportedTotal = reportedTotalTokens.nonNegativeOrNull()

    val hasKnownValue = listOf(
        input,
        output,
        cacheRead,
        cacheWrite,
        reasoning,
        explicitUnattributed,
        reportedTotal
    ).any { it != null }
    if (!hasKnownValue) return null

    val attributedTotal = saturatedSum(input, output, cacheRead, cacheWrite, reasoning)
    val knownTotal = saturatedSum(attributedTotal, explicitUnattributed)
    val reportedGap = reportedTotal
        ?.takeIf { it > knownTotal }
        ?.minus(knownTotal)
        ?: 0L
    val unattributed = saturatedSum(explicitUnattributed, reportedGap)
    val total = saturatedSum(attributedTotal, unattributed)

    return NeutralUsage(
        inputTokens = input,
        outputTokens = output,
        cacheReadTokens = cacheRead,
        cacheWriteTokens = cacheWrite,
        reasoningTokens = reasoning,
        unattributedTokens = unattributed.takeIf { it > 0L },
        totalTokens = total
    )
}

private fun saturatedSum(vararg values: Long?): Long {
    var total = 0L
    for (value in values) {
        val safeValue = value ?: continue
        total = if (safeValue > Long.MAX_VALUE - total) Long.MAX_VALUE else total + safeValue
    }
    return total
}

/**
 * 合并流式分片中的 Usage 统计。
 * 确保后到的非零字段更新覆盖已有值，后到的零值/空值绝不抹除已有正计数值，并保持总量守恒。
 */
fun NeutralUsage?.mergeNonZero(update: NeutralUsage?): NeutralUsage? {
    if (this == null) return update
    if (update == null) return this

    fun mergeUsageField(base: Long?, next: Long?): Long? {
        val safeBase = base?.takeIf { it >= 0L }
        val safeNext = next?.takeIf { it >= 0L }
        return when {
            safeNext != null && safeNext > 0L -> safeNext
            safeBase != null && safeBase > 0L -> safeBase
            safeNext != null -> safeNext
            else -> safeBase
        }
    }

    val input = mergeUsageField(this.inputTokens, update.inputTokens)
    val output = mergeUsageField(this.outputTokens, update.outputTokens)
    val cacheRead = mergeUsageField(this.cacheReadTokens, update.cacheReadTokens)
    val cacheWrite = mergeUsageField(this.cacheWriteTokens, update.cacheWriteTokens)
    val reasoning = mergeUsageField(this.reasoningTokens, update.reasoningTokens)
    val explicitUnattributed = mergeUsageField(this.unattributedTokens, update.unattributedTokens)
    val reportedTotal = listOfNotNull(this.totalTokens, update.totalTokens)
        .filter { it > 0L }
        .maxOrNull() ?: mergeUsageField(this.totalTokens, update.totalTokens)

    return normalizedNeutralUsage(
        inputTokens = input,
        outputTokens = output,
        cacheReadTokens = cacheRead,
        cacheWriteTokens = cacheWrite,
        reasoningTokens = reasoning,
        unattributedTokens = explicitUnattributed,
        reportedTotalTokens = reportedTotal
    ) ?: NeutralUsage(
        inputTokens = input,
        outputTokens = output,
        cacheReadTokens = cacheRead,
        cacheWriteTokens = cacheWrite,
        reasoningTokens = reasoning,
        unattributedTokens = explicitUnattributed,
        totalTokens = reportedTotal
    )
}

