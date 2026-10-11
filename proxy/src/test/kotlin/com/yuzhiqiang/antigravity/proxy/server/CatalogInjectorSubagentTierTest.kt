package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.SubagentModelMode
import com.yuzhiqiang.antigravity.domain.model.SubagentModelPolicy
import kotlinx.serialization.json.*
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class CatalogInjectorSubagentTierTest {

    private val baseCatalog = buildJsonObject {
        put("models", buildJsonObject {
            put("gemini-3.8-flash-tiered", buildJsonObject { put("displayName", "Tiered") })
            put("gemini-3.8-flash-high", buildJsonObject { put("displayName", "Flash High") })
            put("custom-grok-4-7", buildJsonObject { put("displayName", "Grok 4.7") })
        })
        put("tieredModelIds", buildJsonObject {
            put("flash", JsonArray(listOf(JsonPrimitive("gemini-3.8-flash-tiered"))))
            put("pro", JsonArray(listOf(JsonPrimitive("gemini-3.1-pro-low"))))
            put("flashLite", JsonArray(listOf(JsonPrimitive("gemini-3.5-flash-lite"))))
        })
    }

    @Test
    fun defaultPolicyLeavesTieredModelIdsUntouched() {
        val config = AppConfig(subagentModelPolicy = SubagentModelPolicy(SubagentModelMode.OFFICIAL_DEFAULT))
        val result = CatalogInjector.injectCustomModels(baseCatalog, config)
        val tiered = (result["tieredModelIds"] as JsonObject)

        assertEquals(
            listOf("gemini-3.8-flash-tiered"),
            (tiered["flash"] as JsonArray).map { it.jsonPrimitive.content }
        )
        assertEquals(
            listOf("gemini-3.1-pro-low"),
            (tiered["pro"] as JsonArray).map { it.jsonPrimitive.content }
        )
    }

    @Test
    fun customPolicyOverridesAllThreeTiersWhenModelExistsInCatalog() {
        val config = AppConfig(
            subagentModelPolicy = SubagentModelPolicy(
                mode = SubagentModelMode.CUSTOM,
                modelId = "custom-grok-4-7"
            )
        )
        val result = CatalogInjector.injectCustomModels(baseCatalog, config)
        val tiered = (result["tieredModelIds"] as JsonObject)

        // 三档统一指向配置模型
        listOf("flash", "pro", "flashLite").forEach { tier ->
            assertEquals(
                listOf("custom-grok-4-7"),
                (tiered[tier] as JsonArray).map { it.jsonPrimitive.content },
                "Tier $tier 应被覆写为 custom-grok-4-7"
            )
        }
    }

    @Test
    fun customPolicyWithNonExistentModelDefensivelyKeepsOriginalTiers() {
        // 模型不存在于 models 字典时，不覆写以避免客户端报 model not found
        val config = AppConfig(
            subagentModelPolicy = SubagentModelPolicy(
                mode = SubagentModelMode.CUSTOM,
                modelId = "ghost-model-never-registered"
            )
        )
        val result = CatalogInjector.injectCustomModels(baseCatalog, config)
        val tiered = (result["tieredModelIds"] as JsonObject)

        assertEquals(
            listOf("gemini-3.8-flash-tiered"),
            (tiered["flash"] as JsonArray).map { it.jsonPrimitive.content }
        )
    }
}
