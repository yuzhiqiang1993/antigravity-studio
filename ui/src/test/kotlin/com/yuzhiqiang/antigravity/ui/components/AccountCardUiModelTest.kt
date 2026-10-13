package com.yuzhiqiang.antigravity.ui.components

import com.yuzhiqiang.antigravity.domain.model.account.*
import kotlin.test.*

class AccountCardUiModelTest {

    @Test
    fun testToUiModelMapsAllFieldsCorrectly() {
        val account = AccountInfo(
            id = "acc-001",
            profile = AccountProfile(
                email = "alice@example.com",
                name = "Alice",
                avatarUrl = "https://example.com/avatar.png",
                tier = AccountTier.PRO
            ),
            tokens = OAuthTokens(
                accessToken = "super-secret-access-token",
                refreshToken = "super-secret-refresh-token",
                expiryTimestamp = 123456789L
            ),
            claudeStatus = ClaudeStatus.AVAILABLE,
            geminiStatus = ModelAvailabilityStatus.AVAILABLE,
            tags = listOf("work", "dev"),
            sortOrder = 42,
            lastRefreshedAt = 987654321L,
            customNote = "Primary account",
            proxyConfig = AccountProxyConfig(enabled = true, host = "127.0.0.1", port = 1080)
        )

        val uiModel = account.toUiModel()

        assertEquals("acc-001", uiModel.id)
        assertEquals("alice@example.com", uiModel.email)
        assertEquals("Alice", uiModel.name)
        assertEquals("https://example.com/avatar.png", uiModel.avatarUrl)
        assertEquals(AccountTier.PRO, uiModel.tier)
        assertEquals(ClaudeStatus.AVAILABLE, uiModel.claudeStatus)
        assertEquals(ModelAvailabilityStatus.AVAILABLE, uiModel.geminiStatus)
        assertEquals(listOf("work", "dev"), uiModel.tags)
        assertEquals(42, uiModel.weight)
        assertEquals(987654321L, uiModel.lastUpdated)
        assertEquals("Primary account", uiModel.customNote)
        assertEquals(true, uiModel.proxyConfig?.enabled)
        assertEquals(1080, uiModel.proxyConfig?.port)
    }

    @Test
    fun testToUiModelNameFallbackHierarchy() {
        // 1. Profile name takes precedence if non-blank
        val accWithName = AccountInfo(
            id = "1",
            profile = AccountProfile(email = "test@example.com", name = "Explicit Name"),
            tokens = OAuthTokens("a", "r", 0L),
            customNote = "Some Note"
        )
        assertEquals("Explicit Name", accWithName.toUiModel().name)

        // 2. Custom note takes precedence if profile name is null or blank
        val accWithNote = AccountInfo(
            id = "2",
            profile = AccountProfile(email = "test@example.com", name = ""),
            tokens = OAuthTokens("a", "r", 0L),
            customNote = "My Custom Note"
        )
        assertEquals("My Custom Note", accWithNote.toUiModel().name)

        // 3. Email fallback if both are empty
        val accBare = AccountInfo(
            id = "3",
            profile = AccountProfile(email = "bare@example.com", name = null),
            tokens = OAuthTokens("a", "r", 0L),
            customNote = null
        )
        assertEquals("bare@example.com", accBare.toUiModel().name)
    }

    @Test
    fun testPhysicalCredentialIsolation() {
        // 物理隔离保证：AccountCardUiModel 类结构中绝对不包含 OAuthTokens 或 token 明文字段
        val modelClass = AccountCardUiModel::class.java
        val fieldNames = modelClass.declaredFields.map { it.name.lowercase() }

        assertFalse(fieldNames.any { it.contains("token") }, "AccountCardUiModel 严禁包含 token 字段")
        assertFalse(fieldNames.any { it.contains("secret") }, "AccountCardUiModel 严禁包含 secret 字段")
        assertFalse(modelClass.declaredFields.any { it.type == OAuthTokens::class.java }, "AccountCardUiModel 严禁持有 OAuthTokens 类型")

        // 方法与返回类型防御检查：严禁对外暴露返回 OAuthTokens 的方法
        val methodNames = modelClass.declaredMethods.map { it.name.lowercase() }
        assertFalse(methodNames.any { it.contains("token") || it.contains("secret") }, "AccountCardUiModel 严禁包含 token/secret 方法")
        assertFalse(modelClass.declaredMethods.any { it.returnType == OAuthTokens::class.java }, "AccountCardUiModel 严禁有返回 OAuthTokens 的方法")
    }

