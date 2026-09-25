package com.yuzhiqiang.antigravity.proxy.routing

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.ModelCapabilities
import com.yuzhiqiang.antigravity.domain.model.ModelRole
import com.yuzhiqiang.antigravity.domain.model.ModelRouteVariant
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.ReasoningCapability
import com.yuzhiqiang.antigravity.domain.model.ReasoningLevel
import com.yuzhiqiang.antigravity.domain.model.ReasoningMappingSupport
import com.yuzhiqiang.antigravity.domain.model.ReasoningProfile
import com.yuzhiqiang.antigravity.proxy.parser.AntigravityRequestParser
import com.yuzhiqiang.antigravity.proxy.server.CatalogInjector

import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import kotlin.test.Test
import kotlin.test.assertEquals

import kotlin.test.assertTrue

class TieredModelRoutingTest {

    @Test
    fun providerRequestUsesBindingProviderModelIdAndFreezesIdentity() {
        val config = configWithVariants(ReasoningLevel.MAX)
        val request = request("catalog-stealth-max")

        val route = RouteResolver.resolve(config, request).getOrThrow()

        assertEquals("stealth/ox-alpha", route.request.targetUpstreamModelId)
        assertEquals("variant-max", route.modelRouteVariant.variantId)
        assertEquals("binding-1", route.providerModelBinding.bindingId)
        assertEquals("catalog-stealth-max", route.modelExecutionIdentity.catalogModelId)
        assertEquals("MODEL_PLACEHOLDER_M402", route.modelExecutionIdentity.runtimeModelId)
        assertEquals("stealth/ox-alpha", route.modelExecutionIdentity.providerModelId)
        assertEquals("effort", route.request.reasoningMapping?.kind)
        assertEquals(
            "max",
            ReasoningMappingSupport.mappingValueAsString(route.request.reasoningMapping!!)
        )
    }

    @Test
    fun catalogKeepsCatalogRuntimeAndProviderIdsSeparate() {
        val config = configWithVariants(ReasoningLevel.LOW, ReasoningLevel.HIGH)
        val response = CatalogInjector.injectCustomModels(
            buildJsonObject {
                put("response", buildJsonObject { put("models", buildJsonObject {}) })
            },
            config
        )
        val container = response["response"]!!.jsonObject
        val models = container["models"]!!.jsonObject
        val low = models["catalog-stealth-low"]!!.jsonObject

        assertEquals("MODEL_PLACEHOLDER_M400", low["model"]?.jsonPrimitive?.content)
        assertEquals("MODEL_PLACEHOLDER_M400", low["runtimeModelId"]?.jsonPrimitive?.content)
        assertEquals("stealth/ox-alpha", low["providerModelId"]?.jsonPrimitive?.content)
        assertTrue("catalog-stealth-tiered" in models)
        assertTrue(container.toString().contains("catalog-stealth-tiered"))
    }

    @Test
    fun bindingCannotBeRoutedWithoutRouteVariant() {
        val base = configWithVariants(ReasoningLevel.LOW)
        val config = base.copy(modelRouteVariants = emptyList())

        val result = RouteResolver.resolve(config, request("binding-1"))

        assertTrue(result.isFailure)
    }

    @Test
    fun tieredCatalogKeyResolvesToPreferredConcreteVariant() {
        val config = configWithVariants(ReasoningLevel.LOW, ReasoningLevel.HIGH)

        val resolved = RouteResolver.resolve(config, request("catalog-stealth-tiered")).getOrThrow()

        assertEquals("variant-high", resolved.modelRouteVariant.variantId)
        assertEquals("stealth/ox-alpha", resolved.request.targetUpstreamModelId)
    }

    private fun configWithVariants(vararg levels: ReasoningLevel): AppConfig {
        val provider = Provider(
            id = "provider-1",
            name = "OpenRouter",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://openrouter.ai/api/v1"
        )
        val binding = ProviderModelBinding(
            bindingId = "binding-1",
            providerConfigId = provider.id,
            providerModelId = "stealth/ox-alpha",
            displayName = "Stealth Ox Alpha",
            capabilities = ModelCapabilities(
                roles = listOf(ModelRole.AGENT),
                reasoning = ReasoningCapability(supported = true)
            )
        )
        val variants = levels.map { level ->
            val suffix = level.name.lowercase()
            val slot = when (level) {
                ReasoningLevel.LOW -> 400
                ReasoningLevel.HIGH -> 401
                ReasoningLevel.MAX -> 402
                else -> 403
            }
            ModelRouteVariant(
                variantId = "variant-$suffix",
                bindingId = binding.bindingId,
                catalogModelId = "catalog-stealth-$suffix",
                runtimeModelId = "MODEL_PLACEHOLDER_M$slot",
                displayName = "Stealth Ox Alpha (${level.label})",
                reasoningProfile = ReasoningProfile(level = level)
            )
        }
        return AppConfig(
            providers = listOf(provider),
            providerModelBindings = listOf(binding),
            modelRouteVariants = variants
        )
    }

    private fun request(modelId: String) = AntigravityRequestParser.parse(
        """
        {
          "model": "$modelId",
          "contents": [{"role": "user", "parts": [{"text": "hi"}]}]
        }
        """.trimIndent()
    ).getOrThrow()

