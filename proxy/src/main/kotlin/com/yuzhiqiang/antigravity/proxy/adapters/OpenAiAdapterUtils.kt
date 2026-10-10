package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import io.ktor.client.statement.HttpResponse
import kotlinx.coroutines.flow.FlowCollector
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonPrimitive

/**
 * OpenAI 协议适配器公用工具方法。
 */
internal object OpenAiAdapterUtils {
    fun authHeaders(provider: Provider): Map<String, String> {
        return provider.apiKey
            ?.takeIf { it.isNotBlank() }
            ?.let { mapOf("Authorization" to "Bearer " + it) }
            ?: emptyMap()
    }

    fun normalizeUrl(baseUrl: String, path: String): String {
        val base = baseUrl.trimEnd('/')
        val queryIndex = base.indexOf('?')
        if (queryIndex < 0) return if (base.endsWith(path)) base else base + path
        val pathPart = base.substring(0, queryIndex)
        val queryPart = base.substring(queryIndex)
        return if (pathPart.endsWith(path)) base else pathPart.trimEnd('/') + path + queryPart
    }

    suspend fun emitApiError(
        collector: FlowCollector<ObservedChunk>,
        response: HttpResponse,
        providerName: String,
        json: Json
    ) {
        val bodyResult = ProviderAdapter.readLimitedResponseText(response)
        val rawBody = bodyResult.getOrElse { "<" + (it.message ?: "response body unavailable") + ">" }
        val extractedMessage = runCatching {
            val element = json.parseToJsonElement(rawBody)
            val jsonObject = element as? JsonObject
            val errObj = jsonObject?.get("error") as? JsonObject
            errObj?.get("message")?.jsonPrimitive?.content ?: jsonObject?.get("message")?.jsonPrimitive?.content
        }.getOrNull()
        val displayMessage = extractedMessage ?: rawBody
        val status = bodyResult.exceptionOrNull()
            ?.let(ProviderAdapter::upstreamFailureStatus)
            ?: response.status.value
        val retryAfterMs = com.yuzhiqiang.antigravity.proxy.network.RetryAfterParser.parseRetryAfterMs(response.headers)
        collector.emit(ObservedChunk(
            NeutralStreamChunk.Error(
                providerName + " API error (" + response.status.value + "): " + displayMessage,
                status,
                retryAfterMs = retryAfterMs
            )
        ))
    }

    private val INTEGER_SCHEMA_KEYS = setOf(
        "minLength", "maxLength",
        "minItems", "maxItems",
        "minProperties", "maxProperties"
    )

    private val NUMBER_SCHEMA_KEYS = setOf(
        "minimum", "maximum", "multipleOf"
    )

    private val SCHEMA_MAP_KEYS = setOf(
        "properties", "patternProperties", "definitions", "\$defs", "dependentSchemas"
    )

    private val SCHEMA_KEYS = setOf(
        "additionalProperties", "additionalItems", "items", "contains", "propertyNames",
        "not", "if", "then", "else", "unevaluatedProperties", "unevaluatedItems", "contentSchema"
    )

    private val SCHEMA_ARRAY_KEYS = setOf("allOf", "anyOf", "oneOf", "prefixItems")

    // Only schema positions are traversed; annotations and instance values remain verbatim.
    fun normalizeJsonSchema(value: kotlinx.serialization.json.JsonElement): kotlinx.serialization.json.JsonElement {
        return when (value) {
            is JsonObject -> JsonObject(value.mapValues { (key, child) ->
                when {
                    key == "type" -> normalizeTypeElement(child)
                    key in INTEGER_SCHEMA_KEYS && child is kotlinx.serialization.json.JsonPrimitive && child.isString -> {
                        child.content.toLongOrNull()?.let { kotlinx.serialization.json.JsonPrimitive(it) } ?: child
                    }
                    key in NUMBER_SCHEMA_KEYS && child is kotlinx.serialization.json.JsonPrimitive && child.isString -> {
                        child.content.toLongOrNull()?.let { kotlinx.serialization.json.JsonPrimitive(it) }
                            ?: child.content.toDoubleOrNull()?.let { kotlinx.serialization.json.JsonPrimitive(it) }
                            ?: child
                    }
                    key in SCHEMA_MAP_KEYS && child is JsonObject ->
                        JsonObject(child.mapValues { (_, schema) -> normalizeJsonSchema(schema) })
                    key == "dependencies" && child is JsonObject ->
                        JsonObject(child.mapValues { (_, dependency) ->
                            if (dependency is JsonObject) normalizeJsonSchema(dependency) else dependency
                        })
                    key in SCHEMA_ARRAY_KEYS && child is kotlinx.serialization.json.JsonArray ->
                        kotlinx.serialization.json.JsonArray(child.map(::normalizeJsonSchema))
                    key == "items" && child is kotlinx.serialization.json.JsonArray ->
                        kotlinx.serialization.json.JsonArray(child.map(::normalizeJsonSchema))
                    key in SCHEMA_KEYS -> normalizeJsonSchema(child)
                    else -> child
                }
            })
            else -> value
        }
    }

    private fun normalizeTypeElement(child: kotlinx.serialization.json.JsonElement): kotlinx.serialization.json.JsonElement {
        return when {
            child is kotlinx.serialization.json.JsonPrimitive && child.isString ->
                kotlinx.serialization.json.JsonPrimitive(child.content.lowercase())
            child is kotlinx.serialization.json.JsonArray ->
                kotlinx.serialization.json.JsonArray(child.map { item ->
                    if (item is kotlinx.serialization.json.JsonPrimitive && item.isString) {
                        kotlinx.serialization.json.JsonPrimitive(item.content.lowercase())
                    } else {
                        item
                    }
                })
            else -> child
        }
    }
}
