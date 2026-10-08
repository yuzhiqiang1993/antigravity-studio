package com.yuzhiqiang.antigravity.ui.animation

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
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
        assertEquals(5600, AppTokens.Motion.servingBorderCycle)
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
    fun testMarqueeSpeedTokenMatchesDesignTokens() {
        assertEquals(200.dp, AppTokens.Motion.servingBorderSpeed)
    }
}
