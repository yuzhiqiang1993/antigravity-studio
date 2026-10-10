package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.logging.AppLog
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger
import kotlin.math.roundToInt

/**
 * 负载均衡策略选择器。
 *
 * 核心机制：
 * 1. 平滑加权轮询 (SWRR)：基于账号配额紧迫度与 EWMA 健康评分动态计算权重，在健康的宿主主号与备用号间平滑分摊；
 * 2. 子代理穿透：子代理透明跟随父会话最近分配到的账号，避免复杂任务跨账号上下文漂移；
 * 3. 429 与 5xx 故障转移：遇故障时快速切换至健康池内的下一个账号。
 */
class RoundRobinAccountSelector(
    private val stickySessionSelector: StickySessionAccountSelector? = null,
    private val parentSessionQuery: ParentSessionQuery = ParentSessionQuery { null },
    private val telemetryTracker: AccountTelemetryTracker? = null
) : AccountSelector {
    override val strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.ROUND_ROBIN

    companion object {
        private const val LOG_TAG = "Proxy/RoundRobin"
    }

    internal val roundRobinCounter = AtomicInteger(0)
    private val currentWeights = ConcurrentHashMap<String, Int>()
    private val swrrLock = Any()

    /**
     * NGINX 经典平滑加权轮询 (Smooth Weighted Round-Robin, SWRR) 算法实现。
     *
     * ## 算法数学原理与并发互斥
     * 1. **状态流转**：
     *    - 设候选账号集为 $A$，每个账号配置有效权重为 $W_i$，全池权重总和为 $S = \sum W_i$；
     *    - 每次调度时，对每个候选账号的当前动态权重更新：$C_i \leftarrow C_i + W_i$；
     *    - 选出当前动态权重最大的账号 $k = \arg\max(C_i)$ 作为本次服务节点；
     *    - 被选中的节点削减总权重：$C_k \leftarrow C_k - S$。
     * 2. **并发锁 [swrrLock] 保障**：
     *    - 虽然 `currentWeights` 采用 [ConcurrentHashMap]，但整个「累加权重 -> 寻最大值 -> 扣减总权重」
     *      是一组复合原子事务，必须在 `synchronized(swrrLock)` 内部完成，防止并发请求导致权重状态错乱；
     * 3. **防内存泄漏清理机制**：
     *    - 当 `currentWeights` 尺寸超过当前候选集容量的 2 倍 + 16 时，自动触发 `retainAll` 清理已经退池的历史账号权重。
     *
     * @param candidates 当前健康候选账号列表
     * @param weights 各账号动态计算出的调度权重映射（综合紧迫度与健康评分）
     */
    internal fun smoothWeightedRoundRobin(
        candidates: List<AccountInfo>,
        weights: Map<String, Int>
    ): AccountInfo {
        if (candidates.size == 1) return candidates[0]

        synchronized(swrrLock) {
            val totalWeight = candidates.sumOf { weights[it.id] ?: 1 }
            var maxAccount: AccountInfo? = null
            var maxCurrentWeight = Int.MIN_VALUE

            for (candidate in candidates) {
                val effectiveW = weights[candidate.id] ?: 1
                val updatedCurrent = (currentWeights[candidate.id] ?: 0) + effectiveW
                currentWeights[candidate.id] = updatedCurrent
                if (updatedCurrent > maxCurrentWeight) {
                    maxCurrentWeight = updatedCurrent
                    maxAccount = candidate
                }
            }

            val selected = maxAccount ?: candidates[0]
            currentWeights[selected.id] = (currentWeights[selected.id] ?: 0) - totalWeight

            if (currentWeights.size > candidates.size * 2 + 16) {
                val candidateIds = candidates.map { it.id }.toSet()
                currentWeights.keys.retainAll(candidateIds)
            }

            return selected
        }
    }

    /**
     * 执行负载均衡账号挑选。
     *
     * ## 调度机制与会话跟随
     * 1. **子代理透明穿透跟随**：
     *    - 若当前请求属于子代理会话（`isSubagentSession`），透明跟随父会话此前绑定的账号，
     *      避免子代理与父代理在不同账号间上下文颠簸；子代理不独立推进轮询计数器。
     * 2. **动态加权打分**：
     *    - 基于 [AccountUtilityComparator] 与遥测健康分 [AccountTelemetryTracker]，
     *      对即将重置的急迫账号施加权重提升，平衡全池配额利用率与健康度。
     * 3. **主会话绑定记录**：
     *    - 调度完成后，将本次选中的账号记录进 [StickySessionAccountSelector]，供后续衍生子会话透明跟随。
     */
    override fun selectAccount(
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): AccountInfo? {
        val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
        val routingPool = AccountSelectionStrategyEngine.getHealthyRoutingPool(context, tracker, evaluator)

        val parentSessionId = context.parentSessionId ?: (if (!context.sessionId.isNullOrBlank()) {
            parentSessionQuery.resolveParentSessionId(context.sessionId)
        } else null)
        val effectiveSessionId = parentSessionId?.takeIf { it.isNotBlank() } ?: context.sessionId
        val isSubagentSession = !parentSessionId.isNullOrBlank()

        // 子代理跟随父会话最近使用的账号（不独立参与轮询）
        if (isSubagentSession && routingPool.isNotEmpty() && stickySessionSelector != null) {
            val parentKey = "$parentSessionId:${family ?: "default"}"
            val parentAccountId = stickySessionSelector.getBoundAccountId(parentKey)
            if (parentAccountId != null) {
                val parentAccount = routingPool.firstOrNull { it.id == parentAccountId }
                if (parentAccount != null) {
                    AppLog.d(LOG_TAG) { "负载均衡：子代理 ${context.sessionId} 跟随父会话 $parentSessionId 使用账号 ${parentAccount.email}" }
                    return parentAccount
                }
            }
        }

        if (routingPool.isNotEmpty()) {
            val utilityComparator = AccountUtilityComparator(
                quotas = context.quotas,
                family = family,
                modelId = context.modelId,
                quotaEvaluator = evaluator,
                thresholdPercent = context.config.effectiveCandidateMinPercent
            )
            val sortedPool = routingPool.sortedWith(utilityComparator)
            val candidateWeights = routingPool.associate { account ->
                val health = (telemetryTracker?.getHealthScore(account.id) ?: 1.0).coerceIn(0.01, 1.0)
                val diag = utilityComparator.diagnose(account)
                val isUrgent = diag.isWeeklyUrgent || (diag.isFiveHourUrgent && diag.fiveHourScore >= 35.0)
                val urgencyBoost = if (isUrgent) {
                    (1.0 + (diag.combinedScore / 80.0).coerceIn(0.0, 1.5))
                } else {
                    1.0
                }
                account.id to (urgencyBoost * health * 10.0).roundToInt().coerceAtLeast(1)
            }

            roundRobinCounter.incrementAndGet()
            val selected = smoothWeightedRoundRobin(routingPool, candidateWeights)
            // 记录主会话本次分配到的账号，供后续子代理跟随
            if (!effectiveSessionId.isNullOrBlank() && !isSubagentSession && stickySessionSelector != null) {
                stickySessionSelector.bindSession("$effectiveSessionId:${family ?: "default"}", selected.id)
            }
            return selected
        } else {
            return AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
        }
    }

    /**
     * 当选定账号发生 429 速率限制或不可逆 5xx 故障时，挑选下一个接力账号。
     *
     * ## 故障降级与解绑保证
     * 1. 立即清除故障账号在 [StickySessionAccountSelector] 中的映射，防止子会话继续向已死账号发送流量；
     * 2. 从健康池中剔除该故障账号，重新加权选出下一个节点；
     * 3. 选定后为当前会话重绑新账号。
     */
    override fun selectNextAfterFailure(
        failedAccountId: String,
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): AccountInfo? {
        val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
        val targetFamily = family ?: "default"
        // 清理失败账号在 stickySession 中的历史绑定（避免子代理继续跟随已故障账号）
        stickySessionSelector?.removeBindingsForAccount(failedAccountId)

        val routingPool = AccountSelectionStrategyEngine.getHealthyRoutingPool(context, tracker, evaluator)
            .filter { it.id != failedAccountId }

        val nextAccount = if (routingPool.isNotEmpty()) {
            val utilityComparator = AccountUtilityComparator(
                quotas = context.quotas,
                family = family,
                modelId = context.modelId,
                quotaEvaluator = evaluator,
                thresholdPercent = context.config.effectiveCandidateMinPercent
            )
            val sortedPool = routingPool.sortedWith(utilityComparator)
            val topDiag = utilityComparator.diagnose(sortedPool.first())
            val hasHighUrgency = topDiag.isWeeklyUrgent ||
                    (topDiag.isFiveHourUrgent && topDiag.fiveHourScore >= 20.0)

            val candidateWeights = routingPool.associate { account ->
                val health = (telemetryTracker?.getHealthScore(account.id) ?: 1.0).coerceIn(0.01, 1.0)
                val isTopUrgent = hasHighUrgency && account.id == sortedPool.first().id
                val baseMultiplier = if (isTopUrgent) 2.0 else 1.0
                account.id to (baseMultiplier * health * 10.0).roundToInt().coerceAtLeast(1)
            }
            roundRobinCounter.incrementAndGet()
            smoothWeightedRoundRobin(routingPool, candidateWeights)
        } else {
            AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator)
                .firstOrNull { it.id != failedAccountId }
                ?: AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
                    ?.takeIf { it.id != failedAccountId }
        }

        if (nextAccount != null && context.sessionId != null && stickySessionSelector != null) {
            val parentId429 = context.parentSessionId ?: parentSessionQuery.resolveParentSessionId(context.sessionId)
            val effectiveSid = parentId429 ?: context.sessionId
            stickySessionSelector.bindSession("$effectiveSid:$targetFamily", nextAccount.id)
        }
        return nextAccount
    }
}
