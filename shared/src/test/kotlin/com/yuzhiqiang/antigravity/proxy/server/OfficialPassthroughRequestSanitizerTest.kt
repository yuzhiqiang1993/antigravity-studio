package com.yuzhiqiang.antigravity.proxy.server

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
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
}
