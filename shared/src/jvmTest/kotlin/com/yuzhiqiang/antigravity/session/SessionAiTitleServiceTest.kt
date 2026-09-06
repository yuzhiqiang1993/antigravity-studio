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

        val taskZh = titleService.localSemanticRefine("", null, "abcdef123456", AppLanguage.ZH_CN)
        val taskEn = titleService.localSemanticRefine("", null, "abcdef123456", AppLanguage.EN_US)
        assertEquals("研发任务 abcdef12", taskZh)
        assertEquals("Dev Task abcdef12", taskEn)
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
    }
}
