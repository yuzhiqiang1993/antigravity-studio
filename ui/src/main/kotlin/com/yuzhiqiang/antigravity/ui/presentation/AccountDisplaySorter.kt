package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaEvaluator
import com.yuzhiqiang.antigravity.domain.model.quota.isCredentialExpired
import com.yuzhiqiang.antigravity.domain.model.quota.isPendingVerification
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.domain.model.quota.WeeklyResetPriorityComparator
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode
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
        pinActive: Boolean = true,
        direction: AccountsSortDirection = sortMode.defaultDirection,
        nowEpochSeconds: Long = System.currentTimeMillis() / 1000L,
        candidateMinPercent: Int = AccountPoolRelayConfig.DEFAULT_CANDIDATE_MIN_PERCENT,
        selectedTag: String? = null,
        targetFamily: String? = null
    ): List<AccountInfo> {
        val query = searchQuery.trim()
        val list = accounts.filter { account ->
            val matchesTag = when {
                selectedTag.isNullOrBlank() -> true
                selectedTag == "__UNTAGGED__" -> account.tags.isEmpty()
                else -> account.tags.contains(selectedTag)
            }
            matchesTag && account.matchesSearchQuery(query)
        }
        val hasExplicitHostLogin = !ideActiveEmail.isNullOrBlank() || !appCliActiveEmail.isNullOrBlank()
        val isRoundRobinActive = isRelayEnabled && strategy == AccountPoolRelayStrategy.ROUND_ROBIN
        val topRelayRankMap = if (isRelayEnabled && strategy != AccountPoolRelayStrategy.ROUND_ROBIN) {
            topRelayAccounts.mapIndexed { index, acc -> acc.id to index }.toMap()
        } else {
            emptyMap()
        }
        val isClaudeTab = targetFamily?.equals("claude", ignoreCase = true) == true
        fun boundCount(account: AccountInfo) = boundAccountCounts[account.id] ?: if (account.id in boundAccountIds) 1 else 0
        fun activityRank(account: AccountInfo): Int {
            if (!pinActive || quotas[account.id].isPendingVerification) return 50

            val isIde = !ideActiveEmail.isNullOrBlank() && account.email.equals(ideActiveEmail, ignoreCase = true)
            val isAppCli = !appCliActiveEmail.isNullOrBlank() && account.email.equals(appCliActiveEmail, ignoreCase = true)

            // 1. 登录宿主的账号永远排在前面 (IDE / CLI 宿主登录或默认有效宿主)
            if (isIde && isAppCli) return 0
            if (isIde) return 1
            if (isAppCli) return 2
            if (!hasExplicitHostLogin && (account.id == effectiveHostAccount?.id || account.isActive)) return 3

            // 2. 然后才是当前模型页面正在被使用的账号 (当前执行请求或接力服务中)
            val isServingInTab = !isRoundRobinActive && (
                account.id in currentlyActiveAccountIds ||
                    (isRelayEnabled && (strategy == AccountPoolRelayStrategy.FAILOVER_RELAY || strategy == AccountPoolRelayStrategy.RESET_FIRST) && account.id in servingAccountIds)
            )
            if (isServingInTab) return 10

            // 3. 然后才是按照配置的排序规则排序
            if (isRelayEnabled && strategy == AccountPoolRelayStrategy.STICKY_SESSION && boundCount(account) > 0) return 18
            if ((sortMode == AccountsSortMode.DEFAULT || (isClaudeTab && sortMode == AccountsSortMode.CLAUDE_PRIORITY)) && isRelayEnabled) {
                val inPool = poolAccountIds.isEmpty() || account.id in poolAccountIds
                if (inPool && account.id in topRelayRankMap) return 20
                if (poolAccountIds.isNotEmpty() && account.id in poolAccountIds) return 30
            }
            return 50
        }
        val effectiveFamily = targetFamily ?: when (sortMode) {
            AccountsSortMode.DEFAULT -> "gemini"
            AccountsSortMode.CLAUDE_PRIORITY -> "claude"
            else -> "gemini"
        }
        val values = list.associate { it.id to sortingQuota(quotas[it.id], sortMode, nowEpochSeconds, targetFamily = effectiveFamily) }
        val utilityFamily = when {
            isClaudeTab -> "claude"
            sortMode == AccountsSortMode.CLAUDE_PRIORITY -> "claude"
            sortMode == AccountsSortMode.DEFAULT -> "gemini"
            else -> targetFamily
        }
        val priorityComparator = utilityFamily?.let { family ->
            WeeklyResetPriorityComparator(quotas, family, nowEpochSeconds)
        }
        val usableForPriority = if (utilityFamily != null) {
            list.associate { account ->
                account.id to isEligibleForDisplayPriority(
                    snapshot = quotas[account.id],
                    family = utilityFamily,
                    thresholdPercent = candidateMinPercent,
                    nowEpochSeconds = nowEpochSeconds
                )
            }
        } else emptyMap()

        val isDefaultRoutingMode = isClaudeTab || sortMode == AccountsSortMode.DEFAULT || sortMode == AccountsSortMode.CLAUDE_PRIORITY
        val ascendingFieldOrder: Comparator<AccountInfo> = when {
            isDefaultRoutingMode -> Comparator { a, b ->
                if (usableForPriority[a.id] != true || usableForPriority[b.id] != true) 0
                else priorityComparator?.compare(b, a) ?: 0 // 外层默认降序后，周重置更早的合格账号排前
            }
            sortMode == AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC ||
            sortMode == AccountsSortMode.GEMINI_WEEKLY_RESET_ASC ->
                compareBy { values[it.id]?.resetTimeEpochSeconds }
            sortMode == AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC ||
            sortMode == AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC ->
                compareBy { values[it.id]?.remainingFraction }
            sortMode == AccountsSortMode.CLAUDE_AVAILABILITY -> compareBy {
                when (it.claudeStatus) {
                    ClaudeStatus.AVAILABLE -> 0
                    ClaudeStatus.RATE_LIMITED -> 1
                    ClaudeStatus.UNTESTED -> 2
                    ClaudeStatus.RESTRICTED -> 3
                }
            }
            sortMode == AccountsSortMode.EMAIL_ASC -> compareBy { it.email.lowercase() }
            else -> compareBy { it.email.lowercase() }
        }
        val usesQuota = sortMode != AccountsSortMode.CLAUDE_AVAILABILITY && sortMode != AccountsSortMode.EMAIL_ASC
        // 仅反转已知有效字段；未知/不可用、活动分层与稳定兜底均不受方向影响。
        val fieldOrder = compareBy<AccountInfo> {
            when {
                !usesQuota -> false
                isDefaultRoutingMode -> usableForPriority[it.id] != true
                else -> values[it.id] == null
            }
        }.then(if (direction == AccountsSortDirection.ASC) ascendingFieldOrder else ascendingFieldOrder.reversed())
        return list.sortedWith(
            // 失效账号（凭据过期/401）与风控受限账号一律沉底，不参与活跃与候选顺位竞争
            compareBy<AccountInfo> { quotas[it.id]?.isForbidden == true || it.isCredentialExpired(quotas[it.id]) }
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

    /** 真实分组按窗口优先；缺桶才回退原始模型，不借用卡片补齐的虚拟周额度。 */
    fun sortingQuota(
        snapshot: AccountQuotaSnapshot?,
        sortMode: AccountsSortMode,
        nowEpochSeconds: Long,
        targetFamily: String? = null
    ): ModelQuotaInfo? {
        if (snapshot == null) return null
        val family = targetFamily ?: when (sortMode) {
            AccountsSortMode.DEFAULT -> "gemini"
            AccountsSortMode.CLAUDE_PRIORITY -> "claude"
            else -> "gemini"
        }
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
            val groups = snapshot.groups.filter { it.family.equals(family, ignoreCase = true) }
                .flatMap { it.buckets }.filter { it.window == window }
            groups.ifEmpty {
                snapshot.models.filter {
                    it.window == window && (it.family.equals(family, ignoreCase = true) ||
                        (it.family.isNullOrBlank() && it.id.contains(family, ignoreCase = true)))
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

    private fun isEligibleForDisplayPriority(
        snapshot: AccountQuotaSnapshot?,
        family: String,
        thresholdPercent: Int,
        nowEpochSeconds: Long
    ): Boolean {
        if (snapshot == null || snapshot.isForbidden || snapshot.isError) return false
        val targetFamily = family.lowercase()
        val weekly = snapshot.weeklyQuotaForFamily(targetFamily)
        val fiveHourQuotas = snapshot.fiveHourQuotasForFamily(targetFamily)
        val allSlots = listOfNotNull(weekly) + fiveHourQuotas
        if (allSlots.isEmpty()) return false

        val hasExpiredReset = allSlots.any {
            val r = it.resetTimeEpochSeconds
            r != null && r <= nowEpochSeconds
        }
        if (hasExpiredReset) return false

        val hasFutureReset = allSlots.any {
            val r = it.resetTimeEpochSeconds
            r != null && r > nowEpochSeconds
        }
        if (!hasFutureReset) return false

        val hasPositiveRemaining = allSlots.any {
            it.remainingFraction.isFinite() && it.remainingFraction > 0.0 && it.remainingFraction <= 1.0 && it.percentage > 0
        }
        if (!hasPositiveRemaining) return false

        if (weekly == null) {
            val thresholdFraction = thresholdPercent.coerceAtLeast(0) / 100.0
            return fiveHourQuotas.all { quota ->
                val fraction = quota.remainingFraction
                !quota.isExhausted && quota.percentage > thresholdPercent &&
                        fraction.isFinite() && fraction in 0.0..1.0 &&
                        fraction > thresholdFraction
            }
        }

        return true
    }
}
