package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis
import com.yuzhiqiang.antigravity.logging.AppLog
import java.util.concurrent.atomic.AtomicInteger

/**
 * 负载均衡策略选择器。
 *
 * 核心机制：
 * 1. 全池轮换分摊：在健康的宿主主号与已勾选备用号间平滑轮询；
 * 2. 子代理穿透：子代理透明跟随父会话最近分配到的账号，避免复杂任务跨账号上下文漂移；
 * 3. 429 故障转移：遇限流时快速切换至健康池内的下一个账号。
 */
class RoundRobinAccountSelector(
    private val stickySessionSelector: StickySessionAccountSelector? = null,
    private val parentSessionQuery: ParentSessionQuery = ParentSessionQuery { null }
) : AccountSelector {
    override val strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.ROUND_ROBIN

    companion object {
        private const val LOG_TAG = "Proxy/RoundRobin"
    }

    internal val roundRobinCounter = AtomicInteger(0)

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
            val topDiag = utilityComparator.diagnose(sortedPool.first())
            val hasHighUrgency = topDiag.isWeeklyUrgent ||
                    (topDiag.isFiveHourUrgent && topDiag.fiveHourScore >= 20.0)

            // 若首位账号处于临期紧急冲刺状态，自适应为其赋予更高轮询分摊权重，兼顾并发平摊与临期抢占
            val dispatchPool = if (hasHighUrgency && sortedPool.size > 1) {
                listOf(sortedPool[0], sortedPool[0]) + sortedPool.drop(1)
            } else {
                routingPool
            }

            val idx = (roundRobinCounter.getAndIncrement() and Int.MAX_VALUE) % dispatchPool.size
            val selected = dispatchPool[idx]
            // 记录主会话本次分配到的账号，供后续子代理跟随
            if (!effectiveSessionId.isNullOrBlank() && !isSubagentSession && stickySessionSelector != null) {
                stickySessionSelector.bindSession("$effectiveSessionId:${family ?: "default"}", selected.id)
            }
            return selected
        } else {
            return AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
        }
    }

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

            val dispatchPool = if (hasHighUrgency && sortedPool.size > 1) {
                listOf(sortedPool[0], sortedPool[0]) + sortedPool.drop(1)
            } else {
                routingPool
            }
            val idx = (roundRobinCounter.getAndIncrement() and Int.MAX_VALUE) % dispatchPool.size
            dispatchPool[idx]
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
