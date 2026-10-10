package com.yuzhiqiang.antigravity.domain.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement

@Serializable
data class ParameterOverrides(
    @SerialName("temperature")
    val temperature: Float? = null,
    @SerialName("max_tokens")
    val maxTokens: Int? = null,
    @SerialName("top_p")
    val topP: Float? = null,
    @SerialName("top_k")
    val topK: Int? = null,
    @SerialName("extra_body")
    val extraBody: Map<String, JsonElement>? = null
) {
    /** 删除不得由 extra_body 覆盖的协议控制字段。 */
    fun withoutControlledExtraBody(): ParameterOverrides {
        val sanitized = extraBody.orEmpty().filterKeys { key ->
            key.lowercase() !in CONTROLLED_EXTRA_BODY_KEYS
        }
        return copy(extraBody = sanitized.takeIf { it.isNotEmpty() })
    }

    companion object {
        val CONTROLLED_EXTRA_BODY_KEYS: Set<String> = setOf(
            "model",
            "messages",
            "contents",
            "input",
            "instructions",
            "stream",
            "temperature",
            "max_tokens",
            "max_output_tokens",
            "top_p",
            "top_k",
            "reasoning",
            "reasoning_effort",
            "reasoning_budget_tokens",
            "thinking",
            "thinkingconfig",
            "thinking_config",
            "thinking_level",
            "thinkinglevel",
            "thinkingbudget",
            "thinking_budget",
            "includethoughts",
            "include_thoughts",
            "generationconfig",
            "generation_config",
            "output_config",
            "tools",
            "functions",
            "authorization",
            "api-key",
            "x-api-key"
        )
    }
}
