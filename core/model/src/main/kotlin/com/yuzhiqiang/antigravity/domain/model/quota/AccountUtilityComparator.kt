package com.yuzhiqiang.antigravity.domain.model.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import kotlin.math.ln

/**
 * 账号池选举比较器：纯函数式实现，用于挑选当前最该被消耗的账号。
 *
 * 核心目标是解决官方配额“到期不用直接清零”的浪费问题（Use-it-or-lose-it）。
 * 系统将配额余量与重置倒计时统一折算为单位时间的消耗紧迫度，优先把流量派发给
 * 即将重置且额度充裕的账号，抢在官方刷新前把可用额度用满。
 */
class AccountUtilityComparator(
    private val quotas: Map<String, AccountQuotaSnapshot>,
    family: String? = null,
    private val modelId: String? = null,
    private val quotaEvaluator: AccountQuotaEvaluator = AccountQuotaEvaluator(),
    private val tieBreakById: Boolean = true,
    val thresholdPercent: Int = AccountPoolRelayConfig.DEFAULT_CANDIDATE_MIN_PERCENT,
    nowEpochSecondsProvider: () -> Long = { System.currentTimeMillis() / 1000L }
) : Comparator<AccountInfo> {

    private val family: String? = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
    private val thresholdFraction = thresholdPercent / 100.0
    // 同一轮比较必须使用同一个时刻，避免跨重置边界时排序键发生变化。
    private val nowEpochSeconds = nowEpochSecondsProvider()

    private class AccountMetrics(
        val isNearDeath: Boolean,
        val isWeeklyUrgent: Boolean,
        val weeklyScore: Double,
        val weeklyResetSec: Long?,
        val isFiveHourUrgent: Boolean,
        val combinedScore: Double,
        val fiveHourScore: Double,
        val fiveHourResetSec: Long?,
        val weeklyFraction: Double,
        val fiveHourFraction: Double
    )

    private val metricsCache = java.util.concurrent.ConcurrentHashMap<String, AccountMetrics>()

    private fun getOrComputeMetrics(account: AccountInfo): AccountMetrics {
        return metricsCache.computeIfAbsent(account.id) {
            val nearDeath = isNearDeath(account)
            val weeklyUrgent = if (nearDeath) false else isWeeklyUrgent(account)
            val fiveHourUrgent = if (nearDeath) false else isFiveHourUrgent(account)
            val weeklyScore = if (nearDeath) 0.0 else getWeeklyUrgencyScore(account)
            val fiveHourScore = if (nearDeath) 0.0 else getFiveHourUrgencyScore(account)
            val combinedScore = if (nearDeath) 0.0 else getCombinedUrgencyScore(account)
            val weeklyResetSec = secondsUntilWeeklyReset(account)
            val fiveHourResetSec = secondsUntilFiveHourReset(account)
            val weeklyFrac = quotaEvaluator.getWeeklyFraction(quotas, account.id, family)
            val fiveHourFrac = quotaEvaluator.getFiveHourFraction(quotas, account.id, family, modelId)

            AccountMetrics(
                isNearDeath = nearDeath,
                isWeeklyUrgent = weeklyUrgent,
                weeklyScore = weeklyScore,
                weeklyResetSec = weeklyResetSec,
                isFiveHourUrgent = fiveHourUrgent,
                combinedScore = combinedScore,
                fiveHourScore = fiveHourScore,
                fiveHourResetSec = fiveHourResetSec,
                weeklyFraction = weeklyFrac,
                fiveHourFraction = fiveHourFrac
            )
        }
    }

    override fun compare(a: AccountInfo, b: AccountInfo): Int {
        val ma = getOrComputeMetrics(a)
        val mb = getOrComputeMetrics(b)

        // 1. 安全红线：当前模型族濒死账号 (<=5% 或已耗尽) 严格后置，一票否决 (B2)
        if (ma.isNearDeath != mb.isNearDeath) {
            return if (ma.isNearDeath) 1 else -1
        }

        // 若双方均处于濒死区，直接按常规配额比较保底
        if (ma.isNearDeath && mb.isNearDeath) {
            return compareNormalQuotas(a, b, ma, mb)
        }

        // 2. 周配额急迫临期抢占 (周倒计时 <= 24h 且余量 > 5%)
        if (ma.isWeeklyUrgent != mb.isWeeklyUrgent) {
            return if (ma.isWeeklyUrgent) -1 else 1
        }
        if (ma.isWeeklyUrgent && mb.isWeeklyUrgent) {
            if (ma.weeklyScore != mb.weeklyScore) {
                return mb.weeklyScore.compareTo(ma.weeklyScore)
            }
            val aSec = ma.weeklyResetSec ?: Long.MAX_VALUE
            val bSec = mb.weeklyResetSec ?: Long.MAX_VALUE
            val timeDiff = aSec.compareTo(bSec)
            if (timeDiff != 0) return timeDiff
        }

        // 3. 双窗口综合紧迫度冲刺 (5h 滚动窗口且有效)
        if (ma.isFiveHourUrgent != mb.isFiveHourUrgent) {
            return if (ma.isFiveHourUrgent) -1 else 1
        }
        if (ma.isFiveHourUrgent && mb.isFiveHourUrgent) {
            if (ma.combinedScore != mb.combinedScore) {
                return mb.combinedScore.compareTo(ma.combinedScore)
            }
            if (ma.fiveHourScore != mb.fiveHourScore) {
                return mb.fiveHourScore.compareTo(ma.fiveHourScore)
            }
            val aWeeklySec = ma.weeklyResetSec ?: Long.MAX_VALUE
            val bWeeklySec = mb.weeklyResetSec ?: Long.MAX_VALUE
            val weeklyDiff = aWeeklySec.compareTo(bWeeklySec)
            if (weeklyDiff != 0) return weeklyDiff

            val aSec = ma.fiveHourResetSec ?: Long.MAX_VALUE
            val bSec = mb.fiveHourResetSec ?: Long.MAX_VALUE
            val timeDiff = aSec.compareTo(bSec)
            if (timeDiff != 0) return timeDiff
        }

        // 4. 常规降级保底 (周额度高 -> 周倒计时短 -> 5h额度高)
        return compareNormalQuotas(a, b, ma, mb)
    }

    fun isNearDeath(account: AccountInfo): Boolean {
        val snapshot = quotas[account.id] ?: return true
        if (snapshot.isForbidden || snapshot.isError) return true

        val fiveHourFraction = quotaEvaluator.getFiveHourFraction(quotas, account.id, family, modelId)
        val weekly = getWeeklyQuota(snapshot, family)
        val fiveHour = getFiveHourQuota(snapshot, family, modelId)

        // 若没有任何有效 5h 且没有任何有效周配额，视作不可用/后置
        if (fiveHour == null && weekly == null) return true

        if (fiveHour != null) {
            val frac = if (fiveHour.isExhausted) 0.0 else fiveHour.remainingFraction
            if (!frac.isFinite() || frac !in 0.0..1.0 || fiveHour.isExhausted || fiveHour.percentage <= thresholdPercent || fiveHourFraction <= thresholdFraction + 0.00001) {
                return true
            }
        } else if (fiveHourFraction <= thresholdFraction + 0.00001 && weekly == null) {
            return true
        }

        if (weekly != null) {
            val weeklyFraction = if (weekly.isExhausted) 0.0 else weekly.remainingFraction
            if (!weeklyFraction.isFinite() || weeklyFraction !in 0.0..1.0 || weeklyFraction <= thresholdFraction + 0.00001 || weekly.isExhausted || weekly.percentage <= thresholdPercent) {
                return true
            }
        }

        return false
    }

    fun isWeeklyUrgent(account: AccountInfo): Boolean {
        if (isNearDeath(account)) return false
        val snapshot = quotas[account.id] ?: return false
        val weekly = getWeeklyQuota(snapshot, family) ?: return false
        if (weekly.isExhausted || weekly.percentage <= thresholdPercent) return false
        val sec = getSecondsUntilReset(weekly) ?: return false
        return sec in 1..86400L
    }

    fun isFiveHourUrgent(account: AccountInfo): Boolean {
        if (isNearDeath(account)) return false
        val snapshot = quotas[account.id] ?: return false
        val fiveHour = getFiveHourQuota(snapshot, family, modelId) ?: return false
        if (fiveHour.isExhausted) return false
        if (fiveHour.percentage <= thresholdPercent) return false
        val sec = getSecondsUntilReset(fiveHour) ?: return false
        // 5 小时时钟有效且处于 5h 滚动窗口内 (全周期平滑评分，无硬编码阻断)
        if (sec !in 1..18000L) return false
        // 尾声满额保护：最后 30 分钟 (1800秒) 且余量 >= 90%，无需抢占冲刺
        if (sec <= 1800L && fiveHour.percentage >= 90) return false
        return true
    }

    fun getWeeklyUrgencyScore(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val weekly = getWeeklyQuota(snapshot, family) ?: return 0.0
        val sec = getSecondsUntilReset(weekly) ?: return 0.0
        if (sec <= 0L) return 0.0
        val fraction = if (weekly.isExhausted) 0.0 else weekly.remainingFraction
        if (!fraction.isFinite() || fraction !in 0.0..1.0) return 0.0
        // 百分制基准得分：以周临期 24 小时为基准，折算为每天需消耗的配额百分比 (Daily Burn Rate %)
        return (fraction * 100.0 * 86400.0) / maxOf(sec, 60L).toDouble()
    }

    fun getFiveHourUrgencyScore(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val fiveHour = getFiveHourQuota(snapshot, family, modelId) ?: return 0.0
        val sec = getSecondsUntilReset(fiveHour) ?: return 0.0
        if (sec <= 0L) return 0.0
        val fiveHourFraction = if (fiveHour.isExhausted) 0.0 else fiveHour.remainingFraction
        if (!fiveHourFraction.isFinite() || fiveHourFraction !in 0.0..1.0) return 0.0
        // 百分制基准得分：折算为每小时需消耗的配额百分比 (Hourly Burn Rate %)
        return (fiveHourFraction * 100.0 * 3600.0) / maxOf(sec, 60L).toDouble()
    }

    /**
     * 双窗口综合紧迫度得分：
     * 结合物理事实（周额度的 13% 大约对应 1 个 5h 满桶），彻底去掉生硬的 20% 固定档位：
     * 1. 若周配额已被严重透支 (< 13%，不足 1 个 5h 满桶)，对 5h 冲刺分做容量调制，保护单号周预算不被过早榨干；
     * 2. 若周配额充裕 (>= 13%)，5h 紧迫分与周消耗压力平滑连续叠加，使临期周配额自然优先消耗。
     */
    fun getCombinedUrgencyScore(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val fiveHourScore = getFiveHourUrgencyScore(account)
        val weekly = getWeeklyQuota(snapshot, family) ?: return fiveHourScore
        val weeklyScore = getWeeklyUrgencyScore(account)
        val weeklyFraction = if (weekly.isExhausted) 0.0 else weekly.remainingFraction
        if (!weeklyFraction.isFinite() || weeklyFraction <= 0.0) return 0.0

        return if (weeklyFraction < AccountQuotaSnapshot.WEEKLY_TO_FIVE_HOUR_RATIO) {
            fiveHourScore * 0.2 + weeklyScore
        } else {
            fiveHourScore + weeklyScore * 1.5
        }
    }

    /**
     * 诊断指定账号的紧迫性评分与选举状态归属，供 Debug 日志与开发者模式监控面板统一消费。
     * 所有对外诊断得分经对数归一化映射到 0.0 .. 100.0 展示区间，得分越高表示越紧迫。
     */
    fun diagnose(account: AccountInfo): AccountUrgencyDiagnosis {
        val nearDeath = isNearDeath(account)
        val weeklyUrgent = !nearDeath && isWeeklyUrgent(account)
        val fiveHourUrgent = !nearDeath && !weeklyUrgent && isFiveHourUrgent(account)
        // 对数归一化：将原始 burn-rate 得分（可能超过 100）映射到 0..100 展示区间，
        // 保留不同账号之间的区分度，同时不影响比较器的排序行为。
        val weeklyScore = AccountUrgencyDiagnosis.normalizeForDisplay(getWeeklyUrgencyScore(account))
        val fiveHourScore = AccountUrgencyDiagnosis.normalizeForDisplay(getFiveHourUrgencyScore(account))
        val combinedScore = AccountUrgencyDiagnosis.normalizeForDisplay(getCombinedUrgencyScore(account))
        val weeklySec = secondsUntilWeeklyReset(account)
        val fiveHourSec = secondsUntilFiveHourReset(account)

        val tier = when {
            nearDeath -> AccountUrgencyDiagnosis.UrgencyTier.NEAR_DEATH
            weeklyUrgent -> AccountUrgencyDiagnosis.UrgencyTier.WEEKLY_URGENT
            fiveHourUrgent -> AccountUrgencyDiagnosis.UrgencyTier.FIVE_HOUR_SPRINT
            else -> AccountUrgencyDiagnosis.UrgencyTier.NORMAL
        }

        val desc = when (tier) {
            AccountUrgencyDiagnosis.UrgencyTier.NEAR_DEATH -> "账号处于不可用区（余量不足或已被限流/风控），降级后置"
            AccountUrgencyDiagnosis.UrgencyTier.WEEKLY_URGENT -> "周配额处于 24h 临期窗口，按周紧迫度抢占消耗 (周紧迫分: ${AccountUrgencyDiagnosis.formatScore(weeklyScore)}分, 综合: ${AccountUrgencyDiagnosis.formatScore(combinedScore)}分)"
            AccountUrgencyDiagnosis.UrgencyTier.FIVE_HOUR_SPRINT -> "处于双窗口滚动冲刺 (综合紧迫分: ${AccountUrgencyDiagnosis.formatScore(combinedScore)}分, 5h分: ${AccountUrgencyDiagnosis.formatScore(fiveHourScore)}分, 周分: ${AccountUrgencyDiagnosis.formatScore(weeklyScore)}分)"
            AccountUrgencyDiagnosis.UrgencyTier.NORMAL -> "无临期紧迫需求，按常规配额余量与重置时间降级调度 (综合分: ${AccountUrgencyDiagnosis.formatScore(combinedScore)}分)"
        }

        return AccountUrgencyDiagnosis(
            accountId = account.id,
            email = account.email,
            isNearDeath = nearDeath,
            isWeeklyUrgent = weeklyUrgent,
            isFiveHourUrgent = fiveHourUrgent,
            weeklyScore = weeklyScore,
            fiveHourScore = fiveHourScore,
            combinedScore = combinedScore,
            weeklyResetSec = weeklySec,
            fiveHourResetSec = fiveHourSec,
            tier = tier,
            description = desc
        )
    }

    private fun getWeeklyFraction(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val weekly = getWeeklyQuota(snapshot, family) ?: return 1.0
        val frac = if (weekly.isExhausted) 0.0 else weekly.remainingFraction
        return if (frac.isFinite() && frac in 0.0..1.0) frac else 0.0
    }

    fun secondsUntilWeeklyReset(account: AccountInfo): Long? {
        val snapshot = quotas[account.id] ?: return null
        val weekly = getWeeklyQuota(snapshot, family) ?: return null
        return getSecondsUntilReset(weekly)
    }

    fun secondsUntilFiveHourReset(account: AccountInfo): Long? {
        val snapshot = quotas[account.id] ?: return null
        val fiveHour = getFiveHourQuota(snapshot, family, modelId) ?: return null
        return getSecondsUntilReset(fiveHour)
    }

    private fun getSecondsUntilReset(quota: ModelQuotaInfo): Long? {
        val resetSec = quota.resetTimeEpochSeconds
        if (resetSec != null) {
            val diff = resetSec - nowEpochSeconds
            return if (diff > 0L) diff else 0L
        }
        return null
    }

    private fun getWeeklyQuota(snapshot: AccountQuotaSnapshot, family: String?): ModelQuotaInfo? {
        val targetFamily = family?.lowercase()
        if (targetFamily != null) {
            // 严格只返回指定模型族的周配额，严禁跨族 fallback 泄露！
            return snapshot.weeklyQuotaForFamily(targetFamily)
        }
        return snapshot.weeklyQuotas().firstOrNull()
    }

    private fun getFiveHourQuota(snapshot: AccountQuotaSnapshot, family: String?, modelId: String?): ModelQuotaInfo? {
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        val candidates = if (targetFamily != null) {
            // 严格只返回指定模型族的 5 小时配额，严禁跨族 fallback 泄露！
            snapshot.fiveHourQuotasForFamily(targetFamily, modelId)
        } else {
            snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        }
        return candidates.minWithOrNull(
            compareBy<ModelQuotaInfo> { if (it.isExhausted) 0.0 else it.remainingFraction }
                .thenBy { it.resetTimeEpochSeconds ?: Long.MAX_VALUE }
        )
    }

    private fun compareNormalQuotas(a: AccountInfo, b: AccountInfo, ma: AccountMetrics? = null, mb: AccountMetrics? = null): Int {
        val aMetrics = ma ?: getOrComputeMetrics(a)
        val bMetrics = mb ?: getOrComputeMetrics(b)

        val aWeekly = aMetrics.weeklyFraction
        val bWeekly = bMetrics.weeklyFraction
        if (aWeekly != bWeekly) {
            return bWeekly.compareTo(aWeekly)
        }
        // 周余量打平时：优先考虑周重置时间（越早重置越优先开荒消耗）
        val aWeeklySec = aMetrics.weeklyResetSec?.takeIf { it > 0L } ?: Long.MAX_VALUE
        val bWeeklySec = bMetrics.weeklyResetSec?.takeIf { it > 0L } ?: Long.MAX_VALUE
        val weeklyTimeDiff = aWeeklySec.compareTo(bWeeklySec)
        if (weeklyTimeDiff != 0) return weeklyTimeDiff

        val a5h = aMetrics.fiveHourFraction
        val b5h = bMetrics.fiveHourFraction
        if (a5h != b5h) {
            return b5h.compareTo(a5h)
        }

        val a5hSec = aMetrics.fiveHourResetSec?.takeIf { it > 0L } ?: Long.MAX_VALUE
        val b5hSec = bMetrics.fiveHourResetSec?.takeIf { it > 0L } ?: Long.MAX_VALUE
        val fiveHourTimeDiff = a5hSec.compareTo(b5hSec)
        if (fiveHourTimeDiff != 0) return fiveHourTimeDiff

        return if (tieBreakById) a.id.compareTo(b.id) else 0
    }

    companion object {
        fun ClaudeStatus.priorityRank(): Int = when (this) {
            ClaudeStatus.AVAILABLE -> 3
            ClaudeStatus.UNTESTED -> 2
            ClaudeStatus.RATE_LIMITED -> 1
            ClaudeStatus.RESTRICTED -> 0
        }
    }
}

