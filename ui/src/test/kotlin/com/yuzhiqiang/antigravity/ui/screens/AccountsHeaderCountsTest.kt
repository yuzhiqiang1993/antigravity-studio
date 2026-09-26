package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import kotlin.test.Test
import kotlin.test.assertEquals

class AccountsHeaderCountsTest {
    @Test
    fun emptyAccountsIgnoreStaleRestrictedQuotas() {
        val counts = calculateAccountsHeaderCounts(
            emptyList(), mapOf("removed" to quota("removed", forbidden = true)), "", 0
        )
        assertEquals(AccountsHeaderCounts("0", 0, 0), counts)
    }

    @Test
    fun noRestrictedAccountsKeepOriginalTotalAndSearchBadges() {
        val accounts = listOf(account("a"), account("b"))
        val cases = listOf("" to 2, "   " to 2, "match" to 2, "a" to 1, "missing" to 0)
        val expectedBadges = listOf("2", "2", "2/2", "1/2", "0/2")
        cases.zip(expectedBadges).forEach { (input, badge) ->
            assertEquals(
                AccountsHeaderCounts(badge, 2, 0),
                calculateAccountsHeaderCounts(accounts, emptyMap(), input.first, input.second)
            )
        }
    }

    @Test
    fun partialAndAllRestrictedAccountsPartitionTheTotal() {
        val accounts = listOf(account("a"), account("b"), account("c"))
        val partial = mapOf("b" to quota("b", forbidden = true), "removed" to quota("removed", forbidden = true))
        assertEquals(AccountsHeaderCounts("3", 2, 1), calculateAccountsHeaderCounts(accounts, partial, "", 3))

        val all = accounts.associate { it.id to quota(it.id, forbidden = true) }
        assertEquals(AccountsHeaderCounts("3", 0, 3), calculateAccountsHeaderCounts(accounts, all, "", 3))
    }

    @Test
    fun searchHitsAndZeroHitsKeepCategoriesBasedOnAllAccounts() {
        val accounts = listOf(account("a"), account("b"), account("c"))
        val quotas = mapOf("c" to quota("c", forbidden = true))
        for (displayCount in 0..3) {
            val badge = "$displayCount/3"
            assertEquals(
                AccountsHeaderCounts(badge, 2, 1),
                calculateAccountsHeaderCounts(accounts, quotas, "query", displayCount)
            )
        }
    }

    @Test
    fun onlyWholeAccountForbiddenFlagCountsAsRestricted() {
        val accounts = listOf(
            account("missing"),
            account("expired").copy(status = AccountStatus.EXPIRED),
            account("error").copy(status = AccountStatus.ERROR),
            account("claude").copy(claudeStatus = ClaudeStatus.RESTRICTED),
            account("forbidden")
        )
        val quotas = mapOf(
            "expired" to quota("expired").copy(isError = true, errorMessage = "401 Token expired"),
            "error" to quota("error").copy(isError = true, errorMessage = "Network error"),
            "claude" to quota("claude").copy(models = listOf(
                ModelQuotaInfo("claude", "Claude", family = "claude", remainingFraction = 0.0)
            )),
            "forbidden" to quota("forbidden", forbidden = true)
        )
        assertEquals(AccountsHeaderCounts("5", 4, 1), calculateAccountsHeaderCounts(accounts, quotas, "", 5))
    }

    @Test
    fun claudeStatusQuotaAndResetChangesDoNotChangeCounts() {
        val claudeQuota = ModelQuotaInfo("claude", "Claude", family = "claude")
        for (status in ClaudeStatus.entries) {
            val accounts = listOf(account("a").copy(claudeStatus = status))
            for (model in listOf(claudeQuota, claudeQuota.copy(remainingFraction = 0.0, isExhausted = true, resetTimeEpochSeconds = 42L))) {
                val quotas = mapOf("a" to quota("a").copy(
                    models = listOf(model),
                    groups = listOf(QuotaGroup("claude", "Claude", "Claude", listOf(model)))
                ))
                assertEquals(AccountsHeaderCounts("1", 1, 0), calculateAccountsHeaderCounts(accounts, quotas, "", 1))
            }
        }
    }

