package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.AccountUtilityComparator
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.concurrent.ConcurrentHashMap

/**
 * 重置优先策略选择器 (配额防浪费，谁快重置谁先跑)。
 *
 * 核心机制：
 * 1. 登录账号仅作入口；
 * 2. 系统实时监测全池账号的重置倒计时，始终优先调用最快重置清零的账号；
 * 3. 过滤掉 429 冷却中、以及额度低于门槛的账号；
 * 4. 统一按周重置时间紧迫度与可用配额通过 AccountUtilityComparator 打分排序；
 * 5. 抢先榨干临期额度，始终调度当前最急迫快过期的账号 (Top 1)；
 * 6. 若被选中的账号与宿主登录号不同，记录代跑映射并触发 AccountRelayEvent(reason = RelayReason.Custom("重置优先消耗"))。
 */
class ResetFirstAccountSelector(
    private val onRelayEvent: ((AccountRelayEvent) -> Unit)? = null,
    private val onStateChanged: (() -> Unit)? = null
) : AccountSelector {
    override val strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.RESET_FIRST

    companion object {
        private const val LOG_TAG = "Proxy/ResetFirst"
    }

    private val hostServingAccountsByFamily = ConcurrentHashMap<String, String>()
    private val servingLock = Any()

    private val _hostServingAccounts = MutableStateFlow<Map<String, String>>(emptyMap())
    val hostServingAccounts: StateFlow<Map<String, String>> = _hostServingAccounts.asStateFlow()

    private val _allServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
    val allServingAccountIds: StateFlow<Set<String>> = _allServingAccountIds.asStateFlow()

    private val _activeRelayAssignments = MutableStateFlow<List<RelayServingAssignment>>(emptyList())
    val activeRelayAssignments: StateFlow<List<RelayServingAssignment>> = _activeRelayAssignments.asStateFlow()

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
        val assignments = mutableListOf<RelayServingAssignment>()
        for ((key, servingId) in hostServingAccountsByFamily) {
            val hostId = key.substringBefore(":")
            val family = key.substringAfter(":", "default")
            map[hostId] = servingId
            servingSet.add(servingId)
            assignments.add(
                RelayServingAssignment(
                    hostAccountId = hostId,
                    servingAccountId = servingId,
                    family = family
                )
            )
        }
        _hostServingAccounts.value = map
        _allServingAccountIds.value = servingSet
        _activeRelayAssignments.value = assignments
        onStateChanged?.invoke()
    }

    fun resetToHostActive(hostId: String) = synchronized(servingLock) {
        val keysToRemove = hostServingAccountsByFamily.keys.filter { it.startsWith("$hostId:") }
        for (k in keysToRemove) {
            hostServingAccountsByFamily.remove(k)
        }
        syncHostServingAccountsState()
    }

    fun clear() = synchronized(servingLock) {
        hostServingAccountsByFamily.clear()
        _hostServingAccounts.value = emptyMap()
        _allServingAccountIds.value = emptySet()
        _activeRelayAssignments.value = emptyList()
        onStateChanged?.invoke()
    }

    fun checkAndRebalance(
        quotas: Map<String, AccountQuotaSnapshot>,
        allAccounts: List<AccountInfo>,
        tracker: AccountCooldownTracker,
        effectiveCooldownMs: Long,
        thresholdPercent: Int,
        thresholdFraction: Double = thresholdPercent / 100.0,
        excludedAccountIds: Set<String> = emptySet(),
        evaluator: AccountQuotaEvaluator = AccountQuotaEvaluator(),
        activeHostAccounts: List<AccountInfo> = emptyList()
    ) {
        val targets = mutableListOf<Pair<AccountInfo, String?>>()
        val currentEntries = synchronized(servingLock) { hostServingAccountsByFamily.entries.toList() }
        val visitedKeys = mutableSetOf<String>()

        for (entry in currentEntries) {
            val hostKey = entry.key
            val hostId = hostKey.substringBefore(":")
            val targetFamily = hostKey.substringAfter(":", "default")
            val familyArg = if (targetFamily == "default") null else targetFamily
            val hostAccount = allAccounts.firstOrNull { it.id == hostId }
            if (hostAccount == null) {
                setHostServingAccount(hostId, null, familyArg)
                continue
            }
            targets.add(hostAccount to familyArg)
            visitedKeys.add("$hostId:${familyArg ?: "default"}")
        }

        for (hostAccount in activeHostAccounts) {
            val defaultKey = "${hostAccount.id}:gemini"
            if (!visitedKeys.contains(defaultKey) && !visitedKeys.contains("${hostAccount.id}:default")) {
                targets.add(hostAccount to "gemini")
            }
        }

        for ((hostAccount, familyArg) in targets) {
            val hostId = hostAccount.id
            val servingId = getHostServingAccount(hostId, familyArg)

            val mockContext = AccountSelectionContext(
                allAccounts = allAccounts,
                effectiveHost = hostAccount,
                config = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.RESET_FIRST,
                    candidateMinPercent = thresholdPercent,
                    excludedAccountIds = excludedAccountIds.toList()
                ),
                quotas = quotas,
                modelId = familyArg ?: "gemini-2.5-pro",
                sessionId = null,
                effectiveCooldownMs = effectiveCooldownMs
            )

            val optimal = selectAccount(mockContext, tracker, evaluator)
            if (optimal != null) {
                if (optimal.id != servingId) {
                    setHostServingAccount(hostId, if (optimal.id == hostId) null else optimal.id, familyArg)
                    AppLog.i(LOG_TAG) {
                        "重置优先动态重平衡: 宿主 ${hostAccount.email} 针对模型族 [${familyArg ?: "默认"}] 调度目标调整为 -> ${optimal.email}"
                    }
                }
            } else if (servingId != null) {
                setHostServingAccount(hostId, null, familyArg)
            }
        }
    }

    fun rankResetCandidates(
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): List<AccountInfo> {
        val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
        val threshold = context.config.effectiveCandidateMinPercent
        val excludedIds = context.config.excludedAccountIds.toSet()

        val eligibleAccounts = context.allAccounts.filter { it.id !in excludedIds }
        val nonCooling = eligibleAccounts.filter { acc ->
            !tracker.isAccountRateLimited(acc.id, family, context.effectiveCooldownMs)
        }
        val available = nonCooling.filter { acc ->
            evaluator.hasFiveHourQuotaRemaining(
                quotas = context.quotas,
                accountId = acc.id,
                family = family,
                modelId = context.modelId,
                isRateLimited = false
            )
        }
        val candidatePool = if (available.isNotEmpty()) available else nonCooling

        val resetComparator = Comparator<AccountInfo> { a, b ->
            val snapA = context.quotas[a.id]
            val snapB = context.quotas[b.id]
            val weeklyA = (if (family != null) snapA?.weeklyQuotaForFamily(family) else null) ?: snapA?.weeklyQuotas()?.firstOrNull()
            val weeklyB = (if (family != null) snapB?.weeklyQuotaForFamily(family) else null) ?: snapB?.weeklyQuotas()?.firstOrNull()
            val resetSecA = weeklyA?.resetTimeEpochSeconds
            val resetSecB = weeklyB?.resetTimeEpochSeconds

            val exhaustedA = weeklyA?.isExhausted == true || (weeklyA?.percentage ?: 100) <= 0
            val exhaustedB = weeklyB?.isExhausted == true || (weeklyB?.percentage ?: 100) <= 0
            if (exhaustedA != exhaustedB) {
                return@Comparator if (exhaustedA) 1 else -1
            }

            if (resetSecA != null && resetSecB != null && resetSecA != resetSecB) {
                resetSecA.compareTo(resetSecB)
            } else if (resetSecA != null && resetSecB == null) {
                -1
            } else if (resetSecA == null && resetSecB != null) {
                1
            } else {
                val fiveHourA = (if (family != null) snapA?.fiveHourQuotasForFamily(family, context.modelId)?.firstOrNull() else null) ?: snapA?.primaryQuotas()?.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }
                val fiveHourB = (if (family != null) snapB?.fiveHourQuotasForFamily(family, context.modelId)?.firstOrNull() else null) ?: snapB?.primaryQuotas()?.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }
                val fiveResetA = fiveHourA?.resetTimeEpochSeconds
                val fiveResetB = fiveHourB?.resetTimeEpochSeconds
                if (fiveResetA != null && fiveResetB != null && fiveResetA != fiveResetB) {
                    fiveResetA.compareTo(fiveResetB)
                } else if (fiveResetA != null && fiveResetB == null) {
                    -1
                } else if (fiveResetA == null && fiveResetB != null) {
                    1
                } else {
                    val fracA = weeklyA?.remainingFraction ?: fiveHourA?.remainingFraction ?: 0.0
                    val fracB = weeklyB?.remainingFraction ?: fiveHourB?.remainingFraction ?: 0.0
                    val fracCmp = fracB.compareTo(fracA)
                    if (fracCmp != 0) fracCmp else a.id.compareTo(b.id)
                }
            }
        }

        return if (candidatePool.isNotEmpty()) {
            candidatePool.sortedWith(resetComparator)
        } else {
            eligibleAccounts.sortedWith(resetComparator)
        }
    }

    override fun selectAccount(
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): AccountInfo? {
        val effectiveHost = context.effectiveHost
        val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
        val ranked = rankResetCandidates(context, tracker, evaluator)

        val topAccount = ranked.firstOrNull()
            ?: AccountSelectionStrategyEngine.selectLastGaspFallbackAccount(context, tracker, evaluator)
            ?: return null

        if (effectiveHost != null) {
            val hostId = effectiveHost.id
            if (topAccount.id != hostId) {
                val previousServingId = getHostServingAccount(hostId, family)
                setHostServingAccount(hostId, topAccount.id, family)
                if (previousServingId != topAccount.id) {
                    val comparator = AccountUtilityComparator(
                        quotas = context.quotas,
                        family = family,
                        modelId = context.modelId,
                        quotaEvaluator = evaluator,
                        thresholdPercent = context.config.effectiveCandidateMinPercent
                    )
                    val topDiag = comparator.diagnose(topAccount)
                    AppLog.i(LOG_TAG) {
                        "重置优先调度: 全池最优临期账号 ${topAccount.email} (得分: ${topDiag.primaryScoreSummary()}) 接替宿主 ${effectiveHost.email}"
                    }
                    onRelayEvent?.invoke(
                        AccountRelayEvent(
                            fromAccount = effectiveHost,
                            toAccount = topAccount,
                            reason = RelayReason.Custom("重置优先消耗 (${topDiag.tier.shortLabel})"),
                            strategy = context.config.strategy
                        )
                    )
                }
            } else {
                setHostServingAccount(hostId, null, family)
            }
        }

        return topAccount
    }
}
