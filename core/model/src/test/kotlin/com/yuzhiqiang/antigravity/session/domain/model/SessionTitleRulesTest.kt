package com.yuzhiqiang.antigravity.session.domain.model

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class SessionTitleRulesTest {
    @Test
    fun trivialPromptsIgnoreCaseAndPunctuation() {
        for (prompt in listOf("", "  ", "好的！", "Hi, 你是什么模型", "who are you?", "OK", "commit", "continue")) {
            assertTrue(SessionTitleRules.isTrivialPrompt(prompt), prompt)
        }
        assertFalse(SessionTitleRules.isTrivialPrompt("修复登录态并发问题"))
        assertFalse(SessionTitleRules.isTrivialPrompt("Commit signing fails on macOS"))
    }

    @Test
    fun cleaningExtractsUserRequestAndStripsCommandsAndMetadata() {
        val raw = "<metadata>hidden</metadata><USER_REQUEST>\n/boost 优化网络连接重试机制 /hur\n详细说明\n</USER_REQUEST>"
        assertEquals("优化网络连接重试机制", SessionTitleRules.cleanRawPrompt(raw))
        assertEquals("修复账号切换问题", SessionTitleRules.cleanRawPrompt("**Task**: [计划] 修复账号切换问题"))
        assertEquals("", SessionTitleRules.cleanRawPrompt("<USER_REQUEST>"))
        assertEquals("Fix shared state", SessionTitleRules.cleanRawPrompt("<task>private</task>Fix shared state"))
    }

    @Test
    fun formattingUsesExplicitLimitAndKeepsSentenceSelection() {
        val text = "a".repeat(70)
        assertEquals("a".repeat(45) + "...", SessionTitleRules.formatCleanTitle(text, 45))
        assertEquals("a".repeat(60) + "...", SessionTitleRules.formatCleanTitle(text, 60))
        assertEquals("修复账号登录并发问题", SessionTitleRules.formatCleanTitle("好！修复账号登录并发问题！后续任务", 45))
        assertEquals("Refactor session parser", SessionTitleRules.formatCleanTitle("Refactor session parser /hur", 60))
        assertEquals("", SessionTitleRules.formatCleanTitle("", 45))
    }
}
