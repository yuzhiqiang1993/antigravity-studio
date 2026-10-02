package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.AgentActionClassifier
import com.yuzhiqiang.antigravity.domain.model.AgentActionType
import com.yuzhiqiang.antigravity.domain.model.generationTokensPerSecond
import com.yuzhiqiang.antigravity.domain.model.hasSubstantialGenerationStream
import com.yuzhiqiang.antigravity.domain.model.isFirstTokenRedundant
import com.yuzhiqiang.antigravity.domain.model.resolveEffectiveClientSource

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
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
import androidx.compose.ui.unit.IntOffset
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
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
    onCopyNotice: ((String) -> Unit)? = null,
    execution: ActivityExecutionState? = null
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val statusColors = AppStatusColors
    val requestPending = execution?.requestPending ?: log.isPending
    val isSuccess = log.statusCode in 200..399
    val isCancelled = log.errorSource == "REQUEST_CANCELLED"
    val statusColor = when {
        requestPending -> MaterialTheme.colorScheme.primary
        isCancelled -> MaterialTheme.colorScheme.onSurfaceVariant
        isSuccess -> statusColors.success
        else -> statusColors.error
    }
    val statusTone = when {
        requestPending -> BadgeTone.INFO
        isCancelled -> BadgeTone.NEUTRAL
        log.statusCode in 200..299 -> BadgeTone.SUCCESS
        log.statusCode in 300..499 -> BadgeTone.WARNING
        else -> BadgeTone.ERROR
    }
    val statusText = when {
        requestPending -> s.activityPending
        isCancelled -> s.activityRequestCancelled
        else -> "${log.statusCode}"
    }

    val hoverLift = animateDpAsState(
        targetValue = if (isHovered) (-2).dp else 0.dp,
        animationSpec = tween(150),
        label = "LogRowHoverLift"
    )

    OutlinedCard(
        modifier = Modifier
            .fillMaxWidth()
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
            hoveredElevation = 3.dp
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
                        ActivityEndpointBadge(log, s)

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
                        val (mainTime, millisPart) = remember(log.timestamp) {
                            val time = formatLogTime(log.timestamp)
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
                        if (requestPending) {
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
                            showDot = requestPending,
                            pulse = requestPending
                        )
                        if (!requestPending && execution != null) {
                            StatusBadge(
                                text = if (execution.status == SessionTurnStatus.WORKING) s.activityExecutionWorking else s.accountsSessionStateUnknown,
                                tone = if (execution.status == SessionTurnStatus.WORKING) BadgeTone.INFO else BadgeTone.NEUTRAL,
                                showDot = execution.status == SessionTurnStatus.WORKING
                            )
                        }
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

                    ActivityTokenMetricsRow(log, s)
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

