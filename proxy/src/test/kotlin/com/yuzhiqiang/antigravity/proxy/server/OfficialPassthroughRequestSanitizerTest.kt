package com.yuzhiqiang.antigravity.proxy.server

import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class OfficialPassthroughRequestSanitizerTest {

    @Test
    fun stripsUnsignedAndStudioProgressThoughts() {
        val rawJson = """
        {
          "contents": [
            {
              "role": "user",
              "parts": [{"text": "你好"}]
            },
            {
              "role": "model",
              "parts": [
                {
                  "text": "[Studio] 正在等待模型响应…\n",
                  "thought": true
                },
                {
                  "text": "未经签名的思考内容",
                  "thought": true
                },
                {
                  "text": "这是正常回答文本",
                  "thoughtSignature": "orphan-signature-value"
                },
                {
                  "text": "这是带有合法签名的思考",
                  "thought": true,
                  "thoughtSignature": "valid-signature-from-google"
                }
              ]
            }
          ]
        }
        """.trimIndent()

        val sanitizedBytes = OfficialPassthroughRequestSupport.sanitizeOfficialRequestBody(rawJson.encodeToByteArray())
        val sanitizedJson = OfficialPassthroughJson.catalog.parseToJsonElement(sanitizedBytes.decodeToString()).jsonObject
        val contents = sanitizedJson["contents"]!!.jsonArray
        val modelMsg = contents[1].jsonObject
        val parts = modelMsg["parts"]!!.jsonArray

        // 验证：剔除了伪造 Studio 思考和无签名思考，剥离了非思考块的孤立签名，保留了合法签名思考
        assertEquals(2, parts.size)

        val part0 = parts[0].jsonObject
        assertEquals("这是正常回答文本", part0["text"]?.jsonPrimitive?.content)
        assertFalse(part0.containsKey("thoughtSignature"))
        assertFalse(part0.containsKey("thought"))

        val part1 = parts[1].jsonObject
        assertEquals("这是带有合法签名的思考", part1["text"]?.jsonPrimitive?.content)
        assertTrue(part1["thought"]?.jsonPrimitive?.content == "true")
        assertEquals("valid-signature-from-google", part1["thoughtSignature"]?.jsonPrimitive?.content)
    }

    @Test
    fun passesThroughPlainRequestsWithoutModification() {
        val rawJson = """
        {
          "contents": [
            {"role": "user", "parts": [{"text": "普通提问"}]},
            {"role": "model", "parts": [{"text": "普通回答"}]}
          ]
        }
        """.trimIndent()

        val rawBytes = rawJson.encodeToByteArray()
        val sanitizedBytes = OfficialPassthroughRequestSupport.sanitizeOfficialRequestBody(rawBytes)
        // 引用完全相同（短路原样返回）
        assertTrue(rawBytes.contentEquals(sanitizedBytes))
    }

    @Test
    fun emptyModelPartsAreSafelyReplacedWithEmptyText() {
        val rawJson = """
        {
          "contents": [
            {
              "role": "model",
              "parts": [
                {
                  "text": "[Studio] 正在等待模型响应…\n",
                  "thought": true
                }
              ]
            }
          ]
        }
        """.trimIndent()

        val sanitizedBytes = OfficialPassthroughRequestSupport.sanitizeOfficialRequestBody(rawJson.encodeToByteArray())
        val sanitizedJson = OfficialPassthroughJson.catalog.parseToJsonElement(sanitizedBytes.decodeToString()).jsonObject
        val contents = sanitizedJson["contents"]!!.jsonArray
        val modelMsg = contents[0].jsonObject
        val parts = modelMsg["parts"]!!.jsonArray

        assertEquals(1, parts.size)
        assertEquals("", parts[0].jsonObject["text"]?.jsonPrimitive?.content)
    }

    @Test
    fun downgradesUnsignedFunctionCallsAndResponsesToPlainTextAndMergesTurns() {
        val rawJson = """
        {
          "contents": [
            {
              "role": "user",
              "parts": [{"text": "查一下文章"}]
            },
            {
              "role": "model",
              "parts": [
                {
                  "functionCall": {
                    "name": "read_url_content",
                    "args": {"url": "https://example.com"}
                  }
                }
              ]
            },
            {
              "role": "function",
              "parts": [
                {
                  "functionResponse": {
                    "name": "read_url_content",
                    "response": {"content": "网页正文内容"}
                  }
                }
              ]
            },
            {
              "role": "user",
              "parts": [{"text": "继续分析"}]
            }
          ]
        }
        """.trimIndent()

        val sanitizedBytes = OfficialPassthroughRequestSupport.forceSanitizeOfficialRequestBody(rawJson.encodeToByteArray())
        val sanitizedJson = OfficialPassthroughJson.catalog.parseToJsonElement(sanitizedBytes.decodeToString()).jsonObject
        val contents = sanitizedJson["contents"]!!.jsonArray

        // 验证：
        // 1. 原本 role: "function" 被规范化为 "user"；
        // 2. 该 "user" 与后续紧随的 "user" ("继续分析") 被合并为一个连贯的 "user" 轮次，避免连续同角色；
        // 3. 最终轮次严格为 user -> model -> user (共 3 条消息)
        assertEquals(3, contents.size)
        assertEquals("user", contents[0].jsonObject["role"]?.jsonPrimitive?.content)
        assertEquals("model", contents[1].jsonObject["role"]?.jsonPrimitive?.content)
        assertEquals("user", contents[2].jsonObject["role"]?.jsonPrimitive?.content)

        // 验证 model 消息中的 functionCall 已经转换为普通文本
        val modelParts = contents[1].jsonObject["parts"]!!.jsonArray
        assertEquals(1, modelParts.size)
        val modelText = modelParts[0].jsonObject["text"]?.jsonPrimitive?.content.orEmpty()
        assertTrue(modelText.contains("[工具调用: read_url_content]"))
        assertTrue(modelText.contains("https://example.com"))
        assertFalse(modelParts[0].jsonObject.containsKey("functionCall"))

        // 验证第三条 user 消息包含合并后的工具结果与用户提问文本
        val finalUserParts = contents[2].jsonObject["parts"]!!.jsonArray
        assertEquals(2, finalUserParts.size)
        val toolRespText = finalUserParts[0].jsonObject["text"]?.jsonPrimitive?.content.orEmpty()
        assertTrue(toolRespText.contains("[工具执行结果: read_url_content]"))
        assertTrue(toolRespText.contains("网页正文内容"))
        assertFalse(finalUserParts[0].jsonObject.containsKey("functionResponse"))

        val nextUserText = finalUserParts[1].jsonObject["text"]?.jsonPrimitive?.content.orEmpty()
        assertEquals("继续分析", nextUserText)
    }

    @Test
    fun preservesLegitimateSignedFunctionCallsFromOfficialGoogle() {
        val rawJson = """
        {
          "contents": [
            {
              "role": "user",
              "parts": [{"text": "搜索文件"}]
            },
            {
              "role": "model",
              "parts": [
                {
                  "functionCall": {
                    "name": "find_by_name",
                    "args": {"Pattern": "*.kt"}
                  },
                  "thoughtSignature": "valid-google-signature-token"
                }
              ]
            }
          ]
        }
        """.trimIndent()

        val sanitizedBytes = OfficialPassthroughRequestSupport.sanitizeOfficialRequestBody(rawJson.encodeToByteArray())
        val sanitizedJson = OfficialPassthroughJson.catalog.parseToJsonElement(sanitizedBytes.decodeToString()).jsonObject
        val contents = sanitizedJson["contents"]!!.jsonArray

        // 验证：带有官方签名的合法 functionCall 得到完全保留，未被降级为纯文本
        assertEquals(2, contents.size)
        val modelParts = contents[1].jsonObject["parts"]!!.jsonArray
        assertEquals(1, modelParts.size)
        assertTrue(modelParts[0].jsonObject.containsKey("functionCall"))
        assertEquals("find_by_name", modelParts[0].jsonObject["functionCall"]?.jsonObject?.get("name")?.jsonPrimitive?.content)
    }

    @Test
    fun sanitizesNestedCloudCodeRequestAndPreservesOuterMetadata() {
        val rawJson = """
        {
          "project": "aicode-consumers",
          "requestId": "agent/test-session-id/12345/req-1",
          "request": {
            "contents": [
              {
                "role": "user",
                "parts": [{"text": "查一下文件"}]
              },
              {
                "role": "model",
                "parts": [
                  {
                    "functionCall": {
                      "id": "call_0_0",
                      "name": "view_file",
                      "args": {"path": "SKILL.md"}
                    }
                  }
                ]
              },
              {
                "role": "model",
                "parts": [
                  {
                    "functionResponse": {
                      "id": "call_0_0",
                      "name": "view_file",
                      "response": {"output": "文件实际正文内容"}
                    }
                  }
                ]
              },
              {
                "role": "user",
                "parts": [{"text": "总结一下"}]
              }
            ]
          }
        }
        """.trimIndent()

        val sanitizedBytes = OfficialPassthroughRequestSupport.forceSanitizeOfficialRequestBody(rawJson.encodeToByteArray())
        val sanitizedJson = OfficialPassthroughJson.catalog.parseToJsonElement(sanitizedBytes.decodeToString()).jsonObject

        // 验证：外层属性完好保留
        assertEquals("aicode-consumers", sanitizedJson["project"]?.jsonPrimitive?.content)
        assertEquals("agent/test-session-id/12345/req-1", sanitizedJson["requestId"]?.jsonPrimitive?.content)
        assertTrue(sanitizedJson.containsKey("request"))

        val innerRequest = sanitizedJson["request"]!!.jsonObject
        val contents = innerRequest["contents"]!!.jsonArray

        // 验证：内部 contents 得到严格交替清洗，原本连续的 model(resp) 与 user("总结一下") 合并为合法轮次
        assertEquals(3, contents.size)
        assertEquals("user", contents[0].jsonObject["role"]?.jsonPrimitive?.content)
        assertEquals("model", contents[1].jsonObject["role"]?.jsonPrimitive?.content)
        assertEquals("user", contents[2].jsonObject["role"]?.jsonPrimitive?.content)

        // 验证 functionCall 降级为文本
        val modelText = contents[1].jsonObject["parts"]!!.jsonArray[0].jsonObject["text"]?.jsonPrimitive?.content.orEmpty()
        assertTrue(modelText.contains("[工具调用: view_file]"))
        assertFalse(contents[1].jsonObject["parts"]!!.jsonArray[0].jsonObject.containsKey("functionCall"))

        // 验证 functionResponse 的 output 内容被成功解构提取并合并进第三条 user 消息
        val userParts = contents[2].jsonObject["parts"]!!.jsonArray
        assertEquals(2, userParts.size)
        val toolRespText = userParts[0].jsonObject["text"]?.jsonPrimitive?.content.orEmpty()
        assertTrue(toolRespText.contains("[工具执行结果: view_file]"))
        assertTrue(toolRespText.contains("文件实际正文内容"))
        assertEquals("总结一下", userParts[1].jsonObject["text"]?.jsonPrimitive?.content)
    }

    @Test
    fun preservesUserPromptContainingUpstreamErrorLog() {
        val userPrompt = "[上游返回错误 (400)]: OpenAI Responses API error (400): Codex: Invalid schema for function 'list_resources': '1' is not of type 'integer'.\\n\\n我在一个 gemini 的会话中途切换到了 gpt，会提示上述错误，请排查原因"
        val rawJson = """
        {
          "contents": [
            {
              "role": "user",
              "parts": [
                {
                  "text": "$userPrompt"
                }
              ]
            }
          ]
        }
        """.trimIndent()

        val sanitizedBytes = OfficialPassthroughRequestSupport.sanitizeOfficialRequestBody(rawJson.encodeToByteArray())
        val sanitizedJson = OfficialPassthroughJson.catalog.parseToJsonElement(sanitizedBytes.decodeToString()).jsonObject
        val contents = sanitizedJson["contents"]!!.jsonArray

        assertEquals(1, contents.size)
        assertEquals("user", contents[0].jsonObject["role"]?.jsonPrimitive?.content)
        val parts = contents[0].jsonObject["parts"]!!.jsonArray
        assertEquals(1, parts.size)
        val text = parts[0].jsonObject["text"]?.jsonPrimitive?.content.orEmpty()
        assertTrue(text.contains("[上游返回错误 (400)]"))
        assertTrue(text.contains("list_resources"))
        assertFalse(text.isEmpty(), "User prompt must not be reduced to an empty string")
    }

    @Test
    fun preservesUnsignedFunctionCallsAndResponsesInNormalRequestsForClaudeAndOtherVendors() {
        val rawJson = """
        {
          "model": "models/claude-3-7-sonnet",
          "contents": [
            {
              "role": "user",
              "parts": [{"text": "查一下文章"}]
            },
            {
              "role": "model",
              "parts": [
                {
                  "functionCall": {
                    "name": "read_url_content",
                    "args": {"url": "https://example.com"}
                  }
                }
              ]
            },
            {
              "role": "function",
              "parts": [
                {
                  "functionResponse": {
                    "name": "read_url_content",
                    "response": {"content": "网页正文内容"}
                  }
                }
              ]
            },
            {
              "role": "user",
              "parts": [{"text": "继续分析"}]
            }
          ]
        }
        """.trimIndent()

        // 首发正常请求 (forceSanitize = false)：无论是 Claude、GPT、DeepSeek 还是 Gemini，
        // 结构化工具调用和响应必须 100% 原始保留，绝不能被降级为纯文本！
        val sanitizedBytes = OfficialPassthroughRequestSupport.sanitizeOfficialRequestBody(
            rawJson.encodeToByteArray(),
            forceSanitize = false,
            modelId = "claude-3-7-sonnet"
        )
        val sanitizedJson = OfficialPassthroughJson.catalog.parseToJsonElement(sanitizedBytes.decodeToString()).jsonObject
        val contents = sanitizedJson["contents"]!!.jsonArray

        // 保持 4 条独立轮次：user -> model -> function -> user
        assertEquals(4, contents.size)
        assertEquals("user", contents[0].jsonObject["role"]?.jsonPrimitive?.content)
        assertEquals("model", contents[1].jsonObject["role"]?.jsonPrimitive?.content)
        assertEquals("function", contents[2].jsonObject["role"]?.jsonPrimitive?.content)
        assertEquals("user", contents[3].jsonObject["role"]?.jsonPrimitive?.content)

        // 验证 model 中的 functionCall 结构完好无损
        val modelParts = contents[1].jsonObject["parts"]!!.jsonArray
        assertEquals(1, modelParts.size)
        assertTrue(modelParts[0].jsonObject.containsKey("functionCall"))
        assertEquals("read_url_content", modelParts[0].jsonObject["functionCall"]?.jsonObject?.get("name")?.jsonPrimitive?.content)

        // 验证 function 中的 functionResponse 结构完好无损
        val funcParts = contents[2].jsonObject["parts"]!!.jsonArray
        assertEquals(1, funcParts.size)
        assertTrue(funcParts[0].jsonObject.containsKey("functionResponse"))
        assertEquals("read_url_content", funcParts[0].jsonObject["functionResponse"]?.jsonObject?.get("name")?.jsonPrimitive?.content)
    }

    @Test
    fun preservesUnsignedFunctionCallsForClaudeEvenDuringForceSanitize() {
        val rawJson = """
        {
          "model": "models/claude-3-7-sonnet",
          "contents": [
            {
              "role": "user",
              "parts": [{"text": "查一下文章"}]
            },
            {
              "role": "model",
              "parts": [
                {
                  "functionCall": {
                    "name": "read_url_content",
                    "args": {"url": "https://example.com"}
                  }
                }
              ]
            },
            {
              "role": "function",
              "parts": [
                {
                  "functionResponse": {
                    "name": "read_url_content",
                    "response": {"content": "网页正文内容"}
                  }
                }
              ]
            }
          ]
        }
        """.trimIndent()

        // 目标模型是 Claude（或 GPT、DeepSeek 等第三方非 Gemini 思考模型）：
        // 即使传入 forceSanitize = true，也绝对不应降级工具调用，避免毒化上下文！
        val sanitizedBytes = OfficialPassthroughRequestSupport.sanitizeOfficialRequestBody(
            rawJson.encodeToByteArray(),
            forceSanitize = true,
            modelId = "claude-3-7-sonnet"
        )
        val sanitizedJson = OfficialPassthroughJson.catalog.parseToJsonElement(sanitizedBytes.decodeToString()).jsonObject
        val contents = sanitizedJson["contents"]!!.jsonArray

        assertEquals(3, contents.size)
        val modelParts = contents[1].jsonObject["parts"]!!.jsonArray
        assertTrue(modelParts[0].jsonObject.containsKey("functionCall"))
        assertFalse(modelParts[0].jsonObject.containsKey("text"))

        val funcParts = contents[2].jsonObject["parts"]!!.jsonArray
        assertTrue(funcParts[0].jsonObject.containsKey("functionResponse"))
    }

    @Test
    fun preservesUnsignedFunctionCallsForOpenAiAndDeepSeekEvenDuringForceSanitize() {
        listOf("gpt-4o", "deepseek-chat", "qwen-2.5-72b", "custom-vendor-model").forEach { testModelId ->
            val rawJson = """
            {
              "model": "models/$testModelId",
              "contents": [
                {
                  "role": "user",
                  "parts": [{"text": "查一下"}]
                },
                {
                  "role": "model",
                  "parts": [
                    {
                      "functionCall": {
                        "name": "run_command",
                        "args": {"command": "ls"}
                      }
                    }
                  ]
                },
                {
                  "role": "tool",
                  "parts": [
                    {
                      "functionResponse": {
                        "name": "run_command",
                        "response": {"output": "file.txt"}
                      }
                    }
                  ]
                }
              ]
            }
            """.trimIndent()

            val sanitizedBytes = OfficialPassthroughRequestSupport.sanitizeOfficialRequestBody(
                rawJson.encodeToByteArray(),
                forceSanitize = true,
                modelId = testModelId
            )
            val sanitizedJson = OfficialPassthroughJson.catalog.parseToJsonElement(sanitizedBytes.decodeToString()).jsonObject
            val contents = sanitizedJson["contents"]!!.jsonArray

            assertEquals(3, contents.size, "Failed for model: $testModelId")
            val modelParts = contents[1].jsonObject["parts"]!!.jsonArray
            assertTrue(modelParts[0].jsonObject.containsKey("functionCall"), "functionCall should be preserved for $testModelId")

            val funcParts = contents[2].jsonObject["parts"]!!.jsonArray
            assertTrue(funcParts[0].jsonObject.containsKey("functionResponse"), "functionResponse should be preserved for $testModelId")
            assertEquals("tool", contents[2].jsonObject["role"]?.jsonPrimitive?.content, "Role should be preserved for $testModelId")
        }
    }
}


