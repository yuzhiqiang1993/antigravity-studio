package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import com.yuzhiqiang.antigravity.domain.model.displayTotalTokens
import com.yuzhiqiang.antigravity.ui.utils.activityTokenDetails
import com.yuzhiqiang.antigravity.ui.utils.formatActivityTokens
import com.yuzhiqiang.antigravity.ui.utils.formatActivityCost
import com.yuzhiqiang.antigravity.ui.utils.activityCostTooltip
import com.yuzhiqiang.antigravity.ui.utils.formatDuration
import com.yuzhiqiang.antigravity.ui.utils.getDurationLatencyTier
import com.yuzhiqiang.antigravity.ui.utils.getFirstTokenLatencyTier
import com.yuzhiqiang.antigravity.ui.utils.toColor
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.effectiveRoutingStrategy
import com.yuzhiqiang.antigravity.domain.model.routing.RouteAttributionSummary
import com.yuzhiqiang.antigravity.domain.model.AgentActionClassifier
import com.yuzhiqiang.antigravity.domain.model.AgentActionType
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.components.StudioSessionIdBadge
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.ui.theme.statusColors
import com.yuzhiqiang.antigravity.ui.utils.formatLogTimestamp

internal fun formatLogTime(timestampMs: Long): String = formatLogTimestamp(timestampMs)

@Composable
internal fun ActionTypeBadge(
    displayName: String,
    icon: ImageVector,
    containerColor: Color,
    contentColor: Color,
    borderColor: Color,
    modifier: Modifier = Modifier,
    isBold: Boolean = true
) {
    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
        color = containerColor,
        border = BorderStroke(1.dp, borderColor),
        modifier = modifier
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp),
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp)
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                modifier = Modifier.size(13.dp),
                tint = contentColor
            )
            Text(
                text = displayName,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 12.sp,
                    fontWeight = if (isBold) FontWeight.SemiBold else FontWeight.Medium
                ),
                color = contentColor,
                maxLines = 1
            )
        }
    }
}

@Composable
internal fun MetricPill(
    icon: ImageVector,
    text: String,
    color: Color,
    modifier: Modifier = Modifier,
    tooltip: String? = null
) {
    val pillContent = @Composable {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = color.copy(alpha = 0.10f),
            border = BorderStroke(1.dp, color.copy(alpha = 0.22f)),
            modifier = modifier
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    modifier = Modifier.size(13.dp),
                    tint = color
                )
                Text(
                    text = text,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold
                    ),
                    color = color
                )
            }
        }
    }

    if (!tooltip.isNullOrBlank()) {
        StudioTooltip(text = tooltip) {
            pillContent()
        }
    } else {
        pillContent()
    }
}

@Composable
internal fun ClientSourceBadge(
    clientSource: String,
    modifier: Modifier = Modifier
) {
    val source = com.yuzhiqiang.antigravity.domain.model.resolveActivityClientSource(clientSource)
    val type = source.type
    val isVsCode = type == com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.VSCODE
    val isJetBrains = type in setOf(com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.JETBRAINS,
        com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.INTELLIJ_IDEA,
        com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.ANDROID_STUDIO)
    val isZed = type == com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.ZED
    val isXcode = type == com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.XCODE
    val isIde = type == com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.IDE
    val isApp = type == com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.STANDALONE_APP
    val isCli = type == com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.CLI

    val icon = when {
        isVsCode -> Icons.Outlined.Extension
        isJetBrains -> Icons.Outlined.Code
        isZed -> Icons.Outlined.Bolt
        isXcode -> Icons.Outlined.DesktopMac
        isApp -> Icons.Outlined.DesktopMac
        isIde -> Icons.Outlined.Code
        isCli -> Icons.Outlined.Terminal
        else -> Icons.Outlined.Apps
    }

    val (bg, textColor) = when {
        isVsCode -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.60f) to MaterialTheme.colorScheme.primary
        isJetBrains -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.65f) to MaterialTheme.colorScheme.onTertiaryContainer
        isZed -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.65f) to MaterialTheme.colorScheme.secondary
        isXcode -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.50f) to MaterialTheme.colorScheme.primary
        isIde -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.55f) to MaterialTheme.colorScheme.onPrimaryContainer
        isApp -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.55f) to MaterialTheme.colorScheme.onSecondaryContainer
        isCli -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.75f) to MaterialTheme.colorScheme.onSurfaceVariant
        else -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.60f) to MaterialTheme.colorScheme.onSurfaceVariant
    }

    val displayLabel = source.displayName

    Surface(
        color = bg,
        shape = RoundedCornerShape(AppTokens.Radius.pill),
        border = BorderStroke(1.dp, textColor.copy(alpha = 0.15f)),
        modifier = modifier
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                modifier = Modifier.size(13.dp),
                tint = textColor
            )
            Text(
                text = displayLabel,
                style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp),
                fontWeight = FontWeight.SemiBold,
                color = textColor
            )
        }
    }
}

