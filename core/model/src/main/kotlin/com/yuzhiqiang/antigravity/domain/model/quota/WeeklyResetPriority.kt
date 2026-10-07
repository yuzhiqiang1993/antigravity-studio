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
        val resetDiff = (weeklyA?.resetTimeEpochSeconds ?: Long.MAX_VALUE)
            .compareTo(weeklyB?.resetTimeEpochSeconds ?: Long.MAX_VALUE)
        if (resetDiff != 0) return resetDiff

        val remainingDiff = (weeklyB?.remainingFraction ?: 0.0)
            .compareTo(weeklyA?.remainingFraction ?: 0.0)
        if (remainingDiff != 0) return remainingDiff

        return a.id.compareTo(b.id)
    }
}
