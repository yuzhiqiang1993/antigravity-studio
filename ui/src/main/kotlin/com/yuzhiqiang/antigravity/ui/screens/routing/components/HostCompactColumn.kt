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
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Brush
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
import com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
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
    onAnchorPositioned: (hostType: HostType, coordinates: LayoutCoordinates) -> Unit,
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
                    if (isDark) MaterialTheme.colorScheme.outline.copy(alpha = 0.50f) else Color(0xFFE2E8F0)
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
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold
                            ),
                            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.85f),
                            maxLines = 1
                        )
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = "在下方卡片接入后展示",
                            style = MaterialTheme.typography.labelSmall.copy(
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
                            onAnchorPositioned = { coords -> onAnchorPositioned(host.hostType, coords) }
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

    val motion = LocalStudioMotion.current

    // 活跃等待处理状态下的柔和呼吸动效（与 StudioAccountCard 激活账号方案对齐）
    val shouldBreathe = isWaitingModel && motion.repeat
    val breathingCycle = if (shouldBreathe) {
        val breathingTransition = rememberInfiniteTransition(label = "HostCardBreathing")
        breathingTransition.animateFloat(
            initialValue = 0.02f,
            targetValue = 0.055f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = AppTokens.Motion.cardBreathing, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "HostBreathingCycle"
        )
    } else {
        rememberUpdatedState(0.02f)
    }

    // 活跃状态变化控制透明度包络，循环值在绘制阶段读取
    val activeBreathingAlpha by animateFloatAsState(
        targetValue = if (shouldBreathe) 1f else 0f,
        animationSpec = tween(durationMillis = motion.duration(AppTokens.Motion.durationShort)),
        label = "activeBreathingAlpha"
    )

    val hostBrandColor = remember(state.hostType, isDark) {
        StudioThemeColors.hostBrandColor(state.hostType, isDark)
    }

    val topologyColors = remember(state.hostType, isDark) {
        StudioThemeColors.hostTopologyColors(state.hostType, isDark)
    }

    val borderColor by animateColorAsState(
        targetValue = when {
            isReplyReceived -> topologyColors.returnPipe.copy(alpha = if (isDark) 0.85f else 0.65f)
            isWaitingModel -> hostBrandColor.copy(alpha = if (isDark) 0.75f else 0.60f)
            else -> StudioGlassTokens.cleanBorderColor(isDark, false)
        },
        animationSpec = tween(AppTokens.Motion.hover)
    )

    // 底色与全局卡片规范严格保持一致（浅色清透白底，深色面板深灰），杜绝大面积纯色染色
    val cardBg = if (isDark) {
        Color(0xFF0F172A).copy(alpha = 0.65f)
    } else {
        Color.White
    }

    // 图标与底色（与各宿主专属品牌色对齐）
    val (drawableRes, iconTint, iconBg) = remember(state.hostType, isDark, hostBrandColor) {
        val drawable = when (state.hostType) {
            HostType.APP -> Res.drawable.ic_host_antigravity_app
            HostType.CLI -> Res.drawable.ic_host_antigravity_cli
            HostType.EXTENSION -> Res.drawable.ic_host_antigravity_extension
            HostType.IDE -> Res.drawable.ic_host_antigravity_ide
        }
        Triple(
            drawable,
            hostBrandColor,
            hostBrandColor.copy(alpha = if (isDark) 0.18f else 0.10f)
        )
    }

    val statusColor = when {
        isReplyReceived -> topologyColors.returnPipe
        isWaitingModel -> hostBrandColor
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
        Box(
            modifier = Modifier
                .fillMaxSize()
                .drawBehind {
                    val alpha = activeBreathingAlpha * breathingCycle.value
                    if (alpha > 0.001f) {
                        drawRect(
                            brush = Brush.verticalGradient(
                                colors = listOf(
                                    hostBrandColor.copy(alpha = alpha * 1.25f),
                                    hostBrandColor.copy(alpha = alpha * 0.40f),
                                    Color.Transparent
                                ),
                                startY = 0f,
                                endY = size.height * 0.85f
                            )
                        )
                    } else if (isReplyReceived) {
                        drawRect(
                            brush = Brush.verticalGradient(
                                colors = listOf(
                                    topologyColors.returnPipe.copy(alpha = if (isDark) 0.08f else 0.05f),
                                    topologyColors.returnPipe.copy(alpha = if (isDark) 0.02f else 0.01f),
                                    Color.Transparent
                                ),
                                startY = 0f,
                                endY = size.height * 0.85f
                            )
                        )
                    }
                }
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
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = statusText,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontWeight = FontWeight.Medium,
                                color = statusColor
                            ),
                            maxLines = 1
                        )
                    }
                }
            }

            // 3. 右边缘无形物理锚点：精准贴齐卡片最右侧边框外沿（CenterEnd），0 像素内嵌
            Box(
                modifier = Modifier
                    .align(Alignment.CenterEnd)
                    .size(1.dp)
                    .onGloballyPositioned { coordinates ->
                        onAnchorPositioned(coordinates)
                    }
            )
        }
    }
}
