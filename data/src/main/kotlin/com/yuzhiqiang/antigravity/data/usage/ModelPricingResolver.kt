package com.yuzhiqiang.antigravity.data.usage

import com.yuzhiqiang.antigravity.domain.model.ModelIdentityStatus
import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry
import com.yuzhiqiang.antigravity.domain.service.ModelObservation

/** 定价以实际响应为准；路由与响应冲突时，不用请求模型的价格替代响应模型。 */
internal fun PricingCatalogService.resolveModelPricing(
    observation: ModelObservation,
    registry: ModelIdentityRegistry,
    fallbackCanonicalModelId: String? = null
): PricingResolution {
    val responseId = observation.responseModelId?.trim()?.takeIf(String::isNotEmpty)
    val resolved = registry.resolve(if (responseId != null) {
        ModelObservation(
            responseModelId = responseId,
            providerConfigId = observation.providerConfigId,
            providerVendor = observation.providerVendor
        )
    } else observation)
    if (resolved.status == ModelIdentityStatus.CONFLICT) return resolvePricing(null)
    val canonical = resolved.canonicalModelId?.takeIf { resolved.status == ModelIdentityStatus.RESOLVED }
        ?: fallbackCanonicalModelId?.takeIf { responseId == null }
    val observed = (responseId ?: observation.providerModelId)
        ?.trim()?.lowercase()?.removePrefix("models/")?.takeIf(String::isNotEmpty)
    val namespace = canonical?.substringBeforeLast('/', "")?.takeIf(String::isNotEmpty)
    val pricingId = when {
        observed == null -> canonical
        '/' in observed || namespace == null -> observed
        else -> "$namespace/$observed"
    }
    // 响应中的特殊型号若有独立价格，必须先于 registry 归一化后的基础型号命中。
    return resolvePricing(pricingId, (listOfNotNull(canonical) + resolved.pricingModelIds).distinct())
}
