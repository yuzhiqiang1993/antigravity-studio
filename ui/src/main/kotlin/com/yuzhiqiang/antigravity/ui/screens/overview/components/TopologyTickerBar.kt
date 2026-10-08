package com.yuzhiqiang.antigravity.ui.screens.overview.components

import androidx.compose.animation.*
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.AltRoute
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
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
import com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import androidx.compose.material3.TooltipAnchorPosition
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark

/**
 * 拓扑大盘底沿调度信息情报栏（Card-style Ticker Bar）
 *
 * 采用双行/多行结构化自然排版：
 * 1. 首行：呼吸绿点 + 最新调度标签 + 策略标签聚合呈现，会话背景自适应缩略，靠右呈现等宽性能遥测指标；
 * 2. 次行：完整、自然、连贯的选号因果结论（字阶提升至 13sp，行高 20sp，舒适易读），彻底杜绝单行截断；
 * 3. 始终只展示当前最新一条调度信息；新条目到来时采用物理微位移与非对称平滑曲线切换，优雅无抖动。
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

    // 始终只展示最新一条调度信息，不轮播历史
    val activeItem = state.latestAttribution ?: state.recentAttributions.firstOrNull()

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
                    targetState = item,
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
                ) { current ->
                    StudioTooltip(
                        text = current.singleLineHeadline,
                        positioning = TooltipAnchorPosition.Below
                    ) {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            // 第一行：状态指示 + 策略标签 + 请求背景上下文 + 右侧性能遥测指标
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    modifier = Modifier.weight(1f, fill = false)
                                ) {
                                    // 1. 调度信息字段引导（呼应全景拓扑路由图标 + 纯文本标题，零多余外框，视觉纯净大方）
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.AutoMirrored.Outlined.AltRoute,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.primary,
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

                                    // 2. 策略标签胶囊 (行内唯一的精致 Chip，通透微底与细描边，突出策略属性)
                                    Surface(
                                        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                                        color = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.16f else 0.10f),
                                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.35f else 0.25f))
                                    ) {
                                        Text(
                                            text = current.strategyDisplayName,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            maxLines = 1,
                                            lineHeight = 16.sp
                                        )
                                    }

                                    // 3. 会话背景：客户端与模型 (提升至 12.sp，宿主与模型名高亮为主题色，加 weight 防挤压策略标签)
                                    val sessionContextText = s.topologyTickerSessionContext(current.clientSourceName, current.modelDisplayName)
                                    val primaryColor = MaterialTheme.colorScheme.primary
                                    val annotatedSessionContext = remember(sessionContextText, current.clientSourceName, current.modelDisplayName, primaryColor) {
                                        buildHighlightedText(
                                            fullText = sessionContextText,
                                            targets = listOf(current.clientSourceName, current.modelDisplayName),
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
                                }

                                // 右侧紧凑性能指标（耗时、Token、缓存命中率）
                                if (current.telemetryMetricText.isNotBlank()) {
                                    Text(
                                        text = current.telemetryMetricText,
                                        fontSize = 12.sp,
                                        fontFamily = FontFamily.Monospace,
                                        fontWeight = FontWeight.Normal,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f),
                                        maxLines = 1
                                    )
                                }
                            }

                            // 第二行：核心因果动作（叙事结论，账号高亮为主题色，字号提升至 13.sp，行高 20.sp）
                            val rawActionText = current.actionDetailText.ifBlank { current.selectionReasonText }
                            val primaryColor = MaterialTheme.colorScheme.primary
                            val annotatedActionText = remember(rawActionText, current.accountEmailOrProvider, primaryColor) {
                                buildHighlightedText(
                                    fullText = rawActionText,
                                    targets = listOf(current.accountEmailOrProvider),
                                    highlightColor = primaryColor
                                )
                            }

                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Text(
                                    text = annotatedActionText,
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.Normal,
                                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.92f),
                                    lineHeight = 20.sp,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis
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
