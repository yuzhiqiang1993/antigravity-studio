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

    @Test
    fun testIsServingInCurrentTabFollowsModelTabContext() {
        // 场景 1: 账号正在执行 Gemini 请求
        val geminiOnlyState = AccountCardState(
            isActivelyServing = true,
            isGeminiActive = true,
            isClaudeActive = false,
            modelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.GEMINI
        )
        assertTrue(geminiOnlyState.isServingInCurrentTab, "Gemini Tab 下 Gemini 服务号应显示活跃")

        // 切换到 Claude Tab 视角：原本正在使用 Gemini 的账号不应显示活跃（不应有跑马灯和使用中）
        val geminiViewedInClaudeTab = geminiOnlyState.copy(
            modelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE
        )
        assertFalse(geminiViewedInClaudeTab.isServingInCurrentTab, "Claude Tab 下无 Claude 请求的账号不应显示活跃")

        // 场景 2: 账号正在执行 Claude 请求
        val claudeOnlyState = AccountCardState(
            isActivelyServing = true,
            isGeminiActive = false,
            isClaudeActive = true,
            modelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE
        )
        assertTrue(claudeOnlyState.isServingInCurrentTab, "Claude Tab 下 Claude 服务号应显示活跃")

        val claudeViewedInGeminiTab = claudeOnlyState.copy(
            modelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.GEMINI
        )
        assertFalse(claudeViewedInGeminiTab.isServingInCurrentTab, "Gemini Tab 下无 Gemini 请求的账号不应显示活跃")

        // 场景 3: 账号空闲
        val idleState = AccountCardState(
            isActivelyServing = false,
            modelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE
        )
        assertFalse(idleState.isServingInCurrentTab)
    }
}
