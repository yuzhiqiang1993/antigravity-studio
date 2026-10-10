package com.yuzhiqiang.antigravity.domain.model.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason

/**
 * 账号配额评估器。
 * 负责评估账号的周余量、5小时余量、阈值低量判定、换号原因解析等纯计算逻辑。
 */
class AccountQuotaEvaluator {

    fun getWeeklyFraction(
        quotas: Map<String, AccountQuotaSnapshot>,
        accountId: String,
        family: String?
    ): Double {
        val snapshot = quotas[accountId] ?: return 0.0
        if (snapshot.isForbidden || snapshot.isError) return 0.0
        val targetFamily = family?.lowercase()
        if (targetFamily != null) {
            val weekly = snapshot.weeklyQuotaForFamily(targetFamily)
            if (weekly != null) {
                val frac = if (weekly.isExhausted) 0.0 else weekly.remainingFraction
                return if (frac.isFinite() && frac in 0.0..1.0) frac else 0.0
            }
            return getFiveHourFraction(quotas, accountId, targetFamily)
        }
        val allWeekly = snapshot.weeklyQuotas()
        if (allWeekly.isNotEmpty()) {
            return allWeekly.mapNotNull {
                val frac = if (it.isExhausted) 0.0 else it.remainingFraction
                frac.takeIf { f -> f.isFinite() && f in 0.0..1.0 }
            }.minOrNull() ?: 0.0
        }
        return getFiveHourFraction(quotas, accountId, family)
    }

    fun getFiveHourFraction(
        quotas: Map<String, AccountQuotaSnapshot>,
        accountId: String,
        family: String?,
        modelId: String? = null
    ): Double {
        val snapshot = quotas[accountId] ?: return 0.0
        if (snapshot.isForbidden || snapshot.isError) return 0.0
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        val checkQuotas = if (targetFamily != null) {
            snapshot.fiveHourQuotasForFamily(targetFamily, modelId)
        } else {
            snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        }
        if (checkQuotas.isNotEmpty()) {
            return checkQuotas.mapNotNull {
                val frac = if (it.isExhausted) 0.0 else it.remainingFraction
                frac.takeIf { f -> f.isFinite() && f in 0.0..1.0 }
            }.minOrNull() ?: 0.0
        }
        if (targetFamily != null) {
            return 0.0
        }
        val primary = snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        if (primary.isNotEmpty()) {
            return primary.mapNotNull {
                val frac = if (it.isExhausted) 0.0 else it.remainingFraction
                frac.takeIf { f -> f.isFinite() && f in 0.0..1.0 }
            }.minOrNull() ?: 0.0
        }
        val fiveHourModels = snapshot.models.filter { it.window == QuotaWindow.FIVE_HOUR }
        if (fiveHourModels.isNotEmpty()) {
            return fiveHourModels.mapNotNull {
                val frac = if (it.isExhausted) 0.0 else it.remainingFraction
                frac.takeIf { f -> f.isFinite() && f in 0.0..1.0 }
            }.minOrNull() ?: 0.0
        }
        return 0.0
    }

    fun compareAccountsByWeeklyThenFiveHour(
        quotas: Map<String, AccountQuotaSnapshot>,
        a: AccountInfo,
        b: AccountInfo,
        family: String?,
        modelId: String? = null
    ): Int {
        val aWeekly = getWeeklyFraction(quotas, a.id, family)
        val bWeekly = getWeeklyFraction(quotas, b.id, family)
        if (kotlin.math.abs(aWeekly - bWeekly) > 0.001) {
            return bWeekly.compareTo(aWeekly)
        }
        val a5h = getFiveHourFraction(quotas, a.id, family, modelId)
        val b5h = getFiveHourFraction(quotas, b.id, family, modelId)
        return b5h.compareTo(a5h)
    }

