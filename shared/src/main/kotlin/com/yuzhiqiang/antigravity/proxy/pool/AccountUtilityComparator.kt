package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow

/**
 * 纯函数式利益最大化打分比较器。
 * 遵循 Use-it-or-lose-it（配额最大化利用）核心原则与四级漏斗仲裁：
 *
 * 级别 0：硬性安全过滤（一票否决）
 *   • Claude 状态绝对排他 (AVAILABLE > UNTESTED > RATE_LIMITED > RESTRICTED)；
 *   • 濒死安全红线 (<=5% 5h余量 或 <=5% 周余量，或已耗尽) 严格后置，防范 429 报错中断；
 * 级别 1：周周期急迫临期仲裁 (Weekly Imminent Reset)
 *   • 触发条件：周倒计时 <= 24 小时 且 周余量 > 5%；
 *   • 得分公式：Score_weekly = Q_weekly / max(T_weekly, 60s)，得分高者优先；
 * 级别 2：5 小时周期紧迫度密度仲裁 (5-Hour Burn Urgency)
 *   • 触发条件：5h 倒计时 <= 180 分钟 (3小时) 且有效 (>0s)，且非尾声满额号 (<=30m 且 >=90%)；
 *   • 得分公式：Score_5h = Q_5h / max(T_5h, 60s)，得分高者优先；得分相近按最早截止时间 (EDF)；
 * 级别 3：全新/静态账号常规保底 (Normal Quota Fallback)
 *   • 规则：周余量最多优先 -> 5h 余量最多优先 -> 账号 ID 确定性升序。
 */
