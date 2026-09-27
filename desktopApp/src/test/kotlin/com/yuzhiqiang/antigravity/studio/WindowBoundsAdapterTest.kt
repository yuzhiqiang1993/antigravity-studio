package com.yuzhiqiang.antigravity.studio

import com.yuzhiqiang.antigravity.domain.model.*

import java.awt.Rectangle
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class WindowBoundsAdapterTest {

    private val minWidth = 1160
    private val minHeight = 680

    private fun calculateWindowBounds(
        savedBounds: WindowStateConfig,
        workArea: Rectangle?
    ): Pair<Pair<Int, Int>, Pair<Int?, Int?>> {
        val isDefaultState = savedBounds.x == null && savedBounds.y == null && savedBounds.width == 1280 && savedBounds.height == 820
        val baseTargetW = if (isDefaultState) minWidth else savedBounds.width
        val baseTargetH = if (isDefaultState) minHeight else savedBounds.height

        val baseWidth = baseTargetW.coerceAtLeast(minWidth)
        val initialWidth = if (workArea != null && workArea.width > 0) {
            baseWidth.coerceAtMost(workArea.width).coerceAtLeast(minOf(minWidth, workArea.width))
        } else {
            baseWidth
        }

        val baseHeight = baseTargetH.coerceAtLeast(minHeight)
        val initialHeight = if (workArea != null && workArea.height > 0) {
            baseHeight.coerceAtMost(workArea.height).coerceAtLeast(minOf(minHeight, workArea.height))
        } else {
            baseHeight
        }

        val savedX = savedBounds.x
        val savedY = savedBounds.y
        val (posX, posY) = if (savedX != null && savedY != null) {
            if (workArea != null && workArea.width > 0 && workArea.height > 0) {
                val maxX = (workArea.x + workArea.width - initialWidth).coerceAtLeast(workArea.x)
                val maxY = (workArea.y + workArea.height - initialHeight).coerceAtLeast(workArea.y)
                val clampedX = savedX.coerceIn(workArea.x, maxX)
                val clampedY = savedY.coerceIn(workArea.y, maxY)
                Pair(clampedX, clampedY)
            } else {
                Pair(savedX, savedY)
            }
        } else {
            Pair(null, null)
        }

        return Pair(Pair(initialWidth, initialHeight), Pair(posX, posY))
    }

    @Test
    fun testDefaultStateOnStandard1080pScaledLaptop() {
        // Windows 1080p 150% 缩放下，屏幕虚拟尺寸 1280x720，扣除任务栏 48dp 后工作区为 1280x672
        val workArea = Rectangle(0, 0, 1280, 672)
        val defaultSaved = WindowStateConfig() // 默认 1280x820, x=null, y=null

        val (size, position) = calculateWindowBounds(defaultSaved, workArea)
        val (w, h) = size
        val (x, y) = position

        assertEquals(1160, w, "初始宽度应自适应为 1160dp 留出侧边距")
        assertEquals(672, h, "初始高度应自适应屏幕工作区高度 672dp，避免任务栏物理遮挡")
        assertEquals(null, x, "未记忆坐标时居中对齐")
        assertEquals(null, y, "未记忆坐标时居中对齐")
    }

    @Test
    fun testUnpluggedExternalMonitorCoordinatesClamping() {
        // 用户之前在外接 4K 显示器将窗口拖拽至 (1600, 800)，拔掉外接屏幕后仅剩笔记本 1280x672 屏幕
        val workArea = Rectangle(0, 0, 1280, 672)
        val savedBounds = WindowStateConfig(
            width = 1440,
            height = 900,
            x = 1600,
            y = 800,
            isMaximized = false
        )

        val (size, position) = calculateWindowBounds(savedBounds, workArea)
        val (w, h) = size
        val (x, y) = position

        assertEquals(1280, w, "窗口宽度限制在笔记本工作区 1280")
        assertEquals(672, h, "窗口高度限制在笔记本工作区 672")
        // 坐标必须被完整限制在工作区内，不能产生负数或超出工作区
        assertEquals(0, x, "水平坐标应完全贴合工作区左边界")
        assertEquals(0, y, "垂直坐标应完全贴合工作区顶边界")
        assertTrue(x!! + w <= workArea.x + workArea.width, "窗口右侧完全在工作区内")
        assertTrue(y!! + h <= workArea.y + workArea.height, "窗口底部完全在工作区内")
    }

    @Test
    fun testPreservesUserPreferenceWhenInsideBounds() {
        // 用户正常保存的 1300x750 窗口与屏幕坐标，在 1920x1080 屏幕上完整保留
        val workArea = Rectangle(0, 0, 1920, 1040)
        val savedBounds = WindowStateConfig(
            width = 1300,
            height = 750,
            x = 200,
            y = 150,
            isMaximized = false
        )

        val (size, position) = calculateWindowBounds(savedBounds, workArea)
        val (w, h) = size
        val (x, y) = position

        assertEquals(1300, w)
        assertEquals(750, h)
        assertEquals(200, x)
        assertEquals(150, y)
    }
}
