package com.yuzhiqiang.antigravity.data.session.title

import kotlinx.serialization.json.JsonPrimitive
import java.io.File
import java.nio.file.Files
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ConversationContextExtractorTest {
    @Test
    fun recentRequestsReplaceOldGoalsWithoutKeepingTheFirstFiveForever() = withFiles { root ->
        val requests = List(30) { "第${it}轮目标：" + "介绍旧功能的详细背景。".repeat(55) } +
            "现在改为排查支付回调超时，只分析原因，暂时不要修改代码。"
        val context = extract(root, requests)
        assertTrue(context.contains(requests.last()), context)
        assertFalse(context.contains("第0轮目标"), context)
        assertTrue(context.indexOf("第29轮目标") < context.indexOf("现在改为排查"), context)
        assertTrue(context.length <= 6000)
    }

    @Test
    fun codeAndSystemNoiseDoNotHideTheGoalInTheMiddle() = withFiles { root ->
        val request = "准备材料\n```kotlin\n" + "val noise = 123\n".repeat(1000) +
            "```\n我希望修复账号切换后用量面板不刷新的问题。\n<SYSTEM_MESSAGE>" +
            "内部工具通知".repeat(1000) + "</SYSTEM_MESSAGE>"
        val context = extract(root, listOf(request))
        assertTrue(context.contains("修复账号切换后用量面板不刷新"), context)
        assertFalse(context.contains("val noise"), context)
        assertFalse(context.contains("内部工具通知"), context)
        assertTrue(context.length < 1000)
    }

    @Test
    fun proseBudgetKeepsTheIntentInTheMiddle() = withFiles { root ->
        val request = "背景描述。".repeat(900) + "我希望增加离线缓存以支持断网阅读。" + "普通补充。".repeat(900)
        val context = extract(root, listOf(request))
        assertTrue(context.contains("我希望增加离线缓存以支持断网阅读"), context)
        assertTrue(context.length <= 6000)
    }

    @Test
    fun englishGoalAtTheEndOfLongProseSurvivesWithoutSplittingTechnicalNames() = withFiles { root ->
        val goal = "The goal is offline support for C# and System.Text.Json in version 8.0."
        val request = "Historical background describes the previous screen. ".repeat(150) + goal
        val context = extract(root, listOf(request))
        assertTrue(context.contains(goal), context)
        assertTrue(context.length <= 6000)
    }

    @Test
    fun truncatedUserContentIsRestoredByExactStepIndex() = withFiles { root ->
        File(root, "transcript.jsonl").writeText("""{"step_index":17,"type":"USER_INPUT","content":"先熟悉项目……","truncated_fields":["content"]}""")
        File(root, "transcript_full.jsonl").writeText(listOf(
            """{"step_index":7,"type":"USER_INPUT","content":"错误会话需求"}""",
            """{"step_index":17,"type":"USER_INPUT","content":"先熟悉项目，然后实现团队成员邀请功能。"}""",
            "invalid trailing data"
        ).joinToString("\n"))
        val context = ConversationContextExtractor().extractConversationContext(File(root, "transcript.jsonl"), null, null, null, "session", isZh = true)
        assertTrue(context.contains("实现团队成员邀请功能"), context)
        assertFalse(context.contains("错误会话需求"), context)
    }

    @Test
    fun missingFullTranscriptKeepsCompactContent() = withFiles { root ->
        File(root, "transcript.jsonl").writeText("""{"step_index":17,"type":"USER_INPUT","content":"排查上传失败原因","truncated_fields":["content"]}""")
        val context = ConversationContextExtractor().extractConversationContext(File(root, "transcript.jsonl"), null, null, null, "session", isZh = true)
        assertTrue(context.contains("排查上传失败原因"), context)
    }

    @Test
    fun cliMatchesSessionFieldAndKeepsRecentRequestsAheadOfDocumentFallback() = withFiles { root ->
        val history = File(root, "history.jsonl").apply { writeText(listOf(
            """{"sessionId":"session-other","display":"增加错误会话功能"}""",
            """{"sessionId":"another","display":"session 增加正文误匹配功能"}""",
            "malformed record",
            """{"sessionId":"session","display":"增加图片上传功能"}""",
            """{"sessionId":"session","display":"改为排查大图上传超时原因"}"""
        ).joinToString("\n")) }
        val task = File(root, "task.md").apply { writeText("# 重构过时登录流程") }
        val context = ConversationContextExtractor().extractConversationContext(null, task, null, history, "session", isZh = true)
        val requests = context.substringBefore("【辅助参考】")
        assertTrue(requests.contains("增加图片上传功能"), context)
        assertTrue(requests.contains("改为排查大图上传超时原因"), context)
        assertFalse(requests.contains("错误会话") || requests.contains("正文误匹配") || requests.contains("过时登录"), context)
    }

    @Test
    fun workspaceAndAssistantAloneAreNotAUserGoal() = withFiles { root ->
        val transcript = File(root, "transcript.jsonl").apply {
            writeText("""{"type":"PLANNER_RESPONSE","content":"我计划重写整个账号功能并实现登录缓存以优化网络请求。"}""")
        }
        val context = ConversationContextExtractor().extractConversationContext(
            transcript, null, null, null, "session", workspaceName = "Studio", isZh = true
        )
        assertTrue(context.isEmpty(), context)
    }

    private fun extract(root: File, requests: List<String>): String {
        val transcript = File(root, "transcript.jsonl").apply {
            writeText(requests.joinToString("\n") { """{"type":"USER_INPUT","content":${JsonPrimitive(it)}}""" })
        }
        return ConversationContextExtractor().extractConversationContext(transcript, null, null, null, "session", isZh = true)
    }

    private fun withFiles(block: (File) -> Unit) {
        val root = Files.createTempDirectory("conversation-context-").toFile()
        try {
            block(root)
        } finally {
            root.deleteRecursively()
        }
    }
}
