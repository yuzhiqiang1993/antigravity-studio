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

        // Short email
        val shortModel = model.copy(email = "ab@example.com")
        // ab length is 2, 2/2 = 1, coerced in 2..4 -> 2 characters: "ab"
        assertEquals("ab****@example.com", shortModel.maskedEmail())

        // Non-email string fallback
        val invalidModel = model.copy(email = "notanemail")
        assertEquals("notanemail", invalidModel.maskedEmail())
    }
}
