package com.yuzhiqiang.antigravity.ui.render

import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AdaptiveRenderPolicyTest {

    @BeforeTest
    @AfterTest
    fun cleanup() {
        AdaptiveRenderPolicy.resetForTest()
        System.clearProperty("antigravity.render.forceLowSpec")
        System.clearProperty("antigravity.render.batteryMode")
        System.clearProperty("skiko.renderApi")
    }

    @Test
    fun testEvaluateSoftwareRenderingDetection() {
        val profile1 = AdaptiveRenderPolicy.evaluate(cores = 16, isSoftwareRender = true, maxMemoryMb = 8192L)
        assertEquals(HardwareProfile.LOW_SPEC, profile1)
        assertTrue(profile1.isLowSpec)

        val profile2 = AdaptiveRenderPolicy.evaluate(cores = 16, renderApi = "SOFTWARE", maxMemoryMb = 8192L)
        assertEquals(HardwareProfile.LOW_SPEC, profile2)

        val profileCaseInsensitive = AdaptiveRenderPolicy.evaluate(cores = 16, renderApi = "software", maxMemoryMb = 8192L)
        assertEquals(HardwareProfile.LOW_SPEC, profileCaseInsensitive)
    }

    @Test
    fun testEvaluateLowSpecCpuDetection() {
        val singleCore = AdaptiveRenderPolicy.evaluate(cores = 1, isSoftwareRender = false, maxMemoryMb = 4096L)
        assertEquals(HardwareProfile.LOW_SPEC, singleCore)

        val dualCore = AdaptiveRenderPolicy.evaluate(cores = 2, isSoftwareRender = false, maxMemoryMb = 4096L)
        assertEquals(HardwareProfile.LOW_SPEC, dualCore)

        val quadCore = AdaptiveRenderPolicy.evaluate(cores = 4, isSoftwareRender = false, maxMemoryMb = 4096L)
        assertEquals(HardwareProfile.HIGH_SPEC, quadCore)
    }

    @Test
    fun testEvaluateLowMemoryDetection() {
        val constrainedMemory = AdaptiveRenderPolicy.evaluate(cores = 8, isSoftwareRender = false, maxMemoryMb = 512L)
        assertEquals(HardwareProfile.LOW_SPEC, constrainedMemory)

        val boundaryConstrained = AdaptiveRenderPolicy.evaluate(cores = 8, isSoftwareRender = false, maxMemoryMb = 1023L)
        assertEquals(HardwareProfile.LOW_SPEC, boundaryConstrained)

        val boundarySufficient = AdaptiveRenderPolicy.evaluate(cores = 8, isSoftwareRender = false, maxMemoryMb = 1024L)
        assertEquals(HardwareProfile.HIGH_SPEC, boundarySufficient)
    }

    @Test
    fun testEvaluateHeadlessAndBatterySaverDetection() {
        val headless = AdaptiveRenderPolicy.evaluate(cores = 8, isSoftwareRender = false, maxMemoryMb = 4096L, isHeadless = true)
        assertEquals(HardwareProfile.LOW_SPEC, headless)

        val batterySaver = AdaptiveRenderPolicy.evaluate(cores = 8, isSoftwareRender = false, maxMemoryMb = 4096L, isBatterySaver = true)
        assertEquals(HardwareProfile.LOW_SPEC, batterySaver)
    }

    @Test
    fun testEvaluateHighSpecDefaults() {
        val highSpec = AdaptiveRenderPolicy.evaluate(cores = 8, isSoftwareRender = false, maxMemoryMb = 4096L)
        assertEquals(HardwareProfile.HIGH_SPEC, highSpec)
        assertFalse(highSpec.isLowSpec)

        val nullRenderApi = AdaptiveRenderPolicy.evaluate(cores = 8, renderApi = null, maxMemoryMb = 4096L)
        assertEquals(HardwareProfile.HIGH_SPEC, nullRenderApi)

        val metalRenderApi = AdaptiveRenderPolicy.evaluate(cores = 8, renderApi = "METAL", maxMemoryMb = 4096L)
        assertEquals(HardwareProfile.HIGH_SPEC, metalRenderApi)
    }

    @Test
    fun testPolicySwitchesHighSpec() {
        AdaptiveRenderPolicy.setTestOverride(HardwareProfile.HIGH_SPEC)

        assertFalse(AdaptiveRenderPolicy.isLowSpecHardware)
        assertFalse(AdaptiveRenderPolicy.shouldSkipTransitionAnimation())
        assertFalse(AdaptiveRenderPolicy.shouldUseSimplifiedGeometry())
        assertFalse(AdaptiveRenderPolicy.shouldRenderPeakBadgeOnly())
        assertEquals(350, AdaptiveRenderPolicy.getAnimationDurationMillis())
        assertEquals(500, AdaptiveRenderPolicy.getAnimationDurationMillis(defaultDurationMillis = 500))
    }

    @Test
    fun testPolicySwitchesLowSpec() {
        AdaptiveRenderPolicy.setTestOverride(HardwareProfile.LOW_SPEC)

        assertTrue(AdaptiveRenderPolicy.isLowSpecHardware)
        assertTrue(AdaptiveRenderPolicy.shouldSkipTransitionAnimation())
        assertTrue(AdaptiveRenderPolicy.shouldUseSimplifiedGeometry())
        assertTrue(AdaptiveRenderPolicy.shouldRenderPeakBadgeOnly())
        assertEquals(0, AdaptiveRenderPolicy.getAnimationDurationMillis())
        assertEquals(0, AdaptiveRenderPolicy.getAnimationDurationMillis(defaultDurationMillis = 500))
    }

    @Test
    fun testDurationOverridesExplicit() {
        assertEquals(0, AdaptiveRenderPolicy.getAnimationDurationMillis(isLowSpec = true))
        assertEquals(0, AdaptiveRenderPolicy.getAnimationDurationMillis(isLowSpec = true, defaultDurationMillis = 400))
        assertEquals(350, AdaptiveRenderPolicy.getAnimationDurationMillis(isLowSpec = false))
        assertEquals(400, AdaptiveRenderPolicy.getAnimationDurationMillis(isLowSpec = false, defaultDurationMillis = 400))

        assertEquals(0, AdaptiveRenderPolicy.getAnimationDurationMillis(HardwareProfile.LOW_SPEC))
        assertEquals(250, AdaptiveRenderPolicy.getAnimationDurationMillis(HardwareProfile.HIGH_SPEC, 250))
    }

    @Test
    fun testBooleanOverride() {
        AdaptiveRenderPolicy.setTestOverride(isLowSpec = true)
        assertTrue(AdaptiveRenderPolicy.isLowSpecHardware)

        AdaptiveRenderPolicy.setTestOverride(isLowSpec = false)
        assertFalse(AdaptiveRenderPolicy.isLowSpecHardware)

        AdaptiveRenderPolicy.resetForTest()
    }

    @Test
    fun testSystemPropertyForceLowSpec() {
        try {
            System.setProperty("antigravity.render.forceLowSpec", "true")
            assertTrue(AdaptiveRenderPolicy.isLowSpecHardware)

            System.setProperty("antigravity.render.forceLowSpec", "false")
            assertFalse(AdaptiveRenderPolicy.isLowSpecHardware)
        } finally {
            System.clearProperty("antigravity.render.forceLowSpec")
        }
    }

    @Test
    fun testSystemPropertyBatteryMode() {
        try {
            System.setProperty("antigravity.render.batteryMode", "true")
            assertTrue(AdaptiveRenderPolicy.isLowSpecHardware)

            // 纯函数严密验证省电模式自适应升降级
            val lowProfile = AdaptiveRenderPolicy.evaluate(
                cores = 8,
                isSoftwareRender = false,
                maxMemoryMb = 4096,
                isHeadless = false,
                isBatterySaver = true
            )
            assertTrue(lowProfile.isLowSpec)

            val highProfile = AdaptiveRenderPolicy.evaluate(
                cores = 8,
                isSoftwareRender = false,
                maxMemoryMb = 4096,
                isHeadless = false,
                isBatterySaver = false
            )
            assertFalse(highProfile.isLowSpec)
        } finally {
            System.clearProperty("antigravity.render.batteryMode")
        }
    }
}
