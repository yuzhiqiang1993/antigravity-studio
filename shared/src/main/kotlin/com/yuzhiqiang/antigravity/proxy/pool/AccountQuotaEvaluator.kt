package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.i18n.currentStrings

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
                return if (weekly.isExhausted) 0.0 else weekly.remainingFraction
            }
            return getFiveHourFraction(quotas, accountId, targetFamily)
        }
        val allWeekly = snapshot.weeklyQuotas()
        if (allWeekly.isNotEmpty()) {
            return allWeekly.map { if (it.isExhausted) 0.0 else it.remainingFraction }.minOrNull() ?: 0.0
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
            return checkQuotas.map { if (it.isExhausted) 0.0 else it.remainingFraction }.minOrNull() ?: 0.0
        }
        if (targetFamily != null) {
            return 0.0
        }
        val primary = snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        if (primary.isNotEmpty()) {
            return primary.map { if (it.isExhausted) 0.0 else it.remainingFraction }.minOrNull() ?: 0.0
        }
        val fiveHourModels = snapshot.models.filter { it.window == QuotaWindow.FIVE_HOUR }
        if (fiveHourModels.isNotEmpty()) {
            return fiveHourModels.map { if (it.isExhausted) 0.0 else it.remainingFraction }.minOrNull() ?: 0.0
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

    fun hasFiveHourQuotaRemaining(
        quotas: Map<String, AccountQuotaSnapshot>,
        accountId: String,
        family: String?,
        modelId: String? = null,
        isRateLimited: Boolean = false
    ): Boolean {
        if (isRateLimited) return false
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        val snapshot = quotas[accountId] ?: return true
        if (snapshot.isForbidden || snapshot.isError) return false

        val checkQuotas = if (targetFamily != null) {
            snapshot.fiveHourQuotasForFamily(targetFamily, modelId)
        } else {
            snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        }
        if (checkQuotas.isNotEmpty()) {
            return checkQuotas.any { !it.isExhausted && (it.percentage > 0 || it.remainingFraction > 0.0) }
        }
        if (targetFamily != null) {
            return false
        }
        val primary = snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        if (primary.isNotEmpty()) {
            return primary.any { !it.isExhausted && (it.percentage > 0 || it.remainingFraction > 0.0) }
        }
        val fiveHourModels = snapshot.models.filter { it.window == QuotaWindow.FIVE_HOUR }
        if (fiveHourModels.isNotEmpty()) {
            return fiveHourModels.any { !it.isExhausted && (it.percentage > 0 || it.remainingFraction > 0.0) }
        }
        return true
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
        val snapshot = quotas[accountId] ?: return false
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
        accountStore: AccountStore? = null,
        accounts: List<AccountInfo> = emptyList()
    ): String {
        val s = currentStrings()
        if (isRateLimited) {
            return s.accountsRelayReasonRateLimit
        }
        val threshold = preemptiveThresholdPercent
        val lowQuota = quotas[accountId]?.findBelowThresholdQuota(
            thresholdPercent = threshold,
            targetFamily = family,
            specificModelId = modelId
        )
        if (lowQuota != null) {
            if (lowQuota.isExhausted || lowQuota.percentage <= 0 || lowQuota.remainingFraction <= 0.0) {
                return s.accountsRelayReasonThreshold(0)
            }
            return s.accountsRelayReasonThreshold(threshold)
        }
        if (family == "claude") {
            val acc = accounts.firstOrNull { it.id == accountId }
                ?: accountStore?.currentAccounts()?.firstOrNull { it.id == accountId }
            if (acc?.claudeStatus == ClaudeStatus.RESTRICTED) {
                return "Claude 会话避障调度 (账号受限)"
            }
        }
        return s.accountsRelayReasonThreshold(threshold)
    }
}