    /**
     * 计算账号针对指定模型族的当前有效可用容量 (范围 0.0 ~ 1.0)。
     */
    fun getEffectiveCapacity(
        quotas: Map<String, AccountQuotaSnapshot>,
        accountId: String,
        family: String?,
        modelId: String? = null
    ): Double {
        val snapshot = quotas[accountId] ?: return 0.0
        if (snapshot.isForbidden || snapshot.isError) return 0.0

        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        val weekly = if (targetFamily != null) snapshot.weeklyQuotaForFamily(targetFamily) else snapshot.weeklyQuotas().firstOrNull()
        val hasFiveHourBucket = if (targetFamily != null) {
            snapshot.fiveHourQuotasForFamily(targetFamily, modelId).isNotEmpty()
        } else {
            snapshot.primaryQuotas().any { it.window == QuotaWindow.FIVE_HOUR } || snapshot.models.any { it.window == QuotaWindow.FIVE_HOUR }
        }
        val fiveHour = if (hasFiveHourBucket) getFiveHourFraction(quotas, accountId, family, modelId) else 1.0

        if (weekly != null) {
            if (weekly.isExhausted || weekly.percentage <= 0 || weekly.remainingFraction <= 0.0) return 0.0
            return kotlin.math.min(fiveHour, weekly.remainingFraction).coerceIn(0.0, 1.0)
        }
        return fiveHour.coerceIn(0.0, 1.0)
    }

    fun hasFiveHourQuotaRemaining(
        quotas: Map<String, AccountQuotaSnapshot>,
        accountId: String,
        family: String?,
        modelId: String? = null,
        isRateLimited: Boolean = false
    ): Boolean {
        if (isRateLimited) return false
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        val snapshot = quotas[accountId] ?: return false
        if (snapshot.isForbidden || snapshot.isError) return false

        // 硬性安全防护：若周额度存在且已经彻底耗尽 (0%)，该账号绝对不可作为可用保底或候选！
        if (targetFamily != null) {
            val weekly = snapshot.weeklyQuotaForFamily(targetFamily)
            if (weekly != null && (weekly.isExhausted || weekly.percentage <= 0 || weekly.remainingFraction <= 0.0)) {
                return false
            }
        } else {
            val allWeekly = snapshot.weeklyQuotas()
            if (allWeekly.isNotEmpty() && allWeekly.all { it.isExhausted || it.percentage <= 0 || it.remainingFraction <= 0.0 }) {
                return false
            }
        }

        val checkQuotas = if (targetFamily != null) {
            snapshot.fiveHourQuotasForFamily(targetFamily, modelId)
        } else {
            snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        }
        if (checkQuotas.isNotEmpty()) {
            return checkQuotas.any { !it.isExhausted && it.percentage > 0 && it.remainingFraction.isFinite() && it.remainingFraction > 0.0 }
        }
        if (targetFamily != null) {
            val weekly = snapshot.weeklyQuotaForFamily(targetFamily)
            if (weekly != null && !weekly.isExhausted && weekly.percentage > 0 && weekly.remainingFraction.isFinite() && weekly.remainingFraction > 0.0) {
                return true
            }
            return false
        }
        val primary = snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        if (primary.isNotEmpty()) {
            return primary.any { !it.isExhausted && it.percentage > 0 && it.remainingFraction.isFinite() && it.remainingFraction > 0.0 }
        }
        val fiveHourModels = snapshot.models.filter { it.window == QuotaWindow.FIVE_HOUR }
        if (fiveHourModels.isNotEmpty()) {
            return fiveHourModels.any { !it.isExhausted && it.percentage > 0 && it.remainingFraction.isFinite() && it.remainingFraction > 0.0 }
        }
        return true
    }

