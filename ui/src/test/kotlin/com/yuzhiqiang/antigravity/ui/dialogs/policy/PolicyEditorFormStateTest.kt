package com.yuzhiqiang.antigravity.ui.dialogs.policy

import com.yuzhiqiang.antigravity.domain.model.ModelCompressionPolicy
import com.yuzhiqiang.antigravity.i18n.StringsZh
import kotlin.test.*

class PolicyEditorFormStateTest {
    private val saved = ModelCompressionPolicy(
        tokenThreshold = 102_400, maxTokenLimit = 153_600, maxOutputTokens = 16_384,
        strategy = "CHECKPOINT_STRATEGY_SAME_MODEL", useLastPlannerModel = true,
        includeArtifactSnapshots = false
    )

    @Test fun openingDefaultDoesNotCreateAnOverride() {
        val state = PolicyEditorFormState("unknown", null, 1_000_000, 32_000)
        assertTrue(state.isDefaultMode)
        assertEquals(500_000L, state.displayLimit)
        assertEquals(270_000L, state.displayThreshold)
        assertNull(state.buildPolicyToSave())
        assertNull(state.calculateValidationError(StringsZh))
        assertFalse(state.hasChanges)
    }

    @Test fun openingDefaultWithoutContextWindowFallsBackTo256k() {
        val state = PolicyEditorFormState("unknown", null, null, null)
        assertTrue(state.isDefaultMode)
        assertEquals(256_000L, state.displayLimit)
        assertEquals(138_240L, state.displayThreshold)
        assertNull(state.buildPolicyToSave())
        assertFalse(state.hasChanges)
    }

    @Test fun openingDefaultWithOfficialPulledPolicyUsesOfficialDataNotCustomFormula() {
        val officialPolicy = ModelCompressionPolicy(
            tokenThreshold = 350_000L,
            maxTokenLimit = 625_000L,
            maxOutputTokens = 16_384L,
            strategy = "CHECKPOINT_STRATEGY_SAME_MODEL"
        )
        val state = PolicyEditorFormState(
            modelId = "gemini-3.8-flash",
            initialPolicy = null,
            contextWindow = 1_000_000L,
            outputTokenLimit = 16_384L,
            defaultPolicy = officialPolicy
        )
        assertTrue(state.isDefaultMode)
        assertEquals(625_000L, state.displayLimit)
        assertEquals(350_000L, state.displayThreshold)
        assertNull(state.buildPolicyToSave())
        assertFalse(state.hasChanges)
    }

    @Test fun openingExistingCustomPolicyPreservesEveryField() {
        val state = PolicyEditorFormState("model", saved, 256_000)
        assertEquals(saved, state.buildPolicyToSave())
        assertTrue(state.isCustomMode)
        assertFalse(state.hasChanges)
    }

