package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.AgentActionClassifier
import com.yuzhiqiang.antigravity.domain.model.AgentActionType
import com.yuzhiqiang.antigravity.domain.model.generationTokensPerSecond
import com.yuzhiqiang.antigravity.domain.model.hasSubstantialGenerationStream
import com.yuzhiqiang.antigravity.domain.model.isFirstTokenRedundant
import com.yuzhiqiang.antigravity.domain.model.resolveEffectiveClientSource

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AccountCircle
import androidx.compose.material.icons.outlined.Apps
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.AutoFixHigh
import androidx.compose.material.icons.outlined.Autorenew
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.Link
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.effectiveRoutingStrategy
import androidx.compose.material.icons.outlined.Compress
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.DataObject
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.DesktopMac
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Extension
import androidx.compose.material.icons.outlined.Forum
import androidx.compose.material.icons.outlined.Http
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Speed
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material.icons.outlined.Timer
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.ripple
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.components.HighlightedText
import com.yuzhiqiang.antigravity.ui.components.StatusBadge
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import com.yuzhiqiang.antigravity.ui.utils.calculateCacheHitRate
import com.yuzhiqiang.antigravity.ui.utils.formatDuration
import com.yuzhiqiang.antigravity.ui.utils.formatHitRate
import com.yuzhiqiang.antigravity.ui.utils.formatTokens
import com.yuzhiqiang.antigravity.ui.utils.formatTps
import com.yuzhiqiang.antigravity.ui.utils.getCacheHitRateColor
import com.yuzhiqiang.antigravity.ui.utils.getDurationLatencyTier
import com.yuzhiqiang.antigravity.ui.utils.getFirstTokenLatencyTier
import com.yuzhiqiang.antigravity.ui.utils.toColor

