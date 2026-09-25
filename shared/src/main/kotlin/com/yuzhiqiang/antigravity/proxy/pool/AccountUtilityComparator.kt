package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow

/**
 * 账号池选举比较器：纯函数式实现，用于挑选当前最该被消耗的账号。
 *
 * 核心目标是解决官方配额“到期不用直接清零”的浪费问题（Use-it-or-lose-it）。
 * 系统将配额余量与重置倒计时统一折算为单位时间的消耗紧迫度，优先把流量派发给
 * 即将重置且额度充裕的账号，抢在官方刷新前把可用额度用满。
 *
 * --------------------------------------------------------------------------
 * 1. 核心计算公式
 * --------------------------------------------------------------------------
 * 每个账号在当前模型族下的紧迫度得分，本质反映“每秒必须被消耗的配额比例”：
 *
 *   Score = Q_effective / max(T_reset, 60s)
 *
 * - Q_effective（真实有效余量）：物理可用配额比例（0.0 ~ 1.0）。
 * - T_reset（距重置秒数）：离下一次刷新还剩多少秒。分母设 60 秒平滑下限，防除零与尾声数值突变。
 * - 物理含义：倒计时越短、剩余额度越多的账号，得分越高，调度优先级拥有绝对制高点。
 *
 * --------------------------------------------------------------------------
 * 2. 5 小时额度与周额度的交织计算与量纲差异
 * --------------------------------------------------------------------------
 * 官方配额由 5 小时滚动时钟与 7 天自然周时钟共同约束，任何请求同时扣除两处额度：
 *
 * (1) 量纲（基数）差异认知：
 *     - 周配额的总量通常是 5 小时配额总量的 8 ~ 15 倍（一周有 168 小时，即 33.6 个 5 小时周期）。
 *     - 因此：周额度的 10%，其绝对请求量可能相当于 5 小时额度的 80% ~ 100%！
 *     - 严禁将两者的剩余百分比做 minOf 粗暴截断，否则会导致“周配额剩 10%（绝对量完全够用）
 *       却把 5h 余量 90% 的账号错误判定为 10%”的严重弃用缺陷。
 *
 * (2) 5 小时周期紧迫度（抢救即将清零的 5h 配额）：
 *     Score_5h = Q_5h / max(T_5h, 60s)
 *     - 分子采用当前模型族真实的 5h 剩余比例 Q_5h。
 *     - 周配额通过级别 0 安全红线（<=5% 濒死拦截）兜底。只要周配额 > 5%，其绝对容量
 *       完全足以支撑当前 5 小时滚动周期的全力消耗。
 *
 * (3) 周周期紧迫度（大额资产抢救）：
 *     Score_weekly = Q_weekly / max(T_weekly, 60s)
 *     - 周配额是 7 天一次的高价值资产，作废代价远高于 5 小时配额。
 *     - 当周倒计时进入最后 24 小时且余量 > 5% 时，周临期抢救拥有最高优先级。
 *
 * (4) 周倒计时胜负手（Tie-breaker）：
 *     在 5h 紧迫度相近或常规比较时，优先调度周重置倒计时更短的账号。
 *     例：同样剩 85% 周额度，离周重置还剩 1.5 天的账号必须优先于还剩 6 天的账号。
 *
 * (5) 周配额过度透支保护：
 *     若双方周配额相差 >= 20%（相当于 5h 额度的 2 个完整周期以上），优先调度周配额
 *     更高的账号，维持全池周预算的长期健康度。
 *
 * --------------------------------------------------------------------------
 * 3. Gemini 与 Claude 模型族严格动态隔离
 * --------------------------------------------------------------------------
 * 两个模型族的配额与时钟完全独立，调度严格按当前请求的模型族按需读取：
 * - 请求为 Gemini：全程只读 Gemini 5h（精准定向 Pro 或 Flash）、Gemini 5h 倒计时、
 *   Gemini 周配额与 Gemini 周倒计时。Claude 额度无论耗尽或受限均不影响 Gemini 调度。
 * - 请求为 Claude：全程只读 Claude 5h、Claude 5h 倒计时、Claude 周额度与 Claude 周倒计时。
 *   Gemini 配额状态对 Claude 调度完全透明。
 * - 严禁跨模型族借用配额（找不到对应族配额直接返回 null，绝不跨族 fallback 串味）。
 *
 * --------------------------------------------------------------------------
 * 4. 四级仲裁漏斗
 * --------------------------------------------------------------------------
 * 级别 0（安全红线）：
 *   - Claude 权限排他（AVAILABLE > UNTESTED > RATE_LIMITED > RESTRICTED）；
 *   - 濒死账号（当前模型族 5h 余量 <= 5% 或周余量 <= 5%）一票否决排最后。
 *
 * 级别 1（周临期高价值冲刺）：
 *   - 触发条件：当前族周倒计时 <= 24 小时 且 周余量 > 5%；
 *   - 规则：按 Score_weekly 降序；得分相近按周倒计时短者胜出（EDF）。
 *
 * 级别 2（5 小时周期紧迫度冲刺）：
 *   - 触发条件：当前族 5h 倒计时有效且处于 5h 滚动窗口内 (<= 5小时 / 18000s)，且排除尾声满额号（<=30m 且 >=90%）；
 *   - 规则：
 *     1. 双方周配额相差 >= 20% 时，周配额高者优先（防周配额过度透支）；
 *     2. 紧迫度得分 Score_5h 高者胜出（平滑公式自适应，全周期无断崖）；
 *     3. 得分相近时，周倒计时更短者优先（周重置胜负手）；
 *     4. 周倒计时也相近时，5h 倒计时更短者胜出（5h EDF）。
 *
 * 级别 3（常规保底与新号开荒）：
 *   - 规则：周余量高 -> 周倒计时短 -> 5h 余量高 -> 账号 ID 确定性排序。
 */
