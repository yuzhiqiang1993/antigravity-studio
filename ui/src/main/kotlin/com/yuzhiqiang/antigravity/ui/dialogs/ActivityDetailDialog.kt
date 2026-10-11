package com.yuzhiqiang.antigravity.ui.dialogs

import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.domain.model.HostToolExecution
import com.yuzhiqiang.antigravity.domain.model.AgentActionClassifier
import com.yuzhiqiang.antigravity.domain.model.AgentActionType
import com.yuzhiqiang.antigravity.domain.model.generationTokensPerSecond
import com.yuzhiqiang.antigravity.domain.model.throughputTokensPerSecond

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Router
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.*
import androidx.compose.runtime.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.animation.StudioDialog as Dialog
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.effectiveRoutingStrategy
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.i18n.routing.RouteAttributionFormatter
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.components.StatusBadge
import com.yuzhiqiang.antigravity.ui.dialogs.activity.*
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.utils.CurlCommandGenerator

import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import com.yuzhiqiang.antigravity.domain.model.displayTotalTokens
import com.yuzhiqiang.antigravity.ui.utils.formatActivityCost
import com.yuzhiqiang.antigravity.ui.utils.activityCostTooltip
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
fun ActivityDetailDialog(
    log: ActivityLog,
    onDismiss: () -> Unit,
    onCopyNotice: (String) -> Unit,
    onOpenNetworkSettings: (() -> Unit)? = null,
    isDebugMode: Boolean = false,
    isPrivacyMode: Boolean = false,
    embedded: Boolean = false,
    readToolExecutions: (suspend (ActivityLog) -> List<HostToolExecution>?)? = null,
    cost: ActivityCostEstimate? = null
) {
    val platform = LocalDesktopPlatform.current
    val s = strings()
    val routeAttribution = remember(log, isPrivacyMode) {
        RouteAttributionFormatter.format(log, isPrivacyMode)
    }
    val scope = rememberCoroutineScope()
    val isCancelled = log.errorSource == "REQUEST_CANCELLED"
    val statusTone = when {
        log.isPending -> BadgeTone.INFO
        isCancelled -> BadgeTone.NEUTRAL
        log.statusCode in 200..299 -> BadgeTone.SUCCESS
        log.statusCode in 300..499 -> BadgeTone.WARNING
        else -> BadgeTone.ERROR
    }
    val statusBadgeText = when {
        log.isPending -> log.requestPhase?.let(s::activityRequestPhase) ?: s.activityPending
        isCancelled -> s.activityRequestCancelled
        else -> "HTTP ${log.statusCode}"
    }
    val hasDebugData =
        isDebugMode || log.requestHeaders != null || log.requestBody != null || log.responseHeaders != null || log.responseBody != null

    val content: @Composable () -> Unit = {
        Surface(
            modifier = if (embedded) Modifier.fillMaxSize() else Modifier
                .width(760.dp)
                .heightIn(min = 420.dp, max = 760.dp),
            shape = RoundedCornerShape(AppTokens.Radius.large),
            color = MaterialTheme.colorScheme.surface,
            shadowElevation = if (embedded) 0.dp else AppTokens.Elevation.dialog
        ) {
            Column(
                modifier = Modifier.fillMaxWidth()
            ) {
                // Header
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = AppTokens.Spacing.card, vertical = AppTokens.Spacing.md),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Text(
                                text = s.activityDetailTitle,
                                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                                color = MaterialTheme.colorScheme.onSurface
                            )
                            StatusBadge(
                                text = statusBadgeText,
                                tone = statusTone,
                                showDot = log.isPending,
                                pulse = log.isPending
                            )
                            if (isDebugMode) {
                                StatusBadge(
                                    text = "DEBUG",
                                    tone = BadgeTone.INFO
                                )
                            }
                        }
                        Text(
                            text = log.id,
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontFamily = FontFamily.Monospace,
                                fontSize = 10.sp
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f)
                        )
                    }

                    IconButton(
                        onClick = onDismiss,
                        modifier = Modifier.size(AppTokens.Size.iconLarge)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Close,
                            contentDescription = s.commonClose,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(AppTokens.Size.iconMedium)
                        )
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

                // Scrollable Content
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f, fill = false)
                        .verticalScroll(rememberScrollState())
                        .padding(AppTokens.Spacing.card),
                    verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.md)
                ) {
                    if (log.toolCalls.isNotEmpty()) {
                        ActivityToolProgress(log, readToolExecutions)
                    }
                    DetailSectionCard(title = s.activityTimingTitle) {
                        if (log.timingBreakdown() != null) {
                            ActivityTimingBreakdown(log)
                        }
                        val durationFormatted = when {
                            log.isPending -> s.activityProcessing
                            log.durationMs >= 1000L -> "${formatDuration(log.durationMs)} (${log.durationMs} ms)"
                            else -> "${log.durationMs} ms"
                        }
                        val durationColor = if (!log.isPending && log.durationMs > 0) {
                            getDurationLatencyTier(log.durationMs).toColor(MaterialTheme.colorScheme.primary)
                        } else {
                            MaterialTheme.colorScheme.primary
                        }
                        DetailItemRow(s.activityDetailDuration, durationFormatted, highlightColor = durationColor)
                        log.firstTokenMs?.let { ttft ->
                            val ttftFormatted = if (ttft >= 1000L) {
                                "${formatDuration(ttft)} ($ttft ms)"
                            } else {
                                "$ttft ms"
                            }
                            val ttftColor = getFirstTokenLatencyTier(ttft).toColor(MaterialTheme.colorScheme.secondary)
                            DetailItemRow(s.activityDetailFirstToken, ttftFormatted, highlightColor = ttftColor)
                        }
                        log.firstTextMs?.let {
                            DetailItemRow(s.activityFirstTextLabel, formatDuration(it))
                        }
                        Text(
                            s.activityFirstTextExplanation, style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        val generationSpeed = log.generationTokensPerSecond
                        val unmeasurableReason = log.speedUnmeasurableReason
                        val tpsText = when {
                            log.isPending -> s.activityProcessing
                            generationSpeed != null -> formatTps(generationSpeed)
                            unmeasurableReason != null -> "-- (${s.activitySpeedUnmeasurableReason(unmeasurableReason)})"
                            else -> "--"
                        }
                        DetailItemRow(
                            s.activityDetailTps,
                            tpsText,
                            highlightColor = when {
                                log.isPending -> MaterialTheme.colorScheme.primary
                                generationSpeed != null -> MaterialTheme.colorScheme.primary
                                else -> MaterialTheme.colorScheme.onSurfaceVariant
                            }
                        )
                        val throughput = log.throughputTokensPerSecond
                        val throughputText = when {
                            log.isPending -> s.activityProcessing
                            throughput != null -> formatTps(throughput)
                            else -> "--"
                        }
                        DetailItemRow(
                            s.activityDetailThroughput,
                            throughputText,
                            highlightColor = when {
                                log.isPending -> MaterialTheme.colorScheme.secondary
                                throughput != null -> MaterialTheme.colorScheme.secondary
                                else -> MaterialTheme.colorScheme.onSurfaceVariant
                            }
                        )
                    }

                    // 核心链路与请求元数据
                    DetailSectionCard(title = s.activityDetailRouteSection) {
                        DetailItemRow(s.activityDetailMethod, log.method.uppercase())
                        DetailItemRow(s.activityDetailPath, log.path, isMonospace = true)
                        DetailItemRow(s.activityDetailTimestamp, formatFullTime(log.timestamp))
                        val contextDesc = when (log.compressionState) {
                            ContextCompressionState.COMPRESSION_TASK -> s.activityContextCompressionTaskDesc
                            ContextCompressionState.COMPRESSED -> {
                                if (log.checkpointIndex != null) "${s.activityContextCompressedDesc} [#${log.checkpointIndex}]"
                                else s.activityContextCompressedDesc
                            }

                            ContextCompressionState.TITLE_GENERATION -> s.activityContextTitleGenDesc
                            ContextCompressionState.TERMINAL_CLASSIFIER -> s.activityContextTerminalClassifierDesc
                            ContextCompressionState.WEB_SEARCH -> s.activityContextWebSearchDesc
                            ContextCompressionState.NONE -> s.activityContextNormal
                        }
                        val contextColor = when (log.compressionState) {
                            ContextCompressionState.COMPRESSION_TASK -> MaterialTheme.colorScheme.tertiary
                            ContextCompressionState.COMPRESSED -> MaterialTheme.colorScheme.tertiary
                            ContextCompressionState.TITLE_GENERATION -> MaterialTheme.colorScheme.secondary
                            ContextCompressionState.WEB_SEARCH -> MaterialTheme.colorScheme.secondary
                            ContextCompressionState.TERMINAL_CLASSIFIER -> MaterialTheme.colorScheme.primary
                            ContextCompressionState.NONE -> MaterialTheme.colorScheme.onSurfaceVariant
                        }
                        DetailItemRow(s.activityDetailContextStateLabel, contextDesc, highlightColor = contextColor)
                        log.toolCallName?.let { toolName ->
                            val actionType = AgentActionClassifier.classify(toolName)
                            val actionDesc = when (actionType) {
                                AgentActionType.CODE_SEARCH -> "${s.activityEndpointCodeSearch} ($toolName)"
                                AgentActionType.FILE_READ -> "${s.activityEndpointFileRead} ($toolName)"
                                AgentActionType.CODE_EDIT -> "${s.activityEndpointCodeEdit} ($toolName)"
                                AgentActionType.COMMAND_EXEC -> "${s.activityEndpointCommandExec} ($toolName)"
                                AgentActionType.WEB_SEARCH -> "${s.activityEndpointWebSearchTool} ($toolName)"
                                AgentActionType.SUBAGENT -> "${s.activityEndpointSubagent} ($toolName)"
                                AgentActionType.CUSTOM_TOOL -> s.activityEndpointCustomTool(toolName)
                                AgentActionType.CHAT_RESPONSE -> s.activityEndpointChatResponse
                            }
                            DetailItemRow(
                                s.activityDetailToolCall,
                                actionDesc,
                                highlightColor = MaterialTheme.colorScheme.secondary
                            )
                        }
                        if (log.retryCount > 0) {
                            DetailItemRow(
                                s.activityRetryCount,
                                s.activityRetryBadge(log.retryCount),
                                highlightColor = MaterialTheme.colorScheme.tertiary
                            )
                        }
                        log.clientSource?.let { DetailItemRow(s.activityDetailClientSource, it) }
                        log.sessionId?.let { DetailItemRow(s.activitySessionId, it, isMonospace = true) }

                        val hostEmail = log.hostAccountEmail
                        val routedEmail = log.routedAccountEmail
                        val isDifferentAccount = routedEmail != null && hostEmail != null && routedEmail != hostEmail
                        val effectiveStrategy = log.effectiveRoutingStrategy

                        val host =
                            if (isPrivacyMode) com.yuzhiqiang.antigravity.logging.AppLog.maskEmail(hostEmail) else hostEmail
                        val routed =
                            if (isPrivacyMode) com.yuzhiqiang.antigravity.logging.AppLog.maskEmail(routedEmail) else routedEmail

                        if (effectiveStrategy != null) {
                            val strategyLabel = when (effectiveStrategy) {
                                com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST -> s.activityDetailStrategyExpiring
                                com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY -> s.activityDetailStrategyFailover
                                com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN -> s.activityDetailStrategyRoundRobin
                                com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION -> s.activityDetailStrategySticky
                            }
                            DetailItemRow(s.activityDetailStrategy, strategyLabel)
                        }

                        val (statusText, statusColor) = when (effectiveStrategy) {
                            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST -> {
                                if (isDifferentAccount) {
                                    s.activityDetailStatusExpiring to MaterialTheme.colorScheme.tertiary
                                } else {
                                    s.activityDetailStatusDirect to MaterialTheme.colorScheme.onSurfaceVariant
                                }
                            }

                            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY -> {
                                if (isDifferentAccount) {
                                    s.activityDetailStatusRelayed to MaterialTheme.colorScheme.tertiary
                                } else {
                                    s.activityDetailStatusDirect to MaterialTheme.colorScheme.onSurfaceVariant
                                }
                            }

                            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN ->
                                s.activityDetailStatusRoundRobin to MaterialTheme.colorScheme.primary

                            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION ->
                                s.activityDetailStatusSticky to MaterialTheme.colorScheme.secondary

                            else -> s.activityDetailStatusDirect to MaterialTheme.colorScheme.onSurfaceVariant
                        }

                        if (isDifferentAccount) {
                            host?.let { DetailItemRow(s.activityDetailHostAccount, it) }
                        }
                        routed?.let { DetailItemRow(s.activityDetailRoutedAccount, it) }
                        DetailItemRow(
                            s.activityDetailRouteStatus,
                            statusText,
                            highlightColor = statusColor
                        )
                        val decision = log.selectionDecision
                        if (decision != null) {
                            if (decision.reasonSummary.isNotBlank()) {
                                DetailItemRow(
                                    s.activityDetailDecisionReason,
                                    decision.reasonSummary,
                                    highlightColor = MaterialTheme.colorScheme.primary
                                )
                            }
                            if (routeAttribution.actionDetailText.isNotBlank()) {
                                Surface(
                                    modifier = Modifier.fillMaxWidth(),
                                    shape = RoundedCornerShape(6.dp),
                                    color = MaterialTheme.colorScheme.surface.copy(alpha = 0.72f),
                                    border = BorderStroke(
                                        1.dp,
                                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f)
                                    )
                                ) {
                                    Column(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .padding(horizontal = 10.dp, vertical = 8.dp),
                                        verticalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Text(
                                            text = s.activityDetailDecisionDetail,
                                            style = MaterialTheme.typography.labelSmall.copy(
                                                fontWeight = FontWeight.SemiBold,
                                                fontSize = 11.sp
                                            ),
                                            color = MaterialTheme.colorScheme.onSurfaceVariant
                                        )
                                        Text(
                                            text = routeAttribution.actionDetailText,
                                            style = MaterialTheme.typography.bodySmall.copy(
                                                fontWeight = FontWeight.Medium,
                                                fontSize = 12.sp,
                                                lineHeight = 18.sp
                                            ),
                                            color = MaterialTheme.colorScheme.onSurface,
                                            modifier = Modifier.fillMaxWidth()
                                        )
                                    }
                                }
                            }
                            if (decision.candidateCount > 1) {
                                DetailItemRow(
                                    s.activityDetailDecisionCandidates,
                                    decision.candidateCount.toString()
                                )
                            }
                        }
                        log.routedAccountId?.takeIf { it != log.routedAccountEmail }?.let {
                            DetailItemRow(s.activityDetailRoutedAccountId, it, isMonospace = true)
                        }
                        DetailItemRow(
                            s.activityDetailRouteMode,
                            if (log.isOfficialPassthrough) s.activityDetailPassthroughMode else s.activityDetailForwardMode
                        )
                        val activityModelId = log.modelIdentity?.primaryModelId
                        activityModelId?.let { DetailItemRow(s.activityDetailTargetModel, it, isMonospace = true) }
                        log.modelIdentity?.requestedModelId
                            ?.takeIf { it != activityModelId }
                            ?.let { DetailItemRow(s.activityDetailRequestedModel, it, isMonospace = true) }
                        log.modelIdentity?.responseModelId
                            ?.takeIf { it.isNotBlank() }
                            ?.let { DetailItemRow(s.activityDetailResponseModel, it, isMonospace = true) }
                        if (!log.isOfficialPassthrough) {
                            log.providerName?.let { DetailItemRow(s.activityDetailProvider, it) }
                        }
                    }

                    // 2. Token 消耗统计 (若存在)
                    val hasTokenInfo = log.totalTokens != null || log.inputTokens != null || log.outputTokens != null ||
                        log.cacheReadTokens != null || log.cacheWriteTokens != null || log.reasoningTokens != null ||
                        log.unattributedTokens != null
                    if (hasTokenInfo) {
                        DetailSectionCard(title = s.activityDetailTokenSection) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                TokenMetricBadge(
                                    s.activityDetailPromptTokens,
                                    log.inputTokens?.let(::formatTokens) ?: "—",
                                    Modifier.weight(1f)
                                )
                                TokenMetricBadge(
                                    s.activityDetailCompletionTokens,
                                    log.outputTokens?.let(::formatTokens) ?: "—",
                                    Modifier.weight(1f)
                                )
                                TokenMetricBadge(
                                    s.activityDetailTotalTokens,
                                    log.displayTotalTokens?.let(::formatTokens) ?: "—",
                                    Modifier.weight(1f),
                                    isTotal = true
                                )
                            }

                            if (log.reasoningTokens != null || log.cacheReadTokens != null || log.cacheWriteTokens != null ||
                                log.unattributedTokens != null
                            ) {
                                val hitRate =
                                    calculateCacheHitRate(log.cacheReadTokens, log.inputTokens, log.cacheWriteTokens)
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    TokenMetricBadge(
                                        s.activityDetailReasoningTokens,
                                        log.reasoningTokens?.let(::formatTokens) ?: "—",
                                        Modifier.weight(1f)
                                    )
                                    TokenMetricBadge(
                                        s.activityDetailCacheReadTokens,
                                        log.cacheReadTokens?.let(::formatTokens) ?: "—",
                                        Modifier.weight(1f)
                                    )

                                    log.cacheWriteTokens?.takeIf { it > 0L }?.let {
                                        TokenMetricBadge(
                                            s.activityCacheWriteLabel,
                                            formatTokens(it),
                                            Modifier.weight(1f)
                                        )
                                    }
                                    log.unattributedTokens?.takeIf { it > 0L }?.let { unattributed ->
                                        TokenMetricBadge(
                                            s.activityDetailUnattributedTokens,
                                            formatTokens(unattributed),
                                            Modifier.weight(1f)
                                        )
                                    }
                                    if (hitRate != null) {
                                        TokenMetricBadge(
                                            label = s.activityDetailCacheHitRate,
                                            value = formatHitRate(hitRate),
                                            customValueColor = getCacheHitRateColor(hitRate),
                                            modifier = Modifier.weight(1f)
                                        )
                                    }
                                }
                            }
                        }
                    }

                    if (cost != null && (cost.costUsd ?: 0.0) > 0.0) {
                        DetailSectionCard(title = s.activityCostLabel) {
                            DetailItemRow(s.activityCostLabel, formatActivityCost(cost, s))
                            Text(
                                activityCostTooltip(cost, s), style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }

                    // 4. 错误详情与异常响应体 (完整无脱敏)
                    if (!log.errorMessage.isNullOrBlank()) {
                        val errorColor =
                            if (isCancelled) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.error
                        val errorBackground =
                            if (isCancelled) MaterialTheme.colorScheme.surfaceVariant else MaterialTheme.colorScheme.errorContainer
                        DetailSectionCard(
                            title = if (isCancelled) s.activityRequestCancelled else s.activityDetailErrorSection,
                            headerColor = errorColor
                        ) {
                            log.errorSource?.let { source ->
                                val sourceLabel = when (source) {
                                    "UPSTREAM_RESPONSE" -> s.activityErrorSourceUpstreamResponse
                                    "UPSTREAM_TRANSPORT" -> s.activityErrorSourceUpstreamTransport
                                    "UPSTREAM_PROTOCOL" -> s.activityErrorSourceUpstreamProtocol
                                    "STUDIO_ADAPTER" -> s.activityErrorSourceStudioAdapter
                                    "STUDIO_PROXY" -> s.activityErrorSourceStudioProxy
                                    "REQUEST_CANCELLED" -> s.activityRequestCancelled
                                    "DOWNSTREAM_TRANSPORT" -> s.activityErrorSourceDownstreamTransport
                                    else -> source
                                }
                                DetailItemRow(
                                    s.activityDetailErrorSource,
                                    sourceLabel,
                                    highlightColor = errorColor
                                )
                            }
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(6.dp))
                                    .background(errorBackground.copy(alpha = 0.25f))
                                    .border(
                                        1.dp,
                                        errorColor.copy(alpha = 0.35f),
                                        RoundedCornerShape(6.dp)
                                    )
                                    .padding(12.dp)
                            ) {
                                val errorMsg = log.errorMessage
                                Text(
                                    text = errorMsg ?: "",
                                    style = MaterialTheme.typography.bodySmall.copy(
                                        fontFamily = FontFamily.Monospace,
                                        fontSize = 12.sp,
                                        lineHeight = 18.sp
                                    ),
                                    color = errorColor
                                )
                            }
                        }
                    }

                    // 5. Debug 详细报文（请求头、请求体、响应头、响应体）
                    if (hasDebugData) {
                        DetailSectionCard(
                            title = s.activityDetailDebugSection,
                            headerColor = MaterialTheme.colorScheme.primary
                        ) {
                            val reqHeaders = log.requestHeaders
                            // 5.1 请求头 (Request Headers)
                            if (!reqHeaders.isNullOrEmpty()) {
                                HeadersDisplayBlock(
                                    title = s.activityDetailRequestHeaders,
                                    headers = reqHeaders,
                                    onCopy = {
                                        copyHeadersToClipboard(platform, reqHeaders, onCopyNotice, s)
                                    },
                                    s = s
                                )
                            }

                            val reqBody = log.requestBody
                            // 5.2 请求数据 (Request Body)
                            if (!reqBody.isNullOrBlank()) {
                                PayloadDisplayBlock(
                                    title = s.activityDetailRequestBody,
                                    payload = reqBody,
                                    onCopy = {
                                        if (platform.copyToClipboard(reqBody)) {
                                            onCopyNotice(s.commonCopied)
                                        }
                                    },
                                    s = s
                                )
                            }

                            val respHeaders = log.responseHeaders
                            // 5.3 响应头 (Response Headers)
                            if (!respHeaders.isNullOrEmpty()) {
                                HeadersDisplayBlock(
                                    title = s.activityDetailResponseHeaders,
                                    headers = respHeaders,
                                    onCopy = {
                                        copyHeadersToClipboard(platform, respHeaders, onCopyNotice, s)
                                    },
                                    s = s
                                )
                            }

                            val respBody = log.responseBody
                            // 5.4 响应数据 (Response Body)
                            if (!respBody.isNullOrBlank()) {
                                PayloadDisplayBlock(
                                    title = s.activityDetailResponseBody,
                                    payload = respBody,
                                    onCopy = {
                                        if (platform.copyToClipboard(respBody)) {
                                            onCopyNotice(s.commonCopied)
                                        }
                                    },
                                    s = s
                                )
                            }

                            if (log.requestHeaders.isNullOrEmpty() && log.requestBody.isNullOrBlank() &&
                                log.responseHeaders.isNullOrEmpty() && log.responseBody.isNullOrBlank()
                            ) {
                                Text(
                                    text = s.activityDetailEmptyPayload,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f)
                                )
                            }
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

                // Actions Footer
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(MaterialTheme.colorScheme.surface)
                        .padding(horizontal = AppTokens.Spacing.card, vertical = AppTokens.Spacing.md),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    val jsonString = withContext(Dispatchers.Default) {
                                        log.toJsonString()
                                    }
                                    if (platform.copyToClipboard(jsonString)) {
                                        onCopyNotice(s.commonCopied)
                                    }
                                }
                            },
                            modifier = Modifier.height(32.dp),
                            shape = RoundedCornerShape(8.dp),
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.ContentCopy,
                                contentDescription = null,
                                modifier = Modifier.size(14.dp)
                            )
                            Spacer(Modifier.width(6.dp))
                            Text(
                                text = s.activityDetailCopyJson,
                                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Medium)
                            )
                        }

                        OutlinedButton(
                            onClick = {
                                val curlCmd = CurlCommandGenerator.generate(log)
                                if (platform.copyToClipboard(curlCmd)) {
                                    onCopyNotice(s.activityDetailCurlCopied)
                                }
                            },
                            modifier = Modifier.height(32.dp),
                            shape = RoundedCornerShape(8.dp),
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Terminal,
                                contentDescription = null,
                                modifier = Modifier.size(14.dp)
                            )
                            Spacer(Modifier.width(6.dp))
                            Text(
                                text = s.activityDetailCopyCurl,
                                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Medium)
                            )
                        }


                        val copyErrorMsg = log.errorMessage
                        if (!copyErrorMsg.isNullOrBlank()) {
                            OutlinedButton(
                                onClick = {
                                    if (platform.copyToClipboard(copyErrorMsg)) {
                                        onCopyNotice(s.commonCopied)
                                    }
                                },
                                modifier = Modifier.height(32.dp),
                                shape = RoundedCornerShape(8.dp),
                                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.ErrorOutline,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.error,
                                    modifier = Modifier.size(14.dp)
                                )
                                Spacer(Modifier.width(6.dp))
                                Text(
                                    text = s.activityDetailCopyError,
                                    style = MaterialTheme.typography.labelMedium.copy(
                                        color = MaterialTheme.colorScheme.error,
                                        fontWeight = FontWeight.Medium
                                    )
                                )
                            }
                        }

                        if (log.errorSource == "UPSTREAM_TRANSPORT" && onOpenNetworkSettings != null) {
                            OutlinedButton(
                                onClick = {
                                    onDismiss()
                                    onOpenNetworkSettings()
                                },
                                modifier = Modifier.height(32.dp),
                                shape = RoundedCornerShape(8.dp),
                                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Router,
                                    contentDescription = null,
                                    modifier = Modifier.size(14.dp)
                                )
                                Spacer(Modifier.width(6.dp))
                                Text(
                                    text = s.settingsOpenNetworkSettings,
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Medium)
                                )
                            }
                        }
                    }

                    Button(
                        onClick = onDismiss,
                        modifier = Modifier.height(32.dp),
                        shape = RoundedCornerShape(8.dp),
                        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 0.dp)
                    ) {
                        Text(
                            text = s.commonClose,
                            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold)
                        )
                    }
                }
            }
        }
    }
    if (embedded) {
        content()
    } else {
        Dialog(onDismissRequest = onDismiss) { content() }
    }
}
