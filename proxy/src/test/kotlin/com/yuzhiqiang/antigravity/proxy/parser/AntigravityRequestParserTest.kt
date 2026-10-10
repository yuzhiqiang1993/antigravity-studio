package com.yuzhiqiang.antigravity.proxy.parser

import com.yuzhiqiang.antigravity.domain.model.ReasoningLevel
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent
import kotlin.test.Test
import kotlin.test.assertEquals

class AntigravityRequestParserTest {

    @Test
    fun parserMergesThinkingPartsAndKeepsStableGeneratedToolIds() {
        val request = AntigravityRequestParser.parse(
            """
            {
              "model":"vm-1",
              "contents":[{
                "role":"model",
                "parts":[
                  {"thought":true,"text":"reason "},
                  {"thought":true,"text":"summary","thoughtSignature":"signed"},
                  {"functionCall":{"name":"lookup","args":{"id":1}}},
                  {"functionCall":{"name":"lookup","args":{"id":2}}}
                ]
              }]
            }
            """.trimIndent()
        ).getOrThrow()

        assertEquals(
            "reason summary",
            (request.messages[0].contents[0] as NeutralContent.Thinking).text
        )
        assertEquals(
            "signed",
            (request.messages[0].contents[0] as NeutralContent.Thinking).signature
        )
        assertEquals(
            "call_0_2",
            (request.messages[0].contents[1] as NeutralContent.ToolCall).id
        )
        assertEquals(
            "call_0_3",
            (request.messages[0].contents[2] as NeutralContent.ToolCall).id
        )
    }

    @Test
    fun functionCallWithThoughtSignatureIsNotShadowed() {
        val request = AntigravityRequestParser.parse(
            """
            {
              "model":"gemini-2.5-pro",
              "contents":[{
                "role":"model",
                "parts":[
                  {
                    "thoughtSignature":"sig_123",
                    "functionCall":{
                      "name":"execute_command",
                      "args":{"command":"ls"}
                    }
                  }
                ]
              }]
            }
            """.trimIndent()
        ).getOrThrow()

        val toolCall = request.messages[0].contents.single() as NeutralContent.ToolCall
        assertEquals("execute_command", toolCall.functionName)
        assertEquals("""{"command":"ls"}""", toolCall.argumentsJson)
        assertEquals("call_0_0", toolCall.id)
    }

    @Test
    fun parseIncludeThoughtsFromDifferentLocations() {
        val req1 = AntigravityRequestParser.parse(
            """{"model":"gemini-3.7-flash","includeThoughts":true,"contents":[]}"""
        ).getOrThrow()
        assertEquals(true, req1.includeThoughts)

        val req2 = AntigravityRequestParser.parse(
            """{"model":"gemini-3.7-flash","generationConfig":{"include_thoughts":false},"contents":[]}"""
        ).getOrThrow()
        assertEquals(false, req2.includeThoughts)

        val req3 = AntigravityRequestParser.parse(
            """{"model":"gemini-3.7-flash","generationConfig":{"thinkingConfig":{"includeThoughts":true}},"contents":[]}"""
        ).getOrThrow()
        assertEquals(true, req3.includeThoughts)

        val req4 = AntigravityRequestParser.parse(
            """{"model":"gemini-3.7-flash","reasoning":{"include_thoughts":true},"contents":[]}"""
        ).getOrThrow()
        assertEquals(true, req4.includeThoughts)

        val req5 = AntigravityRequestParser.parse(
            """{"model":"gemini-3.7-flash","includeThoughts":"true","contents":[]}"""
        ).getOrThrow()
        assertEquals(true, req5.includeThoughts)

        val req6 = AntigravityRequestParser.parse(
            """{"model":"gemini-3.7-flash","includeThoughts":1,"contents":[]}"""
        ).getOrThrow()
        assertEquals(true, req6.includeThoughts)

        val req7 = AntigravityRequestParser.parse(
            """{"model":"gemini-3.7-flash","includeThoughts":0,"contents":[]}"""
        ).getOrThrow()
        assertEquals(false, req7.includeThoughts)
    }

    @Test
    fun parseReasoningFromDirectGenerationConfig() {
        val reqBudget = AntigravityRequestParser.parse(
            """{"model":"gemini-2.5-flash","generationConfig":{"thinkingBudget":8192},"contents":[]}"""
        ).getOrThrow()
        assertEquals(8192, reqBudget.reasoningBudgetTokens)

        val reqLevel = AntigravityRequestParser.parse(
            """{"model":"gemini-3.7-flash","generationConfig":{"thinkingLevel":"minimal"},"contents":[]}"""
        ).getOrThrow()
        assertEquals(ReasoningLevel.LOW, reqLevel.reasoningLevel)
    }
}
