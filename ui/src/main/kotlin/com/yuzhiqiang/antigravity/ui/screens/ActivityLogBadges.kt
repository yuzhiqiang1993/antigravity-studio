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
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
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
import com.yuzhiqiang.antigravity.domain.model.AgentActionClassifier
import com.yuzhiqiang.antigravity.domain.model.AgentActionType
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private val LOG_TIME_FORMATTER = DateTimeFormatter.ofPattern("HH:mm:ss.SSS")
    .withZone(ZoneId.systemDefault())

internal fun formatLogTime(timestampMs: Long): String {
    return try {
        LOG_TIME_FORMATTER.format(Instant.ofEpochMilli(timestampMs))
    } catch (_: Exception) {
        "-"
    }
}

@Composable
internal fun ActionTypeBadge(
    displayName: String,
    icon: ImageVector,
    containerColor: Color,
    contentColor: Color,
    borderColor: Color,
    isBold: Boolean = true,
    modifier: Modifier = Modifier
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
    tooltip: String? = null,
    modifier: Modifier = Modifier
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
    email: String,
    hostEmail: String,
    strategy: AccountPoolRelayStrategy?,
    isRelayed: Boolean,
    isPrivacyMode: Boolean,
    s: Strings,
    modifier: Modifier = Modifier
) {
    val displayEmail = if (isPrivacyMode) AppLog.maskEmail(email) else email
    val displayHostEmail = if (isPrivacyMode) AppLog.maskEmail(hostEmail) else hostEmail

    val isDifferentAccount = email != hostEmail || isRelayed
    val effectiveStrategy = strategy ?: if (isRelayed) AccountPoolRelayStrategy.FAILOVER_RELAY else null

    val isFailoverRelayed = effectiveStrategy == AccountPoolRelayStrategy.FAILOVER_RELAY && isDifferentAccount
    val isRoundRobin = effectiveStrategy == AccountPoolRelayStrategy.ROUND_ROBIN
    val isStickySession = effectiveStrategy == AccountPoolRelayStrategy.STICKY_SESSION

    val icon = when {
        isFailoverRelayed -> Icons.Outlined.Bolt
        isRoundRobin -> Icons.Outlined.Autorenew
        isStickySession -> Icons.Outlined.Link
        else -> Icons.Outlined.AccountCircle
    }

    val containerColor = when {
        isFailoverRelayed -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.85f)
        isRoundRobin -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.65f)
        isStickySession -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.70f)
        else -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.7f)
    }

    val contentColor = when {
        isFailoverRelayed -> MaterialTheme.colorScheme.onTertiaryContainer
        isRoundRobin -> MaterialTheme.colorScheme.primary
        isStickySession -> MaterialTheme.colorScheme.onSecondaryContainer
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }

    val border = when {
        isFailoverRelayed -> BorderStroke(1.dp, MaterialTheme.colorScheme.tertiary.copy(alpha = 0.5f))
        isRoundRobin -> BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f))
        isStickySession -> BorderStroke(1.dp, MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f))
        else -> null
    }

    val tooltipText = when {
        isFailoverRelayed -> s.activityTooltipRelayed(displayHostEmail)
        isRoundRobin -> s.activityTooltipRoundRobin(displayHostEmail)
        isStickySession -> s.activityTooltipSticky(displayHostEmail)
        else -> s.activityTooltipDirect(displayHostEmail)
    }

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
                    tint = contentColor
                )
                Text(
                    text = displayEmail,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 12.sp,
                        fontWeight = if (isDifferentAccount) FontWeight.SemiBold else FontWeight.Medium
                    ),
                    color = contentColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = 220.dp)
                )
            }
        }
    }
}

