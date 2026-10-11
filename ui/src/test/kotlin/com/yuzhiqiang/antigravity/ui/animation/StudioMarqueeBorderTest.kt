package com.yuzhiqiang.antigravity.ui.animation

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.components.toUiModel
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull

@OptIn(ExperimentalComposeUiApi::class)
class StudioMarqueeBorderTest {

    @Test
    fun testClockwisePathDirectionAndHeadPositionValid() {
        // 构造卡片圆角矩形路径，验证顺时针轨迹及头部端点获取正确
        val cwPath = androidx.compose.ui.graphics.Path().apply {
            val left = 0f
            val top = 0f
            val right = 100f
            val bottom = 100f
            val r = 10f
            moveTo(left + r, top)
            lineTo(right - r, top)
            arcTo(androidx.compose.ui.geometry.Rect(right - 2 * r, top, right, top + 2 * r), -90f, 90f, false)
            lineTo(right, bottom - r)
            arcTo(androidx.compose.ui.geometry.Rect(right - 2 * r, bottom - 2 * r, right, bottom), 0f, 90f, false)
            lineTo(left + r, bottom)
            arcTo(androidx.compose.ui.geometry.Rect(left, bottom - 2 * r, left + 2 * r, bottom), 90f, 90f, false)
            lineTo(left, top + r)
            arcTo(androidx.compose.ui.geometry.Rect(left, top, left + 2 * r, top + 2 * r), 180f, 90f, false)
            close()
        }
        val cwMeasure = androidx.compose.ui.graphics.PathMeasure().apply { setPath(cwPath, true) }
        val totalLength = cwMeasure.length
        kotlin.test.assertTrue(totalLength > 0f)

        // 验证沿路径前进步长时，顶边严格向右（x 递增，y 在顶边 0 处）
        val p1 = cwMeasure.getPosition(5f)
        val p2 = cwMeasure.getPosition(15f)
        kotlin.test.assertNotEquals(androidx.compose.ui.geometry.Offset.Unspecified, p1)
        kotlin.test.assertNotEquals(androidx.compose.ui.geometry.Offset.Unspecified, p2)
        kotlin.test.assertEquals(0f, p1.y, 0.01f)
        kotlin.test.assertEquals(0f, p2.y, 0.01f)
        kotlin.test.assertTrue(p2.x > p1.x, "顺时针巡航中，顶边必须从左向右移动")
    }

    @Test
    fun testStudioMarqueeBorderRendersEnabledAndDisabled() {
        val scene = ImageComposeScene(width = 200, height = 100) {
            Box(
                modifier = Modifier
                    .size(200.dp, 100.dp)
                    .studioMarqueeBorder(
                        enabled = true,
                        cornerRadius = 12.dp,
                        strokeWidth = 3.6.dp,
                        primaryColor = Color.Blue,
                        accentColor = Color.Cyan
                    )
            )
        }

        // 验证初始帧渲染正常无异常
        val image = scene.render()
        assertNotNull(image)
        scene.close()

        val disabledScene = ImageComposeScene(width = 200, height = 100) {
            Box(
                modifier = Modifier
                    .size(200.dp, 100.dp)
                    .studioMarqueeBorder(
                        enabled = false,
                        cornerRadius = 12.dp
                    )
            )
        }
        val disabledImage = disabledScene.render()
        assertNotNull(disabledImage)
        disabledScene.close()
    }

    @Test
    fun testStudioMarqueeBorderReducedMotionFallback() {
        val staticMotion = StudioMotionPolicy(
            reduceMotion = true
        )

        // 默认 fallbackBorderOnReducedMotion = false 时直接透传 Modifier，不产生冲突双边框
        val noFallbackScene = ImageComposeScene(width = 200, height = 100) {
            CompositionLocalProvider(LocalStudioMotion provides staticMotion) {
                Box(
                    modifier = Modifier
                        .size(200.dp, 100.dp)
                        .studioMarqueeBorder(
                            enabled = true,
                            cornerRadius = 12.dp,
                            primaryColor = Color.Magenta,
                            fallbackBorderOnReducedMotion = false
                        )
                )
            }
        }
        val noFallbackImage = noFallbackScene.render()
        assertNotNull(noFallbackImage)
        noFallbackScene.close()

        // 显式指定 fallbackBorderOnReducedMotion = true 时绘制静态兜底边框
        val fallbackScene = ImageComposeScene(width = 200, height = 100) {
            CompositionLocalProvider(LocalStudioMotion provides staticMotion) {
                Box(
                    modifier = Modifier
                        .size(200.dp, 100.dp)
                        .studioMarqueeBorder(
                            enabled = true,
                            cornerRadius = 12.dp,
                            primaryColor = Color.Magenta,
                            fallbackBorderOnReducedMotion = true
                        )
                )
            }
        }
        val fallbackImage = fallbackScene.render()
        assertNotNull(fallbackImage)
        fallbackScene.close()
    }

