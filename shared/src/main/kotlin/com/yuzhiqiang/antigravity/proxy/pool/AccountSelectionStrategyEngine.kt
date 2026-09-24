package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.logging.AppLog
import java.util.concurrent.atomic.AtomicInteger

/**
 * 账号池候选账号选取与调度策略引擎。
 * 协调各独立选择器（智能接力 FAILOVER_RELAY、会话隔离 STICKY_SESSION、平滑轮询 ROUND_ROBIN），
 * 并统一基于利益最大化打分器 AccountUtilityComparator 进行备用账号过滤与优选。
 */
class AccountSelectionStrategyEngine(
    private val cooldownTracker: AccountCooldownTracker,
    private val quotaEvaluator: AccountQuotaEvaluator,
    val failoverRelaySelector: FailoverRelayAccountSelector = FailoverRelayAccountSelector(),
    val stickySessionSelector: StickySessionAccountSelector = StickySessionAccountSelector(),
    val roundRobinSelector: RoundRobinAccountSelector = RoundRobinAccountSelector(stickySessionSelector)
) {
    val roundRobinCounter: AtomicInteger get() = roundRobinSelector.roundRobinCounter

    fun selectorFor(strategy: AccountPoolRelayStrategy): AccountSelector = when (strategy) {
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

    fun selectCandidate(
        candidates: List<AccountInfo>,
        strategy: AccountPoolRelayStrategy
    ): AccountInfo {
        require(candidates.isNotEmpty()) { "候选账号列表不可为空" }
        return when (strategy) {
            AccountPoolRelayStrategy.ROUND_ROBIN,
            AccountPoolRelayStrategy.STICKY_SESSION -> {
                val index = Math.floorMod(roundRobinCounter.getAndIncrement(), candidates.size)
                candidates[index]
            }
            AccountPoolRelayStrategy.FAILOVER_RELAY -> {
                candidates.first()
            }
        }
    }

    companion object {
        fun rankBackupCandidates(
            context: AccountSelectionContext,
            tracker: AccountCooldownTracker,
            evaluator: AccountQuotaEvaluator
        ): List<AccountInfo> {
            val excludedIds = context.config.excludedAccountIds.toSet()
            val family = AccountQuotaSnapshot.resolveModelFamily(context.modelId)
            val candidates = context.allAccounts.filter { account ->
                val isExhaustedForFamily = if (family != null) {
                    tracker.isAccountRateLimited(account.id, family, context.effectiveCooldownMs)
                } else {
                    tracker.isAccountRateLimited(account.id, "default", context.effectiveCooldownMs)
                }
                account.id != context.effectiveHost?.id &&
                        !context.activeHostIds.contains(account.id) &&
                        !excludedIds.contains(account.id) &&
                        !isExhaustedForFamily &&
                        account.tokens.refreshToken.isNotBlank() &&
                        evaluator.hasFiveHourQuotaRemaining(
                            quotas = context.quotas,
                            accountId = account.id,
                            family = family,
                            modelId = context.modelId,
                            isRateLimited = isExhaustedForFamily
                        )
            }

            if (candidates.isEmpty()) {
                return emptyList()
            }

            val qualified = if (context.config.enablePreemptiveRelay && context.config.preemptiveThresholdPercent > 0) {
                candidates.filter {
                    val isRateLimited = if (family != null) {
                        tracker.isAccountRateLimited(it.id, family, context.effectiveCooldownMs)
                    } else {
                        tracker.isAccountRateLimited(it.id, "default", context.effectiveCooldownMs)
                    }
                    !evaluator.isAccountBelowThreshold(
                        quotas = context.quotas,
                        accountId = it.id,
                        thresholdPercent = context.config.preemptiveThresholdPercent,
                        enablePreemptiveRelay = context.config.enablePreemptiveRelay,
                        isRateLimited = isRateLimited,
                        modelId = context.modelId
                    )
                }
            } else {
                candidates
            }

            return qualified.sortedWith(
                AccountUtilityComparator(
                    quotas = context.quotas,
                    family = family,
                    modelId = context.modelId,
                    quotaEvaluator = evaluator
                )
            )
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

            fun isAccountUsableAndHealthy(account: AccountInfo): Boolean {
                if (excludedIds.contains(account.id)) return false
                if (account.tokens.refreshToken.isBlank() && account.tokens.accessToken.isBlank()) return false
                val isRateLimited = tracker.isAccountRateLimited(account.id, family, context.effectiveCooldownMs)
                return !evaluator.isAccountBelowThreshold(
                    quotas = context.quotas,
                    accountId = account.id,
                    thresholdPercent = config.preemptiveThresholdPercent,
                    enablePreemptiveRelay = config.enablePreemptiveRelay,
                    isRateLimited = isRateLimited,
                    modelId = context.modelId
                )
            }

            val pool = mutableListOf<AccountInfo>()
            val effectiveHost = context.effectiveHost
            if (effectiveHost != null && isAccountUsableAndHealthy(effectiveHost)) {
                pool.add(effectiveHost)
            }

            val backups = allAccounts.filter {
                it.id != effectiveHost?.id && !context.activeHostIds.contains(it.id) && isAccountUsableAndHealthy(it)
            }
            pool.addAll(backups)

            if (family == "claude") {
                val availableClaudeAccounts = pool.filter { it.claudeStatus == ClaudeStatus.AVAILABLE }
                if (availableClaudeAccounts.isNotEmpty()) return availableClaudeAccounts
                val untestedAccounts = pool.filter { it.claudeStatus == ClaudeStatus.UNTESTED }
                if (untestedAccounts.isNotEmpty()) return untestedAccounts
                val rateLimitedAccounts = pool.filter { it.claudeStatus == ClaudeStatus.RATE_LIMITED }
                if (rateLimitedAccounts.isNotEmpty()) return rateLimitedAccounts
                val nonRestricted = pool.filter { it.claudeStatus != ClaudeStatus.RESTRICTED }
                if (nonRestricted.isNotEmpty()) return nonRestricted
            }

            return pool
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

            // 1. 若为 Claude 会话且宿主主号未标记为可用，优先检查是否有标记为可用且有 5 小时额度的备用号
            if (family == "claude" && effectiveHost != null && effectiveHost.claudeStatus != ClaudeStatus.AVAILABLE) {
                val claudeBackups = allAccounts.filter { acc ->
                    acc.id != effectiveHost.id &&
                            !excludedIds.contains(acc.id) &&
                            acc.tokens.refreshToken.isNotBlank() &&
                            acc.claudeStatus == ClaudeStatus.AVAILABLE &&
                            hasQuota(acc.id)
                }
                val bestClaudeBackup = claudeBackups.maxByOrNull { evaluator.getFiveHourFraction(context.quotas, it.id, family, context.modelId) }
                if (bestClaudeBackup != null) {
                    AppLog.i("Proxy/StrategyEngine") { "⚡️ [榨干模式] Claude 会话优先选用标记为可用的备用账号 ${bestClaudeBackup.email} 保底服务" }
                    return bestClaudeBackup
                }

                // 若宿主为 RESTRICTED，优先寻找 UNTESTED 备用号，避免使用已知受限的宿主
                if (effectiveHost.claudeStatus == ClaudeStatus.RESTRICTED) {
                    val untestedBackups = allAccounts.filter { acc ->
                        acc.id != effectiveHost.id &&
                                !excludedIds.contains(acc.id) &&
                                acc.tokens.refreshToken.isNotBlank() &&
                                acc.claudeStatus == ClaudeStatus.UNTESTED &&
                                hasQuota(acc.id)
                    }
                    val bestUntested = untestedBackups.maxByOrNull { evaluator.getFiveHourFraction(context.quotas, it.id, family, context.modelId) }
                    if (bestUntested != null) {
                        AppLog.i("Proxy/StrategyEngine") { "⚡️ [榨干模式] 宿主主号 Claude 受限，优先选用未检测备用账号 ${bestUntested.email} 保底服务" }
                        return bestUntested
                    }
                }
            }

            // 2. 检查主账号是否有 5 小时可用额度
            if (effectiveHost != null && !excludedIds.contains(effectiveHost.id)) {
                if (hasQuota(effectiveHost.id)) {
                    AppLog.i("Proxy/StrategyEngine") { "⚡️ [榨干模式] 全池已无健康账号，优先使用宿主主号 ${effectiveHost.email} 剩余 5 小时额度保底服务" }
                    return effectiveHost
                }
            }

            // 3. 主号不可用，检查勾选的备用账号中是否有 5 小时额度 > 0 的账号
            val availableBackups = allAccounts.filter { acc ->
                acc.id != effectiveHost?.id &&
                        !excludedIds.contains(acc.id) &&
                        acc.tokens.refreshToken.isNotBlank() &&
                        hasQuota(acc.id)
            }
            if (availableBackups.isNotEmpty()) {
                val fallback = if (family == "claude") {
                    availableBackups.filter { it.claudeStatus == ClaudeStatus.AVAILABLE }
                        .maxByOrNull { evaluator.getFiveHourFraction(context.quotas, it.id, family, context.modelId) }
                        ?: availableBackups.filter { it.claudeStatus == ClaudeStatus.UNTESTED }
                            .maxByOrNull { evaluator.getFiveHourFraction(context.quotas, it.id, family, context.modelId) }
                        ?: availableBackups.filter { it.claudeStatus == ClaudeStatus.RATE_LIMITED }
                            .maxByOrNull { evaluator.getFiveHourFraction(context.quotas, it.id, family, context.modelId) }
                        ?: availableBackups.maxByOrNull { evaluator.getFiveHourFraction(context.quotas, it.id, family, context.modelId) }
                } else {
                    availableBackups.maxByOrNull { evaluator.getFiveHourFraction(context.quotas, it.id, family, context.modelId) }
                }
                if (fallback != null) {
                    AppLog.i("Proxy/StrategyEngine") { "⚡️ [榨干模式] 宿主主号已耗尽，调度备用账号 ${fallback.email} (5小时额度仍有剩余) 顶上保底" }
                    return fallback
                }
            }

            return null
        }
    }
}