    @Test
    fun testMaskedEmail() {
        val model = AccountCardUiModel(
            id = "1",
            email = "developer@example.com",
            name = "Dev",
            avatarUrl = null,
            tier = AccountTier.FREE,
            claudeStatus = ClaudeStatus.UNTESTED,
            tags = emptyList(),
            lastUpdated = 0L,
            weight = 0
        )
        // developer length is 9, 9/2 = 4, coerced in 2..4 -> 4 characters: "deve"
        assertEquals("deve****@example.com", model.maskedEmail())

        // Short email (2 chars: "ab")
        val shortModel = model.copy(email = "ab@example.com")
        assertEquals("ab****@example.com", shortModel.maskedEmail())

        // Single character local part ("a")
        val singleCharModel = model.copy(email = "a@example.com")
        assertEquals("a****@example.com", singleCharModel.maskedEmail())

        // Non-email string fallback
        val invalidModel = model.copy(email = "notanemail")
        assertEquals("notanemail", invalidModel.maskedEmail())

        // Empty string fallback
        val emptyModel = model.copy(email = "")
        assertEquals("", emptyModel.maskedEmail())

        // Multiple @ symbols fallback
        val multiAtModel = model.copy(email = "a@b@c.com")
        assertEquals("a@b@c.com", multiAtModel.maskedEmail())
    }

    @Test
    fun testResolveAnomalyDirectlyOnAccountCardUiModel() {
        val strings = com.yuzhiqiang.antigravity.i18n.StringsZh
        val expiredModel = AccountCardUiModel(
            id = "acc-exp",
            email = "exp@example.com",
            name = "Exp",
            avatarUrl = null,
            tier = AccountTier.FREE,
            claudeStatus = ClaudeStatus.UNTESTED,
            tags = emptyList(),
            lastUpdated = 0L,
            weight = 0,
            status = AccountStatus.EXPIRED,
            lastErrorMessage = "Refresh token revoked"
        )
        val anomaly = resolveAccountAnomaly(expiredModel, snapshot = null, s = strings)
        assertNotNull(anomaly)
        assertEquals("失效", anomaly.badgeLabel)
        assertEquals("Refresh token revoked", anomaly.rawError)
    }

    @Test
    fun testProChannelTierDefaultAndExplicit() {
        val defaultModel = AccountCardUiModel(
            id = "acc-default",
            email = "user@example.com",
            name = "User",
            avatarUrl = null,
            tier = AccountTier.PRO,
            claudeStatus = ClaudeStatus.AVAILABLE,
            tags = emptyList(),
            lastUpdated = 0L,
            weight = 0
        )
        assertEquals(AccountProChannelTier.FREE, defaultModel.proChannelTier)

        val explicitPaidModel = defaultModel.copy(proChannelTier = AccountProChannelTier.COMMERCIAL_PAID)
        assertEquals(AccountProChannelTier.COMMERCIAL_PAID, explicitPaidModel.proChannelTier)

        val explicitGeminiOnlyModel = defaultModel.copy(proChannelTier = AccountProChannelTier.PROMO_GEMINI_ONLY)
        assertEquals(AccountProChannelTier.PROMO_GEMINI_ONLY, explicitGeminiOnlyModel.proChannelTier)

        val explicitExpiringModel = defaultModel.copy(proChannelTier = AccountProChannelTier.PROMO_EXPIRING)
        assertEquals(AccountProChannelTier.PROMO_EXPIRING, explicitExpiringModel.proChannelTier)
    }