    @Test fun presetUpdatesLimitAndThresholdAndSurvivesReopening() {
        val state = PolicyEditorFormState("model", saved, 1_000_000, 32_000)

        // 256K
        state.selectPreset(PolicyPresetTab.K256)
        val k256 = state.buildPolicyToSave()!!
        assertEquals(256_000L, k256.maxTokenLimit)
        assertEquals(140_000L, k256.tokenThreshold)
        assertEquals(16_384L, k256.maxOutputTokens)
        assertEquals("CHECKPOINT_STRATEGY_SAME_MODEL", k256.strategy)
        assertTrue(k256.useLastPlannerModel)
        assertEquals(PolicyPresetTab.K256, PolicyEditorFormState("model", k256, 1_000_000, 32_000).selectedTab)

        // 384K
        state.selectPreset(PolicyPresetTab.K384)
        val k384 = state.buildPolicyToSave()!!
        assertEquals(384_000L, k384.maxTokenLimit)
        assertEquals(210_000L, k384.tokenThreshold)
        assertEquals(PolicyPresetTab.K384, PolicyEditorFormState("model", k384, 1_000_000, 32_000).selectedTab)

        // 512K
        state.selectPreset(PolicyPresetTab.K512)
        val k512 = state.buildPolicyToSave()!!
        assertEquals(512_000L, k512.maxTokenLimit)
        assertEquals(280_000L, k512.tokenThreshold)
        assertEquals(PolicyPresetTab.K512, PolicyEditorFormState("model", k512, 1_000_000, 32_000).selectedTab)

        // 640K
        state.selectPreset(PolicyPresetTab.K640)
        val k640 = state.buildPolicyToSave()!!
        assertEquals(640_000L, k640.maxTokenLimit)
        assertEquals(350_000L, k640.tokenThreshold)
        assertEquals(PolicyPresetTab.K640, PolicyEditorFormState("model", k640, 1_000_000, 32_000).selectedTab)

        // 768K
        state.selectPreset(PolicyPresetTab.K768)
        val k768 = state.buildPolicyToSave()!!
        assertEquals(768_000L, k768.maxTokenLimit)
        assertEquals(420_000L, k768.tokenThreshold)
        assertEquals(PolicyPresetTab.K768, PolicyEditorFormState("model", k768, 1_000_000, 32_000).selectedTab)

        // 896K
        state.selectPreset(PolicyPresetTab.K896)
        val k896 = state.buildPolicyToSave()!!
        assertEquals(896_000L, k896.maxTokenLimit)
        assertEquals(490_000L, k896.tokenThreshold)
        assertEquals(PolicyPresetTab.K896, PolicyEditorFormState("model", k896, 1_000_000, 32_000).selectedTab)
        assertNull(state.calculateValidationError(StringsZh))
    }

    @Test fun editedDraftSurvivesDefaultSelection() {
        val state = PolicyEditorFormState("model", saved, 1_000_000, 32_000)
        state.selectPreset(PolicyPresetTab.K256)
        state.updateThreshold("80000")
        assertTrue(state.isCustomMode)
        assertEquals(80_000L, state.displayThreshold)
        state.selectPreset(PolicyPresetTab.DEFAULT)
        assertNull(state.buildPolicyToSave())
        state.selectPreset(PolicyPresetTab.CUSTOM)
        assertEquals(80_000L, state.buildPolicyToSave()!!.tokenThreshold)
    }

    @Test fun defaultRemovesOverrideEvenWithInvalidDraft() {
        val state = PolicyEditorFormState("model", saved, 256_000)
        state.updateThreshold("invalid")
        assertNotNull(state.calculateValidationError(StringsZh))
        state.selectPreset(PolicyPresetTab.DEFAULT)
        assertNull(state.calculateValidationError(StringsZh))
        assertNull(state.buildPolicyToSave())
        assertTrue(state.hasChanges)
    }

    @Test fun presetAvailabilityEnforcesModelPhysicalWindow() {
        val smallModelState = PolicyEditorFormState("model", null, 300_000, 32_000)
        assertTrue(smallModelState.isPresetAvailable(PolicyPresetTab.DEFAULT))
        assertTrue(smallModelState.isPresetAvailable(PolicyPresetTab.K256))
        assertFalse(smallModelState.isPresetAvailable(PolicyPresetTab.K384))
        assertFalse(smallModelState.isPresetAvailable(PolicyPresetTab.K512))
        assertFalse(smallModelState.isPresetAvailable(PolicyPresetTab.K640))
        assertFalse(smallModelState.isPresetAvailable(PolicyPresetTab.K768))
        assertFalse(smallModelState.isPresetAvailable(PolicyPresetTab.K896))

        val bigModelState = PolicyEditorFormState("model", null, 1_048_576, 65_536)
        assertTrue(bigModelState.isPresetAvailable(PolicyPresetTab.K256))
        assertTrue(bigModelState.isPresetAvailable(PolicyPresetTab.K384))
        assertTrue(bigModelState.isPresetAvailable(PolicyPresetTab.K512))
        assertTrue(bigModelState.isPresetAvailable(PolicyPresetTab.K640))
        assertTrue(bigModelState.isPresetAvailable(PolicyPresetTab.K768))
        assertTrue(bigModelState.isPresetAvailable(PolicyPresetTab.K896))
    }