    /**
     * 判断账号针对指定模型族的额度是否真正清零或彻底耗尽（0%）。
     * 仅当周额度彻底耗尽、5 小时额度彻底耗尽或完全无该族额度槽位时返回 true。
     * 若快照中额度大于 0，即使账号当前处于 429 冷却或低于警戒线，也坚决返回 false。
     */
    fun isQuotaZero(
        quotas: Map<String, AccountQuotaSnapshot>,
        accountId: String,
        family: String?,
        modelId: String? = null
    ): Boolean {
        val snapshot = quotas[accountId] ?: return false
        if (snapshot.isForbidden || snapshot.isError) return false
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        return snapshot.findBelowThresholdQuota(
            thresholdPercent = 0,
            targetFamily = targetFamily,
            specificModelId = modelId
        ) != null
    }

    fun isEligibleForWeeklyResetSelection(
        snapshot: AccountQuotaSnapshot?,
        family: String?,
        thresholdPercent: Int,
        nowEpochSeconds: Long,
        modelId: String? = null,
        allowMissingSnapshot: Boolean = true
    ): Boolean {
        if (snapshot == null) return allowMissingSnapshot
        if (snapshot.isForbidden || snapshot.isError) return false
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId) ?: "gemini").lowercase()

        val weekly = snapshot.weeklyQuotaForFamily(targetFamily)
        val fiveHourQuotas = snapshot.fiveHourQuotasForFamily(targetFamily, modelId)

        if (weekly == null && fiveHourQuotas.isEmpty()) return false

        if (weekly != null) {
            val weeklyFraction = weekly.remainingFraction
            if (weekly.isExhausted || weekly.percentage <= 0 || !weeklyFraction.isFinite() || weeklyFraction !in 0.0..1.0 || weeklyFraction <= 0.0) return false
            val resetTime = weekly.resetTimeEpochSeconds
            if (resetTime != null && resetTime > 0L && resetTime <= nowEpochSeconds) return false
        }

        val thresholdFraction = thresholdPercent.coerceAtLeast(0) / 100.0
        if (fiveHourQuotas.isNotEmpty()) {
            return fiveHourQuotas.all { quota ->
                val fraction = quota.remainingFraction
                !quota.isExhausted && quota.percentage > thresholdPercent &&
                        fraction.isFinite() && fraction in 0.0..1.0 &&
                        fraction > thresholdFraction
            }
        }

        return weekly != null
    }

    fun isAccountBelowThreshold(
        quotas: Map<String, AccountQuotaSnapshot>,
        accountId: String,
        thresholdPercent: Int,
        enablePreemptiveRelay: Boolean,
        isRateLimited: Boolean,
        modelId: String? = null
    ): Boolean {
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        if (isRateLimited) return true
        val snapshot = quotas[accountId] ?: return true
        if (snapshot.isForbidden || snapshot.isError) return true
        val threshold = if (enablePreemptiveRelay && thresholdPercent > 0) thresholdPercent else 0
        return snapshot.findBelowThresholdQuota(
            thresholdPercent = threshold,
            targetFamily = family,
            specificModelId = modelId
        ) != null
    }

    fun resolveRelayReason(
        accountId: String,
        family: String?,
        modelId: String? = null,
        isRateLimited: Boolean,
        quotas: Map<String, AccountQuotaSnapshot>,
        preemptiveThresholdPercent: Int,
        accounts: List<AccountInfo> = emptyList()
    ): RelayReason {
        if (isRateLimited) {
            return RelayReason.RateLimited
        }
        val threshold = preemptiveThresholdPercent
        val lowQuota = quotas[accountId]?.findBelowThresholdQuota(
            thresholdPercent = threshold,
            targetFamily = family,
            specificModelId = modelId
        )
        if (lowQuota != null) {
            if (lowQuota.isExhausted || lowQuota.percentage <= 0 || lowQuota.remainingFraction <= 0.0) {
                return RelayReason.Exhausted
            }
            return RelayReason.BelowThreshold(threshold)
        }
        if (family == "claude") {
            val acc = accounts.firstOrNull { it.id == accountId }
            if (acc?.claudeStatus == ClaudeStatus.RESTRICTED) {
                return RelayReason.ClaudeRestricted
            }
        }
        return RelayReason.BelowThreshold(threshold)
    }
}
