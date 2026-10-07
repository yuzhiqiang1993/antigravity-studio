package com.yuzhiqiang.antigravity.ui.screens.overview.components

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.routing.RouteAttributionSummary
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import androidx.compose.material3.TooltipAnchorPosition
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors

import com.yuzhiqiang.antigravity.ui.theme.isDark
import kotlinx.coroutines.delay

/**
 * 拓扑大盘底沿调度信息情报栏（Card-style Ticker Bar）
 *
 * 采用双行/多行结构化自然排版：
 * 1. 首行：呼吸绿点 + 最新调度标签 + 客户端与策略背景上下文，靠右呈现精致遥测指标（耗时、Token、缓存）；
 * 2. 次行：完整、自然、连贯的选号因果结论（高亮展示目标账号与清零时间），彻底杜绝单行截断；
 * 3. 沉浸式平滑过渡动效（垂直轻微位移 + 渐隐渐现，5.5s 轮播，Hover 时暂停）。
 */
@Composable
fun TopologyTickerBar(
    state: RouteTopologyState,
    modifier: Modifier = Modifier
) {
    val s = LocalStrings.current
    val isDark = MaterialTheme.isDark

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val attributions = remember(state.recentAttributions, state.latestAttribution) {
        val list = state.recentAttributions.ifEmpty {
            listOfNotNull(state.latestAttribution)
        }
        list
    }

    var currentIndex by remember { mutableStateOf(0) }
    var lastLatestId by remember { mutableStateOf<String?>(null) }

    // 当有新请求到来时，第一时间平滑切换至最新条目
    val currentLatestId = attributions.firstOrNull()?.id
    LaunchedEffect(currentLatestId) {
        if (currentLatestId != null && currentLatestId != lastLatestId) {
            lastLatestId = currentLatestId
            currentIndex = 0
        }
    }

    // 自动轮播（若条目数 > 1，每 5.5 秒向上平滑翻转，鼠标悬停时暂停）
    LaunchedEffect(attributions.size, isHovered) {
        if (attributions.size > 1 && !isHovered) {
            while (true) {
                delay(5500L)
                currentIndex = (currentIndex + 1) % attributions.size
            }
        }
    }

    val safeIndex = if (attributions.isNotEmpty()) currentIndex.coerceIn(0, attributions.size - 1) else 0
    val activeItem = attributions.getOrNull(safeIndex)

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
                .padding(horizontal = 16.dp, vertical = 9.dp),
            contentAlignment = Alignment.CenterStart
        ) {
            if (activeItem != null) {
                AnimatedContent(
                    targetState = safeIndex,
                    transitionSpec = {
                        (slideInVertically(animationSpec = tween(320)) { height -> height / 2 } + fadeIn(tween(320))) togetherWith
                        (slideOutVertically(animationSpec = tween(320)) { height -> -height / 2 } + fadeOut(tween(320)))
                    },
                    contentAlignment = Alignment.CenterStart
                ) { idx ->
                    val current = attributions.getOrNull(idx) ?: activeItem
                    StudioTooltip(
                        text = current.singleLineHeadline,
                        positioning = TooltipAnchorPosition.Below
                    ) {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            // 第一行：状态指示 + 请求背景上下文 + 右侧性能遥测指标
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
                                    // 最新调度微标胶囊
                                    Surface(
                                        shape = RoundedCornerShape(4.dp),
                                        color = AppStatusColors.success.copy(alpha = if (isDark) 0.16f else 0.10f)
                                    ) {
                                        Row(
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(6.dp)
                                                    .background(AppStatusColors.success, CircleShape)
                                            )
                                            Text(
                                                text = s.topologyTickerLatestDispatch,
                                                fontSize = 11.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                color = AppStatusColors.success
                                            )
                                        }
                                    }

                                    // 会话背景：客户端与模型
                                    Text(
                                        text = s.topologyTickerSessionContext(current.clientSourceName, current.modelDisplayName),
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )

                                    // 策略标签
                                    Surface(
                                        shape = RoundedCornerShape(4.dp),
                                        color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.60f)
                                    ) {
                                        Text(
                                            text = current.strategyDisplayName,
                                            fontSize = 10.sp,
                                            fontWeight = FontWeight.Bold,
                                            color = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp),
                                            maxLines = 1
                                        )
                                    }
                                }

                                // 右侧紧凑性能指标（耗时、Token、缓存命中率）
                                if (current.telemetryMetricText.isNotBlank()) {
                                    Text(
                                        text = current.telemetryMetricText,
                                        fontSize = 11.sp,
                                        fontFamily = FontFamily.Monospace,
                                        fontWeight = FontWeight.Normal,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.82f),
                                        maxLines = 1
                                    )
                                }
                            }

                            // 第二行：核心因果动作（完整通顺、高对比度阅读，绝不截断）
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Text(
                                    text = current.actionDetailText.ifBlank { current.selectionReasonText },
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Normal,
                                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.92f),
                                    lineHeight = 18.sp,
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
                    Surface(
                        shape = RoundedCornerShape(4.dp),
                        color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.06f)
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(6.dp)
                                    .background(MaterialTheme.colorScheme.outline, CircleShape)
                            )
                            Text(
                                text = s.topologyTickerLatestDispatch,
                                fontSize = 11.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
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
