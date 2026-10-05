package com.yuzhiqiang.antigravity.data.session.title

import kotlinx.serialization.json.*
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class LlmTitleResponseParserTest {

    private val parser = LlmTitleResponseParser()

    @Test
    fun candidateBatchPreservesTechnicalNamesAndRejectsExcludedAndOverlongTitles() {
        val candidates = listOf(
            "修复C#解析器", "修复C#解析器！", "修改旧标题", "用户已拒绝", "English only",
            "中文" + "x".repeat(19), "重构C++模块", "修复HTTP/2连接", "完善标题候选", "第五个有效标题"
        )
        val text = buildJsonObject { putJsonArray("titles") { candidates.forEach { add(it) } } }.toString()
        assertEquals(
            listOf("修复C#解析器", "重构C++模块", "修复HTTP/2连接", "完善标题候选"),
            parser.parseLlmTitlesResponse(batchResponse(text), true, listOf("修改旧标题！", "用户已拒绝"))
        )
    }

    @Test
    fun candidateLengthCountsUnicodeCodePointsAndNeverTruncates() {
        val exact = "𠀀".repeat(20)
        val text = buildJsonObject { putJsonArray("titles") { add(exact); add(exact + "超") } }.toString()
        assertEquals(listOf(exact), parser.parseLlmTitlesResponse(batchResponse(text)))
        assertEquals(emptyList(), parser.parseLlmTitlesResponse(batchResponse("修复C#解析器")))
        assertEquals(emptyList(), parser.parseLlmTitlesResponse(batchResponse("{\"titles\":[null,42,{},true]}")))
    }

    @Test
    fun splitSseJsonBatchIgnoresThoughtParts() {
        val text = "{\"titles\":[\"修复C#解析器\",\"重构C++模块\"]}"
        val stream = "data: " + batchResponse(text.take(15)) + "\n\n" +
            "data: " + batchResponse(text.drop(15)) + "\n\ndata: [DONE]\n"
        assertEquals(listOf("修复C#解析器", "重构C++模块"), parser.parseLlmTitlesResponse(stream))
    }

    @Test
    fun englishCandidatesRequireEnglishAndCandidateJsonMustBeValid() {
        val text = buildJsonObject { putJsonArray("titles") {
            add("修复上传问题")
            add("中".repeat(1000))
            add("Fix upload failures")
        } }.toString()
        assertEquals(listOf("Fix upload failures"), parser.parseLlmTitlesResponse(batchResponse(text), false))
        assertEquals(emptyList(), parser.parseLlmTitlesResponse(batchResponse("{titles:[修复上传问题]}")))
    }

    private fun batchResponse(text: String): String = buildJsonObject {
        putJsonArray("candidates") { addJsonObject {
            putJsonObject("content") { putJsonArray("parts") {
                addJsonObject { put("thought", true); put("text", "不可输出的思考") }
                addJsonObject { put("text", text) }
            } }
        } }
    }.toString()

    @Test
    fun detailedTitlesKeepMultipleGoalsAndTechnicalNames() {
        val cases = listOf(
            "优化标题提示词并修复重试取消问题" to true,
            "修复HTTP/2连接超时" to true,
            "Refactor Session Title Prompts and Context Extraction Without Losing Key Constraints" to false
        )
        for ((title, isZh) in cases) {
            val response = """{"candidates":[{"content":{"parts":[{"text":"$title"}]}}]}"""
            assertEquals(title, parser.parseLlmTitleResponse(response, isZh), title)
        }
    }

    @Test
    fun titlesAtTheLimitKeepTheirEndingAndOverlongTitlesAreRejected() {
        val chinese = "会".repeat(16) + "关键约束"
        val english = (List(29) { "compatibility" } + "HTTP/2").joinToString("  ")
        for ((isZh, title) in listOf(true to chinese, false to english)) {
            val response = """{"candidates":[{"content":{"parts":[{"text":"$title"}]}}]}"""
            assertEquals(title, parser.parseLlmTitleResponse(response, isZh))
            val extra = if (isZh) "超" else " extra"
            val overlong = """{"candidates":[{"content":{"parts":[{"text":"$title$extra"}]}}]}"""
            assertNull(parser.parseLlmTitleResponse(overlong, isZh))
        }
    }

    @Test
    fun thoughtWrappedStructuredTitleIsStillUnwrapped() {
        val response = """{"candidates":[{"content":{"parts":[{"text":"<thought>分析会话目标</thought>{\"title\":\"修复代理连接池泄漏\"}"}]}}]}"""
        assertEquals("修复代理连接池泄漏", parser.parseLlmTitleResponse(response))
    }

    @Test
    fun structuredTitleAndFencedTitleAreUnwrapped() {
        for (text in listOf("{\"title\":\"修复代理连接池泄漏\"}", "```json\n{\"title\":\"修复代理连接池泄漏\"}\n```")) {
            val response = buildJsonObject {
                put("candidates", buildJsonArray {
                    add(buildJsonObject {
                        put("content", buildJsonObject {
                            put("parts", buildJsonArray {
                                add(buildJsonObject { put("text", JsonPrimitive(text)) })
                            })
                        })
                    })
                })
            }.toString()
            assertEquals("修复代理连接池泄漏", parser.parseLlmTitleResponse(response))
        }
    }

    @Test
    fun partialOutputAndBlockedCandidatesAreNotAcceptedAsTitles() {
        for (reason in listOf("MAX_TOKENS", "SAFETY", "RECITATION")) {
            val response = """{"candidates":[{"finishReason":"$reason","content":{"parts":[{"text":"修复会话标题"}]}}]}"""
            assertNull(parser.parseLlmTitleResponse(response), reason)
        }
    }

    @Test
    fun explicitTitleTakesPriorityOverAnIntroductoryLine() {
        val response = """{"candidates":[{"content":{"parts":[{"text":"这是根据会话提炼的标题\n标题：修复代理连接池泄漏"}]}}]}"""
        assertEquals("修复代理连接池泄漏", parser.parseLlmTitleResponse(response))
    }

    @Test
    fun numericTechnicalNamesArePreserved() {
        val response = """{"candidates":[{"content":{"parts":[{"text":"403 Retry Loop Fix"}]}}]}"""
        assertEquals("403 Retry Loop Fix", parser.parseLlmTitleResponse(response, isZh = false))
    }

    @Test
    fun cumulativeSseEventsAndEmptyFinalEventPreserveTheCompleteTitle() {
        val response = """
            data: {"response":{"candidates":[{"content":{"parts":[{"text":"修复代理"}]}}]}}
            data: {"response":{"candidates":[{"content":{"parts":[{"text":"修复代理连接池泄漏"}]}}]}}
            data: {"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[]}}]}}
            data: [DONE]
        """.trimIndent()
        assertEquals("修复代理连接池泄漏", parser.parseLlmTitleResponse(response))
    }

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

        val parsed = parser.parseLlmTitleResponse(mockLlmResponse, isZh = false)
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
                        "text": "建议标题：重构OAuth登录认证流程"
                      }
                    ]
                  }
                }
              ]
            }
        """.trimIndent()

        val parsed = parser.parseLlmTitleResponse(mockLlmResponse, isZh = true)
        assertNotNull(parsed)
        assertEquals("重构OAuth登录认证流程", parsed)
    }

    @Test
    fun parse_sseStreamFormat_filtersThoughtAndExtractsTitle() {
        val sseResponse = """
            data: {"candidates":[{"content":{"parts":[{"thought":true,"text":"Thinking..."}]}}]}
            data: {"candidates":[{"content":{"parts":[{"text":"Fix Session Title "}]}}]}
            data: {"candidates":[{"content":{"parts":[{"text":"Localization Bug"}]}}]}
            data: [DONE]
        """.trimIndent()

        val parsedEn = parser.parseLlmTitleResponse(sseResponse, isZh = false)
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

        val parsed = parser.parseLlmTitleResponse(rawResponse, isZh = true)
        assertEquals("修复代理端口冲突与探测", parsed)
    }

    @Test
    fun parse_emptyOrBlank_returnsNull() {
        assertNull(parser.parseLlmTitleResponse(""))
        assertNull(parser.parseLlmTitleResponse("   "))
        assertNull(parser.parseLlmTitleResponse("[]"))
    }
}
