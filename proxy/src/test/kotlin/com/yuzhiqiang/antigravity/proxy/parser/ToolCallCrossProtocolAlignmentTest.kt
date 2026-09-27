package com.yuzhiqiang.antigravity.proxy.parser

import com.yuzhiqiang.antigravity.proxy.adapters.OpenAiChatCompletionsCodec
import com.yuzhiqiang.antigravity.proxy.adapters.OpenAiResponsesCodec
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralMessage
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class ToolCallCrossProtocolAlignmentTest {

    @Test
    fun geminiFunctionCallWithoutIdAlignsWithFunctionResponseWithExplicitId() {
        val json = """
        {
          "model": "gpt-5.6-luna",
          "contents": [
            {
              "role": "user",
              "parts": [{ "text": "查一下文件" }]
            },
            {
              "role": "model",
              "parts": [
                {
                  "functionCall": {
                    "name": "view_file",
                    "args": { "path": "SKILL.md" }
                  }
                }
              ]
            },
            {
              "role": "function",
              "parts": [
                {
                  "functionResponse": {
                    "name": "view_file",
                    "id": "call_2415214",
                    "response": { "content": "file content here" }
                  }
                }
              ]
            }
          ]
        }
        """.trimIndent()

        val parsed = AntigravityRequestParser.parse(json).getOrThrow()
        val assistantMsg = parsed.messages.first { it.role == NeutralRole.ASSISTANT }
        val toolCall = assistantMsg.contents.filterIsInstance<NeutralContent.ToolCall>().first()

        val toolMsg = parsed.messages.first { it.role == NeutralRole.TOOL }
        val toolResult = toolMsg.contents.filterIsInstance<NeutralContent.ToolResult>().first()

        // 核心断言：ToolCall 的 id 必须与 ToolResult 的 toolCallId 严格相等！
        assertEquals(toolCall.id, toolResult.toolCallId)

        // 编码为 OpenAI Responses 请求体
        val responsesBody = OpenAiResponsesCodec.buildRequestBody(parsed).getOrThrow()
        val input = responsesBody["input"]?.jsonArray
        assertNotNull(input)

        val functionCalls = input.filter { (it as? JsonObject)?.get("type")?.jsonPrimitive?.content == "function_call" }
        val functionOutputs = input.filter { (it as? JsonObject)?.get("type")?.jsonPrimitive?.content == "function_call_output" }

        assertEquals(1, functionCalls.size)
        assertEquals(1, functionOutputs.size)

        val callId = (functionCalls[0] as JsonObject)["call_id"]?.jsonPrimitive?.content
        val outputCallId = (functionOutputs[0] as JsonObject)["call_id"]?.jsonPrimitive?.content

        assertNotNull(callId)
        assertNotNull(outputCallId)
        assertEquals(callId, outputCallId)
    }

    @Test
    fun orphanedToolOutputIsSanitizedToUserTextInResponsesCodec() {
        val orphanedResult = NeutralContent.ToolResult(
            toolCallId = "call_isolated_orphan",
            functionName = "view_file",
            content = "{\"error\": \"not found\"}"
        )
        val request = AntigravityRequestParser.parse("""
        {
          "model": "gpt-5.6-luna",
          "contents": [
            {
              "role": "user",
              "parts": [{ "text": "hello" }]
            }
          ]
        }
        """).getOrThrow().copy(
            messages = listOf(
                NeutralMessage(NeutralRole.USER, listOf(NeutralContent.Text("hello"))),
                // 模拟上下文裁剪后只剩孤儿工具结果
                NeutralMessage(NeutralRole.TOOL, listOf(orphanedResult), toolCallId = "call_isolated_orphan")
            )
        )

        val body = OpenAiResponsesCodec.buildRequestBody(request).getOrThrow()
        val input = body["input"]?.jsonArray
        assertNotNull(input)

        // 断言：由于前序没有对应 function_call，input 数组里绝对不能存在未绑定的 function_call_output！
        val outputs = input.filter { (it as? JsonObject)?.get("type")?.jsonPrimitive?.content == "function_call_output" }
        assertTrue(outputs.isEmpty(), "孤儿工具结果必须被清洗，不能输出 function_call_output 避免 400 报错")

        // 断言：孤儿工具结果被安全转写为普通 user 文本，大模型能看到该文本
        val userMessages = input.filter { (it as? JsonObject)?.get("role")?.jsonPrimitive?.content == "user" }
        assertTrue(userMessages.any { msg ->
            msg.toString().contains("[Tool Output]") && msg.toString().contains("not found")
        })
    }

    @Test
    fun orphanedToolResultIsSanitizedInChatCompletionsCodec() {
        val orphanedResult = NeutralContent.ToolResult(
            toolCallId = "call_isolated_orphan",
            functionName = "view_file",
            content = "{\"data\": 123}"
        )
        val request = AntigravityRequestParser.parse("""
        {
          "model": "gpt-4o",
          "contents": [
            {
              "role": "user",
              "parts": [{ "text": "hello" }]
            }
          ]
        }
        """).getOrThrow().copy(
            messages = listOf(
                NeutralMessage(NeutralRole.USER, listOf(NeutralContent.Text("hello"))),
                NeutralMessage(NeutralRole.TOOL, listOf(orphanedResult), toolCallId = "call_isolated_orphan")
            )
        )

        val body = OpenAiChatCompletionsCodec.buildRequestBody(request).getOrThrow()
        val messages = body["messages"]?.jsonArray
        assertNotNull(messages)

        // 断言：messages 绝对不能包含孤儿 role: "tool"
        val toolRoles = messages.filter { (it as? JsonObject)?.get("role")?.jsonPrimitive?.content == "tool" }
        assertTrue(toolRoles.isEmpty(), "孤儿工具结果不能作为 role=tool 发送")

        // 断言：已被降级为普通 user 文本内容
        val userMsgs = messages.filter { (it as? JsonObject)?.get("role")?.jsonPrimitive?.content == "user" }
        assertTrue(userMsgs.any { msg ->
            msg.toString().contains("[Tool Output]") && msg.toString().contains("123")
        })
    }

    @Test
    fun parallelToolCallsAreCorrectlyPaired() {
        val json = """
        {
          "model": "gpt-5.6-luna",
          "contents": [
            {
              "role": "user",
              "parts": [{ "text": "run two tools" }]
            },
            {
              "role": "model",
              "parts": [
                {
                  "functionCall": {
                    "name": "lookup",
                    "args": { "query": "first" }
                  }
                },
                {
                  "functionCall": {
                    "name": "lookup",
                    "args": { "query": "second" }
                  }
                }
              ]
            },
            {
              "role": "function",
              "parts": [
                {
                  "functionResponse": {
                    "name": "lookup",
                    "response": { "result": "res1" }
                  }
                }
              ]
            },
            {
              "role": "function",
              "parts": [
                {
                  "functionResponse": {
                    "name": "lookup",
                    "response": { "result": "res2" }
                  }
                }
              ]
            }
          ]
        }
        """.trimIndent()

        val parsed = AntigravityRequestParser.parse(json).getOrThrow()
        val responsesBody = OpenAiResponsesCodec.buildRequestBody(parsed).getOrThrow()
        val input = responsesBody["input"]?.jsonArray
        assertNotNull(input)

        val functionCalls = input.filter { (it as? JsonObject)?.get("type")?.jsonPrimitive?.content == "function_call" }
        val functionOutputs = input.filter { (it as? JsonObject)?.get("type")?.jsonPrimitive?.content == "function_call_output" }

        assertEquals(2, functionCalls.size)
        assertEquals(2, functionOutputs.size)

        val callIds = functionCalls.mapNotNull { (it as JsonObject)["call_id"]?.jsonPrimitive?.content }.toSet()
        val outputCallIds = functionOutputs.mapNotNull { (it as JsonObject)["call_id"]?.jsonPrimitive?.content }.toSet()

        assertEquals(2, callIds.size)
        assertEquals(callIds, outputCallIds)
    }

    @Test
    fun orphanedToolResultIsSanitizedInAnthropicAdapter() {
        val orphanedResult = NeutralContent.ToolResult(
            toolCallId = "toolu_isolated_orphan",
            functionName = "view_file",
            content = "{\"error\": \"forbidden\"}"
        )
        val request = AntigravityRequestParser.parse("""
        {
          "model": "claude-3-5-sonnet",
          "contents": [
            {
              "role": "user",
              "parts": [{ "text": "hello" }]
            }
          ]
        }
        """).getOrThrow().copy(
            messages = listOf(
                NeutralMessage(NeutralRole.USER, listOf(NeutralContent.Text("hello"))),
                NeutralMessage(NeutralRole.TOOL, listOf(orphanedResult), toolCallId = "toolu_isolated_orphan")
            )
        )

        val adapter = com.yuzhiqiang.antigravity.proxy.adapters.AnthropicAdapter()
        val body = adapter.buildRequestBody(request).getOrThrow()
        val messages = body["messages"]?.jsonArray
        assertNotNull(messages)

        // 收集所有内容项中的 type
        val contentTypes = messages.flatMap { msg ->
            (msg as? JsonObject)?.get("content")?.jsonArray?.mapNotNull {
                (it as? JsonObject)?.get("type")?.jsonPrimitive?.content
            }.orEmpty()
        }

        // 断言：绝不能包含孤儿 tool_result
        assertTrue("tool_result" !in contentTypes, "孤儿工具结果不能作为 tool_result 发给 Anthropic 避免 400 报错")

        // 断言：内容被安全保留为 text
        val texts = messages.flatMap { msg ->
            (msg as? JsonObject)?.get("content")?.jsonArray?.mapNotNull {
                (it as? JsonObject)?.get("text")?.jsonPrimitive?.content
            }.orEmpty()
        }
        assertTrue(texts.any { it.contains("[Tool Output]") && it.contains("forbidden") })
    }

    @Test
    fun orphanedToolResultIsSanitizedInGeminiAdapter() {
        val orphanedResult = NeutralContent.ToolResult(
            toolCallId = "call_isolated_orphan",
            functionName = "view_file",
            content = "{\"status\": \"ok\"}"
        )
        val request = AntigravityRequestParser.parse("""
        {
          "model": "gemini-1.5-pro",
          "contents": [
            {
              "role": "user",
              "parts": [{ "text": "hello" }]
            }
          ]
        }
        """).getOrThrow().copy(
            messages = listOf(
                NeutralMessage(NeutralRole.USER, listOf(NeutralContent.Text("hello"))),
                NeutralMessage(NeutralRole.TOOL, listOf(orphanedResult), toolCallId = "call_isolated_orphan")
            )
        )

        val adapter = com.yuzhiqiang.antigravity.proxy.adapters.GeminiAdapter()
        val body = adapter.buildRequestBody(request).getOrThrow()
        val contents = body["contents"]?.jsonArray
        assertNotNull(contents)

        // 收集所有 parts 中的字段
        val hasFunctionResponse = contents.any { content ->
            (content as? JsonObject)?.get("parts")?.jsonArray?.any { part ->
                (part as? JsonObject)?.containsKey("functionResponse") == true
            } == true
        }
        assertTrue(!hasFunctionResponse, "孤儿工具结果不能作为 functionResponse 发给 Gemini 避免 400 报错")

        // 断言：内容被安全保留为 text
        val hasToolOutputText = contents.any { content ->
            (content as? JsonObject)?.get("parts")?.jsonArray?.any { part ->
                (part as? JsonObject)?.get("text")?.jsonPrimitive?.content?.contains("[Tool Output]") == true
            } == true
        }
        assertTrue(hasToolOutputText, "孤儿工具结果应作为文本传递给 Gemini")
    }
}
