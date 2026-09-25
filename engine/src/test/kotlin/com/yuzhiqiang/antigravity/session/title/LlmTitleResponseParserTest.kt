package com.yuzhiqiang.antigravity.session.title

import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.session.domain.service.title.LlmTitleResponseParser
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class LlmTitleResponseParserTest {

    private val parser = LlmTitleResponseParser()

    @Test
    fun parse_inEnglishMode_parsesEnglishTitleSuccessfully() {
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

        val parsed = parser.parseLlmTitleResponse(mockLlmResponse, language = AppLanguage.EN_US)
        assertNotNull(parsed)
        assertEquals("Refactor Google OAuth Authentication Flow", parsed)
    }

    @Test
    fun parse_inChineseMode_requiresChineseAndParsesSuccessfully() {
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

        val parsed = parser.parseLlmTitleResponse(mockLlmResponse, language = AppLanguage.ZH_CN)
        assertNotNull(parsed)
        assertEquals("重构 Google OAuth 登录认证流程", parsed)
    }

    @Test
    fun parse_sseStreamFormat_filtersThoughtAndExtractsTitle() {
        val sseResponse = """
            data: {"candidates":[{"content":{"parts":[{"thought":true,"text":"Thinking..."}]}}]}
            data: {"candidates":[{"content":{"parts":[{"text":"Fix Session Title "}]}}]}
            data: {"candidates":[{"content":{"parts":[{"text":"Localization Bug"}]}}]}
            data: [DONE]
        """.trimIndent()

        val parsedEn = parser.parseLlmTitleResponse(sseResponse, language = AppLanguage.EN_US)
        assertEquals("Fix Session Title Localization Bug", parsedEn)
    }

    @Test
    fun parse_thoughtTagInContent_isProperlyStripped() {
        val rawResponse = """
            {
              "candidates": [
                {
                  "content": {
                    "parts": [
                      {
                        "text": "<thought>内部思考过程需要被完全剔除</thought>修复代理端口冲突与探测"
                      }
                    ]
                  }
                }
              ]
            }
        """.trimIndent()

        val parsed = parser.parseLlmTitleResponse(rawResponse, language = AppLanguage.ZH_CN)
        assertEquals("修复代理端口冲突与探测", parsed)
    }

    @Test
    fun parse_emptyOrBlank_returnsNull() {
        assertNull(parser.parseLlmTitleResponse(""))
        assertNull(parser.parseLlmTitleResponse("   "))
        assertNull(parser.parseLlmTitleResponse("[]"))
    }
}