    @Test
    fun testMarqueeBorderCycleMatchesServingBorderCycle() {
        assertEquals(4500, AppTokens.Motion.servingBorderCycle)
        assertEquals(AppTokens.Motion.servingBorderCycle, AppTokens.Motion.servingBorderBaseCycle)
        assertEquals(AppTokens.Motion.servingBorderCycle, AppTokens.Motion.servingBorderBaseDuration)
        assertEquals(960.dp, AppTokens.Motion.servingBorderBasePerimeter)
    }

    @Test
    fun testDampedMarqueeDurationAndSpeedFormulas() {
        val baseL = 960f
        val baseT = 4.5f

        // 1. 标准卡片（L = 960dp）：周期正好为 4.5s
        val stdDuration = calculateDampedMarqueeDurationSeconds(perimeter = 960f, basePerimeter = baseL, baseDurationSeconds = baseT)
        val stdSpeed = calculateDampedMarqueeSpeed(perimeter = 960f, basePerimeter = baseL, baseDurationSeconds = baseT)
        assertEquals(4.5f, stdDuration, 0.001f)
        assertEquals(960f / 4.5f, stdSpeed, 0.01f)
        assertEquals(960f, stdDuration * stdSpeed, 0.05f)

        // 2. 大卡片（L = 1120dp）：周期约 4.86s（~4.8s），速度约 230.4dp/s
        val largeDuration = calculateDampedMarqueeDurationSeconds(perimeter = 1120f, basePerimeter = baseL, baseDurationSeconds = baseT)
        val largeSpeed = calculateDampedMarqueeSpeed(perimeter = 1120f, basePerimeter = baseL, baseDurationSeconds = baseT)
        kotlin.test.assertTrue(largeDuration in 4.80f..4.90f, "大卡片周期约 4.8s: $largeDuration")
        kotlin.test.assertTrue(largeSpeed in 228f..232f, "大卡片速度约 230dp/s: $largeSpeed")
        assertEquals(1120f, largeDuration * largeSpeed, 0.05f)

        // 3. 小卡片（L = 720dp）：周期约 3.90s（~3.9s），平抑转弯急促感，速度约 184.8dp/s
        val smallDuration = calculateDampedMarqueeDurationSeconds(perimeter = 720f, basePerimeter = baseL, baseDurationSeconds = baseT)
        val smallSpeed = calculateDampedMarqueeSpeed(perimeter = 720f, basePerimeter = baseL, baseDurationSeconds = baseT)
        kotlin.test.assertTrue(smallDuration in 3.85f..3.95f, "小卡片周期约 3.9s: $smallDuration")
        kotlin.test.assertTrue(smallSpeed in 183f..187f, "小卡片速度约 185dp/s: $smallSpeed")
        assertEquals(720f, smallDuration * smallSpeed, 0.05f)

        // 4. 边界异常输入：周长、基准或耗时 <= 0、NaN、Infinite 时安全兜底返回 0f
        assertEquals(0f, calculateDampedMarqueeDurationSeconds(0f, baseL, baseT))
        assertEquals(0f, calculateDampedMarqueeDurationSeconds(-100f, baseL, baseT))
        assertEquals(0f, calculateDampedMarqueeDurationSeconds(Float.NaN, baseL, baseT))
        assertEquals(0f, calculateDampedMarqueeDurationSeconds(100f, Float.NaN, baseT))
        assertEquals(0f, calculateDampedMarqueeDurationSeconds(100f, baseL, Float.NaN))
        assertEquals(0f, calculateDampedMarqueeDurationSeconds(Float.POSITIVE_INFINITY, baseL, baseT))
        assertEquals(0f, calculateDampedMarqueeSpeed(0f, baseL, baseT))
        assertEquals(0f, calculateDampedMarqueeSpeed(100f, 0f, baseT))
        assertEquals(0f, calculateDampedMarqueeSpeed(Float.NaN, baseL, baseT))
        assertEquals(0f, calculateDampedMarqueeSpeed(100f, Float.NaN, baseT))
        assertEquals(0f, calculateDampedMarqueeSpeed(100f, baseL, Float.POSITIVE_INFINITY))
    }

