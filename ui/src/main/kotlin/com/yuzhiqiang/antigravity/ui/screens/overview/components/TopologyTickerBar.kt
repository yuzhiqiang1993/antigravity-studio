package com.yuzhiqiang.antigravity.ui.screens.overview.components

import androidx.compose.animation.*
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.AltRoute
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.routing.RouteAttributionSummary
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import androidx.compose.material3.TooltipAnchorPosition
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * 拓扑大盘底沿调度信息情报栏（Card-style Ticker Bar）
 *
 * 采用双行/多行结构化自然排版：
 * 1. 首行：调度标签 + 策略胶囊 + 请求状态徽标 + 会话与模型上下文（仅模型发生转换时展示映射），支持多并发在途请求切换；
 * 2. 次行：精简选号结论（默认脱敏邮箱，悬浮策略胶囊向上展示完整归因，不遮挡下方宿主卡片），检测到模型不一致时追加告警；
 * 3. 优先聚焦在途请求；无在途请求时展示最近一次调度结果与发生时间。
 */
@Composable
fun TopologyTickerBar(
    state: RouteTopologyState,
    modifier: Modifier = Modifier
) {
    val s = LocalStrings.current
    val isDark = MaterialTheme.isDark
    val motion = LocalStudioMotion.current

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val inFlightItems = state.activeAttributions
    var selectedRequestId by remember { mutableStateOf<String?>(null) }
    var isRequestMenuExpanded by remember { mutableStateOf(false) }
    val fallbackItem = state.latestAttribution ?: state.recentAttributions.firstOrNull()
    val activeItem = inFlightItems.firstOrNull { it.id == selectedRequestId }
        ?: inFlightItems.firstOrNull()
        ?: fallbackItem

    val barBg = if (isHovered) {
        if (isDark) Color(0xFF1F2430).copy(alpha = 0.65f) else Color(0xFFF1F3F9).copy(alpha = 0.85f)
    } else {
        if (isDark) Color(0xFF141720).copy(alpha = 0.40f) else Color(0xFFF8FAFD).copy(alpha = 0.50f)
    }

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(bottomStart = 16.dp, bottomEnd = 16.dp))
            .hoverable(interactionSource),
        color = barBg
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 18.dp, vertical = 11.dp),
            contentAlignment = Alignment.CenterStart
        ) {
            if (activeItem != null) {
                val item = activeItem!!
                AnimatedContent(
                    targetState = item.id,
                    transitionSpec = {
                        if (motion.animate) {
                            // 借鉴 GSAP Core 动效哲学 (autoAlpha 与 power2.out / power1.in 缓动)
                            // 彻底摒弃带来视觉眩晕与跳动的垂直位移 (Slide)，采用原位纯净平滑交叉淡隐渐显 (Crossfade)
                            // 行高与文字基线纹丝不动，新旧信息如墨晕染平滑更替，彻底消灭晃眼跳动感
                            val gsapPower2Out = CubicBezierEasing(0.25f, 1.0f, 0.5f, 1.0f)
                            val gsapPower1In = CubicBezierEasing(0.4f, 0.0f, 1.0f, 1.0f)

                            val enterTransition = fadeIn(
                                animationSpec = tween(
                                    durationMillis = 260,
                                    easing = gsapPower2Out
                                )
                            )

                            val exitTransition = fadeOut(
                                animationSpec = tween(
                                    durationMillis = 180,
                                    easing = gsapPower1In
                                )
                            )

                            (enterTransition togetherWith exitTransition).using(
                                SizeTransform(clip = false) { _, _ ->
                                    tween(durationMillis = 200, easing = gsapPower2Out)
                                }
                            )
                        } else {
                            EnterTransition.None togetherWith ExitTransition.None
                        }
                    },
                    contentAlignment = Alignment.CenterStart
                ) { requestId ->
                    val current = inFlightItems.firstOrNull { it.id == requestId }
                        ?: fallbackItem?.takeIf { it.id == requestId }
                        ?: item
                    val primaryColor = MaterialTheme.colorScheme.primary
                    val maskedAccount = remember(current.accountEmailOrProvider) {
                        maskOverviewEmail(current.accountEmailOrProvider)
                    }
                    val modelLabel = remember(current.requestedModelName, current.modelDisplayName) {
                        val req = current.requestedModelName.trim()
                        val run = current.modelDisplayName.trim()
                        if (req.isNotBlank() && !req.equals(run, ignoreCase = true)) "$req → $run" else run
                    }
                    val upstreamModel = remember(
                        current.responseModelName,
                        current.requestedModelName,
                        current.modelDisplayName,
                        fallbackItem?.responseModelName,
                        fallbackItem?.modelDisplayName,
                        fallbackItem?.sessionId,
                        current.sessionId
                    ) {
                        val rawResp = current.responseModelName
                            ?: fallbackItem?.takeIf {
                                (it.sessionId.isNullOrBlank() || it.sessionId == current.sessionId) &&
                                        it.modelDisplayName == current.modelDisplayName
                            }?.responseModelName
                        val resp = rawResp?.trim().orEmpty()
                        val req = current.requestedModelName.trim()
                        val run = current.modelDisplayName.trim()
                        if (resp.isNotBlank() && !resp.equals(run, ignoreCase = true) && !resp.equals(req, ignoreCase = true)) {
                            resp
                        } else {
                            null
                        }
                    }
                    val statusColor = when {
                        current.isPending -> primaryColor
                        current.statusCode >= 400 -> MaterialTheme.colorScheme.error
                        else -> AppStatusColors.success
                    }
                    val statusText = when {
                        current.isPending -> s.topologyTickerStatusInProgress
                        current.statusCode >= 400 -> s.topologyTickerStatusFailed(current.statusCode)
                        else -> s.topologyTickerStatusCompleted
                    }
                    val fullReasonTooltip = remember(
                        current.actionDetailText,
                        current.selectionReasonText,
                        current.accountEmailOrProvider
                    ) {
                        val raw = current.actionDetailText.ifBlank { current.selectionReasonText }
                        replaceRawEmailWithMasked(raw, current.accountEmailOrProvider, maskedAccount)
                    }
                    val compactReasonText = remember(
                        current.compactReasonText,
                        current.actionDetailText,
                        current.selectionReasonText,
                        current.accountEmailOrProvider,
                        maskedAccount
                    ) {
                        val base = current.compactReasonText
                            .ifBlank { current.actionDetailText }
                            .ifBlank { current.selectionReasonText }
                        replaceRawEmailWithMasked(base, current.accountEmailOrProvider, maskedAccount)
                    }
                    val dispatchTimeText = remember(current.timestamp) {
                        formatDispatchTime(current.timestamp)
                    }
                    val telemetryMetricsText = remember(current.isPending, current.telemetryMetricText, s) {
                        if (current.isPending) {
                            s.topologyTickerStreamingTelemetry
                        } else {
                            current.telemetryMetricText
                        }
                    }

                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        // 第一行：标题 + 并发切换（若有）+ 策略标签（带上方完整归因 Tooltip）+ 状态胶囊 + 会话与模型上下文 + 右侧时间与遥测指标
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(7.dp),
                                modifier = Modifier.weight(1f, fill = false)
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Outlined.AltRoute,
                                        contentDescription = null,
                                        tint = primaryColor,
                                        modifier = Modifier.size(13.dp)
                                    )
                                    Text(
                                        text = s.topologyTickerLatestDispatch,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = MaterialTheme.colorScheme.onSurface,
                                        lineHeight = 16.sp
                                    )
                                }

                                if (inFlightItems.size > 1) {
                                    Box {
                                        Surface(
                                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                            color = MaterialTheme.colorScheme.surfaceContainerHigh,
                                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f)),
                                            modifier = Modifier
                                                .clickable { isRequestMenuExpanded = true }
                                                .pointerHoverIcon(PointerIcon.Hand)
                                        ) {
                                            Row(
                                                modifier = Modifier.padding(start = 6.dp, end = 4.dp, top = 2.dp, bottom = 2.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(2.dp)
                                            ) {
                                                Text(
                                                    text = s.topologyTickerConcurrentRequests(inFlightItems.size),
                                                    fontSize = 11.sp,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                    maxLines = 1,
                                                    lineHeight = 16.sp
                                                )
                                                Icon(
                                                    imageVector = Icons.Outlined.KeyboardArrowDown,
                                                    contentDescription = null,
                                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                                    modifier = Modifier.size(14.dp)
                                                )
                                            }
                                        }
                                        DropdownMenu(
                                            expanded = isRequestMenuExpanded,
                                            onDismissRequest = { isRequestMenuExpanded = false },
                                            modifier = Modifier.widthIn(min = 280.dp, max = 440.dp)
                                        ) {
                                            inFlightItems.forEach { request ->
                                                val reqAccount = maskOverviewEmail(request.accountEmailOrProvider)
                                                DropdownMenuItem(
                                                    text = {
                                                        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                                            Text(
                                                                text = "${request.clientSourceName} · ${request.modelDisplayName} → $reqAccount",
                                                                fontSize = 12.sp,
                                                                maxLines = 1,
                                                                overflow = TextOverflow.Ellipsis
                                                            )
                                                            Text(
                                                                text = s.topologyTickerRequestIdentity(request.sessionId, request.id),
                                                                fontSize = 11.sp,
                                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                                maxLines = 1,
                                                                overflow = TextOverflow.Ellipsis
                                                            )
                                                        }
                                                    },
                                                    onClick = {
                                                        selectedRequestId = request.id
                                                        isRequestMenuExpanded = false
                                                    }
                                                )
                                            }
                                        }
                                    }
                                }

                                StudioTooltip(
                                    text = fullReasonTooltip.takeIf { it != compactReasonText },
                                    positioning = TooltipAnchorPosition.Above
                                ) {
                                    Surface(
                                        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                        color = primaryColor.copy(alpha = if (isDark) 0.16f else 0.10f),
                                        border = BorderStroke(1.dp, primaryColor.copy(alpha = if (isDark) 0.35f else 0.25f))
                                    ) {
                                        Text(
                                            text = current.strategyDisplayName,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = primaryColor,
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            maxLines = 1,
                                            lineHeight = 16.sp
                                        )
                                    }
                                }

                                Surface(
                                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                    color = statusColor.copy(alpha = if (isDark) 0.16f else 0.10f),
                                    border = BorderStroke(1.dp, statusColor.copy(alpha = if (isDark) 0.35f else 0.25f))
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .size(5.dp)
                                                .clip(CircleShape)
                                                .background(statusColor)
                                        )
                                        Text(
                                            text = statusText,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Medium,
                                            color = statusColor,
                                            maxLines = 1,
                                            lineHeight = 16.sp
                                        )
                                    }
                                }

                                val sessionContextText = s.topologyTickerSessionContext(current.clientSourceName, modelLabel)
                                val annotatedSessionContext = remember(sessionContextText, current.clientSourceName, modelLabel, primaryColor) {
                                    buildHighlightedText(
                                        fullText = sessionContextText,
                                        targets = listOf(current.clientSourceName, modelLabel),
                                        highlightColor = primaryColor
                                    )
                                }

                                Text(
                                    text = annotatedSessionContext,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Normal,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )

                                if (upstreamModel != null) {
                                    StudioTooltip(text = s.topologyTickerUpstreamModelTooltip) {
                                        Surface(
                                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                            color = MaterialTheme.colorScheme.surfaceContainerHigh.copy(alpha = 0.85f),
                                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f))
                                        ) {
                                            Text(
                                                text = s.topologyTickerUpstreamModel(upstreamModel),
                                                fontSize = 11.sp,
                                                fontFamily = FontFamily.Monospace,
                                                fontWeight = FontWeight.Medium,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp),
                                                maxLines = 1,
                                                lineHeight = 15.sp
                                            )
                                        }
                                    }
                                }
                            }

                            if (dispatchTimeText.isNotBlank()) {
                                Text(
                                    text = dispatchTimeText,
                                    fontSize = 11.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    fontWeight = FontWeight.Normal,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.80f),
                                    maxLines = 1
                                )
                            }
                        }

                        // 第二行：左侧精简选号结论 + 右侧性能遥测指标（耗时、Token、缓存命中）
                        val reasonHighlightColor = if (current.statusCode >= 400) {
                            MaterialTheme.colorScheme.error
                        } else if (current.isNotableDispatch) {
                            AppStatusColors.warning
                        } else {
                            primaryColor
                        }
                        val annotatedActionText = remember(compactReasonText, maskedAccount, reasonHighlightColor) {
                            buildHighlightedText(
                                fullText = compactReasonText,
                                targets = listOf(maskedAccount),
                                highlightColor = reasonHighlightColor
                            )
                        }

                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Text(
                                text = annotatedActionText,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Normal,
                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.92f),
                                lineHeight = 19.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                            if (telemetryMetricsText.isNotBlank()) {
                                Spacer(modifier = Modifier.width(16.dp))
                                Text(
                                    text = telemetryMetricsText,
                                    fontSize = 11.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    fontWeight = FontWeight.Normal,
                                    color = if (current.isPending) primaryColor else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f),
                                    maxLines = 1
                                )
                            }
                        }
                    }
                }
            } else {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Outlined.AltRoute,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f),
                            modifier = Modifier.size(13.dp)
                        )
                        Text(
                            text = s.topologyTickerLatestDispatch,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Bold,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            lineHeight = 16.sp
                        )
                    }
                    Text(
                        text = if (state.isGatewayRunning) {
                            s.topologyTickerGatewayReady
                        } else {
                            s.topologyTickerGatewayStopped
                        },
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Normal,
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }
    }
}

