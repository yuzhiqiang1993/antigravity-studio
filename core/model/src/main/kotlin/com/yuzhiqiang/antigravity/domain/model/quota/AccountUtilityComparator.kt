package com.yuzhiqiang.antigravity.domain.model.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus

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

    override fun compare(a: AccountInfo, b: AccountInfo): Int {
        // 1. 安全红线：当前模型族濒死账号 (<=5% 或已耗尽) 严格后置，一票否决 (B2)
        val aNearDeath = isNearDeath(a)
        val bNearDeath = isNearDeath(b)
        if (aNearDeath != bNearDeath) {
            return if (aNearDeath) 1 else -1
        }

        // 若双方均处于濒死区，直接按常规配额比较保底
        if (aNearDeath && bNearDeath) {
            return compareNormalQuotas(a, b)
        }

        // 2. 第一梯队 (S 级)：当前模型族周配额急迫临期 (周倒计时 <= 24h 且余量 > 5%)
        val aWeeklyUrgent = isWeeklyUrgent(a)
        val bWeeklyUrgent = isWeeklyUrgent(b)
        if (aWeeklyUrgent != bWeeklyUrgent) {
            return if (aWeeklyUrgent) -1 else 1
        }
        if (aWeeklyUrgent && bWeeklyUrgent) {
            val aScore = getWeeklyUrgencyScore(a)
            val bScore = getWeeklyUrgencyScore(b)
            if (aScore != bScore) {
                return bScore.compareTo(aScore)
            }
            val aSec = secondsUntilWeeklyReset(a) ?: Long.MAX_VALUE
            val bSec = secondsUntilWeeklyReset(b) ?: Long.MAX_VALUE
            val timeDiff = aSec.compareTo(bSec)
            if (timeDiff != 0) return timeDiff
        }

        // 3. 第二梯队 (A 级)：当前模型族 5 小时紧迫度冲刺 (5h 倒计时 <= 5h 且有效，且非尾声满额)
        val aFiveHourUrgent = isFiveHourUrgent(a)
        val bFiveHourUrgent = isFiveHourUrgent(b)
        if (aFiveHourUrgent != bFiveHourUrgent) {
            return if (aFiveHourUrgent) -1 else 1
        }
        if (aFiveHourUrgent && bFiveHourUrgent) {
            // 周预算按单账号固定档位比较，不能根据两个账号的差值切换排序规则。
            val weeklyBandDiff = weeklyBudgetBand(b).compareTo(weeklyBudgetBand(a))
            if (weeklyBandDiff != 0) return weeklyBandDiff

            // 5h 真实紧迫度得分
            val aScore = getFiveHourUrgencyScore(a)
            val bScore = getFiveHourUrgencyScore(b)
            if (aScore != bScore) {
                return bScore.compareTo(aScore)
            }

            // 得分相同时：优先看周重置时间（周重置更早到来，周资产贬值更快）
            val aWeeklySec = secondsUntilWeeklyReset(a) ?: Long.MAX_VALUE
            val bWeeklySec = secondsUntilWeeklyReset(b) ?: Long.MAX_VALUE
            val weeklyDiff = aWeeklySec.compareTo(bWeeklySec)
            if (weeklyDiff != 0) return weeklyDiff

            // 周重置时间也相同时：按 5h 最早截止时间 (EDF) 升序
            val aSec = secondsUntilFiveHourReset(a) ?: Long.MAX_VALUE
            val bSec = secondsUntilFiveHourReset(b) ?: Long.MAX_VALUE
            val timeDiff = aSec.compareTo(bSec)
            if (timeDiff != 0) return timeDiff
        }

        // 4. 第三梯队 (B 级)：常规降级护航 (周额度高 -> 周倒计时短 -> 5h额度高)
        return compareNormalQuotas(a, b)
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
        if (weekly.isExhausted) return false
        if (weekly.percentage <= thresholdPercent) return false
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
        return fraction / maxOf(sec, 60L).toDouble()
    }

    fun getFiveHourUrgencyScore(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val fiveHour = getFiveHourQuota(snapshot, family, modelId) ?: return 0.0
        val sec = getSecondsUntilReset(fiveHour) ?: return 0.0
        if (sec <= 0L) return 0.0
        val fiveHourFraction = if (fiveHour.isExhausted) 0.0 else fiveHour.remainingFraction
        if (!fiveHourFraction.isFinite() || fiveHourFraction !in 0.0..1.0) return 0.0
        return fiveHourFraction / maxOf(sec, 60L).toDouble()
    }

    // 0–<20%、20–<40%、40–<60%、60–<80%、80–100%，满额不单独跨出第五档。
    private fun weeklyBudgetBand(account: AccountInfo): Int {
        val fraction = getWeeklyFraction(account)
        return when {
            fraction >= 0.8 -> 4
            fraction >= 0.6 -> 3
            fraction >= 0.4 -> 2
            fraction >= 0.2 -> 1
            else -> 0
        }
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

    private fun compareNormalQuotas(a: AccountInfo, b: AccountInfo): Int {
        val aWeekly = quotaEvaluator.getWeeklyFraction(quotas, a.id, family)
        val bWeekly = quotaEvaluator.getWeeklyFraction(quotas, b.id, family)
        if (aWeekly != bWeekly) {
            return bWeekly.compareTo(aWeekly)
        }
        // 周余量打平时：优先考虑周重置时间（越早重置越优先开荒消耗）
        val aWeeklySec = secondsUntilWeeklyReset(a)?.takeIf { it > 0L } ?: Long.MAX_VALUE
        val bWeeklySec = secondsUntilWeeklyReset(b)?.takeIf { it > 0L } ?: Long.MAX_VALUE
        val weeklyTimeDiff = aWeeklySec.compareTo(bWeeklySec)
        if (weeklyTimeDiff != 0) return weeklyTimeDiff

        val a5h = quotaEvaluator.getFiveHourFraction(quotas, a.id, family, modelId)
        val b5h = quotaEvaluator.getFiveHourFraction(quotas, b.id, family, modelId)
        if (a5h != b5h) {
            return b5h.compareTo(a5h)
        }

        val a5hSec = secondsUntilFiveHourReset(a)?.takeIf { it > 0L } ?: Long.MAX_VALUE
        val b5hSec = secondsUntilFiveHourReset(b)?.takeIf { it > 0L } ?: Long.MAX_VALUE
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
