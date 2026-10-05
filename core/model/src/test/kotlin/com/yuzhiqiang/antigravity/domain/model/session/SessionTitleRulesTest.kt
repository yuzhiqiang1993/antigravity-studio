package com.yuzhiqiang.antigravity.domain.model.session

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class SessionTitleRulesTest {
    @Test
    fun chineseLimitCountsUnicodeCodePointsAndAllVisibleCharacters() {
        val title = "𠀀".repeat(20)
        assertTrue(SessionTitleRules.isWithinAiTitleLimit(title, true))
        assertFalse(SessionTitleRules.isWithinAiTitleLimit(title + "字", true))
        assertTrue(SessionTitleRules.isWithinAiTitleLimit("修复C#登录" + "字".repeat(14), true))
        assertFalse(SessionTitleRules.isWithinAiTitleLimit("修复C#登录" + "字".repeat(15), true))
    }

    @Test
    fun titleComparisonIgnoresTypographyAndCase() {
        assertEquals(
            SessionTitleRules.normalizeAiTitleForComparison("优化 AI 标题：选择"),
            SessionTitleRules.normalizeAiTitleForComparison("优化ＡＩ标题选择！")
        )
    }

    @Test
    fun aiTitleLimitsCountChineseCharactersAndEnglishWords() {
        val chinese = "会".repeat(20)
        val english = (List(27) { "compatibility" } + listOf("HTTP/2", "three-step", "client's")).joinToString("  ")
        assertTrue(SessionTitleRules.isWithinAiTitleLimit(chinese, true))
        assertFalse(SessionTitleRules.isWithinAiTitleLimit(chinese + "话", true))
        assertTrue(english.length > 96)
        assertTrue(SessionTitleRules.isWithinAiTitleLimit(english, false))
        assertFalse(SessionTitleRules.isWithinAiTitleLimit(english + " extra", false))
        assertEquals(english, SessionTitleRules.formatAiTitle(english + " extra", false))
        assertEquals(chinese, SessionTitleRules.formatAiTitle(chinese + "话", true))
        assertEquals("", SessionTitleRules.formatAiTitle("", false))
    }

    @Test
    fun markdownTitleLimitCanPreserveDetailsWithoutChangingTheDefault() {
        val title = "Refactor Session Title Prompts and Context Extraction Without Losing Key Constraints"
        assertEquals(title.take(60) + "...", SessionTitleRules.extractTitleFromMarkdown(sequenceOf("# $title"), isZh = false))
        assertEquals(title, SessionTitleRules.extractTitleFromMarkdown(sequenceOf("# $title"), isZh = false, maxLength = Int.MAX_VALUE))
    }

    @Test
    fun cleaningCanRetainMultipleLinesWithoutChangingFirstLineCallers() {
        val raw = "<metadata>private</metadata><USER_REQUEST>\n/boost 优化会话标题\n保留关键约束 /hur\n</USER_REQUEST>"
        assertEquals(listOf("优化会话标题", "保留关键约束"), SessionTitleRules.cleanPromptLines(raw).toList())
        assertEquals("优化会话标题", SessionTitleRules.cleanRawPrompt(raw))
    }

    @Test
    fun trivialPromptsIgnoreCaseAndPunctuation() {
        for (prompt in listOf("", "  ", "好的！", "Hi, 你是什么模型", "who are you?", "OK", "commit", "continue", "开始实现吧", "提交一版代码", "很好。提交一版代码", "功能没问题 提交一版")) {
            assertTrue(SessionTitleRules.isTrivialPrompt(prompt), prompt)
        }
        assertFalse(SessionTitleRules.isTrivialPrompt("修复登录态并发问题"))
        assertFalse(SessionTitleRules.isTrivialPrompt("Commit signing fails on macOS"))
        assertFalse(SessionTitleRules.isTrivialPrompt("提交失败时保留待提交内容"))
        assertFalse(SessionTitleRules.isTrivialPrompt("继续优化账号路由"))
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