private fun maskOverviewEmail(account: String): String {
    if (!account.contains("@")) return account
    if (account.substringBefore('@').contains('*')) return account
    return AppLog.maskEmail(account)
}

private fun replaceRawEmailWithMasked(text: String, rawAccount: String, maskedAccount: String): String {
    if (text.isBlank()) return text
    return if (rawAccount.contains("@") && rawAccount != maskedAccount) {
        text.replace(rawAccount, maskedAccount)
    } else {
        text
    }
}

private fun formatDispatchTime(timestamp: Long): String {
    if (timestamp <= 0L) return ""
    return SimpleDateFormat("HH:mm:ss", Locale.getDefault()).format(Date(timestamp))
}

/**
 * 历史弹窗回调兼容重载。
 */
@Deprecated(
    message = "RouteDecisionTraceDialog 已移除，单行调度横幅直接完整展示决策原因，不再需要点击弹窗回调",
    replaceWith = ReplaceWith("TopologyTickerBar(state, modifier)")
)
@Composable
fun TopologyTickerBar(
    state: RouteTopologyState,
    onShowDetailClick: (RouteAttributionSummary) -> Unit,
    modifier: Modifier = Modifier
) = TopologyTickerBar(state = state, modifier = modifier)

/**
 * 将整段文本中的关键实体（宿主名称、模型名称、账号邮箱等）精准提取并应用高亮主题色与半粗体样式。
 */
