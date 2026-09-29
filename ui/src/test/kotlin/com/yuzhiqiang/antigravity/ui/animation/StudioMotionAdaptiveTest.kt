package com.yuzhiqiang.antigravity.ui.animation

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import com.yuzhiqiang.antigravity.ui.render.AdaptiveRenderPolicy
import com.yuzhiqiang.antigravity.ui.render.HardwareProfile
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class StudioMotionAdaptiveTest {

    @BeforeTest
    @AfterTest
    fun cleanup() {
        AdaptiveRenderPolicy.resetForTest()
    }

    @Test
    fun testAdaptiveAnimationSnapsImmediatelyWhenLowSpec() {
        AdaptiveRenderPolicy.setTestOverride(HardwareProfile.LOW_SPEC)
        assertTrue(AdaptiveRenderPolicy.shouldSkipTransitionAnimation())

        var progressTarget by mutableStateOf(10)
        var pctTarget by mutableStateOf(20)
        var numberTarget by mutableStateOf(1000L)

        var observedProgress = 0f
        var observedPct = 0f
        var observedNumber = 0L

        val scene = ImageComposeScene(width = 100, height = 100) {
            val progressState = rememberAnimatedQuotaProgress(targetPercentage = progressTarget)
            val pctState = rememberAnimatedQuotaPercentage(targetPercentage = pctTarget)
            val numberState = rememberAnimatedNumberLong(targetValue = numberTarget)

            observedProgress = progressState.value
            observedPct = pctState.value
            observedNumber = numberState.value
        }

        scene.render()
        assertEquals(0.10f, observedProgress, 0.001f)
        assertEquals(20f, observedPct, 0.001f)
        assertEquals(1000L, observedNumber)

        // 变更目标值：低配/软件光栅化模式下必须瞬间 Snap 到目标值，跳过逐帧物理弹簧插值
        progressTarget = 85
        pctTarget = 95
        numberTarget = 99999L
        androidx.compose.runtime.snapshots.Snapshot.sendApplyNotifications()

        scene.render()
        assertEquals(0.85f, observedProgress, 0.001f)
        assertEquals(95f, observedPct, 0.001f)
        assertEquals(99999L, observedNumber)

        scene.close()
    }

    @Test
    fun testHighSpecDoesNotSkipAnimation() {
        AdaptiveRenderPolicy.setTestOverride(HardwareProfile.HIGH_SPEC)
        assertFalse(AdaptiveRenderPolicy.shouldSkipTransitionAnimation())

        var observedProgress = 0f
        val scene = ImageComposeScene(width = 100, height = 100) {
            val progressState = rememberAnimatedQuotaProgress(targetPercentage = 50)
            observedProgress = progressState.value
        }

        scene.render()
        assertEquals(0.50f, observedProgress, 0.001f)
        scene.close()
    }
}
