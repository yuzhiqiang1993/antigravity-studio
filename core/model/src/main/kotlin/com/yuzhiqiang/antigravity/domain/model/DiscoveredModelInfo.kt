package com.yuzhiqiang.antigravity.domain.model

/** 远端模型发现与元数据中立模型。 */
data class DiscoveredModelInfo(
    val id: String,
    val displayName: String? = null,
    val vendor: String? = null,
    val inputTokenLimit: Long? = null,
    val inputTokenLimitSource: TokenLimitSource = TokenLimitSource.UNKNOWN,
    val outputTokenLimit: Long? = null,
    val outputTokenLimitSource: TokenLimitSource = TokenLimitSource.UNKNOWN,
    val supportsVision: Boolean = true,
    val supportsTools: Boolean = true,
    val supportsReasoning: Boolean = false,
    val defaultReasoningLevel: String? = null,
    val supportedReasoningLevels: Set<String> = emptySet(),
    val thinkingBudget: Long? = null,
    val minThinkingBudget: Long? = null,
    val inputModalities: Set<ModelModality> = setOf(ModelModality.TEXT),
    val outputModalities: Set<ModelModality> = emptySet(),
    val inputMimeTypes: List<String> = emptyList(),
    val roles: Set<ModelRole> = emptySet(),
    val isImageGeneration: Boolean = false,
    val compressionPolicy: ModelCompressionPolicy? = null,
    val reasoningMappings: Map<ReasoningLevel, ReasoningMapping> = emptyMap(),
    val rawExtra: Map<String, String> = emptyMap()
)