class AccountUtilityComparator(
    private val quotas: Map<String, AccountQuotaSnapshot>,
    family: String? = null,
    private val modelId: String? = null,
    private val quotaEvaluator: AccountQuotaEvaluator = AccountQuotaEvaluator(),
    private val nowEpochSecondsProvider: () -> Long = { System.currentTimeMillis() / 1000L }
) : Comparator<AccountInfo> {

    private val family: String? = family ?: AccountQuotaSnapshot.resolveModelFamily(modelId)

    override fun compare(a: AccountInfo, b: AccountInfo): Int {
        // 0. Claude 状态排他 (仅针对 claude 模型)
        if (family == "claude") {
            val claudeRank = b.claudeStatus.priorityRank() - a.claudeStatus.priorityRank()
            if (claudeRank != 0) return claudeRank
        }

        // 1. 安全红线：濒死账号 (<=5% 或已耗尽) 严格后置，一票否决 (B2)
        val aNearDeath = isNearDeath(a)
        val bNearDeath = isNearDeath(b)
        if (aNearDeath != bNearDeath) {
            return if (aNearDeath) 1 else -1
        }

        // 若双方均处于濒死区，直接按常规配额比较保底
        if (aNearDeath && bNearDeath) {
            return compareNormalQuotas(a, b)
        }

        // 2. 第一梯队 (S 级)：周配额急迫临期 (周倒计时 <= 24h 且余量 > 5%)
        val aWeeklyUrgent = isWeeklyUrgent(a)
        val bWeeklyUrgent = isWeeklyUrgent(b)
        if (aWeeklyUrgent != bWeeklyUrgent) {
            return if (aWeeklyUrgent) -1 else 1
        }
        if (aWeeklyUrgent && bWeeklyUrgent) {
            val aScore = getWeeklyUrgencyScore(a)
            val bScore = getWeeklyUrgencyScore(b)
            if (kotlin.math.abs(aScore - bScore) > 1e-7) {
                return bScore.compareTo(aScore)
            }
            val aSec = secondsUntilWeeklyReset(a) ?: Long.MAX_VALUE
            val bSec = secondsUntilWeeklyReset(b) ?: Long.MAX_VALUE
            val timeDiff = aSec.compareTo(bSec)
            if (timeDiff != 0) return timeDiff
        }

        // 3. 第二梯队 (A 级)：5 小时配额紧迫度冲刺 (5h 倒计时 <= 3h 且有效，且非尾声满额)
        val aFiveHourUrgent = isFiveHourUrgent(a)
        val bFiveHourUrgent = isFiveHourUrgent(b)
        if (aFiveHourUrgent != bFiveHourUrgent) {
            return if (aFiveHourUrgent) -1 else 1
        }
        if (aFiveHourUrgent && bFiveHourUrgent) {
            // 周配额硬顶保护 (B4)：若双方周配额存在显著差距 (>= 15%)，周配额高者优先，防止低周配额账号被过早打爆
            val aWeeklyFrac = getWeeklyFraction(a)
            val bWeeklyFrac = getWeeklyFraction(b)
            if (kotlin.math.abs(aWeeklyFrac - bWeeklyFrac) >= 0.15) {
                return bWeeklyFrac.compareTo(aWeeklyFrac)
            }

            val aScore = getFiveHourUrgencyScore(a)
            val bScore = getFiveHourUrgencyScore(b)
            if (kotlin.math.abs(aScore - bScore) > 1e-7) {
                return bScore.compareTo(aScore)
            }
            val aSec = secondsUntilFiveHourReset(a) ?: Long.MAX_VALUE
            val bSec = secondsUntilFiveHourReset(b) ?: Long.MAX_VALUE
            val timeDiff = aSec.compareTo(bSec)
            if (timeDiff != 0) return timeDiff
        }

        // 4. 第三梯队 (B 级)：常规降级护航 (周额度高优先 -> 5h额度高优先)
        return compareNormalQuotas(a, b)
    }

    fun isNearDeath(account: AccountInfo): Boolean {
        val snapshot = quotas[account.id] ?: return true
        if (snapshot.isForbidden || snapshot.isError) return true

        val fiveHourFraction = quotaEvaluator.getFiveHourFraction(quotas, account.id, family, modelId)
        if (fiveHourFraction <= 0.05001) return true

        val fiveHour = getFiveHourQuota(snapshot, family, modelId)
        if (fiveHour != null && (fiveHour.isExhausted || fiveHour.percentage <= 5)) return true

        val weekly = getWeeklyQuota(snapshot, family)
        if (weekly != null) {
            val weeklyFraction = if (weekly.isExhausted) 0.0 else weekly.remainingFraction
            if (weeklyFraction <= 0.05001 || weekly.isExhausted || weekly.percentage <= 5) return true
        }

        return false
    }

    fun isWeeklyUrgent(account: AccountInfo): Boolean {
        if (isNearDeath(account)) return false
        val snapshot = quotas[account.id] ?: return false
        val weekly = getWeeklyQuota(snapshot, family) ?: return false
        if (weekly.isExhausted) return false
        if (weekly.percentage <= 5) return false
        val sec = getSecondsUntilReset(weekly) ?: return false
        return sec in 1..86400L
    }

    fun isFiveHourUrgent(account: AccountInfo): Boolean {
        if (isNearDeath(account)) return false
        val snapshot = quotas[account.id] ?: return false
        val fiveHour = getFiveHourQuota(snapshot, family, modelId) ?: return false
        if (fiveHour.isExhausted) return false
        if (fiveHour.percentage <= 5) return false
        val sec = getSecondsUntilReset(fiveHour) ?: return false
        // 倒计时有效且在 3 小时 (10800秒) 以内
        if (sec !in 1..10800L) return false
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
        return fraction / maxOf(sec, 60L).toDouble()
    }

    fun getFiveHourUrgencyScore(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val fiveHour = getFiveHourQuota(snapshot, family, modelId) ?: return 0.0
        val sec = getSecondsUntilReset(fiveHour) ?: return 0.0
        if (sec <= 0L) return 0.0
        val fraction = if (fiveHour.isExhausted) 0.0 else fiveHour.remainingFraction
        return fraction / maxOf(sec, 60L).toDouble()
    }

    private fun getWeeklyFraction(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val weekly = getWeeklyQuota(snapshot, family) ?: return 1.0
        return if (weekly.isExhausted) 0.0 else weekly.remainingFraction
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
            val nowSec = nowEpochSecondsProvider()
            val diff = resetSec - nowSec
            return if (diff > 0L) diff else 0L
        }
        val sec = quota.secondsUntilReset() ?: return null
        return if (sec > 0L) sec else 0L
    }

    private fun getWeeklyQuota(snapshot: AccountQuotaSnapshot, family: String?): ModelQuotaInfo? {
        val targetFamily = family?.lowercase()
        if (targetFamily != null) {
            val q = snapshot.weeklyQuotaForFamily(targetFamily)
            if (q != null) return q
        }
        return snapshot.weeklyQuotas().firstOrNull()
    }

    private fun getFiveHourQuota(snapshot: AccountQuotaSnapshot, family: String?, modelId: String?): ModelQuotaInfo? {
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        val checkQuotas = if (targetFamily != null) {
            snapshot.fiveHourQuotasForFamily(targetFamily, modelId)
        } else {
            snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        }
        return checkQuotas.minByOrNull { if (it.isExhausted) 0.0 else it.remainingFraction }
    }

    private fun compareNormalQuotas(a: AccountInfo, b: AccountInfo): Int {
        val quotaComp = quotaEvaluator.compareAccountsByWeeklyThenFiveHour(quotas, a, b, family, modelId)
        if (quotaComp != 0) return quotaComp
        return a.id.compareTo(b.id)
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
