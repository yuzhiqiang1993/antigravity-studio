package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.AccountUtilityComparator
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode
import com.yuzhiqiang.antigravity.ui.screens.AccountsScope
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortDirection

/** 仅控制卡片展示，不参与请求选举；默认排序对齐选号策略顺位，配额取值同时供卡片解释排序依据。 */
object AccountDisplaySorter {

    fun calculateDisplayAccounts(
        accounts: List<AccountInfo>,
        searchQuery: String,
        sortMode: AccountsSortMode,
        quotas: Map<String, AccountQuotaSnapshot>,
        effectiveHostAccount: AccountInfo?,
        ideActiveEmail: String?,
        appCliActiveEmail: String?,
        isRelayEnabled: Boolean,
        topRelayAccounts: List<AccountInfo> = emptyList(),
        servingAccountIds: Set<String> = emptySet(),
        strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
        boundAccountIds: Set<String> = emptySet(),
        boundAccountCounts: Map<String, Int> = emptyMap(),
        poolAccountIds: Set<String> = emptySet(),
        currentlyActiveAccountIds: Set<String> = emptySet(),
        accountLastActiveTime: Map<String, Long> = emptyMap(),
        activeAccountStartTimes: Map<String, Long> = emptyMap(),
        scope: AccountsScope = AccountsScope.ALL,
        pinActive: Boolean = true,
        direction: AccountsSortDirection = sortMode.defaultDirection,
        nowEpochSeconds: Long = System.currentTimeMillis() / 1000L,
        candidateMinPercent: Int = AccountPoolRelayConfig.DEFAULT_CANDIDATE_MIN_PERCENT
    ): List<AccountInfo> {
        val query = searchQuery.trim()
        val list = accounts.filter { account ->
            val restricted = quotas[account.id]?.isForbidden == true
            val matchesScope = when (scope) {
                AccountsScope.ALL -> true
                AccountsScope.UNRESTRICTED -> !restricted
                AccountsScope.RESTRICTED -> restricted
            }
            matchesScope && account.matchesSearchQuery(query)
        }
        val hasExplicitHostLogin = !ideActiveEmail.isNullOrBlank() || !appCliActiveEmail.isNullOrBlank()
        val isRoundRobinActive = isRelayEnabled && strategy == AccountPoolRelayStrategy.ROUND_ROBIN
        val topRelayRankMap = if (isRelayEnabled && strategy != AccountPoolRelayStrategy.ROUND_ROBIN) {
            topRelayAccounts.mapIndexed { index, acc -> acc.id to index }.toMap()
        } else {
            emptyMap()
        }
        fun boundCount(account: AccountInfo) = boundAccountCounts[account.id] ?: if (account.id in boundAccountIds) 1 else 0
        fun activityRank(account: AccountInfo): Int {
            if (!pinActive || quotas[account.id]?.isForbidden == true) return 50
            val isIde = !ideActiveEmail.isNullOrBlank() && account.email.equals(ideActiveEmail, ignoreCase = true)
            val isAppCli = !appCliActiveEmail.isNullOrBlank() && account.email.equals(appCliActiveEmail, ignoreCase = true)
            if (isIde && isAppCli) return 0
            if (isIde) return 1
            if (isAppCli) return 2
            if (!hasExplicitHostLogin && (account.id == effectiveHostAccount?.id || account.isActive)) return 3
            if (!isRoundRobinActive && (
                    account.id in currentlyActiveAccountIds ||
                        (isRelayEnabled && strategy == AccountPoolRelayStrategy.FAILOVER_RELAY && account.id in servingAccountIds)
                )
            ) return 10
            if (isRelayEnabled && strategy == AccountPoolRelayStrategy.STICKY_SESSION && boundCount(account) > 0) return 18
            if (sortMode == AccountsSortMode.DEFAULT && isRelayEnabled) {
                val inPool = poolAccountIds.isEmpty() || account.id in poolAccountIds
                if (inPool && account.id in topRelayRankMap) return 20
                if (poolAccountIds.isNotEmpty() && account.id in poolAccountIds) return 30
            }
            return 50
        }
        val values = list.associate { it.id to sortingQuota(quotas[it.id], sortMode, nowEpochSeconds) }
        val utilityFamily = when (sortMode) {
            AccountsSortMode.DEFAULT -> "gemini"
            AccountsSortMode.CLAUDE_PRIORITY -> "claude"
            else -> null
        }
        val utilityComparator = utilityFamily?.let { family ->
            AccountUtilityComparator(
                quotas = quotas,
                family = family,
                tieBreakById = false,
                nowEpochSecondsProvider = { nowEpochSeconds },
                thresholdPercent = candidateMinPercent
            )
        }
        val usableForDefault = if (utilityComparator != null) {
            list.associate { it.id to hasUsableGeminiQuota(quotas[it.id], nowEpochSeconds) }
        } else emptyMap()

        val ascendingFieldOrder = when (sortMode) {
            AccountsSortMode.DEFAULT,
            AccountsSortMode.CLAUDE_PRIORITY -> Comparator<AccountInfo> { a, b ->
                if (usableForDefault[a.id] != true || usableForDefault[b.id] != true) 0
                else utilityComparator!!.compare(b, a) // 反转为升序（分低在前），外层 DESC 时再 reversed 回分高在前
            }
            AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC,
            AccountsSortMode.GEMINI_WEEKLY_RESET_ASC ->
                compareBy<AccountInfo> { values[it.id]?.resetTimeEpochSeconds }
            AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC,
            AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC ->
                compareBy<AccountInfo> { values[it.id]?.remainingFraction }
            AccountsSortMode.CLAUDE_AVAILABILITY -> compareBy<AccountInfo> {
                when (it.claudeStatus) {
                    ClaudeStatus.AVAILABLE -> 0
                    ClaudeStatus.RATE_LIMITED -> 1
                    ClaudeStatus.UNTESTED -> 2
                    ClaudeStatus.RESTRICTED -> 3
                }
            }
            AccountsSortMode.EMAIL_ASC -> compareBy<AccountInfo> { it.email.lowercase() }
        }
        val usesQuota = sortMode != AccountsSortMode.CLAUDE_AVAILABILITY && sortMode != AccountsSortMode.EMAIL_ASC
        // 仅反转已知有效字段；未知/不可用、活动分层与稳定兜底均不受方向影响。
        val fieldOrder = compareBy<AccountInfo> {
            when {
                !usesQuota -> false
                sortMode == AccountsSortMode.DEFAULT || sortMode == AccountsSortMode.CLAUDE_PRIORITY -> usableForDefault[it.id] != true
                else -> values[it.id] == null
            }
        }.then(if (direction == AccountsSortDirection.ASC) ascendingFieldOrder else ascendingFieldOrder.reversed())
        return list.sortedWith(
            compareBy<AccountInfo> { quotas[it.id]?.isForbidden == true }
                .thenBy { activityRank(it) }
                .then(Comparator { a, b ->
                    when (activityRank(a)) {
                        0, 1, 2, 3 -> 0
                        10 -> {
                            val cmp = compareValues(
                                activeAccountStartTimes[a.id] ?: accountLastActiveTime[a.id] ?: Long.MAX_VALUE,
                                activeAccountStartTimes[b.id] ?: accountLastActiveTime[b.id] ?: Long.MAX_VALUE
                            )
                            if (cmp != 0) cmp else fieldOrder.compare(a, b)
                        }
                        18 -> {
                            val cmp = boundCount(b).compareTo(boundCount(a))
                            if (cmp != 0) cmp else fieldOrder.compare(a, b)
                        }
                        20 -> {
                            val cmp = (topRelayRankMap[a.id] ?: Int.MAX_VALUE).compareTo(topRelayRankMap[b.id] ?: Int.MAX_VALUE)
                            if (cmp != 0) cmp else fieldOrder.compare(a, b)
                        }
                        else -> fieldOrder.compare(a, b)
                    }
                })
                .thenBy { it.addedAt }
                .thenBy { it.id }
        )
    }

