package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.*
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import antigravity_studio.shared.generated.resources.*
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.HostCompactNodeState
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import org.jetbrains.compose.resources.painterResource

/**
 * 左侧宿主微卡列表（仅展示开启了代理的宿主，宽度 210dp，自适应垂直居中）
 * 1. 移除无用的端口号，文本更简洁醒目；
 * 2. 前置图标与底部四大宿主卡片完全一致（官方专用矢量图 + 品牌微色背景盒）；
 * 3. 宿主右边缘配备高科技发光同心锚点圆环。
 */
@Composable
fun HostCompactColumn(
    hosts: List<HostCompactNodeState>,
    isDark: Boolean,
    onAnchorPositioned: (index: Int, coordinates: LayoutCoordinates) -> Unit,
    modifier: Modifier = Modifier
) {
    Box(
        modifier = modifier.width(210.dp),
        contentAlignment = Alignment.Center
    ) {
        if (hosts.isEmpty()) {
            Surface(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(96.dp),
                shape = RoundedCornerShape(14.dp),
                color = if (isDark) Color(0xFF0F172A).copy(alpha = 0.40f) else Color(0xFFF8FAFC),
                border = BorderStroke(
                    1.dp,
                    if (isDark) Color(0xFF38BDF8).copy(alpha = 0.20f) else Color(0xFFE2E8F0)
                )
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(horizontal = 14.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Box(
                        modifier = Modifier
                            .size(36.dp)
                            .clip(CircleShape)
                            .background(
                                if (isDark) Color(0xFF38BDF8).copy(alpha = 0.12f)
                                else Color(0xFF0284C7).copy(alpha = 0.08f)
                            ),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Dns,
                            contentDescription = "未接入代理",
                            tint = if (isDark) Color(0xFF38BDF8).copy(alpha = 0.65f) else Color(0xFF0284C7).copy(alpha = 0.70f),
                            modifier = Modifier.size(18.dp)
                        )
                    }

                    Spacer(Modifier.width(10.dp))

                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.Center
                    ) {
                        Text(
                            text = "未接入代理宿主",
                            style = MaterialTheme.typography.bodyMedium.copy(
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.SemiBold
                            ),
                            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.85f),
                            maxLines = 1
                        )
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = "在下方卡片接入后展示",
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontSize = 10.5.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f)
                            ),
                            maxLines = 1
                        )
                    }
                }
            }
        } else {
            LazyColumn(
                modifier = Modifier
                    .fillMaxWidth()
                    .wrapContentHeight(),
                verticalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterVertically),
                horizontalAlignment = Alignment.CenterHorizontally
            ) {
                itemsIndexed(
                    items = hosts,
                    key = { _, host -> host.hostType.name },
                    contentType = { _, _ -> "host_card" }
                ) { index, host ->
                    Box(
                        modifier = animateTopologyCard(Modifier.fillMaxWidth())
                    ) {
                        HostCompactCard(
                            state = host,
                            isDark = isDark,
                            onAnchorPositioned = { coords -> onAnchorPositioned(index, coords) }
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun HostCompactCard(
    state: HostCompactNodeState,
    isDark: Boolean,
    onAnchorPositioned: (LayoutCoordinates) -> Unit,
    modifier: Modifier = Modifier
) {
    val isThinking = state.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING
    val isStreaming = state.isStreaming || state.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK
    val isCompleted = state.isDelivered || state.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED
    val isDispatching = state.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING
    val isWaitingModel = isThinking || isDispatching
    val isReplyReceived = isStreaming || isCompleted
    val hasActiveSession = isWaitingModel || isReplyReceived

    // 活跃等待处理状态下的柔和呼吸动效（1800ms 平缓长波）
    val infiniteTransition = rememberInfiniteTransition(label = "HostCardAnim")
    val breathProgress by if (isThinking) {
        infiniteTransition.animateFloat(
            initialValue = 0.15f,
            targetValue = 0.90f,
            animationSpec = infiniteRepeatable(
                animation = tween(1800, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "HostBreath"
        )
    } else {
        remember { mutableStateOf(0f) }
    }

    val themePrimary = MaterialTheme.colorScheme.primary

    val borderColor by animateColorAsState(
        targetValue = when {
            isReplyReceived -> if (isDark) Color(0xFF34D399).copy(alpha = 0.85f) else Color(0xFF059669).copy(alpha = 0.65f)
            isWaitingModel -> themePrimary.copy(alpha = if (isDark) 0.45f + 0.45f * breathProgress else 0.35f + 0.35f * breathProgress)
            else -> if (isDark) Color(0xFF334155).copy(alpha = 0.45f) else Color(0xFFE2E8F0)
        },
        animationSpec = tween(AppTokens.Motion.hover)
    )

    val cardBg = if (isDark) {
        when {
            isWaitingModel -> lerp(Color(0xFF0F172A), themePrimary.copy(alpha = 0.22f), breathProgress)
            isReplyReceived -> Color(0xFF062319).copy(alpha = 0.88f)
            else -> Color(0xFF0F172A).copy(alpha = 0.65f)
        }
    } else {
        when {
            isWaitingModel -> lerp(Color.White, themePrimary.copy(alpha = 0.12f), breathProgress)
            isReplyReceived -> Color(0xFFECFDF5)
            else -> Color.White
        }
    }

    // 图标与底色（与下方卡片保持 100% 一致）
    val (drawableRes, iconTint, iconBg) = remember(state.hostType, isDark) {
        when (state.hostType) {
            HostType.APP -> Triple(
                Res.drawable.ic_host_antigravity_app,
                Color(0xFF818CF8),
                Color(0xFF818CF8).copy(alpha = if (isDark) 0.18f else 0.10f)
            )
            HostType.CLI -> Triple(
                Res.drawable.ic_host_antigravity_cli,
                Color(0xFF34D399),
                Color(0xFF34D399).copy(alpha = if (isDark) 0.18f else 0.10f)
            )
            HostType.EXTENSION -> Triple(
                Res.drawable.ic_host_antigravity_extension,
                StudioThemeColors.HostExtension,
                StudioThemeColors.HostExtension.copy(alpha = if (isDark) 0.18f else 0.10f)
            )
            HostType.IDE -> Triple(
                Res.drawable.ic_host_antigravity_ide,
                Color(0xFF60A5FA),
                Color(0xFF60A5FA).copy(alpha = if (isDark) 0.18f else 0.10f)
            )
        }
    }


    val statusColor = when {
        isReplyReceived -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
        isWaitingModel -> themePrimary
        else -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.55f)
    }

    val statusText = when {
        isWaitingModel -> "等待模型处理"
        isReplyReceived -> "收到回复"
        else -> null // 静息态保持清爽无杂音
    }

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .height(52.dp),
        shape = RoundedCornerShape(12.dp),
        color = cardBg,
        border = BorderStroke(if (hasActiveSession) 1.2.dp else 1.dp, borderColor)
    ) {
        Row(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = 10.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            // 1. 品牌矢量图标容器（圆角方形，与下方卡片 100% 对齐）
            Box(
                modifier = Modifier
                    .size(30.dp)
                    .clip(RoundedCornerShape(8.dp))
                    .background(iconBg),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    painter = painterResource(drawableRes),
                    contentDescription = state.title,
                    tint = iconTint,
                    modifier = Modifier.size(19.dp)
                )
            }

            Spacer(Modifier.width(9.dp))

            // 2. 标题与状态（未活跃时单行纯净居中，活跃时展示极简状态）
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.Center
            ) {
                Text(
                    text = state.title,
                    style = MaterialTheme.typography.bodyMedium.copy(
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold
                    ),
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                if (statusText != null) {
                    Spacer(Modifier.height(1.5.dp))
                    Text(
                        text = statusText,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Medium,
                            color = statusColor
                        ),
                        maxLines = 1
                    )
                }
            }

            Spacer(Modifier.width(6.dp))

            // 3. 右边缘高科技同心发光圆环锚点 ◎（精准上报中心物理坐标）
            Box(
                modifier = Modifier
                    .size(14.dp)
                    .onGloballyPositioned { coordinates ->
                        onAnchorPositioned(coordinates)
                    },
                contentAlignment = Alignment.Center
            ) {
                // 外层细发光圆环
                Box(
                    modifier = Modifier
                        .size(13.dp)
                        .clip(CircleShape)
                        .border(
                            width = 1.3.dp,
                            color = if (hasActiveSession) statusColor.copy(alpha = 0.90f) else Color(0xFF334155).copy(alpha = 0.65f),
                            shape = CircleShape
                        )
                )
                // 内层实心点
                Box(
                    modifier = Modifier
                        .size(5.dp)
                        .clip(CircleShape)
                        .background(if (hasActiveSession) statusColor else Color(0xFF475569).copy(alpha = 0.85f))
                )
            }
        }
    }
}
