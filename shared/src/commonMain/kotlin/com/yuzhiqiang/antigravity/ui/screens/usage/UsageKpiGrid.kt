package com.yuzhiqiang.antigravity.ui.screens.usage


import androidx.compose.animation.*
import androidx.compose.animation.core.*
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.yuzhiqiang.antigravity.domain.model.usage.*
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.ui.animation.*
import com.yuzhiqiang.antigravity.ui.components.StudioDialogSurface
import com.yuzhiqiang.antigravity.ui.components.StudioGlassCard
import com.yuzhiqiang.antigravity.ui.components.StudioTextField
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import kotlin.math.roundToInt

import androidx.compose.ui.graphics.luminance
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens

/**

 * 现代高阶 Hero 看板：
 * 1. 突出真实消耗 Token（超大数字 + 紧凑万/亿换算，主视觉焦点）；
 * 2. 弱化请求数与总成本（右上角紧凑微卡片承载）；
 * 3. 结构化 2x2/2x3 Token 构成指标卡（带专属图标与百分比）；
 * 4. 底部融合轻量缓存命中率进度条与多维色彩比例条。
 */
@Composable
fun UsageKpiGrid(
    stats: DeepUsageStats,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isZh = I18nManager.currentLanguage == AppLanguage.ZH_CN
    val colors = usageTokenColors()
    val tokenFormatter = UsageNumberFormatter
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val hasUnmatchedPricing = stats.modelBuckets.any { !it.pricingMatched }
    val allUnmatched = stats.modelBuckets.isNotEmpty() && stats.modelBuckets.all { !it.pricingMatched }
    val costAmount = tokenFormatter.formatUsdAmount(stats.estimatedCostUsd)
    val costValue = when {
        stats.totalCalls == 0L -> s.usageCostValue(costAmount)
        allUnmatched && stats.estimatedCostUsd == 0.0 -> s.usageCostUnavailable
        stats.costLowerBound || hasUnmatchedPricing -> s.usageCostLowerBound(costAmount)
        else -> s.usageCostValue(costAmount)
    }

    val totalTokens = stats.totalTokens
    val promptHitRatio = stats.promptCacheHitRatio
    val cacheHitRatioText = promptHitRatio?.let { ratio ->
        val prefix = if (stats.cacheHitRateIncomplete) "≈" else ""
        "$prefix${tokenFormatter.formatPercent(ratio * 100.0)}%"
    } ?: "—"

    StudioGlassCard(
        modifier = modifier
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
            verticalArrangement = Arrangement.spacedBy(16.dp)
        ) {
            // 1. 顶部 Hero 主视觉栏：左侧超大 Token 消耗 + 右侧弱化的请求与成本徽标卡
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 左侧主视觉：真实消耗 Tokens
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(14.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(46.dp)
                            .clip(RoundedCornerShape(14.dp))
                            .background(MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.ElectricBolt,
                            contentDescription = null,
                            modifier = Modifier.size(24.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                    }

                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = s.usageKpiTotalTokensTitle,
                            style = MaterialTheme.typography.labelMedium.copy(
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Medium
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        Row(
                            verticalAlignment = Alignment.Bottom,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            StudioAnimatedCounterText(
                                value = stats.totalTokens,
                                formatter = { tokenFormatter.formatCount(it) },
                                style = MaterialTheme.typography.headlineMedium.copy(
                                    fontSize = 30.sp,
                                    fontWeight = FontWeight.ExtraBold
                                ),
                                color = MaterialTheme.colorScheme.onSurface
                            )
                            if (totalTokens >= 10_000L) {
                                StudioAnimatedCounterText(
                                    value = stats.totalTokens,
                                    formatter = { "≈ ${tokenFormatter.formatTokens(it)}" },
                                    style = MaterialTheme.typography.bodyMedium.copy(
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.Medium
                                    ),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                                    modifier = Modifier.padding(bottom = 3.dp)
                                )
                            }
                        }
                    }
                }

                // 右侧弱化辅助指标卡：总请求数 + 预估成本
                Surface(
                    shape = RoundedCornerShape(12.dp),
                    color = StudioGlassTokens.innerPanelBackgroundColor(isDark),
                    border = androidx.compose.foundation.BorderStroke(
                        1.dp,
                        StudioGlassTokens.innerPanelBorderColor(isDark)
                    )
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(16.dp)
                    ) {
                        // 请求数
                        Column(
                            horizontalAlignment = Alignment.Start,
                            verticalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Text(
                                text = s.usageKpiCallsTitle,
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.Medium
                                ),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                @Suppress("DEPRECATION")
                                Icon(
                                    imageVector = Icons.Outlined.ShowChart,
                                    contentDescription = null,
                                    modifier = Modifier.size(18.dp),
                                    tint = MaterialTheme.colorScheme.primary
                                )
                                StudioAnimatedCounterText(
                                    value = stats.totalCalls,
                                    formatter = { tokenFormatter.formatCount(it) },
                                    style = MaterialTheme.typography.titleMedium.copy(
                                        fontSize = 20.sp,
                                        fontWeight = FontWeight.Bold
                                    ),
                                    color = MaterialTheme.colorScheme.onSurface
                                )
                            }
                        }

                        VerticalDivider(
                            modifier = Modifier.height(32.dp),
                            color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
                        )

                        // 预估总成本
                        Column(
                            horizontalAlignment = Alignment.Start,
                            verticalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Text(
                                text = s.usageKpiCostTitle,
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.Medium
                                ),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                            Row(
                                verticalAlignment = Alignment.Bottom,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                StudioTickerText(
                                    text = costValue,
                                    style = MaterialTheme.typography.titleMedium.copy(
                                        fontSize = 20.sp,
                                        fontWeight = FontWeight.Bold
                                    ),
                                    color = if (stats.estimatedCostUsd > 0) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                )
                                if (isZh && stats.estimatedCostUsd > 0.0) {
                                    Text(
                                        text = "≈ ¥${tokenFormatter.formatCnyAmount(stats.estimatedCostUsd * stats.cnyRate)}",
                                        style = MaterialTheme.typography.labelSmall.copy(
                                            fontSize = 13.5.sp,
                                            fontWeight = FontWeight.Normal
                                        ),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f),
                                        modifier = Modifier.padding(bottom = 1.dp)
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // 2. 中层：输入 (Input)、输出 (Output)、缓存利用 (Cache) 三卡片并列对齐（正交独立、相加闭环）
            val totalInputTokens = stats.totalInput + stats.totalCacheWrite
            val totalOutputTokens = stats.totalOutput + stats.totalReasoning
            val inputPct = if (totalTokens > 0L) (totalInputTokens.toDouble() / totalTokens.toDouble() * 100.0) else 0.0
            val outputPct =
                if (totalTokens > 0L) (totalOutputTokens.toDouble() / totalTokens.toDouble() * 100.0) else 0.0

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                // 卡片 1：输入用量 (Prompt Input)
                Surface(
                    modifier = Modifier
                        .weight(1f)
                        .animateContentSize(
                            animationSpec = spring(
                                stiffness = Spring.StiffnessMediumLow,
                                dampingRatio = Spring.DampingRatioNoBouncy
                            )
                        ),
                    shape = RoundedCornerShape(12.dp),
                    color = StudioGlassTokens.innerPanelBackgroundColor(isDark),
                    border = androidx.compose.foundation.BorderStroke(
                        1.dp,
                        StudioGlassTokens.innerPanelBorderColor(isDark)
                    )
                ) {
                    Column(
                        modifier = Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.FileDownload,
                                    contentDescription = null,
                                    modifier = Modifier.size(16.dp),
                                    tint = colors.input
                                )
                                Text(
                                    text = s.usageTotalInputTitle,
                                    style = MaterialTheme.typography.labelMedium.copy(
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.Bold
                                    ),
                                    color = MaterialTheme.colorScheme.onSurface
                                )
                            }
                            StudioTickerText(
                                text = "${tokenFormatter.formatPercent(inputPct)}%",
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Bold
                                ),
                                color = colors.input
                            )
                        }

                        StudioAnimatedCounterText(
                            value = totalInputTokens,
                            formatter = { tokenFormatter.formatTokens(it) },
                            style = MaterialTheme.typography.headlineSmall.copy(
                                fontSize = 22.sp,
                                fontWeight = FontWeight.Bold
                            ),
                            color = MaterialTheme.colorScheme.onSurface
                        )

                        // 细项标签行
                        FlowRow(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            SubmetricTag(
                                label = s.usageUncachedInputLabel,
                                value = tokenFormatter.formatTokens(stats.totalInput),
                                dotColor = colors.input
                            )

                        }
                    }
                }

                // 卡片 2：输出用量 (Model Output)
                Surface(
                    modifier = Modifier
                        .weight(1f)
                        .animateContentSize(
                            animationSpec = spring(
                                stiffness = Spring.StiffnessMediumLow,
                                dampingRatio = Spring.DampingRatioNoBouncy
                            )
                        ),
                    shape = RoundedCornerShape(12.dp),
                    color = StudioGlassTokens.innerPanelBackgroundColor(isDark),
                    border = androidx.compose.foundation.BorderStroke(
                        1.dp,
                        StudioGlassTokens.innerPanelBorderColor(isDark)
                    )
                ) {
                    Column(
                        modifier = Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.FileUpload,
                                    contentDescription = null,
                                    modifier = Modifier.size(16.dp),
                                    tint = colors.output
                                )
                                Text(
                                    text = s.usageTotalOutputTitle,
                                    style = MaterialTheme.typography.labelMedium.copy(
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.Bold
                                    ),
                                    color = MaterialTheme.colorScheme.onSurface
                                )
                            }
                            StudioTickerText(
                                text = "${tokenFormatter.formatPercent(outputPct)}%",
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Bold
                                ),
                                color = colors.output
                            )
                        }

                        StudioAnimatedCounterText(
                            value = totalOutputTokens,
                            formatter = { tokenFormatter.formatTokens(it) },
                            style = MaterialTheme.typography.headlineSmall.copy(
                                fontSize = 22.sp,
                                fontWeight = FontWeight.Bold
                            ),
                            color = MaterialTheme.colorScheme.onSurface
                        )

                        // 细项标签行
                        FlowRow(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            SubmetricTag(
                                label = s.usageGenerationLabel,
                                value = tokenFormatter.formatTokens(stats.totalOutput),
                                dotColor = colors.output
                            )
                            if (stats.totalReasoning > 0L) {
                                SubmetricTag(
                                    label = s.usageTokenThinking,
                                    value = tokenFormatter.formatTokens(stats.totalReasoning),
                                    dotColor = colors.reasoning
                                )
                            }
                            if (stats.totalUnattributed > 0L) {
                                SubmetricTag(
                                    label = s.usageTokenUnattributed,
                                    value = tokenFormatter.formatTokens(stats.totalUnattributed),
                                    dotColor = colors.unattributed
                                )
                            }
                        }
                    }
                }

                // 卡片 3：缓存命中与效率 (Cache Performance)
                Surface(
                    modifier = Modifier
                        .weight(1f)
                        .animateContentSize(
                            animationSpec = spring(
                                stiffness = Spring.StiffnessMediumLow,
                                dampingRatio = Spring.DampingRatioNoBouncy
                            )
                        ),
                    shape = RoundedCornerShape(12.dp),
                    color = StudioGlassTokens.innerPanelBackgroundColor(isDark),
                    border = androidx.compose.foundation.BorderStroke(
                        1.dp,
                        StudioGlassTokens.innerPanelBorderColor(isDark)
                    )
                ) {
                    Column(
                        modifier = Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.AutoAwesome,
                                    contentDescription = null,
                                    modifier = Modifier.size(16.dp),
                                    tint = colors.cacheRead
                                )
                                Text(
                                    text = s.usageCacheCardTitle,
                                    style = MaterialTheme.typography.labelMedium.copy(
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.Bold
                                    ),
                                    color = MaterialTheme.colorScheme.onSurface
                                )
                            }
                            StudioTickerText(
                                text = cacheHitRatioText,
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Bold
                                ),
                                color = colors.cacheRead
                            )
                        }

                        StudioAnimatedCounterText(
                            value = stats.totalCacheRead,
                            formatter = { tokenFormatter.formatTokens(it) },
                            style = MaterialTheme.typography.headlineSmall.copy(
                                fontSize = 22.sp,
                                fontWeight = FontWeight.Bold
                            ),
                            color = MaterialTheme.colorScheme.onSurface
                        )

                        // 细项标签行：已省成本 + 命中 Tokens
                        FlowRow(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            if (stats.estimatedSavingsUsd > 0.0 && !stats.costLowerBound && !hasUnmatchedPricing) {
                                SubmetricTag(
                                    label = s.usageSavedAmountLabel,
                                    value = "$${tokenFormatter.formatUsdAmount(stats.estimatedSavingsUsd)}",
                                    dotColor = MaterialTheme.colorScheme.primary
                                )
                            }
                            SubmetricTag(
                                label = s.usageCacheHitLabel,
                                value = tokenFormatter.formatTokens(stats.totalCacheRead),
                                dotColor = colors.cacheRead
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SubmetricTag(
    label: String,
    value: String,
    dotColor: Color,
    modifier: Modifier = Modifier
) {
    Row(
        modifier = modifier,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.5.dp)
    ) {
        Box(
            modifier = Modifier
                .size(6.dp)
                .clip(CircleShape)
                .background(dotColor)
        )
        Text(
            text = "$label: $value",
            style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
    }
}

@Composable
private fun TokenCompositionBar(stats: DeepUsageStats, colors: UsageTokenColors) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(UsageVisualTokens.progressHeight)
            .clip(RoundedCornerShape(UsageVisualTokens.progressRadius))
            .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.46f))
    ) {
        if (stats.totalTokens > 0L) {
            TokenCompositionSegment(stats.totalInput + stats.totalCacheWrite, colors.input)
            TokenCompositionSegment(stats.totalCacheRead, colors.cacheRead)
            TokenCompositionSegment(stats.totalOutput, colors.output)
            TokenCompositionSegment(stats.totalReasoning, colors.reasoning)
            TokenCompositionSegment(stats.totalUnattributed, colors.unattributed)
        }
    }
}

@Composable
internal fun RowScope.TokenCompositionSegment(value: Long, color: Color) {
    if (value > 0L) {
        val animatedWeight by animateFloatAsState(
            targetValue = value.toFloat().coerceAtLeast(0.001f),
            animationSpec = spring(
                dampingRatio = Spring.DampingRatioNoBouncy,
                stiffness = Spring.StiffnessMediumLow
            ),
            label = "token_segment_weight"
        )
        val safeWeight = if (animatedWeight.isNaN() || animatedWeight.isInfinite() || animatedWeight < 0.0001f) {
            0.0001f
        } else {
            animatedWeight
        }
        Box(
            modifier = Modifier
                .weight(safeWeight)
                .fillMaxHeight()
                .background(color)
        )
    }
}

private fun localizedSourceName(source: String, s: com.yuzhiqiang.antigravity.i18n.Strings): String =
    when (source.lowercase()) {
        "ide" -> s.usageSourceIde
        "standalone", "app" -> s.usageSourceApp
        "cli" -> s.usageSourceCli
        else -> source
    }
