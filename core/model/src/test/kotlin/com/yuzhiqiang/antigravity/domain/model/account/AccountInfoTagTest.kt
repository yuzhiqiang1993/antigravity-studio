package com.yuzhiqiang.antigravity.domain.model.account

import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountInfoTagTest {

    @Test
    fun matchesSearchQuery_matchesTags() {
        val account = AccountInfo(
            id = "acc-1",
            profile = AccountProfile(email = "test@example.com", name = "Test User"),
            tokens = OAuthTokens(accessToken = "access", refreshToken = "refresh", expiryTimestamp = 1000L),
            customNote = "个人专属",
            tags = listOf("主力", "Claude可用", "高配额")
        )

        assertTrue(account.matchesSearchQuery("主力"))
        assertTrue(account.matchesSearchQuery("claude"))
        assertTrue(account.matchesSearchQuery("高配额"))
        assertTrue(account.matchesSearchQuery("个人专属"))
        assertTrue(account.matchesSearchQuery("test@example.com"))
        assertFalse(account.matchesSearchQuery("备用"))
    }
}
