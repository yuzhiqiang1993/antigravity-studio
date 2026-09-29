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
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.i18n.LocalAppLanguage
import com.yuzhiqiang.antigravity.ui.animation.*
import com.yuzhiqiang.antigravity.ui.components.StudioDialogSurface
import com.yuzhiqiang.antigravity.ui.components.StudioGlassCard
import com.yuzhiqiang.antigravity.ui.components.StudioTextField
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import kotlin.math.roundToInt

import androidx.compose.ui.graphics.luminance
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens

/**

 * 热门模型消耗排行榜
 */
@Composable
fun TopModelsBreakdownCard(
    modelBuckets: List<ModelUsageBucket>,
    cnyRate: Double = 7.25,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val language = LocalAppLanguage.current
    val tokenColors = usageTokenColors()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    StudioGlassCard(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        backgroundColor = StudioGlassTokens.cardBackgroundColor(isDark),
        borderColor = StudioGlassTokens.cleanBorderColor(isDark),
        enableHoverFloat = false
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = s.usageTopModelsTitle,
                    style = MaterialTheme.typography.titleMedium.copy(
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Bold
                    ),
                    color = MaterialTheme.colorScheme.onSurface
                )
                Surface(
                    shape = RoundedCornerShape(AppTokens.Radius.pill),
                    color = MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.65f)
                ) {
                    Text(
                        text = s.usageModelCount(modelBuckets.size),
                        style = MaterialTheme.typography.labelMedium.copy(
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Medium
                        ),
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 3.dp),
                        color = MaterialTheme.colorScheme.onSecondaryContainer
                    )
                }
            }

            if (modelBuckets.isEmpty()) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 32.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = s.usageTopModelsEmpty,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            } else {
                Column(
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    modelBuckets.take(8).forEachIndexed { index, item ->
                        ModelBreakdownRow(
                            rank = index + 1,
                            bucket = item,
                            costFormatted = modelCostLabel(item, s),
                            tokensFormatted = UsageNumberFormatter.formatTokens(item.totalTokens, language),
                            inputFormatted = formatUsageValue(item.input + item.cacheWrite, language),
                            outputFormatted = formatUsageValue(item.output, language),
                            cacheFormatted = formatUsageValue(item.cacheRead, language),
                            reasoningFormatted = formatUsageValue(item.reasoning, language),
                            cnyRate = cnyRate,
                            tokenColors = tokenColors,
                            language = language
                        )
                    }
                }
            }
        }
    }
}

private fun modelCostLabel(
    bucket: ModelUsageBucket,
    s: com.yuzhiqiang.antigravity.i18n.Strings
): String = usageBucketCostLabel(bucket.costUsd, bucket.pricingMatched, bucket.costLowerBound, s)

internal fun usageBucketCostLabel(
    costUsd: Double,
    pricingMatched: Boolean,
    costLowerBound: Boolean,
    s: com.yuzhiqiang.antigravity.i18n.Strings
): String {
    if (!pricingMatched && costUsd <= 0.0) return s.usageCostUnavailable
    val amount = UsageNumberFormatter.formatUsdAmount(costUsd)
    return if (costLowerBound || !pricingMatched) {
        s.usageCostLowerBound(amount)
    } else {
        s.usageCostValue(amount)
    }
}

private fun formatUsageValue(value: Long, language: AppLanguage): String = UsageNumberFormatter.formatTokens(value, language)

