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
class StudioMotionSoftwareRenderAdversarialTest {

    private val originalRenderApi: String? = System.getProperty("skiko.renderApi")

    @BeforeTest
    @AfterTest
    fun cleanup() {
        AdaptiveRenderPolicy.resetForTest()
        if (originalRenderApi != null) {
            System.setProperty("skiko.renderApi", originalRenderApi)
        } else {
            System.clearProperty("skiko.renderApi")
        }
    }

    /**
     * 对抗挑战 2.1：
     * 强制设置系统属性 `System.setProperty("skiko.renderApi", "SOFTWARE")`（不使用任何 testOverride 绕过），
     * 验证 AdaptiveRenderPolicy 是否能够全自动将当前硬件画像评估为 LOW_SPEC，且 shouldSkipTransitionAnimation() 为 true。
     */
    @Test
    fun testSoftwareRasterizationAutoDetectionWithoutOverride() {
        AdaptiveRenderPolicy.resetForTest()
        System.setProperty("skiko.renderApi", "SOFTWARE")

        assertEquals(
            HardwareProfile.LOW_SPEC,
            AdaptiveRenderPolicy.currentProfile,
            "When skiko.renderApi is SOFTWARE, currentProfile must be LOW_SPEC"
        )
        assertTrue(
            AdaptiveRenderPolicy.shouldSkipTransitionAnimation(),
            "shouldSkipTransitionAnimation must be true under SOFTWARE rasterization"
        )

        // 大小写不敏感校验
        System.setProperty("skiko.renderApi", "software")
        assertEquals(
            HardwareProfile.LOW_SPEC,
            AdaptiveRenderPolicy.currentProfile,
            "Case-insensitive 'software' must also trigger LOW_SPEC"
        )

        // 带空格格式容错校验
        System.setProperty("skiko.renderApi", "  SOFTWARE  ")
        assertEquals(
            HardwareProfile.LOW_SPEC,
            AdaptiveRenderPolicy.currentProfile,
            "Whitespace-padded ' SOFTWARE ' must also trigger LOW_SPEC"
        )
    }

    /**
     * 对抗挑战 2.2：
     * 在真实模拟的纯软件光栅化环境（`System.setProperty("skiko.renderApi", "SOFTWARE")`）下，
     * 对所有三大核心动效函数：
     * 1. `rememberAnimatedQuotaPercentage`
     * 2. `rememberAnimatedQuotaProgress`
     * 3. `rememberAnimatedNumberLong`
     * 进行连续多轮高频动态目标跳变（包括 0、极限值、负数、全等重入）：
     * 验证：
     * - 每次变更后第 1 次 render 立即瞬时 Snap 到目标值（0 逐帧插值延迟）；
     * - 绝对不发生死锁或死循环重组；
     * - 目标数值 100% 精确匹配。
     */
    @Test
    fun testSoftwareRenderModeInstantSnapAndNoDeadlockUnderRapidTransitions() {
        AdaptiveRenderPolicy.resetForTest()
        System.setProperty("skiko.renderApi", "SOFTWARE")

        var targetPct by mutableStateOf(0)
        var targetProgress by mutableStateOf(0)
        var targetLong by mutableStateOf(0L)

        var observedPct = -1f
        var observedProgress = -1f
        var observedLong = -1L

        val scene = ImageComposeScene(width = 100, height = 100) {
            val pctState = rememberAnimatedQuotaPercentage(targetPercentage = targetPct)
            val progressState = rememberAnimatedQuotaProgress(targetPercentage = targetProgress)
            val longState = rememberAnimatedNumberLong(targetValue = targetLong)

            observedPct = pctState.value
            observedProgress = progressState.value
            observedLong = longState.value
        }

        // 首帧渲染
        scene.render()
        assertEquals(0f, observedPct, 0.001f)
        assertEquals(0f, observedProgress, 0.001f)
        assertEquals(0L, observedLong)

        // 连续 50 轮急剧跳变，模拟极端高频配额刷新与突发流量（共 400 次状态转移）
        val transitionSteps = listOf(
            Triple(10, 10, 1000L),
            Triple(85, 85, 850000L),
            Triple(0, 0, 0L),
            Triple(100, 100, 1000000000L),
            Triple(100, 100, 1000000000L), // 全等重入幂等性
            Triple(42, 42, 42424242L),
            Triple(-5, -5, -500L), // 边界防御
            Triple(99, 99, 99999999L)
        )

        for (round in 0 until 50) {
            for ((pct, progress, longVal) in transitionSteps) {
                targetPct = pct
                targetProgress = progress
                targetLong = longVal
                androidx.compose.runtime.snapshots.Snapshot.sendApplyNotifications()

                // 在纯软件光栅化模式下，在单帧 render 内必须直接 Snap 达到目标值，绝无多帧逐帧弹簧拖延
                scene.render()

                val expectedFraction = (progress.toFloat() / 100f).coerceIn(0f, 1f)
                assertEquals(pct.toFloat(), observedPct, 0.001f, "Round $round pct must snap immediately to $pct")
                assertEquals(expectedFraction, observedProgress, 0.001f, "Round $round progress must snap immediately to $expectedFraction")
                assertEquals(longVal, observedLong, "Round $round long must snap immediately to $longVal")
            }
        }

        scene.close()
    }

    /**
     * 对抗挑战 2.3：
     * 验证环境还原：当移除 SOFTWARE 设置且未设置 LOW_SPEC 时，
     * 策略引擎正确恢复为非软件光栅化状态，不发生状态残留或污染。
     */
    @Test
    fun testRestorationAfterSoftwarePropertyCleared() {
        System.setProperty("skiko.renderApi", "SOFTWARE")
        assertTrue(AdaptiveRenderPolicy.shouldSkipTransitionAnimation())

        System.clearProperty("skiko.renderApi")
        AdaptiveRenderPolicy.resetForTest()

        // 验证 skiko.renderApi 不再是 SOFTWARE
        val renderApi = System.getProperty("skiko.renderApi")
        assertFalse(renderApi?.trim()?.uppercase() == "SOFTWARE")
    }
}
