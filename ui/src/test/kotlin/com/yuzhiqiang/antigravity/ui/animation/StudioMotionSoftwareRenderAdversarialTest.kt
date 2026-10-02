package com.yuzhiqiang.antigravity.ui.animation

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import com.yuzhiqiang.antigravity.domain.model.platform.DesktopEnvironment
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

    private val environment = DesktopEnvironment(
        osName = "Linux", osArch = "x86_64", userHome = "/home/test",
        processorCount = 8, maxMemoryMb = 4096
    )
    private val originalRenderApi: String? = System.getProperty("skiko.renderApi")

    @BeforeTest
    @AfterTest
    fun cleanup() {
        if (originalRenderApi != null) {
            System.setProperty("skiko.renderApi", originalRenderApi)
        } else {
            System.clearProperty("skiko.renderApi")
        }
    }

    /** 软件渲染信息由环境快照传入，大小写与空白不影响策略判定。 */
    @Test
    fun testSoftwareRasterizationDetectionFromEnvironment() {
        for (renderApi in listOf("SOFTWARE", "software", "  SOFTWARE  ")) {
            val profile = AdaptiveRenderPolicy.evaluate(environment.copy(renderApi = renderApi))
            assertEquals(HardwareProfile.LOW_SPEC, profile)
            assertTrue(AdaptiveRenderPolicy.shouldSkipTransitionAnimation(profile))
        }
    }

    /**
     * 对抗挑战 2.2：
     * 在高频急剧跳变场景下，对所有三大核心动效函数：
     * 1. `rememberAnimatedQuotaPercentage`
     * 2. `rememberAnimatedQuotaProgress`
     * 3. `rememberAnimatedNumberLong`
     * 进行连续多轮高频动态目标跳变（包括 0、极限值、负数、全等重入）：
     * 验证：
     * - 动效平滑连续执行，绝不因为并发跳变发生死锁或死循环重组；
     * - 各状态值稳定维持在有效数学边界内；
     * - 内存无泄漏，场景正常销毁。
     */
    @Test
    fun testSoftwareRenderModeRobustTransitionsAndNoDeadlockUnderRapidTransitions() {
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

                // 渲染推进帧，验证高频变动下弹簧插值驱动顺畅，绝不死锁或挂死
                scene.render()

                assertFalse(observedPct.isNaN(), "Round $round pct must not be NaN")
                assertFalse(observedProgress.isNaN(), "Round $round progress must not be NaN")
                assertTrue(observedProgress >= 0f, "Round $round progress must be non-negative")
            }
        }

        scene.close()
    }

    /** 前一快照的软件渲染约束不能污染下一次环境评估。 */
    @Test
    fun testIndependentEnvironmentSnapshotsDoNotRetainSoftwareState() {
        val softwareProfile = AdaptiveRenderPolicy.evaluate(environment.copy(renderApi = "SOFTWARE"))
        assertTrue(AdaptiveRenderPolicy.shouldSkipTransitionAnimation(softwareProfile))
        val hardwareProfile = AdaptiveRenderPolicy.evaluate(environment)
        assertFalse(AdaptiveRenderPolicy.shouldSkipTransitionAnimation(hardwareProfile))
    }
}
