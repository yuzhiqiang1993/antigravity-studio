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
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import androidx.compose.material3.TooltipAnchorPosition
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.ui.utils.formatTimeOnly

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
    modifier: Modifier = Modifier,
    onCollapseClick: (() -> Unit)? = null
) {
    val s = LocalStrings.current
    val isDark = MaterialTheme.isDark
    val motion = LocalStudioMotion.current

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val inFlightItems = state.activeAttributions

    // ── 调度信息排队轮播管理器（FIFO 排队 + 保底 1 秒 + 排空驻留最后活跃项） ──
    val queue = remember { TickerRotationQueue() }
    var displayItem by remember { mutableStateOf(queue.update(state, System.currentTimeMillis())) }

    LaunchedEffect(state) {
        while (isActive) {
            val now = System.currentTimeMillis()
            displayItem = queue.update(state, now)
            val hasActiveSession = state.activeSessions.isNotEmpty() || state.activeAttributions.isNotEmpty()
            val nextDelay = queue.nextTransitionDelayMs(now, hasActiveSession)
            if (nextDelay == null || nextDelay < 0L) {
                // 完全空闲待机或稳态驻留：无需轮询，挂起等待外部 state 信号触发下一次 LaunchedEffect
                break
            }
            if (nextDelay == 0L) {
                // 需要立即轮换或退场
                kotlinx.coroutines.yield()
                continue
            }
            // 精确挂起至下一次轮转时间点，杜绝 40ms/100ms 盲轮询
            delay(nextDelay)
        }
    }

    val currentSessionKey = displayItem?.resolveSessionKey()

    // ── 上游实际模型常驻记忆 ──
    // 按“运行模型”维度记住最近一次确认的上游模型，组件初始化时优先从最近归因历史中预热。
    val initialUpstream = remember(currentSessionKey) {
        val modelKey = displayItem?.modelDisplayName?.trim()
        val directUpstream = displayItem?.upstreamModelName?.trim()?.takeIf { it.isNotEmpty() }
        val matchingRecent = state.recentAttributions.firstOrNull {
            it.modelDisplayName.trim() == modelKey && it.upstreamModelName?.isNotBlank() == true
        }?.upstreamModelName?.trim()
        PinnedUpstreamModel(
            modelKey = modelKey,
            name = directUpstream ?: matchingRecent
        )
    }
    var pinnedUpstream by remember(currentSessionKey) { mutableStateOf(initialUpstream) }

    LaunchedEffect(
        displayItem?.id,
        displayItem?.modelDisplayName,
        displayItem?.isPending,
        displayItem?.upstreamModelName,
        displayItem?.isUpstreamModelReported
    ) {
        val item = displayItem ?: return@LaunchedEffect
        pinnedUpstream = pinnedUpstream.observe(
            modelDisplayName = item.modelDisplayName,
            isPending = item.isPending,
            isUpstreamModelReported = item.isUpstreamModelReported,
            upstreamModelName = item.upstreamModelName
        )
    }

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
                .defaultMinSize(minHeight = 66.dp)
                .padding(horizontal = 18.dp, vertical = 10.dp),
            contentAlignment = Alignment.CenterStart
        ) {
            AnimatedContent(
                targetState = currentSessionKey,
                transitionSpec = {
                    if (motion.animate) {
                        // 借鉴 GSAP Core / Apple 空间动效哲学：会话切换使用轻量定向微推移与淡入淡出
                        val gsapPower2Out = CubicBezierEasing(0.16f, 1.0f, 0.3f, 1.0f)
                        val gsapPower1In = CubicBezierEasing(0.4f, 0.0f, 1.0f, 1.0f)

                        val enterTransition = fadeIn(
                            animationSpec = tween(durationMillis = 200, easing = gsapPower2Out)
                        ) + slideInHorizontally(
                            animationSpec = tween(durationMillis = 200, easing = gsapPower2Out),
                            initialOffsetX = { fullWidth -> (fullWidth * 0.02f).toInt().coerceIn(4, 12) }
                        )

                        val exitTransition = fadeOut(
                            animationSpec = tween(durationMillis = 150, easing = gsapPower1In)
                        ) + slideOutHorizontally(
                            animationSpec = tween(durationMillis = 150, easing = gsapPower1In),
                            targetOffsetX = { fullWidth -> (-fullWidth * 0.02f).toInt().coerceIn(-12, -4) }
                        )

                        (enterTransition togetherWith exitTransition).using(
                            SizeTransform(clip = false) { _, _ ->
                                tween(durationMillis = 180, easing = gsapPower2Out)
                            }
                        )
                    } else {
                        EnterTransition.None togetherWith ExitTransition.None
                    }
                },
                contentAlignment = Alignment.CenterStart
            ) { sessionKey ->
                val current = displayItem
                if (sessionKey != null && current != null) {
                    val primaryColor = MaterialTheme.colorScheme.primary
                    val displayAccount = remember(current.accountEmailOrProvider, state.isPrivacyMode) {
                        if (state.isPrivacyMode) {
                            maskOverviewEmail(current.accountEmailOrProvider)
                        } else {
                            current.accountEmailOrProvider
                        }
                    }
                    val modelLabel = remember(current.requestedModelName, current.modelDisplayName) {
                        val req = current.requestedModelName.trim()
                        val run = current.modelDisplayName.trim()
                        if (req.isNotBlank() && !req.equals(run, ignoreCase = true)) "$req → $run" else run
                    }
                    // 优先使用当前请求实时回执的上游模型，兜底使用常驻记忆（避免模型切换瞬间串号）
                    val upstreamModel = current.upstreamModelName?.trim()?.takeIf { it.isNotEmpty() }
                        ?: pinnedUpstream.name?.takeIf {
                            pinnedUpstream.modelKey == current.modelDisplayName.trim()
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
                    val providerCallText = remember(
                        current.providerName,
                        current.statusCode,
                        current.isPending,
                        s
                    ) {
                        val provider = current.providerName?.trim()?.takeIf { it.isNotEmpty() }
                            ?: s.topologyTickerThirdPartyService
                        when {
                            current.isPending -> s.topologyTickerProviderInProgress(provider)
                            current.statusCode >= 400 -> s.topologyTickerProviderFailed(provider, current.statusCode)
                            else -> s.topologyTickerProviderSucceeded(provider)
                        }
                    }
                    val fullReasonTooltip = remember(
                        current.actionDetailText,
                        current.selectionReasonText,
                        current.accountEmailOrProvider,
                        current.providerName,
                        current.isOfficialRequest,
                        current.statusCode,
                        current.isPending,
                        displayAccount,
                        providerCallText
                    ) {
                        if (!current.isOfficialRequest) {
                            providerCallText
                        } else {
                            val raw = current.actionDetailText.ifBlank { current.selectionReasonText }
                            replaceRawEmailWithMasked(raw, current.accountEmailOrProvider, displayAccount)
                        }
                    }
                    val compactReasonText = remember(
                        current.compactReasonText,
                        current.actionDetailText,
                        current.selectionReasonText,
                        current.accountEmailOrProvider,
                        current.providerName,
                        current.isOfficialRequest,
                        current.statusCode,
                        current.isPending,
                        displayAccount,
                        providerCallText
                    ) {
                        if (!current.isOfficialRequest) {
                            providerCallText
                        } else {
                            val base = current.compactReasonText
                                .ifBlank { current.actionDetailText }
                                .ifBlank { current.selectionReasonText }
                            replaceRawEmailWithMasked(base, current.accountEmailOrProvider, displayAccount)
                        }
                    }
                    val dispatchTimeText = remember(current.timestamp) {
                        formatDispatchTime(current.timestamp)
                    }
                    val telemetryMetricsText = remember(current.isPending, current.telemetryMetricText) {
                        if (current.isPending) {
                            ""
                        } else {
                            current.telemetryMetricText
                        }
                    }

                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        // 第一行：标题 + 会话与模型上下文 + 上游实际版本（若有） ────── 右侧：状态胶囊 + 时间 + 折叠按钮
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp)
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(7.dp),
                                modifier = Modifier.weight(1f)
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
                                        text = if (current.isOfficialRequest) s.topologyTickerLatestDispatch else s.topologyTickerLatestCall,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = MaterialTheme.colorScheme.onSurface,
                                        lineHeight = 16.sp
                                    )
                                }

                                if (current.isSubagent) {
                                    Surface(
                                        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                        color = primaryColor.copy(alpha = if (isDark) 0.16f else 0.10f),
                                        border = BorderStroke(1.dp, primaryColor.copy(alpha = if (isDark) 0.35f else 0.25f))
                                    ) {
                                        Text(
                                            text = s.topologySubagentBadge,
                                            fontSize = 10.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = primaryColor,
                                            modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp),
                                            lineHeight = 14.sp
                                        )
                                    }
                                }

                                val sessionContextText = if (current.isSubagent) {
                                    s.topologyTickerSubagentContext(current.clientSourceName, modelLabel)
                                } else {
                                    s.topologyTickerSessionContext(current.clientSourceName, modelLabel)
                                }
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
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )

                                if (upstreamModel != null) {
                                    StudioTooltip(text = s.topologyTickerUpstreamModelTooltip) {
                                        Surface(
                                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                            color = MaterialTheme.colorScheme.surfaceContainerHigh.copy(alpha = 0.85f),
                                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f))
                                        ) {
                                            Text(
                                                text = s.topologyTickerUpstreamModel(upstreamModel),
                                                fontSize = 11.sp,
                                                fontFamily = FontFamily.Monospace,
                                                fontWeight = FontWeight.Medium,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.5.dp),
                                                maxLines = 1,
                                                lineHeight = 15.sp
                                            )
                                        }
                                    }
                                }
                            }

                            // 第一行右侧：状态胶囊 + 发生时间 + 折叠按钮
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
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

                                if (onCollapseClick != null) {
                                    TickerCollapseButton(onClick = onCollapseClick)
                                }
                            }
                        }

                        // 第二行：左侧[策略胶囊] + 选号决策归因 ─────── 右侧：性能遥测指标
                        val reasonHighlightColor = if (current.statusCode >= 400) {
                            MaterialTheme.colorScheme.error
                        } else if (current.isNotableDispatch) {
                            AppStatusColors.warning
                        } else {
                            primaryColor
                        }
                        val annotatedActionText = remember(
                            compactReasonText,
                            displayAccount,
                            current.providerName,
                            current.isOfficialRequest,
                            reasonHighlightColor
                        ) {
                            buildHighlightedText(
                                fullText = compactReasonText,
                                targets = if (current.isOfficialRequest) {
                                    listOf(displayAccount)
                                } else {
                                    listOfNotNull(current.providerName?.takeIf { it.isNotBlank() })
                                },
                                highlightColor = reasonHighlightColor
                            )
                        }

                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                modifier = Modifier.weight(1f, fill = false)
                            ) {
                                if (current.isOfficialRequest) {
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
                                } else {
                                    Surface(
                                        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                        color = MaterialTheme.colorScheme.surfaceContainerHigh.copy(alpha = 0.85f),
                                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f))
                                    ) {
                                        Text(
                                            text = s.topologyTickerThirdPartyService,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            maxLines = 1,
                                            lineHeight = 16.sp
                                        )
                                    }
                                }

                                Text(
                                    text = annotatedActionText,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.Normal,
                                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.92f),
                                    lineHeight = 19.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }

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
                } else {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            modifier = Modifier.weight(1f)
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

                        if (onCollapseClick != null) {
                            Spacer(modifier = Modifier.width(12.dp))
                            TickerCollapseButton(onClick = onCollapseClick)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun TickerCollapseButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isDark = MaterialTheme.isDark
    val s = LocalStrings.current

    val shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs)
    val bg by animateColorAsState(
        targetValue = if (isHovered) {
            if (isDark) Color(0xFF262C3D) else Color(0xFFE2E8F0).copy(alpha = 0.75f)
        } else {
            Color.Transparent
        },
        animationSpec = tween(AppTokens.Motion.hover),
        label = "tickerCollapseBtnBg"
    )
    val borderCol by animateColorAsState(
        targetValue = if (isHovered) {
            MaterialTheme.colorScheme.primary.copy(alpha = 0.55f)
        } else {
            Color.Transparent
        },
        animationSpec = tween(AppTokens.Motion.hover),
        label = "tickerCollapseBtnBorder"
    )
    val iconTint by animateColorAsState(
        targetValue = if (isHovered) {
            MaterialTheme.colorScheme.primary
        } else {
            MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f)
        },
        animationSpec = tween(AppTokens.Motion.hover),
        label = "tickerCollapseBtnIcon"
    )

    Surface(
        onClick = onClick,
        modifier = modifier
            .size(20.dp)
            .clip(shape)
            .pointerHoverIcon(PointerIcon.Hand),
        shape = shape,
        color = bg,
        border = BorderStroke(1.dp, borderCol),
        interactionSource = interactionSource
    ) {
        StudioTooltip(
            text = s.topologyTickerCollapse,
            positioning = TooltipAnchorPosition.Above
        ) {
            Box(
                modifier = Modifier.fillMaxSize(),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Outlined.KeyboardArrowDown,
                    contentDescription = s.topologyTickerCollapse,
                    tint = iconTint,
                    modifier = Modifier.size(14.dp)
                )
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
    return formatTimeOnly(timestamp)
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



private fun RouteAttributionSummary.resolveSessionKey(): String {
    val sid = sessionId?.trim().orEmpty()
    return if (sid.isNotEmpty()) {
        sid
    } else {
        "${clientSourceName.trim()}@@${modelDisplayName.trim()}@@$isSubagent"
    }
}

/**
 * 上游实际模型的常驻记忆：按运行模型归档最近一次确认的上游模型。
 *
 * 上游回执只在请求收尾那刻才有值，若让它跟着在途请求走，标签就会一直闪。
 * 所以这里把它钉住：
 * - 运行模型换了，旧结论作废，等新回执；
 * - 请求进行中或上游根本没报告模型，保留既有结论；
 * - 上游回执与运行模型一致时清空，用户看不出差别就不占地方。
 */
internal data class PinnedUpstreamModel(
    val modelKey: String? = null,
    val name: String? = null
) {
    fun observe(
        modelDisplayName: String,
        isPending: Boolean,
        isUpstreamModelReported: Boolean,
        upstreamModelName: String?
    ): PinnedUpstreamModel {
        val key = modelDisplayName.trim()
        val pinned = if (modelKey != key) PinnedUpstreamModel(key, null) else this
        if (!isUpstreamModelReported) return pinned
        return pinned.copy(name = upstreamModelName?.trim()?.takeIf { it.isNotEmpty() })
    }
}

/**
 * 拓扑底部调度快报排队轮播管理器（纯逻辑类，支持完全独立单测）。
 *
 * 核心规则：
 * 1. 按照 FIFO 顺序依次轮播展示每个调度信息（每个会话/请求）。
 * 2. 保底展示时间（默认 1000ms）：当前条目展示未满 1 秒前，新到调度必须在队列中等待，绝不插队或闪烁顶替。
 * 3. 驻留策略：队列排空且无新会话到来时，持续停留在最后一条活跃调度信息上，原位响应实时流式更新。
 * 4. 终态退场：全部活跃会话退场且队列排空后（满足保底展示时间前提下），平滑回退至“服务已就绪”待机占位。
 * 5. 去抖缓冲：流式请求在展示期间从 pending -> completed 且展示未满 600ms 时，短暂保持 pending 避免文字跳闪。
 */
internal class TickerRotationQueue(
    val minDisplayDurationMs: Long = 1000L,
    val pendingDebounceDurationMs: Long = 600L,
    private val maxQueueSize: Int = 30,
    private val maxSeenHistory: Int = 100
) {
    var currentItem: RouteAttributionSummary? = null
        private set

    var currentItemStartTimeMs: Long = 0L
        private set

    private var currentItemPendingSnapshot: RouteAttributionSummary? = null

    internal val pendingQueue = ArrayDeque<RouteAttributionSummary>()
    private val seenIds = LinkedHashSet<String>()

    val isIdle: Boolean
        get() = currentItem == null && pendingQueue.isEmpty()

    fun update(state: RouteTopologyState, now: Long): RouteAttributionSummary? {
        val inFlightItems = state.activeAttributions
        val fallbackItem = state.latestAttribution ?: state.recentAttributions.firstOrNull()
        val hasActiveSession = state.activeSessions.isNotEmpty() || inFlightItems.isNotEmpty()

        val allCandidates = (inFlightItems + listOfNotNull(fallbackItem) + state.recentAttributions)
            .distinctBy { it.id }

        // 1. 发现新到达的候选条目
        if (!hasActiveSession && currentItem == null && pendingQueue.isEmpty()) {
            // 系统处于完全空闲状态（如刚启动或长期待机），历史归因仅标记为已见过，不作回放
            for (candidate in allCandidates) {
                recordSeenId(candidate.id)
            }
        } else {
            // 提取尚未入队过的新调度项，按产生时间正序排列（FIFO 先来先到）
            val newItems = allCandidates
                .filter { it.id !in seenIds }
                .sortedBy { it.timestamp }

            for (newItem in newItems) {
                recordSeenId(newItem.id)
                if (pendingQueue.size < maxQueueSize) {
                    pendingQueue.addLast(newItem)
                }
            }
        }

        // 2. 如果当前没有展示项
        if (currentItem == null) {
            if (pendingQueue.isNotEmpty()) {
                val next = pendingQueue.removeFirst()
                val latest = allCandidates.firstOrNull { it.id == next.id } ?: next
                setCurrent(latest, now)
            } else if (hasActiveSession && fallbackItem != null) {
                recordSeenId(fallbackItem.id)
                setCurrent(fallbackItem, now)
            }
            return currentItem
        }

        // 3. 当前已有展示项：检查保底展示时间与轮转
        val current = currentItem ?: return null
        val elapsed = (now - currentItemStartTimeMs).coerceAtLeast(0L)

        val latestCurrent = allCandidates.firstOrNull { it.id == current.id }

        if (elapsed < minDisplayDurationMs) {
            // 尚未达到保底 1 秒展示时间：保持展示，仅更新内容
            updateCurrentContent(latestCurrent, elapsed)
            return currentItem
        }

        // 已满足保底 1 秒展示时间：
        if (pendingQueue.isNotEmpty()) {
            // 队列中有等待项：轮转切入下一项
            val next = pendingQueue.removeFirst()
            val latestNext = allCandidates.firstOrNull { it.id == next.id } ?: next
            setCurrent(latestNext, now)
        } else if (hasActiveSession) {
            // 队列排空，但仍有活跃会话：“除非没有新的会话来的时候,才会一直展示最后一个活跃的调度信息”
            updateCurrentContent(latestCurrent, elapsed)
        } else {
            // 队列排空且无活跃会话：“回到服务已就绪占位”
            clearCurrent()
        }

        return currentItem
    }

    private fun setCurrent(item: RouteAttributionSummary, now: Long) {
        currentItem = item
        currentItemStartTimeMs = now
        currentItemPendingSnapshot = if (item.isPending) item else null
    }

    private fun clearCurrent() {
        currentItem = null
        currentItemStartTimeMs = 0L
        currentItemPendingSnapshot = null
    }

    private fun updateCurrentContent(latest: RouteAttributionSummary?, elapsed: Long) {
        if (latest == null) return
        val pendingSnapshot = currentItemPendingSnapshot
        if (pendingSnapshot != null && !latest.isPending && elapsed < pendingDebounceDurationMs) {
            currentItem = pendingSnapshot.copy(
                upstreamModelName = latest.upstreamModelName ?: pendingSnapshot.upstreamModelName,
                isUpstreamModelReported = latest.isUpstreamModelReported || pendingSnapshot.isUpstreamModelReported
            )
        } else {
            currentItem = latest
            if (!latest.isPending) {
                currentItemPendingSnapshot = null
            }
        }
    }

    private fun recordSeenId(id: String) {
        seenIds.add(id)
        if (seenIds.size > maxSeenHistory) {
            val oldest = seenIds.first()
            seenIds.remove(oldest)
        }
    }

    /**
     * 计算下一次调度信息轮换或退场需要延时等待的毫秒数。
     *
     * @return 延时毫秒数；若系统处于空闲待机或稳态驻留（无需基于时间自动轮转），返回 null 挂起协程。
     */
    fun nextTransitionDelayMs(now: Long, hasActiveSession: Boolean): Long? {
        val current = currentItem
        if (current == null) {
            return if (pendingQueue.isNotEmpty()) 0L else null
        }

        val elapsed = (now - currentItemStartTimeMs).coerceAtLeast(0L)
        if (pendingQueue.isNotEmpty()) {
            return (minDisplayDurationMs - elapsed).coerceAtLeast(0L)
        }

        val pendingSnapshot = currentItemPendingSnapshot
        if (pendingSnapshot != null && !current.isPending && elapsed < pendingDebounceDurationMs) {
            return (pendingDebounceDurationMs - elapsed).coerceAtLeast(0L)
        }

        if (hasActiveSession) {
            // 队列排空但仍有活跃会话：持续停留在最后一条活跃调度信息上，内容已随 state 实时更新，无需时间驱动轮换
            return null
        }

        // 队列排空且无活跃会话：保底满 minDisplayDurationMs 后退场
        if (elapsed < minDisplayDurationMs) {
            return (minDisplayDurationMs - elapsed).coerceAtLeast(0L)
        }

        return 0L
    }
}
