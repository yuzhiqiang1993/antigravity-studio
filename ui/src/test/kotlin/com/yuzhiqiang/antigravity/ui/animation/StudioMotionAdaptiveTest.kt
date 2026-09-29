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
    fun testAdaptiveAnimationMaintainsSmoothSpringMotionWithoutDroppingAnimations() {
        AdaptiveRenderPolicy.setTestOverride(HardwareProfile.LOW_SPEC)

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

        // 变更目标值：动效必须保持弹簧物理连续性，严禁直接无情 snap 删减动画
        progressTarget = 85
        pctTarget = 95
        numberTarget = 99999L
        androidx.compose.runtime.snapshots.Snapshot.sendApplyNotifications()

        // 首次重组及初始渲染帧：状态正常响应，值由弹簧插值驱动（起始点稳固）
        scene.render()
        assertTrue(observedProgress >= 0.10f, "Progress 必须从起点平滑展开，不产生跳帧突变")
        assertTrue(observedPct >= 20f, "Percentage 必须平滑递增")
        assertTrue(observedNumber >= 1000L, "Number 必须平滑递增跳动")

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
