package com.yuzhiqiang.antigravity.ui.dialogs.provider

import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.ui.dialogs.ReasoningConfigDraft
import kotlin.uuid.ExperimentalUuidApi
import kotlin.uuid.Uuid

/**
 * Provider 模型目录与配置项的双向转换与合并映射器
 */
@OptIn(ExperimentalUuidApi::class)
internal object ProviderModelConfigMapper {

    fun toCatalogModelConfig(model: ProviderModelBinding): CatalogModelConfig {
        val isImageGen =
            ModelRole.IMAGE_GENERATION in model.capabilities.roles && ModelRole.AGENT !in model.capabilities.roles
        val (inputTokenLimit, inputTokenLimitSource) = when {
            model.tokenLimits.contextWindow != null -> {
                model.tokenLimits.contextWindow to model.tokenLimits.contextWindowSource
            }

            model.tokenLimits.inputTokenLimit != null -> {
                model.tokenLimits.inputTokenLimit to model.tokenLimits.inputTokenLimitSource
            }

            else -> null to TokenLimitSource.UNKNOWN
        }
        return CatalogModelConfig(
            id = model.providerModelId,
            name = model.displayName,
            vendor = model.providerVendor,
            inputTokenLimit = inputTokenLimit,
            inputTokenLimitSource = inputTokenLimitSource,
            outputTokenLimit = model.tokenLimits.outputTokenLimit,
            outputTokenLimitSource = model.tokenLimits.outputTokenLimitSource,
            isVision = model.capabilities.supportsVision,
            inputModalities = model.capabilities.inputModalities.toSet(),
            outputModalities = model.capabilities.outputModalities.toSet(),
            inputMimeTypes = model.capabilities.inputMimeTypes,
            roles = model.capabilities.roles.toSet(),
            isImageGeneration = isImageGen,
            compressionPolicy = model.compressionPolicy,
            reasoningMappings = ReasoningMappingSupport.parse(model.capabilities.reasoning.levels),
            isReasoning = model.capabilities.reasoning.supportsReasoning,
            reasoningDraft = ReasoningConfigDraft.fromCapabilities(model.capabilities),
            isTools = model.capabilities.tools
        )
    }

    fun createManualCatalogConfigs(initialModels: List<ProviderModelBinding>): List<CatalogModelConfig> {
        val existingMap = initialModels.associateBy { it.providerModelId }
        return initialModels
            .map { it.providerModelId }
            .distinct()
            .map { modelId -> toCatalogModelConfig(existingMap.getValue(modelId)) }
    }

