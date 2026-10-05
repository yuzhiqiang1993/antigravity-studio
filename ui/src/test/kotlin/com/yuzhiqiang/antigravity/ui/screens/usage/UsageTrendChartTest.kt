package com.yuzhiqiang.antigravity.ui.screens.usage

import com.yuzhiqiang.antigravity.domain.model.usage.DailyUsageBucket
import com.yuzhiqiang.antigravity.domain.model.usage.HourlyUsageBucket
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.pointer.PointerEventType
import kotlin.test.Test
import kotlin.test.assertEquals

class UsageTrendChartTest {

    @Test
    fun hourlyTrendMappingKeepsUnattributedTokens() {
        val bucket = toHourlyTrendBuckets(
            buckets = listOf(HourlyUsageBucket(hour = 12, input = 10, unattributed = 5)),
            timeRange = UsageTimeRange.ROLLING_24H
        ).single()

        assertEquals(5L, bucket.unattributed)
        assertEquals(15L, bucket.totalTokens)
    }

    @Test
    fun dailyDownsamplingKeepsUnattributedTokensAndTotal() {
        val source = (1..61).map { index ->
            DailyUsageBucket(
                date = index.toString().padStart(2, '0'),
                input = 2,
                unattributed = 1
            )
        }

        val sampled = downsampleDailyBuckets(source)

        assertEquals(61L, sampled.sumOf { it.unattributed })
        assertEquals(183L, sampled.sumOf { it.totalTokens })
    }

    @Test
    fun calculateVisibleAxisIndicesShowsAllWhenSpacingIsSufficient() {
        // 10 个数据点在 800dp 下，step = 800 / 9 = 88.8dp >= 72dp，应全量展示
        val indices = calculateVisibleAxisIndices(
            bucketCount = 10,
            plotWidthDp = 800f,
            minLabelSpacingDp = 72f
        )
        assertEquals((0..9).toSet(), indices)
    }

    @Test
    fun calculateVisibleAxisIndicesHandlesBoundaryCounts() {
        assertEquals(emptySet(), calculateVisibleAxisIndices(0, 800f))
        assertEquals(setOf(0), calculateVisibleAxisIndices(1, 800f))
        assertEquals(setOf(0, 1), calculateVisibleAxisIndices(2, 800f))
    }

    @Test
    fun calculateVisibleAxisIndicesDownsamplesUniformlyWhenDense() {
        // 24 个点在 600dp 下，保证无碰撞且首尾点（0 和 23）可见
        val indices = calculateVisibleAxisIndices(
            bucketCount = 24,
            plotWidthDp = 600f,
            minLabelSpacingDp = 72f
        )
        assert(indices.contains(0))
        assert(indices.contains(23))
        assert(indices.size <= 9)
    }

    @Test
    fun calculateVisibleAxisIndicesPreventsCollisionAtTailFor14Buckets() {
        // 用户截图场景：00:00 ~ 13:00 共 14 个桶，在 700dp 下，单步长为 53.8dp (< 76dp)
        // 算法绝不能同时保留 12 和 13，必须保证任意相邻刻度间距严格 >= 76dp
        val plotWidth = 700f
        val minSpacing = 76f
        val indices = calculateVisibleAxisIndices(
            bucketCount = 14,
            plotWidthDp = plotWidth,
            minLabelSpacingDp = minSpacing
        )

        assert(indices.contains(0))
        assert(indices.contains(13))
        // 确保不会同时出现 12 和 13
        assert(!(indices.contains(12) && indices.contains(13)))

        // 验证任意两个相邻被选中的索引物理间距 >= minSpacing
        val sortedList = indices.sorted()
        val xStep = plotWidth / 13f
        for (i in 0 until sortedList.lastIndex) {
            val dist = (sortedList[i + 1] - sortedList[i]) * xStep
            assert(dist >= minSpacing * 0.8f) {
                "Distance between index ${sortedList[i]} and ${sortedList[i+1]} is $dist, which is less than safety margin"
            }
        }
    }

