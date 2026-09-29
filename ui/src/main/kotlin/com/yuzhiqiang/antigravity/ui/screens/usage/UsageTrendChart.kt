package com.yuzhiqiang.antigravity.ui.screens.usage

import androidx.compose.animation.*
import androidx.compose.animation.core.*
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.usage.DailyUsageBucket
import com.yuzhiqiang.antigravity.domain.model.usage.HourlyUsageBucket
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import kotlin.math.roundToLong
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.i18n.LocalAppLanguage
import com.yuzhiqiang.antigravity.ui.components.StudioGlassCard
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import androidx.compose.ui.graphics.luminance
import com.yuzhiqiang.antigravity.ui.render.AdaptiveRenderPolicy
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import kotlin.math.ceil
import kotlin.math.roundToInt

/**
 * 每日/每小时消耗走势：与插件 V2 dashboard 体验 1:1 对齐。
 * 鼠标悬浮时展示浮动 Tooltip 气泡与半透明指示条，不挤占或撑大图表下方版面。
 */
@Composable
fun UsageTrendChart(
    dailyBuckets: List<DailyUsageBucket>,
    hourlyBuckets: List<HourlyUsageBucket> = emptyList(),
    timeRange: UsageTimeRange = UsageTimeRange.CALENDAR_TODAY,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val language = LocalAppLanguage.current
    val colors = usageTokenColors()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val isHourlyTrend = timeRange == UsageTimeRange.ROLLING_24H || timeRange == UsageTimeRange.CALENDAR_TODAY
    val sourceBuckets = remember(dailyBuckets, hourlyBuckets, timeRange) {
        if (isHourlyTrend) {
            toHourlyTrendBuckets(hourlyBuckets, timeRange)
        } else {
            dailyBuckets
        }
    }
    val buckets = remember(sourceBuckets, isHourlyTrend) {
        if (isHourlyTrend) sourceBuckets else downsampleDailyBuckets(sourceBuckets)
    }
    val selectedIndexState = remember { mutableStateOf<Int?>(null) }
    var selectedIndex by selectedIndexState
    val selectedProvider: () -> Int? = remember { { selectedIndexState.value } }

    BoxWithConstraints(
        modifier = modifier
            .fillMaxWidth()
            .pointerInput(buckets) {
                awaitPointerEventScope {
                    while (true) {
                        val event = awaitPointerEvent(pass = PointerEventPass.Initial)
                        val position = event.changes.firstOrNull()?.position
                        when (event.type) {
                            PointerEventType.Exit -> {
                                if (selectedIndex != null) {
                                    selectedIndex = null
                                }
                            }

                            PointerEventType.Move, PointerEventType.Enter -> {
                                if (position != null && buckets.isNotEmpty()) {
                                    if (position.x in 0f..size.width.toFloat() && position.y in 0f..size.height.toFloat()) {
                                        val cardPadding = 20.dp.toPx()
                                        val plotStart =
                                            cardPadding + UsageVisualTokens.Chart.plotHorizontalPadding.toPx()
                                        val plotEnd =
                                            size.width - cardPadding - UsageVisualTokens.Chart.plotHorizontalPadding.toPx()
                                        val plotWidth = (plotEnd - plotStart).coerceAtLeast(1f)
                                        val fraction = ((position.x - plotStart) / plotWidth).coerceIn(0f, 1f)
                                        val newIndex =
                                            (fraction * (buckets.size - 1).coerceAtLeast(0)).roundToInt()
                                        if (selectedIndex != newIndex) {
                                            selectedIndex = newIndex
                                        }
                                    } else {
                                        selectedIndex = null
                                    }
                                }
                            }
                        }
                    }
                }
            }
    ) {
        val containerWidth = maxWidth

        StudioGlassCard(
            modifier = Modifier
                .fillMaxWidth()
                .animateContentSize(
                    animationSpec = spring(
                        stiffness = Spring.StiffnessMediumLow,
                        dampingRatio = Spring.DampingRatioNoBouncy
                    )
                ),
            shape = RoundedCornerShape(14.dp),
            backgroundColor = StudioGlassTokens.cardBackgroundColor(isDark),
            borderColor = StudioGlassTokens.cleanBorderColor(isDark)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = if (isHourlyTrend) s.usageHourlyTrendChartTitle else s.usageTrendChartTitle,
                        style = MaterialTheme.typography.titleMedium.copy(
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Bold
                        ),
                        color = MaterialTheme.colorScheme.onSurface
                    )
                    Text(
                        text = s.usageTokensCount(UsageNumberFormatter.formatTokens(buckets.sumOf { it.totalTokens }, language)),
                        style = MaterialTheme.typography.labelMedium.copy(
                            fontSize = UsageVisualTokens.Typography.legendText,
                            fontWeight = FontWeight.SemiBold
                        ),
                        color = MaterialTheme.colorScheme.primary
                    )
                }

                if (buckets.isEmpty()) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(160.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = s.usageTrendChartEmpty,
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                } else {
                    val maxTokens = remember(buckets) {
                        maxOf(1L, buckets.maxOfOrNull { it.totalTokens } ?: 1L)
                    }
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(UsageVisualTokens.Chart.containerHeight)
                    ) {
                        SmoothUsagePlot(
                            buckets = buckets,
                            maxTokens = maxTokens,
                            selectedProvider = selectedProvider,
                            language = language,
                            modifier = Modifier.fillMaxSize()
                        )
                    }
                    UsageAxisLabels(buckets = buckets, selectedIndex = selectedIndex, language = language)
                }
            }
        }

        // 顶层最高层级浮动 Tooltip（置于 StudioGlassCard 外部同级，拥有最高绘制层级，不被卡片裁剪，杜绝闪烁）
        if (buckets.isNotEmpty()) {
            selectedIndex?.let { index ->
                buckets.getOrNull(index)?.let { bucket ->
                    val cardPadding = 20.dp
                    val plotStart = cardPadding + UsageVisualTokens.Chart.plotHorizontalPadding
                    val plotEnd = containerWidth - cardPadding - UsageVisualTokens.Chart.plotHorizontalPadding
                    val plotWidth = plotEnd - plotStart
                    val xStep = if (buckets.size <= 1) 0.dp else plotWidth / (buckets.size - 1)
                    val xPos = if (buckets.size <= 1) (plotStart + plotEnd) / 2 else plotStart + xStep * index
                    FloatingTrendTooltip(
                        bucket = bucket,
                        colors = colors,
                        anchorX = xPos,
                        containerWidth = containerWidth,
                        language = language
                    )
                }
            }
        }
    }
}