    @Test
    fun testConvergedCometBeamLength() {
        val density = 1f

        // 1. 标准卡片（960dp）：黄金比例 24%，弧长 230.4dp
        val stdBeam = calculateMarqueeBeamLength(totalLength = 960f, density = density)
        assertEquals(230.4f, stdBeam, 0.1f)
        assertEquals(0.24f, stdBeam / 960f, 0.005f)

        // 2. 大卡片（1120dp）：收敛至 240dp 黄金弧长上限，占比约 21.4%
        val largeBeam = calculateMarqueeBeamLength(totalLength = 1120f, density = density)
        assertEquals(240f, largeBeam, 0.1f)
        kotlin.test.assertTrue(largeBeam / 1120f in 0.21f..0.22f, "大卡片流光占比收敛至约 21.4%: ${largeBeam / 1120f}")

        // 3. 小卡片（720dp）：收敛至 180dp 黄金弧长下限，占比 25.0%
        val smallBeam = calculateMarqueeBeamLength(totalLength = 720f, density = density)
        assertEquals(180f, smallBeam, 0.1f)
        assertEquals(0.25f, smallBeam / 720f, 0.005f)

        // 4. 超大容器（3000dp）：严格封顶于 240dp 黄金弧长上限，不随尺寸暴涨（杜绝 450dp 长蛇）
        val ultraLargeBeam = calculateMarqueeBeamLength(totalLength = 3000f, density = density)
        assertEquals(240f, ultraLargeBeam, 0.1f)

        // 5. 超小容器（400dp / 100dp）：收敛至不超过周长 25%，防止过度吞噬界面空间
        val smallCardBeam = calculateMarqueeBeamLength(totalLength = 400f, density = density)
        assertEquals(100f, smallCardBeam, 0.1f)
        assertEquals(0.25f, smallCardBeam / 400f, 0.005f)

        val tinyBeam = calculateMarqueeBeamLength(totalLength = 100f, density = density)
        assertEquals(25f, tinyBeam, 0.1f)

        // 6. 自定义比例与屏幕密度缩放
        val customBeam = calculateMarqueeBeamLength(totalLength = 1000f, density = density, customRatio = 0.20f)
        assertEquals(200f, customBeam, 0.1f)

        val retinaBeam = calculateMarqueeBeamLength(totalLength = 1920f, density = 2f)
        assertEquals(460.8f, retinaBeam, 0.1f) // 460.8px / 2 = 230.4dp

        // 7. 边界异常输入测试（零、负数、NaN、Infinity、无效密度兜底）
        assertEquals(0f, calculateMarqueeBeamLength(0f, density))
        assertEquals(0f, calculateMarqueeBeamLength(-50f, density))
        assertEquals(0f, calculateMarqueeBeamLength(Float.NaN, density))
        assertEquals(0f, calculateMarqueeBeamLength(Float.POSITIVE_INFINITY, density))
        assertEquals(0f, calculateMarqueeBeamLength(1000f, density, Float.NaN))

        // 无效密度（<= 0 或 NaN）安全兜底为 1f，保证不崩溃
        assertEquals(230.4f, calculateMarqueeBeamLength(960f, 0f), 0.1f)
        assertEquals(230.4f, calculateMarqueeBeamLength(960f, -1.5f), 0.1f)
        assertEquals(230.4f, calculateMarqueeBeamLength(960f, Float.NaN), 0.1f)
    }

    @Test
    fun testMarqueeBorderSpeedDrivenRendersAcrossDifferentSizes() {
        val largeScene = ImageComposeScene(width = 400, height = 300) {
            Box(
                modifier = Modifier
                    .size(400.dp, 300.dp)
                    .studioMarqueeBorder(
                        enabled = true,
                        speed = AppTokens.Motion.servingBorderSpeed
                    )
            )
        }
        assertNotNull(largeScene.render())
        largeScene.close()

        val smallScene = ImageComposeScene(width = 150, height = 60) {
            Box(
                modifier = Modifier
                    .size(150.dp, 60.dp)
                    .studioMarqueeBorder(
                        enabled = true,
                        speed = AppTokens.Motion.servingBorderSpeed
                    )
            )
        }
        assertNotNull(smallScene.render())
        smallScene.close()
    }