    @Test
    fun stripContextWindowSuffixCleansUpstreamModelId() {
        val provider = Provider(
            id = "provider-anthropic",
            name = "Anthropic Provider",
            protocol = ProviderProtocol.ANTHROPIC_MESSAGES,
            baseUrl = "https://api.anthropic.com"
        )
        val binding = ProviderModelBinding(
            bindingId = "binding-opus",
            providerConfigId = provider.id,
            providerModelId = "claude-opus-5[1m]",
            displayName = "Claude Opus 5"
        )
        val variant = ModelRouteVariant(
            variantId = "claude-opus-5[1m]",
            bindingId = binding.bindingId,
            catalogModelId = "byok-claude-opus-5-1m-low",
            runtimeModelId = "MODEL_PLACEHOLDER_M469",
            displayName = "claude-opus-5[1m] (Low)"
        )
        val config = AppConfig(
            providers = listOf(provider),
            providerModelBindings = listOf(binding),
            modelRouteVariants = listOf(variant)
        )

        // 无论是请求 catalog ID 还是带 [1m] 还是不带 [1m]，都能匹配成功并清洗 upstream model ID
        val routeWithSuffix = RouteResolver.resolve(config, request("claude-opus-5[1m]")).getOrThrow()
        assertEquals("claude-opus-5", routeWithSuffix.request.targetUpstreamModelId)

        val routeClean = RouteResolver.resolve(config, request("claude-opus-5")).getOrThrow()
        assertEquals("claude-opus-5", routeClean.request.targetUpstreamModelId)

        val routeCatalog = RouteResolver.resolve(config, request("byok-claude-opus-5-1m-low")).getOrThrow()
        assertEquals("claude-opus-5", routeCatalog.request.targetUpstreamModelId)
    }

    @Test
    fun anthropicDynamicThinkingBudgetResolvesToAdaptive() {
        val provider = Provider(
            id = "provider-kimi",
            name = "ModelGate Kimi",
            protocol = ProviderProtocol.ANTHROPIC_MESSAGES,
            baseUrl = "https://mg.aid.pub/claude-proxy"
        )
        val binding = ProviderModelBinding(
            bindingId = "binding-kimi",
            providerConfigId = provider.id,
            providerModelId = "kimi-k3",
            displayName = "Kimi K3",
            capabilities = ModelCapabilities(
                reasoning = ReasoningCapability(supported = true, thinkingBudget = -1)
            )
        )
        val variant = ModelRouteVariant(
            variantId = "kimi-k3",
            bindingId = binding.bindingId,
            catalogModelId = "byok-kimi-k3-high",
            runtimeModelId = "MODEL_PLACEHOLDER_M560",
            displayName = "kimi-k3 (High)",
            reasoningProfile = ReasoningProfile(level = ReasoningLevel.HIGH)
        )
        val config = AppConfig(
            providers = listOf(provider),
            providerModelBindings = listOf(binding),
            modelRouteVariants = listOf(variant)
        )

        val request = AntigravityRequestParser.parse(
            """
            {
              "model": "kimi-k3",
              "contents": [{"role": "user", "parts": [{"text": "hi"}]}],
              "thinkingBudget": -1
            }
            """.trimIndent()
        ).getOrThrow()

        val route = RouteResolver.resolve(config, request).getOrThrow()
        assertEquals("kimi-k3", route.request.targetUpstreamModelId)
        assertEquals("adaptive", route.request.reasoningMapping?.kind)
    }

    @Test
    fun syntheticTieredVariantResolvesWithContextWindowSuffix() {
        val provider = Provider(
            id = "provider-claude",
            name = "Claude Provider",
            protocol = ProviderProtocol.ANTHROPIC_MESSAGES,
            baseUrl = "https://api.anthropic.com"
        )
        val binding = ProviderModelBinding(
            bindingId = "binding-sonnet",
            providerConfigId = provider.id,
            providerModelId = "claude-3-7-sonnet-20250219",
            displayName = "Claude 3.7 Sonnet",
            capabilities = ModelCapabilities(
                reasoning = ReasoningCapability(supported = true)
            )
        )
        val variant = ModelRouteVariant(
            variantId = "claude-3-7-sonnet",
            bindingId = binding.bindingId,
            catalogModelId = "byok-claude-3-7-sonnet-high",
            runtimeModelId = "MODEL_PLACEHOLDER_M777",
            displayName = "Claude 3.7 Sonnet (High)",
            reasoningProfile = ReasoningProfile(level = ReasoningLevel.HIGH)
        )
        val config = AppConfig(
            providers = listOf(provider),
            providerModelBindings = listOf(binding),
            modelRouteVariants = listOf(variant)
        )

        // 请求带有 [200k] 容量后缀的 synthetic tiered 模型，能成功识别并匹配
        val route = RouteResolver.resolve(config, request("byok-claude-3-7-sonnet-tiered[200k]")).getOrThrow()
        assertEquals("claude-3-7-sonnet-20250219", route.request.targetUpstreamModelId)
        assertEquals("claude-3-7-sonnet", route.modelRouteVariant.variantId)
    }
}
