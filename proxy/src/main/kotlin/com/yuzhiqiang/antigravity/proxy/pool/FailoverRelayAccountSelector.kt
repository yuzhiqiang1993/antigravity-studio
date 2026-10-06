package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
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
 * 2. 故障与临期代跑：主号触底 (<=5% 或低于接力阈值) 或遭遇 429 时，挑选最优备用号接棒；若备用号周额度即将清零，优先由其代跑；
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

    private val _allServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
    val allServingAccountIds: StateFlow<Set<String>> = _allServingAccountIds.asStateFlow()

    private val _activeRelayAssignments = MutableStateFlow<List<com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment>>(emptyList())
    val activeRelayAssignments: StateFlow<List<com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment>> = _activeRelayAssignments.asStateFlow()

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
        val servingSet = mutableSetOf<String>()
        val assignments = mutableListOf<com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment>()
        for ((key, servingId) in hostServingAccountsByFamily) {
            val hostId = key.substringBefore(":")
            val family = key.substringAfter(":", "default")
            map[hostId] = servingId
            servingSet.add(servingId)
            assignments.add(
                com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment(
                    hostAccountId = hostId,
                    servingAccountId = servingId,
                    family = family
                )
            )
        }
        _hostServingAccounts.value = map
        _allServingAccountIds.value = servingSet
        _activeRelayAssignments.value = assignments
    }

    fun clear() = synchronized(servingLock) {
        hostServingAccountsByFamily.clear()
        _hostServingAccounts.value = emptyMap()
        _allServingAccountIds.value = emptySet()
        _activeRelayAssignments.value = emptyList()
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
            val hostAccount = allAccounts.firstOrNull { it.id == hostId }
            if (hostAccount == null) {
                val familyArg = if (targetFamily == "default") null else targetFamily
                setHostServingAccount(hostId, null, familyArg)
                continue
            }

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

            val relayQuotas = snapshot.relayCheckQuotas()
            val isOverallHealthy = relayQuotas.isNotEmpty() && relayQuotas.all {
                !it.isExhausted && it.remainingFraction > thresholdFraction && it.percentage > thresholdPercent
            } && !tracker.isAccountRateLimited(hostId, null, effectiveCooldownMs)

            if (isHealthy || isOverallHealthy) {
                val servingId = entry.value
                val servingAccount = allAccounts.firstOrNull { it.id == servingId }
                if (servingAccount != null) {
                    val familyArg = if (targetFamily == "default") null else targetFamily
                    val comparator = AccountUtilityComparator(
                        quotas = quotas,
                        family = familyArg,
                        thresholdPercent = thresholdPercent
                    )
                    val servingDiag = comparator.diagnose(servingAccount)
                    val hostDiag = comparator.diagnose(hostAccount)
                    val isServingUrgentSprint = servingDiag.isWeeklyUrgent && (
                        !hostDiag.isWeeklyUrgent || servingDiag.combinedScore > hostDiag.combinedScore * 1.5
                    )
                    if (isServingUrgentSprint) {
                        // 当前代跑账号周额度处于临期紧急状态，暂缓打断，优先用完即将清零的周额度
                        continue
                    }
                }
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

        val threshold = context.config.effectiveCandidateMinPercent
        val isHostExcluded = context.config.excludedAccountIds.contains(effectiveHost.id)
        val isRateLimited = tracker.isAccountRateLimited(effectiveHost.id, family, context.effectiveCooldownMs)
        val isHostBelowThreshold = isHostExcluded || evaluator.isAccountBelowThreshold(
            quotas = context.quotas,
            accountId = effectiveHost.id,
            thresholdPercent = threshold,
            enablePreemptiveRelay = true,
            isRateLimited = isRateLimited,
            modelId = context.modelId
        )

        if (!isHostBelowThreshold) {
            val currentRelayId = getHostServingAccount(effectiveHost.id, family)
            if (currentRelayId != null && currentRelayId != effectiveHost.id) {
                val currentRelay = allAccounts.firstOrNull { it.id == currentRelayId }
                val isExcluded = context.config.excludedAccountIds.contains(currentRelayId)
                if (currentRelay != null && !isExcluded) {
                    val relayRateLimited = tracker.isAccountRateLimited(currentRelay.id, family, context.effectiveCooldownMs)
                    val relayBelowThreshold = evaluator.isAccountBelowThreshold(
                        quotas = context.quotas,
                        accountId = currentRelay.id,
                        thresholdPercent = threshold,
                        enablePreemptiveRelay = true,
                        isRateLimited = relayRateLimited,
                        modelId = context.modelId
                    )
                    // 若当前接力账号仍在临期冲刺中且未触底，保持其服务，避免强行打断冲刺
                    val comparator = AccountUtilityComparator(
                        quotas = context.quotas,
                        family = family,
                        modelId = context.modelId,
                        quotaEvaluator = evaluator,
                        thresholdPercent = threshold
                    )
                    val relayDiag = comparator.diagnose(currentRelay)
                    val hostDiag = comparator.diagnose(effectiveHost)
                    val isRelayUrgentSprint = !relayBelowThreshold &&
                            relayDiag.isWeeklyUrgent &&
                            (!hostDiag.isWeeklyUrgent || relayDiag.combinedScore > hostDiag.combinedScore * 1.5)

                    if (isRelayUrgentSprint) {
                        return currentRelay
                    }
                }
                // 代跑账号已不再处于紧急冲刺状态或已达门槛，恢复主号服务
                setHostServingAccount(effectiveHost.id, null, family)
                AppLog.i(LOG_TAG) { "宿主主账号 ${effectiveHost.email} 针对模型族 [${family ?: "默认"}] 状态健康，恢复由主账号服务" }
            } else {
                // 当前由主号服务：自适应检查备用账号中是否有急迫临期资源需要抢占消耗
                val rankedBackups = AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator)
                val topBackup = rankedBackups.firstOrNull()
                if (topBackup != null) {
                    val comparator = AccountUtilityComparator(
                        quotas = context.quotas,
                        family = family,
                        modelId = context.modelId,
                        quotaEvaluator = evaluator,
                        thresholdPercent = threshold
                    )
                    val topDiag = comparator.diagnose(topBackup)
                    val hostDiag = comparator.diagnose(effectiveHost)
                    // 核心原则：主号基石优先与周临期优先。只有当备用号面临周额度即将清零的真正浪费压力时，主号才临时由备用号代跑
                    val shouldYieldForUrgent = topDiag.isWeeklyUrgent && (
                        !hostDiag.isWeeklyUrgent || topDiag.combinedScore > hostDiag.combinedScore * 1.5
                    )

                    if (shouldYieldForUrgent) {
                        setHostServingAccount(effectiveHost.id, topBackup.id, family)
                        AppLog.i(LOG_TAG) {
                            "备用账号 ${topBackup.email} 周额度即将清零 (得分: ${topDiag.primaryScoreSummary()})，由备用号临期抢跑优先消耗，避免额度浪费"
                        }
                        onRelayEvent?.invoke(
                            AccountRelayEvent(
                                fromAccount = effectiveHost,
                                toAccount = topBackup,
                                reason = RelayReason.Custom("备用号临期抢跑 (${topDiag.tier.shortLabel})"),
                                strategy = context.config.strategy
                            )
                        )
                        return topBackup
                    }
                }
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
                    thresholdPercent = threshold,
                    enablePreemptiveRelay = true,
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
                            preemptiveThresholdPercent = threshold,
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
                preemptiveThresholdPercent = threshold,
                accounts = allAccounts
            )
            val lowQuota = context.quotas[effectiveHost.id]?.findBelowThresholdQuota(
                thresholdPercent = threshold,
                targetFamily = family,
                specificModelId = context.modelId
            )
            val detailMsg = if (lowQuota != null) {
                val windowName = if (lowQuota.window == QuotaWindow.WEEKLY) "周额度" else "5小时额度"
                " [${lowQuota.displayName} 剩余 ${lowQuota.percentage}%]"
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
