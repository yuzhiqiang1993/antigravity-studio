package com.yuzhiqiang.antigravity.data.usage

import com.yuzhiqiang.antigravity.domain.model.ModelIdentityStatus
import com.yuzhiqiang.antigravity.domain.service.ResolvedModelIdentity
import com.yuzhiqiang.antigravity.domain.model.usage.*

    internal class DailyBucketAccumulator(val date: String) {
        var input: Long = 0L
        var output: Long = 0L
        var cacheRead: Long = 0L
        var cacheWrite: Long = 0L
        var reasoning: Long = 0L
        var unattributed: Long = 0L
        var calls: Long = 0L
        var costUsd: Double = 0.0
        var savingsUsd: Double = 0.0
        var pricingMatched: Boolean = true
        var costLowerBound: Boolean = false
        var hasPricingResolution: Boolean = false

        fun add(i: Long, o: Long, cr: Long, cw: Long, r: Long, u: Long, costResult: CostCalculationResult) {
            input += i
            output += o
            cacheRead += cr
            cacheWrite += cw
            reasoning += r
            unattributed += u
            calls += 1
            costUsd += costResult.costUsd
            savingsUsd += costResult.savingsUsd
            pricingMatched = if (hasPricingResolution) {
                pricingMatched && costResult.pricingMatched
            } else {
                costResult.pricingMatched
            }
            costLowerBound = costLowerBound || costResult.lowerBound
            hasPricingResolution = true
        }

        fun toDailyBucket(): DailyUsageBucket = DailyUsageBucket(
            date = date,
            input = input,
            output = output,
            cacheRead = cacheRead,
            cacheWrite = cacheWrite,
            reasoning = reasoning,
            unattributed = unattributed,
            calls = calls,
            costUsd = costUsd,
            savingsUsd = savingsUsd,
            pricingMatched = pricingMatched,
            costLowerBound = costLowerBound
        )
    }

    internal class HourlyBucketAccumulator(val hour: Int) {
        var input: Long = 0L
        var output: Long = 0L
        var cacheRead: Long = 0L
        var cacheWrite: Long = 0L
        var reasoning: Long = 0L
        var unattributed: Long = 0L
        var calls: Long = 0L
        var costUsd: Double = 0.0
        var pricingMatched: Boolean = true
        var costLowerBound: Boolean = false
        var hasPricingResolution: Boolean = false

        fun add(i: Long, o: Long, cr: Long, cw: Long, r: Long, u: Long, costResult: CostCalculationResult) {
            input += i
            output += o
            cacheRead += cr
            cacheWrite += cw
            reasoning += r
            unattributed += u
            calls += 1
            costUsd += costResult.costUsd
            pricingMatched = if (hasPricingResolution) {
                pricingMatched && costResult.pricingMatched
            } else {
                costResult.pricingMatched
            }
            costLowerBound = costLowerBound || costResult.lowerBound
            hasPricingResolution = true
        }

        fun toHourlyBucket(): HourlyUsageBucket = HourlyUsageBucket(
            hour = hour,
            input = input,
            output = output,
            cacheRead = cacheRead,
            cacheWrite = cacheWrite,
            reasoning = reasoning,
            unattributed = unattributed,
            calls = calls,
            costUsd = costUsd,
            pricingMatched = pricingMatched,
            costLowerBound = costLowerBound
        )
    }

    internal class MonthlyBucketAccumulator(val yearMonth: String, val label: String) {
        var input: Long = 0L
        var output: Long = 0L
        var cacheRead: Long = 0L
        var cacheWrite: Long = 0L
        var reasoning: Long = 0L
        var unattributed: Long = 0L
        var calls: Long = 0L
        var costUsd: Double = 0.0
        var hasPricingResolution: Boolean = false
        var pricingMatched: Boolean = true
        var costLowerBound: Boolean = false
        val modelMap = mutableMapOf<String, ModelBucketAccumulator>()

        fun add(i: Long, o: Long, cr: Long, cw: Long, r: Long, u: Long, costResult: CostCalculationResult) {
            input += i
            output += o
            cacheRead += cr
            cacheWrite += cw
            reasoning += r
            unattributed += u
            calls += 1
            costUsd += costResult.costUsd
            if (!hasPricingResolution) {
                pricingMatched = costResult.pricingMatched
                hasPricingResolution = true
            } else {
                pricingMatched = pricingMatched && costResult.pricingMatched
            }
            costLowerBound = costLowerBound || costResult.lowerBound
        }

        fun addModel(
            identity: ResolvedModelIdentity,
            input: Long,
            output: Long,
            cacheRead: Long,
            cacheWrite: Long,
            reasoning: Long,
            unattributed: Long,
            costResult: CostCalculationResult,
            missingUsageFields: List<String>
        ) {
            val key = identity.groupingKey
            val acc = modelMap.getOrPut(key) { ModelBucketAccumulator(identity) }
            acc.add(
                input = input,
                output = output,
                cacheRead = cacheRead,
                cacheWrite = cacheWrite,
                reasoning = reasoning,
                unattributed = unattributed,
                identity = identity,
                missingUsageFields = missingUsageFields,
                costResult = costResult,
                isLongContext = costResult.usedLongContextPricing
            )
        }

        fun toMonthlyBucket(): MonthlyUsageBucket = MonthlyUsageBucket(
            yearMonth = yearMonth,
            label = label,
            input = input,
            output = output,
            cacheRead = cacheRead,
            cacheWrite = cacheWrite,
            reasoning = reasoning,
            unattributed = unattributed,
            calls = calls,
            costUsd = costUsd,
            topModels = modelMap.values.map { it.toModelBucket() }.sortedByDescending { it.totalTokens }.take(5),
            pricingMatched = pricingMatched,
            costLowerBound = costLowerBound
        )
    }

    internal class ConversationBucketAccumulator(
        val conversationId: String,
        val title: String,
        val appSource: String
    ) {
        var input: Long = 0L
        var output: Long = 0L
        var cacheRead: Long = 0L
        var cacheWrite: Long = 0L
        var reasoning: Long = 0L
        var unattributed: Long = 0L
        var calls: Long = 0L
        var costUsd: Double = 0.0
        var lastActiveTs: String = ""
        var pricingMatched: Boolean = true
        var costLowerBound: Boolean = false
        var hasPricingResolution: Boolean = false

        val totalTokens: Long get() = input + output + cacheRead + cacheWrite + reasoning + unattributed

        fun add(
            i: Long,
            o: Long,
            cr: Long,
            cw: Long,
            r: Long,
            u: Long,
            costResult: CostCalculationResult,
            ts: String
        ) {
            input += i
            output += o
            cacheRead += cr
            cacheWrite += cw
            reasoning += r
            unattributed += u
            calls += 1
            costUsd += costResult.costUsd
            pricingMatched = if (hasPricingResolution) {
                pricingMatched && costResult.pricingMatched
            } else {
                costResult.pricingMatched
            }
            costLowerBound = costLowerBound || costResult.lowerBound
            hasPricingResolution = true
            if (ts.isNotBlank() && UsageTimeUtils.isLaterTimestamp(ts, lastActiveTs)) {
                lastActiveTs = ts
            }
        }

        fun toConversationBucket(): ConversationUsageBucket = ConversationUsageBucket(
            conversationId = conversationId,
            title = title,
            appSource = appSource,
            input = input,
            output = output,
            cacheRead = cacheRead,
            cacheWrite = cacheWrite,
            reasoning = reasoning,
            unattributed = unattributed,
            calls = calls,
            costUsd = costUsd,
            lastActiveTimestamp = lastActiveTs,
            pricingMatched = pricingMatched,
            costLowerBound = costLowerBound
        )
    }

    internal class ModelBucketAccumulator(identity: ResolvedModelIdentity) {
        val groupingKey: String = identity.groupingKey
        val displayName: String = identity.displayName
        var identityStatus: ModelIdentityStatus = identity.status
        var canonicalModelId: String? = identity.canonicalModelId
        val registeredPricingIds = identity.pricingModelIds.toMutableSet()
        val variantMap = mutableMapOf<String?, ModelVariantBucketAccumulator>()
        var input: Long = 0L
        var output: Long = 0L
        var cacheRead: Long = 0L
        var cacheWrite: Long = 0L
        var reasoning: Long = 0L
        var unattributed: Long = 0L
        var calls: Long = 0L
        var costUsd: Double = 0.0
        var savingsUsd: Double = 0.0
        var longContextInput: Long = 0L
        var longContextOutput: Long = 0L
        var longContextCacheRead: Long = 0L
        var longContextCacheWrite: Long = 0L
        var longContextReasoning: Long = 0L
        var longContextUnattributed: Long = 0L
        var longContextCalls: Long = 0L
        var missingInputCalls: Long = 0L
        var missingOutputCalls: Long = 0L
        var missingCacheCalls: Long = 0L
        var missingCacheWriteCalls: Long = 0L
        var missingReasoningCalls: Long = 0L
        var hasPricingResolution: Boolean = false
        var pricingSource: PricingSource = PricingSource.UNMATCHED
        var pricingMatched: Boolean = true
        var pricingConfidence: PricingConfidence = PricingConfidence.HIGH
        var costLowerBound: Boolean = false
        var longContextPricingApplied: Boolean = false

        fun add(
            input: Long,
            output: Long,
            cacheRead: Long,
            cacheWrite: Long,
            reasoning: Long,
            unattributed: Long,
            identity: ResolvedModelIdentity,
            missingUsageFields: List<String>,
            costResult: CostCalculationResult,
            isLongContext: Boolean
        ) {
            this.input += input
            this.output += output
            this.cacheRead += cacheRead
            this.cacheWrite += cacheWrite
            this.reasoning += reasoning
            this.unattributed += unattributed
            calls += 1
            costUsd += costResult.costUsd
            savingsUsd += costResult.savingsUsd
            if (!hasPricingResolution) {
                pricingSource = costResult.pricingSource
                pricingMatched = costResult.pricingMatched
                pricingConfidence = costResult.pricingConfidence
                hasPricingResolution = true
            } else {
                pricingMatched = pricingMatched && costResult.pricingMatched
                if (pricingSource != costResult.pricingSource) {
                    pricingSource = PricingSource.MIXED
                    pricingConfidence = PricingConfidence.LOW
                }
                if (pricingConfidence != costResult.pricingConfidence) pricingConfidence = PricingConfidence.LOW
            }
            costLowerBound = costLowerBound || costResult.lowerBound
            longContextPricingApplied = longContextPricingApplied || costResult.usedLongContextPricing
            if (identityStatus != identity.status) identityStatus = ModelIdentityStatus.CONFLICT
            if (canonicalModelId == null) canonicalModelId = identity.canonicalModelId
            if (identity.status == ModelIdentityStatus.RESOLVED) {
                registeredPricingIds += identity.pricingModelIds
            }
            if ("input" in missingUsageFields) missingInputCalls += 1
            if ("output" in missingUsageFields) missingOutputCalls += 1
            if ("cache" in missingUsageFields) missingCacheCalls += 1
            if ("cacheWrite" in missingUsageFields) missingCacheWriteCalls += 1
            if ("reasoning" in missingUsageFields) missingReasoningCalls += 1
            if (isLongContext) {
                longContextInput += input
                longContextOutput += output
                longContextCacheRead += cacheRead
                longContextCacheWrite += cacheWrite
                longContextReasoning += reasoning
                longContextUnattributed += unattributed
                longContextCalls += 1
            }
            variantMap.getOrPut(identity.variantId) {
                ModelVariantBucketAccumulator(identity)
            }.add(
                input = input,
                output = output,
                cacheRead = cacheRead,
                cacheWrite = cacheWrite,
                reasoning = reasoning,
                unattributed = unattributed,
                identity = identity,
                costResult = costResult
            )
        }

        fun toModelBucket(): ModelUsageBucket = ModelUsageBucket(
            groupingKey = groupingKey,
            displayName = displayName,
            identityStatus = identityStatus,
            canonicalModelId = canonicalModelId,
            registeredPricingIds = registeredPricingIds.toList(),
            variantBuckets = variantMap.values
                .map { it.toVariantBucket() }
                .sortedByDescending { it.totalTokens },
            input = input,
            output = output,
            cacheRead = cacheRead,
            cacheWrite = cacheWrite,
            reasoning = reasoning,
            unattributed = unattributed,
            calls = calls,
            costUsd = costUsd,
            savingsUsd = savingsUsd,
            missingUsage = if (
                missingInputCalls + missingOutputCalls + missingCacheCalls +
                missingCacheWriteCalls + missingReasoningCalls > 0
            ) {
                MissingUsageCounts(
                    input = missingInputCalls,
                    output = missingOutputCalls,
                    cache = missingCacheCalls,
                    cacheWrite = missingCacheWriteCalls,
                    reasoning = missingReasoningCalls
                )
            } else null,
            longContext = if (longContextCalls > 0) LongContextUsageBucket(
                input = longContextInput,
                output = longContextOutput,
                cacheRead = longContextCacheRead,
                cacheWrite = longContextCacheWrite,
                reasoning = longContextReasoning,
                unattributed = longContextUnattributed,
                calls = longContextCalls
            ) else null,
            pricingSource = pricingSource.id,
            pricingMatched = pricingMatched,
            pricingConfidence = pricingConfidence.name.lowercase(),
            costLowerBound = costLowerBound,
            longContextPricingApplied = longContextPricingApplied
        )
    }

    internal class ModelVariantBucketAccumulator(identity: ResolvedModelIdentity) {
        val variantId: String? = identity.variantId
        val displayName: String = identity.displayName
        var identityStatus: ModelIdentityStatus = identity.status
        var input: Long = 0L
        var output: Long = 0L
        var cacheRead: Long = 0L
        var cacheWrite: Long = 0L
        var reasoning: Long = 0L
        var unattributed: Long = 0L
        var calls: Long = 0L
        var costUsd: Double = 0.0
        var savingsUsd: Double = 0.0
        var pricingMatched: Boolean = true
        var costLowerBound: Boolean = false
        var hasPricingResolution: Boolean = false

        fun add(
            input: Long,
            output: Long,
            cacheRead: Long,
            cacheWrite: Long,
            reasoning: Long,
            unattributed: Long,
            identity: ResolvedModelIdentity,
            costResult: CostCalculationResult
        ) {
            this.input += input
            this.output += output
            this.cacheRead += cacheRead
            this.cacheWrite += cacheWrite
            this.reasoning += reasoning
            this.unattributed += unattributed
            calls += 1
            costUsd += costResult.costUsd
            savingsUsd += costResult.savingsUsd
            pricingMatched = if (hasPricingResolution) {
                pricingMatched && costResult.pricingMatched
            } else {
                costResult.pricingMatched
            }
            costLowerBound = costLowerBound || costResult.lowerBound
            hasPricingResolution = true
            if (identityStatus != identity.status) identityStatus = ModelIdentityStatus.CONFLICT
        }

        fun toVariantBucket(): ModelVariantUsageBucket = ModelVariantUsageBucket(
            variantKey = variantId.orEmpty(),
            variantId = variantId,
            displayName = displayName,
            identityStatus = identityStatus,
            input = input,
            output = output,
            cacheRead = cacheRead,
            cacheWrite = cacheWrite,
            reasoning = reasoning,
            unattributed = unattributed,
            calls = calls,
            costUsd = costUsd,
            savingsUsd = savingsUsd,
            pricingMatched = pricingMatched,
            costLowerBound = costLowerBound
        )
    }

    internal class SourceBucketAccumulator(val appSource: String, val displayName: String) {
        var input: Long = 0L
        var output: Long = 0L
        var cacheRead: Long = 0L
        var cacheWrite: Long = 0L
        var reasoning: Long = 0L
        var unattributed: Long = 0L
        var calls: Long = 0L
        var costUsd: Double = 0.0
        var pricingMatched: Boolean = true
        var costLowerBound: Boolean = false
        var hasPricingResolution: Boolean = false

        fun add(i: Long, o: Long, cr: Long, cw: Long, r: Long, u: Long, costResult: CostCalculationResult) {
            input += i
            output += o
            cacheRead += cr
            cacheWrite += cw
            reasoning += r
            unattributed += u
            calls += 1
            costUsd += costResult.costUsd
            pricingMatched = if (hasPricingResolution) {
                pricingMatched && costResult.pricingMatched
            } else {
                costResult.pricingMatched
            }
            costLowerBound = costLowerBound || costResult.lowerBound
            hasPricingResolution = true
        }

        fun toAppSourceBucket(): AppSourceUsageBucket = AppSourceUsageBucket(
            appSource = appSource,
            displayName = displayName,
            input = input,
            output = output,
            cacheRead = cacheRead,
            cacheWrite = cacheWrite,
            reasoning = reasoning,
            unattributed = unattributed,
            calls = calls,
            costUsd = costUsd,
            pricingMatched = pricingMatched,
            costLowerBound = costLowerBound
        )
    }

    internal class ModelAccumulatorCounter(
        val id: String,
        val displayName: String,
        var calls: Long = 0L,
        var tokens: Long = 0L
    )