    fun mergeDiscoveredCatalogConfigs(
        discoveredList: List<DiscoveredModelInfo>,
        initialModels: List<ProviderModelBinding>
    ): List<CatalogModelConfig> {
        val discoveredMap = discoveredList.associateBy { it.id }
        val models = discoveredList.map { it.id }
        val existingMap = initialModels.associateBy { it.providerModelId }
        val modelIds = (models + initialModels.map { it.providerModelId }).distinct()

        return modelIds.map { mName ->
            val existing = existingMap[mName]
            val disc = discoveredMap[mName]
            val isUnavailable = mName !in models
            val inputLimit = existing?.tokenLimits?.contextWindow
                ?: existing?.tokenLimits?.inputTokenLimit
                ?: disc?.inputTokenLimit
            val inputSource = if (existing?.tokenLimits?.contextWindow != null) {
                existing.tokenLimits.contextWindowSource
            } else if (existing?.tokenLimits?.inputTokenLimit != null) {
                existing.tokenLimits.inputTokenLimitSource
            } else {
                disc?.inputTokenLimitSource ?: TokenLimitSource.UNKNOWN
            }
            val outputLimit = existing?.tokenLimits?.outputTokenLimit ?: disc?.outputTokenLimit
            val outputSource = if (existing?.tokenLimits?.outputTokenLimit != null) {
                existing.tokenLimits.outputTokenLimitSource
            } else {
                disc?.outputTokenLimitSource ?: TokenLimitSource.UNKNOWN
            }
            val isImageGeneration = existing?.capabilities?.let {
                ModelRole.IMAGE_GENERATION in it.roles && ModelRole.AGENT !in it.roles
            } ?: disc?.isImageGeneration ?: false
            val isVision = existing?.capabilities?.supportsVision
                ?: disc?.supportsVision
                ?: (!isImageGeneration)
            val baseInputModalities = existing?.capabilities?.inputModalities?.toSet()?.takeIf { it.isNotEmpty() }
                ?: disc?.inputModalities.orEmpty()
            val inputModalities = (if (isVision && !isImageGeneration && ModelModality.IMAGE !in baseInputModalities) {
                baseInputModalities + ModelModality.IMAGE
            } else {
                baseInputModalities
            }) + ModelModality.TEXT
            val baseInputMimeTypes =
                existing?.capabilities?.inputMimeTypes?.takeIf { it.isNotEmpty() } ?: disc?.inputMimeTypes.orEmpty()
            val inputMimeTypes = if (isVision && !isImageGeneration && baseInputMimeTypes.none { it.startsWith("image/", ignoreCase = true) }) {
                baseInputMimeTypes + listOf("image/png", "image/jpeg", "image/webp")
            } else {
                baseInputMimeTypes
            }
            val outputModalities = existing?.capabilities?.outputModalities?.toSet()?.takeIf { it.isNotEmpty() }
                ?: disc?.outputModalities.orEmpty()
            val roles = existing?.capabilities?.roles?.toSet()?.takeIf { it.isNotEmpty() } ?: disc?.roles.orEmpty()
            val compressionPolicy = existing?.compressionPolicy ?: disc?.compressionPolicy?.takeIf { policy ->
                (inputLimit == null || policy.maxTokenLimit <= inputLimit) &&
                        (outputLimit == null || policy.maxOutputTokens <= outputLimit)
            }
            val isTools = existing?.capabilities?.tools ?: disc?.supportsTools ?: true
            val reasoningMappings = existing?.let { model ->
                ReasoningMappingSupport.parse(model.capabilities.reasoning.levels)
            } ?: disc?.reasoningMappings.orEmpty()
            val reasoningDraft = existing?.let { model ->
                ReasoningConfigDraft.fromCapabilities(model.capabilities)
            } ?: if (disc != null && disc.supportsReasoning && !isImageGeneration) {
                val levels = disc.supportedReasoningLevels.mapNotNull { lvlStr ->
                    when (lvlStr.lowercase()) {
                        "low" -> ReasoningLevel.LOW
                        "medium" -> ReasoningLevel.MEDIUM
                        "high" -> ReasoningLevel.HIGH
                        "x_high", "xhigh" -> ReasoningLevel.X_HIGH
                        "max" -> ReasoningLevel.MAX
                        else -> null
                    }
                }.toSet().ifEmpty {
                    setOf(ReasoningLevel.LOW, ReasoningLevel.MEDIUM, ReasoningLevel.HIGH)
                }
                ReasoningConfigDraft(
                    enabled = true,
                    levels = levels,
                    customValue = null,
                    thinkingBudget = disc.thinkingBudget?.toInt(),
                    minThinkingBudget = disc.minThinkingBudget?.toInt(),
                    mappings = reasoningMappings
                )
            } else {
                ReasoningConfigDraft(
                    enabled = false,
                    levels = emptySet(),
                    customValue = null,
                    thinkingBudget = null,
                    minThinkingBudget = null,
                    mappings = emptyMap()
                )
            }
            CatalogModelConfig(
                id = mName,
                name = existing?.displayName ?: disc?.displayName ?: mName,
                vendor = existing?.providerVendor ?: disc?.vendor,
                inputTokenLimit = inputLimit,
                inputTokenLimitSource = inputSource,
                outputTokenLimit = outputLimit,
                outputTokenLimitSource = outputSource,
                isVision = isVision,
                inputModalities = inputModalities,
                outputModalities = outputModalities,
                inputMimeTypes = inputMimeTypes,
                roles = roles,
                isImageGeneration = isImageGeneration,
                compressionPolicy = compressionPolicy,
                reasoningMappings = reasoningMappings,
                isReasoning = reasoningDraft.enabled,
                reasoningDraft = reasoningDraft,
                isTools = isTools,
                isUnavailable = isUnavailable
            )
        }
    }