@Composable
internal fun AccountBadge(
    uiModel: ActivityAccountBadgeUiModel,
    modifier: Modifier = Modifier
) {
    val email = uiModel.displayEmail
    val isDifferentAccount = uiModel.isDifferentAccount
    val effectiveStrategy = uiModel.strategy

    val isFailoverRelayed = effectiveStrategy == AccountPoolRelayStrategy.FAILOVER_RELAY && isDifferentAccount
    val isExpiringRelayed = effectiveStrategy == AccountPoolRelayStrategy.RESET_FIRST && isDifferentAccount
    val isRoundRobin = effectiveStrategy == AccountPoolRelayStrategy.ROUND_ROBIN
    val isStickySession = effectiveStrategy == AccountPoolRelayStrategy.STICKY_SESSION

    val icon = when {
        isFailoverRelayed -> Icons.Outlined.Bolt
        isExpiringRelayed -> Icons.Outlined.Schedule
        isRoundRobin -> Icons.Outlined.Autorenew
        isStickySession -> Icons.Outlined.Link
        else -> Icons.Outlined.AccountCircle
    }

    val containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.58f)
    val border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.75f))

    val tooltipText = uiModel.tooltipText
    val strategyPrefix = uiModel.strategyPrefix

    StudioTooltip(text = tooltipText) {
        Surface(
            shape = RoundedCornerShape(AppTokens.Radius.pill),
            color = containerColor,
            border = border,
            modifier = modifier
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    modifier = Modifier.size(13.dp),
                    tint = MaterialTheme.colorScheme.primary
                )
                Text(
                    text = buildAnnotatedString {
                        withStyle(SpanStyle(color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.SemiBold)) {
                            append(strategyPrefix)
                        }
                        withStyle(
                            SpanStyle(
                                color = MaterialTheme.colorScheme.onSurface,
                                fontWeight = if (isDifferentAccount) FontWeight.SemiBold else FontWeight.Medium
                            )
                        ) {
                            append(email)
                        }
                    },
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 12.sp,
                    ),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = 260.dp)
                )
            }
        }
    }
}

@Composable
internal fun AccountBadge(
    log: ActivityLog,
    isPrivacyMode: Boolean,
    attribution: RouteAttributionSummary,
    modifier: Modifier = Modifier
) {
    val email = log.routedAccountEmail.orEmpty()
    val hostEmail = log.hostAccountEmail ?: email
    val displayEmail = if (isPrivacyMode) AppLog.maskEmail(email) else email
    val isDifferentAccount = email != hostEmail || log.isRelayed
    val effectiveStrategy = log.effectiveRoutingStrategy
    val uiModel = remember(log, isPrivacyMode, attribution) {
        ActivityAccountBadgeUiModel(
            displayEmail = displayEmail,
            strategyPrefix = "${attribution.strategyDisplayName} · ",
            tooltipText = attribution.singleLineHeadline,
            strategy = effectiveStrategy,
            isDifferentAccount = isDifferentAccount
        )
    }
    AccountBadge(uiModel = uiModel, modifier = modifier)
}