    @Test
    fun testToUiModelMapsProChannelTier() {
        val baseAccount = AccountInfo(
            id = "acc-tier-test",
            profile = AccountProfile(email = "tier@example.com", tier = AccountTier.PRO),
            tokens = OAuthTokens("a", "r", 0L),
            claudeStatus = ClaudeStatus.AVAILABLE
        )

        // 1. 常规 Pro 账号映射为 COMMERCIAL_PAID
        assertEquals(AccountProChannelTier.COMMERCIAL_PAID, baseAccount.toUiModel().proChannelTier)

        // 2. Claude 状态受限的 Pro 账号映射为 PROMO_GEMINI_ONLY
        val restrictedAccount = baseAccount.copy(claudeStatus = ModelAvailabilityStatus.RESTRICTED)
        assertEquals(AccountProChannelTier.PROMO_GEMINI_ONLY, restrictedAccount.toUiModel().proChannelTier)

        // 3. 携带 Jio 标签的 Pro 账号自动映射为 PROMO_GEMINI_ONLY
        val jioAccount = baseAccount.copy(tags = listOf("Jio", "prod"))
        assertEquals(AccountProChannelTier.PROMO_GEMINI_ONLY, jioAccount.toUiModel().proChannelTier)

        // 4. FREE 账号始终映射为 FREE
        val freeAccount = baseAccount.copy(profile = AccountProfile(email = "free@example.com", tier = AccountTier.FREE))
        assertEquals(AccountProChannelTier.FREE, freeAccount.toUiModel().proChannelTier)

        // 5. 认证失败（EXPIRED）的 Pro 账号映射为 FREE（不盲目打付费标）
        val expiredAccount = baseAccount.copy(status = AccountStatus.EXPIRED)
        assertEquals(AccountProChannelTier.FREE, expiredAccount.toUiModel().proChannelTier)
    }

    @Test
    fun testAccountQuotaSnapshotEffectiveProChannelTier() {
        // 1. 方案 A：显式指定的 PROMO_EXPIRING 统一归一化为全功能 Pro (COMMERCIAL_PAID)
        val explicitSnapshot = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc-1",
            email = "user@example.com",
            tier = AccountTier.PRO,
            isPro = true,
            proChannelTier = AccountProChannelTier.PROMO_EXPIRING
        )
        assertEquals(AccountProChannelTier.COMMERCIAL_PAID, explicitSnapshot.effectiveProChannelTier)

        // 2. 针对旧版本反序列化快照（proChannelTier 默认 FREE，但 groups 仅有 Gemini）：自动推导为 PROMO_GEMINI_ONLY
        val legacyJioSnapshot = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc-jio",
            email = "jio@example.com",
            tier = AccountTier.PRO,
            isPro = true,
            proChannelTier = AccountProChannelTier.FREE,
            groups = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup(family = "gemini", label = "Gemini", displayName = "Gemini Models")
            )
        )
        assertEquals(AccountProChannelTier.PROMO_GEMINI_ONLY, legacyJioSnapshot.effectiveProChannelTier)

        // 3. 旧版本反序列化快照（groups 包含 Claude）：自动推导为 COMMERCIAL_PAID
        val legacyPaidSnapshot = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc-paid",
            email = "paid@example.com",
            tier = AccountTier.PRO,
            isPro = true,
            proChannelTier = AccountProChannelTier.FREE,
            groups = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup(family = "gemini", label = "Gemini", displayName = "Gemini Models"),
                com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup(family = "claude", label = "Claude", displayName = "Claude and GPT models")
            )
        )
        assertEquals(AccountProChannelTier.COMMERCIAL_PAID, legacyPaidSnapshot.effectiveProChannelTier)

        // 4. FREE 账号快照始终为 FREE
        val freeSnapshot = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc-free",
            email = "free@example.com",
            tier = AccountTier.FREE,
            isPro = false,
            proChannelTier = AccountProChannelTier.FREE
        )
        assertEquals(AccountProChannelTier.FREE, freeSnapshot.effectiveProChannelTier)
    }
}