private fun buildHighlightedText(
    fullText: String,
    targets: List<String>,
    highlightColor: Color
): AnnotatedString {
    if (targets.isEmpty() || fullText.isBlank()) {
        return AnnotatedString(fullText)
    }

    val validTargets = targets.filter { it.isNotBlank() }.distinct().sortedByDescending { it.length }
    if (validTargets.isEmpty()) {
        return AnnotatedString(fullText)
    }

    val matches = mutableListOf<IntRange>()
    for (target in validTargets) {
        var startIndex = 0
        while (startIndex < fullText.length) {
            val idx = fullText.indexOf(target, startIndex, ignoreCase = false)
            if (idx == -1) break
            val range = idx until (idx + target.length)
            val overlaps = matches.any { existing ->
                maxOf(existing.first, range.first) <= minOf(existing.last, range.last)
            }
            if (!overlaps) {
                matches.add(range)
            }
            startIndex = idx + target.length
        }
    }

    if (matches.isEmpty()) {
        return AnnotatedString(fullText)
    }

    matches.sortBy { it.first }

    return buildAnnotatedString {
        var lastIndex = 0
        for (range in matches) {
            if (range.first > lastIndex) {
                append(fullText.substring(lastIndex, range.first))
            }
            pushStyle(
                SpanStyle(
                    color = highlightColor,
                    fontWeight = FontWeight.SemiBold
                )
            )
            append(fullText.substring(range.first, range.last + 1))
            pop()
            lastIndex = range.last + 1
        }
        if (lastIndex < fullText.length) {
            append(fullText.substring(lastIndex))
        }
    }
}