private data class CachedBadgeLayout(
    val boundsLeft: Float,
    val boundsTop: Float,
    val width: Float,
    val height: Float,
    val paddingH: Float,
    val paddingV: Float,
    val cornerRadius: Float,
    val isPeak: Boolean,
    val textLayoutResult: TextLayoutResult
)

@Composable
private fun SmoothUsagePlot(
    buckets: List<DailyUsageBucket>,
    maxTokens: Long,
    selectedProvider: () -> Int?,
    language: AppLanguage,
    modifier: Modifier = Modifier,
    lineColor: Color = MaterialTheme.colorScheme.primary
) {
    val targetRatios = remember(buckets, maxTokens) {
        buckets.map {
            if (maxTokens > 0L) (it.totalTokens.toFloat() / maxTokens.toFloat()).coerceIn(0f, 1f) else 0f
        }
    }

    val currentRatios = remember { mutableStateOf(targetRatios) }
    val currentAnimatedMaxTokens = remember { mutableStateOf(maxTokens) }
    val isFirstRender = remember { mutableStateOf(true) }
    val animProgress = remember { Animatable(1f) }

    LaunchedEffect(targetRatios, maxTokens) {
        if (isFirstRender.value) {
            isFirstRender.value = false
            currentRatios.value = targetRatios
            currentAnimatedMaxTokens.value = maxTokens
            animProgress.snapTo(1f)
            return@LaunchedEffect
        }

        val fromRatios = currentRatios.value
        val fromMaxTokens = currentAnimatedMaxTokens.value
        val toRatios = targetRatios
        val toMaxTokens = maxTokens

        // 如果点数量不同（比如从 今天 24 桶 切换到 7 天 7 桶），对 fromRatios 按相对横坐标进行平滑重采样，使起点曲线平滑匹配目标点数
        val alignedFromRatios = if (fromRatios.size == toRatios.size) {
            fromRatios
        } else if (fromRatios.isNotEmpty() && toRatios.isNotEmpty()) {
            List(toRatios.size) { i ->
                val u = if (toRatios.size <= 1) 0f else i.toFloat() / (toRatios.size - 1)
                val prevFloatIndex = u * (fromRatios.size - 1).coerceAtLeast(0)
                val i0 = kotlin.math.floor(prevFloatIndex).toInt().coerceIn(0, fromRatios.size - 1)
                val i1 = kotlin.math.ceil(prevFloatIndex).toInt().coerceIn(0, fromRatios.size - 1)
                val f = prevFloatIndex - i0
                fromRatios[i0] + (fromRatios[i1] - fromRatios[i0]) * f
            }
        } else {
            List(toRatios.size) { 0f }
        }

        val hasChange = alignedFromRatios.size != toRatios.size ||
                fromMaxTokens != toMaxTokens ||
                alignedFromRatios.indices.any { kotlin.math.abs(alignedFromRatios[it] - toRatios[it]) > 0.0001f }

        if (!hasChange) {
            currentRatios.value = toRatios
            currentAnimatedMaxTokens.value = toMaxTokens
            return@LaunchedEffect
        }

        val animDuration = AdaptiveRenderPolicy.getAnimationDurationMillis(defaultDurationMillis = 350)
        if (animDuration <= 0) {
            currentRatios.value = toRatios
            currentAnimatedMaxTokens.value = toMaxTokens
            return@LaunchedEffect
        }

        try {
            animProgress.snapTo(0f)
            animProgress.animateTo(
                targetValue = 1f,
                animationSpec = tween(durationMillis = animDuration, easing = FastOutSlowInEasing)
            ) {
                val p = this.value
                currentAnimatedMaxTokens.value = (fromMaxTokens + (toMaxTokens - fromMaxTokens) * p.toDouble()).roundToLong()
                currentRatios.value = List(toRatios.size) { i ->
                    val start = alignedFromRatios.getOrElse(i) { 0f }
                    val target = toRatios[i]
                    start + (target - start) * p
                }
            }
        } finally {
            currentRatios.value = toRatios
            currentAnimatedMaxTokens.value = toMaxTokens
        }
    }

    val surfaceColor = MaterialTheme.colorScheme.surface
    val gridColor = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.20f)
    val baselineColor = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
    val yLabelColor = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.60f)
    val highlightSliceColor = UsageVisualTokens.Tooltip.sliceHighlightColor
    val textMeasurer = rememberTextMeasurer()
    val yAxisTextStyle = MaterialTheme.typography.labelSmall.copy(
        fontSize = 10.sp,
        fontWeight = FontWeight.Medium,
        color = yLabelColor
    )
    val nodeBadgeStyle = MaterialTheme.typography.labelSmall.copy(
        fontSize = 9.sp,
        fontWeight = FontWeight.Medium,
        color = lineColor
    )
    val peakBadgeStyle = MaterialTheme.typography.labelSmall.copy(
        fontSize = 10.sp,
        fontWeight = FontWeight.Bold,
        color = lineColor
    )
    val indicatorLineColor = lineColor.copy(alpha = 0.5f)

    val label1Tokens = (maxTokens * 2.0 / 3.0).roundToLong()
    val label2Tokens = (maxTokens * 1.0 / 3.0).roundToLong()
    val measuredText1 = remember(label1Tokens, yAxisTextStyle, language) {
        textMeasurer.measure(text = UsageNumberFormatter.formatTokens(label1Tokens, language), style = yAxisTextStyle)
    }
    val measuredText2 = remember(label2Tokens, yAxisTextStyle, language) {
        textMeasurer.measure(text = UsageNumberFormatter.formatTokens(label2Tokens, language), style = yAxisTextStyle)
    }

    val density = LocalDensity.current
    val dashEffect = remember(density) {
        with(density) {
            PathEffect.dashPathEffect(floatArrayOf(4.dp.toPx(), 4.dp.toPx()), 0f)
        }
    }
    val indicatorDashEffect = remember(density) {
        with(density) {
            PathEffect.dashPathEffect(floatArrayOf(3.dp.toPx(), 3.dp.toPx()), 0f)
        }
    }

    val activeIndices = remember(buckets) {
        buckets.indices
            .filter { buckets[it].totalTokens > 0L }
            .sortedByDescending { buckets[it].totalTokens }
    }

    val cachedMeasuredBadges = remember(buckets, peakBadgeStyle, nodeBadgeStyle, language) {
        val peakIdx = buckets.indices.maxByOrNull { buckets[it].totalTokens }?.takeIf { buckets[it].totalTokens > 0L }
        buckets.mapIndexed { idx, bucket ->
            if (bucket.totalTokens <= 0L) null
            else {
                val isPeak = idx == peakIdx
                textMeasurer.measure(
                    text = UsageNumberFormatter.formatTokens(bucket.totalTokens, language),
                    style = if (isPeak) peakBadgeStyle else nodeBadgeStyle
                )
            }
        }
    }

    Spacer(
        modifier = modifier.drawWithCache {
            val activeRatios = currentRatios.value
            val activeMaxTokens = currentAnimatedMaxTokens.value
            val plotStart = UsageVisualTokens.Chart.plotHorizontalPadding.toPx()
            val plotEnd = size.width - UsageVisualTokens.Chart.plotHorizontalPadding.toPx()
            val plotTop = 12.dp.toPx()
            val plotBottom = size.height - UsageVisualTokens.Chart.plotBottomPadding.toPx()
            val plotWidth = (plotEnd - plotStart).coerceAtLeast(1f)
            val chartTop = plotTop + 28.dp.toPx()
            val chartHeight = (plotBottom - chartTop).coerceAtLeast(1f)
            val xStep = if (buckets.size <= 1) 0f else plotWidth / (buckets.size - 1)
            val sliceWidth = (plotWidth / maxOf(1, buckets.size)).coerceAtLeast(4f)

            val points = buckets.mapIndexed { index, _ ->
                val x = if (buckets.size <= 1) (plotStart + plotEnd) / 2f else plotStart + xStep * index
                val ratio = activeRatios.getOrElse(index) { 0f }.coerceIn(0f, 1f)
                val y = plotBottom - ratio * chartHeight
                Offset(x, y)
            }

            val useSimplifiedGeometry = AdaptiveRenderPolicy.shouldUseSimplifiedGeometry()
            val onlyPeakBadge = AdaptiveRenderPolicy.shouldRenderPeakBadgeOnly()

            val linePath = Path().apply {
                if (points.isNotEmpty()) {
                    moveTo(points.first().x, points.first().y)
                    if (useSimplifiedGeometry) {
                        for (i in 1 until points.size) {
                            lineTo(points[i].x, points[i].y)
                        }
                    } else {
                        appendSmoothSegments(points)
                    }
                }
            }

            val areaPath = Path().apply {
                if (points.isNotEmpty()) {
                    moveTo(points.first().x, plotBottom)
                    lineTo(points.first().x, points.first().y)
                    if (useSimplifiedGeometry) {
                        for (i in 1 until points.size) {
                            lineTo(points[i].x, points[i].y)
                        }
                    } else {
                        appendSmoothSegments(points)
                    }
                    lineTo(points.last().x, plotBottom)
                    close()
                }
            }

            val areaBrush = Brush.verticalGradient(
                colors = listOf(
                    lineColor.copy(alpha = 0.22f),
                    lineColor.copy(alpha = 0.01f)
                ),
                startY = chartTop,
                endY = plotBottom
            )

            val peakIndex = if (activeMaxTokens > 0L) {
                buckets.indices.maxByOrNull { buckets[it].totalTokens }?.takeIf { buckets[it].totalTokens > 0L }
            } else null

            val cachedBadges = mutableListOf<CachedBadgeLayout>()
            val occupiedRanges = mutableListOf<ClosedFloatingPointRange<Float>>()

            val targetIndices = if (onlyPeakBadge) {
                peakIndex?.let { listOf(it) } ?: emptyList()
            } else {
                activeIndices
            }

            for (idx in targetIndices) {
                val measured = cachedMeasuredBadges.getOrNull(idx) ?: continue
                val pt = points.getOrNull(idx) ?: continue
                val isPeak = idx == peakIndex
                val paddingH = if (isPeak) 6.dp.toPx() else 4.5.dp.toPx()
                val paddingV = if (isPeak) 2.dp.toPx() else 1.5.dp.toPx()
                val badgeW = measured.size.width + paddingH * 2
                val badgeH = measured.size.height + paddingV * 2

                val badgeLeft = (pt.x - badgeW / 2f).coerceIn(plotStart, plotEnd - badgeW)
                val badgeRight = badgeLeft + badgeW
                val clearance = 4.dp.toPx()
                val candidateRange = (badgeLeft - clearance)..(badgeRight + clearance)

                val collides = occupiedRanges.any { range ->
                    candidateRange.start < range.endInclusive && candidateRange.endInclusive > range.start
                }

                if (!collides) {
                    occupiedRanges.add(candidateRange)
                    val badgeTop = (pt.y - badgeH - 7.dp.toPx()).coerceAtLeast(plotTop)
                    val cornerRadius = if (isPeak) 5.dp.toPx() else 4.dp.toPx()
                    cachedBadges.add(
                        CachedBadgeLayout(
                            boundsLeft = badgeLeft,
                            boundsTop = badgeTop,
                            width = badgeW,
                            height = badgeH,
                            paddingH = paddingH,
                            paddingV = paddingV,
                            cornerRadius = cornerRadius,
                            isPeak = isPeak,
                            textLayoutResult = measured
                        )
                    )
                }
            }

            onDrawBehind {
                val selected = selectedProvider()

                // 1. Static Grid Lines & Labels
                for (line in 0..3) {
                    val y = chartTop + chartHeight * line / 3f
                    val isBaseline = line == 3
                    drawLine(
                        color = if (isBaseline) baselineColor else gridColor,
                        start = Offset(plotStart, y),
                        end = Offset(plotEnd, y),
                        strokeWidth = if (isBaseline) 1.dp.toPx() else 0.8.dp.toPx(),
                        pathEffect = if (isBaseline) null else dashEffect
                    )

                    if (line in 1..2) {
                        val measuredText = if (line == 1) measuredText1 else measuredText2
                        val labelY = y - measuredText.size.height - 2.dp.toPx()
                        drawText(
                            textLayoutResult = measuredText,
                            topLeft = Offset(plotStart + 4.dp.toPx(), labelY)
                        )
                    }
                }

                if (points.isNotEmpty()) {
                    // 2. Dynamic Hover Highlight Slice & Indicator Line (Decoupled from path regeneration)
                    selected?.let { index ->
                        points.getOrNull(index)?.let { point ->
                            drawRect(
                                color = highlightSliceColor,
                                topLeft = Offset(point.x - sliceWidth / 2f, plotTop),
                                size = Size(sliceWidth, plotBottom - plotTop)
                            )
                            drawLine(
                                color = indicatorLineColor,
                                start = Offset(point.x, plotTop),
                                end = Offset(point.x, plotBottom),
                                strokeWidth = 1.dp.toPx(),
                                pathEffect = indicatorDashEffect
                            )
                        }
                    }

                    // 3. Cached Area Gradient
                    drawPath(
                        path = areaPath,
                        brush = areaBrush
                    )

                    // 4. Cached Line Path
                    drawPath(
                        path = linePath,
                        color = lineColor,
                        style = Stroke(
                            width = UsageVisualTokens.Chart.strokeWidth.toPx(),
                            cap = StrokeCap.Round,
                            join = StrokeJoin.Round
                        )
                    )

                    // 5. Data Points
                    buckets.forEachIndexed { idx, bucket ->
                        if (bucket.totalTokens > 0L) {
                            val pt = points[idx]
                            val isPeak = idx == peakIndex
                            val isSelected = idx == selected

                            if (isPeak || isSelected) {
                                drawCircle(
                                    lineColor.copy(alpha = 0.25f),
                                    radius = 5.dp.toPx(),
                                    center = pt
                                )
                                drawCircle(Color.White, radius = 3.2.dp.toPx(), center = pt)
                                drawCircle(
                                    lineColor,
                                    radius = 3.2.dp.toPx(),
                                    center = pt,
                                    style = Stroke(1.4.dp.toPx())
                                )
                            } else {
                                drawCircle(Color.White, radius = 2.4.dp.toPx(), center = pt)
                                drawCircle(
                                    lineColor,
                                    radius = 2.4.dp.toPx(),
                                    center = pt,
                                    style = Stroke(1.2.dp.toPx())
                                )
                            }
                        }
                    }

                    // 6. Pre-computed & Cached Badges
                    for (badge in cachedBadges) {
                        // 6.1 Solid Background
                        drawRoundRect(
                            color = surfaceColor.copy(alpha = 0.96f),
                            topLeft = Offset(badge.boundsLeft, badge.boundsTop),
                            size = Size(badge.width, badge.height),
                            cornerRadius = CornerRadius(badge.cornerRadius, badge.cornerRadius)
                        )

                        // 6.2 Tint glow
                        val tintAlpha = if (badge.isPeak) 0.18f else 0.10f
                        drawRoundRect(
                            color = lineColor.copy(alpha = tintAlpha),
                            topLeft = Offset(badge.boundsLeft, badge.boundsTop),
                            size = Size(badge.width, badge.height),
                            cornerRadius = CornerRadius(badge.cornerRadius, badge.cornerRadius)
                        )

                        // 6.3 Border
                        val borderAlpha = if (badge.isPeak) 0.65f else 0.40f
                        drawRoundRect(
                            color = lineColor.copy(alpha = borderAlpha),
                            topLeft = Offset(badge.boundsLeft, badge.boundsTop),
                            size = Size(badge.width, badge.height),
                            cornerRadius = CornerRadius(badge.cornerRadius, badge.cornerRadius),
                            style = Stroke(if (badge.isPeak) 1.2.dp.toPx() else 0.9.dp.toPx())
                        )

                        // 6.4 Sharp Text
                        drawText(
                            textLayoutResult = badge.textLayoutResult,
                            topLeft = Offset(badge.boundsLeft + badge.paddingH, badge.boundsTop + badge.paddingV)
                        )
                    }
                }
            }
        }
    )
}

