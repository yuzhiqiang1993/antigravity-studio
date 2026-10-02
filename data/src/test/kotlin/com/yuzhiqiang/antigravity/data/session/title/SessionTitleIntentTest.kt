package com.yuzhiqiang.antigravity.data.session.title

import kotlinx.serialization.json.JsonPrimitive
import java.io.File
import java.nio.file.Files
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class SessionTitleIntentTest {
    @Test
    fun longConversationKeepsTheFeatureMergeAndWizardRequirements() {
        val requests = listOf(
            "我想给账号模块增加一个一键唤醒的功能，可以分别激活 Gemini 和 Claude 的额度。",
            "并发数默认是选中账号的一半，允许配置。",
            "开始实现吧",
            "模型选项使用官方模型列表，不要写死。",
            "一键唤醒和 Claude 可用性检测是同一个功能，请合并。",
            "进一步改成三步：选账号、选模型和配置、显示结果，也可以后台执行。",
            "弹窗宽一点，提示词输入框再大一点。",
            "保持复选框和按钮的样式一致。",
            "不要限制 maxOutputTokens，这只是唤醒和测试。"
        ) + List(25) { "提交一版代码" } + listOf("执行", "push")
        withContext(requests) { context ->
            assertTrue(context.contains("一键唤醒"), context)
            assertTrue(context.contains("可用性检测"), context)
            assertTrue(context.contains("三步"), context)
            assertTrue(context.contains("maxOutputTokens"), context)
            assertFalse(context.contains("提交一版代码"), context)
            assertTrue(context.length <= 4000)
        }
    }

    @Test
    fun websiteIntentSurvivesPreparationInstructionsAndAssistantErrors() {
        val request = """仔细熟悉 /workspace/studio 这个项目，然后我希望新建一个网页，用于介绍 Studio，主要说明以下几点：
            1. Studio 是什么
            2. Studio 解决什么痛点问题
            3. Studio 怎么使用
            基于上述信息设计简洁大方的网页
        """.trimIndent()
        withContext(
            listOf(request, "继续", "继续", request),
            "代理请求失败：IllegalArgumentException，工具参数 schema 无效，HTTP 400。"
        ) { context ->
            val title = LocalSemanticTitleRefiner().localSemanticRefine(context, "熟悉这个项目", "website", isZh = true)
            assertTrue(title.contains("网页") && title.contains("介绍 Studio"), title)
            assertFalse(title.contains("熟悉") || title.contains("Exception") || title.contains("400"), title)
            assertEquals("新建一个网页，用于介绍 Studio", title)
        }
    }

    @Test
    fun fallbackPreservesTheRequestedFeatureInsteadOfCombiningGenericKeywords() {
        val request = "我想给账号模块增加一个一键唤醒的功能，就是给选中的账号发一条消息，可以选择分别激活 Gemini 和 Claude 的额度。你来设计一下。"
        withContext(listOf(request, "并发数默认是选中账号的一半，允许配置。")) { context ->
            val title = LocalSemanticTitleRefiner().localSemanticRefine(context, "设计配置并发", "wakeup", isZh = true)
            assertTrue(title.contains("账号") && title.contains("一键唤醒"), title)
            assertFalse(title == "设计配置并发", title)
        }
    }

    @Test
    fun assistantPlansAreLabeledAsSupportingMaterial() {
        withContext(listOf("分析登录回调为什么返回 403，只分析原因，暂时不要修改代码。"), "我计划重写 OAuth 登录流程，并在之后验证是否修复了 403 问题。") { context ->
            assertFalse(context.contains("【关键解决成果】"), context)
            val title = LocalSemanticTitleRefiner().localSemanticRefine(context, "修复登录", "analysis", isZh = true)
            assertTrue(title.contains("分析") && title.contains("403"), title)
            assertFalse(title.contains("修复"), title)
        }
    }

    private fun withContext(requests: List<String>, assistant: String? = null, block: (String) -> Unit) {
        val root = Files.createTempDirectory("title-intent-").toFile()
        try {
            val transcript = File(root, "transcript.jsonl")
            transcript.writeText(buildList {
                requests.forEach { add("""{"type":"USER_INPUT","content":${JsonPrimitive(it)}}""") }
                assistant?.let { add("""{"type":"PLANNER_RESPONSE","content":${JsonPrimitive(it)}}""") }
            }.joinToString("\n"))
            block(ConversationContextExtractor().extractConversationContext(transcript, null, null, null, "session", isZh = true))
        } finally {
            root.deleteRecursively()
        }
    }
}
