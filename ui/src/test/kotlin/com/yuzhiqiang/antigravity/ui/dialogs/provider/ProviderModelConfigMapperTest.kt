package com.yuzhiqiang.antigravity.ui.dialogs.provider

import com.yuzhiqiang.antigravity.domain.model.ModelCapabilities
import com.yuzhiqiang.antigravity.domain.model.ModelModality
import com.yuzhiqiang.antigravity.domain.model.ModelRole
import com.yuzhiqiang.antigravity.domain.model.ModelTokenLimits
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.ReasoningCapability
import com.yuzhiqiang.antigravity.domain.model.ReasoningLevel
import com.yuzhiqiang.antigravity.domain.model.ReasoningMapping
import com.yuzhiqiang.antigravity.domain.model.ReasoningMappingSupport
import com.yuzhiqiang.antigravity.domain.model.TokenLimitSource
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.domain.model.DiscoveredModelInfo
import kotlinx.serialization.json.JsonPrimitive
import kotlin.uuid.ExperimentalUuidApi
import kotlin.uuid.Uuid
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ProviderModelConfigMapperTest {

    @Test
    fun toCatalogModelConfigUsesSourceOfEffectiveInputLimit() {
        val inputOnly = createModel(
            tokenLimits = ModelTokenLimits(
                inputTokenLimit = 32_768L,
                inputTokenLimitSource = TokenLimitSource.ESTIMATED
            )
        )
        val inputOnlyConfig = ProviderModelConfigMapper.toCatalogModelConfig(inputOnly)

        assertEquals(32_768L, inputOnlyConfig.inputTokenLimit)
        assertEquals(TokenLimitSource.ESTIMATED, inputOnlyConfig.inputTokenLimitSource)

        val contextPreferred = createModel(
            tokenLimits = ModelTokenLimits(
                contextWindow = 131_072L,
                contextWindowSource = TokenLimitSource.CATALOG,
                inputTokenLimit = 65_536L,
                inputTokenLimitSource = TokenLimitSource.CONFIGURED
            )
        )
        val contextPreferredConfig = ProviderModelConfigMapper.toCatalogModelConfig(contextPreferred)

        assertEquals(131_072L, contextPreferredConfig.inputTokenLimit)
        assertEquals(TokenLimitSource.CATALOG, contextPreferredConfig.inputTokenLimitSource)
    }

    @Test
    fun manualConfigurationPreservesExistingModelCapabilitiesAndReasoning() {
        val reasoningMappings = mapOf(
            ReasoningLevel.OFF to ReasoningMapping(kind = "disabled"),
            ReasoningLevel.LOW to ReasoningMapping(
                kind = "budget_tokens",
                value = JsonPrimitive(1_024)
            ),
            ReasoningLevel.HIGH to ReasoningMapping(
                kind = "budget_tokens",
                value = JsonPrimitive(4_096)
            ),
            ReasoningLevel.AUTO to ReasoningMapping(kind = "disabled")
        )
        val original = createModel(
            capabilities = ModelCapabilities(
                roles = listOf(ModelRole.AGENT),
                inputModalities = listOf(
                    ModelModality.TEXT,
                    ModelModality.IMAGE,
                    ModelModality.AUDIO,
                    ModelModality.DOCUMENT
                ),
                outputModalities = listOf(ModelModality.TEXT),
                tools = true,
                inputMimeTypes = listOf("image/png", "audio/mpeg", "application/pdf"),
                reasoning = ReasoningCapability(
                    supported = true,
                    thinkingBudget = 4_096,
                    minThinkingBudget = 512,
                    levels = ReasoningMappingSupport.encode(reasoningMappings),
                    type = "budget"
                )
            ),
            tokenLimits = ModelTokenLimits(
                inputTokenLimit = 131_072L,
                inputTokenLimitSource = TokenLimitSource.CONFIGURED,
                outputTokenLimit = 8_192L,
                outputTokenLimitSource = TokenLimitSource.CATALOG
            )
        )

        val manualConfig = ProviderModelConfigMapper.createManualCatalogConfigs(listOf(original)).single()

        assertEquals(original.capabilities.roles.toSet(), manualConfig.roles)
        assertEquals(original.capabilities.inputModalities.toSet(), manualConfig.inputModalities)
        assertEquals(original.capabilities.outputModalities.toSet(), manualConfig.outputModalities)
        assertEquals(original.capabilities.inputMimeTypes, manualConfig.inputMimeTypes)
        assertEquals(reasoningMappings, manualConfig.reasoningMappings)
        assertEquals(4_096, manualConfig.reasoningDraft.thinkingBudget)
        assertEquals(512, manualConfig.reasoningDraft.minThinkingBudget)
        assertEquals(TokenLimitSource.CONFIGURED, manualConfig.inputTokenLimitSource)

        val saved = ProviderModelConfigMapper.buildFinalProviderModelBindings(
            fetchedModelConfigs = listOf(manualConfig),
            selectedModelIds = setOf(manualConfig.id),
            initialModels = listOf(original),
            providerId = original.providerConfigId,
            protocol = ProviderProtocol.GEMINI_GENERATE_CONTENT
        ).single()

        assertEquals(original.bindingId, saved.bindingId)
        assertEquals(original.capabilities.roles.toSet(), saved.capabilities.roles.toSet())
        assertEquals(original.capabilities.inputModalities.toSet(), saved.capabilities.inputModalities.toSet())
        assertEquals(original.capabilities.outputModalities.toSet(), saved.capabilities.outputModalities.toSet())
        assertEquals(original.capabilities.inputMimeTypes, saved.capabilities.inputMimeTypes)
        assertEquals(reasoningMappings, ReasoningMappingSupport.parse(saved.capabilities.reasoning.levels))
        assertEquals(4_096, saved.capabilities.reasoning.thinkingBudget)
        assertEquals(512, saved.capabilities.reasoning.minThinkingBudget)
        assertEquals("budget", saved.capabilities.reasoning.type)
        assertEquals(TokenLimitSource.CONFIGURED, saved.tokenLimits.contextWindowSource)
        assertEquals(TokenLimitSource.CONFIGURED, saved.tokenLimits.inputTokenLimitSource)
    }

    @Test
    fun newlyDiscoveredImageGenerationModelStillUsesImageDefaults() {
        val discovered = DiscoveredModelInfo(
            id = "new-image-model",
            inputTokenLimit = 32_768L,
            inputTokenLimitSource = TokenLimitSource.CATALOG,
            outputTokenLimit = 4_096L,
            outputTokenLimitSource = TokenLimitSource.CATALOG,
            supportsVision = true,
            supportsTools = true,
            supportsReasoning = true,
            inputModalities = setOf(ModelModality.TEXT, ModelModality.IMAGE),
            outputModalities = setOf(ModelModality.IMAGE),
            inputMimeTypes = listOf("image/png"),
            isImageGeneration = true
        )
        val discoveredConfig = ProviderModelConfigMapper.mergeDiscoveredCatalogConfigs(
            discoveredList = listOf(discovered),
            initialModels = emptyList()
        ).single()

        val saved = ProviderModelConfigMapper.buildFinalProviderModelBindings(
            fetchedModelConfigs = listOf(discoveredConfig),
            selectedModelIds = setOf(discoveredConfig.id),
            initialModels = emptyList(),
            providerId = "provider",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS
        ).single()

        assertEquals(listOf(ModelRole.IMAGE_GENERATION), saved.capabilities.roles)
        assertEquals(listOf(ModelModality.TEXT), saved.capabilities.inputModalities)
        assertEquals(listOf(ModelModality.IMAGE), saved.capabilities.outputModalities)
        assertFalse(saved.capabilities.tools)
        assertFalse(saved.capabilities.reasoning.supportsReasoning)
        assertTrue(saved.capabilities.inputMimeTypes.isEmpty())
        assertEquals(ModelTokenLimits(), saved.tokenLimits)
        assertEquals(null, saved.compressionPolicy)
    }

    @Test
    fun manualConfigurationKeepsExistingImageGenerationModelIdentity() {
        val original = createModel(
            capabilities = ModelCapabilities(
                roles = listOf(ModelRole.IMAGE_GENERATION),
                inputModalities = listOf(ModelModality.TEXT, ModelModality.IMAGE),
                outputModalities = listOf(ModelModality.IMAGE),
                tools = false,
                inputMimeTypes = listOf("image/png")
            ),
            tokenLimits = ModelTokenLimits(
                contextWindow = 16_384L,
                contextWindowSource = TokenLimitSource.CONFIGURED,
                outputTokenLimit = 2_048L,
                outputTokenLimitSource = TokenLimitSource.CONFIGURED
            )
        )

        val manualConfig = ProviderModelConfigMapper.createManualCatalogConfigs(listOf(original)).single()
        assertTrue(manualConfig.isImageGeneration)

        val saved = ProviderModelConfigMapper.buildFinalProviderModelBindings(
            fetchedModelConfigs = listOf(manualConfig),
            selectedModelIds = setOf(manualConfig.id),
            initialModels = listOf(original),
            providerId = original.providerConfigId,
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS
        ).single()

        assertEquals(setOf(ModelRole.IMAGE_GENERATION), saved.capabilities.roles.toSet())
        assertFalse(ModelRole.AGENT in saved.capabilities.roles)
        assertEquals(setOf(ModelModality.TEXT, ModelModality.IMAGE), saved.capabilities.inputModalities.toSet())
        assertEquals(setOf(ModelModality.IMAGE), saved.capabilities.outputModalities.toSet())
        assertEquals(listOf("image/png"), saved.capabilities.inputMimeTypes)
        assertEquals(16_384L, saved.tokenLimits.contextWindow)
        assertEquals(2_048L, saved.tokenLimits.outputTokenLimit)
    }

    @Test
    fun newBindingUsesUuidAndPreservesProviderModelIdExactly() {
        val providerModelId = "models/acme/model:latest"
        val saved = ProviderModelConfigMapper.buildFinalProviderModelBindings(
            fetchedModelConfigs = listOf(
                CatalogModelConfig(
                    id = providerModelId,
                    name = "Acme Model"
                )
            ),
            selectedModelIds = setOf(providerModelId),
            initialModels = emptyList(),
            providerId = "provider",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS
        ).single()

        assertEquals(providerModelId, saved.providerModelId)
        @OptIn(ExperimentalUuidApi::class)
        assertEquals(saved.bindingId, Uuid.parse(saved.bindingId).toString())
    }

    private fun createModel(
        capabilities: ModelCapabilities = ModelCapabilities(),
        tokenLimits: ModelTokenLimits = ModelTokenLimits()
    ): ProviderModelBinding {
        return ProviderModelBinding(
            bindingId = "provider-model",
            providerConfigId = "provider",
            providerModelId = "model",
            displayName = "Display Model",
            capabilities = capabilities,
            tokenLimits = tokenLimits
        )
    }

    @Test
    fun testModelTokenLimitsMandatoryValidation() {
        fun makeModel(id: String, input: Long?, output: Long?): CatalogModelConfig {
            return CatalogModelConfig(
                id = id,
                name = id,
                vendor = "Test",
                inputTokenLimit = input,
                inputTokenLimitSource = if (input != null) TokenLimitSource.CONFIGURED else TokenLimitSource.UNKNOWN,
                outputTokenLimit = output,
                outputTokenLimitSource = if (output != null) TokenLimitSource.CONFIGURED else TokenLimitSource.UNKNOWN,
                isVision = false,
                inputModalities = emptySet(),
                outputModalities = emptySet(),
                inputMimeTypes = emptyList(),
                roles = emptySet(),
                isImageGeneration = false,
                compressionPolicy = null,
                reasoningMappings = emptyMap(),
                isReasoning = false,
                reasoningDraft = com.yuzhiqiang.antigravity.ui.dialogs.ReasoningConfigDraft(
                    enabled = false,
                    levels = emptySet(),
                    customValue = null,
                    thinkingBudget = null,
                    minThinkingBudget = null,
                    mappings = emptyMap()
                ),
                isTools = false,
                isUnavailable = false
            )
        }

        val models = listOf(
            makeModel("m1", input = 128_000L, output = 4_096L),
            makeModel("m2", input = null, output = 4_096L),
            makeModel("m3", input = 128_000L, output = null),
            makeModel("m4", input = 0L, output = 4_096L)
        )

        // 仅勾选 m1 时，校验应当通过 (incomplete = 0)
        val selectedIds1 = setOf("m1")
        val incomplete1 = models.count { it.id in selectedIds1 && (it.inputTokenLimit == null || it.inputTokenLimit <= 0L || it.outputTokenLimit == null || it.outputTokenLimit <= 0L) }
        assertEquals(0, incomplete1)

        // 勾选 m1, m2, m3 时，m2 和 m3 缺失，incomplete = 2
        val selectedIds2 = setOf("m1", "m2", "m3")
        val incomplete2 = models.count { it.id in selectedIds2 && (it.inputTokenLimit == null || it.inputTokenLimit <= 0L || it.outputTokenLimit == null || it.outputTokenLimit <= 0L) }
        assertEquals(2, incomplete2)

        // 模拟批量更新上下文与输出
        val batchFixed = models.map { model ->
            if (model.id in selectedIds2) {
                model.copy(
                    inputTokenLimit = 200_000L,
                    outputTokenLimit = 8_192L
                )
            } else model
        }
        val incompleteAfterBatch = batchFixed.count { it.id in selectedIds2 && (it.inputTokenLimit == null || it.inputTokenLimit <= 0L || it.outputTokenLimit == null || it.outputTokenLimit <= 0L) }
        assertEquals(0, incompleteAfterBatch)
    }

    @Test
    fun newlyDiscoveredModelDefaultsVisionToTrue() {
        val discovered = DiscoveredModelInfo(
            id = "gemini-3.8-flash",
            displayName = "Gemini 3.8 Flash",
            supportsVision = true
        )

        val merged = ProviderModelConfigMapper.mergeDiscoveredCatalogConfigs(
            discoveredList = listOf(discovered),
            initialModels = emptyList()
        ).single()

        assertTrue(merged.isVision, "新发现模型在供应商模型配置中默认应勾选多模态")
        assertTrue(ModelModality.IMAGE in merged.inputModalities)
        assertTrue(merged.inputMimeTypes.any { it.startsWith("image/") })

        // 验证已有模型若此前保存为 false，合并时应尊重已有配置
        val existing = ProviderModelBinding(
            bindingId = "b1",
            providerConfigId = "p1",
            providerModelId = "gemini-3.8-flash",
            displayName = "Gemini 3.8 Flash",
            capabilities = ModelCapabilities(
                inputModalities = listOf(ModelModality.TEXT)
            )
        )
        val mergedWithExisting = ProviderModelConfigMapper.mergeDiscoveredCatalogConfigs(
            discoveredList = listOf(discovered),
            initialModels = listOf(existing)
        ).single()
        assertEquals(false, mergedWithExisting.isVision, "若已有配置明确关闭多模态，合并时应尊重已有配置")
    }

    @Test
    fun newlyDiscoveredModelGuaranteesTextModalityWhenSaved() {
        val discovered = DiscoveredModelInfo(
            id = "deepseek/deepseek-flash",
            displayName = "DeepSeek V4.1 Flash",
            supportsVision = true,
            inputModalities = setOf(ModelModality.IMAGE) // 模拟远端只带有 IMAGE 的边界情况
        )

        val merged = ProviderModelConfigMapper.mergeDiscoveredCatalogConfigs(
            discoveredList = listOf(discovered),
            initialModels = emptyList()
        ).single()

        assertTrue(ModelModality.TEXT in merged.inputModalities, "合并目录时必须确保包含 TEXT 输入模态")
        assertTrue(ModelModality.IMAGE in merged.inputModalities, "多模态模型包含 IMAGE 输入模态")

        // 最终保存为 ProviderModelBinding
        val saved = ProviderModelConfigMapper.buildFinalProviderModelBindings(
            fetchedModelConfigs = listOf(merged),
            selectedModelIds = setOf(merged.id),
            initialModels = emptyList(),
            providerId = "provider-1",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS
        ).single()

        assertTrue(ModelModality.TEXT in saved.capabilities.inputModalities, "最终绑定必须包含 TEXT 输入模态")
        assertTrue(ModelModality.IMAGE in saved.capabilities.inputModalities, "最终绑定包含 IMAGE 输入模态")

        // 验证用户手动关闭多模态后，TEXT 模态依然保留
        val savedWithoutVision = ProviderModelConfigMapper.buildFinalProviderModelBindings(
            fetchedModelConfigs = listOf(merged.copy(isVision = false)),
            selectedModelIds = setOf(merged.id),
            initialModels = emptyList(),
            providerId = "provider-1",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS
        ).single()

        assertTrue(ModelModality.TEXT in savedWithoutVision.capabilities.inputModalities, "关闭多模态后必须依然保留 TEXT 输入模态")
        assertFalse(ModelModality.IMAGE in savedWithoutVision.capabilities.inputModalities, "关闭多模态后移除 IMAGE 输入模态")
    }

    @Test
    fun buildFinalProviderModelBindingsNormalizesExtendedRolesOutputModalitiesAndMimesWithoutManualToggle() {
        val discovered = DiscoveredModelInfo(
            id = "custom/multimodal-plus",
            displayName = "Multimodal Plus",
            supportsVision = true,
            inputModalities = setOf(ModelModality.TEXT, ModelModality.IMAGE, ModelModality.AUDIO),
            outputModalities = setOf(ModelModality.TEXT, ModelModality.IMAGE, ModelModality.AUDIO),
            inputMimeTypes = listOf("text/plain", "application/pdf"), // 包含 text/plain、缺失 image/* 和 audio/*、多余 pdf
            roles = setOf(ModelRole.AGENT, ModelRole.COMMAND, ModelRole.WEB_SEARCH)
        )

        val merged = ProviderModelConfigMapper.mergeDiscoveredCatalogConfigs(
            discoveredList = listOf(discovered),
            initialModels = emptyList()
        ).single()

        val saved = ProviderModelConfigMapper.buildFinalProviderModelBindings(
            fetchedModelConfigs = listOf(merged),
            selectedModelIds = setOf(merged.id),
            initialModels = emptyList(),
            providerId = "provider-1",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS
        ).single()

        assertEquals(listOf(ModelRole.AGENT), saved.capabilities.roles, "仅保留持久化支持的对话/图像生成角色")
        assertEquals(listOf(ModelModality.TEXT), saved.capabilities.outputModalities, "输出模态与角色严格对齐")
        assertEquals(
            setOf(ModelModality.TEXT, ModelModality.IMAGE, ModelModality.AUDIO),
            saved.capabilities.inputModalities.toSet()
        )
        assertTrue(saved.capabilities.inputMimeTypes.any { it.startsWith("image/") })
        assertTrue(saved.capabilities.inputMimeTypes.any { it.startsWith("audio/") })
        assertFalse(saved.capabilities.inputMimeTypes.any { it.startsWith("text/") || it == "application/pdf" })
    }
}
