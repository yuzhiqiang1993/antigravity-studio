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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.routing.RouteAttributionSummary
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import androidx.compose.material3.TooltipAnchorPosition
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.isDark
import kotlinx.coroutines.delay

/**
 * 拓扑大盘底沿内嵌调度快报条（Single-line Ticker Bar）
 *
 * 具备以下特性：
 * 1. 左侧呼吸绿点 + “最新调度”微标；
 * 2. 中间单行文字直接、直白、完整展示最新调度原因与性能指标，支持 5.5 秒自动轮播，Hover 时自动暂停；
 * 3. 当有新请求到来时，第一时间切入最新请求；
 * 4. 移除多余的查看详情弹窗，一句话直观透明交代“谁调度至谁、因何调度、耗时几何”。
 */
@Composable
fun TopologyTickerBar(
    state: RouteTopologyState,
    modifier: Modifier = Modifier
) {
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

    // 当有新请求到来时，立刻跳到最新一条（索引 0）
    val currentLatestId = attributions.firstOrNull()?.id
    LaunchedEffect(currentLatestId) {
        if (currentLatestId != null && currentLatestId != lastLatestId) {
            lastLatestId = currentLatestId
            currentIndex = 0
        }
    }

    // 自动轮播（若条目数 > 1，每 5.5 秒向上翻转一条，鼠标悬停时暂停）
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
            .height(38.dp)
            .clip(RoundedCornerShape(bottomStart = 16.dp, bottomEnd = 16.dp))
            .hoverable(interactionSource),
        color = barBg
    ) {
        Row(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = 16.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            // 指示标 + 完整单行叙事文字
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .fillMaxHeight(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                // 微标胶囊
                Surface(
                    shape = RoundedCornerShape(4.dp),
                    color = if (activeItem != null) {
                        AppStatusColors.success.copy(alpha = if (isDark) 0.16f else 0.10f)
                    } else {
                        MaterialTheme.colorScheme.onSurface.copy(alpha = 0.06f)
                    }
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(6.dp)
                                .background(
                                    if (activeItem != null) AppStatusColors.success else MaterialTheme.colorScheme.outline,
                                    CircleShape
                                )
                        )
                        Text(
                            text = "最新调度",
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = if (activeItem != null) {
                                AppStatusColors.success
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            }
                        )
                    }
                }

                // 核心翻转内容（直接完整展示调度解释与耗时）
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                    contentAlignment = Alignment.CenterStart
                ) {
                    if (activeItem != null) {
                        AnimatedContent(
                            targetState = safeIndex,
                            transitionSpec = {
                                (slideInVertically(animationSpec = tween(380)) { height -> height } + fadeIn(tween(380))) togetherWith
                                (slideOutVertically(animationSpec = tween(380)) { height -> -height } + fadeOut(tween(380)))
                            },
                            contentAlignment = Alignment.CenterStart
                        ) { idx ->
                            val current = attributions.getOrNull(idx) ?: activeItem
                            StudioTooltip(
                                text = current.singleLineHeadline,
                                positioning = TooltipAnchorPosition.Below
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    modifier = Modifier.fillMaxWidth()
                                ) {
                                    // 1. 客户端与模型徽章
                                    Surface(
                                        shape = RoundedCornerShape(4.dp),
                                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.5f else 0.7f)
                                    ) {
                                        Text(
                                            text = "${current.clientSourceName} · ${current.modelDisplayName}",
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            maxLines = 1
                                        )
                                    }

                                    // 2. 策略微胶囊
                                    Surface(
                                        shape = RoundedCornerShape(4.dp),
                                        color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.6f)
                                    ) {
                                        Text(
                                            text = current.strategyDisplayName,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Bold,
                                            color = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            maxLines = 1
                                        )
                                    }

                                    // 3. 因果动作描述 (自适应挤压)
                                    Text(
                                        text = current.actionDetailText.ifBlank { current.selectionReasonText },
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = MaterialTheme.colorScheme.onSurface,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )

                                    // 4. 遥测指标 (靠后紧凑展示)
                                    if (current.telemetryMetricText.isNotBlank()) {
                                        Text(
                                            text = "· ${current.telemetryMetricText}",
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Normal,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f),
                                            maxLines = 1
                                        )
                                    }
                                }
                            }
                        }
                    } else {

                        Text(
                            text = if (state.isGatewayRunning) {
                                "调度服务就绪 · 等待 IDE 或插件发起模型请求..."
                            } else {
                                "调度网关未启动 · 点击上方启动服务"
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