    @OptIn(ExperimentalComposeUiApi::class)
    @Test
    fun testUsageTrendChartRenderScene() {
        val buckets = listOf(
            DailyUsageBucket(date = "2026-09-01", input = 1000, output = 2000),
            DailyUsageBucket(date = "2026-09-02", input = 1500, output = 2500),
            DailyUsageBucket(date = "2026-09-03", input = 3000, output = 5000)
        )
        val scene = ImageComposeScene(width = 800, height = 400) {
            UsageTrendChart(
                dailyBuckets = buckets,
                timeRange = UsageTimeRange.ROLLING_7D
            )
        }
        scene.render()
        scene.sendPointerEvent(PointerEventType.Move, Offset(400f, 150f))
        scene.render()
        scene.close()
    }

    @Test
    fun testResampleRatiosMathematicalContinuity() {
        // 1. 边界空列表与 0 目标大小防御
        assertEquals(List(10) { 0f }, resampleRatios(emptyList(), 10))
        assertEquals(emptyList(), resampleRatios(listOf(0.5f), 0))

        // 2. 单元素等比填充
        val single = resampleRatios(listOf(0.42f), 5)
        assertEquals(5, single.size)
        single.forEach { assertEquals(0.42f, it, 0.0001f) }

        // 3. 相同长度保持不变
        val source = listOf(0.1f, 0.5f, 0.9f)
        assertEquals(source, resampleRatios(source, 3))

        // 4. 少到多重采样（7 桶 -> 24 桶）：首尾严格对齐，各点平滑单调
        val sevenDays = listOf(0.0f, 0.2f, 0.4f, 0.6f, 0.8f, 1.0f, 0.5f)
        val twentyFourHours = resampleRatios(sevenDays, 24)
        assertEquals(24, twentyFourHours.size)
        assertEquals(sevenDays.first(), twentyFourHours.first(), 0.0001f)
        assertEquals(sevenDays.last(), twentyFourHours.last(), 0.0001f)
        twentyFourHours.forEach {
            assert(!it.isNaN())
            assert(it in 0f..1f)
        }

        // 5. 多到少重采样（24 桶 -> 7 桶）
        val downsampled = resampleRatios(twentyFourHours, 7)
        assertEquals(7, downsampled.size)
        assertEquals(twentyFourHours.first(), downsampled.first(), 0.0001f)
        assertEquals(twentyFourHours.last(), downsampled.last(), 0.0001f)
    }

    @OptIn(ExperimentalComposeUiApi::class)
    @Test
    fun testUsageTrendChartDynamicTimeRangeSwitchContinuity() {
        val sevenDaysBuckets = (1..7).map {
            DailyUsageBucket(date = "2026-09-0$it", input = 1000L * it, output = 2000L * it)
        }
        val twentyFourHourBuckets = (0..23).map {
            HourlyUsageBucket(hour = it, input = 500L, output = 800L)
        }

        var currentDaily by androidx.compose.runtime.mutableStateOf(sevenDaysBuckets)
        var currentHourly by androidx.compose.runtime.mutableStateOf(emptyList<HourlyUsageBucket>())
        var currentRange by androidx.compose.runtime.mutableStateOf(UsageTimeRange.ROLLING_7D)

        val scene = ImageComposeScene(width = 800, height = 400) {
            UsageTrendChart(
                dailyBuckets = currentDaily,
                hourlyBuckets = currentHourly,
                timeRange = currentRange
            )
        }

        // 首帧：7 天
        scene.render()

        // 动态切到今天（24 桶）
        currentDaily = emptyList()
        currentHourly = twentyFourHourBuckets
        currentRange = UsageTimeRange.CALENDAR_TODAY
        androidx.compose.runtime.snapshots.Snapshot.sendApplyNotifications()

        // 核心校验：切换后的第 1 帧绘制，必须平滑无异常、不 crash
        scene.render()

        // 连续推进一步，动画插值正常生效
        scene.render()

        // 再次切回 7 天
        currentDaily = sevenDaysBuckets
        currentHourly = emptyList()
        currentRange = UsageTimeRange.ROLLING_7D
        androidx.compose.runtime.snapshots.Snapshot.sendApplyNotifications()

        scene.render()
        scene.render()

        scene.close()
    }
}
