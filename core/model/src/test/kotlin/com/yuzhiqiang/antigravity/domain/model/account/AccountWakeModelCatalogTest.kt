package com.yuzhiqiang.antigravity.domain.model.account

import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import kotlin.test.*

class AccountWakeModelCatalogTest {

    @Test
    fun testExtractGeminiWakeOptions_fromOfficialCatalog() {
        val models = listOf(
            OfficialCatalogModel(
                catalogModelId = "gemini-3.7-flash-high",
                displayName = "Gemini 3.7 Flash (High)",
                providerVendor = "MODEL_PROVIDER_GOOGLE",
                agentSortOrder = 2
            ),
            OfficialCatalogModel(
                catalogModelId = "gemini-3.8-flash-high",
                displayName = "Gemini 3.8 Flash (High)",
                providerVendor = "MODEL_PROVIDER_GOOGLE",
                agentSortOrder = 0
            ),
            OfficialCatalogModel(
                catalogModelId = "gemini-3.8-flash-tiered",
                displayName = "Gemini 3.8 Flash (Tiered)",
                providerVendor = "MODEL_PROVIDER_GOOGLE",
                agentSortOrder = 1
            ),
            // 废弃模型应该被过滤掉
            OfficialCatalogModel(
                catalogModelId = "gemini-1.5-flash-deprecated",
                displayName = "Gemini 1.5 Flash (Deprecated)",
                providerVendor = "MODEL_PROVIDER_GOOGLE",
                isDeprecated = true
            ),
            // Claude 模型绝不能混入 Gemini 选项
            OfficialCatalogModel(
                catalogModelId = "claude-sonnet-4-6",
                displayName = "Claude Sonnet 4.6",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC",
                agentSortOrder = 0
            )
        )

        val geminiOptions = AccountWakeModelCatalog.extractGeminiWakeOptions(models)
        assertEquals(3, geminiOptions.size)

        // 验证排序：按 agentSortOrder 升序排列，排在首位（靠前位置）的正是最推荐核心模型
        assertEquals("gemini-3.8-flash-high", geminiOptions[0].id)
        assertEquals("Gemini 3.8 Flash (High)", geminiOptions[0].displayName)
        assertEquals("Google", geminiOptions[0].providerBadge)

        assertEquals("gemini-3.8-flash-tiered", geminiOptions[1].id)
        assertEquals("Gemini 3.8 Flash (Tiered)", geminiOptions[1].displayName)

        assertEquals("gemini-3.7-flash-high", geminiOptions[2].id)
        assertEquals("Gemini 3.7 Flash (High)", geminiOptions[2].displayName)
    }

    @Test
    fun testExtractClaudeWakeOptions_fromOfficialCatalog() {
        val models = listOf(
            OfficialCatalogModel(
                catalogModelId = "claude-opus-4-6-thinking",
                displayName = "Claude Opus 4.6 (Thinking)",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC",
                agentSortOrder = 1
            ),
            OfficialCatalogModel(
                catalogModelId = "claude-sonnet-4-6",
                displayName = "Claude Sonnet 4.6",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC",
                agentSortOrder = 0
            ),
            // 废弃模型
            OfficialCatalogModel(
                catalogModelId = "claude-3-haiku-deprecated",
                displayName = "Claude 3 Haiku",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC",
                isDeprecated = true
            ),
            // Gemini 模型绝不能混入 Claude 选项
            OfficialCatalogModel(
                catalogModelId = "gemini-3.8-flash-high",
                displayName = "Gemini 3.8 Flash (High)",
                providerVendor = "MODEL_PROVIDER_GOOGLE"
            )
        )

        val claudeOptions = AccountWakeModelCatalog.extractClaudeWakeOptions(models)
        assertEquals(2, claudeOptions.size)

        // 验证排序：排在首位（靠前位置）的是 agentSortOrder=0 的 claude-sonnet-4-6
        assertEquals("claude-sonnet-4-6", claudeOptions[0].id)
        assertEquals("Claude Sonnet 4.6", claudeOptions[0].displayName)
        assertEquals("Anthropic", claudeOptions[0].providerBadge)

        assertEquals("claude-opus-4-6-thinking", claudeOptions[1].id)
        assertEquals("Claude Opus 4.6 (Thinking)", claudeOptions[1].displayName)
    }