@Composable
internal fun SessionBadge(
    sessionId: String,
    s: Strings,
    onCopyNotice: ((String) -> Unit)?,
    modifier: Modifier = Modifier
) {
    val platform = LocalDesktopPlatform.current
    StudioSessionIdBadge(
        sessionId = sessionId,
        onClick = {
            platform.copyToClipboard(sessionId)
            onCopyNotice?.invoke(s.sessionsCopySessionIdSuccess)
        },
        tooltip = s.sessionsCopySessionId,
        modifier = modifier
    )
}

@Composable
internal fun ActivityEndpointBadge(
    uiModel: ActivityEndpointUiModel,
    modifier: Modifier = Modifier
) {
    val endpointDisplayName = uiModel.displayName
    val endpointIcon = when (uiModel.visualCategory) {
        ActivityEndpointVisualCategory.COMPRESSION_TASK -> Icons.Outlined.Compress
        ActivityEndpointVisualCategory.TITLE_GEN -> Icons.Outlined.AutoFixHigh
        ActivityEndpointVisualCategory.TERMINAL_CLASSIFIER -> Icons.Outlined.DataObject
        ActivityEndpointVisualCategory.WEB_SEARCH -> Icons.Outlined.Language
        ActivityEndpointVisualCategory.COMMAND_EXEC -> Icons.Outlined.Terminal
        ActivityEndpointVisualCategory.CODE_EDIT -> Icons.Outlined.Edit
        ActivityEndpointVisualCategory.CODE_SEARCH -> Icons.Outlined.Search
        ActivityEndpointVisualCategory.FILE_READ -> Icons.Outlined.Description
        ActivityEndpointVisualCategory.SUBAGENT -> Icons.Outlined.SmartToy
        ActivityEndpointVisualCategory.CUSTOM_TOOL -> Icons.Outlined.Extension
        ActivityEndpointVisualCategory.AI_CHAT -> {
            if (uiModel.isPending) Icons.Outlined.AutoAwesome
            else Icons.Outlined.Forum
        }
        ActivityEndpointVisualCategory.DEFAULT -> Icons.Outlined.Http
    }

    val endpointBadgeContainerColor = when (uiModel.visualCategory) {
        ActivityEndpointVisualCategory.COMPRESSION_TASK -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.65f)
        ActivityEndpointVisualCategory.TITLE_GEN -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.65f)
        ActivityEndpointVisualCategory.WEB_SEARCH -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.60f)
        ActivityEndpointVisualCategory.TERMINAL_CLASSIFIER -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.65f)
        ActivityEndpointVisualCategory.COMMAND_EXEC -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.70f)
        ActivityEndpointVisualCategory.CODE_EDIT -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.70f)
        ActivityEndpointVisualCategory.CODE_SEARCH -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.55f)
        ActivityEndpointVisualCategory.FILE_READ -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.65f)
        ActivityEndpointVisualCategory.SUBAGENT -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.65f)
        ActivityEndpointVisualCategory.CUSTOM_TOOL -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.65f)
        ActivityEndpointVisualCategory.AI_CHAT -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.60f)
        ActivityEndpointVisualCategory.DEFAULT -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.60f)
    }
    val endpointBadgeContentColor = when (uiModel.visualCategory) {
        ActivityEndpointVisualCategory.COMPRESSION_TASK -> MaterialTheme.colorScheme.onTertiaryContainer
        ActivityEndpointVisualCategory.TITLE_GEN -> MaterialTheme.colorScheme.onSecondaryContainer
        ActivityEndpointVisualCategory.WEB_SEARCH -> MaterialTheme.colorScheme.onSecondaryContainer
        ActivityEndpointVisualCategory.TERMINAL_CLASSIFIER -> MaterialTheme.colorScheme.onSurfaceVariant
        ActivityEndpointVisualCategory.COMMAND_EXEC -> MaterialTheme.colorScheme.onSecondaryContainer
        ActivityEndpointVisualCategory.CODE_EDIT -> MaterialTheme.colorScheme.onTertiaryContainer
        ActivityEndpointVisualCategory.CODE_SEARCH -> MaterialTheme.colorScheme.primary
        ActivityEndpointVisualCategory.FILE_READ -> MaterialTheme.colorScheme.onSurfaceVariant
        ActivityEndpointVisualCategory.SUBAGENT -> MaterialTheme.colorScheme.onPrimaryContainer
        ActivityEndpointVisualCategory.CUSTOM_TOOL -> MaterialTheme.colorScheme.onSecondaryContainer
        ActivityEndpointVisualCategory.AI_CHAT -> MaterialTheme.colorScheme.primary
        ActivityEndpointVisualCategory.DEFAULT -> MaterialTheme.colorScheme.onSurfaceVariant
    }
    val endpointBadgeBorderColor = when (uiModel.visualCategory) {
        ActivityEndpointVisualCategory.COMPRESSION_TASK -> MaterialTheme.colorScheme.tertiary.copy(alpha = 0.45f)
        ActivityEndpointVisualCategory.TITLE_GEN -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f)
        ActivityEndpointVisualCategory.WEB_SEARCH -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f)
        ActivityEndpointVisualCategory.TERMINAL_CLASSIFIER -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.50f)
        ActivityEndpointVisualCategory.COMMAND_EXEC -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f)
        ActivityEndpointVisualCategory.CODE_EDIT -> MaterialTheme.colorScheme.tertiary.copy(alpha = 0.45f)
        ActivityEndpointVisualCategory.CODE_SEARCH -> MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
        ActivityEndpointVisualCategory.FILE_READ -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)
        ActivityEndpointVisualCategory.SUBAGENT -> MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
        ActivityEndpointVisualCategory.CUSTOM_TOOL -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f)
        ActivityEndpointVisualCategory.AI_CHAT -> MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
        ActivityEndpointVisualCategory.DEFAULT -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.40f)
    }

    val isBold = uiModel.visualCategory in setOf(
        ActivityEndpointVisualCategory.AI_CHAT,
        ActivityEndpointVisualCategory.COMPRESSION_TASK,
        ActivityEndpointVisualCategory.TITLE_GEN,
        ActivityEndpointVisualCategory.TERMINAL_CLASSIFIER,
        ActivityEndpointVisualCategory.WEB_SEARCH
    )

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
        modifier = modifier
    ) {
        ActionTypeBadge(
            displayName = endpointDisplayName,
            icon = endpointIcon,
            containerColor = endpointBadgeContainerColor,
            contentColor = endpointBadgeContentColor,
            borderColor = endpointBadgeBorderColor,
            isBold = isBold
        )

        uiModel.retryBadgeText?.let { retryText ->
            Surface(
                shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                color = MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.70f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.tertiary.copy(alpha = 0.40f))
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp)
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Refresh,
                        contentDescription = null,
                        modifier = Modifier.size(13.dp),
                        tint = MaterialTheme.colorScheme.onTertiaryContainer
                    )
                    Text(
                        text = retryText,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Bold
                        ),
                        color = MaterialTheme.colorScheme.onTertiaryContainer
                    )
                }
            }
        }
    }
}

