package com.yuzhiqiang.antigravity.domain.model.account

import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import kotlin.test.*

class ClaudeModelCatalogTest {
    @Test
    fun testExtractClaudeModelsFromOfficialCatalog() {
        val officialModels = listOf(
            OfficialCatalogModel(
                catalogModelId = "claude-3-5-sonnet",
                runtimeModelId = "claude-sonnet-4-6",
                displayName = "Claude 3.5 Sonnet",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC",
                agentSortOrder = 2
            ),
            OfficialCatalogModel(
                catalogModelId = "claude-3-7-sonnet",
                runtimeModelId = "claude-sonnet-4-6",
                displayName = "Claude 3.7 Sonnet",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC",
                agentSortOrder = 1
            ),
            // 废弃模型应该被过滤掉
            OfficialCatalogModel(
                catalogModelId = "claude-3-haiku-deprecated",
                displayName = "Claude 3 Haiku (Deprecated)",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC",
                isDeprecated = true
            ),
            // 非 Claude 模型应该被忽略
            OfficialCatalogModel(
                catalogModelId = "gemini-2.5-pro",
                displayName = "Gemini 2.5 Pro",
                providerVendor = "MODEL_PROVIDER_GOOGLE"
            )
        )

        val extracted = ClaudeModelCatalog.extractClaudeModels(officialModels)
        assertEquals(2, extracted.size)
        // 验证排序：按 agentSortOrder 升序，3.7 (order 1) 在前，3.5 (order 2) 在后
        assertEquals("claude-3-7-sonnet", extracted[0].id)
        assertEquals("Claude 3.7 Sonnet", extracted[0].displayName)
        assertTrue(extracted[0].candidateIds.contains("claude-3-7-sonnet"))
        assertTrue(extracted[0].candidateIds.contains("claude-sonnet-4-6"))

        assertEquals("claude-3-5-sonnet", extracted[1].id)
        assertEquals("Claude 3.5 Sonnet", extracted[1].displayName)
        assertTrue(extracted[1].candidateIds.contains("claude-3-5-sonnet"))
        assertTrue(extracted[1].candidateIds.contains("claude-sonnet-4-6"))
    }

    @Test
    fun testIsClaudeModelRecognizesSubBrandsAndProviders() {
        // 1. 无 claude 关键字，但以 sonnet / opus / haiku 命名的官方 Claude 模型
        val sonnetModel = OfficialCatalogModel(
            catalogModelId = "sonnet-3-7",
            displayName = "Sonnet 3.7",
            providerVendor = "MODEL_PROVIDER_GOOGLE" // 厂商可能是 Vertex / Google 托管
        )
        assertTrue(ClaudeModelCatalog.isClaudeModel(sonnetModel))

        val opusModel = OfficialCatalogModel(
            catalogModelId = "opus-4",
            displayName = "Opus 4",
            providerVendor = null
        )
        assertTrue(ClaudeModelCatalog.isClaudeModel(opusModel))

        val haikuModel = OfficialCatalogModel(
            catalogModelId = "haiku-3-5",
            displayName = "Haiku 3.5"
        )
        assertTrue(ClaudeModelCatalog.isClaudeModel(haikuModel))

        // 2. 厂商明确为 Anthropic
        val anthropicVendorModel = OfficialCatalogModel(
            catalogModelId = "custom-external-m1",
            displayName = "External M1",
            providerVendor = "MODEL_PROVIDER_ANTHROPIC"
        )
        assertTrue(ClaudeModelCatalog.isClaudeModel(anthropicVendorModel))

        val anthropicApiProviderModel = OfficialCatalogModel(
            catalogModelId = "custom-external-m2",
            displayName = "External M2",
            catalogApiProvider = "API_PROVIDER_ANTHROPIC"
        )
        assertTrue(ClaudeModelCatalog.isClaudeModel(anthropicApiProviderModel))

        // 3. 非 Claude / Anthropic 模型
        val geminiModel = OfficialCatalogModel(
            catalogModelId = "gemini-2.5-pro",
            displayName = "Gemini 2.5 Pro",
            providerVendor = "MODEL_PROVIDER_GOOGLE"
        )
        assertFalse(ClaudeModelCatalog.isClaudeModel(geminiModel))

        val gptModel = OfficialCatalogModel(
            catalogModelId = "gpt-4o",
            displayName = "GPT-4o",
            providerVendor = "MODEL_PROVIDER_OPENAI"
        )
        assertFalse(ClaudeModelCatalog.isClaudeModel(gptModel))
    }

}