    @Test
    fun testAdaptiveDampedMarqueeBorderRendersAcrossDifferentSizes() {
        // 测试默认方案二（感知频率阻尼平衡法 + 黄金弧长收敛）在大、中、小卡片下均能正常绘制
        val sizes = listOf(
            400.dp to 300.dp, // 大卡片
            300.dp to 180.dp, // 标准卡片
            160.dp to 68.dp   // 小卡片
        )

        for ((w, h) in sizes) {
            val scene = ImageComposeScene(width = w.value.toInt(), height = h.value.toInt()) {
                Box(
                    modifier = Modifier
                        .size(w, h)
                        .studioMarqueeBorder(
                            enabled = true
                        )
                )
            }
            assertNotNull(scene.render())
            scene.close()
        }
    }

    @Test
    fun testMarqueeBorderWithDurationMillisOverload() {
        val scene = ImageComposeScene(width = 240, height = 120) {
            Box(
                modifier = Modifier
                    .size(240.dp, 120.dp)
                    .studioMarqueeBorder(
                        enabled = true,
                        durationMillis = 4000
                    )
            )
        }
        assertNotNull(scene.render())
        scene.close()
    }

    @Test
    fun testMarqueeSpeedTokenMatchesDesignTokens() {
        assertEquals(200.dp, AppTokens.Motion.servingBorderSpeed)
    }

    @Test
    fun testDualCometCruiseModeRendersBothComets() {
        val scene = ImageComposeScene(width = 300, height = 150) {
            Box(
                modifier = Modifier
                    .size(300.dp, 150.dp)
                    .studioMarqueeBorder(
                        enabled = true,
                        primaryColor = Color(0xFF60A5FA),
                        sparkleColor = Color(0xFF60A5FA),
                        dualComet = true,
                        secondaryPrimaryColor = Color(0xFFFBBF24),
                        secondaryAccentColor = Color(0xFFD97706),
                        secondarySparkleColor = Color(0xFFFBBF24)
                    )
            )
        }
        val image = scene.render()
        assertNotNull(image)
        scene.close()
    }

    @Test
    fun testDualCometHeadSeparationCalculation() {
        val totalLength = 1000f
        val head1 = 120f
        val head2 = ((head1 + totalLength * 0.5f) % totalLength + totalLength) % totalLength
        assertEquals(620f, head2)
        // 验证两者沿周长距离恒等于半圈周长 (180° / 500f)
        val distanceAlongPath = kotlin.math.abs(head2 - head1)
        assertEquals(500f, distanceAlongPath)

        // 验证越过边界时的环形周期一致性
        val headWrap = 950f
        val headWrap2 = ((headWrap + totalLength * 0.5f) % totalLength + totalLength) % totalLength
        assertEquals(450f, headWrap2)
        val wrapDistance = (headWrap2 - headWrap + totalLength) % totalLength
        assertEquals(500f, wrapDistance)
    }

    @Test
    fun testDualCometWithDurationMillisOverload() {
        val scene = ImageComposeScene(width = 240, height = 120) {
            Box(
                modifier = Modifier
                    .size(240.dp, 120.dp)
                    .studioMarqueeBorder(
                        enabled = true,
                        sparkleColor = Color(0xFF60A5FA),
                        dualComet = true,
                        secondarySparkleColor = Color(0xFFFBBF24),
                        durationMillis = 3500
                    )
            )
        }
        val image = scene.render()
        assertNotNull(image)
        scene.close()
    }

    @Test
    fun testSparkleColorCometRenders() {
        val scene = ImageComposeScene(width = 200, height = 100) {
            Box(
                modifier = Modifier
                    .size(200.dp, 100.dp)
                    .studioMarqueeBorder(
                        enabled = true,
                        primaryColor = Color(0xFF60A5FA),
                        sparkleColor = Color(0xFF93C5FD)
                    )
            )
        }
        val image = scene.render()
        assertNotNull(image)
        scene.close()
    }

