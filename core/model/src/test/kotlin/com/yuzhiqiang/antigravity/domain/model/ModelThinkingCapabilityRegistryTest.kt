package com.yuzhiqiang.antigravity.domain.model

import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ModelThinkingCapabilityRegistryTest {

    @AfterTest
    fun tearDown() {
        ModelThinkingCapabilityRegistry.clearOverrides()
    }

    @Test
    fun testResolveThinkingStyleForGemini3Series() {
        val gemini3Models = listOf(
            "gemini-3",
            "gemini-3-flash",
            "gemini-3.7-flash",
            "gemini-3.7-flash-high",
            "gemini-3.8-flash",
            "gemini-3.8-flash-tiered",
            "gemini-3-pro",
            "gemini-3.0-pro",
            "models/gemini-3.7-flash",
            "google/gemini-3.7-flash",
            "google-gemini-3.7-flash",
            "gemini_3.7_flash"
        )
        for (model in gemini3Models) {
            assertTrue(ModelThinkingCapabilityRegistry.isGemini3(model), "应识别为 Gemini 3 模型: $model")
            assertEquals(
                ThinkingStyle.LEVEL,
                ModelThinkingCapabilityRegistry.resolveThinkingStyle(model),
                "$model 思考样式应为 LEVEL"
            )
        }
    }

    @Test
    fun testResolveThinkingStyleForGemini25FlashSeries() {
        val flashModels = listOf(
            "gemini-2.5-flash",
            "gemini-2.5-flash-lite",
            "gemini-2.5-flash-preview",
            "gemini-2.5-flash-latest",
            "models/gemini-2.5-flash",
            "google/gemini-2.5-flash",
            "google/gemini-2.5-flash-lite",
            "gemini-2.5-flash-thinking",
            "gemini_2.5_flash",
            "gemini-2-5-flash",
            "gemini_2_5_flash_lite"
        )
        for (model in flashModels) {
            assertTrue(ModelThinkingCapabilityRegistry.isGemini25Flash(model), "应识别为 Gemini 2.5 Flash 模型: $model")
            assertFalse(ModelThinkingCapabilityRegistry.isGemini3(model), "不应识别为 Gemini 3 模型: $model")
            assertEquals(
                ThinkingStyle.BUDGET,
                ModelThinkingCapabilityRegistry.resolveThinkingStyle(model),
                "$model 思考样式应为 BUDGET"
            )
        }
    }

    @Test
    fun testResolveThinkingStyleForOtherModels() {
        val otherModels = listOf(
            "gemini-1.5-pro",
            "gemini-1.5-flash",
            "claude-3-7-sonnet",
            "gpt-4o",
            "deepseek-reasoner",
            "unknown-model"
        )
        for (model in otherModels) {
            assertFalse(ModelThinkingCapabilityRegistry.isGemini3(model), "不应识别为 Gemini 3 模型: $model")
            assertFalse(ModelThinkingCapabilityRegistry.isGemini25Flash(model), "不应识别为 Gemini 2.5 Flash: $model")
            assertEquals(
                ThinkingStyle.NONE,
                ModelThinkingCapabilityRegistry.resolveThinkingStyle(model),
                "$model 思考样式应为 NONE"
            )
        }
    }

    @Test
    fun testBudgetToThinkingLevelGradient() {
        // budget <= 0 -> OFF
        assertEquals("OFF", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(0))
        assertEquals("OFF", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(-1))
        assertEquals("OFF", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(-1000))

        // < 2048 -> LOW
        assertEquals("LOW", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(1))
        assertEquals("LOW", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(512))
        assertEquals("LOW", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(1024))
        assertEquals("LOW", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(2047))

        // < 8192 -> MEDIUM
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(2048))
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(4096))
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(8191))

        // >= 8192 -> HIGH
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(8192))
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(16384))
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.budgetToThinkingLevel(32768))
    }

    @Test
    fun testNormalizeThinkingLevel() {
        assertEquals("OFF", ModelThinkingCapabilityRegistry.normalizeThinkingLevel(ReasoningLevel.OFF))
        assertEquals("LOW", ModelThinkingCapabilityRegistry.normalizeThinkingLevel(ReasoningLevel.LOW))
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.normalizeThinkingLevel(ReasoningLevel.MEDIUM))
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.normalizeThinkingLevel(ReasoningLevel.HIGH))
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.normalizeThinkingLevel(ReasoningLevel.X_HIGH))
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.normalizeThinkingLevel(ReasoningLevel.MAX))
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.normalizeThinkingLevel(ReasoningLevel.AUTO))
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.normalizeThinkingLevel(ReasoningLevel.ADAPTIVE))
    }

    @Test
    fun testNormalizeThinkingLevelString() {
        assertEquals("OFF", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("off"))
        assertEquals("OFF", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("none"))
        assertEquals("OFF", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("disabled"))
        assertEquals("LOW", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("low"))
        assertEquals("LOW", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("minimal"))
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("medium"))
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("auto"))
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("adaptive"))
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("high"))
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("x_high"))
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("xhigh"))
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("max"))

        // 数字型字符串
        assertEquals("OFF", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("0"))
        assertEquals("OFF", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("-1"))
        assertEquals("LOW", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("1024"))
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("4096"))
        assertEquals("HIGH", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("16384"))

        // 安全回退
        assertEquals("MEDIUM", ModelThinkingCapabilityRegistry.normalizeThinkingLevelString("unknown_tier"))
    }

    @Test
    fun testClampBudgetForGemini25Flash() {
        val model = "gemini-2.5-flash"
        // 边界钳位 [0, 24576]
        assertEquals(0, ModelThinkingCapabilityRegistry.clampBudget(model, -50))
        assertEquals(0, ModelThinkingCapabilityRegistry.clampBudget(model, 0))
        assertEquals(1024, ModelThinkingCapabilityRegistry.clampBudget(model, 1024))
        assertEquals(4096, ModelThinkingCapabilityRegistry.clampBudget(model, 4096))
        assertEquals(24576, ModelThinkingCapabilityRegistry.clampBudget(model, 24576))
        assertEquals(24576, ModelThinkingCapabilityRegistry.clampBudget(model, 30000))
        assertEquals(24576, ModelThinkingCapabilityRegistry.clampBudget(model, 65536))
    }

    @Test
    fun testLevelToBudgetConversions() {
        assertEquals(0, ModelThinkingCapabilityRegistry.levelToBudget(ReasoningLevel.OFF))
        assertEquals(1024, ModelThinkingCapabilityRegistry.levelToBudget(ReasoningLevel.LOW))
        assertEquals(4096, ModelThinkingCapabilityRegistry.levelToBudget(ReasoningLevel.MEDIUM))
        assertEquals(24576, ModelThinkingCapabilityRegistry.levelToBudget(ReasoningLevel.HIGH))
        assertEquals(24576, ModelThinkingCapabilityRegistry.levelToBudget(ReasoningLevel.MAX))

        assertEquals(0, ModelThinkingCapabilityRegistry.levelStringToBudget("off"))
        assertEquals(1024, ModelThinkingCapabilityRegistry.levelStringToBudget("low"))
        assertEquals(4096, ModelThinkingCapabilityRegistry.levelStringToBudget("medium"))
        assertEquals(24576, ModelThinkingCapabilityRegistry.levelStringToBudget("high"))
    }

    @Test
    fun testRegisterOverrideAndClear() {
        val testModel = "custom-test-model"
        assertEquals(ThinkingStyle.NONE, ModelThinkingCapabilityRegistry.resolveThinkingStyle(testModel))

        ModelThinkingCapabilityRegistry.registerOverride(
            "vendor/$testModel",
            ModelThinkingCapability(
                style = ThinkingStyle.LEVEL,
                supportedLevels = listOf(ReasoningLevel.LOW, ReasoningLevel.HIGH)
            )
        )
        // 既支持完整 vendor 路径查找，也支持裸模型 ID 查找
        assertEquals(ThinkingStyle.LEVEL, ModelThinkingCapabilityRegistry.resolveThinkingStyle("vendor/$testModel"))
        assertEquals(ThinkingStyle.LEVEL, ModelThinkingCapabilityRegistry.resolveThinkingStyle(testModel))

        ModelThinkingCapabilityRegistry.clearOverrides()
        assertEquals(ThinkingStyle.NONE, ModelThinkingCapabilityRegistry.resolveThinkingStyle(testModel))
    }
}
