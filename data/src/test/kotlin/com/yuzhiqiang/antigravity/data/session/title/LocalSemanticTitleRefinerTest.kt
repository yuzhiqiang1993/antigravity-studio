package com.yuzhiqiang.antigravity.data.session.title

import com.yuzhiqiang.antigravity.data.session.title.LocalSemanticTitleRefiner
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class LocalSemanticTitleRefinerTest {

    private val refiner = LocalSemanticTitleRefiner()

    @Test
    fun requestAndDocumentFallbacksUseTheSameLanguageLimits() {
        val root = java.nio.file.Files.createTempDirectory("title-length-limits-").toFile()
        try {
            val chinese = "优化标题生成并保留完整需求".repeat(3)
            val english = (List(29) { "compatibility" } + "HTTP/2").joinToString(" ")
            for ((request, isZh) in listOf(chinese to true, "$english extra" to false)) {
                val plan = File(root, "implementation_plan.md").apply { writeText("# $request") }
                if (isZh) {
                    val context = ConversationContextExtractor().extractConversationContext(null, null, null, null, "session", planFile = plan, isZh = true)
                    assertTrue(context.contains(request), "用于理解需求的文档标题不应受输出字数限制：$context")
                }
                val titles = listOf(
                    refiner.localSemanticRefine(request, null, "session", isZh = isZh),
                    refiner.localSemanticRefine("", null, "session", planFile = plan, isZh = isZh),
                    refiner.localSemanticRefine("", request, "session", isZh = isZh)
                )
                titles.forEach { title ->
                    if (isZh) assertTrue(title.length <= 20, title) else assertEquals(english, title)
                }
            }
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun documentTitlesKeepTheirCompatibilityRequirement() {
        val root = java.nio.file.Files.createTempDirectory("detailed-title-doc-").toFile()
        try {
            val title = "Refactor Session Title Prompts and Context Extraction Without Losing Key Constraints"
            val plan = File(root, "implementation_plan.md").apply { writeText("# $title\n\nDetailed design") }
            assertEquals(title, refiner.localSemanticRefine("", null, "session", planFile = plan, isZh = false))
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun conciseDescriptionsPreserveTheirConcreteObjectsAndConstraints() {
        val titles = listOf(
            "优化账号池路由并修复403重试死循环",
            "优化会话标题并保留业务约束",
            "修复HTTP/2连接超时"
        )
        for (title in titles) {
            assertEquals(title, refiner.localSemanticRefine(title, "旧标题", "session", isZh = true))
        }
        val english = "Refactor Session Title Prompts and Context Extraction Without Losing Key Constraints"
        assertEquals(english, refiner.localSemanticRefine(english, null, "session", isZh = false))
    }

    @Test
    fun relatedRequestLinesAreKeptTogetherInTheFallbackTitle() {
        val context = "【用户诉求脉络】：\n优化会话标题\n保留业务约束并降低延迟"
        val title = refiner.localSemanticRefine(context, null, "session", isZh = true)
        assertTrue(title.contains("会话标题"), title)
        assertTrue(title.contains("业务约束"), title)
        assertTrue(title.contains("延迟"), title)
    }

    @Test
    fun spokenMetricCorrectionKeepsTheRecentRequestMeaning() {
        val title = refiner.distillVerbObject("这里的文案需要调整一下，不是总请求量，而是最近多少条请求 /hur", true, "CompactSessionCard.kt")
        assertTrue(title != null && title.contains("最近请求数"), title)
        assertTrue(title!!.contains("会话卡片"))
    }

    @Test
    fun anAccurateTitleIsNotRewrittenJustToMakeItDifferent() {
        assertEquals("代理连接池稳定性", refiner.localSemanticRefine("代理连接池稳定性", "代理连接池稳定性", "session", isZh = true))
        assertEquals("Cache Snapshot", refiner.localSemanticRefine("Cache Snapshot", "Cache Snapshot", "session", isZh = false))
    }

    @Test
    fun refine_withExceptionContext_distillsTargetServiceAndAction() {
        val exceptionContext = "java.lang.IOException at com.yuzhiqiang.antigravity.SessionActionDialogsService.execute"
        val zhTitle = refiner.localSemanticRefine(
            contextText = exceptionContext,
            currentTitle = null,
            sessionId = "12345678abcdef",
            isZh = true
        )
        val enTitle = refiner.localSemanticRefine(
            contextText = exceptionContext,
            currentTitle = null,
            sessionId = "12345678abcdef",
            isZh = false
        )

        assertTrue(zhTitle.contains("排查") || zhTitle.contains("分析"))
        assertTrue(zhTitle.contains("IOException") || zhTitle.contains("SessionActionDialogsService"))
        assertTrue(enTitle.contains("Troubleshoot") || enTitle.contains("analyze"))
        assertTrue(enTitle.contains("IOException") || enTitle.contains("SessionActionDialogsService"))
    }

    @Test
    fun refine_emptyContext_fallsBackToTaskId() {
        val taskZh = refiner.localSemanticRefine("", null, "abcdef123456", isZh = true)
        val taskEn = refiner.localSemanticRefine("", null, "abcdef123456", isZh = false)
        assertEquals("研发任务 abcdef12", taskZh)
        assertEquals("Dev Task abcdef12", taskEn)
    }

    @Test
    fun refine_prioritizesPlanAndWalkthroughDocs() {
        val tempDir = File(System.getProperty("java.io.tmpdir"), "doc_refiner_test_${System.currentTimeMillis()}").apply { mkdirs() }
        try {
            val planFile = File(tempDir, "implementation_plan.md")
            planFile.writeText("# 代理服务器路由拆解方案\n\n详细说明...")

            val titleFromDoc = refiner.localSemanticRefine(
                contextText = "【初始诉求】：\nhi\n\n【最终收尾指令】：\npush",
                currentTitle = "Old Title",
                sessionId = "test-session-1234",
                planFile = planFile,
                isZh = true
            )

            assertEquals("代理服务器路由拆解方案", titleFromDoc)
        } finally {
            tempDir.deleteRecursively()
        }
    }

    @Test
    fun distillVerbObject_spokenInputsCleanedAccurately() {
        val resultZh = refiner.distillVerbObject("这里的文案需要调整一下，不是总请求量，而是最近多少条请求 /hur", isZh = true)
        assertTrue(resultZh != null)
        assertTrue(!resultZh.contains("/hur"))
        assertTrue(!resultZh.startsWith("这里的"))
        assertTrue(resultZh.contains("调整") && (resultZh.contains("文案") || resultZh.contains("请求")))
    }
}
