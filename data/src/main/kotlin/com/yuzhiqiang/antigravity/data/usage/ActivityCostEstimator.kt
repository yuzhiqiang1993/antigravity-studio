package com.yuzhiqiang.antigravity.data.usage

import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ModelIdentityStatus
import com.yuzhiqiang.antigravity.domain.model.proxy.normalizedNeutralUsage
import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry
import com.yuzhiqiang.antigravity.domain.service.ModelObservation

/** 仅使用内存中的价格目录，不在日志读取或请求转发时拉取价格。 */
fun PricingCatalogService.estimateActivityCost(log: ActivityLog, registry: ModelIdentityRegistry): ActivityCostEstimate? {
    if (log.isPending) return null
    val usage = normalizedNeutralUsage(
        log.inputTokens, log.outputTokens, log.cacheReadTokens, log.cacheWriteTokens,
        log.reasoningTokens, log.unattributedTokens, log.totalTokens
    ) ?: return null
    val identity = log.modelIdentity ?: return ActivityCostEstimate(null)
    val pricing = resolveModelPricing(ModelObservation(
        requestedModelId = identity.requestedModelId,
        variantId = identity.variantId,
        catalogModelId = identity.catalogModelId,
        runtimeModelId = identity.runtimeModelId,
        bindingId = identity.bindingId,
        providerConfigId = identity.providerConfigId,
        providerModelId = identity.providerModelId,
        responseModelId = identity.responseModelId,
        providerVendor = identity.providerVendor
    ), registry, fallbackCanonicalModelId = identity.canonicalModelId?.takeIf {
        identity.identityResolution.status == ModelIdentityStatus.RESOLVED
    })
    if (listOf(usage.inputTokens, usage.outputTokens, usage.cacheReadTokens, usage.cacheWriteTokens, usage.reasoningTokens)
            .all { it == null }) return ActivityCostEstimate(null)
    val missing = buildList {
        if (usage.inputTokens == null) add("input")
        if (usage.outputTokens == null) add("output")
    }
    val result = calculateCostAndSavings(
        input = usage.inputTokens ?: 0L, output = usage.outputTokens ?: 0L,
        cacheRead = usage.cacheReadTokens ?: 0L, cacheWrite = usage.cacheWriteTokens ?: 0L,
        reasoning = usage.reasoningTokens ?: 0L, canonicalModelId = null,
        missingUsageFields = missing, unattributed = usage.unattributedTokens ?: 0L,
        pricing = pricing
    )
    return ActivityCostEstimate(
        costUsd = result.costUsd.takeIf { result.pricingMatched },
        lowerBound = result.lowerBound,
        lowConfidence = result.pricingConfidence == PricingConfidence.LOW
    )
}