    private fun hasUsableGeminiQuota(
        snapshot: AccountQuotaSnapshot?,
        nowEpochSeconds: Long
    ): Boolean {
        if (snapshot == null || snapshot.isForbidden || snapshot.isError) return false
        val slots = listOf(QuotaWindow.FIVE_HOUR, QuotaWindow.WEEKLY).flatMap { window ->
            val groups = snapshot.groups.filter { it.family.equals("gemini", ignoreCase = true) }
                .flatMap { it.buckets }.filter { it.window == window }
            groups.ifEmpty {
                snapshot.models.filter {
                    it.window == window && (it.family.equals("gemini", ignoreCase = true) ||
                        (it.family.isNullOrBlank() && it.id.contains("gemini", ignoreCase = true)))
                }
            }
        }
        return slots.any { slot ->
            !slot.isExhausted &&
                slot.remainingFraction.isFinite() &&
                slot.remainingFraction > 0.0 &&
                slot.remainingFraction <= 1.0 &&
                (slot.resetTimeEpochSeconds ?: Long.MIN_VALUE) > nowEpochSeconds
        }
    }

    /** 真实分组按窗口优先；缺桶才回退原始模型，不借用卡片补齐的虚拟周额度。 */
    fun sortingQuota(
        snapshot: AccountQuotaSnapshot?,
        sortMode: AccountsSortMode,
        nowEpochSeconds: Long
    ): ModelQuotaInfo? {
        if (snapshot == null) return null
        val windows = when (sortMode) {
            AccountsSortMode.DEFAULT,
            AccountsSortMode.CLAUDE_PRIORITY -> listOf(QuotaWindow.FIVE_HOUR, QuotaWindow.WEEKLY)
            AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC,
            AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC -> listOf(QuotaWindow.FIVE_HOUR)
            AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC,
            AccountsSortMode.GEMINI_WEEKLY_RESET_ASC -> listOf(QuotaWindow.WEEKLY)
            else -> return null
        }
        val slots = windows.flatMap { window ->
            val groups = snapshot.groups.filter { it.family.equals("gemini", ignoreCase = true) }
                .flatMap { it.buckets }.filter { it.window == window }
            groups.ifEmpty {
                snapshot.models.filter {
                    it.window == window && (it.family.equals("gemini", ignoreCase = true) ||
                        (it.family.isNullOrBlank() && it.id.contains("gemini", ignoreCase = true)))
                }
            }
        }
        return when (sortMode) {
            AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC,
            AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC -> slots
                .filter { it.remainingFraction.isFinite() && it.remainingFraction in 0.0..1.0 }
                .map { if (it.isExhausted) it.copy(remainingFraction = 0.0, percentage = 0) else it }
                .minWithOrNull(compareBy<ModelQuotaInfo> { it.remainingFraction }.thenBy { it.id })
            else -> slots.filter {
                (it.resetTimeEpochSeconds ?: Long.MIN_VALUE) > nowEpochSeconds &&
                    ((sortMode != AccountsSortMode.DEFAULT && sortMode != AccountsSortMode.CLAUDE_PRIORITY) ||
                        (!it.isExhausted && it.remainingFraction.isFinite() && it.remainingFraction > 0.0 && it.remainingFraction <= 1.0))
            }.minWithOrNull(compareBy<ModelQuotaInfo> { it.resetTimeEpochSeconds }.thenBy { it.id })
        }
    }
}