@Composable
internal fun ActivityLogRow(
    log: ActivityLog,
    s: Strings,
    searchQuery: String,
    onClick: () -> Unit,
    isDebugMode: Boolean = false,
    isPrivacyMode: Boolean = false,
    isSelected: Boolean = false,
    onCopyNotice: ((String) -> Unit)? = null
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val statusColors = AppStatusColors
    val isSuccess = log.statusCode in 200..399
    val statusColor = when {
        log.isPending -> MaterialTheme.colorScheme.primary
        isSuccess -> statusColors.success
        else -> statusColors.error
    }
    val statusTone = when {
        log.isPending -> BadgeTone.INFO
        log.statusCode in 200..299 -> BadgeTone.SUCCESS
        log.statusCode in 300..499 -> BadgeTone.WARNING
        else -> BadgeTone.ERROR
    }
    val statusText = if (log.isPending) s.activityPending else "${log.statusCode}"
    val time = formatLogTime(log.timestamp)

    OutlinedCard(
        modifier = Modifier
            .fillMaxWidth()
            .hoverable(interactionSource = interactionSource)
            .pointerHoverIcon(PointerIcon.Hand)
            .clickable(
                interactionSource = interactionSource,
                indication = ripple(color = MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)),
                onClick = onClick
            ),
        shape = RoundedCornerShape(10.dp),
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
                MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
            } else {
                MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)
            }
        )
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .drawBehind {
                    drawRect(
                        color = statusColor,
                        size = Size(3.5.dp.toPx(), size.height)
                    )
                }
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
                val modelLabel = log.modelIdentity?.detailedDisplayName ?: log.modelIdentity?.displayName ?: log.modelIdentity?.primaryModelId
                val subtitleText = when {
                    modelLabel != null && !log.isOfficialPassthrough ->
                        "${log.providerName ?: s.activityUnknownProvider} / $modelLabel"

                    modelLabel != null -> modelLabel
                    log.isOfficialPassthrough -> s.activityPassthrough
                    else -> log.providerName.orEmpty()
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        modifier = Modifier.weight(1f),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        val endpointInfo = remember(log.path) { ActivityEndpointRegistry.resolve(log.path) }
                        val isAiChat =
                            endpointInfo.category == ActivityEndpointCategory.AI_CHAT || endpointInfo.category == ActivityEndpointCategory.CODE_ASSIST

                        val isCompressionTask = log.compressionState == ContextCompressionState.COMPRESSION_TASK
                        val isTitleGen = log.compressionState == ContextCompressionState.TITLE_GENERATION
                        val isTerminalClassifier = log.compressionState == ContextCompressionState.TERMINAL_CLASSIFIER
                        val isWebSearch = log.compressionState == ContextCompressionState.WEB_SEARCH

                        val actionType = remember(log.toolCallName) { AgentActionClassifier.classify(log.toolCallName) }

                        val endpointDisplayName = remember(log.path, log.compressionState, log.toolCallName, actionType, isAiChat, log.isPending, s) {
                            when (log.compressionState) {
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
                                border = BorderStroke(0.6.dp, MaterialTheme.colorScheme.tertiary.copy(alpha = 0.40f))
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.dp),
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Refresh,
                                        contentDescription = null,
                                        modifier = Modifier.size(11.dp),
                                        tint = MaterialTheme.colorScheme.onTertiaryContainer
                                    )
                                    Text(
                                        text = s.activityRetryBadge(log.retryCount),
                                        style = MaterialTheme.typography.labelSmall.copy(
                                            fontSize = 10.5.sp,
                                            fontWeight = FontWeight.Bold
                                        ),
                                        color = MaterialTheme.colorScheme.onTertiaryContainer
                                    )
                                }
                            }
                        }

                        val shouldShowPath = isDebugMode || (searchQuery.isNotBlank() && log.path.contains(searchQuery, ignoreCase = true))
                        if (shouldShowPath) {
                            HighlightedText(
                                text = log.path,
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
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.SemiBold
                                ),
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 1
                            )
                        }
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        val (mainTime, millisPart) = remember(time) {
                            val dotIndex = time.indexOf('.')
                            if (dotIndex != -1) {
                                time.substring(0, dotIndex) to time.substring(dotIndex)
                            } else {
                                time to ""
                            }
                        }
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                text = mainTime,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontSize = 11.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    fontWeight = FontWeight.Medium
                                ),
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f)
                            )
                            if (millisPart.isNotEmpty()) {
                                Text(
                                    text = millisPart,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 10.sp,
                                        fontFamily = FontFamily.Monospace
                                    ),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.40f)
                                )
                            }
                        }

                        val firstTokenMs = log.firstTokenMs
                        if (log.isPending) {
                            if (log.toolCallName.isNullOrBlank() && firstTokenMs != null && firstTokenMs >= 0L) {
                                val ttftTier = getFirstTokenLatencyTier(firstTokenMs)
                                MetricPill(
                                    icon = Icons.Outlined.Bolt,
                                    text = "${s.activityFirstTokenLabel} ${formatDuration(firstTokenMs)}",
                                    color = ttftTier.toColor()
                                )
                            }
                            Text(
                                text = s.activityProcessing,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontWeight = FontWeight.Medium,
                                    fontSize = 11.5.sp
                                ),
                                color = MaterialTheme.colorScheme.primary
                            )
                        } else {
                            if (!log.isFirstTokenRedundant && firstTokenMs != null && firstTokenMs >= 0L) {
                                val ttftTier = getFirstTokenLatencyTier(firstTokenMs)
                                MetricPill(
                                    icon = Icons.Outlined.Bolt,
                                    text = "${s.activityFirstTokenLabel} ${formatDuration(firstTokenMs)}",
                                    color = ttftTier.toColor()
                                )
                            }
                            val generationSpeed = log.generationTokensPerSecond
                            if (log.hasSubstantialGenerationStream && generationSpeed != null) {
                                MetricPill(
                                    icon = Icons.Outlined.Speed,
                                    text = "TPS ${formatTps(generationSpeed)}",
                                    color = MaterialTheme.colorScheme.secondary,
                                    tooltip = s.activityTpsTooltip
                                )
                            }
                            val durationTier = getDurationLatencyTier(log.durationMs)
                            MetricPill(
                                icon = Icons.Outlined.Timer,
                                text = "${s.activityDurationLabel} ${formatDuration(log.durationMs)}",
                                color = durationTier.toColor(defaultColor = MaterialTheme.colorScheme.primary)
                            )
                        }
                        StatusBadge(
                            text = statusText,
                            tone = statusTone,
                            showDot = log.isPending,
                            pulse = log.isPending
                        )
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        modifier = Modifier.weight(1f, fill = false),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        val client = log.resolveEffectiveClientSource()
                        if (client.isNotBlank()) {
                            ClientSourceBadge(client)
                        }
                        val email = log.routedAccountEmail
                        if (!email.isNullOrBlank()) {
                            AccountBadge(
                                email = email,
                                hostEmail = log.hostAccountEmail ?: email,
                                strategy = log.effectiveRoutingStrategy,
                                isRelayed = log.isRelayed,
                                isPrivacyMode = isPrivacyMode,
                                s = s
                            )
                        }
                        val sid = log.sessionId
                        if (!sid.isNullOrBlank()) {
                            SessionBadge(
                                sessionId = sid,
                                s = s,
                                onCopyNotice = onCopyNotice
                            )
                        }
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        val hasDetailedTokens = log.inputTokens != null || log.outputTokens != null ||
                                log.cacheReadTokens != null || log.cacheWriteTokens != null ||
                                log.reasoningTokens != null || log.unattributedTokens != null
                        val hasAnyTokens = log.totalTokens != null || hasDetailedTokens

                        if (hasAnyTokens) {
                            val inputTokens = log.inputTokens
                            val reasoningTokens = log.reasoningTokens
                            val outputTokens = log.outputTokens
                            val cacheReadTokens = log.cacheReadTokens
                            val cacheWriteTokens = log.cacheWriteTokens
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                if (inputTokens != null && inputTokens > 0) {
                                    Text(
                                        text = "${s.activityTokenInput} ${formatTokens(inputTokens)}",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                                    )
                                    Text(
                                        text = "·",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                                    )
                                }
                                if (reasoningTokens != null && reasoningTokens > 0) {
                                    Text(
                                        text = "${s.activityTokenThinking} ${formatTokens(reasoningTokens)}",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                                    )
                                    Text(
                                        text = "·",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.35f)
                                    )
                                }
                                if (outputTokens != null && outputTokens > 0) {
                                    Text(
                                        text = "${s.activityTokenOutput} ${formatTokens(outputTokens)}",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                                    )
                                    Text(
                                        text = "·",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.35f)
                                    )
                                }
                                if (cacheReadTokens != null && cacheReadTokens >= 0L) {
                                    val hitRate = calculateCacheHitRate(
                                        cacheReadTokens,
                                        inputTokens,
                                        cacheWriteTokens
                                    )
                                    val hitRateText = if (hitRate != null) " (${formatHitRate(hitRate)})" else ""
                                    Text(
                                        text = "${s.activityTokenCache} ${formatTokens(cacheReadTokens)}$hitRateText",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = getCacheHitRateColor(
                                            hitRate,
                                            defaultColor = MaterialTheme.colorScheme.secondary.copy(alpha = 0.9f)
                                        )
                                    )
                                    Text(
                                        text = "·",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.35f)
                                    )
                                }
                                val total = log.totalTokens ?: listOfNotNull(
                                    log.inputTokens,
                                    log.outputTokens,
                                    log.cacheReadTokens,
                                    log.cacheWriteTokens,
                                    log.reasoningTokens,
                                    log.unattributedTokens
                                ).sum().takeIf { it > 0L }
                                if (total != null && total > 0) {
                                    Text(
                                        text = "${s.activityTokenTotal} ${formatTokens(total)}",
                                        style = MaterialTheme.typography.labelSmall.copy(
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Bold
                                        ),
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                }
                            }
                        }
                    }
                }

                val errorMessage = log.errorMessage
                if (!errorMessage.isNullOrBlank()) {
                    HighlightedText(
                        text = errorMessage,
                        query = searchQuery,
                        style = MaterialTheme.typography.bodySmall.copy(
                            fontFamily = FontFamily.Monospace,
                            fontSize = 11.5.sp
                        ),
                        color = MaterialTheme.colorScheme.error,
                        maxLines = 3
                    )
                }
            }
        }
    }

