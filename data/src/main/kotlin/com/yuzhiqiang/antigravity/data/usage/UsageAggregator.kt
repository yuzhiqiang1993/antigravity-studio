package com.yuzhiqiang.antigravity.data.usage

import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry
import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import com.yuzhiqiang.antigravity.domain.service.ResolvedModelIdentity
import com.yuzhiqiang.antigravity.domain.model.usage.*
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

/**
 * 纯函数用量数据聚合器；输出字段语义与插件端 DeepUsageStats 保持一致。
 */
object UsageAggregator {

    var defaultIdentityRegistryProvider: () -> ModelIdentityRegistry = { ModelIdentityRegistry.empty() }

    /**
     * 聚合所有会话的 Token 数据并输出 DeepUsageStats
     */
    fun aggregate(
        conversations: List<ConversationUsageData>,
        pricingService: PricingCatalogService,
        timeRange: UsageTimeRange = UsageTimeRange.CALENDAR_TODAY,
        customDateRange: CustomDateRange? = null,
        selectedSources: Set<String> = setOf("all"),
        selectedModel: String? = null,
        zoneId: ZoneId = ZoneId.systemDefault(),
        nowInstant: Instant = Instant.ofEpochMilli(System.currentTimeMillis()),
        cnyRate: Double = 7.25,
        identityRegistry: ModelIdentityRegistry = defaultIdentityRegistryProvider(),
        isCancelled: (() -> Boolean)? = null
    ): DeepUsageStats {
        val nowMillis = nowInstant.toEpochMilli()

        val timeBounds = UsageTimeUtils.resolveTimeBounds(timeRange, nowInstant, zoneId, customDateRange)
        val fromMillis = timeBounds.from?.toEpochMilli()
        val toExclusiveMillis = timeBounds.toExclusive?.toEpochMilli()

        val identityCache = HashMap<ModelObservation, ResolvedModelIdentity>()
        val pricingCache = HashMap<ModelObservation, PricingResolution>()
        val normalizedSelectedSources = selectedSources.mapTo(mutableSetOf(), ::normalizeSource)
        val allowAllSources = normalizedSelectedSources.isEmpty() || normalizedSelectedSources.contains("all")
        val isModelFilterActive = !selectedModel.isNullOrBlank() && selectedModel != "all"

        var totalInput = 0L
        var totalOutput = 0L
        var totalCacheRead = 0L
        var totalCacheWrite = 0L
        var totalReasoning = 0L
        var totalUnattributed = 0L
        var totalCalls = 0L
        var totalCost = 0.0
        var totalSavings = 0.0
        var totalCostLowerBound = false

        val conversationIdSet = mutableSetOf<String>()
        val activeDatesSet = mutableSetOf<String>()

        val dailyMap = mutableMapOf<String, DailyBucketAccumulator>()
        val hourlyMap = (0..23).associateWith { HourlyBucketAccumulator(it) }.toMutableMap()
        val monthlyMap = mutableMapOf<String, MonthlyBucketAccumulator>()
        val modelMap = mutableMapOf<String, ModelBucketAccumulator>()
        val sourceMap = mutableMapOf<String, SourceBucketAccumulator>()
        val convoMap = mutableMapOf<String, ConversationBucketAccumulator>()
        val scopedModelCounts = mutableMapOf<String, ModelAccumulatorCounter>()

        // 今日统计始终按本地日 [00:00, now) 聚合，不随当前时间范围变化。
        val todayDate = nowInstant.atZone(zoneId).toLocalDate()
        val todayStart = todayDate.atStartOfDay(zoneId).toInstant()
        val todayStartMillis = todayStart.toEpochMilli()
        var todayInput = 0L
        var todayOutput = 0L
        var todayCacheRead = 0L
        var todayCacheWrite = 0L
        var todayReasoning = 0L
        var todayUnattributed = 0L
        var todayCalls = 0L
        var todayCost = 0.0
        var todaySavings = 0.0
        var todayPricingMatched = true
        var todayCostLowerBound = false
        val todayConversationKeys = mutableSetOf<String>()
        val todayModelKeys = mutableSetOf<String>()

        for ((convoIdx, convo) in conversations.withIndex()) {
            if (convoIdx % 30 == 0 && isCancelled?.invoke() == true) {
                return DeepUsageStats()
            }
            val appSource = normalizeSource(convo.appSource)
            if (!allowAllSources && !normalizedSelectedSources.contains(appSource)) continue

            val conversationKey = "$appSource:${convo.conversationId}"
            var convoHasMatchedEntry = false

            for (entry in convo.entries) {
                val entrySource = normalizeSource(entry.appSource.ifBlank { appSource })
                if (!allowAllSources && !normalizedSelectedSources.contains(entrySource)) continue
                if (entry.totalTokens <= 0L) continue

                val identity = identityCache.getOrPut(entry.modelObservation) {
                    identityRegistry.resolve(entry.modelObservation)
                }
                val modelGroupingKey = identity.groupingKey

                val entryMillis = entry.epochMillis
                val isTimestampValid = entryMillis > 0L
                val outsideFilter = !timeBounds.valid ||
                        (fromMillis != null && (!isTimestampValid || entryMillis < fromMillis)) ||
                        (toExclusiveMillis != null && (!isTimestampValid || entryMillis >= toExclusiveMillis))

                val input = entry.input.coerceAtLeast(0L)
                val output = entry.output.coerceAtLeast(0L)
                val cacheRead = entry.cacheRead.coerceAtLeast(0L)
                val cacheWrite = entry.cacheWrite.coerceAtLeast(0L)
                val reasoning = entry.reasoning.coerceAtLeast(0L)
                val unattributed = entry.unattributed.coerceAtLeast(0L)
                val pricing = pricingCache.getOrPut(entry.modelObservation) {
                    pricingService.resolveModelPricing(entry.modelObservation, identityRegistry)
                }
                val costResult = if (pricing.matched) {
                    pricingService.calculateCostAndSavings(
                        input = input,
                        output = output,
                        cacheRead = cacheRead,
                        cacheWrite = cacheWrite,
                        reasoning = reasoning,
                        canonicalModelId = identity.canonicalModelId,
                        registeredPricingIds = identity.pricingModelIds,
                        missingUsageFields = entry.missingUsageFields,
                        unattributed = unattributed,
                        pricing = pricing
                    )
                } else {
                    unpricedCostResult(entry.missingUsageFields, unattributed)
                }

                if (isTimestampValid && entryMillis >= todayStartMillis && entryMillis < nowMillis) {
                    todayInput += input
                    todayOutput += output
                    todayCacheRead += cacheRead
                    todayCacheWrite += cacheWrite
                    todayReasoning += reasoning
                    todayUnattributed += unattributed
                    todayCalls += 1
                    todayCost += costResult.costUsd
                    todaySavings += costResult.savingsUsd
                    todayPricingMatched = todayPricingMatched && costResult.pricingMatched
                    todayCostLowerBound = todayCostLowerBound || costResult.lowerBound
                    todayConversationKeys += conversationKey
                    todayModelKeys += identity.groupingKey
                }

                // 单次派生时区与日期，供月度/每日聚合共享
                val zonedDateTime = if (isTimestampValid) Instant.ofEpochMilli(entryMillis).atZone(zoneId) else null
                val localDate = zonedDateTime?.toLocalDate()
                val dateStr = localDate?.toString()

                // 月度账单与插件一致：只要时间戳有效，就不受当前日/周筛选影响。
                if (timeBounds.valid && dateStr != null) {
                    val ymStr = dateStr.substring(0, 7)
                    val monthlyAcc = monthlyMap.getOrPut(ymStr) {
                        MonthlyBucketAccumulator(ymStr, UsageTimeUtils.formatMonthLabel(ymStr))
                    }
                    monthlyAcc.add(input, output, cacheRead, cacheWrite, reasoning, unattributed, costResult)
                    monthlyAcc.addModel(
                        identity = identity,
                        input = input,
                        output = output,
                        cacheRead = cacheRead,
                        cacheWrite = cacheWrite,
                        reasoning = reasoning,
                        unattributed = unattributed,
                        costResult = costResult,
                        missingUsageFields = entry.missingUsageFields
                    )
                }

                if (outsideFilter) continue

                // 收集当前选定时间范围与来源范围内的模型筛选候选列表
                val modelDisplay = identity.displayName.ifBlank { identity.canonicalModelId ?: modelGroupingKey }
                val modelCounter = scopedModelCounts.getOrPut(modelGroupingKey) {
                    ModelAccumulatorCounter(modelGroupingKey, modelDisplay)
                }
                modelCounter.calls += 1
                modelCounter.tokens += entry.totalTokens

                // 若启用了指定模型筛选，排除不匹配的模型记录
                if (isModelFilterActive) {
                    val matches = modelGroupingKey == selectedModel ||
                            identity.canonicalModelId.equals(selectedModel, ignoreCase = true) ||
                            identity.displayName.equals(selectedModel, ignoreCase = true)
                    if (!matches) continue
                }

                convoHasMatchedEntry = true

                totalInput += input
                totalOutput += output
                totalCacheRead += cacheRead
                totalCacheWrite += cacheWrite
                totalReasoning += reasoning
                totalUnattributed += unattributed
                totalCalls += 1
                totalCost += costResult.costUsd
                totalSavings += costResult.savingsUsd
                totalCostLowerBound = totalCostLowerBound || costResult.lowerBound

                if (dateStr != null) {
                    activeDatesSet.add(dateStr)

                    val dailyAcc = dailyMap.getOrPut(dateStr) { DailyBucketAccumulator(dateStr) }
                    dailyAcc.add(
                        input,
                        output,
                        cacheRead,
                        cacheWrite,
                        reasoning,
                        unattributed,
                        costResult
                    )

                    hourlyMap[zonedDateTime.hour]?.add(
                        input,
                        output,
                        cacheRead,
                        cacheWrite,
                        reasoning,
                        unattributed,
                        costResult
                    )
                }

                // 一级按 registry 的稳定 groupingKey 聚合，二级在桶内按 variantId 聚合。
                val modelKey = identity.groupingKey
                val modelAcc = modelMap.getOrPut(modelKey) {
                    ModelBucketAccumulator(identity)
                }
                modelAcc.add(
                    input = input,
                    output = output,
                    cacheRead = cacheRead,
                    cacheWrite = cacheWrite,
                    reasoning = reasoning,
                    unattributed = unattributed,
                    identity = identity,
                    missingUsageFields = entry.missingUsageFields,
                    costResult = costResult,
                    isLongContext = costResult.usedLongContextPricing
                )

                val srcDisplayName = formatAppSourceDisplayName(entrySource)
                val srcAcc = sourceMap.getOrPut(entrySource) { SourceBucketAccumulator(entrySource, srcDisplayName) }
                srcAcc.add(input, output, cacheRead, cacheWrite, reasoning, unattributed, costResult)

                val convoAcc = convoMap.getOrPut(conversationKey) {
                    ConversationBucketAccumulator(
                        convo.conversationId,
                        convo.title.ifBlank { "会话 ${convo.conversationId.take(8)}" },
                        appSource
                    )
                }
                convoAcc.add(
                    input,
                    output,
                    cacheRead,
                    cacheWrite,
                    reasoning,
                    unattributed,
                    costResult,
                    entry.timestamp
                )
            }

            if (convoHasMatchedEntry) conversationIdSet.add(conversationKey)
        }

        // 仅对合法范围补齐连续日期；无效自定义范围不能退化为全量统计。
        val resolvedFromDate = if (timeBounds.valid) {
            timeBounds.from?.atZone(zoneId)?.toLocalDate()
                ?: (dailyMap.keys.minOrNull()?.let { UsageTimeUtils.parseIsoLocalDate(it) })
        } else {
            null
        }
        val candidateToDate = if (timeBounds.valid) {
            timeBounds.toExclusive?.let { endExclusive ->
                val displayInstant = if (timeBounds.from != null && !timeBounds.from.isBefore(endExclusive)) {
                    timeBounds.from
                } else {
                    endExclusive.minusNanos(1)
                }
                displayInstant.atZone(zoneId).toLocalDate()
            } ?: (dailyMap.keys.maxOrNull()?.let { UsageTimeUtils.parseIsoLocalDate(it) })
        } else {
            null
        }
        val resolvedToDate = when {
            resolvedFromDate == null -> candidateToDate
            candidateToDate == null -> null
            candidateToDate.isBefore(resolvedFromDate) -> resolvedFromDate
            else -> candidateToDate
        }

        if (resolvedFromDate != null && resolvedToDate != null && !resolvedFromDate.isAfter(resolvedToDate)) {
            var curr: LocalDate = resolvedFromDate
            while (!curr.isAfter(resolvedToDate)) {
                val dStr = curr.toString()
                if (!dailyMap.containsKey(dStr)) dailyMap[dStr] = DailyBucketAccumulator(dStr)
                curr = curr.plusDays(1)
            }
        }

        UsageTimeUtils.fillMissingMonthlyBuckets(monthlyMap)

        val sortedDaily = dailyMap.values
            .map { it.toDailyBucket() }
            .sortedBy { it.date }

        val sortedHourly = hourlyMap.values
            .map { it.toHourlyBucket() }
            .sortedBy { it.hour }

        val sortedMonthly = monthlyMap.values
            .map { it.toMonthlyBucket() }
            .sortedByDescending { it.yearMonth }

        val sortedModels = modelMap.values
            .map { it.toModelBucket() }
            .sortedByDescending { it.totalTokens }

        val sortedSources = sourceMap.values
            .map { it.toAppSourceBucket() }
            .sortedWith(compareByDescending<AppSourceUsageBucket> { it.costUsd }.thenByDescending { it.totalTokens })

        val topAccumulators = if (convoMap.size <= 30) {
            convoMap.values.sortedByDescending { it.totalTokens }
        } else {
            val minHeap = java.util.PriorityQueue<ConversationBucketAccumulator>(30, compareBy { it.totalTokens })
            for (acc in convoMap.values) {
                if (minHeap.size < 30) {
                    minHeap.offer(acc)
                } else if (acc.totalTokens > minHeap.peek().totalTokens) {
                    minHeap.poll()
                    minHeap.offer(acc)
                }
            }
            minHeap.sortedByDescending { it.totalTokens }
        }
        val sortedTopConvos = topAccumulators.map { it.toConversationBucket() }

        val modelOptions = scopedModelCounts.values
            .sortedByDescending { it.tokens }
            .map {
                ModelFilterOption(
                    id = it.id,
                    displayName = it.displayName,
                    callCount = it.calls,
                    totalTokens = it.tokens
                )
            }

        return DeepUsageStats(
            totalInput = totalInput,
            totalOutput = totalOutput,
            totalCacheRead = totalCacheRead,
            totalCacheWrite = totalCacheWrite,
            totalReasoning = totalReasoning,
            totalUnattributed = totalUnattributed,
            totalCalls = totalCalls,
            totalConversations = conversationIdSet.size.toLong(),
            daysActive = activeDatesSet.size,
            estimatedCostUsd = totalCost,
            estimatedSavingsUsd = totalSavings,
            costLowerBound = totalCostLowerBound,
            cnyRate = cnyRate,
            todayDate = todayDate.toString(),
            todayInput = todayInput,
            todayOutput = todayOutput,
            todayCacheRead = todayCacheRead,
            todayCacheWrite = todayCacheWrite,
            todayReasoning = todayReasoning,
            todayUnattributed = todayUnattributed,
            todayCalls = todayCalls,
            todayConversations = todayConversationKeys.size.toLong(),
            todayActiveModels = todayModelKeys.size.toLong(),
            todayCostUsd = todayCost,
            todaySavingsUsd = todaySavings,
            todayPricingMatched = todayPricingMatched,
            todayCostLowerBound = todayCostLowerBound,
            dateRangeFrom = resolvedFromDate?.toString().orEmpty(),
            dateRangeTo = resolvedToDate?.toString().orEmpty(),
            dailyBuckets = sortedDaily,
            hourlyBuckets = sortedHourly,
            monthlyBuckets = sortedMonthly,
            modelBuckets = sortedModels,
            sourceBuckets = sortedSources,
            topConversations = sortedTopConvos,
            availableModels = modelOptions,
            timeRange = timeRange,
            generatedAt = nowMillis
        )
    }


    private fun unpricedCostResult(
        missingUsageFields: Collection<String>,
        unattributed: Long
    ): CostCalculationResult = CostCalculationResult(
        costUsd = 0.0,
        savingsUsd = 0.0,
        lowerBound = missingUsageFields.isNotEmpty() || unattributed > 0L
    )


    private fun normalizeSource(source: String): String = when (source.trim().lowercase()) {
        "app" -> "standalone"
        "ide", "standalone", "cli", "vscode" -> source.trim().lowercase()
        else -> source.trim().lowercase().ifBlank { "ide" }
    }

    private fun formatAppSourceDisplayName(source: String): String {
        return when (source.lowercase()) {
            "ide" -> "Antigravity IDE"
            "standalone", "app" -> "Antigravity 2.0"
            "cli" -> "Antigravity CLI"
            "vscode" -> "VS Code"
            else -> source
        }
    }


}
