package com.yuzhiqiang.antigravity.session

import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.sections.SessionStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.SessionStringsZh
import com.yuzhiqiang.antigravity.session.domain.service.SessionAiTitleService
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class SessionAiTitleServiceTest {

    private val titleService = SessionAiTitleService()

    @Test
    fun parseLlmTitleResponse_inEnglishMode_parsesEnglishTitleSuccessfully() {
        val mockLlmResponse = """
            {
              "candidates": [
                {
                  "content": {
                    "parts": [
                      {
                        "thought": true,
                        "text": "The user is asking to refactor the authentication module..."
                      },
                      {
                        "text": "Title: Refactor Google OAuth Authentication Flow"
                      }
                    ]
                  }
                }
              ]
            }
        """.trimIndent()

        val parsed = titleService.parseLlmTitleResponse(mockLlmResponse, language = AppLanguage.EN_US)
        assertNotNull(parsed)
        assertEquals("Refactor Google OAuth Authentication Flow", parsed)
    }

    @Test
    fun parseLlmTitleResponse_inChineseMode_requiresChineseAndParsesSuccessfully() {
        val mockLlmResponse = """
            {
              "candidates": [
                {
                  "content": {
                    "parts": [
                      {
                        "thought": true,
                        "text": "思考过程：用户正在重构认证流程..."
                      },
                      {
                        "text": "建议标题：重构 Google OAuth 登录认证流程"
                      }
                    ]
                  }
                }
              ]
            }
        """.trimIndent()

        val parsed = titleService.parseLlmTitleResponse(mockLlmResponse, language = AppLanguage.ZH_CN)
        assertNotNull(parsed)
        assertEquals("重构 Google OAuth 登录认证流程", parsed)
    }

    @Test
    fun parseLlmTitleResponse_inSseStreamFormat_filtersThoughtAndExtractsTitle() {
        val sseResponse = """
            data: {"candidates":[{"content":{"parts":[{"thought":true,"text":"Thinking..."}]}}]}
            data: {"candidates":[{"content":{"parts":[{"text":"Fix Session Title "}]}}]}
            data: {"candidates":[{"content":{"parts":[{"text":"Localization Bug"}]}}]}
            data: [DONE]
        """.trimIndent()

        val parsedEn = titleService.parseLlmTitleResponse(sseResponse, language = AppLanguage.EN_US)
        assertEquals("Fix Session Title Localization Bug", parsedEn)
    }

    @Test
    fun localSemanticRefine_adaptsToCurrentLanguage() {
        val exceptionContext = "java.lang.NullPointerException at com.yuzhiqiang.antigravity.SessionActionDialogsService.execute"
        val zhTitle = titleService.localSemanticRefine(
            contextText = exceptionContext,
            currentTitle = null,
            sessionId = "12345678abcdef",
            language = AppLanguage.ZH_CN
        )
        val enTitle = titleService.localSemanticRefine(
            contextText = exceptionContext,
            currentTitle = null,
            sessionId = "12345678abcdef",
            language = AppLanguage.EN_US
        )

        assertTrue(zhTitle.contains("排查") || zhTitle.contains("分析"))
        assertTrue(zhTitle.contains("NullPointerException"))
        assertTrue(enTitle.contains("Troubleshoot") || enTitle.contains("analyze"))
        assertTrue(enTitle.contains("NullPointerException"))

        val taskZh = titleService.localSemanticRefine("", null, "abcdef123456", language = AppLanguage.ZH_CN)
        val taskEn = titleService.localSemanticRefine("", null, "abcdef123456", language = AppLanguage.EN_US)
        assertEquals("研发任务 abcdef12", taskZh)
        assertEquals("Dev Task abcdef12", taskEn)
    }

    @Test
    fun localSemanticRefine_neverOutputsStructuralPrefix() {
        val rawContextWithStructuralTags = """
            【初始诉求】：
            hi，你是什么模型
            ---
            仔细熟悉当前项目架构与模块设计

            【最终收尾指令】：
            push
        """.trimIndent()

        val refinedZh = titleService.localSemanticRefine(
            contextText = rawContextWithStructuralTags,
            currentTitle = "Inquiring About AI Model",
            sessionId = "918b682a-ce33-4673-aadc-d70643bbeb92",
            language = AppLanguage.ZH_CN
        )

        // 绝不可返回【初始诉求】：或包含结构标签
        assertTrue(!refinedZh.contains("【初始诉求"), "标题绝对不能包含【初始诉求】结构标记: $refinedZh")
        assertTrue(!refinedZh.startsWith("【"), "标题不能以【标记开头: $refinedZh")
        assertTrue(refinedZh.contains("熟悉") || refinedZh.contains("架构") || refinedZh.contains("设计"), "标题应精准提炼实质指令: $refinedZh")
    }

    @Test
    fun localSemanticRefine_prioritizesPlanAndWalkthroughDocs() {
        val tempDir = java.io.File(System.getProperty("java.io.tmpdir"), "doc_title_test_${System.currentTimeMillis()}").apply { mkdirs() }
        try {
            val planFile = java.io.File(tempDir, "implementation_plan.md")
            planFile.writeText("# 纳管官方 IDE 插件（VS Code / JetBrains / Zed）实现方案\n\n详细背景与架构决策...")

            val titleFromDoc = titleService.localSemanticRefine(
                contextText = "【初始诉求】：\nhi\n\n【最终收尾指令】：\npush",
                currentTitle = "Old Title",
                sessionId = "test-session-1234",
                planFile = planFile,
                language = AppLanguage.ZH_CN
            )

            assertEquals("纳管官方 IDE 插件（VS Code / JetBrains / Zed）实现方案", titleFromDoc)
        } finally {
            tempDir.deleteRecursively()
        }
    }

    @Test
    fun sessionStrings_zhAndEnHaveMatchingNonEmptyProperties() {
        assertTrue(SessionStringsZh.sessionsTitle.isNotBlank())
        assertTrue(SessionStringsEn.sessionsTitle.isNotBlank())
        assertTrue(SessionStringsZh.sessionsRenameAiButtonGenerate.isNotBlank())
        assertTrue(SessionStringsEn.sessionsRenameAiButtonGenerate.isNotBlank())
        assertTrue(SessionStringsZh.sessionsMoveWorkspaceBatchTitle.isNotBlank())
        assertTrue(SessionStringsEn.sessionsMoveWorkspaceBatchTitle.isNotBlank())
        assertTrue(SessionStringsZh.sessionsClear.isNotBlank())
        assertTrue(SessionStringsEn.sessionsClear.isNotBlank())
        assertTrue(SessionStringsZh.sessionsUnknownError.isNotBlank())
        assertTrue(SessionStringsEn.sessionsUnknownError.isNotBlank())
        assertTrue(SessionStringsZh.sessionsRenameCloudNotice.isNotBlank())
        assertTrue(SessionStringsEn.sessionsRenameCloudNotice.isNotBlank())
        assertTrue(SessionStringsZh.sessionsRenameCloudToggleTip.isNotBlank())
        assertTrue(SessionStringsEn.sessionsRenameCloudToggleTip.isNotBlank())
        assertTrue(SessionStringsZh.sessionsRenameModeCloud.isNotBlank())
        assertTrue(SessionStringsEn.sessionsRenameModeCloud.isNotBlank())
        assertTrue(SessionStringsZh.sessionsRenameModeLocal.isNotBlank())
        assertTrue(SessionStringsEn.sessionsRenameModeLocal.isNotBlank())
        assertTrue(SessionStringsZh.sessionsRenameLocalHint.isNotBlank())
        assertTrue(SessionStringsEn.sessionsRenameLocalHint.isNotBlank())
        assertTrue(SessionStringsZh.sessionsRenameLocalButton.isNotBlank())
        assertTrue(SessionStringsEn.sessionsRenameLocalButton.isNotBlank())
    }

    @Test
    fun suggestTitle_whenAllowCloudIsFalse_returnsLocalFallbackTitleWithoutCloudRequest() = kotlinx.coroutines.runBlocking {
        val title = titleService.suggestTitle(
            sessionId = "test-session-1234",
            currentTitle = null,
            transcriptFile = null,
            taskFile = null,
            dbFile = null,
            cliHistoryFile = null,
            language = AppLanguage.ZH_CN,
            allowCloud = false
        )
        assertTrue(title.isNotBlank())
        assertTrue(title.contains("研发任务") || title.contains("1234"))
    }
}

