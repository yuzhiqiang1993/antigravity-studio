package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.WeeklyResetPriority
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.concurrent.ConcurrentHashMap

/**
 * 重置优先策略选择器 (配额防浪费，谁快重置谁先跑)。
 *
 * 核心机制：
 * 1. 主号与备用号共同参加全池选举；
 * 2. 只保留周额度非零、周重置时间有效、5 小时余量达到阈值且未处于 429 冷却的账号；
 * 3. 合格账号按周重置时间排序，最早重置者优先；
 * 4. 没有合格账号时不放宽门槛；
 * 5. 若被选中的账号与宿主登录号不同，记录代跑映射并触发 AccountRelayEvent。
 */
class ResetFirstAccountSelector(
    private val onRelayEvent: ((AccountRelayEvent) -> Unit)? = null,
    private val onStateChanged: (() -> Unit)? = null
) : AccountSelector {
    override val strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.RESET_FIRST

    companion object {
        private const val LOG_TAG = "Proxy/ResetFirst"
    }

    /**
     * 宿主主号代跑映射表（Key 格式为 "hostId:family"，Value 为当前选举出的服务账号 ID）。
     * 并发读写由 [servingLock] 同步锁严格保护。
     */
    private val hostServingAccountsByFamily = ConcurrentHashMap<String, String>()
    private val servingLock = Any()

    private val _hostServingAccounts = MutableStateFlow<Map<String, String>>(emptyMap())
    /** 宿主主号 ID 到当前代跑服务账号 ID 的只读映射流。 */
    val hostServingAccounts: StateFlow<Map<String, String>> = _hostServingAccounts.asStateFlow()

    private val _allServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
    /** 当前正在承担代跑职责的所有服务账号 ID 集合。 */
    val allServingAccountIds: StateFlow<Set<String>> = _allServingAccountIds.asStateFlow()

    private val _activeRelayAssignments = MutableStateFlow<List<RelayServingAssignment>>(emptyList())
    /** 结构化的活跃代跑绑定清单，供 UI 实时展示接力指示器。 */
    val activeRelayAssignments: StateFlow<List<RelayServingAssignment>> = _activeRelayAssignments.asStateFlow()

    /**
     * 获取指定宿主与模型族当前锁定的代跑服务账号 ID。
     */
    fun getHostServingAccount(hostId: String, family: String? = null): String? = synchronized(servingLock) {
        val targetFamily = family ?: "default"
        return hostServingAccountsByFamily["$hostId:$targetFamily"]
    }

    /**
     * 设置或清除指定宿主主号的代跑服务账号。
     *
     * 线程安全：受 [servingLock] 保护，若 `servingId == null` 或与宿主主号自身相同，
     * 表示恢复主号自主服务，从代跑映射表中移除；随后自动触发响应式 StateFlow 状态同步与外部回调通知。
     */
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
            val effectiveFamily = familyArg ?: "gemini"
            if (familyArg == null && servingId != null) {
                setHostServingAccount(hostId, null, null)
            }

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
                modelId = effectiveFamily,
                sessionId = null,
                effectiveCooldownMs = effectiveCooldownMs
            )

            val optimal = selectAccount(mockContext, tracker, evaluator)
            if (optimal != null) {
                if (optimal.id != servingId) {
                    setHostServingAccount(hostId, if (optimal.id == hostId) null else optimal.id, effectiveFamily)
                    AppLog.i(LOG_TAG) {
                        "重置优先动态重平衡: 宿主 ${hostAccount.email} 针对模型族 [$effectiveFamily] 调度目标调整为 -> ${optimal.email}"
                    }
                }
            } else if (servingId != null) {
                setHostServingAccount(hostId, null, effectiveFamily)
            }
        }
    }

    fun rankResetCandidates(
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): List<AccountInfo> {
        return AccountSelectionStrategyEngine.rankEligibleCandidates(context, tracker, evaluator)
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
        if (topAccount == null) {
            effectiveHost?.let { setHostServingAccount(it.id, null, family) }
            return null
        }

        if (effectiveHost != null) {
            val hostId = effectiveHost.id
            if (topAccount.id != hostId) {
                val previousServingId = getHostServingAccount(hostId, family)
                setHostServingAccount(hostId, topAccount.id, family)
                if (previousServingId != topAccount.id) {
                    val resetEpochSeconds = context.quotas[topAccount.id]
                        ?.weeklyQuotaForFamily(family ?: return null)
                        ?.resetTimeEpochSeconds
                    val secondsUntilReset = resetEpochSeconds?.minus(System.currentTimeMillis() / 1000L)
                    val priorityScore = WeeklyResetPriority.score(secondsUntilReset)
                        ?.let { String.format(java.util.Locale.US, "%.1f", it) }
                        ?: "—"
                    AppLog.i(LOG_TAG) {
                        "重置优先调度: 全池最早周重置账号 ${topAccount.email} (优先分: $priorityScore) 接替宿主 ${effectiveHost.email}"
                    }
                    onRelayEvent?.invoke(
                        AccountRelayEvent(
                            fromAccount = effectiveHost,
                            toAccount = topAccount,
                            reason = RelayReason.Custom("重置优先消耗（周额度最早重置）"),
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

    override fun selectNextAfterFailure(
        failedAccountId: String,
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker,
        evaluator: AccountQuotaEvaluator
    ): AccountInfo? {
        val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
        val nextAccount = AccountSelectionStrategyEngine.rankEligibleCandidates(
            context = context,
            tracker = tracker,
            evaluator = evaluator,
            excludedAccountIds = setOf(failedAccountId)
        ).firstOrNull()
        val hostId = context.effectiveHost?.id
        if (hostId != null) {
            setHostServingAccount(hostId, nextAccount?.id?.takeUnless { it == hostId }, family)
        }
        return nextAccount
    }
}
