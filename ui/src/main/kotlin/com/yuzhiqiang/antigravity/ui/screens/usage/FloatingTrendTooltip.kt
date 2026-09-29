package com.yuzhiqiang.antigravity.ui.screens.usage

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.domain.model.usage.DailyUsageBucket
import com.yuzhiqiang.antigravity.ui.i18n.strings

/**
 * 顶层悬浮气泡 Tooltip：
 * 位于 StudioGlassCard 外部，拥有最高层级并可超出卡片边界覆盖上方其他模块。
 * 绝对不拦截底层鼠标事件，彻底消除闪烁。
 */
@Composable
internal fun FloatingTrendTooltip(
    bucket: DailyUsageBucket,
    colors: UsageTokenColors,
    anchorX: Dp,
    containerWidth: Dp,
    language: AppLanguage,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val tooltipWidth = UsageVisualTokens.Tooltip.width
    val leftOffset =
        (anchorX - tooltipWidth / 2).coerceIn(12.dp, (containerWidth - tooltipWidth - 12.dp).coerceAtLeast(12.dp))
    val costText = usageBucketCostLabel(
        bucket.costUsd,
        bucket.pricingMatched,
        bucket.costLowerBound,
        s
    )
    val arrowWidth = UsageVisualTokens.Tooltip.arrowWidth
    val arrowHeight = UsageVisualTokens.Tooltip.arrowHeight
    val arrowOffsetX = (anchorX - leftOffset - arrowWidth / 2).coerceIn(8.dp, tooltipWidth - 8.dp - arrowWidth)

    Column(
        modifier = modifier
            .offset { IntOffset(leftOffset.roundToPx(), 8.dp.roundToPx()) }
            .width(tooltipWidth)
    ) {
        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .border(
                    width = UsageVisualTokens.Tooltip.borderWidth,
                    color = UsageVisualTokens.Tooltip.borderColor,
                    shape = RoundedCornerShape(UsageVisualTokens.Tooltip.cornerRadius)
                ),
            shape = RoundedCornerShape(UsageVisualTokens.Tooltip.cornerRadius),
            color = UsageVisualTokens.Tooltip.backgroundColor,
            shadowElevation = 16.dp
        ) {
            Column(
                modifier = Modifier.padding(
                    horizontal = UsageVisualTokens.Tooltip.paddingHorizontal,
                    vertical = UsageVisualTokens.Tooltip.paddingVertical
                ),
                verticalArrangement = Arrangement.spacedBy(UsageVisualTokens.Tooltip.rowSpacing)
            ) {
                // 时间标题
                Text(
                    text = formatDateLabel(bucket.date, language),
                    style = MaterialTheme.typography.labelMedium.copy(
                        fontSize = UsageVisualTokens.Typography.tooltipTitle,
                        fontWeight = FontWeight.Bold
                    ),
                    color = Color.White
                )

                // Token 使用量
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = "${s.usageKpiTotalTokensTitle}:",
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = UsageVisualTokens.Typography.tooltipLabel),
                        color = Color.White.copy(alpha = 0.8f)
                    )
                    Text(
                        text = UsageNumberFormatter.formatTokens(bucket.totalTokens, language),
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = UsageVisualTokens.Typography.tooltipValue,
                            fontWeight = FontWeight.Bold
                        ),
                        color = UsageVisualTokens.Tooltip.tokenHighlightColor
                    )
                }

                // 调用次数
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = "${s.usageKpiCallsTitle}:",
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = UsageVisualTokens.Typography.tooltipLabel),
                        color = Color.White.copy(alpha = 0.7f)
                    )
                    Text(
                        text = UsageNumberFormatter.formatCount(bucket.calls),
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = UsageVisualTokens.Typography.tooltipLabel,
                            fontWeight = FontWeight.Medium
                        ),
                        color = Color.White.copy(alpha = 0.95f)
                    )
                }

                if (bucket.totalTokens > 0L) {
                    // 输入
                    TooltipLine(
                        label = s.usageTokenPromptInput,
                        value = UsageNumberFormatter.formatTokens(bucket.input + bucket.cacheWrite, language)
                    )

                    TooltipLine(
                        label = s.usageTokenCacheRead,
                        value = UsageNumberFormatter.formatTokens(bucket.cacheRead, language)
                    )

                    // 输出
                    TooltipLine(
                        label = s.usageTokenModelOutput,
                        value = UsageNumberFormatter.formatTokens(bucket.output, language)
                    )

                    // 思考推理 (if > 0)
                    if (bucket.reasoning > 0L) {
                        TooltipLine(
                            label = s.usageTokenThinking,
                            value = UsageNumberFormatter.formatTokens(bucket.reasoning, language)
                        )
                    }

                    if (bucket.unattributed > 0L) {
                        TooltipLine(
                            label = s.usageTokenUnattributed,
                            value = UsageNumberFormatter.formatTokens(bucket.unattributed, language)
                        )
                    }
                }

                // 费用
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = "${s.usageKpiCostTitle}:",
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = UsageVisualTokens.Typography.tooltipLabel),
                        color = Color.White.copy(alpha = 0.7f)
                    )
                    Text(
                        text = costText,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = UsageVisualTokens.Typography.tooltipLabel,
                            fontWeight = FontWeight.Bold
                        ),
                        color = UsageVisualTokens.Tooltip.costHighlightColor
                    )
                }
            }
        }

        // 气泡底部向下小三角形箭头
        Canvas(
            modifier = Modifier
                .offset { IntOffset(arrowOffsetX.roundToPx(), (-1).dp.roundToPx()) }
                .size(width = arrowWidth, height = arrowHeight)
        ) {
            val arrowPath = Path().apply {
                moveTo(0f, 0f)
                lineTo(size.width, 0f)
                lineTo(size.width / 2f, size.height)
                close()
            }
            drawPath(path = arrowPath, color = UsageVisualTokens.Tooltip.backgroundColor)
        }
    }
}

@Composable
private fun TooltipLine(
    label: String,
    value: String,
    subdued: Boolean = false
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = "$label:",
            style = MaterialTheme.typography.labelSmall.copy(fontSize = UsageVisualTokens.Typography.tooltipLabel),
            color = if (subdued) Color.White.copy(alpha = 0.55f) else Color.White.copy(alpha = 0.7f)
        )
        Text(
            text = value,
            style = MaterialTheme.typography.labelSmall.copy(
                fontSize = UsageVisualTokens.Typography.tooltipLabel,
                fontWeight = if (subdued) FontWeight.Normal else FontWeight.Medium
            ),
            color = if (subdued) Color.White.copy(alpha = 0.75f) else Color.White.copy(alpha = 0.95f)
        )
    }
}
