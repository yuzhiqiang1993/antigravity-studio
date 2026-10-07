package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.domain.model.resolveEffectiveClientSource

import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import com.yuzhiqiang.antigravity.domain.model.effectiveRoutingStrategy
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.Text
import androidx.compose.material3.ripple
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.i18n.routing.RouteAttributionFormatter
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.components.HighlightedText
import com.yuzhiqiang.antigravity.ui.components.StatusBadge
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors

@OptIn(ExperimentalLayoutApi::class)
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
    execution: ActivityExecutionState? = null,
    cost: ActivityCostEstimate? = null
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val routeAttribution = remember(log, isPrivacyMode) {
        RouteAttributionFormatter.format(log, isPrivacyMode)
    }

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
        animationSpec = tween(AppTokens.Motion.hover),
        label = "LogRowHoverLift"
    )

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
            val modelLabel = log.modelIdentity?.detailedDisplayName ?: log.modelIdentity?.displayName
            ?: log.modelIdentity?.primaryModelId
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
                    modifier = Modifier.weight(1f).padding(end = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    ActivityEndpointBadge(log, s)

                    val shouldShowPath =
                        isDebugMode || (searchQuery.isNotBlank() && log.path.contains(searchQuery, ignoreCase = true))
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
                                fontSize = 14.sp,
                                fontWeight = FontWeight.SemiBold
                            ),
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1
                        )
                    }
                }

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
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
                                fontSize = 12.sp,
                                fontFamily = FontFamily.Monospace,
                                fontWeight = FontWeight.Medium
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f)
                        )
                        if (millisPart.isNotEmpty()) {
                            Text(
                                text = millisPart,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontSize = 11.sp,
                                    fontFamily = FontFamily.Monospace
                                ),
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.40f)
                            )
                        }
                    }

                    StatusBadge(
                        text = statusText,
                        tone = statusTone,
                        showDot = requestPending,
                        pulse = requestPending
                    )
                    if (!requestPending && execution != null && log.statusCode < 400) {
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
                FlowRow(
                    modifier = Modifier.weight(1f, fill = false).padding(end = 12.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    val client = log.resolveEffectiveClientSource()
                    if (client.isNotBlank()) ClientSourceBadge(client)
                    val email = log.routedAccountEmail
                    if (!email.isNullOrBlank()) {
                        AccountBadge(
                            email = email, hostEmail = log.hostAccountEmail ?: email,
                            strategy = log.effectiveRoutingStrategy, isRelayed = log.isRelayed,
                            isPrivacyMode = isPrivacyMode, s = s,
                            attribution = routeAttribution
                        )
                    }
                    log.sessionId?.takeIf { it.isNotBlank() }?.let {
                        SessionBadge(sessionId = it, s = s, onCopyNotice = onCopyNotice)
                    }
                }
                ActivityRowMetricsSummary(
                    log = log,
                    s = s,
                    requestPending = requestPending,
                    cost = cost
                )
            }

            val errorMessage = log.errorMessage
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
