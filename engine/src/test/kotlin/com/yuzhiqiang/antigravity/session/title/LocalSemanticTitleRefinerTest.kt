package com.yuzhiqiang.antigravity.session.title

import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.session.domain.service.title.LocalSemanticTitleRefiner
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class LocalSemanticTitleRefinerTest {

    private val refiner = LocalSemanticTitleRefiner()

    @Test
    fun refine_withExceptionContext_distillsTargetServiceAndAction() {
        val exceptionContext = "java.lang.NullPointerException at com.yuzhiqiang.antigravity.SessionActionDialogsService.execute"
        val zhTitle = refiner.localSemanticRefine(
            contextText = exceptionContext,
            currentTitle = null,
            sessionId = "12345678abcdef",
            language = AppLanguage.ZH_CN
        )
        val enTitle = refiner.localSemanticRefine(
            contextText = exceptionContext,
            currentTitle = null,
            sessionId = "12345678abcdef",
            language = AppLanguage.EN_US
        )

        assertTrue(zhTitle.contains("排查") || zhTitle.contains("分析"))
        assertTrue(zhTitle.contains("NullPointerException") || zhTitle.contains("SessionActionDialogsService"))
        assertTrue(enTitle.contains("Troubleshoot") || enTitle.contains("analyze"))
        assertTrue(enTitle.contains("NullPointerException") || enTitle.contains("SessionActionDialogsService"))
    }

    @Test
    fun refine_emptyContext_fallsBackToTaskId() {
        val taskZh = refiner.localSemanticRefine("", null, "abcdef123456", language = AppLanguage.ZH_CN)
        val taskEn = refiner.localSemanticRefine("", null, "abcdef123456", language = AppLanguage.EN_US)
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
                language = AppLanguage.ZH_CN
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
