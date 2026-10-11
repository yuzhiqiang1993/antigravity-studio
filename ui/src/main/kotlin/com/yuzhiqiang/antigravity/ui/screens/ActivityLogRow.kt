package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.Text
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.HighlightedText
import com.yuzhiqiang.antigravity.ui.components.StatusBadge
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import androidx.compose.material3.Surface
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark

/**
 * 经过不可变 UI 模型解耦的活动日志列表项。
 *
 * 遵循 `/kmp-spec` 与 UDF 单向数据流规范：
 * 1. 列表项直接消费轻量、不可变的 [ActivityLogRowUiModel]，避免在每帧渲染重组中重复执行耗时的格式化计算；
 * 2. 对外提供稳定的不可变契约，赋予 Compose Compiler 完整的 Smart Recomposition Skipping 能力；
 * 3. 严格遵循 Slack Compose 规则，`modifier` 位于首个可选参数位置。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ActivityLogRow(
    uiModel: ActivityLogRowUiModel,
    searchQuery: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    isDebugMode: Boolean = false,
    isSelected: Boolean = false,
    s: Strings? = null,
    onCopyNotice: ((String) -> Unit)? = null
) {
    val strings = s ?: LocalStrings.current
    val platform = LocalDesktopPlatform.current
    val isDark = MaterialTheme.isDark
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val statusColors = AppStatusColors
    val statusColor = when {
        uiModel.isPending -> MaterialTheme.colorScheme.primary
        uiModel.isCancelled -> MaterialTheme.colorScheme.onSurfaceVariant
        uiModel.isSuccess -> statusColors.success
        else -> statusColors.error
    }

    val hoverLift = animateDpAsState(
        targetValue = if (isHovered) (-2).dp else 0.dp,
        animationSpec = tween(AppTokens.Motion.hover),
        label = "LogRowHoverLift"
    )

    ActivityLogRowContextMenuArea(
        uiModel = uiModel,
        onSelect = onClick,
        modifier = modifier,
        s = strings,
        onCopyNotice = onCopyNotice
    ) {
        OutlinedCard(
            modifier = Modifier
                .fillMaxWidth()
                .defaultMinSize(minHeight = 72.dp)
                .offset { IntOffset(0, hoverLift.value.roundToPx()) }
                .hoverable(interactionSource = interactionSource)
                .pointerHoverIcon(PointerIcon.Hand)
                .clickable(
                    interactionSource = interactionSource,
                    indication = ripple(color = MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)),
                    onClick = onClick
                ),
        shape = RoundedCornerShape(10.dp),
        elevation = CardDefaults.outlinedCardElevation(
            defaultElevation = 0.dp,
            hoveredElevation = 4.dp
        ),
        colors = CardDefaults.outlinedCardColors(
            containerColor = if (isSelected) {
                MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.25f)
            } else if (isHovered) {
                MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f)
            } else {
                MaterialTheme.colorScheme.surface
            }
        ),
        border = BorderStroke(
            1.dp,
            if (isSelected) {
                MaterialTheme.colorScheme.primary
            } else if (isHovered) {
                MaterialTheme.colorScheme.primary.copy(alpha = 0.60f)
            } else {
                StudioGlassTokens.cleanBorderColor()
            }
        )
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .drawBehind {
                    drawRect(
                        color = statusColor,
                        size = Size(4.dp.toPx(), size.height)
                    )
                }
                .padding(horizontal = 16.dp, vertical = 14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            val subtitleText = uiModel.subtitleText

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Row(
                    modifier = Modifier.weight(1f).padding(end = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    ActivityEndpointBadge(uiModel = uiModel.endpointBadge)

                    val shouldShowPath =
                        isDebugMode || (searchQuery.isNotBlank() && uiModel.path.contains(searchQuery, ignoreCase = true))
                    if (shouldShowPath) {
                        HighlightedText(
                            text = uiModel.path,
                            query = searchQuery,
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontSize = 12.sp,
                                fontFamily = FontFamily.Monospace
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                            maxLines = 1,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                    }

                    if (subtitleText.isNotEmpty()) {
                        HighlightedText(
                            text = subtitleText,
                            query = searchQuery,
                            style = MaterialTheme.typography.bodyMedium.copy(
                                fontSize = 14.sp,
                                fontWeight = FontWeight.SemiBold
                            ),
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1
                        )
                    }

                    if (isDebugMode && uiModel.upstreamModel != null) {
                        val upstreamTooltipText = if (uiModel.isUpstreamModelReported) {
                            strings.topologyTickerUpstreamModelTooltip
                        } else {
                            strings.topologyTickerUpstreamModel(uiModel.upstreamModel)
                        }
                        StudioTooltip(text = upstreamTooltipText) {
                            Surface(
                                shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.55f else 0.70f),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.40f)),
                                modifier = Modifier
                                    .pointerHoverIcon(PointerIcon.Hand)
                                    .clickable {
                                        if (platform.copyToClipboard(uiModel.upstreamModel)) {
                                            if (onCopyNotice != null) {
                                                onCopyNotice(strings.commonCopied)
                                            } else {
                                                UiEventBus.showNotice(strings.commonCopied, NoticeKind.SUCCESS)
                                            }
                                        }
                                    }
                            ) {
                                HighlightedText(
                                    text = strings.topologyTickerUpstreamModel(uiModel.upstreamModel),
                                    query = searchQuery,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 11.sp,
                                        fontFamily = FontFamily.Monospace,
                                        fontWeight = FontWeight.Medium
                                    ),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.5.dp)
                                )
                            }
                        }
                    }
                }

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            text = uiModel.mainTime,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontSize = 12.sp,
                                fontFamily = FontFamily.Monospace,
                                fontWeight = FontWeight.Medium
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f)
                        )
                        if (uiModel.millisPart.isNotEmpty()) {
                            Text(
                                text = uiModel.millisPart,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontSize = 11.sp,
                                    fontFamily = FontFamily.Monospace
                                ),
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.40f)
                            )
                        }
                    }

                    StatusBadge(
                        text = uiModel.statusText,
                        tone = uiModel.statusTone,
                        showDot = uiModel.isPending,
                        pulse = uiModel.isPending
                    )
                    if (uiModel.executionWorkingText != null && uiModel.executionWorkingTone != null) {
                        StatusBadge(
                            text = uiModel.executionWorkingText,
                            tone = uiModel.executionWorkingTone,
                            showDot = uiModel.isExecutionWorking
                        )
                    }
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                FlowRow(
                    modifier = Modifier.weight(1f, fill = false).padding(end = 12.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    uiModel.clientSource?.let { ClientSourceBadge(it) }
                    uiModel.accountBadge?.let { AccountBadge(uiModel = it) }
                    uiModel.sessionId?.let { sessionId ->
                        SessionBadge(sessionId = sessionId, s = strings, onCopyNotice = onCopyNotice)
                    }
                }
                ActivityRowMetricsSummary(uiModel = uiModel)
            }

            val errorMessage = uiModel.errorMessage
            if (!errorMessage.isNullOrBlank()) {
                HighlightedText(
                    text = errorMessage,
                    query = searchQuery,
                    style = MaterialTheme.typography.bodySmall.copy(
                        fontFamily = FontFamily.Monospace,
                        fontSize = 12.sp
                    ),
                    color = MaterialTheme.colorScheme.error,
                    maxLines = 3
                )
            }
        }
    }
}
}

/**
 * 兼容性重载：接收原始领域数据模型 [ActivityLog]，在调用方未预提取 UI 模型时
 * 通过 `remember` 进行局部记忆映射，无缝向后兼容。
 */
@Composable
internal fun ActivityLogRow(
    log: ActivityLog,
    s: Strings,
    searchQuery: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    isDebugMode: Boolean = false,
    isPrivacyMode: Boolean = false,
    isSelected: Boolean = false,
    onCopyNotice: ((String) -> Unit)? = null,
    execution: ActivityExecutionState? = null,
    cost: ActivityCostEstimate? = null
) {
    val uiModel = remember(log, isPrivacyMode, execution, cost, s) {
        log.toUiModel(
            s = s,
            isPrivacyMode = isPrivacyMode,
            execution = execution,
            cost = cost
        )
    }
    ActivityLogRow(
        uiModel = uiModel,
        searchQuery = searchQuery,
        onClick = onClick,
        modifier = modifier,
        isDebugMode = isDebugMode,
        isSelected = isSelected,
        s = s,
        onCopyNotice = onCopyNotice
    )
}
