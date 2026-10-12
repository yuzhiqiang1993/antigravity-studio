package com.yuzhiqiang.antigravity.ui.screens

import kotlin.test.Test
import kotlin.test.assertEquals

class AccountsViewTypesTest {

    @Test
    fun testDefaultSortDirections() {
        assertEquals(AccountsSortDirection.DESC, AccountsSortMode.DEFAULT.defaultDirection)
        assertEquals(AccountsSortDirection.DESC, AccountsSortMode.CLAUDE_PRIORITY.defaultDirection)
        assertEquals(AccountsSortDirection.DESC, AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC.defaultDirection)
        assertEquals(AccountsSortDirection.DESC, AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC.defaultDirection)

        assertEquals(AccountsSortDirection.ASC, AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC.defaultDirection)
        assertEquals(AccountsSortDirection.ASC, AccountsSortMode.GEMINI_WEEKLY_RESET_ASC.defaultDirection)
        assertEquals(AccountsSortDirection.ASC, AccountsSortMode.CLAUDE_AVAILABILITY.defaultDirection)
        assertEquals(AccountsSortDirection.ASC, AccountsSortMode.EMAIL_ASC.defaultDirection)
    }

    @Test
    fun testSortDirectionOpposite() {
        assertEquals(AccountsSortDirection.DESC, AccountsSortDirection.ASC.opposite)
        assertEquals(AccountsSortDirection.ASC, AccountsSortDirection.DESC.opposite)
    }

    @Test
    fun testCalculateAccountsBadge() {
        // 无搜索、无标签过滤：显示总数
        assertEquals("10", calculateAccountsBadge(totalCount = 10, displayCount = 10, searchQuery = "", selectedTag = null))
        assertEquals("10", calculateAccountsBadge(totalCount = 10, displayCount = 10, searchQuery = "   ", selectedTag = null))

        // 有搜索查询：显示 匹配数/总数
        assertEquals("3/10", calculateAccountsBadge(totalCount = 10, displayCount = 3, searchQuery = "test", selectedTag = null))

        // 有标签过滤：显示 匹配数/总数
        assertEquals("5/10", calculateAccountsBadge(totalCount = 10, displayCount = 5, searchQuery = "", selectedTag = "Work"))

        // 同时有搜索与标签：显示 匹配数/总数
        assertEquals("2/10", calculateAccountsBadge(totalCount = 10, displayCount = 2, searchQuery = "dev", selectedTag = "Work"))
    }

    private fun createTestAccount(
        id: String = "acc-1",
        email: String = "demo027@lab.test",
        tier: com.yuzhiqiang.antigravity.domain.model.account.AccountTier = com.yuzhiqiang.antigravity.domain.model.account.AccountTier.PRO,
        claudeStatus: com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus = com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.AVAILABLE,
        tags: List<String> = emptyList()
    ): com.yuzhiqiang.antigravity.domain.model.account.AccountInfo {
        return com.yuzhiqiang.antigravity.domain.model.account.AccountInfo(
            id = id,
            profile = com.yuzhiqiang.antigravity.domain.model.account.AccountProfile(
                email = email,
                name = "Tester",
                tier = tier
            ),
            tokens = com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens(
                accessToken = "mock-access",
                refreshToken = "mock-refresh",
                expiryTimestamp = System.currentTimeMillis() / 1000L + 3600L
            ),
            claudeStatus = claudeStatus,
            tags = tags
        )
    }

    private fun createTestSnapshot(
        accountId: String = "acc-1",
        proChannelTier: com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier = com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.COMMERCIAL_PAID,
        groups: List<com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup> = emptyList(),
        models: List<com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo> = emptyList()
    ): com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot {
        return com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = accountId,
            email = "demo027@lab.test",
            fetchedAt = System.currentTimeMillis(),
            tierName = "PRO",
            proChannelTier = proChannelTier,
            groups = groups,
            models = models
        )
    }

    @Test
    fun testIsClaudeEligibleAccount_RestrictedStatusAlwaysRejected() {
        // 1. 明确标记为受限时，无论快照或层级如何，坚决拒绝
        val restrictedAccount = createTestAccount(
            claudeStatus = com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RESTRICTED
        )
        val paidSnapshot = createTestSnapshot(
            proChannelTier = com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.COMMERCIAL_PAID
        )
        kotlin.test.assertFalse(isClaudeEligibleAccount(restrictedAccount, paidSnapshot))
        kotlin.test.assertFalse(isClaudeEligibleAccount(restrictedAccount, null))
    }

    @Test
    fun testIsClaudeEligibleAccount_AuthoritativeSnapshotExclusivityDefendsBreakthrough() {
        // 2. 【核心防击穿验证】快照存在时，以快照为权威判定：
        // 未打标签的 Jio 账号（PROMO_GEMINI_ONLY），即便 profile.tier == PRO 且无 jio tag，快照权威排他拦截！
        val untaggedJioAccount = createTestAccount(
            tier = com.yuzhiqiang.antigravity.domain.model.account.AccountTier.PRO,
            tags = emptyList()
        )
        val jioSnapshot = createTestSnapshot(
            proChannelTier = com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.PROMO_GEMINI_ONLY,
            groups = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = emptyList()
                )
            )
        )
        kotlin.test.assertFalse(
            isClaudeEligibleAccount(untaggedJioAccount, jioSnapshot),
            "已拉取快照且确认为 PROMO_GEMINI_ONLY 的账号，决不能被 profile.tier == PRO 兜底击穿放行！"
        )

        // 3. 商业付费 Pro (COMMERCIAL_PAID) -> 具有权限
        val paidSnapshot = createTestSnapshot(
            proChannelTier = com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.COMMERCIAL_PAID
        )
        kotlin.test.assertTrue(isClaudeEligibleAccount(untaggedJioAccount, paidSnapshot))

        // 4. 促销过渡期 Pro (PROMO_EXPIRING) -> 具有权限
        val expiringSnapshot = createTestSnapshot(
            proChannelTier = com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.PROMO_EXPIRING
        )
        kotlin.test.assertTrue(isClaudeEligibleAccount(untaggedJioAccount, expiringSnapshot))

        // 5. 快照中包含 Claude 配额分组 -> 具有权限
        val quotaClaudeSnapshot = createTestSnapshot(
            proChannelTier = com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.FREE,
            groups = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude 3.5 Sonnet",
                    buckets = emptyList()
                )
            )
        )
        kotlin.test.assertTrue(isClaudeEligibleAccount(untaggedJioAccount, quotaClaudeSnapshot))
    }

    @Test
    fun testIsClaudeEligibleAccount_OfflineFallbackWhenSnapshotNull() {
        // 6. 快照尚未拉取的离线冷启动态：基于静态账号层级与标签保守推测
        val normalPro = createTestAccount(
            tier = com.yuzhiqiang.antigravity.domain.model.account.AccountTier.PRO,
            tags = emptyList()
        )
        kotlin.test.assertTrue(isClaudeEligibleAccount(normalPro, null))

        val jioTaggedPro = createTestAccount(
            tier = com.yuzhiqiang.antigravity.domain.model.account.AccountTier.PRO,
            tags = listOf("Jio")
        )
        kotlin.test.assertFalse(isClaudeEligibleAccount(jioTaggedPro, null))

        val freeAccount = createTestAccount(
            tier = com.yuzhiqiang.antigravity.domain.model.account.AccountTier.FREE,
            tags = emptyList()
        )
        kotlin.test.assertFalse(isClaudeEligibleAccount(freeAccount, null))
    }
}