@Composable
private fun ActionTypeBadge(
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
        border = BorderStroke(0.6.dp, borderColor),
        modifier = modifier
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.5.dp)
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                modifier = Modifier.size(12.dp),
                tint = contentColor
            )
            Text(
                text = displayName,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 11.sp,
                    fontWeight = if (isBold) FontWeight.SemiBold else FontWeight.Medium,
                    letterSpacing = 0.15.sp
                ),
                color = contentColor,
                maxLines = 1
            )
        }
    }
}

@Composable
private fun MetricPill(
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
            border = BorderStroke(0.5.dp, color.copy(alpha = 0.22f)),
            modifier = modifier
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.5.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.5.dp)
            ) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    modifier = Modifier.size(11.5.dp),
                    tint = color
                )
                Text(
                    text = text,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 11.sp,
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

private val LOG_TIME_FORMATTER = java.time.format.DateTimeFormatter.ofPattern("HH:mm:ss.SSS")
    .withZone(java.time.ZoneId.systemDefault())

private fun formatLogTime(timestampMs: Long): String {
    return try {
        LOG_TIME_FORMATTER.format(java.time.Instant.ofEpochMilli(timestampMs))
    } catch (_: Exception) {
        "-"
    }
}


@Composable
private fun ClientSourceBadge(
    clientSource: String,
    modifier: Modifier = Modifier
) {
    val lower = clientSource.lowercase()
    val isVsCode = "vscode" in lower || "vs code" in lower
    val isJetBrains = "jetbrains" in lower || "idea" in lower || "pycharm" in lower || "webstorm" in lower || "android studio" in lower
    val isZed = "zed" in lower
    val isXcode = "xcode" in lower
    val isPlugin = "plugin" in lower || "cockpit" in lower
    val isIde = "ide" in clientSource && !isVsCode && !isJetBrains
    val isApp = "app" in lower || "2.0" in lower
    val isCli = "cli" in clientSource || "agy" in lower

    val icon = when {
        isVsCode -> Icons.Outlined.Extension
        isJetBrains -> Icons.Outlined.Code
        isZed -> Icons.Outlined.Bolt
        isXcode -> Icons.Outlined.DesktopMac
        isApp -> Icons.Outlined.DesktopMac
        isIde -> Icons.Outlined.Code
        isPlugin -> Icons.Outlined.Extension
        isCli -> Icons.Outlined.Terminal
        else -> Icons.Outlined.Apps
    }

    val (bg, textColor) = when {
        isVsCode -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.60f) to MaterialTheme.colorScheme.primary
        isJetBrains -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.65f) to MaterialTheme.colorScheme.onTertiaryContainer
        isZed -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.65f) to MaterialTheme.colorScheme.secondary
        isXcode -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.50f) to MaterialTheme.colorScheme.primary
        isPlugin -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.65f) to MaterialTheme.colorScheme.onTertiaryContainer
        isIde -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.55f) to MaterialTheme.colorScheme.onPrimaryContainer
        isApp -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.55f) to MaterialTheme.colorScheme.onSecondaryContainer
        isCli -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.75f) to MaterialTheme.colorScheme.onSurfaceVariant
        else -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.60f) to MaterialTheme.colorScheme.onSurfaceVariant
    }

    val displayLabel = when {
        isVsCode -> "VS Code"
        isJetBrains -> "JetBrains"
        isZed -> "Zed"
        isXcode -> "Xcode"
        isApp -> "Antigravity 2.0"
        else -> clientSource
    }

    Surface(
        color = bg,
        shape = RoundedCornerShape(AppTokens.Radius.pill),
        border = BorderStroke(0.5.dp, textColor.copy(alpha = 0.15f)),
        modifier = modifier
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(3.5.dp)
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                modifier = Modifier.size(11.dp),
                tint = textColor
            )
            Text(
                text = displayLabel,
                style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp),
                fontWeight = FontWeight.SemiBold,
                color = textColor
            )
        }
    }
}

