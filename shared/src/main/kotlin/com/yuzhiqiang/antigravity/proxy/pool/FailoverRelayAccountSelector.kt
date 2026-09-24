package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.concurrent.ConcurrentHashMap

/**
 * 智能接力策略选择器 (单号优先，耗尽最优接棒)。
 *
 * 核心机制：
 * 1. 平时直走主号：宿主原生主号额度健康且未 429 时，请求严格走主号；
 * 2. 故障与临期让渡：主号触底 (<=5% 或低于接力阈值) 或遭遇 429 时，挑选利益最大化备用号接棒；
 * 3. 权限避障：针对 Claude 模型，若主号非 AVAILABLE 而备用号有 AVAILABLE，优先挑选可用备用号；
 * 4. 回血退还：主账号配额恢复健康且冷却期已满后，自动切回主号原生服务。
 */
class FailoverRelayAccountSelector(
    private val onRelayEvent: ((AccountRelayEvent) -> Unit)? = null
) : AccountSelector {
    override val strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.FAILOVER_RELAY

    companion object {
        private const val LOG_TAG = "Proxy/FailoverRelay"
    }

    private val hostServingAccountsByFamily = ConcurrentHashMap<String, String>()
    private val servingLock = Any()

    private val _hostServingAccounts = MutableStateFlow<Map<String, String>>(emptyMap())
    val hostServingAccounts: StateFlow<Map<String, String>> = _hostServingAccounts.asStateFlow()

    fun getHostServingAccount(hostId: String, family: String? = null): String? = synchronized(servingLock) {
        val targetFamily = family ?: "default"
        return hostServingAccountsByFamily["$hostId:$targetFamily"]
    }

    fun setHostServingAccount(hostId: String, servingId: String?, family: String? = null) = synchronized(servingLock) {
        val targetFamily = family ?: "default"
        val key = "$hostId:$targetFamily"
        if (servingId == null || servingId == hostId) {
            hostServingAccountsByFamily.remove(key)
        } else {
            hostServingAccountsByFamily[key] = servingId
        }
        syncHostServingAccountsState()
    }

    private fun syncHostServingAccountsState() = synchronized(servingLock) {
        val map = mutableMapOf<String, String>()
        for ((key, servingId) in hostServingAccountsByFamily) {
            val hostId = key.substringBefore(":")
            map[hostId] = servingId
        }
        _hostServingAccounts.value = map
    }

    fun clear() = synchronized(servingLock) {
        hostServingAccountsByFamily.clear()
        _hostServingAccounts.value = emptyMap()
    }

    fun checkAndRestoreHostRelay(
        quotas: Map<String, AccountQuotaSnapshot>,
        allAccounts: List<AccountInfo>,
        tracker: AccountCooldownTracker,
        effectiveCooldownMs: Long,
        thresholdFraction: Double,
        thresholdPercent: Int,
        excludedAccountIds: Set<String> = emptySet()
    ) {
        val currentEntries = synchronized(servingLock) { hostServingAccountsByFamily.entries.toList() }
        for (entry in currentEntries) {
            val hostKey = entry.key
            val hostId = hostKey.substringBefore(":")
            val targetFamily = hostKey.substringAfter(":", "default")
            val hostAccount = allAccounts.firstOrNull { it.id == hostId } ?: continue

            // 若宿主已被排除在池外，坚决不解除接力
            if (excludedAccountIds.contains(hostId)) continue

            // 若该宿主仍在 429 冷却期或限流耗尽记录中，坚决不解除接力
            if (tracker.isAccountRateLimited(hostId, targetFamily, effectiveCooldownMs)) continue

            val snapshot = quotas[hostId]
            if (snapshot == null || snapshot.isError || snapshot.isForbidden) continue

            val checkQuotas = if (targetFamily != "default") {
                snapshot.relevantQuotasForFamily(targetFamily, null)
            } else {
                snapshot.relayCheckQuotas()
            }
            val isHealthy = checkQuotas.isNotEmpty() && checkQuotas.all {
                !it.isExhausted && it.remainingFraction > thresholdFraction && it.percentage > thresholdPercent
            }

            if (isHealthy) {
                val familyArg = if (targetFamily == "default") null else targetFamily
                setHostServingAccount(hostId, null, familyArg)
                AppLog.i(LOG_TAG) { "宿主主账号 ${hostAccount.email} 配额已恢复健康 (余量高于阈值)，自动解除接力代跑，接力状态调整为待命中" }
            }
        }
    }

    override fun selectAccount(
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): AccountInfo? {
        val effectiveHost = context.effectiveHost
        val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
        val allAccounts = context.allAccounts

        if (effectiveHost == null) {
            val candidates = AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator)
            return candidates.firstOrNull()
                ?: AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
        }

        val isHostExcluded = context.config.excludedAccountIds.contains(effectiveHost.id)
        val isRateLimited = tracker.isAccountRateLimited(effectiveHost.id, family, context.effectiveCooldownMs)
        val isHostBelowThreshold = isHostExcluded || evaluator.isAccountBelowThreshold(
            quotas = context.quotas,
            accountId = effectiveHost.id,
            thresholdPercent = context.config.preemptiveThresholdPercent,
            enablePreemptiveRelay = context.config.enablePreemptiveRelay,
            isRateLimited = isRateLimited,
            modelId = context.modelId
        )

        val prefersClaude = family == "claude"
        val hostClaudeAvailable = effectiveHost.claudeStatus == ClaudeStatus.AVAILABLE

        // 1. 如果请求是 Claude 模型，且主账号未标记为可用，优先使用标记为可用的健康备用账号
        if (prefersClaude && !hostClaudeAvailable) {
            val currentRelayId = getHostServingAccount(effectiveHost.id, family)
            if (currentRelayId != null && currentRelayId != effectiveHost.id) {
                val currentRelay = allAccounts.firstOrNull { it.id == currentRelayId }
                val isExcluded = context.config.excludedAccountIds.contains(currentRelayId)
                val currentRelayValid = currentRelay != null && !isExcluded &&
                        !evaluator.isAccountBelowThreshold(
                            quotas = context.quotas,
                            accountId = currentRelay.id,
                            thresholdPercent = context.config.preemptiveThresholdPercent,
                            enablePreemptiveRelay = context.config.enablePreemptiveRelay,
                            isRateLimited = tracker.isAccountRateLimited(currentRelay.id, family, context.effectiveCooldownMs),
                            modelId = context.modelId
                        ) &&
                        (currentRelay.claudeStatus == ClaudeStatus.AVAILABLE ||
                                (effectiveHost.claudeStatus != ClaudeStatus.AVAILABLE &&
                                        AccountUtilityComparator.Companion.run { currentRelay.claudeStatus.priorityRank() > effectiveHost.claudeStatus.priorityRank() }))
                if (currentRelayValid) {
                    return currentRelay
                }
            }

            val rankedBackups = AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator)
                .filter { it.id != currentRelayId }
            val bestCandidate = rankedBackups.firstOrNull()
            val shouldRelay = bestCandidate != null && (
                    bestCandidate.claudeStatus == ClaudeStatus.AVAILABLE ||
                            (effectiveHost.claudeStatus != ClaudeStatus.AVAILABLE &&
                                    AccountUtilityComparator.Companion.run { bestCandidate.claudeStatus.priorityRank() > effectiveHost.claudeStatus.priorityRank() })
                    )

            if (bestCandidate != null && shouldRelay) {
                setHostServingAccount(effectiveHost.id, bestCandidate.id, family)
                val reasonText = if (bestCandidate.claudeStatus == ClaudeStatus.AVAILABLE) {
                    "Claude 会话优先调度 (Claude 可用账号)"
                } else {
                    "Claude 会话避障调度 (宿主主号状态较差)"
                }
                AppLog.i(LOG_TAG) { "⚡️ Claude 会话调度：宿主主号 ${effectiveHost.email} (${effectiveHost.claudeStatus})，换由备用账号 ${bestCandidate.email} (${bestCandidate.claudeStatus}) 承载服务" }
                onRelayEvent?.invoke(
                    AccountRelayEvent(
                        fromAccount = effectiveHost,
                        toAccount = bestCandidate,
                        reason = reasonText,
                        strategy = context.config.strategy
                    )
                )
                return bestCandidate
            }

            if (!isHostBelowThreshold && effectiveHost.claudeStatus == ClaudeStatus.UNTESTED) {
                setHostServingAccount(effectiveHost.id, null, family)
                return effectiveHost
            }
        } else if (!isHostBelowThreshold) {
            // 当前宿主主账号针对该模型状态健康：恢复由主账号服务
            val currentRelayForFamily = getHostServingAccount(effectiveHost.id, family)
            if (currentRelayForFamily != null) {
                setHostServingAccount(effectiveHost.id, null, family)
                AppLog.i(LOG_TAG) { "宿主主账号 ${effectiveHost.email} 针对模型族 [${family ?: "默认"}] 状态健康，恢复由主账号服务" }
            }
            return effectiveHost
        }

        // 2. 当前宿主主账号额度低于临界阈值：接力账号生效接管
        val currentRelayId = getHostServingAccount(effectiveHost.id, family)
        if (currentRelayId != null && currentRelayId != effectiveHost.id) {
            val currentRelay = allAccounts.firstOrNull { it.id == currentRelayId }
            val isExcluded = context.config.excludedAccountIds.contains(currentRelayId)
            if (currentRelay != null && !isExcluded) {
                val relayRateLimited = tracker.isAccountRateLimited(currentRelay.id, family, context.effectiveCooldownMs)
                val relayBelowThreshold = evaluator.isAccountBelowThreshold(
                    quotas = context.quotas,
                    accountId = currentRelay.id,
                    thresholdPercent = context.config.preemptiveThresholdPercent,
                    enablePreemptiveRelay = context.config.enablePreemptiveRelay,
                    isRateLimited = relayRateLimited,
                    modelId = context.modelId
                )
                if (relayBelowThreshold) {
                    val rankedBackups = AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator)
                        .filter { it.id != currentRelay.id }
                    val next = rankedBackups.firstOrNull()
                    if (next != null && next.id != currentRelay.id) {
                        setHostServingAccount(effectiveHost.id, next.id, family)
                        val reason = evaluator.resolveRelayReason(
                            accountId = currentRelay.id,
                            family = family,
                            modelId = context.modelId,
                            isRateLimited = relayRateLimited,
                            quotas = context.quotas,
                            preemptiveThresholdPercent = context.config.preemptiveThresholdPercent,
                            accounts = allAccounts
                        )
                        onRelayEvent?.invoke(
                            AccountRelayEvent(
                                fromAccount = currentRelay,
                                toAccount = next,
                                reason = reason,
                                strategy = context.config.strategy
                            )
                        )
                        return next
                    }
                } else {
                    setHostServingAccount(effectiveHost.id, currentRelay.id, family)
                    return currentRelay
                }
            } else if (isExcluded) {
                setHostServingAccount(effectiveHost.id, null, family)
            }
        }

        // 首次为该宿主主账号针对当前模型挑选接力账号
        val rankedBackups = AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator)
        val candidate = rankedBackups.firstOrNull()
        if (candidate != null) {
            setHostServingAccount(effectiveHost.id, candidate.id, family)
            val reason = evaluator.resolveRelayReason(
                accountId = effectiveHost.id,
                family = family,
                modelId = context.modelId,
                isRateLimited = isRateLimited,
                quotas = context.quotas,
                preemptiveThresholdPercent = context.config.preemptiveThresholdPercent,
                accounts = allAccounts
            )
            val threshold = context.config.preemptiveThresholdPercent
            val lowQuota = context.quotas[effectiveHost.id]?.findBelowThresholdQuota(
                thresholdPercent = threshold,
                targetFamily = family,
                specificModelId = context.modelId
            )
            val detailMsg = if (lowQuota != null) {
                val windowName = if (lowQuota.window == QuotaWindow.WEEKLY) "周额度" else "5小时额度"
                " [${lowQuota.displayName ?: windowName} 剩余 ${lowQuota.percentage}%]"
            } else ""
            val modelMsg = if (context.modelId != null) " [模型: ${context.modelId}, 模型族: ${family ?: "未指定"}]" else ""
            AppLog.i(LOG_TAG) {
                "⚡️ 宿主主账号 ${effectiveHost.email}${if (context.clientSource != null) " [${context.clientSource}]" else ""}$modelMsg$detailMsg $reason，自动换由备用账号 ${candidate.email} 接力服务"
            }
            onRelayEvent?.invoke(
                AccountRelayEvent(
                    fromAccount = effectiveHost,
                    toAccount = candidate,
                    reason = reason,
                    strategy = context.config.strategy
                )
            )
            return candidate
        }

        // 池内无满足健康阈值的备用账号，触发保底榨干模式
        val fallback = AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
        if (fallback != null) {
            setHostServingAccount(effectiveHost.id, fallback.id, family)
            return fallback
        }

        setHostServingAccount(effectiveHost.id, null, family)
        return null
    }

    override fun selectNextAfterFailure(
        failedAccountId: String,
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): AccountInfo? {
        val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
        val ranked = AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator)
            .filter { it.id != failedAccountId }
        val nextAccount = ranked.firstOrNull()
            ?: AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
                ?.takeIf { it.id != failedAccountId }
        val effectiveHostId = context.effectiveHost?.id ?: failedAccountId

        if (nextAccount != null) {
            setHostServingAccount(effectiveHostId, nextAccount.id, family)
        } else {
            setHostServingAccount(effectiveHostId, null, family)
        }
        return nextAccount
    }
}
