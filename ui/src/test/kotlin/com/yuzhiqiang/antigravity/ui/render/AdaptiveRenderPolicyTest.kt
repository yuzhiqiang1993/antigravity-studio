package com.yuzhiqiang.antigravity.ui.render

import com.yuzhiqiang.antigravity.domain.model.platform.DesktopEnvironment
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AdaptiveRenderPolicyTest {

    private val environment = DesktopEnvironment(
        osName = "Linux", osArch = "x86_64", userHome = "/home/test",
        processorCount = 8, maxMemoryMb = 4096
    )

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
        val profile = HardwareProfile.HIGH_SPEC

        assertFalse(profile.isLowSpec)
        assertFalse(AdaptiveRenderPolicy.shouldSkipTransitionAnimation(profile))
        assertFalse(AdaptiveRenderPolicy.shouldUseSimplifiedGeometry(profile))
        assertFalse(AdaptiveRenderPolicy.shouldRenderPeakBadgeOnly(profile))
        assertEquals(350, AdaptiveRenderPolicy.getAnimationDurationMillis(profile))
        assertEquals(500, AdaptiveRenderPolicy.getAnimationDurationMillis(profile, defaultDurationMillis = 500))
    }

    @Test
    fun testPolicySwitchesLowSpec() {
        val profile = HardwareProfile.LOW_SPEC

        assertTrue(profile.isLowSpec)
        assertTrue(AdaptiveRenderPolicy.shouldSkipTransitionAnimation(profile))
        assertTrue(AdaptiveRenderPolicy.shouldUseSimplifiedGeometry(profile))
        assertTrue(AdaptiveRenderPolicy.shouldRenderPeakBadgeOnly(profile))
        assertEquals(0, AdaptiveRenderPolicy.getAnimationDurationMillis(profile))
        assertEquals(0, AdaptiveRenderPolicy.getAnimationDurationMillis(profile, defaultDurationMillis = 500))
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
    fun testEnvironmentForceLowSpecOverridesDetectedConstraints() {
        assertEquals(HardwareProfile.LOW_SPEC, AdaptiveRenderPolicy.evaluate(environment.copy(forceLowSpec = true)))
        val constrained = environment.copy(
            processorCount = 1, maxMemoryMb = 512, renderApi = "SOFTWARE",
            isHeadless = true, isBatterySaver = true, forceLowSpec = false
        )
        assertEquals(HardwareProfile.HIGH_SPEC, AdaptiveRenderPolicy.evaluate(constrained))
    }

    @Test
    fun testEnvironmentSnapshotIncludesEveryConstraint() {
        listOf(
            environment.copy(processorCount = 2),
            environment.copy(maxMemoryMb = 1023),
            environment.copy(renderApi = "  software  "),
            environment.copy(isHeadless = true),
            environment.copy(isBatterySaver = true)
        ).forEach { constrained ->
            assertEquals(HardwareProfile.LOW_SPEC, AdaptiveRenderPolicy.evaluate(constrained))
            assertEquals(HardwareProfile.HIGH_SPEC, AdaptiveRenderPolicy.evaluate(environment))
        }
    }
}