@Composable
private fun AccountBadge(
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
        isFailoverRelayed -> BorderStroke(0.5.dp, MaterialTheme.colorScheme.tertiary.copy(alpha = 0.5f))
        isRoundRobin -> BorderStroke(0.5.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f))
        isStickySession -> BorderStroke(0.5.dp, MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f))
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
                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.5.dp)
            ) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    modifier = Modifier.size(11.dp),
                    tint = contentColor
                )
                Text(
                    text = displayEmail,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 10.5.sp,
                        fontWeight = if (isDifferentAccount) FontWeight.SemiBold else FontWeight.Medium
                    ),
                    color = contentColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = 160.dp)
                )
            }
        }
    }
}

@Composable
private fun SessionBadge(
    sessionId: String,
    s: Strings,
    onCopyNotice: ((String) -> Unit)?,
    modifier: Modifier = Modifier
) {
    val isDark = MaterialTheme.isDark
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val targetBg = when {
        isHovered -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.55f)
        else -> MaterialTheme.colorScheme.surfaceContainerHigh
    }
    val animatedBg by animateColorAsState(targetBg, tween(120), label = "SessionIdBadgeBg")

    val targetBorder = when {
        isHovered -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.55f else 0.40f)
        else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.25f else 0.40f)
    }
    val animatedBorder by animateColorAsState(targetBorder, tween(120), label = "SessionIdBadgeBorder")

    val targetColor = when {
        isHovered -> MaterialTheme.colorScheme.primary
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }
    val animatedColor by animateColorAsState(targetColor, tween(120), label = "SessionIdBadgeColor")

    StudioTooltip(text = s.sessionsCopySessionId) {
        Surface(
            shape = RoundedCornerShape(AppTokens.Radius.xs),
            color = animatedBg,
            border = BorderStroke(0.6.dp, animatedBorder),
            modifier = modifier
                .hoverable(interactionSource)
                .pointerHoverIcon(PointerIcon.Hand)
                .clickable(
                    interactionSource = interactionSource,
                    indication = ripple(),
                    onClick = {
                        copyToClipboard(sessionId)
                        onCopyNotice?.invoke(s.sessionsCopySessionIdSuccess)
                    }
                )
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.dp)
            ) {
                Text(
                    text = "ID: ${sessionId.take(8)}",
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontFamily = FontFamily.Monospace,
                        fontSize = 10.5.sp,
                        fontWeight = FontWeight.Medium
                    ),
                    color = animatedColor,
                    maxLines = 1
                )
                Icon(
                    imageVector = Icons.Outlined.ContentCopy,
                    contentDescription = null,
                    modifier = Modifier.size(10.dp),
                    tint = animatedColor.copy(alpha = if (isHovered) 1f else 0.65f)
                )
            }
        }
    }
}