    @Test
    fun testDisabledModelIds_areFilteredOut() {
        val models = listOf(
            OfficialCatalogModel(
                catalogModelId = "gemini-3.8-flash-high",
                displayName = "Gemini 3.8 Flash (High)",
                providerVendor = "MODEL_PROVIDER_GOOGLE",
                agentSortOrder = 0
            ),
            OfficialCatalogModel(
                catalogModelId = "gemini-3.8-flash-tiered",
                displayName = "Gemini 3.8 Flash (Tiered)",
                providerVendor = "MODEL_PROVIDER_GOOGLE",
                agentSortOrder = 1
            )
        )

        val options = AccountWakeModelCatalog.extractGeminiWakeOptions(
            models = models,
            disabledModelIds = setOf("gemini-3.8-flash-high")
        )

        assertEquals(1, options.size)
        // 首个未禁用的模型成为靠前位置
        assertEquals("gemini-3.8-flash-tiered", options[0].id)
    }

    @Test
    fun testEmptyOfficialModels_fallsBackToDefaults() {
        val geminiOptions = AccountWakeModelCatalog.extractGeminiWakeOptions(emptyList())
        assertTrue(geminiOptions.isNotEmpty())
        assertEquals("gemini-3.8-flash-high", geminiOptions.first().id)

        val claudeOptions = AccountWakeModelCatalog.extractClaudeWakeOptions(emptyList())
        assertTrue(claudeOptions.isNotEmpty())
        assertEquals("claude-sonnet-4-6", claudeOptions.first().id)
    }

    @Test
    fun testIsGeminiModel_accuratelyIdentifiesGeminiVariants() {
        val g1 = OfficialCatalogModel(catalogModelId = "gemini-2.5-pro", displayName = "Gemini 2.5 Pro")
        assertTrue(AccountWakeModelCatalog.isGeminiModel(g1))

        // 仅属于 Google 但不属于 Gemini 族的模型（例如 text-embedding 或 imagen），绝不能误判为 Gemini
        val nonGeminiGoogle = OfficialCatalogModel(
            catalogModelId = "text-embedding-004",
            displayName = "Text Embedding 004",
            providerVendor = "MODEL_PROVIDER_GOOGLE",
            catalogApiProvider = "API_PROVIDER_GOOGLE_GEMINI"
        )
        assertFalse(AccountWakeModelCatalog.isGeminiModel(nonGeminiGoogle))

        val c1 = OfficialCatalogModel(
            catalogModelId = "claude-sonnet-4-6",
            displayName = "Claude Sonnet 4.6",
            providerVendor = "MODEL_PROVIDER_ANTHROPIC",
            catalogApiProvider = "API_PROVIDER_GOOGLE_GEMINI"
        )
        assertFalse(AccountWakeModelCatalog.isGeminiModel(c1))
    }

    @Test
    fun testAgentRolePrioritizedOverTabCompletion() {
        val models = listOf(
            OfficialCatalogModel(
                catalogModelId = "gemini-tab-completion",
                displayName = "Gemini Tab",
                roles = listOf("tab"),
                agentSortOrder = 0
            ),
            OfficialCatalogModel(
                catalogModelId = "gemini-3.8-flash-high",
                displayName = "Gemini 3.8 Flash (High)",
                roles = listOf("agent"),
                agentSortOrder = 1
            )
        )

        val options = AccountWakeModelCatalog.extractGeminiWakeOptions(models)
        assertEquals(1, options.size)
        assertEquals("gemini-3.8-flash-high", options.first().id)
    }

    @Test
    fun testCandidateIdsPreservedForWakeExecution() {
        val models = listOf(
            OfficialCatalogModel(
                catalogModelId = "claude-opus-catalog",
                displayName = "Claude Opus 4.6",
                runtimeModelId = "MODEL_PLACEHOLDER_M77",
                canonicalModelId = "claude-opus-4-6",
                providerModelId = "claude-opus-4-6@20260201",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC"
            )
        )

        val options = AccountWakeModelCatalog.extractClaudeWakeOptions(models)
        assertEquals(1, options.size)
        val opt = options.first()
        assertEquals("claude-opus-catalog", opt.id)
        assertTrue("claude-opus-catalog" in opt.candidateIds)
        assertTrue("claude-opus-4-6" in opt.candidateIds)
        assertTrue("MODEL_PLACEHOLDER_M77" in opt.candidateIds)
        assertTrue("claude-opus-4-6@20260201" in opt.candidateIds)
    }
}
