package com.yuzhiqiang.antigravity.domain.model.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import kotlin.math.floor

/**
 * 会话隔离与负载均衡的配额效用比较器，也为诊断面板提供双窗口配额诊断。
 *
 * 核心目标是解决官方配额“到期不用直接清零”的浪费问题（Use-it-or-lose-it）。
 * 故障转移与重置优先使用 WeeklyResetPriorityComparator，并不依赖本比较器的综合分。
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

        // 1. 安全红线：濒死账号严格后置（一票否决）
        if (ma.isNearDeath != mb.isNearDeath) {
            return if (ma.isNearDeath) 1 else -1
        }
        if (ma.isNearDeath && mb.isNearDeath) {
            return compareNormalQuotas(a, b, ma, mb)
        }

        // 2. 调度核心导向：若两账号均有周配额且到期时间不同，周重置时间更早的账号优先消耗以防周配额浪费
        val aWeeklySec = ma.weeklyResetSec
        val bWeeklySec = mb.weeklyResetSec
        if (aWeeklySec != null && bWeeklySec != null && aWeeklySec > 0L && bWeeklySec > 0L && aWeeklySec != bWeeklySec) {
            return aWeeklySec.compareTo(bWeeklySec)
        }

        // 3. 纯综合分排序：分高者优先（周重置时间相同或无周配额限制时）
        val scoreDiff = mb.combinedScore.compareTo(ma.combinedScore)
        if (scoreDiff != 0) return scoreDiff

        // 4. 综合分相同时的兜底：周重置早的优先 → 5h重置早的优先 → id
        val aWeeklyFallback = ma.weeklyResetSec ?: Long.MAX_VALUE
        val bWeeklyFallback = mb.weeklyResetSec ?: Long.MAX_VALUE
        val weeklyDiff = aWeeklyFallback.compareTo(bWeeklyFallback)
        if (weeklyDiff != 0) return weeklyDiff

        val a5hSec = ma.fiveHourResetSec ?: Long.MAX_VALUE
        val b5hSec = mb.fiveHourResetSec ?: Long.MAX_VALUE
        val fiveHourDiff = a5hSec.compareTo(b5hSec)
        if (fiveHourDiff != 0) return fiveHourDiff

        // 5. 兜底：综合分与重置时间均相同时，按剩余配额余量比较
        return compareNormalQuotas(a, b, ma, mb)
    }

    fun isNearDeath(account: AccountInfo): Boolean {
        if (account.isCredentialExpired(quotas[account.id])) return true
        val snapshot = quotas[account.id] ?: return true
        if (snapshot.isForbidden || snapshot.isError) return true

        val fiveHourFraction = quotaEvaluator.getFiveHourFraction(quotas, account.id, family, modelId)
        val weekly = getWeeklyQuota(snapshot, family)
        val fiveHour = getFiveHourQuota(snapshot, family, modelId)

        // 若没有任何有效 5h 且没有任何有效周配额，视作不可用/后置
        if (fiveHour == null && weekly == null) return true

        if (fiveHour != null) {
            val frac = if (fiveHour.isExhausted) 0.0 else fiveHour.remainingFraction
            if (!frac.isFinite() || frac !in 0.0..1.0 || fiveHour.isExhausted || fiveHour.percentage <= thresholdPercent || fiveHourFraction <= thresholdFraction) {
                return true
            }
        } else if (fiveHourFraction <= thresholdFraction + 0.00001 && weekly == null) {
            return true
        }

        if (weekly != null) {
            val weeklyFraction = if (weekly.isExhausted) 0.0 else weekly.remainingFraction
            if (!weeklyFraction.isFinite() || weeklyFraction !in 0.0..1.0 || weekly.isExhausted || weekly.percentage <= 0 || weeklyFraction <= 0.0) {
                return true
            }
        }

        return false
    }

    fun isWeeklyUrgent(account: AccountInfo): Boolean {
        if (isNearDeath(account)) return false
        val snapshot = quotas[account.id] ?: return false
        val weekly = getWeeklyQuota(snapshot, family) ?: return false
        if (weekly.isExhausted || weekly.percentage <= 0 || !weekly.remainingFraction.isFinite() || weekly.remainingFraction <= 0.0) return false
        val sec = getSecondsUntilReset(weekly) ?: return false
        return sec in 1..86400L
    }

    fun isFiveHourUrgent(account: AccountInfo): Boolean {
        if (isNearDeath(account)) return false
        val snapshot = quotas[account.id] ?: return false
        val fiveHour = getFiveHourQuota(snapshot, family, modelId) ?: return false
        if (fiveHour.isExhausted) return false
        if (fiveHour.percentage <= thresholdPercent || fiveHour.remainingFraction <= thresholdFraction) return false
        val sec = getSecondsUntilReset(fiveHour) ?: return false
        // 5 小时时钟有效且处于 5h 滚动窗口内 (全周期平滑评分，无硬编码阻断)
        return sec in 1..18000L
    }

    fun getWeeklyUrgencyScore(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val weekly = getWeeklyQuota(snapshot, family) ?: return 0.0
        val sec = getSecondsUntilReset(weekly) ?: return 0.0
        if (sec <= 0L) return 0.0
        val fraction = if (weekly.isExhausted) 0.0 else weekly.remainingFraction
        if (!fraction.isFinite() || weekly.isExhausted || weekly.percentage <= 0 || fraction <= 0.0) return 0.0
        // 百分制基准得分：以周临期 24 小时为基准，折算为每天需消耗的配额百分比 (Daily Burn Rate %)，周重置越早紧迫度越高
        return (100.0 * 86400.0) / maxOf(sec, 60L).toDouble()
    }

    fun getFiveHourUrgencyScore(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val fiveHour = getFiveHourQuota(snapshot, family, modelId) ?: return 0.0
        val sec = getSecondsUntilReset(fiveHour) ?: return 0.0
        if (sec <= 0L) return 0.0
        val fiveHourFraction = if (fiveHour.isExhausted) 0.0 else fiveHour.remainingFraction
        if (!fiveHourFraction.isFinite() || fiveHourFraction !in 0.0..1.0) return 0.0
        // 百分制基准得分：折算为每小时需消耗的配额百分比 (Hourly Burn Rate %)，全周期平滑评分无硬编码阻尼
        return (fiveHourFraction * 100.0 * 3600.0) / maxOf(sec, 60L).toDouble()
    }

    /**
     * 双窗口综合紧迫度得分：
     * 极简透明实现：以周重置临期为优先牵引（周重置早的享有更高权重），5 小时配额平滑补充。
     * 保证周额度最早重置的账号必然具有最高优先级。
     */
    fun getCombinedUrgencyScore(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val fiveHourScore = getFiveHourUrgencyScore(account)
        val weekly = getWeeklyQuota(snapshot, family) ?: return fiveHourScore
        val weeklyScore = getWeeklyUrgencyScore(account)
        val weeklyFraction = if (weekly.isExhausted) 0.0 else weekly.remainingFraction
        if (!weeklyFraction.isFinite() || weekly.isExhausted || weekly.percentage <= 0 || weeklyFraction <= 0.0) return 0.0

        return fiveHourScore + weeklyScore * WEEKLY_WEIGHT_MULTIPLIER
    }

    /** 诊断账号配额状态；周重置优先分单独对应故障转移与重置优先的排序依据。 */
    fun diagnose(account: AccountInfo): AccountUrgencyDiagnosis {
        val nearDeath = isNearDeath(account)
        val weeklyUrgent = !nearDeath && isWeeklyUrgent(account)
        val fiveHourUrgent = !nearDeath && !weeklyUrgent && isFiveHourUrgent(account)
        // 其余分数保留给会话隔离和负载均衡的诊断；周重置优先分单独根据周倒计时计算。
        val weeklyScore = AccountUrgencyDiagnosis.normalizeForDisplay(getWeeklyUrgencyScore(account))
        val fiveHourScore = AccountUrgencyDiagnosis.normalizeForDisplay(getFiveHourUrgencyScore(account))
        val combinedScore = AccountUrgencyDiagnosis.normalizeForDisplay(getCombinedUrgencyScore(account))
        val snapshot = quotas[account.id]
        val isCredentialExpired = account.isCredentialExpired(snapshot)
        val weeklyQuota = snapshot?.let { getWeeklyQuota(it, family) }
        val fiveHourQuota = snapshot?.let { getFiveHourQuota(it, family, modelId) }
        val isWeeklyQuotaExhausted = weeklyQuota != null &&
                (weeklyQuota.isExhausted || weeklyQuota.percentage <= 0 || weeklyQuota.remainingFraction <= 0.0)
        val isFiveHourQuotaExhausted = fiveHourQuota != null &&
                (fiveHourQuota.isExhausted || fiveHourQuota.percentage <= 0 || fiveHourQuota.remainingFraction <= 0.0)
        val isQuotaExhausted = isWeeklyQuotaExhausted || isFiveHourQuotaExhausted
        val weeklySec = secondsUntilWeeklyReset(account)
        val fiveHourSec = secondsUntilFiveHourReset(account)

        val tier = when {
            nearDeath -> AccountUrgencyDiagnosis.UrgencyTier.NEAR_DEATH
            weeklyUrgent -> AccountUrgencyDiagnosis.UrgencyTier.WEEKLY_URGENT
            fiveHourUrgent -> AccountUrgencyDiagnosis.UrgencyTier.FIVE_HOUR_SPRINT
            else -> AccountUrgencyDiagnosis.UrgencyTier.NORMAL
        }

        val desc = when (tier) {
            AccountUrgencyDiagnosis.UrgencyTier.NEAR_DEATH -> when {
                isCredentialExpired -> "账号登录凭据已失效，无法继续拉取配额；请在 Antigravity 中重新登录，或在 Studio 中重新授权该账号。"
                isWeeklyQuotaExhausted -> "周额度已耗尽（0%），已触发切号；故障转移与重置优先会跳过该账号。"
                isFiveHourQuotaExhausted -> "5 小时额度已耗尽（0%），已触发切号；故障转移与重置优先会跳过该账号。"
                else -> "配额数据不可用或 5 小时余量低于准入阈值；故障转移与重置优先会跳过该账号。"
            }
            AccountUrgencyDiagnosis.UrgencyTier.WEEKLY_URGENT -> "周配额重置时间较近；故障转移与重置优先按周重置时间排序，5 小时余量只用于资格判断。"
            AccountUrgencyDiagnosis.UrgencyTier.FIVE_HOUR_SPRINT -> "5 小时窗口重置时间较近；该窗口的分值不参与故障转移与重置优先排序，只用于资格判断。"
            AccountUrgencyDiagnosis.UrgencyTier.NORMAL -> "账号配额状态正常；满足资格的账号按周重置时间排序，越早重置越优先。"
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
            description = desc,
            isWeeklyQuotaExhausted = isQuotaExhausted,
            isCredentialExpired = isCredentialExpired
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
        const val WEEKLY_WEIGHT_MULTIPLIER = 1.5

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
    val description: String,
    val isWeeklyQuotaExhausted: Boolean = false,
    val isCredentialExpired: Boolean = false
) {
    enum class UrgencyTier(val label: String, val shortLabel: String) {
        NEAR_DEATH("低于阈值(一票否决)", "低于阈值"),
        WEEKLY_URGENT("周临期抢占", "周临期"),
        FIVE_HOUR_SPRINT("滚动冲刺", "冲刺"),
        NORMAL("常规保底", "常规")
    }

    fun formattedWeeklyScore(): String = formatScore(weeklyScore)
    fun formattedFiveHourScore(): String = formatScore(fiveHourScore)
    fun formattedCombinedScore(): String = formatScore(combinedScore)
    val weeklyResetPriorityScore: Double?
        get() = WeeklyResetPriority.score(weeklyResetSec)

    fun formattedWeeklyResetPriorityScore(): String =
        weeklyResetPriorityScore?.let(::formatScore) ?: "—"

    fun unavailableBadgeText(isEnglish: Boolean = false): String =
        when {
            isCredentialExpired -> if (isEnglish) "Account Expired" else "账号失效"
            isWeeklyQuotaExhausted -> if (isEnglish) "Exhausted" else "额度耗尽"
            else -> if (isEnglish) "Below Threshold" else "低于阈值"
        }

    /**
     * 面向用户的不可用原因短语（release 模式用）
     */
    fun unavailableReason(isEnglish: Boolean = false): String? {
        if (!isNearDeath) return null
        return when {
            isCredentialExpired -> if (isEnglish) "Account expired" else "账号已失效"
            isWeeklyQuotaExhausted -> if (isEnglish) "Weekly quota exhausted" else "周额度耗尽"
            else -> if (isEnglish) "Below threshold" else "额度不足"
        }
    }

    /**
     * 适用于单行徽章/状态展示的主导得分
     */
    fun primaryScoreSummary(isEnglish: Boolean = false): String = when (tier) {
        UrgencyTier.NEAR_DEATH -> unavailableBadgeText(isEnglish)
        else -> if (isEnglish) "${formattedCombinedScore()} pts" else "${formattedCombinedScore()}分"
    }


    fun debugSummary(): String = buildString {
        append("[${tier.label}] ")
        when (tier) {
            UrgencyTier.NEAR_DEATH -> append("余量低于阈值或风控受限，一票否决后置")
            UrgencyTier.WEEKLY_URGENT -> append("周配额24h临期抢占 (综合分=${formattedCombinedScore()}分, 周紧迫分=${formattedWeeklyScore()}分, 5h紧迫分=${formattedFiveHourScore()}分, 重置倒计时: ${weeklyResetSec ?: 0}s)")
            UrgencyTier.FIVE_HOUR_SPRINT -> append("双窗口冲刺 (综合紧迫分=${formattedCombinedScore()}分, 5h分=${formattedFiveHourScore()}分, 周分=${formattedWeeklyScore()}分, 5h倒计时: ${fiveHourResetSec ?: 0}s)")
            UrgencyTier.NORMAL -> append("常规保底 (综合分=${formattedCombinedScore()}分, 5h分=${formattedFiveHourScore()}分, 周倒计时: ${weeklyResetSec ?: 0}s, 5h倒计时: ${fiveHourResetSec ?: 0}s)")
        }
    }

    companion object {
        /**
         * 开放式紧迫度指数：打破人造 100 分天花板与对数压缩，真实反映单位时间消耗压力。
         * 计算出来是多少分就展示多少分，周临期与常规梯次一目了然。
         */
        fun normalizeForDisplay(rawScore: Double): Double {
            return if (rawScore <= 0.0) 0.0 else rawScore
        }

        fun formatScore(score: Double): String {
            if (score <= 0.0) return "0.0"
            return if (score >= 1000.0) {
                formatRounded(score)
            } else {
                formatFixed(score, 1)
            }
        }

        /** 固定点号小数分隔，替代 `String.format(Locale.US, ...)`；分数恒为非负。 */
        private fun formatFixed(value: Double, decimals: Int): String {
            var factor = 1.0
            repeat(decimals) { factor *= 10.0 }
            val scaled = floor(value * factor + 0.5).toLong().coerceAtLeast(0L)
            val whole = scaled / factor.toLong()
            val frac = scaled % factor.toLong()
            return "$whole.${frac.toString().padStart(decimals, '0')}"
        }

        private fun formatRounded(value: Double): String =
            floor(value + 0.5).toLong().coerceAtLeast(0L).toString()
    }
}
