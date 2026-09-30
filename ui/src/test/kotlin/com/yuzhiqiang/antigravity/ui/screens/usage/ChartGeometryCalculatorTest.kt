package com.yuzhiqiang.antigravity.ui.screens.usage

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class ChartGeometryCalculatorTest {

    @Test
    fun testVisibleAxisIndicesBoundaryCounts() {
        assertEquals(emptySet(), ChartGeometryCalculator.calculateVisibleAxisIndices(0, 800f))
        assertEquals(setOf(0), ChartGeometryCalculator.calculateVisibleAxisIndices(1, 800f))
        assertEquals(setOf(0, 1), ChartGeometryCalculator.calculateVisibleAxisIndices(2, 800f))
    }

    @Test
    fun testVisibleAxisIndicesShowsAllWhenWidthIsSufficient() {
        val indices = ChartGeometryCalculator.calculateVisibleAxisIndices(
            bucketCount = 5,
            plotWidthDp = 500f,
            minLabelSpacingDp = 70f
        )
        // 5 个点跨度 4，单步 125dp >= 70dp，应全量展示
        assertEquals(setOf(0, 1, 2, 3, 4), indices)
    }

    @Test
    fun testVisibleAxisIndicesAnchorsFirstAndLastWhenDense() {
        val indices = ChartGeometryCalculator.calculateVisibleAxisIndices(
            bucketCount = 30,
            plotWidthDp = 600f,
            minLabelSpacingDp = 76f
        )
        assertTrue(indices.contains(0), "首节点 0 必须保留")
        assertTrue(indices.contains(29), "尾节点 29 必须保留")
        assertTrue(indices.size in 3..9, "采样后点数应在合理视觉范围内")
    }
}
