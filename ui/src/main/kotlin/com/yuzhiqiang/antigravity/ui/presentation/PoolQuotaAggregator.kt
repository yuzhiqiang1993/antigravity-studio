package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import kotlin.math.roundToInt

/**
 * 账号池单周期配额聚合统计数据（例如 Gemini 5 小时、Gemini 周配额）
 */
data class PoolWindowQuota(
    val remainingPercentSum: Int,   // 累加剩余百分比（例如 762，代表 762%）
    val maxPercentSum: Int,         // 满额基数百分比（例如 1600，代表 1600%）
    val overallPercentage: Int,     // 综合水位百分比（0..100，例如 48）
    val validAccountCount: Int,     // 已获取该周期配额的样本账号数（例如 16）
    val exhaustedAccountCount: Int  // 额度已耗尽（<= 0%）的账号数
)

/**
 * 账号池单模型族配额聚合汇总（Gemini / Claude）
 */
data class PoolFamilyQuotaSummary(
    val family: String,             // "gemini" / "claude"
    val label: String,              // "Gemini" / "Claude"
    val fiveHour: PoolWindowQuota?,
    val weekly: PoolWindowQuota?,
    val effectiveCapacity: PoolWindowQuota? = null
)

/**
 * 账号池配额聚合计算器
 * 仅根据已获取的配额快照计算平均余量；未知和获取失败的账号不参与样本。
 */
object PoolQuotaAggregator {

    fun calculate(
        accounts: List<AccountInfo>,
        quotas: Map<String, AccountQuotaSnapshot>,
        excludedAccountIds: Set<String> = emptySet()
    ): List<PoolFamilyQuotaSummary> {
        // 凭据失效账号已退出调度池，其历史配额不再计入池总水位
        val targetAccounts = accounts.filter {
            AccountPoolMembership.isMember(it, quotas[it.id], excludedAccountIds)
        }
        if (targetAccounts.isEmpty()) return emptyList()

        return listOfNotNull(
            calculateFamily("gemini", "Gemini", targetAccounts, quotas),
            calculateFamily("claude", "Claude", targetAccounts, quotas)
        )
    }

    private fun calculateFamily(
        family: String,
        label: String,
        accounts: List<AccountInfo>,
        quotas: Map<String, AccountQuotaSnapshot>
    ): PoolFamilyQuotaSummary? {
        var fiveHourRemainingSum = 0
        var fiveHourValidAccounts = 0
        var fiveHourExhaustedAccounts = 0

        var weeklyRemainingSum = 0
        var weeklyValidAccounts = 0
        var weeklyExhaustedAccounts = 0

        var effectiveRemainingSum = 0
        var effectiveValidAccounts = 0
        var effectiveExhaustedAccounts = 0

        for (acc in accounts) {
            val snapshot = quotas[acc.id]

            if (snapshot == null || snapshot.isForbidden || snapshot.isError) continue

            val buckets = if (snapshot.groups.isNotEmpty()) {
                snapshot.groups.firstOrNull { it.family.equals(family, ignoreCase = true) }?.buckets.orEmpty()
            } else {
                snapshot.models.filter {
                    it.family.equals(family, ignoreCase = true) || it.id.contains(family, ignoreCase = true)
                }
            }
            val fiveHourBucket = buckets.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }
            val weeklyBucket = buckets.firstOrNull { it.window == QuotaWindow.WEEKLY }

            if (fiveHourBucket != null) {
                val pct = fiveHourBucket.percentage.coerceIn(0, 100)
                fiveHourRemainingSum += pct
                fiveHourValidAccounts += 1
                if (pct <= 0 || fiveHourBucket.isExhausted) {
                    fiveHourExhaustedAccounts += 1
                }
            }

            if (weeklyBucket != null) {
                val pct = weeklyBucket.percentage.coerceIn(0, 100)
                weeklyRemainingSum += pct
                weeklyValidAccounts += 1
                if (pct <= 0 || weeklyBucket.isExhausted) {
                    weeklyExhaustedAccounts += 1
                }
            }

            // 计算有效可调度 5 小时容量：
            // 周额度耗尽的账号被硬性门控锁死，无法输出算力，其有效容量贡献为 0；
            // 只要周额度 > 0，实打实按其自身 5 小时额度计入，绝不与周额度折算混用。
            if (fiveHourBucket != null || weeklyBucket != null) {
                val isWeeklyExhausted = weeklyBucket != null && (weeklyBucket.percentage <= 0 || weeklyBucket.isExhausted)
                val rawFiveHourPct = fiveHourBucket?.percentage?.coerceIn(0, 100) ?: 100
                val effectiveContribution = if (isWeeklyExhausted) 0 else rawFiveHourPct

                effectiveRemainingSum += effectiveContribution
                effectiveValidAccounts += 1
                if (effectiveContribution <= 0 || isWeeklyExhausted || (fiveHourBucket != null && fiveHourBucket.isExhausted)) {
                    effectiveExhaustedAccounts += 1
                }
            }
        }

        if (fiveHourValidAccounts == 0 && weeklyValidAccounts == 0) {
            return null
        }

        val fiveHourQuota = if (fiveHourValidAccounts > 0) {
            val maxPct = fiveHourValidAccounts * 100
            val overall = if (maxPct > 0) {
                ((fiveHourRemainingSum.toDouble() / maxPct.toDouble()) * 100).roundToInt().coerceIn(0, 100)
            } else 0
            PoolWindowQuota(
                remainingPercentSum = fiveHourRemainingSum,
                maxPercentSum = maxPct,
                overallPercentage = overall,
                validAccountCount = fiveHourValidAccounts,
                exhaustedAccountCount = fiveHourExhaustedAccounts
            )
        } else null

        val weeklyQuota = if (weeklyValidAccounts > 0) {
            val maxPct = weeklyValidAccounts * 100
            val overall = if (maxPct > 0) {
                ((weeklyRemainingSum.toDouble() / maxPct.toDouble()) * 100).roundToInt().coerceIn(0, 100)
            } else 0
            PoolWindowQuota(
                remainingPercentSum = weeklyRemainingSum,
                maxPercentSum = maxPct,
                overallPercentage = overall,
                validAccountCount = weeklyValidAccounts,
                exhaustedAccountCount = weeklyExhaustedAccounts
            )
        } else null

        val effectiveQuota = if (effectiveValidAccounts > 0) {
            val maxPct = effectiveValidAccounts * 100
            val overall = if (maxPct > 0) {
                ((effectiveRemainingSum.toDouble() / maxPct.toDouble()) * 100).roundToInt().coerceIn(0, 100)
            } else 0
            PoolWindowQuota(
                remainingPercentSum = effectiveRemainingSum,
                maxPercentSum = maxPct,
                overallPercentage = overall,
                validAccountCount = effectiveValidAccounts,
                exhaustedAccountCount = effectiveExhaustedAccounts
            )
        } else null

        return PoolFamilyQuotaSummary(
            family = family,
            label = label,
            fiveHour = fiveHourQuota,
            weekly = weeklyQuota,
            effectiveCapacity = effectiveQuota
        )
    }
}
