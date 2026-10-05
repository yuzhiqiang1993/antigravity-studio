package com.yuzhiqiang.antigravity.proxy.server

import io.ktor.http.Headers
import io.ktor.http.HttpHeaders
import kotlin.test.Test
import kotlin.test.assertEquals

class OfficialPassthroughRequestSupportTest {

    @Test
    fun sanitizeDebugHeadersRedactsCredentialsAndCookies() {
        val headers = Headers.build {
            append(HttpHeaders.Authorization, "Bearer secret")
            append(HttpHeaders.ProxyAuthorization, "Basic secret")
            append(HttpHeaders.Cookie, "session=secret")
            append(HttpHeaders.SetCookie, "session=secret")
            append("X-Api-Key", "api-secret")
            append("Api-Key", "api-secret")
            append("X-Goog-Api-Key", "google-secret")
            append("Anthropic-Api-Key", "anthropic-secret")
            append("X-Trace-Id", "trace-1")
            append("X-Trace-Id", "trace-2")
        }

        val sanitized = sanitizeDebugHeaders(headers)

        fun value(name: String): String? = sanitized.entries
            .firstOrNull { it.key.equals(name, ignoreCase = true) }
            ?.value

        assertEquals("<redacted>", value(HttpHeaders.Authorization))
        assertEquals("<redacted>", value(HttpHeaders.ProxyAuthorization))
        assertEquals("<redacted>", value(HttpHeaders.Cookie))
        assertEquals("<redacted>", value(HttpHeaders.SetCookie))
        assertEquals("<redacted>", value("X-Api-Key"))
        assertEquals("<redacted>", value("Api-Key"))
        assertEquals("<redacted>", value("X-Goog-Api-Key"))
        assertEquals("<redacted>", value("Anthropic-Api-Key"))
        assertEquals("trace-1, trace-2", value("X-Trace-Id"))
    }

    @Test
    fun containsAsciiBytesAndSinglePassSanitizeTriggerScannerWorkAccurately() {
        val cleanPayload = """{"model":"models/gemini-2.5-pro","contents":[{"role":"user","parts":[{"text":"hello world"}]}]}""".encodeToByteArray()
        kotlin.test.assertFalse(OfficialPassthroughRequestSupport.containsAnySanitizeTriggerBytes(cleanPayload))
        kotlin.test.assertSame(cleanPayload, OfficialPassthroughRequestSupport.sanitizeOfficialRequestBody(cleanPayload, forceSanitize = false))

        val triggers = listOf(
            """{"parts":[{"thought":true,"text":"thinking"}]}""",
            """{"parts":[{"text":"[Studio] 正在等待模型响应"}]}""",
            """{"parts":[{"functionCall":{"name":"bash"}}]}""",
            """{"parts":[{"function_call":{"name":"bash"}}]}""",
            """{"parts":[{"functionResponse":{"name":"bash"}}]}""",
            """{"parts":[{"function_response":{"name":"bash"}}]}""",
            """{"parts":[{"text":"[上游返回错误 (429)]: 账号额度已见底"}]}"""
        )
        for (json in triggers) {
            val bytes = json.encodeToByteArray()
            kotlin.test.assertTrue(
                OfficialPassthroughRequestSupport.containsAnySanitizeTriggerBytes(bytes),
                "Expected trigger detection for: $json"
            )
        }

        // 验证首尾双锚点短路不会因首尾相同而误判中间不同字节
        val nearMiss = """{"parts":[{"t_______":true,"f___________":1,"[S_____]":2}]}""".encodeToByteArray()
        kotlin.test.assertFalse(OfficialPassthroughRequestSupport.containsAnySanitizeTriggerBytes(nearMiss))
    }

