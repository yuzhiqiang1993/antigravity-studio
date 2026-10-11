package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.domain.model.quota.isCredentialExpired
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.concurrent.ConcurrentHashMap

/**
 * 故障转移选择器 (单号主力日常开发首选)。
 *
 * 核心机制：
 * 1. 平时始终优先使用你在 IDE/CLI 登录的主账号；
 * 2. 只有当主号周额度为零、5 小时余量低于阈值或遭遇限流 (429) 时，才选择合格备用号；
 * 3. 宿主主账号配额恢复健康且冷却期已满后，自动切回主号服务。
 */
class FailoverRelayAccountSelector(
    private val onRelayEvent: ((AccountRelayEvent) -> Unit)? = null,
    private val onStateChanged: (() -> Unit)? = null
) : AccountSelector {
    override val strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.FAILOVER_RELAY

    companion object {
        private const val LOG_TAG = "Proxy/FailoverRelay"
    }

    /**
     * 宿主主号代跑映射表（Key 格式为 "hostId:family"，Value 为当前代跑的备用账号 ID）。
     * 全并发访问由 [servingLock] 严格保护，确保状态变更与 StateFlow 派发原子同步。
     */
    private val hostServingAccountsByFamily = ConcurrentHashMap<String, String>()
    private val servingLock = Any()

    private val _hostServingAccounts = MutableStateFlow<Map<String, String>>(emptyMap())
    /** 宿主主号 ID 到当前代跑服务账号 ID 的只读映射流。 */
    val hostServingAccounts: StateFlow<Map<String, String>> = _hostServingAccounts.asStateFlow()

    private val _allServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
    /** 当前正在承担代跑职责的所有服务账号 ID 集合。 */
    val allServingAccountIds: StateFlow<Set<String>> = _allServingAccountIds.asStateFlow()

    private val _activeRelayAssignments = MutableStateFlow<List<com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment>>(emptyList())
    /** 结构化的活跃代跑绑定清单，供 UI 实时展示接力指示器。 */
    val activeRelayAssignments: StateFlow<List<com.yuzhiqiang.antigravity.contracts.app.account.RelayServingAssignment>> = _activeRelayAssignments.asStateFlow()

    /**
     * 获取指定宿主与模型族当前锁定的代跑服务账号 ID。
     */
    fun getHostServingAccount(hostId: String, family: String? = null): String? = synchronized(servingLock) {
        val targetFamily = family ?: "default"
        return hostServingAccountsByFamily["$hostId:$targetFamily"]
    }

    /**
     * 更新指定宿主主号的代跑服务账号。
     *
     * 线程安全：在 [servingLock] 同步块内执行，若 `servingId == null` 或与宿主主号自身相同，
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

    /**
     * 在持有锁的情况下，将内存 Map 同步至对外暴露的不可变只读 StateFlow。
     */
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
        onStateChanged?.invoke()
    }

    /**
     * 清空所有代跑映射与状态，重置为无接力初始态。
     */
    fun clear() = synchronized(servingLock) {
        hostServingAccountsByFamily.clear()
        _hostServingAccounts.value = emptyMap()
        _allServingAccountIds.value = emptySet()
        _activeRelayAssignments.value = emptyList()
        onStateChanged?.invoke()
    }

    /**
     * 后台健康轮询与自动切回仲裁器。
     *
     * ## 切回与接力仲裁逻辑
     * 1. **主号资格探测与切回**：
     *    - 遍历当前处于代跑接力中的主号；
     *    - 检查宿主主号是否已退出 429 冷却、周额度恢复且 5 小时余量回到健康门槛；
     *    - 若资格恢复，立刻切断代跑，自动无缝切回宿主主号服务。
     * 2. **代跑备用号失效二次接力**：
     *    - 若主号尚未恢复，但当前代跑号遭遇 429 限流或额度耗尽，立即从候选池中选举下一个最优合格备用号顶上。
     */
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
        val evaluator = AccountQuotaEvaluator()
        val nowEpochSeconds = System.currentTimeMillis() / 1000L
        for (entry in currentEntries) {
            val hostKey = entry.key
            val hostId = hostKey.substringBefore(":")
            val targetFamily = hostKey.substringAfter(":", "default")
            val familyArg = if (targetFamily == "default") null else targetFamily
            val resolvedFamily = targetFamily.takeUnless { it == "default" } ?: "gemini"
            val hostAccount = allAccounts.firstOrNull { it.id == hostId }
            if (hostAccount == null) {
                setHostServingAccount(hostId, null, familyArg)
                continue
            }

            val isHostExcluded = excludedAccountIds.contains(hostId)
            val isHostRateLimited = tracker.isAccountRateLimited(hostId, targetFamily, effectiveCooldownMs)
            val canRestoreHost = if (hostAccount.isCredentialExpired(quotas[hostId])) {
                false
            } else if (targetFamily != "default") {
                val isEligible = (hostAccount.tokens.refreshToken.isNotBlank() || hostAccount.tokens.accessToken.isNotBlank()) &&
                        evaluator.isEligibleForWeeklyResetSelection(
                            snapshot = quotas[hostId],
                            family = targetFamily,
                            thresholdPercent = thresholdPercent,
                            nowEpochSeconds = nowEpochSeconds
                        )
                !isHostExcluded && !isHostRateLimited && isEligible
            } else {
                val snapshot = quotas[hostId]
                val checkQuotas = snapshot?.takeUnless { it.isError || it.isForbidden }?.relayCheckQuotas().orEmpty()
                val isHealthy = checkQuotas.isNotEmpty() && checkQuotas.all {
                    if (it.window == QuotaWindow.WEEKLY) {
                        !it.isExhausted && it.percentage > 0 && it.remainingFraction > 0.0
                    } else {
                        !it.isExhausted && it.percentage > thresholdPercent && it.remainingFraction > thresholdFraction
                    }
                }
                !isHostExcluded && !isHostRateLimited && isHealthy &&
                        !tracker.isAccountRateLimited(hostId, null, effectiveCooldownMs)
            }

            if (canRestoreHost) {
                setHostServingAccount(hostId, null, familyArg)
                AppLog.i(LOG_TAG) { "故障转移主号 ${hostAccount.email} 针对模型族 [$targetFamily] 恢复选号资格，自动切回主号" }
                continue
            }

            // 主号尚未恢复时，若当前代跑备用号已不满足资格（5 小时余量 <= 阈值、周额度 <= 0 或 429），立即重选。
            val servingId = entry.value
            val servingAccount = allAccounts.firstOrNull { it.id == servingId }
            val isServingEligible = servingAccount != null &&
                    servingId !in excludedAccountIds &&
                    hasCredential(servingAccount) &&
                    !servingAccount.isCredentialExpired(quotas[servingId]) &&
                    !tracker.isAccountRateLimited(servingId, resolvedFamily, effectiveCooldownMs) &&
                    evaluator.isEligibleForWeeklyResetSelection(
                        snapshot = quotas[servingId],
                        family = resolvedFamily,
                        thresholdPercent = thresholdPercent,
                        nowEpochSeconds = nowEpochSeconds
                    )
            if (!isServingEligible) {
                val nextCandidate = AccountSelectionStrategyEngine.rankBackupCandidates(
                    context = AccountSelectionContext(
                        allAccounts = allAccounts,
                        effectiveHost = hostAccount,
                        config = AccountPoolRelayConfig(
                            enabled = true,
                            strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                            candidateMinPercent = thresholdPercent,
                            excludedAccountIds = excludedAccountIds.toList()
                        ),
                        quotas = quotas,
                        effectiveCooldownMs = effectiveCooldownMs,
                        modelId = resolvedFamily,
                        sessionId = null
                    ),
                    tracker = tracker,
                    evaluator = evaluator
                ).firstOrNull { it.id != servingId }
                if (nextCandidate != null) {
                    setHostServingAccount(hostId, nextCandidate.id, familyArg)
                    if (servingAccount != null) {
                        AppLog.i(LOG_TAG) {
                            "故障转移代跑号 ${servingAccount.email} 已不满足准入条件，自动切换至合格备用号 ${nextCandidate.email}"
                        }
                    }
                } else if (!isHostExcluded) {
                    setHostServingAccount(hostId, null, familyArg)
                }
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
            return AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator).firstOrNull()
        }

        val isHostExcluded = context.config.excludedAccountIds.contains(effectiveHost.id)
        val isRateLimited = tracker.isAccountRateLimited(effectiveHost.id, family, context.effectiveCooldownMs)
        val nowEpochSeconds = System.currentTimeMillis() / 1000L
        val isHostEligible = !isHostExcluded && hasCredential(effectiveHost) &&
                !effectiveHost.isCredentialExpired(context.quotas[effectiveHost.id]) &&
                !isRateLimited && evaluator.isEligibleForWeeklyResetSelection(
            snapshot = context.quotas[effectiveHost.id],
            family = family,
            thresholdPercent = context.config.effectiveCandidateMinPercent,
            nowEpochSeconds = nowEpochSeconds,
            modelId = context.modelId
        )

        if (isHostEligible) {
            val currentRelayId = getHostServingAccount(effectiveHost.id, family)
            if (currentRelayId != null && currentRelayId != effectiveHost.id) {
                setHostServingAccount(effectiveHost.id, null, family)
                AppLog.i(LOG_TAG) { "故障转移主号 ${effectiveHost.email} 针对模型族 [${family ?: "默认"}] 恢复选号资格，切回主号服务" }
            }
            return effectiveHost
        }

        // 主号不合格时保持仍合格的当前备用号，避免每次请求在账号间抖动。
        val currentRelayId = getHostServingAccount(effectiveHost.id, family)
        if (currentRelayId != null && currentRelayId != effectiveHost.id) {
            val currentRelay = allAccounts.firstOrNull { it.id == currentRelayId }
            val isExcluded = context.config.excludedAccountIds.contains(currentRelayId)
            if (currentRelay != null && !isExcluded && hasCredential(currentRelay) &&
                !currentRelay.isCredentialExpired(context.quotas[currentRelay.id])
            ) {
                val relayRateLimited = tracker.isAccountRateLimited(currentRelay.id, family, context.effectiveCooldownMs)
                val relayEligible = !relayRateLimited && evaluator.isEligibleForWeeklyResetSelection(
                    snapshot = context.quotas[currentRelay.id],
                    family = family,
                    thresholdPercent = context.config.effectiveCandidateMinPercent,
                    nowEpochSeconds = nowEpochSeconds,
                    modelId = context.modelId
                )
                if (!relayEligible) {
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
                            preemptiveThresholdPercent = context.config.effectiveCandidateMinPercent,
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

        // 主号不合格时，选择周额度最早重置的合格备用号。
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
                preemptiveThresholdPercent = context.config.effectiveCandidateMinPercent,
                accounts = allAccounts
            )
            val lowQuota = context.quotas[effectiveHost.id]?.findBelowThresholdQuota(
                thresholdPercent = context.config.effectiveCandidateMinPercent,
                targetFamily = family,
                specificModelId = context.modelId
            )
            val detailMsg = if (lowQuota != null) {
                val windowName = if (lowQuota.window == QuotaWindow.WEEKLY) "周额度" else "5小时额度"
                " [${lowQuota.displayName} 剩余 ${lowQuota.percentage}%]"
            } else ""
            val modelMsg = if (context.modelId != null) " [模型: ${context.modelId}, 模型族: ${family ?: "未指定"}]" else ""
            AppLog.i(LOG_TAG) {
                "故障转移: 主号 ${effectiveHost.email}${if (context.clientSource != null) " [${context.clientSource}]" else ""}$modelMsg$detailMsg $reason，改由合格备用账号 ${candidate.email} 服务"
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
        val effectiveHostId = context.effectiveHost?.id ?: failedAccountId
        val host = context.effectiveHost
        val nowEpochSeconds = System.currentTimeMillis() / 1000L
        val hostEligible = host != null && host.id != failedAccountId && hasCredential(host) &&
                host.id !in context.config.excludedAccountIds &&
                !host.isCredentialExpired(context.quotas[host.id]) &&
                !tracker.isAccountRateLimited(host.id, family, context.effectiveCooldownMs) &&
                evaluator.isEligibleForWeeklyResetSelection(
                    snapshot = context.quotas[host.id],
                    family = family,
                    thresholdPercent = context.config.effectiveCandidateMinPercent,
                    nowEpochSeconds = nowEpochSeconds,
                    modelId = context.modelId
                )
        val rankedBackups = AccountSelectionStrategyEngine.rankBackupCandidates(context, tracker, evaluator)
            .filter { it.id != failedAccountId }
        val nextAccount = rankedBackups.firstOrNull() ?: if (hostEligible) host else null

        if (nextAccount != null && nextAccount.id != effectiveHostId) {
            setHostServingAccount(effectiveHostId, nextAccount.id, family)
        } else {
            setHostServingAccount(effectiveHostId, null, family)
        }
        return nextAccount
    }

    private fun hasCredential(account: AccountInfo): Boolean =
        account.tokens.accessToken.isNotBlank() || account.tokens.refreshToken.isNotBlank()
}