/**
 * 账号紧迫性评分与选举梯队诊断信息，用于在 Debug 模式与开发者面板中可视化呈现。
 */
data class AccountUrgencyDiagnosis(
    val accountId: String,
    val email: String,
    val isNearDeath: Boolean,
    val isWeeklyUrgent: Boolean,
    val isFiveHourUrgent: Boolean,
    val weeklyScore: Double,
    val fiveHourScore: Double,
    val combinedScore: Double = 0.0,
    val weeklyResetSec: Long?,
    val fiveHourResetSec: Long?,
    val tier: UrgencyTier,
    val description: String
) {
    enum class UrgencyTier(val label: String, val shortLabel: String) {
        NEAR_DEATH("不可用(一票否决)", "不可用"),
        WEEKLY_URGENT("周临期抢占", "周临期"),
        FIVE_HOUR_SPRINT("滚动冲刺", "冲刺"),
        NORMAL("常规保底", "常规")
    }

    fun formattedWeeklyScore(): String = formatScore(weeklyScore)
    fun formattedFiveHourScore(): String = formatScore(fiveHourScore)
    fun formattedCombinedScore(): String = formatScore(combinedScore)

    /**
     * 适用于单行徽章/状态展示的主导得分
     */
    fun primaryScoreSummary(): String = when (tier) {
        UrgencyTier.NEAR_DEATH -> "不可用"
        else -> "${formattedCombinedScore()}分"
    }

    fun debugSummary(): String = buildString {
        append("[${tier.label}] ")
        when (tier) {
            UrgencyTier.NEAR_DEATH -> append("余量不足或风控不可用，一票否决后置")
            UrgencyTier.WEEKLY_URGENT -> append("周配额24h临期抢占 (综合分=${formattedCombinedScore()}分, 周紧迫分=${formattedWeeklyScore()}分, 5h紧迫分=${formattedFiveHourScore()}分, 重置倒计时: ${weeklyResetSec ?: 0}s)")
            UrgencyTier.FIVE_HOUR_SPRINT -> append("双窗口冲刺 (综合紧迫分=${formattedCombinedScore()}分, 5h分=${formattedFiveHourScore()}分, 周分=${formattedWeeklyScore()}分, 5h倒计时: ${fiveHourResetSec ?: 0}s)")
            UrgencyTier.NORMAL -> append("常规保底 (综合分=${formattedCombinedScore()}分, 5h分=${formattedFiveHourScore()}分, 周倒计时: ${weeklyResetSec ?: 0}s, 5h倒计时: ${fiveHourResetSec ?: 0}s)")
        }
    }

    companion object {
        /**
         * 对数归一化的参考锚点：原始分等于此值时映射为 100.0。
         *
         * 典型范围参考：
         * - FIVE_HOUR_SPRINT 综合分原始值约 70~150 → 归一化后约 85~100
         * - WEEKLY_URGENT 综合分原始值约 100~200+ → 归一化后约 92~100
         * - NORMAL 综合分原始值约 0~50 → 归一化后约 0~78
         */
        private const val DISPLAY_SCORE_REF_POINT = 150.0

        /**
         * 将原始 burn-rate 得分映射到 0..100 展示区间。
         * 使用对数函数压缩无限域，保证不同原始值在展示区间内可区分。
         * 排序比较器不使用此函数，仅供 [diagnose] 的可视化输出。
         */
        fun normalizeForDisplay(rawScore: Double): Double {
            if (rawScore <= 0.0) return 0.0
            val normalized = 100.0 * ln(1.0 + rawScore) / ln(1.0 + DISPLAY_SCORE_REF_POINT)
            return normalized.coerceIn(0.0, 100.0)
        }

        fun formatScore(score: Double): String {
            if (score <= 0.0) return "0.0"
            return String.format(java.util.Locale.US, "%.1f", score.coerceIn(0.0, 100.0))
        }
    }
}