    @Test
    fun sanitizeOfficialRequestBodyRemovesSyntheticErrorFramesFromHistory() {
        val payloadWithErrors = """
        {
          "contents": [
            {
              "role": "user",
              "parts": [{"text": "写一个快排"}]
            },
            {
              "role": "model",
              "parts": [
                {"text": "\n\n[上游返回错误 (429)]: 账号池所有账号针对 [Gemini] 的 5 小时额度均已见底，请稍候重试。"}
              ]
            },
            {
              "role": "user",
              "parts": [{"text": "重试一次"}]
            }
          ]
        }
        """.trimIndent().encodeToByteArray()

        val sanitized = OfficialPassthroughRequestSupport.sanitizeOfficialRequestBody(payloadWithErrors, forceSanitize = false)
        val sanitizedText = sanitized.decodeToString()

        kotlin.test.assertFalse(sanitizedText.contains("[上游返回错误"))
        kotlin.test.assertTrue(sanitizedText.contains("写一个快排"))
        kotlin.test.assertTrue(sanitizedText.contains("重试一次"))
    }

    @Test
    fun debugBodyTruncatesLargePayloadsWithoutFullDecoding() {
        val largeBytes = ByteArray(128 * 1024) { 'a'.code.toByte() }
        assertEquals(null, OfficialPassthroughRequestSupport.debugBody(largeBytes, isDebug = false))

        val truncated = OfficialPassthroughRequestSupport.debugBody(largeBytes, isDebug = true)!!
        kotlin.test.assertTrue(truncated.contains("Truncated: 65536 bytes omitted for performance"))
        kotlin.test.assertTrue(truncated.length < OfficialPassthroughRequestSupport.MAX_DEBUG_BODY_BYTES + 128)
    }

    @Test
    fun sseByteObserverAndSinglePassAstInspectorExtractObservationsAccurately() {
        val events = mutableListOf<OfficialSseObservation>()
        val observer = OfficialSseByteObserver()
        val rawSse = """data: {"response":{"modelVersion":"gemini-2.5-pro","candidates":[{"content":{"parts":[{"text":"Hello "},{"functionCall":{"name":"run_command","args":{"cmd":"ls"}}}]}}],"usageMetadata":{"promptTokenCount":100,"cachedContentTokenCount":20,"candidatesTokenCount":30,"totalTokenCount":130}}}""" + "\n\n"
        observer.accept(rawSse.encodeToByteArray(), deliveredAt = 42L, deliveryId = 1L) { obs, _, _ ->
            events.add(obs)
        }
        assertEquals(1, events.size)
        val obs = events.first()
        assertEquals("gemini-2.5-pro", obs.responseModelId)
        assertEquals("run_command", obs.toolCallName)
        kotlin.test.assertTrue(obs.hasMeaningfulContent)
        kotlin.test.assertFalse(obs.hasUnsupportedContent)
        assertEquals(80L, obs.usage?.inputTokens)
        assertEquals(20L, obs.usage?.cacheReadTokens)
        assertEquals(30L, obs.usage?.outputTokens)
    }

    @Test
    fun extractSessionIdExtractsFromHeadersAndRawBodyBytes() {
        // 1. Header 优先
        val fromHeader = extractSessionIdFromContent(
            headerSessionId = "session-from-header",
            rawBodySnippet = """{"conversationId":"session-from-body"}"""
        )
        assertEquals("session-from-header", fromHeader)

        // 2. 从 JSON conversationId 提取
        val fromConvId = extractSessionIdFromContent(
            headerSessionId = null,
            rawBodySnippet = """{"conversationId":"conv-12345"}"""
        )
        assertEquals("conv-12345", fromConvId)

        // 3. 从 JSON sessionId 提取
        val fromSessId = extractSessionIdFromContent(
            headerSessionId = null,
            rawBodySnippet = """{"sessionId":"sess-abc-789"}"""
        )
        assertEquals("sess-abc-789", fromSessId)

        // 4. 从 Prompt Conversation ID 提取
        val fromPrompt = extractSessionIdFromContent(
            headerSessionId = null,
            rawBodySnippet = """{"contents":[{"parts":[{"text":"Conversation ID: 12345678-1234-1234-1234-123456789abc\nHello"}]}]}"""
        )
        assertEquals("12345678-1234-1234-1234-123456789abc", fromPrompt)
    }
}