    fun buildFinalProviderModelBindings(
        fetchedModelConfigs: List<CatalogModelConfig>,
        selectedModelIds: Set<String>,
        initialModels: List<ProviderModelBinding>,
        providerId: String,
        protocol: ProviderProtocol
    ): List<ProviderModelBinding> {
        return fetchedModelConfigs
            .filter { it.id in selectedModelIds }
            .map { config ->
                val existing = initialModels.firstOrNull { model ->
                    model.providerConfigId == providerId && model.providerModelId == config.id
                }
                val bindingId = existing?.bindingId ?: Uuid.random().toString()
                val useDefaultImageCapabilities = config.isImageGeneration && existing == null
                val inputModalities = if (useDefaultImageCapabilities) {
                    setOf(ModelModality.TEXT)
                } else {
                    config.inputModalities
                        .toMutableSet()
                        .apply {
                            add(ModelModality.TEXT)
                            if (config.isVision) add(ModelModality.IMAGE) else remove(ModelModality.IMAGE)
                        }
                }
                val inputMimeTypes = if (useDefaultImageCapabilities) {
                    emptyList()
                } else {
                    normalizeAlignedInputMimeTypes(
                        declaredMimeTypes = config.inputMimeTypes,
                        inputModalities = inputModalities
                    )
                }
                val tokenLimits = ModelTokenLimits(
                    contextWindow = config.inputTokenLimit.takeUnless { useDefaultImageCapabilities },
                    contextWindowSource = if (useDefaultImageCapabilities) {
                        TokenLimitSource.UNKNOWN
                    } else {
                        config.inputTokenLimitSource
                    },
                    inputTokenLimit = config.inputTokenLimit.takeUnless { useDefaultImageCapabilities },
                    inputTokenLimitSource = if (useDefaultImageCapabilities) {
                        TokenLimitSource.UNKNOWN
                    } else {
                        config.inputTokenLimitSource
                    },
                    outputTokenLimit = config.outputTokenLimit.takeUnless { useDefaultImageCapabilities },
                    outputTokenLimitSource = if (useDefaultImageCapabilities) {
                        TokenLimitSource.UNKNOWN
                    } else {
                        config.outputTokenLimitSource
                    }
                )
                val effectiveRoles = if (useDefaultImageCapabilities) {
                    listOf(ModelRole.IMAGE_GENERATION)
                } else {
                    config.roles
                        .filter { role -> role == ModelRole.AGENT || role == ModelRole.IMAGE_GENERATION }
                        .ifEmpty {
                            setOf(
                                if (config.isImageGeneration) ModelRole.IMAGE_GENERATION else ModelRole.AGENT
                            )
                        }.toList()
                }
                val effectiveOutputModalities = buildList {
                    if (ModelRole.AGENT in effectiveRoles) add(ModelModality.TEXT)
                    if (ModelRole.IMAGE_GENERATION in effectiveRoles) add(ModelModality.IMAGE)
                }
                val capabilities = ModelCapabilities(
                    roles = effectiveRoles,
                    inputModalities = inputModalities.toList(),
                    outputModalities = effectiveOutputModalities,
                    tools = if (useDefaultImageCapabilities) false else config.isTools,
                    inputMimeTypes = inputMimeTypes,
                    reasoning = if (useDefaultImageCapabilities) {
                        ReasoningCapability(supported = false)
                    } else {
                        config.reasoningDraft.toCapability(
                            protocol = protocol,
                            outputTokenLimit = config.outputTokenLimit
                        )
                    }
                )
                (existing ?: ProviderModelBinding(
                    bindingId = bindingId,
                    providerConfigId = providerId,
                    providerModelId = config.id,
                    providerVendor = config.vendor,
                    displayName = config.name
                )).copy(
                    bindingId = bindingId,
                    providerConfigId = providerId,
                    providerModelId = config.id,
                    providerVendor = config.vendor ?: existing?.providerVendor,
                    displayName = config.name,
                    tokenLimits = tokenLimits,
                    capabilities = capabilities,
                    compressionPolicy = if (useDefaultImageCapabilities) null else config.compressionPolicy
                        ?: existing?.compressionPolicy
                )
            }
    }

    private fun normalizeAlignedInputMimeTypes(
        declaredMimeTypes: List<String>,
        inputModalities: Set<ModelModality>
    ): List<String> {
        val sanitizedDeclared = declaredMimeTypes
            .map { it.trim().lowercase() }
            .filter { it.isNotBlank() && it.contains('/') && !it.startsWith("text/") }
            .distinct()

        val aligned = sanitizedDeclared.filter { mime ->
            when {
                mime.startsWith("image/") -> ModelModality.IMAGE in inputModalities
                mime.startsWith("audio/") || mime.startsWith("video/audio/") -> ModelModality.AUDIO in inputModalities
                mime.startsWith("video/") -> ModelModality.VIDEO in inputModalities
                else -> ModelModality.DOCUMENT in inputModalities
            }
        }.toMutableSet()

        if (ModelModality.IMAGE in inputModalities && aligned.none { it.startsWith("image/") }) {
            aligned += listOf("image/png", "image/jpeg", "image/webp")
        }
        if (ModelModality.AUDIO in inputModalities && aligned.none { it.startsWith("audio/") || it.startsWith("video/audio/") }) {
            aligned += "audio/wav"
        }
        if (ModelModality.VIDEO in inputModalities && aligned.none { it.startsWith("video/") }) {
            aligned += listOf("video/mp4", "video/webm")
        }
        if (ModelModality.DOCUMENT in inputModalities && aligned.none { !it.startsWith("image/") && !it.startsWith("audio/") && !it.startsWith("video/") }) {
            aligned += "application/pdf"
        }
        return aligned.toList()
    }
}