    @Test
    fun testAccountCardMarqueeRendersAndAnimatesAcrossHover() {
        val account = com.yuzhiqiang.antigravity.domain.model.account.AccountInfo(
            "hover",
            com.yuzhiqiang.antigravity.domain.model.account.AccountProfile("hover@example.invalid"),
            com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens("", "", System.currentTimeMillis() / 1000 + 3600)
        )
        for (theme in listOf("light", "dark")) {
            var bounds = androidx.compose.ui.geometry.Rect.Zero
            val activeState = androidx.compose.runtime.mutableStateOf(false)
            val scene = ImageComposeScene(440, 460) {
                CompositionLocalProvider(
                    com.yuzhiqiang.antigravity.ui.i18n.LocalStrings provides com.yuzhiqiang.antigravity.i18n.StringsEn,
                    com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform provides com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform()
                ) {
                    com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme(themeMode = theme) {
                        com.yuzhiqiang.antigravity.ui.components.StudioAccountCard(
                            account = account.toUiModel(),
                            quotaSnapshot = null,
                            state = com.yuzhiqiang.antigravity.ui.components.AccountCardState(isActivelyServing = activeState.value),
                            actions = com.yuzhiqiang.antigravity.ui.components.AccountCardActions({}, {}, {}, {}),
                            modifier = Modifier.padding(16.dp)
                                .onGloballyPositioned { bounds = it.boundsInRoot() }
                        )
                    }
                }
            }
            try {
                var timeMs = 0L
                fun capture(targetMs: Long): java.awt.image.BufferedImage {
                    while (timeMs < targetMs) {
                        scene.render(timeMs * 1_000_000).close()
                        timeMs += 16
                    }
                    val bytes = scene.render(timeMs * 1_000_000).use { requireNotNull(it.encodeToData()).bytes }
                    return javax.imageio.ImageIO.read(java.io.ByteArrayInputStream(bytes))
                }

                fun countBorderChanges(first: java.awt.image.BufferedImage, second: java.awt.image.BufferedImage): Pair<Int, Int> {
                    var totalChanged = 0
                    var outerGlowChanged = 0
                    val left = bounds.left.toInt()
                    val right = bounds.right.toInt() - 1
                    val top = bounds.top.toInt()
                    val bottom = bounds.bottom.toInt() - 1
                    for (y in (top - 3).coerceAtLeast(0)..(bottom + 3).coerceAtMost(first.height - 1)) {
                        for (x in (left - 3).coerceAtLeast(0)..(right + 3).coerceAtMost(first.width - 1)) {
                            if (x > left + 4 && x < right - 4 && y > top + 4 && y < bottom - 4) continue
                            val a = first.getRGB(x, y)
                            val b = second.getRGB(x, y)
                            val diff = (0..2).sumOf { ch -> kotlin.math.abs((a shr (ch * 8) and 255) - (b shr (ch * 8) and 255)) }
                            if (diff > 90) {
                                totalChanged++
                            }
                            if ((x < left || x > right || y < top || y > bottom) && diff > 15) {
                                outerGlowChanged++
                            }
                        }
                    }
                    return totalChanged to outerGlowChanged
                }

                // 1. 初始空闲态：无流动像素
                val idle1 = capture(200)
                val idle2 = capture(600)
                assertEquals(0, countBorderChanges(idle1, idle2).first, "$theme idle should not animate")

                // 2. 动态切换为活跃态（鼠标全程未移入）：跑马灯必须立即显现并流动，且外发光未被裁剪
                activeState.value = true
                val activated1 = capture(1000)
                val activated2 = capture(1400)
                val (activatedChanged, outerGlow) = countBorderChanges(activated1, activated2)
                kotlin.test.assertTrue(activatedChanged > 20, "$theme activated without hover: moving border pixels=$activatedChanged")
                kotlin.test.assertTrue(outerGlow > 0, "$theme outer glow must not be clipped: outerGlow=$outerGlow")

                // 3. 鼠标移入悬停：持续流动
                scene.sendPointerEvent(androidx.compose.ui.input.pointer.PointerEventType.Move, androidx.compose.ui.geometry.Offset(80f, 60f))
                val hovered = capture(2000)
                val hoveredNext = capture(2400)
                val (hoveredChanged, _) = countBorderChanges(hovered, hoveredNext)
                kotlin.test.assertTrue(hoveredChanged > 20, "$theme hovered: moving border pixels=$hoveredChanged")

                // 4. 鼠标移出：持续流动，绝不丢失
                scene.sendPointerEvent(androidx.compose.ui.input.pointer.PointerEventType.Move, androidx.compose.ui.geometry.Offset(435f, 455f))
                val after = capture(3000)
                val afterNext = capture(3400)
                val (afterChanged, _) = countBorderChanges(after, afterNext)
                kotlin.test.assertTrue(afterChanged > 20, "$theme after hover exit: moving border pixels=$afterChanged")
            } finally {
                scene.close()
            }
        }
    }
}
