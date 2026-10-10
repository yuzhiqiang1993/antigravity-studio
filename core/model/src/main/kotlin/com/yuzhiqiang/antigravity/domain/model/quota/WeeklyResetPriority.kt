package com.yuzhiqiang.antigravity.domain.model.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo

object WeeklyResetPriority {
    private const val REFERENCE_SECONDS = 86_400.0

    fun score(secondsUntilReset: Long?): Double? {
        if (secondsUntilReset == null || secondsUntilReset <= 0L) return null
        return 100.0 * REFERENCE_SECONDS / (REFERENCE_SECONDS + secondsUntilReset)
    }
}

class WeeklyResetPriorityComparator(
    private val quotas: Map<String, AccountQuotaSnapshot>,
    family: String,
    private val nowEpochSeconds: Long = System.currentTimeMillis() / 1000L
) : Comparator<AccountInfo> {
    private val family = family.lowercase()

    override fun compare(a: AccountInfo, b: AccountInfo): Int {
        val weeklyA = quotas[a.id]?.weeklyQuotaForFamily(family)
        val weeklyB = quotas[b.id]?.weeklyQuotaForFamily(family)

        // 1. 耗尽状态置后：0 配额账号绝不能排在健康可用账号之前
        val exhaustedA = weeklyA?.let { it.isExhausted || it.percentage <= 0 || it.remainingFraction <= 0.0 }
            ?: quotas[a.id]?.fiveHourQuotasForFamily(family)?.let { it.isNotEmpty() && it.all { slot -> slot.isExhausted || slot.percentage <= 0 || slot.remainingFraction <= 0.0 } }
            ?: false
        val exhaustedB = weeklyB?.let { it.isExhausted || it.percentage <= 0 || it.remainingFraction <= 0.0 }
            ?: quotas[b.id]?.fiveHourQuotasForFamily(family)?.let { it.isNotEmpty() && it.all { slot -> slot.isExhausted || slot.percentage <= 0 || slot.remainingFraction <= 0.0 } }
            ?: false
        if (exhaustedA != exhaustedB) {
            return if (exhaustedA) 1 else -1
        }

        // 2. 提取未来有效重置时间：过期时间戳（<= now）不参与临期抢跑，视为 Long.MAX_VALUE
        val resetA = weeklyA?.resetTimeEpochSeconds?.takeIf { it > nowEpochSeconds }
            ?: quotas[a.id]?.fiveHourQuotasForFamily(family)?.mapNotNull { it.resetTimeEpochSeconds }?.filter { it > nowEpochSeconds }?.minOrNull()
            ?: Long.MAX_VALUE
        val resetB = weeklyB?.resetTimeEpochSeconds?.takeIf { it > nowEpochSeconds }
            ?: quotas[b.id]?.fiveHourQuotasForFamily(family)?.mapNotNull { it.resetTimeEpochSeconds }?.filter { it > nowEpochSeconds }?.minOrNull()
            ?: Long.MAX_VALUE

        if ((resetA == Long.MAX_VALUE) != (resetB == Long.MAX_VALUE)) {
            return if (resetA == Long.MAX_VALUE) 1 else -1
        }

        val resetDiff = resetA.compareTo(resetB)
        if (resetDiff != 0) return resetDiff

        val remA = weeklyA?.remainingFraction
            ?: quotas[a.id]?.fiveHourQuotasForFamily(family)?.map { it.remainingFraction }?.minOrNull()
            ?: 0.0
        val remB = weeklyB?.remainingFraction
            ?: quotas[b.id]?.fiveHourQuotasForFamily(family)?.map { it.remainingFraction }?.minOrNull()
            ?: 0.0

        val remainingDiff = remB.compareTo(remA)
        if (remainingDiff != 0) return remainingDiff

        val fiveHourA = quotas[a.id]?.fiveHourQuotasForFamily(family)?.map { it.remainingFraction }?.minOrNull() ?: 0.0
        val fiveHourB = quotas[b.id]?.fiveHourQuotasForFamily(family)?.map { it.remainingFraction }?.minOrNull() ?: 0.0
        val fiveHourDiff = fiveHourB.compareTo(fiveHourA)
        if (fiveHourDiff != 0) return fiveHourDiff

        return 0
    }
}