class AccountUtilityComparator(
    private val quotas: Map<String, AccountQuotaSnapshot>,
    family: String? = null,
    private val modelId: String? = null,
    private val quotaEvaluator: AccountQuotaEvaluator = AccountQuotaEvaluator(),
    private val nowEpochSecondsProvider: () -> Long = { System.currentTimeMillis() / 1000L }
) : Comparator<AccountInfo> {

    private val family: String? = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()

    override fun compare(a: AccountInfo, b: AccountInfo): Int {
        // 0. Claude 状态排他 (仅针对 claude 模型)
        if (family == "claude") {
            val claudeRank = b.claudeStatus.priorityRank() - a.claudeStatus.priorityRank()
            if (claudeRank != 0) return claudeRank
        }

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
            if (kotlin.math.abs(aScore - bScore) > 1e-7) {
                return bScore.compareTo(aScore)
            }
            val aSec = secondsUntilWeeklyReset(a) ?: Long.MAX_VALUE
            val bSec = secondsUntilWeeklyReset(b) ?: Long.MAX_VALUE
            val timeDiff = aSec.compareTo(bSec)
            if (timeDiff != 0) return timeDiff
        }

        // 3. 第二梯队 (A 级)：当前模型族 5 小时紧迫度冲刺 (5h 倒计时 <= 3h 且有效，且非尾声满额)
        val aFiveHourUrgent = isFiveHourUrgent(a)
        val bFiveHourUrgent = isFiveHourUrgent(b)
        if (aFiveHourUrgent != bFiveHourUrgent) {
            return if (aFiveHourUrgent) -1 else 1
        }
        if (aFiveHourUrgent && bFiveHourUrgent) {
            // 周配额透支保护：若双方周配额相差 >= 20%（相当于 2 个 5h 周期以上），周配额高者优先，防止过度透支
            val aWeeklyFrac = getWeeklyFraction(a)
            val bWeeklyFrac = getWeeklyFraction(b)
            if (kotlin.math.abs(aWeeklyFrac - bWeeklyFrac) >= 0.20) {
                return bWeeklyFrac.compareTo(aWeeklyFrac)
            }

            // 5h 真实紧迫度得分
            val aScore = getFiveHourUrgencyScore(a)
            val bScore = getFiveHourUrgencyScore(b)
            if (kotlin.math.abs(aScore - bScore) > 1e-7) {
                return bScore.compareTo(aScore)
            }

            // 得分相近时：优先看周重置时间（周重置更早到来，周资产贬值更快）
            val aWeeklySec = secondsUntilWeeklyReset(a) ?: Long.MAX_VALUE
            val bWeeklySec = secondsUntilWeeklyReset(b) ?: Long.MAX_VALUE
            val weeklyDiff = aWeeklySec.compareTo(bWeeklySec)
            if (weeklyDiff != 0) return weeklyDiff

            // 周重置时间也相近时：按 5h 最早截止时间 (EDF) 升序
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
        return fraction / maxOf(sec, 60L).toDouble()
    }

    fun getFiveHourUrgencyScore(account: AccountInfo): Double {
        val snapshot = quotas[account.id] ?: return 0.0
        val fiveHour = getFiveHourQuota(snapshot, family, modelId) ?: return 0.0
        val sec = getSecondsUntilReset(fiveHour) ?: return 0.0
        if (sec <= 0L) return 0.0
        val fiveHourFraction = if (fiveHour.isExhausted) 0.0 else fiveHour.remainingFraction
        return fiveHourFraction / maxOf(sec, 60L).toDouble()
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
            // 严格只返回指定模型族的周配额，严禁跨族 fallback 泄露！
            return snapshot.weeklyQuotaForFamily(targetFamily)
        }
        return snapshot.weeklyQuotas().firstOrNull()
    }

    private fun getFiveHourQuota(snapshot: AccountQuotaSnapshot, family: String?, modelId: String?): ModelQuotaInfo? {
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        if (targetFamily != null) {
            // 严格只返回指定模型族的 5 小时配额，严禁跨族 fallback 泄露！
            return snapshot.fiveHourQuotasForFamily(targetFamily, modelId)
                .minByOrNull { if (it.isExhausted) 0.0 else it.remainingFraction }
        }
        val primary = snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        return primary.minByOrNull { if (it.isExhausted) 0.0 else it.remainingFraction }
    }

    private fun compareNormalQuotas(a: AccountInfo, b: AccountInfo): Int {
        val aWeekly = quotaEvaluator.getWeeklyFraction(quotas, a.id, family)
        val bWeekly = quotaEvaluator.getWeeklyFraction(quotas, b.id, family)
        if (kotlin.math.abs(aWeekly - bWeekly) > 0.001) {
            return bWeekly.compareTo(aWeekly)
        }
        // 周余量打平时：优先考虑周重置时间（越早重置越优先开荒消耗）
        val aWeeklySec = secondsUntilWeeklyReset(a) ?: Long.MAX_VALUE
        val bWeeklySec = secondsUntilWeeklyReset(b) ?: Long.MAX_VALUE
        val weeklyTimeDiff = aWeeklySec.compareTo(bWeeklySec)
        if (weeklyTimeDiff != 0) return weeklyTimeDiff

        val a5h = quotaEvaluator.getFiveHourFraction(quotas, a.id, family, modelId)
        val b5h = quotaEvaluator.getFiveHourFraction(quotas, b.id, family, modelId)
        if (kotlin.math.abs(a5h - b5h) > 0.001) {
            return b5h.compareTo(a5h)
        }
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
