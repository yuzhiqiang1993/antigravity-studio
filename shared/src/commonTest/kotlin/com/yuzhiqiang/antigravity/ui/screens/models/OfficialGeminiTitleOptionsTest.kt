package com.yuzhiqiang.antigravity.ui.screens.models

import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class OfficialGeminiTitleOptionsTest {

    @Test
    fun testEmptyListReturnsDefaultGeminiOptions() {
        val options = resolveOfficialGeminiTitleOptions(emptyList())
        assertEquals(DEFAULT_OFFICIAL_GEMINI_TITLE_OPTIONS.size, options.size)
        assertTrue(options.any { it.id == "gemini-3.8-flash-high" })
        assertTrue(options.all { it.id.contains("gemini", ignoreCase = true) })
    }

    @Test
    fun testFiltersOutNonGeminiModelsAndExtractsVariants() {
        val mockModels = listOf(
            OfficialCatalogModel(
                catalogModelId = "gemini-3.8-flash-high",
                displayName = "Gemini 3.8 Flash (High)",
                supportsReasoning = true,
                roles = listOf("agent")
            ),
            OfficialCatalogModel(
                catalogModelId = "gemini-3.8-flash-medium",
                displayName = "Gemini 3.8 Flash (Medium)",
                supportsReasoning = true,
                roles = listOf("agent")
            ),
            OfficialCatalogModel(
                catalogModelId = "claude-sonnet-4.6",
                displayName = "Claude Sonnet 4.6 (Thinking)",
                supportsReasoning = true,
                roles = listOf("agent")
            ),
            OfficialCatalogModel(
                catalogModelId = "claude-opus-4.6",
                displayName = "Claude Opus 4.6 (Thinking)",
                supportsReasoning = true,
                roles = listOf("agent")
            )
        )

        val options = resolveOfficialGeminiTitleOptions(mockModels)
        assertEquals(2, options.size)
        assertEquals("gemini-3.8-flash-high", options[0].id)
        assertEquals("Gemini 3.8 Flash (High)", options[0].displayName)
        assertEquals("gemini-3.8-flash-medium", options[1].id)
        assertEquals("Gemini 3.8 Flash (Medium)", options[1].displayName)

        // 确保绝对没有 Claude
        assertTrue(options.none { it.id.contains("claude", ignoreCase = true) })
        assertTrue(options.none { it.displayName.contains("claude", ignoreCase = true) })
    }
}