@Composable
private fun UsageAxisLabels(
    buckets: List<DailyUsageBucket>,
    selectedIndex: Int?,
    language: AppLanguage
) {
    if (buckets.isEmpty()) return

    BoxWithConstraints(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = UsageVisualTokens.Chart.axisTopPadding)
            .height(UsageVisualTokens.Chart.axisHeight)
    ) {
        val containerWidth = maxWidth
        val plotStart = UsageVisualTokens.Chart.plotHorizontalPadding
        val plotEnd = containerWidth - UsageVisualTokens.Chart.plotHorizontalPadding
        val plotWidth = (plotEnd - plotStart).coerceAtLeast(1.dp)
        val xStep = if (buckets.size <= 1) 0.dp else plotWidth / (buckets.size - 1)
        val itemApproxWidth = 74.dp

        val visibleIndices = remember(buckets.size, plotWidth) {
            calculateVisibleAxisIndices(
                bucketCount = buckets.size,
                plotWidthDp = plotWidth.value,
                minLabelSpacingDp = 76f
            )
        }

        buckets.forEachIndexed { index, bucket ->
            if (index in visibleIndices) {
                val isSelected = selectedIndex == index
                val xPos = if (buckets.size <= 1) (plotStart + plotEnd) / 2 else plotStart + xStep * index
                val leftOffset = (xPos - itemApproxWidth / 2).coerceIn(
                    0.dp,
                    (containerWidth - itemApproxWidth).coerceAtLeast(0.dp)
                )

                Column(
                    modifier = Modifier
                        .offset(x = leftOffset)
                        .width(itemApproxWidth),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(UsageVisualTokens.Chart.axisSpacing)
                ) {
                    Text(
                        text = formatDateLabel(bucket.date, language),
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = UsageVisualTokens.Typography.axisTime,
                            fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Medium
                        ),
                        color = if (isSelected) MaterialTheme.colorScheme.primary
                        else MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        softWrap = false,
                        textAlign = androidx.compose.ui.text.style.TextAlign.Center
                    )
                    Text(
                        text = UsageNumberFormatter.formatTokens(bucket.totalTokens, language),
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = UsageVisualTokens.Typography.axisTokens,
                            fontWeight = if (isSelected) FontWeight.ExtraBold else FontWeight.SemiBold
                        ),
                        color = if (isSelected) MaterialTheme.colorScheme.primary
                        else if (bucket.totalTokens > 0L) MaterialTheme.colorScheme.onSurface
                        else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.60f),
                        maxLines = 1,
                        softWrap = false,
                        textAlign = androidx.compose.ui.text.style.TextAlign.Center
                    )
                }
            }
        }
    }
}