    @Test
    fun refreshedForbiddenFlagUpdatesCountsInBothDirections() {
        val accounts = listOf(account("a"), account("b"))
        for (forbidden in listOf(false, true, false)) {
            val quotas = mapOf("a" to quota("a", forbidden))
            assertEquals(
                AccountsHeaderCounts("2", if (forbidden) 1 else 2, if (forbidden) 1 else 0),
                calculateAccountsHeaderCounts(accounts, quotas, "", 2)
            )
        }
    }

    @Test
    fun categoryLabelsAreAvailableInChineseAndEnglish() {
        assertEquals("正常", StringsZh.accountsCountNormal)
        assertEquals("受限", StringsZh.accountsBadgeRestricted)
        assertEquals("Normal", StringsEn.accountsCountNormal)
        assertEquals("Restricted", StringsEn.accountsBadgeRestricted)
    }

    @Test
    fun scopesAndSearchUseDisplayedOverTotalWithoutChangingGlobalCategories() {
        val accounts = listOf(account("a"), account("b"), account("c"))
        val quotas = mapOf("b" to quota("b", forbidden = true))
        for (scope in AccountsScope.entries) {
            for (query in listOf("", "   ", "example", "a@", "missing")) {
                val displayed = com.yuzhiqiang.antigravity.ui.presentation.AccountDisplaySorter.calculateDisplayAccounts(
                    accounts = accounts, searchQuery = query, sortMode = AccountsSortMode.DEFAULT,
                    quotas = quotas, effectiveHostAccount = null, ideActiveEmail = null,
                    appCliActiveEmail = null, isRelayEnabled = false, topRelayAccounts = emptyList(), scope = scope
                )
                val scopeSize = when (scope) {
                    AccountsScope.ALL -> 3
                    AccountsScope.UNRESTRICTED -> 2
                    AccountsScope.RESTRICTED -> 1
                }
                val expectedSize = when (query) {
                    "missing" -> 0
                    "a@" -> if (scope == AccountsScope.RESTRICTED) 0 else 1
                    else -> scopeSize
                }
                assertEquals(expectedSize, displayed.size)
                val badge = if (query.isNotBlank() || scope != AccountsScope.ALL) "$expectedSize/3" else "3"
                assertEquals(AccountsHeaderCounts(badge, 2, 1),
                    calculateAccountsHeaderCounts(accounts, quotas, query, displayed.size, scope), "$scope / $query")
            }
        }
        val allRestricted = accounts.associate { it.id to quota(it.id, forbidden = true) }
        assertEquals(AccountsHeaderCounts("3/3", 0, 3), calculateAccountsHeaderCounts(accounts, allRestricted, "", 3, AccountsScope.RESTRICTED))
        assertEquals(AccountsHeaderCounts("3/3", 3, 0), calculateAccountsHeaderCounts(accounts, emptyMap(), "", 3, AccountsScope.UNRESTRICTED))
        assertEquals(AccountsHeaderCounts("0/0", 0, 0), calculateAccountsHeaderCounts(emptyList(), emptyMap(), "", 0, AccountsScope.RESTRICTED))
        assertEquals(AccountsHeaderCounts("0/0", 0, 0), calculateAccountsHeaderCounts(emptyList(), emptyMap(), "query", 0))
    }

    @Test
    fun sortingScopeAndPinLabelsAreAvailableInChineseAndEnglish() {
        assertEquals(listOf("全部账号", "只看未受限账号", "只看受限账号", "使用中账号置顶"),
            listOf(StringsZh.accountsScopeAll, StringsZh.accountsScopeUnrestricted, StringsZh.accountsScopeRestricted, StringsZh.accountsPinActive))
        assertEquals(listOf("All accounts", "Unrestricted only", "Restricted only", "Pin active accounts"),
            listOf(StringsEn.accountsScopeAll, StringsEn.accountsScopeUnrestricted, StringsEn.accountsScopeRestricted, StringsEn.accountsPinActive))
    }

    private fun account(id: String) = AccountInfo(
        id = id,
        profile = AccountProfile(email = "$id@example.com"),
        tokens = OAuthTokens("access", "refresh", 0L),
        addedAt = 0L,
        lastRefreshedAt = 0L
    )

    private fun quota(id: String, forbidden: Boolean = false) = AccountQuotaSnapshot(
        accountId = id,
        email = "$id@example.com",
        fetchedAt = 0L,
        isForbidden = forbidden
    )
}