@Composable
internal fun ActivityEndpointBadge(
    log: ActivityLog,
    s: Strings,
    modifier: Modifier = Modifier
) {
    val endpointInfo = remember(log.path) { ActivityEndpointRegistry.resolve(log.path) }
    val isAiChat = endpointInfo.category == ActivityEndpointCategory.AI_CHAT || endpointInfo.category == ActivityEndpointCategory.CODE_ASSIST
    val actionType = remember(log.toolCallName) { AgentActionClassifier.classify(log.toolCallName) }

    val visualCategory = when (log.compressionState) {
        ContextCompressionState.COMPRESSION_TASK -> ActivityEndpointVisualCategory.COMPRESSION_TASK
        ContextCompressionState.TITLE_GENERATION -> ActivityEndpointVisualCategory.TITLE_GEN
        ContextCompressionState.TERMINAL_CLASSIFIER -> ActivityEndpointVisualCategory.TERMINAL_CLASSIFIER
        ContextCompressionState.WEB_SEARCH -> ActivityEndpointVisualCategory.WEB_SEARCH
        else -> when (actionType) {
            AgentActionType.CODE_SEARCH -> ActivityEndpointVisualCategory.CODE_SEARCH
            AgentActionType.FILE_READ -> ActivityEndpointVisualCategory.FILE_READ
            AgentActionType.CODE_EDIT -> ActivityEndpointVisualCategory.CODE_EDIT
            AgentActionType.COMMAND_EXEC -> ActivityEndpointVisualCategory.COMMAND_EXEC
            AgentActionType.WEB_SEARCH -> ActivityEndpointVisualCategory.WEB_SEARCH
            AgentActionType.SUBAGENT -> ActivityEndpointVisualCategory.SUBAGENT
            AgentActionType.CUSTOM_TOOL -> ActivityEndpointVisualCategory.CUSTOM_TOOL
            AgentActionType.CHAT_RESPONSE -> if (isAiChat) ActivityEndpointVisualCategory.AI_CHAT else ActivityEndpointVisualCategory.DEFAULT
        }
    }

    val phase = log.requestPhase
    val displayName = if (log.isPending && phase != null) {
        s.activityRequestPhase(phase)
    } else when (log.compressionState) {
        ContextCompressionState.COMPRESSION_TASK -> s.activityEndpointCompressionTask
        ContextCompressionState.TITLE_GENERATION -> s.activityEndpointTitleGen
        ContextCompressionState.TERMINAL_CLASSIFIER -> s.activityEndpointTerminalClassifier
        ContextCompressionState.WEB_SEARCH -> s.activityEndpointWebSearch
        else -> when (actionType) {
            AgentActionType.CODE_SEARCH -> s.activityEndpointCodeSearch
            AgentActionType.FILE_READ -> s.activityEndpointFileRead
            AgentActionType.CODE_EDIT -> s.activityEndpointCodeEdit
            AgentActionType.COMMAND_EXEC -> s.activityEndpointCommandExec
            AgentActionType.WEB_SEARCH -> s.activityEndpointWebSearchTool
            AgentActionType.SUBAGENT -> s.activityEndpointSubagent
            AgentActionType.CUSTOM_TOOL -> s.activityEndpointCustomTool(log.toolCallName.orEmpty())
            AgentActionType.CHAT_RESPONSE -> {
                if (isAiChat) {
                    if (log.isPending) s.activityEndpointPendingResponse
                    else s.activityEndpointChatResponse
                } else {
                    s.activityEndpointDisplayName(log.path).ifBlank { log.path.ifBlank { "/" } }
                }
            }
        }
    }

    val uiModel = remember(displayName, visualCategory, log.isPending, log.retryCount, s) {
        ActivityEndpointUiModel(
            displayName = displayName,
            visualCategory = visualCategory,
            isPending = log.isPending,
            retryBadgeText = if (log.retryCount > 0) s.activityRetryBadge(log.retryCount) else null
        )
    }

    ActivityEndpointBadge(uiModel = uiModel, modifier = modifier)
}

