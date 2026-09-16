package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.AgentActionClassifier
import com.yuzhiqiang.antigravity.domain.model.AgentActionType
import com.yuzhiqiang.antigravity.domain.model.generationTokensPerSecond

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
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
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Forum
import androidx.compose.material.icons.outlined.Speed
import androidx.compose.material.icons.outlined.Timer
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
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
            .clickable(interactionSource = interactionSource, indication = null, onClick = onClick),
        shape = RoundedCornerShape(10.dp),
        colors = CardDefaults.outlinedCardColors(
            containerColor = if (isHovered) {
                MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f)
            } else {
                MaterialTheme.colorScheme.surface
            }
        ),
        border = BorderStroke(
            1.dp,
            if (isHovered) {
                MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
            } else {
                MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)
            }
        )
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(IntrinsicSize.Min),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Box(
                modifier = Modifier
                    .width(3.5.dp)
                    .fillMaxHeight()
                    .background(statusColor)
            )
            Column(
                modifier = Modifier
                    .weight(1f)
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
                        Surface(
                            shape = RoundedCornerShape(5.dp),
                            color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.8f)
                        ) {
                            Text(
                                text = log.method.uppercase(),
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontSize = 10.5.sp,
                                    fontWeight = FontWeight.Bold
                                ),
                                color = MaterialTheme.colorScheme.onPrimaryContainer,
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                            )
                        }

                        if (log.retryCount > 0) {
                            Surface(
                                shape = RoundedCornerShape(5.dp),
                                color = MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.85f)
                            ) {
                                Text(
                                    text = s.activityRetryBadge(log.retryCount),
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 10.5.sp,
                                        fontWeight = FontWeight.Bold
                                    ),
                                    color = MaterialTheme.colorScheme.onTertiaryContainer,
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                )
                            }
                        }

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

                        val endpointBadgeContainerColor = when {
                            isCompressionTask -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.9f)
                            isTitleGen -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.85f)
                            isWebSearch -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.75f)
                            isTerminalClassifier -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.8f)
                            actionType == AgentActionType.COMMAND_EXEC -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.85f)
                            actionType == AgentActionType.CODE_EDIT -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.85f)
                            actionType == AgentActionType.CODE_SEARCH -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.75f)
                            actionType == AgentActionType.FILE_READ -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.75f)
                            actionType == AgentActionType.CUSTOM_TOOL -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.75f)
                            isAiChat -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.75f)
                            else -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.65f)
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
                            isCompressionTask -> MaterialTheme.colorScheme.tertiary.copy(alpha = 0.5f)
                            isTitleGen -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.45f)
                            isWebSearch -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.45f)
                            isTerminalClassifier -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f)
                            actionType == AgentActionType.COMMAND_EXEC -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.45f)
                            actionType == AgentActionType.CODE_EDIT -> MaterialTheme.colorScheme.tertiary.copy(alpha = 0.5f)
                            actionType == AgentActionType.CODE_SEARCH -> MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
                            actionType == AgentActionType.FILE_READ -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)
                            actionType == AgentActionType.CUSTOM_TOOL -> MaterialTheme.colorScheme.secondary.copy(alpha = 0.4f)
                            isAiChat -> MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
                            else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
                        }

                        Surface(
                            shape = RoundedCornerShape(4.dp),
                            color = endpointBadgeContainerColor,
                            border = BorderStroke(0.5.dp, endpointBadgeBorderColor)
                        ) {
                            Text(
                                text = endpointDisplayName,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontSize = 10.5.sp,
                                    fontWeight = if (isAiChat || isCompressionTask || isTitleGen || isTerminalClassifier || isWebSearch) FontWeight.Bold else FontWeight.Medium
                                ),
                                color = endpointBadgeContentColor,
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                            )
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
                            Text(
                                text = "·",
                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f)
                            )
                            HighlightedText(
                                text = subtitleText,
                                query = searchQuery,
                                style = MaterialTheme.typography.bodySmall.copy(
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium
                                ),
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1
                            )
                        }
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Text(
                            text = time,
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.5.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f)
                        )

                        if (log.isPending) {
                            if (log.firstTokenMs != null) {
                                val ttftTier = getFirstTokenLatencyTier(log.firstTokenMs)
                                MetricPill(
                                    icon = Icons.Outlined.Bolt,
                                    text = "${s.activityFirstTokenLabel} ${formatDuration(log.firstTokenMs)}",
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
                            if (log.firstTokenMs != null) {
                                val ttftTier = getFirstTokenLatencyTier(log.firstTokenMs)
                                MetricPill(
                                    icon = Icons.Outlined.Bolt,
                                    text = "${s.activityFirstTokenLabel} ${formatDuration(log.firstTokenMs)}",
                                    color = ttftTier.toColor()
                                )
                            }
                            log.generationTokensPerSecond?.let { speed ->
                                MetricPill(
                                    icon = Icons.Outlined.Speed,
                                    text = "TPS ${formatTps(speed)}",
                                    color = MaterialTheme.colorScheme.secondary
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
                        val client = log.clientSource
                        if (!client.isNullOrBlank()) {
                            ClientSourceBadge(client)
                        }
                        val email = log.routedAccountEmail
                        if (!email.isNullOrBlank()) {
                            AccountBadge(
                                email = email,
                                isRelayed = log.isRelayed,
                                relayLabel = s.activityAccountBadgeRelayed,
                                isPrivacyMode = isPrivacyMode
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
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                if (log.inputTokens != null && log.inputTokens > 0) {
                                    Text(
                                        text = "${s.activityTokenInput} ${formatTokens(log.inputTokens)}",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                                    )
                                    Text(
                                        text = "·",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                                    )
                                }
                                if (log.reasoningTokens != null && log.reasoningTokens > 0) {
                                    Text(
                                        text = "${s.activityTokenThinking} ${formatTokens(log.reasoningTokens)}",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                                    )
                                    Text(
                                        text = "·",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                                    )
                                }
                                if (log.outputTokens != null && log.outputTokens > 0) {
                                    Text(
                                        text = "${s.activityTokenOutput} ${formatTokens(log.outputTokens)}",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                                    )
                                    Text(
                                        text = "·",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                                    )
                                }
                                if (log.cacheReadTokens != null && log.cacheReadTokens >= 0L) {
                                    val hitRate = calculateCacheHitRate(
                                        log.cacheReadTokens,
                                        log.inputTokens,
                                        log.cacheWriteTokens
                                    )
                                    val hitRateText = if (hitRate != null) " (${formatHitRate(hitRate)})" else ""
                                    Text(
                                        text = "${s.activityTokenCache} ${formatTokens(log.cacheReadTokens)}$hitRateText",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = getCacheHitRateColor(
                                            hitRate,
                                            defaultColor = MaterialTheme.colorScheme.secondary.copy(alpha = 0.9f)
                                        )
                                    )
                                    Text(
                                        text = "·",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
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
                                            fontWeight = FontWeight.SemiBold
                                        ),
                                        color = MaterialTheme.colorScheme.primary.copy(alpha = 0.9f)
                                    )
                                }
                            }
                        }
                    }
                }

                if (!log.errorMessage.isNullOrBlank()) {
                    HighlightedText(
                        text = log.errorMessage,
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
}

@Composable
private fun MetricPill(
    icon: ImageVector,
    text: String,
    color: Color,
    modifier: Modifier = Modifier
) {
    Surface(
        shape = RoundedCornerShape(4.dp),
        color = color.copy(alpha = 0.12f),
        modifier = modifier
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(3.dp)
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                modifier = Modifier.size(11.dp),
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
    val isPlugin = "Plugin" in clientSource || "Cockpit" in clientSource
    val isIde = "IDE" in clientSource
    val isApp = "App" in clientSource
    val isCli = "CLI" in clientSource || "agy" in clientSource.lowercase()

    val (bg, textColor) = when {
        isPlugin -> MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.75f) to MaterialTheme.colorScheme.onTertiaryContainer
        isIde -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.65f) to MaterialTheme.colorScheme.onPrimaryContainer
        isApp -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.65f) to MaterialTheme.colorScheme.onSecondaryContainer
        isCli -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.85f) to MaterialTheme.colorScheme.onSurfaceVariant
        else -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.7f) to MaterialTheme.colorScheme.onSurfaceVariant
    }

    Surface(
        color = bg,
        shape = RoundedCornerShape(AppTokens.Radius.pill),
        modifier = modifier
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(3.dp)
        ) {
            Text(
                text = clientSource,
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
    isRelayed: Boolean,
    relayLabel: String,
    isPrivacyMode: Boolean,
    modifier: Modifier = Modifier
) {
    val displayEmail = if (isPrivacyMode) AppLog.maskEmail(email) else email
    val fullText = if (isRelayed) "$relayLabel: $displayEmail" else displayEmail
    val containerColor = if (isRelayed) {
        MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.85f)
    } else {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.7f)
    }
    val contentColor = if (isRelayed) {
        MaterialTheme.colorScheme.onTertiaryContainer
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }

    StudioTooltip(text = fullText) {
        Surface(
        shape = RoundedCornerShape(AppTokens.Radius.pill),
        color = containerColor,
        border = if (isRelayed) BorderStroke(0.5.dp, MaterialTheme.colorScheme.tertiary.copy(alpha = 0.5f)) else null,
        modifier = modifier
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(3.dp)
        ) {
            Icon(
                imageVector = if (isRelayed) Icons.Outlined.Bolt else Icons.Outlined.AccountCircle,
                contentDescription = null,
                modifier = Modifier.size(11.dp),
                tint = contentColor
            )
            Text(
                text = fullText,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 10.5.sp,
                    fontWeight = if (isRelayed) FontWeight.Bold else FontWeight.Medium
                ),
                color = contentColor,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.widthIn(max = 140.dp)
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
