package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow

/**
 * 纯函数式利益最大化打分比较器。
 *
 * 核心调度体系与分级仲裁：
 * 0. Claude 权限绝对排他 (AVAILABLE > UNTESTED > RATE_LIMITED > RESTRICTED)；
 * 1. 安全红线防暴毙 (B2)：濒死账号 (<=5% 或已耗尽) 严格后置，一票否决；
 * 2. 第一梯队 (S 级)：周配额急迫临期 (周倒计时 <= 12h 且 余量在 5%~85%)，按周倒计时升序 (越快重置越优先)；
 * 3. 第二梯队 (A 级)：5 小时配额紧急冲刺 (5h 倒计时 <= 45m 且 余量在 5%~90%)，按 5h 倒计时升序 (越快重置越优先)；
 * 4. 第三梯队 (B 级)：常规降级护航 (周额度高优先 -> 5h 额度高优先)，满额账号错峰激活。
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

        // 2. 第一梯队 (S 级)：周配额急迫临期 (周倒计时 <= 12h 且 余量在 5%~85%) (B4)
        val aWeeklyUrgent = isWeeklyUrgent(a)
        val bWeeklyUrgent = isWeeklyUrgent(b)
        if (aWeeklyUrgent != bWeeklyUrgent) {
            return if (aWeeklyUrgent) -1 else 1
        }
        if (aWeeklyUrgent && bWeeklyUrgent) {
            val aSec = secondsUntilWeeklyReset(a) ?: Long.MAX_VALUE
            val bSec = secondsUntilWeeklyReset(b) ?: Long.MAX_VALUE
            val timeDiff = aSec.compareTo(bSec)
            if (timeDiff != 0) return timeDiff
        }

        // 3. 第二梯队 (A 级)：5 小时配额紧急冲刺 (5h 倒计时 <= 45m 且 余量在 5%~90%) (B1)
        val aFiveHourUrgent = isFiveHourUrgent(a)
        val bFiveHourUrgent = isFiveHourUrgent(b)
        if (aFiveHourUrgent != bFiveHourUrgent) {
            return if (aFiveHourUrgent) -1 else 1
        }
        if (aFiveHourUrgent && bFiveHourUrgent) {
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
        if (weekly.percentage !in 6..85) return false
        val sec = getSecondsUntilReset(weekly) ?: return false
        return sec in 1..43200L
    }

    fun isFiveHourUrgent(account: AccountInfo): Boolean {
        if (isNearDeath(account)) return false
        val snapshot = quotas[account.id] ?: return false
        val fiveHour = getFiveHourQuota(snapshot, family, modelId) ?: return false
        if (fiveHour.isExhausted) return false
        if (fiveHour.percentage !in 6..89) return false
        val sec = getSecondsUntilReset(fiveHour) ?: return false
        return sec in 1..2700L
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
