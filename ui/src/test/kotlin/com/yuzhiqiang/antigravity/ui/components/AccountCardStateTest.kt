package com.yuzhiqiang.antigravity.ui.components

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountCardStateTest {

    @Test
    fun testDefaultStateHasNoActiveModel() {
        val state = AccountCardState()
        assertFalse(state.effectiveGeminiActive)
        assertFalse(state.effectiveClaudeActive)
        assertFalse(state.isDualModelServing)
    }

    @Test
    fun testExplicitGeminiActiveOnly() {
        val state = AccountCardState(
            isGeminiActive = true,
            isClaudeActive = false
        )
        assertTrue(state.effectiveGeminiActive)
        assertFalse(state.effectiveClaudeActive)
        assertFalse(state.isDualModelServing)
    }

    @Test
    fun testExplicitClaudeActiveOnly() {
        val state = AccountCardState(
            isGeminiActive = false,
            isClaudeActive = true
        )
        assertFalse(state.effectiveGeminiActive)
        assertTrue(state.effectiveClaudeActive)
        assertFalse(state.isDualModelServing)
    }

    @Test
    fun testExplicitDualModelActive() {
        val state = AccountCardState(
            isGeminiActive = true,
            isClaudeActive = true
        )
        assertTrue(state.effectiveGeminiActive)
        assertTrue(state.effectiveClaudeActive)
        assertTrue(state.isDualModelServing)
    }

    @Test
    fun testFallbackWhenActivelyServingWithGeminiFamily() {
        val state = AccountCardState(
            isActivelyServing = true,
            servingModelFamily = "gemini-2.5-flash"
        )
        assertTrue(state.effectiveGeminiActive)
        assertFalse(state.effectiveClaudeActive)
        assertFalse(state.isDualModelServing)
    }

    @Test
    fun testFallbackWhenActivelyServingWithClaudeFamily() {
        val state = AccountCardState(
            isActivelyServing = true,
            servingModelFamily = "claude-3-7-sonnet"
        )
        assertFalse(state.effectiveGeminiActive)
        assertTrue(state.effectiveClaudeActive)
        assertFalse(state.isDualModelServing)
    }

    @Test
    fun testFallbackWhenActivelyServingWithMixedFamily() {
        val state = AccountCardState(
            isActivelyServing = true,
            servingModelFamily = "mixed"
        )
        assertTrue(state.effectiveGeminiActive)
        assertTrue(state.effectiveClaudeActive)
        assertTrue(state.isDualModelServing)
    }

    @Test
    fun testFallbackWhenActivelyServingWithNullFamilyDefaultsToGemini() {
        val state = AccountCardState(
            isActivelyServing = true,
            servingModelFamily = null
        )
        assertTrue(state.effectiveGeminiActive)
        assertFalse(state.effectiveClaudeActive)
        assertFalse(state.isDualModelServing)
    }

    @Test
    fun testExplicitFlagsOverrideFallbackServingFamily() {
        // 当显式指定 isClaudeActive = true 且 isGeminiActive = false 时，即使 family 包含 gemini 也由 Claude 生效
        val state = AccountCardState(
            isActivelyServing = true,
            servingModelFamily = "gemini",
            isClaudeActive = true,
            isGeminiActive = false
        )
        assertFalse(state.effectiveGeminiActive)
        assertTrue(state.effectiveClaudeActive)
        assertFalse(state.isDualModelServing)
    }

    @Test
    fun testFallbackWhenActivelyServingWithCompoundGeminiAndClaudeFamily() {
        val state = AccountCardState(
            isActivelyServing = true,
            servingModelFamily = "gemini-2.5-pro,claude-3-7-sonnet"
        )
        assertTrue(state.effectiveGeminiActive)
        assertTrue(state.effectiveClaudeActive)
        assertTrue(state.isDualModelServing)
    }

    @Test
    fun testModelTabDefaultsToGeminiAndAllowsClaude() {
        val defaultState = AccountCardState()
        assertEquals(com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.GEMINI, defaultState.modelTab)

        val claudeState = AccountCardState(modelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE)
        assertEquals(com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE, claudeState.modelTab)
    }

    @Test
    fun testFallbackWhenActivelyServingWithUnknownThirdPartyModel() {
        val state = AccountCardState(
            isActivelyServing = true,
            servingModelFamily = "gpt-4o"
        )
        assertFalse(state.effectiveGeminiActive)
        assertFalse(state.effectiveClaudeActive)
        assertFalse(state.isDualModelServing)
    }
}
