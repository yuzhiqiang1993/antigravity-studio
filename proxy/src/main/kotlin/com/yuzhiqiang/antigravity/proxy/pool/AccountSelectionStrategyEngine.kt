package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.WeeklyResetPriority
import com.yuzhiqiang.antigravity.domain.model.quota.WeeklyResetPriorityComparator
import com.yuzhiqiang.antigravity.logging.AppLog
import java.util.concurrent.atomic.AtomicInteger

/**
 * 账号池候选账号选取与调度策略引擎。
 * 协调故障转移、重置优先、会话隔离和负载均衡选择器。
 */
class AccountSelectionStrategyEngine(
    private val cooldownTracker: AccountCooldownTracker,
    private val quotaEvaluator: AccountQuotaEvaluator,
    val failoverRelaySelector: FailoverRelayAccountSelector = FailoverRelayAccountSelector(),
    val resetFirstSelector: ResetFirstAccountSelector = ResetFirstAccountSelector(),
    val stickySessionSelector: StickySessionAccountSelector = StickySessionAccountSelector(),
    val roundRobinSelector: RoundRobinAccountSelector = RoundRobinAccountSelector(stickySessionSelector)
) {
    val roundRobinCounter: AtomicInteger get() = roundRobinSelector.roundRobinCounter

    fun selectorFor(strategy: AccountPoolRelayStrategy): AccountSelector = when (strategy) {
        AccountPoolRelayStrategy.RESET_FIRST -> resetFirstSelector
        AccountPoolRelayStrategy.FAILOVER_RELAY -> failoverRelaySelector
        AccountPoolRelayStrategy.STICKY_SESSION -> stickySessionSelector
        AccountPoolRelayStrategy.ROUND_ROBIN -> roundRobinSelector
    }

    fun selectAccount(
        context: AccountSelectionContext,
        tracker: AccountCooldownTracker = cooldownTracker,
        evaluator: AccountQuotaEvaluator = quotaEvaluator
    ): AccountInfo? {
        return selectorFor(context.config.strategy).selectAccount(context, tracker, evaluator)
    }

    fun rankBackupCandidates(
        allAccounts: List<AccountInfo>,
        config: AccountPoolRelayConfig,
        quotas: Map<String, AccountQuotaSnapshot>,
        effectiveCooldownMs: Long,
        activeHostIds: Set<String>,
        modelId: String? = null
    ): List<AccountInfo> {
        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = null,
            config = config,
            quotas = quotas,
            effectiveCooldownMs = effectiveCooldownMs,
            modelId = modelId,
            sessionId = null,
            activeHostIds = activeHostIds
        )
        return rankBackupCandidates(context, cooldownTracker, quotaEvaluator)
    }

    companion object {
        fun rankBackupCandidates(
            context: AccountSelectionContext,
            tracker: AccountCooldownTracker,
            evaluator: AccountQuotaEvaluator
        ): List<AccountInfo> {
            val excludedIds = buildSet {
                context.effectiveHost?.id?.let(::add)
                addAll(context.activeHostIds)
            }
            return rankEligibleCandidates(context, tracker, evaluator, excludedIds)
        }

        fun rankEligibleCandidates(
            context: AccountSelectionContext,
            tracker: AccountCooldownTracker,
            evaluator: AccountQuotaEvaluator,
            excludedAccountIds: Set<String> = emptySet()
        ): List<AccountInfo> {
            val family = (AccountQuotaSnapshot.resolveModelFamily(context.modelId) ?: "gemini").lowercase()
            val nowEpochSeconds = System.currentTimeMillis() / 1000L
            val threshold = context.config.effectiveCandidateMinPercent
            val eligible = context.allAccounts.filter { account ->
                val hasCredential = account.tokens.refreshToken.isNotBlank() || account.tokens.accessToken.isNotBlank()
                val isClaudeRestricted = family == "claude" && account.claudeStatus == com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus.RESTRICTED
                !isClaudeRestricted &&
                        account.id !in context.config.excludedAccountIds &&
                        account.id !in excludedAccountIds &&
                        hasCredential &&
                        !tracker.isAccountRateLimited(account.id, family, context.effectiveCooldownMs) &&
                        evaluator.isEligibleForWeeklyResetSelection(
                            snapshot = context.quotas[account.id],
                            family = family,
                            thresholdPercent = threshold,
                            nowEpochSeconds = nowEpochSeconds,
                            modelId = context.modelId
                        )
            }
            if (eligible.isEmpty()) return emptyList()

            val comparator = WeeklyResetPriorityComparator(context.quotas, family, nowEpochSeconds)
                .thenBy { it.addedAt }
                .thenBy { it.id }
            val sorted = eligible.sortedWith(comparator)

            AppLog.d("Proxy/WeeklyReset") {
                buildString {
                    append("周重置选号顺序 [模型族: $family, 模型: ${context.modelId ?: "未指定"}]:\n")
                    sorted.forEachIndexed { index, account ->
                        val reset = context.quotas[account.id]?.weeklyQuotaForFamily(family)?.resetTimeEpochSeconds
                        val seconds = reset?.minus(nowEpochSeconds)
                        val score = WeeklyResetPriority.score(seconds)
                        append("  #${index + 1} ${account.email} -> 周重置 ${seconds}s, 优先分 ${score?.let { "%.1f".format(java.util.Locale.US, it) } ?: "—"}\n")
                    }
                }.trimEnd()
            }

            return sorted
        }

        fun getHealthyRoutingPool(
            context: AccountSelectionContext,
            tracker: AccountCooldownTracker,
            evaluator: AccountQuotaEvaluator
        ): List<AccountInfo> {
            val config = context.config
            val allAccounts = context.allAccounts
            val excludedIds = config.excludedAccountIds.toSet()
            val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
            val threshold = config.effectiveCandidateMinPercent

            fun isAccountUsable(account: AccountInfo, checkThreshold: Boolean): Boolean {
                if (excludedIds.contains(account.id)) return false
                if (account.tokens.refreshToken.isBlank() && account.tokens.accessToken.isBlank()) return false
                val isRateLimited = tracker.isAccountRateLimited(account.id, family, context.effectiveCooldownMs)
                if (isRateLimited) return false
                if (!evaluator.hasFiveHourQuotaRemaining(context.quotas, account.id, family, context.modelId, isRateLimited)) {
                    return false
                }
                if (checkThreshold) {
                    return !evaluator.isAccountBelowThreshold(
                        quotas = context.quotas,
                        accountId = account.id,
                        thresholdPercent = threshold,
                        enablePreemptiveRelay = true,
                        isRateLimited = isRateLimited,
                        modelId = context.modelId
                    )
                }
                return true
            }

            // 1. 优先获取满足配置门槛的健康账号
            val pool = mutableListOf<AccountInfo>()
            val effectiveHost = context.effectiveHost
            if (effectiveHost != null && isAccountUsable(effectiveHost, checkThreshold = true)) {
                pool.add(effectiveHost)
            }

            val backups = allAccounts.filter {
                it.id != effectiveHost?.id && !context.activeHostIds.contains(it.id) && isAccountUsable(it, checkThreshold = true)
            }
            pool.addAll(backups)

            if (pool.isNotEmpty()) {
                return pool
            }

            // Sticky Session 与 Round Robin 保留原有无健康候选退守行为。
            AppLog.w("Proxy/StrategyEngine") { "全池无满足最低额度门槛 (${threshold}%) 的账号，使用剩余非零额度候选" }
            val fallbackPool = mutableListOf<AccountInfo>()
            if (effectiveHost != null && isAccountUsable(effectiveHost, checkThreshold = false)) {
                fallbackPool.add(effectiveHost)
            }
            val fallbackBackups = allAccounts.filter {
                it.id != effectiveHost?.id && !context.activeHostIds.contains(it.id) && isAccountUsable(it, checkThreshold = false)
            }
            fallbackPool.addAll(fallbackBackups)

            return fallbackPool
        }

        fun selectLastGaspFallbackAccount(
            context: AccountSelectionContext,
            tracker: AccountCooldownTracker,
            evaluator: AccountQuotaEvaluator
        ): AccountInfo? {
            val allAccounts = context.allAccounts
            val config = context.config
            val excludedIds = config.excludedAccountIds.toSet()
            val effectiveHost = context.effectiveHost
            val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)

            fun hasQuota(accId: String): Boolean {
                val isRateLimited = tracker.isAccountRateLimited(accId, family, context.effectiveCooldownMs)
                return evaluator.hasFiveHourQuotaRemaining(context.quotas, accId, family, context.modelId, isRateLimited)
            }

            // 1. 优先检查主账号是否有可用额度
            if (effectiveHost != null && !excludedIds.contains(effectiveHost.id)) {
                if (hasQuota(effectiveHost.id)) {
                    AppLog.i("Proxy/StrategyEngine") { "⚡️ [榨干模式] 全池已无健康账号，优先使用宿主主号 ${effectiveHost.email} 剩余 5 小时额度保底服务" }
                    return effectiveHost
                }
            }

            // 2. 主号不可用，检查勾选的备用账号中是否有 5 小时额度 > 0 的账号
            val availableBackups = allAccounts.filter { acc ->
                acc.id != effectiveHost?.id &&
                        !excludedIds.contains(acc.id) &&
                        acc.tokens.refreshToken.isNotBlank() &&
                        hasQuota(acc.id)
            }
            if (availableBackups.isNotEmpty()) {
                val fallback = availableBackups.maxByOrNull { evaluator.getFiveHourFraction(context.quotas, it.id, family, context.modelId) }
                if (fallback != null) {
                    AppLog.i("Proxy/StrategyEngine") { "⚡️ [榨干模式] 宿主主号已耗尽，调度备用账号 ${fallback.email} (5小时额度仍有剩余) 顶上保底" }
                    return fallback
                }
            }

            return null
        }
    }
}