/**
 * 计算 X 轴可见刻度索引集合：
 * 采用严格的物理边界防碰撞与首尾锚点保护算法：
 * 1. 首端锚点（0）与尾端锚点（bucketCount - 1，即当前最新时间）必须保证展示；
 * 2. 保证任意相邻两个可见刻度之间的物理像素间距严格 >= minLabelSpacingDp；
 * 3. 采用自尾端向首端的贪心扫描与自适应均匀间隔计算，彻底杜绝任何边界堆叠折叠。
 */
internal fun calculateVisibleAxisIndices(
    bucketCount: Int,
    plotWidthDp: Float,
    minLabelSpacingDp: Float = 76f
): Set<Int> = ChartGeometryCalculator.calculateVisibleAxisIndices(bucketCount, plotWidthDp, minLabelSpacingDp)

internal fun formatDateLabel(date: String, language: AppLanguage = AppLanguage.ZH_CN): String {
    val range = date.split('~')
    return if (range.size == 2) {
        "${UsageNumberFormatter.formatShortDate(range.first(), language)}~${UsageNumberFormatter.formatShortDate(range.last(), language)}"
    } else {
        UsageNumberFormatter.formatShortDate(date, language)
    }
}

internal fun toHourlyTrendBuckets(
    buckets: List<HourlyUsageBucket>,
    timeRange: UsageTimeRange
): List<DailyUsageBucket> {
    val currentHour = java.time.LocalTime.now().hour
    val sorted = buckets.sortedBy { it.hour }
    val ordered = if (timeRange == UsageTimeRange.ROLLING_24H) {
        sorted.sortedBy { (it.hour - (currentHour + 1) + 24) % 24 }
    } else {
        sorted.filter { it.hour <= currentHour }
    }
    return ordered
        .asSequence()
        .map { bucket ->
            DailyUsageBucket(
                date = "${bucket.hour.toString().padStart(2, '0')}:00",
                input = bucket.input,
                output = bucket.output,
                cacheRead = bucket.cacheRead,
                cacheWrite = bucket.cacheWrite,
                reasoning = bucket.reasoning,
                unattributed = bucket.unattributed,
                calls = bucket.calls,
                costUsd = bucket.costUsd,
                pricingMatched = bucket.pricingMatched,
                costLowerBound = bucket.costLowerBound
            )
        }
        .toList()
}

internal fun downsampleDailyBuckets(buckets: List<DailyUsageBucket>): List<DailyUsageBucket> {
    val sorted = buckets.sortedBy { it.date }
    if (sorted.size <= 60) return sorted
    val bucketSize = ceil(sorted.size / 60.0).toInt()
    return sorted.chunked(bucketSize).map { chunk ->
        DailyUsageBucket(
            date = if (chunk.size == 1) chunk.first().date else "${chunk.first().date}~${chunk.last().date}",
            input = chunk.sumOf { it.input },
            output = chunk.sumOf { it.output },
            cacheRead = chunk.sumOf { it.cacheRead },
            cacheWrite = chunk.sumOf { it.cacheWrite },
            reasoning = chunk.sumOf { it.reasoning },
            unattributed = chunk.sumOf { it.unattributed },
            calls = chunk.sumOf { it.calls },
            costUsd = chunk.sumOf { it.costUsd },
            savingsUsd = chunk.sumOf { it.savingsUsd },
            pricingMatched = chunk.all { it.pricingMatched },
            costLowerBound = chunk.any { it.costLowerBound }
        )
    }
}
