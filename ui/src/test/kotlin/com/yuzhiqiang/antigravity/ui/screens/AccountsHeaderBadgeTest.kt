package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.presentation.AccountDisplaySorter
import kotlin.test.Test
import kotlin.test.assertEquals

class AccountsHeaderBadgeTest {

    @Test
    fun selectedTagShowsDisplayOverTotalWithoutSearch() {
        assertEquals("3/20", calculateAccountsBadge(20, 3, "", selectedTag = "保留"))
        assertEquals("17/20", calculateAccountsBadge(20, 17, "   ", selectedTag = "group"))
        assertEquals("0/20", calculateAccountsBadge(20, 0, "", selectedTag = "empty"))
        assertEquals("1/20", calculateAccountsBadge(20, 1, "alice", selectedTag = "保留"))
    }

    @Test
    fun blankOrEmptySearchQueryShowsTotalCountOnly() {
        assertEquals("0", calculateAccountsBadge(totalCount = 0, displayCount = 0, searchQuery = ""))
        assertEquals("3", calculateAccountsBadge(totalCount = 3, displayCount = 3, searchQuery = ""))
        assertEquals("3", calculateAccountsBadge(totalCount = 3, displayCount = 2, searchQuery = "   "))
        assertEquals("5", calculateAccountsBadge(totalCount = 5, displayCount = 1, searchQuery = "\t\n"))
        assertEquals("100", calculateAccountsBadge(totalCount = 100, displayCount = 100, searchQuery = "   \t  "))
    }

    @Test
    fun nonBlankSearchQueryShowsDisplayOverTotalBadge() {
        assertEquals("0/0", calculateAccountsBadge(totalCount = 0, displayCount = 0, searchQuery = "search"))
        assertEquals("3/3", calculateAccountsBadge(totalCount = 3, displayCount = 3, searchQuery = "match"))
        assertEquals("1/3", calculateAccountsBadge(totalCount = 3, displayCount = 1, searchQuery = "alice"))
        assertEquals("0/3", calculateAccountsBadge(totalCount = 3, displayCount = 0, searchQuery = "missing"))
        assertEquals("1/3", calculateAccountsBadge(totalCount = 3, displayCount = 1, searchQuery = "  alice  "))
        assertEquals("42/100", calculateAccountsBadge(totalCount = 100, displayCount = 42, searchQuery = "developer"))
    }

    @Test
    fun displaySorterIntegratedWithBadgeCalculation() {
        val accounts = listOf(
            account("1", "alice@example.com"),
            account("2", "bob@example.com"),
            account("3", "charlie@example.com")
        )
        val cases = listOf(
            "" to "3",
            "   " to "3",
            "alice" to "1/3",
            "  alice  " to "1/3",
            "example.com" to "3/3",
            "notfound" to "0/3"
        )
        for ((query, expectedBadge) in cases) {
            val displayed = AccountDisplaySorter.calculateDisplayAccounts(
                accounts = accounts,
                searchQuery = query,
                sortMode = AccountsSortMode.DEFAULT,
                quotas = emptyMap(),
                effectiveHostAccount = null,
                ideActiveEmail = null,
                appCliActiveEmail = null,
                isRelayEnabled = false,
                topRelayAccounts = emptyList()
            )
            val badge = calculateAccountsBadge(accounts.size, displayed.size, query)
            assertEquals(expectedBadge, badge, "Query '$query' should format badge as '$expectedBadge'")
        }

        // Empty accounts list edge cases
        assertEquals("0", calculateAccountsBadge(0, 0, ""))
        assertEquals("0", calculateAccountsBadge(0, 0, "   "))
        assertEquals("0/0", calculateAccountsBadge(0, 0, "missing"))
    }

    @Test
    fun sortLabelsAndPinActiveAreAvailableInChineseAndEnglish() {
        assertEquals("待验证", StringsZh.accountsBadgeRestricted)
        assertEquals("Pending Verification", StringsEn.accountsBadgeRestricted)
        assertEquals("2 失效", StringsZh.accountsHeaderExpiredBadge(2))
        assertEquals("2 Expired", StringsEn.accountsHeaderExpiredBadge(2))

        for (mode in AccountsSortMode.entries) {
            val zhAsc = mode.label(StringsZh, AccountsSortDirection.ASC)
            val zhDesc = mode.label(StringsZh, AccountsSortDirection.DESC)
            val enAsc = mode.label(StringsEn, AccountsSortDirection.ASC)
            val enDesc = mode.label(StringsEn, AccountsSortDirection.DESC)

            assertEquals(true, zhAsc.isNotBlank())
            assertEquals(true, zhDesc.isNotBlank())
            assertEquals(true, enAsc.isNotBlank())
            assertEquals(true, enDesc.isNotBlank())
        }
    }

    @Test
    fun calculateExpiredAccountsCountDetectsStatusAndSnapshotExpired() {
        val healthy = account("1", "healthy@example.com")
        val statusExpired = account("2", "expired@example.com").copy(
            status = com.yuzhiqiang.antigravity.domain.model.account.AccountStatus.EXPIRED
        )
        val snapshotExpired = account("3", "401@example.com")
        val quotas = mapOf(
            "3" to com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
                accountId = "3",
                email = "401@example.com",
                fetchedAt = 1000L,
                isError = true,
                errorMessage = "HTTP 401 Unauthorized: Access Token 已失效"
            )
        )

        assertEquals(0, calculateExpiredAccountsCount(listOf(healthy), quotas))
        assertEquals(2, calculateExpiredAccountsCount(listOf(healthy, statusExpired, snapshotExpired), quotas))
    }

    private fun account(id: String, email: String) = AccountInfo(
        id = id,
        profile = AccountProfile(email = email),
        tokens = OAuthTokens("access", "refresh", 0L),
        addedAt = 0L,
        lastRefreshedAt = 0L
    )
}
