package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode
import kotlin.test.Test
import kotlin.test.assertEquals

class AccountDisplaySorterTest {

    private fun createDummyAccount(id: String, email: String, isActive: Boolean = false, addedAt: Long = 0L): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(email = email, name = id, tier = AccountTier.FREE),
            tokens = OAuthTokens(accessToken = "token", refreshToken = "refresh", expiryTimestamp = 0L),
            isActive = isActive,
            addedAt = addedAt
        )
    }

    @Test
    fun testHostActiveRankPrioritizesIdeAndAppCliLogins() {
        val accIde = createDummyAccount("1", "ide@test.com")
        val accCli = createDummyAccount("2", "cli@test.com")
        val accBoth = createDummyAccount("3", "both@test.com")
        val accNormal = createDummyAccount("4", "normal@test.com")

        val accounts = listOf(accNormal, accCli, accIde, accBoth)
        val sorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = accNormal,
            ideActiveEmail = "both@test.com",
            appCliActiveEmail = "both@test.com",
            isRelayEnabled = false,
            topRelayAccounts = emptyList()
        )

        // both@test.com 同时为两个宿主登录，优先级为 0，排在第一位
        assertEquals("both@test.com", sorted.first().email)
    }

    @Test
    fun testSearchQueryFiltersAccountsByEmailOrName() {
        val a1 = createDummyAccount("1", "alice@google.com")
        val a2 = createDummyAccount("2", "bob@openai.com")

        val filtered = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = listOf(a1, a2),
            searchQuery = "alice",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = null,
            ideActiveEmail = null,
            appCliActiveEmail = null,
            isRelayEnabled = false,
            topRelayAccounts = emptyList()
        )

        assertEquals(1, filtered.size)
        assertEquals("alice@google.com", filtered.first().email)
    }
}