@Composable
internal fun ActivityTokenMetricsRow(
    log: ActivityLog,
    s: Strings,
    modifier: Modifier = Modifier,
    cost: ActivityCostEstimate? = null
) {
    val total = log.displayTotalTokens ?: return
    Row(
        modifier = modifier,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        StudioTooltip(activityTokenDetails(log, s)) {
            Text(
                text = formatActivityTokens(total),
                style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
        if (cost != null && (cost.costUsd ?: 0.0) > 0.0) {
            StudioTooltip(activityCostTooltip(cost, s)) {
                Text(
                    text = formatActivityCost(cost, s),
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                    color = MaterialTheme.colorScheme.primary
                )
            }
        }
    }
}

/**
 * 日志行右侧指标链条：首字耗时、总耗时、Token数、预估费用纯文字排布，以居中点 (·) 分割
 */
@Composable
internal fun ActivityRowMetricsSummary(
    uiModel: ActivityLogRowUiModel,
    modifier: Modifier = Modifier
) {
    val items = buildList<@Composable () -> Unit> {
        val firstText = uiModel.firstTokenText
        val firstTier = uiModel.firstTokenTier
        val firstTooltip = uiModel.firstTokenTooltip
        if (firstText != null) {
            add {
                val color = firstTier.toColor()
                if (firstTooltip != null) {
                    StudioTooltip(firstTooltip) {
                        Text(
                            text = firstText,
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                            color = color
                        )
                    }
                } else {
                    Text(
                        text = firstText,
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                        color = color
                    )
                }
            }
        }
        val durationText = uiModel.durationText
        val durationTier = uiModel.durationTier
        if (durationText != null) {
            add {
                val color = durationTier.toColor(defaultColor = MaterialTheme.colorScheme.primary)
                Text(
                    text = durationText,
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                    color = color
                )
            }
        }
        val totalTokensText = uiModel.totalTokensText
        val tokensTooltip = uiModel.tokensTooltip
        val costText = uiModel.costText
        val costTooltip = uiModel.costTooltip
        if (totalTokensText != null || costText != null) {
            add {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (totalTokensText != null) {
                        if (tokensTooltip != null) {
                            StudioTooltip(tokensTooltip) {
                                Text(
                                    text = totalTokensText,
                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        } else {
                            Text(
                                text = totalTokensText,
                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }
                    if (costText != null) {
                        if (costTooltip != null) {
                            StudioTooltip(costTooltip) {
                                Text(
                                    text = costText,
                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                                    color = MaterialTheme.colorScheme.primary
                                )
                            }
                        } else {
                            Text(
                                text = costText,
                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                                color = MaterialTheme.colorScheme.primary
                            )
                        }
                    }
                }
            }
        }
    }

    if (items.isEmpty()) return

    FlowRow(
        modifier = modifier,
        horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
        verticalArrangement = Arrangement.Center
    ) {
        items.forEachIndexed { index, item ->
            if (index > 0) {
                Text(
                    text = "·",
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Bold),
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.40f)
                )
            }
            item()
        }
    }
}

@Composable
internal fun ActivityRowMetricsSummary(
    log: ActivityLog,
    s: Strings,
    requestPending: Boolean,
    cost: ActivityCostEstimate?,
    modifier: Modifier = Modifier
) {
    val items = buildList<@Composable () -> Unit> {
        val firstMs = log.firstTokenMs ?: log.firstTextMs
        if (firstMs != null && firstMs >= 0L) {
            add {
                val text = "${s.activityFirstTokenLabel} ${formatDuration(firstMs)}"
                val color = getFirstTokenLatencyTier(firstMs).toColor()
                StudioTooltip(s.activityFirstTextExplanation) {
                    Text(
                        text = text,
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                        color = color
                    )
                }
            }
        }
        if (!requestPending) {
            add {
                val text = "${s.activityDurationLabel} ${formatDuration(log.durationMs)}"
                val color = getDurationLatencyTier(log.durationMs).toColor(defaultColor = MaterialTheme.colorScheme.primary)
                Text(
                    text = text,
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                    color = color
                )
            }
        }
        val total = log.displayTotalTokens
        val hasCost = cost != null && (cost.costUsd ?: 0.0) > 0.0
        if (total != null || hasCost) {
            add {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (total != null) {
                        StudioTooltip(activityTokenDetails(log, s)) {
                            Text(
                                text = formatActivityTokens(total),
                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }
                    if (hasCost) {
                        StudioTooltip(activityCostTooltip(cost, s)) {
                            Text(
                                text = formatActivityCost(cost, s),
                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                                color = MaterialTheme.colorScheme.primary
                            )
                        }
                    }
                }
            }
        }
    }

    if (items.isEmpty()) return

    FlowRow(
        modifier = modifier,
        horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
        verticalArrangement = Arrangement.Center
    ) {
        items.forEachIndexed { index, item ->
            if (index > 0) {
                Text(
                    text = "·",
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontWeight = FontWeight.Bold),
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.40f)
                )
            }
            item()
        }
    }
}
