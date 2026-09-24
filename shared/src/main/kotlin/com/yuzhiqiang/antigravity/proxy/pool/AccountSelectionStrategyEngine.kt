package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager.Companion.priorityRank
import java.util.concurrent.atomic.AtomicInteger

/**
 * 账号池候选账号选取与调度策略引擎。
 * 负责根据策略（主备接力 FAILOVER_RELAY、平滑轮询 ROUND_ROBIN、会话粘性 STICKY_SESSION 等）进行候选账号过滤与排序。
 */
class AccountSelectionStrategyEngine(
    private val cooldownTracker: AccountCooldownTracker,
    private val quotaEvaluator: AccountQuotaEvaluator
) {
    internal val roundRobinCounter = AtomicInteger(0)

    fun rankBackupCandidates(
        allAccounts: List<AccountInfo>,
        config: AccountPoolRelayConfig,
        quotas: Map<String, AccountQuotaSnapshot>,
        effectiveCooldownMs: Long,
        activeHostIds: Set<String>,
        modelId: String? = null
    ): List<AccountInfo> {
        val excludedIds = config.excludedAccountIds.toSet()
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        val candidates = allAccounts.filter { account ->
            val isExhaustedForFamily = if (family != null) {
                cooldownTracker.isAccountRateLimited(account.id, family, effectiveCooldownMs)
            } else {
                cooldownTracker.isAccountRateLimited(account.id, "default", effectiveCooldownMs)
            }
            !activeHostIds.contains(account.id) &&
                    !excludedIds.contains(account.id) &&
                    !isExhaustedForFamily &&
                    account.tokens.refreshToken.isNotBlank() &&
                    quotaEvaluator.hasFiveHourQuotaRemaining(
                        quotas = quotas,
                        accountId = account.id,
                        family = family,
                        modelId = modelId,
                        isRateLimited = isExhaustedForFamily
                    )
        }

        if (candidates.isEmpty()) {
            return emptyList()
        }

        val qualified = if (config.enablePreemptiveRelay && config.preemptiveThresholdPercent > 0) {
            candidates.filter {
                val isRateLimited = if (family != null) {
                    cooldownTracker.isAccountRateLimited(it.id, family, effectiveCooldownMs)
                } else {
                    cooldownTracker.isAccountRateLimited(it.id, "default", effectiveCooldownMs)
                }
                !quotaEvaluator.isAccountBelowThreshold(
                    quotas = quotas,
                    accountId = it.id,
                    thresholdPercent = config.preemptiveThresholdPercent,
                    enablePreemptiveRelay = config.enablePreemptiveRelay,
                    isRateLimited = isRateLimited,
                    modelId = modelId
                )
            }
        } else {
            candidates
        }

        return qualified.sortedWith(
            compareByDescending<AccountInfo> {
                if (family == "claude") {
                    it.claudeStatus.priorityRank()
                } else 0
            }.thenComparator { a, b ->
                quotaEvaluator.compareAccountsByWeeklyThenFiveHour(quotas, a, b, family, modelId)
            }
        )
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
}
