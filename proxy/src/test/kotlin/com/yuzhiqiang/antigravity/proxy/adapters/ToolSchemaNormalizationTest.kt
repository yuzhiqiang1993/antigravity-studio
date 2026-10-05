package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralMessage
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolDefinition
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class ToolSchemaNormalizationTest {

    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun normalizeJsonSchemaConvertsStringIntegerConstraintsToNumericPrimitives() {
        val rawSchemaJson = """
        {
          "type": "OBJECT",
          "minProperties": "1",
          "maxProperties": "10",
          "properties": {
            "ServerName": {
              "type": "STRING",
              "minLength": "1",
              "maxLength": "100"
            },
            "items": {
              "type": "ARRAY",
              "minItems": "2",
              "maxItems": "50",
              "items": {
                "type": "STRING",
                "minLength": "3"
              }
            },
            "ratio": {
              "type": "NUMBER",
              "minimum": "0.5",
              "maximum": "99.9"
            }
          }
        }
        """.trimIndent()

        val parsed = json.parseToJsonElement(rawSchemaJson)
        val normalized = OpenAiAdapterUtils.normalizeJsonSchema(parsed) as JsonObject

        // 顶层断言
        assertEquals("object", normalized["type"]?.jsonPrimitive?.content)
        assertEquals(1L, normalized["minProperties"]?.jsonPrimitive?.longOrNull)
        assertEquals(10L, normalized["maxProperties"]?.jsonPrimitive?.longOrNull)

        // 子字段断言
        val props = normalized["properties"]?.jsonObject
        assertNotNull(props)

        val serverName = props["ServerName"]?.jsonObject
        assertNotNull(serverName)
        assertEquals("string", serverName["type"]?.jsonPrimitive?.content)
        assertEquals(1L, serverName["minLength"]?.jsonPrimitive?.longOrNull)
        assertEquals(100L, serverName["maxLength"]?.jsonPrimitive?.longOrNull)

        val items = props["items"]?.jsonObject
        assertNotNull(items)
        assertEquals("array", items["type"]?.jsonPrimitive?.content)
        assertEquals(2L, items["minItems"]?.jsonPrimitive?.longOrNull)
        assertEquals(50L, items["maxItems"]?.jsonPrimitive?.longOrNull)

        val itemChild = items["items"]?.jsonObject
        assertNotNull(itemChild)
        assertEquals("string", itemChild["type"]?.jsonPrimitive?.content)
        assertEquals(3L, itemChild["minLength"]?.jsonPrimitive?.longOrNull)

        val ratio = props["ratio"]?.jsonObject
        assertNotNull(ratio)
        assertEquals("number", ratio["type"]?.jsonPrimitive?.content)
        assertEquals(0.5, ratio["minimum"]?.jsonPrimitive?.content?.toDoubleOrNull())
        assertEquals(99.9, ratio["maximum"]?.jsonPrimitive?.content?.toDoubleOrNull())
    }

    @Test
    fun allCodecsPreserveLiteralValuesAndSchemaPropertyNames() {
        val schema = json.parseToJsonElement("""
            {
              "type": "OBJECT",
              "minProperties": "1",
              "properties": {
                "type": {"type": "STRING", "minLength": "2"},
                "minimum": {"type": "NUMBER", "minimum": "0.5"},
                "CamelCase": {
                  "type": ["OBJECT", "NULL"],
                  "enum": [{"minimum": "001", "type": "CamelCase"}],
                  "const": {"minimum": "001", "type": "CamelCase"},
                  "default": {"minimum": "001", "type": "CamelCase"},
                  "examples": [{"minimum": "001", "type": "CamelCase"}],
                  "x-custom": {"minimum": "001", "type": "CamelCase"}
                }
              },
              "required": ["type", "minimum", "CamelCase"],
              "default": {"minimum": "001", "type": "CamelCase"}
            }
        """.trimIndent())
        val expected = json.parseToJsonElement("""
            {
              "type": "object",
              "minProperties": 1,
              "properties": {
                "type": {"type": "string", "minLength": 2},
                "minimum": {"type": "number", "minimum": 0.5},
                "CamelCase": {
                  "type": ["object", "null"],
                  "enum": [{"minimum": "001", "type": "CamelCase"}],
                  "const": {"minimum": "001", "type": "CamelCase"},
                  "default": {"minimum": "001", "type": "CamelCase"},
                  "examples": [{"minimum": "001", "type": "CamelCase"}],
                  "x-custom": {"minimum": "001", "type": "CamelCase"}
                }
              },
              "required": ["type", "minimum", "CamelCase"],
              "default": {"minimum": "001", "type": "CamelCase"}
            }
        """.trimIndent())
        val request = NeutralChatRequest(
            originalModelId = "gemini-2.5-pro",
            targetUpstreamModelId = "test-model",
            messages = listOf(NeutralMessage(NeutralRole.USER, emptyList())),
            tools = listOf(NeutralToolDefinition("test_tool", "Test", schema))
        )
        val schemas = mapOf(
            "OpenAI Chat" to OpenAiChatCompletionsCodec.buildRequestBody(request).getOrThrow()
                ["tools"]!!.jsonArray.single().jsonObject["function"]!!.jsonObject["parameters"],
            "OpenAI Responses" to OpenAiResponsesCodec.buildRequestBody(request).getOrThrow()
                ["tools"]!!.jsonArray.single().jsonObject["parameters"],
            "Anthropic" to AnthropicAdapter().buildRequestBody(request).getOrThrow()
                ["tools"]!!.jsonArray.single().jsonObject["input_schema"]
        )
        schemas.forEach { (codec, actual) -> assertEquals(expected, actual, codec) }
    }

    @Test
    fun normalizeJsonSchemaTraversesOnlySchemaBearingKeywords() {
        val raw = json.parseToJsonElement("""{"type":"STRING","minLength":"2"}""")
        val expected = json.parseToJsonElement("""{"type":"string","minLength":2}""")
        for (key in listOf("properties", "patternProperties", "definitions", "\$defs", "dependentSchemas")) {
            val schema = JsonObject(mapOf(key to JsonObject(mapOf("type" to raw, "minimum" to raw))))
            val normalized = OpenAiAdapterUtils.normalizeJsonSchema(schema).jsonObject[key]!!.jsonObject
            assertEquals(setOf("type", "minimum"), normalized.keys, key)
            assertEquals(expected, normalized["type"], key)
            assertEquals(expected, normalized["minimum"], key)
        }
        for (key in listOf("additionalProperties", "additionalItems", "items", "contains", "propertyNames",
            "not", "if", "then", "else", "unevaluatedProperties", "unevaluatedItems", "contentSchema")) {
            val schema = JsonObject(mapOf(key to raw))
            assertEquals(expected, OpenAiAdapterUtils.normalizeJsonSchema(schema).jsonObject[key], key)
            val booleanSchema = json.parseToJsonElement("""{"$key":false}""")
            assertEquals(booleanSchema, OpenAiAdapterUtils.normalizeJsonSchema(booleanSchema), key)
        }
        for (key in listOf("allOf", "anyOf", "oneOf", "prefixItems", "items")) {
            val schema = json.parseToJsonElement("""{"$key":[$raw,true,false]}""")
            val normalized = OpenAiAdapterUtils.normalizeJsonSchema(schema).jsonObject[key]!!.jsonArray
            assertEquals(expected, normalized[0], key)
            assertEquals(schema.jsonObject[key]!!.jsonArray.drop(1), normalized.drop(1), key)
        }
        val dependencies = json.parseToJsonElement("""{"dependencies":{"type":$raw,"CamelCase":["type","minimum"]}}""")
        val normalized = OpenAiAdapterUtils.normalizeJsonSchema(dependencies).jsonObject["dependencies"]!!.jsonObject
        assertEquals(expected, normalized["type"])
        assertEquals(dependencies.jsonObject["dependencies"]!!.jsonObject["CamelCase"], normalized["CamelCase"])
    }

    @Test
    fun openAiResponsesCodecNormalizesToolSchemaToAvoidCodex400() {
        val listResourcesSchema = json.parseToJsonElement("""
        {
          "type": "OBJECT",
          "minProperties": "1",
          "properties": {
            "ServerName": {
              "type": "STRING",
              "minLength": "1",
              "description": "Name of the server to list available resources from."
            },
            "toolAction": {
              "type": "STRING"
            },
            "toolSummary": {
              "type": "STRING"
            }
          },
          "required": [
            "ServerName",
            "toolSummary",
            "toolAction"
          ]
        }
        """.trimIndent())

        val request = NeutralChatRequest(
            originalModelId = "gemini-2.5-pro",
            targetUpstreamModelId = "gpt-5.6-luna",
            messages = listOf(NeutralMessage(NeutralRole.USER, emptyList())),
            tools = listOf(NeutralToolDefinition("list_resources", "Lists the available resources", listResourcesSchema))
        )

        val requestBody = OpenAiResponsesCodec.buildRequestBody(request).getOrThrow()
        val tools = requestBody["tools"]?.jsonArray
        assertNotNull(tools)
        assertEquals(1, tools.size)

        val tool = tools[0].jsonObject
        assertEquals("list_resources", tool["name"]?.jsonPrimitive?.content)
        val parameters = tool["parameters"]?.jsonObject
        assertNotNull(parameters)

        // 核心验证：整型约束必须已由字符串转换为真正的整型数字
        assertEquals("object", parameters["type"]?.jsonPrimitive?.content)
        assertEquals(1L, parameters["minProperties"]?.jsonPrimitive?.longOrNull)

        val serverName = parameters["properties"]?.jsonObject?.get("ServerName")?.jsonObject
        assertNotNull(serverName)
        assertEquals("string", serverName["type"]?.jsonPrimitive?.content)
        assertEquals(1L, serverName["minLength"]?.jsonPrimitive?.longOrNull)
    }

    @Test
    fun openAiChatCompletionsCodecNormalizesToolSchema() {
        val listResourcesSchema = json.parseToJsonElement("""
        {
          "type": "OBJECT",
          "minProperties": "1",
          "properties": {
            "ServerName": {
              "type": "STRING",
              "minLength": "1"
            }
          }
        }
        """.trimIndent())

        val request = NeutralChatRequest(
            originalModelId = "gemini-2.5-pro",
            targetUpstreamModelId = "gpt-4o",
            messages = listOf(NeutralMessage(NeutralRole.USER, emptyList())),
            tools = listOf(NeutralToolDefinition("list_resources", "Lists resources", listResourcesSchema))
        )

        val requestBody = OpenAiChatCompletionsCodec.buildRequestBody(request).getOrThrow()
        val tools = requestBody["tools"]?.jsonArray
        assertNotNull(tools)
        val tool = tools[0].jsonObject
        val parameters = tool["function"]?.jsonObject?.get("parameters")?.jsonObject
        assertNotNull(parameters)
        assertEquals("object", parameters["type"]?.jsonPrimitive?.content)
        assertEquals(1L, parameters["minProperties"]?.jsonPrimitive?.longOrNull)
        val serverName = parameters["properties"]?.jsonObject?.get("ServerName")?.jsonObject
        assertNotNull(serverName)
        assertEquals("string", serverName["type"]?.jsonPrimitive?.content)
        assertEquals(1L, serverName["minLength"]?.jsonPrimitive?.longOrNull)
    }

    @Test
    fun anthropicAdapterNormalizesToolSchema() {
        val listResourcesSchema = json.parseToJsonElement("""
        {
          "type": "OBJECT",
          "minProperties": "1",
          "properties": {
            "ServerName": {
              "type": "STRING",
              "minLength": "1"
            }
          }
        }
        """.trimIndent())

        val request = NeutralChatRequest(
            originalModelId = "gemini-2.5-pro",
            targetUpstreamModelId = "claude-3-5-sonnet",
            messages = listOf(NeutralMessage(NeutralRole.USER, emptyList())),
            tools = listOf(NeutralToolDefinition("list_resources", "Lists resources", listResourcesSchema))
        )

        val adapter = AnthropicAdapter()
        val requestBody = adapter.buildRequestBody(request).getOrThrow()
        val tools = requestBody["tools"]?.jsonArray
        assertNotNull(tools)
        val tool = tools[0].jsonObject
        val inputSchema = tool["input_schema"]?.jsonObject
        assertNotNull(inputSchema)
        assertEquals("object", inputSchema["type"]?.jsonPrimitive?.content)
        assertEquals(1L, inputSchema["minProperties"]?.jsonPrimitive?.longOrNull)
        val serverName = inputSchema["properties"]?.jsonObject?.get("ServerName")?.jsonObject
        assertNotNull(serverName)
        assertEquals("string", serverName["type"]?.jsonPrimitive?.content)
        assertEquals(1L, serverName["minLength"]?.jsonPrimitive?.longOrNull)
    }
}
