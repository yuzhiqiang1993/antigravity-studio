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
    family: String
) : Comparator<AccountInfo> {
    private val family = family.lowercase()

    override fun compare(a: AccountInfo, b: AccountInfo): Int {
        val weeklyA = quotas[a.id]?.weeklyQuotaForFamily(family)
        val weeklyB = quotas[b.id]?.weeklyQuotaForFamily(family)

        val resetA = weeklyA?.resetTimeEpochSeconds
            ?: quotas[a.id]?.fiveHourQuotasForFamily(family)?.firstOrNull()?.resetTimeEpochSeconds
            ?: Long.MAX_VALUE
        val resetB = weeklyB?.resetTimeEpochSeconds
            ?: quotas[b.id]?.fiveHourQuotasForFamily(family)?.firstOrNull()?.resetTimeEpochSeconds
            ?: Long.MAX_VALUE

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

        return a.id.compareTo(b.id)
    }
}