@Composable
internal fun SessionBadge(
    sessionId: String,
    s: Strings,
    onCopyNotice: ((String) -> Unit)?,
    modifier: Modifier = Modifier
) {
    val platform = LocalDesktopPlatform.current
    val isDark = MaterialTheme.isDark
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val targetBg = when {
        isHovered -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.55f)
        else -> MaterialTheme.colorScheme.surfaceContainerHigh
    }
    val animatedBg by animateColorAsState(targetBg, tween(AppTokens.Motion.interaction), label = "SessionIdBadgeBg")

    val targetBorder = when {
        isHovered -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.55f else 0.40f)
        else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.25f else 0.40f)
    }
    val animatedBorder by animateColorAsState(targetBorder, tween(AppTokens.Motion.interaction), label = "SessionIdBadgeBorder")

    val targetColor = when {
        isHovered -> MaterialTheme.colorScheme.primary
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }
    val animatedColor by animateColorAsState(targetColor, tween(AppTokens.Motion.interaction), label = "SessionIdBadgeColor")

    StudioTooltip(text = s.sessionsCopySessionId) {
        Surface(
            shape = RoundedCornerShape(AppTokens.Radius.xs),
            color = animatedBg,
            border = BorderStroke(1.dp, animatedBorder),
            modifier = modifier
                .hoverable(interactionSource)
                .pointerHoverIcon(PointerIcon.Hand)
                .clickable(
                    interactionSource = interactionSource,
                    indication = ripple(),
                    onClick = {
                        platform.copyToClipboard(sessionId)
                        onCopyNotice?.invoke(s.sessionsCopySessionIdSuccess)
                    }
                )
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = "ID: ${sessionId.take(8)}",
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontFamily = FontFamily.Monospace,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium
                    ),
                    color = animatedColor,
                    maxLines = 1
                )
                Icon(
                    imageVector = Icons.Outlined.ContentCopy,
                    contentDescription = null,
                    modifier = Modifier.size(12.dp),
                    tint = animatedColor.copy(alpha = if (isHovered) 1f else 0.65f)
                )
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

    val isCompressionTask = log.compressionState == ContextCompressionState.COMPRESSION_TASK
    val isTitleGen = log.compressionState == ContextCompressionState.TITLE_GENERATION
    val isTerminalClassifier = log.compressionState == ContextCompressionState.TERMINAL_CLASSIFIER
    val isWebSearch = log.compressionState == ContextCompressionState.WEB_SEARCH

    val actionType = remember(log.toolCallName) { AgentActionClassifier.classify(log.toolCallName) }

    val endpointDisplayName = remember(log.path, log.compressionState, log.toolCallName, log.requestPhase, actionType, isAiChat, log.isPending, s) {
        val phase = log.requestPhase
        if (log.isPending && phase != null) {
            s.activityRequestPhase(phase)
        } else if (!log.toolCallName.isNullOrBlank() && log.compressionState == ContextCompressionState.NONE) {
            s.activityToolRequest(log.toolCallName.orEmpty())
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
    }

    val endpointIcon = remember(log.compressionState, actionType, isAiChat, log.isPending) {
        when (log.compressionState) {
            ContextCompressionState.COMPRESSION_TASK -> Icons.Outlined.Compress
            ContextCompressionState.TITLE_GENERATION -> Icons.Outlined.AutoFixHigh
            ContextCompressionState.TERMINAL_CLASSIFIER -> Icons.Outlined.DataObject
            ContextCompressionState.WEB_SEARCH -> Icons.Outlined.Language
            else -> when (actionType) {
                AgentActionType.CODE_SEARCH -> Icons.Outlined.Search
                AgentActionType.FILE_READ -> Icons.Outlined.Description
                AgentActionType.CODE_EDIT -> Icons.Outlined.Edit
                AgentActionType.COMMAND_EXEC -> Icons.Outlined.Terminal
                AgentActionType.WEB_SEARCH -> Icons.Outlined.Language
                AgentActionType.CUSTOM_TOOL -> Icons.Outlined.Extension
                AgentActionType.CHAT_RESPONSE -> {
                    if (isAiChat) {
                        if (log.isPending) Icons.Outlined.AutoAwesome
                        else Icons.Outlined.Forum
                    } else {
                        Icons.Outlined.Http
                    }
                }
            }
        }
    }

    val endpointBadgeContainerColor = when {
        isCompressionTask -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.65f)
        isTitleGen -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.65f)
        isWebSearch -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.60f)
        isTerminalClassifier -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.65f)
        actionType == AgentActionType.COMMAND_EXEC -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.70f)
        actionType == AgentActionType.CODE_EDIT -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.70f)
        actionType == AgentActionType.CODE_SEARCH -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.55f)
        actionType == AgentActionType.FILE_READ -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.65f)
        actionType == AgentActionType.CUSTOM_TOOL -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.65f)
        isAiChat -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.60f)
        else -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.60f)
    }
    val endpointBadgeContentColor = when {
        isCompressionTask -> MaterialTheme.colorScheme.onTertiaryContainer
        isTitleGen -> MaterialTheme.colorScheme.onSecondaryContainer
        isWebSearch -> MaterialTheme.colorScheme.onSecondaryContainer
        isTerminalClassifier -> MaterialTheme.colorScheme.onSurfaceVariant
        actionType == AgentActionType.COMMAND_EXEC -> MaterialTheme.colorScheme.onSecondaryContainer
        actionType == AgentActionType.CODE_EDIT -> MaterialTheme.colorScheme.onTertiaryContainer
        actionType == AgentActionType.CODE_SEARCH -> MaterialTheme.colorScheme.primary
        actionType == AgentActionType.FILE_READ -> MaterialTheme.colorScheme.onSurfaceVariant
        actionType == AgentActionType.CUSTOM_TOOL -> MaterialTheme.colorScheme.onSecondaryContainer
        isAiChat -> MaterialTheme.colorScheme.primary
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }
    val endpointBadgeBorderColor = when {
        isCompressionTask -> MaterialTheme.colorScheme.tertiary.copy(alpha = 0.45f)
        isTitleGen -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f)
        isWebSearch -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f)
        isTerminalClassifier -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.50f)
        actionType == AgentActionType.COMMAND_EXEC -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f)
        actionType == AgentActionType.CODE_EDIT -> MaterialTheme.colorScheme.tertiary.copy(alpha = 0.45f)
        actionType == AgentActionType.CODE_SEARCH -> MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
        actionType == AgentActionType.FILE_READ -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)
        actionType == AgentActionType.CUSTOM_TOOL -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f)
        isAiChat -> MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
        else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.40f)
    }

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
            isBold = isAiChat || isCompressionTask || isTitleGen || isTerminalClassifier || isWebSearch
        )

        if (log.retryCount > 0) {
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
                        text = s.activityRetryBadge(log.retryCount),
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