@Composable
private fun ModelBreakdownRow(
    rank: Int,
    bucket: ModelUsageBucket,
    costFormatted: String,
    tokensFormatted: String,
    inputFormatted: String,
    outputFormatted: String,
    cacheFormatted: String,
    reasoningFormatted: String,
    cnyRate: Double,
    tokenColors: UsageTokenColors,
    language: AppLanguage
) {
    val s = strings()
    val isZh = language == AppLanguage.ZH_CN

    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .animateContentSize(
                animationSpec = spring(
                    stiffness = Spring.StiffnessMediumLow,
                    dampingRatio = Spring.DampingRatioNoBouncy
                )
            ),
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.surface.copy(alpha = 0.30f),
        border = androidx.compose.foundation.BorderStroke(
            0.5.dp,
            MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.20f)
        )
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(UsageVisualTokens.ModelList.headerGap),
                    modifier = Modifier.weight(1f)
                ) {
                    Box(
                        modifier = Modifier
                            .size(UsageVisualTokens.ModelList.rankBadgeSize)
                            .clip(CircleShape)
                            .background(if (rank <= 3) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceVariant),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = rank.toString(),
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontWeight = FontWeight.Bold,
                                fontSize = UsageVisualTokens.Typography.rankNumber
                            ),
                            color = if (rank <= 3) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                    Text(
                        text = bucket.displayName,
                        modifier = Modifier.weight(1f),
                        style = MaterialTheme.typography.bodyMedium.copy(
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Bold
                        ),
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    StudioTickerText(
                        text = s.usageTokensCount(tokensFormatted),
                        style = MaterialTheme.typography.bodyMedium.copy(
                            fontSize = UsageVisualTokens.Typography.heroSupporting,
                            fontWeight = FontWeight.Medium
                        ),
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    Row(
                        verticalAlignment = Alignment.Bottom,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        StudioTickerText(
                            text = costFormatted,
                            style = MaterialTheme.typography.bodyMedium.copy(
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Bold
                            ),
                            color = if (bucket.pricingMatched && bucket.costUsd > 0.0) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        if (isZh && bucket.pricingMatched && bucket.costUsd > 0.0) {
                            val cny = UsageNumberFormatter.formatCnyAmount(bucket.costUsd * cnyRate)
                            Text(
                                text = "≈ ¥$cny",
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.Medium
                                ),
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                                modifier = Modifier.padding(bottom = 1.dp)
                            )
                        }
                    }
                }
            }

            // 缓存创建并入输入展示，保持分段之和与总量一致。
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(UsageVisualTokens.ModelList.barHeight)
                    .clip(RoundedCornerShape(AppTokens.Radius.xs))
                    .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f))
            ) {
                TokenCompositionSegment(bucket.input + bucket.cacheWrite, tokenColors.input)
                TokenCompositionSegment(bucket.cacheRead, tokenColors.cacheRead)
                TokenCompositionSegment(bucket.output, tokenColors.output)
                TokenCompositionSegment(bucket.reasoning, tokenColors.reasoning)
                TokenCompositionSegment(bucket.unattributed, tokenColors.unattributed)
            }

            // 底部：结构化 Token 分项指标组（仅展示有数值的维度，避免界面排版拥挤）
            FlowRow(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(14.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (bucket.input + bucket.cacheWrite > 0L || bucket.totalTokens == 0L) {
                    ModelTokenDimensionItem(
                        label = s.usageTokenPromptInput,
                        value = inputFormatted,
                        dotColor = tokenColors.input
                    )
                }
                if (bucket.cacheRead > 0L) {
                    ModelTokenDimensionItem(
                        label = s.usageTokenCacheRead,
                        value = cacheFormatted,
                        dotColor = tokenColors.cacheRead
                    )
                }

                if (bucket.output > 0L) {
                    ModelTokenDimensionItem(
                        label = s.usageTokenModelOutput,
                        value = outputFormatted,
                        dotColor = tokenColors.output
                    )
                }
                if (bucket.reasoning > 0L) {
                    ModelTokenDimensionItem(
                        label = s.usageTokenThinking,
                        value = reasoningFormatted,
                        dotColor = tokenColors.reasoning
                    )
                }
                if (bucket.unattributed > 0L) {
                    ModelTokenDimensionItem(
                        label = s.usageTokenUnattributed,
                        value = UsageNumberFormatter.formatTokens(bucket.unattributed, language),
                        dotColor = tokenColors.unattributed
                    )
                }
            }
        }
    }
}

@Composable
private fun ModelTokenDimensionItem(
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
            text = label,
            style = MaterialTheme.typography.labelSmall.copy(
                fontSize = UsageVisualTokens.Typography.axisTime,
                fontWeight = FontWeight.Normal
            ),
            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
        )
        Text(
            text = value,
            style = MaterialTheme.typography.labelSmall.copy(
                fontSize = UsageVisualTokens.Typography.axisTime,
                fontWeight = FontWeight.SemiBold
            ),
            color = MaterialTheme.colorScheme.onSurface
        )
    }
}