    @Test fun invalidInputsCannotPassValidation() {
        listOf("", "not-a-number", "1.5", "-1", Long.MAX_VALUE.toString(), "99999999999999999999999").forEach {
            val state = PolicyEditorFormState("model", saved, 256_000)
            state.updateThreshold(it)
            assertNotNull(state.calculateValidationError(StringsZh), it)
        }
    }

    @Test fun insufficientHeadroomAndThresholdOverflowAreRejected() {
        val state = PolicyEditorFormState("model", saved, 200_000, 32_000)
        // safeLimit = 200_000 - 16_384 = 183_616
        state.updateLimit("190000")
        assertNotNull(state.calculateValidationError(StringsZh))
        state.updateLimit("153600")
        // threshold > limit - safeOutputReserve (153600 - 16384 = 137216)
        state.updateThreshold("140000")
        assertNotNull(state.calculateValidationError(StringsZh))
    }

    @Test fun updatingLimitAutomaticallySyncsThresholdTo54Percent() {
        val state = PolicyEditorFormState("model", saved, 1_000_000, 32_000)
        state.updateLimit("500000")
        assertEquals(500_000L, state.displayLimit)
        assertEquals(270_000L, state.displayThreshold) // 500,000 * 54% = 270,000

        // 用户可单独微调预备线
        state.updateThreshold("200000")
        assertEquals(200_000L, state.displayThreshold)

        // 再次改动容量上限时，重新联动 54%
        state.updateLimit("400000")
        assertEquals(400_000L, state.displayLimit)
        assertEquals(216_000L, state.displayThreshold) // 400,000 * 54% = 216,000
    }

    @Test fun savingPolicyAlwaysEnforcesSameModelAndSafeReserve() {
        val state = PolicyEditorFormState("model", saved, 256_000)
        val policy = state.buildPolicyToSave()!!
        assertEquals("CHECKPOINT_STRATEGY_SAME_MODEL", policy.strategy)
        assertTrue(policy.useLastPlannerModel)
        assertEquals(16_384L, policy.maxOutputTokens)
    }

    @Test fun flexibleInputUnitToggleAndPercentageCalculations() {
        val state = PolicyEditorFormState("model", null, 1_000_000, 32_000)
        state.updateLimit("500000")
        assertEquals(500_000L, state.displayLimit)
        assertEquals(PolicyInputMode.TOKENS, state.limitMode)
        assertEquals(PolicyInputMode.PERCENT, state.thresholdMode)
        assertEquals(270_000L, state.displayThreshold) // 默认 54%

        // 切换容量上限为百分比模式
        state.setLimitInputMode(PolicyInputMode.PERCENT)
        assertEquals(PolicyInputMode.PERCENT, state.limitMode)
        // 500,000 / 1,000,000 = 50%
        assertEquals("50", state.maxLimitText)
        assertEquals(500_000L, state.displayLimit)

        // 用户在百分比模式下修改为 80%
        state.updateLimit("80")
        assertEquals(800_000L, state.displayLimit)
        // 预备线默认按 54% 联动：800,000 * 54% = 432,000
        assertEquals(432_000L, state.displayThreshold)

        // 预备线切换为精准 Token 模式
        state.setThresholdInputMode(PolicyInputMode.TOKENS)
        assertEquals(PolicyInputMode.TOKENS, state.thresholdMode)
        assertEquals("432000", state.thresholdText)
        assertEquals(432_000L, state.displayThreshold)
    }

    @Test fun smartPercentageAndSuffixInputDetection() {
        val state = PolicyEditorFormState("model", null, 1_000_000, 32_000)
        // 用户直接在输入框中手打 "60%"
        state.updateThreshold("60%")
        assertEquals(PolicyInputMode.PERCENT, state.thresholdMode)
        assertEquals("60", state.thresholdText)

        // 容量上限 500K 时，60% 即为 300K
        state.updateLimit("500000", autoSyncThreshold = false)
        assertEquals(300_000L, state.displayThreshold)

        // 用户直接输入 "500k"
        state.updateLimit("500k")
        assertEquals(500_000L, state.displayLimit)
    }
}
