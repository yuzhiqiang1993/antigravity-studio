package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.animation.core.*
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import antigravity_studio.shared.generated.resources.*
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion
import org.jetbrains.compose.resources.painterResource

/**
 * 中间 Studio 本地调度中枢组件（高长型科技控制塔卡片：宽 184dp x 高 256dp）
 *
 * 核心设计：
 * 1. 【高长型科技外框】：优雅的 184dp x 256dp 比例，带有发光科技外边框与深邃背景；
 * 2. 【中央 Logo 醒目放大与声呐波纹】：白底应用图标，工作态产生双层声呐扩散雷达波；
 * 3. 【状态呼吸灯与网关胶囊】：居中显示呼吸绿点与网关地址标签，支持点击复制；
 * 4. 【紧凑 2x2 统计大盘】：并发通道、调度策略、今日调用、平均延迟，排版规整，色彩分明。
 */
@Composable
fun StudioGatewayHub(
    state: RouteTopologyState,
    isDark: Boolean,
    onHubPositioned: (LayoutCoordinates) -> Unit,
    onCenterIconPositioned: (LayoutCoordinates) -> Unit = {},
    onCopyAddress: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val motion = LocalStudioMotion.current
    val isWorking = state.activeSessions.isNotEmpty() || state.activeChannelsCount > 0

    // 工作态声呐雷达扩散双层波纹动画
    val infiniteTransition = rememberInfiniteTransition(label = "hubWorkingRippleClock")

    val rippleProgress1 by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = if (motion.repeat && isWorking) 2200 else 1, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Restart
        ),
        label = "rippleProgress1"
    )

    val rippleProgress2 by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(
                durationMillis = if (motion.repeat && isWorking) 2200 else 1,
                delayMillis = 1100,
                easing = FastOutSlowInEasing
            ),
            repeatMode = RepeatMode.Restart
        ),
        label = "rippleProgress2"
    )

    // 状态呼吸小点
    val dotAlpha by infiniteTransition.animateFloat(
        initialValue = 0.55f,
        targetValue = 1.0f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = if (motion.repeat) 1200 else 1, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "statusDotAlpha"
    )

    val cardBg = if (isDark) {
        Color(0xFF0D1527).copy(alpha = 0.94f)
    } else {
        Color(0xFFFFFFFF)
    }

    val borderColor = if (isDark) {
        if (isWorking) Color(0xFF38BDF8).copy(alpha = 0.70f) else Color(0xFF334155).copy(alpha = 0.85f)
    } else {
        if (isWorking) Color(0xFF0284C7).copy(alpha = 0.55f) else Color(0xFFCBD5E1)
    }

    val labelColor = if (isDark) Color(0xFF64748B) else Color(0xFF94A3B8)
    val valueColor = if (isDark) Color(0xFFF1F5F9) else Color(0xFF0F172A)
    val accentBlue = if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7)
    val accentGreen = if (isDark) Color(0xFF4ADE80) else Color(0xFF16A34A)
    val strategyName = remember(state.routingStrategyName) {
        formatStrategyName(state.routingStrategyName)
    }

    Surface(
        modifier = modifier
            .width(192.dp)
            .height(268.dp)
            .onGloballyPositioned { coordinates ->
                onHubPositioned(coordinates)
            }
            .shadow(
                elevation = if (isDark) 16.dp else 6.dp,
                shape = RoundedCornerShape(20.dp),
                spotColor = if (isWorking) Color(0xFF38BDF8).copy(alpha = 0.45f) else if (isDark) Color.Black.copy(alpha = 0.4f) else Color(0xFF0284C7).copy(alpha = 0.15f),
                ambientColor = if (isWorking) Color(0xFF0284C7).copy(alpha = 0.35f) else Color.Transparent
            ),
        shape = RoundedCornerShape(20.dp),
        color = cardBg,
        border = BorderStroke(width = 1.2.dp, color = borderColor)
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = 12.dp, vertical = 12.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.SpaceBetween
        ) {
            // 1. 顶部：白底 Logo + 工作态双层声波扩散（尺寸精致 46dp，释放下方看板空间）
            Box(
                modifier = Modifier.size(56.dp),
                contentAlignment = Alignment.Center
            ) {
                if (isWorking && motion.repeat) {
                    val scale1 = 1.0f + rippleProgress1 * 0.35f
                    val alpha1 = (1f - rippleProgress1) * 0.65f
                    Box(
                        modifier = Modifier
                            .size(46.dp)
                            .graphicsLayer {
                                scaleX = scale1
                                scaleY = scale1
                                alpha = alpha1
                            }
                            .clip(RoundedCornerShape(14.dp))
                            .background(
                                color = if (isDark) Color(0xFF38BDF8).copy(alpha = 0.25f) else Color(0xFF0284C7).copy(alpha = 0.15f),
                                shape = RoundedCornerShape(14.dp)
                            )
                    )

                    val scale2 = 1.0f + rippleProgress2 * 0.35f
                    val alpha2 = (1f - rippleProgress2) * 0.65f
                    Box(
                        modifier = Modifier
                            .size(46.dp)
                            .graphicsLayer {
                                scaleX = scale2
                                scaleY = scale2
                                alpha = alpha2
                            }
                            .clip(RoundedCornerShape(14.dp))
                            .background(
                                color = if (isDark) Color(0xFF38BDF8).copy(alpha = 0.25f) else Color(0xFF0284C7).copy(alpha = 0.15f),
                                shape = RoundedCornerShape(14.dp)
                            )
                    )
                }

                Surface(
                    modifier = Modifier
                        .size(46.dp)
                        .onGloballyPositioned { iconCoords ->
                            onCenterIconPositioned(iconCoords)
                        }
                        .shadow(
                            elevation = 8.dp,
                            shape = RoundedCornerShape(14.dp),
                            spotColor = if (isWorking) Color(0xFF38BDF8).copy(alpha = 0.5f) else Color.Black.copy(alpha = 0.15f)
                        ),
                    shape = RoundedCornerShape(14.dp),
                    color = Color.White,
                    border = BorderStroke(
                        width = 1.2.dp,
                        color = if (isWorking) Color(0xFF38BDF8) else Color(0xFFE2E8F0)
                    )
                ) {
                    Box(
                        modifier = Modifier.fillMaxSize(),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            painter = painterResource(Res.drawable.ic_logo_transparent),
                            contentDescription = "Studio 调度中枢",
                            tint = Color(0xFF0284C7),
                            modifier = Modifier.size(32.dp)
                        )
                    }
                }
            }

            // 2. 中部：状态绿点 + 标题 + 网关地址胶囊
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(5.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(6.dp)
                            .graphicsLayer { alpha = dotAlpha }
                            .background(Color(0xFF22C55E), CircleShape)
                    )
                    Text(
                        text = "Studio 调度中枢",
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.Bold,
                        color = valueColor,
                        maxLines = 1
                    )
                }

                Surface(
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .then(if (onCopyAddress != null) Modifier.clickable { onCopyAddress() } else Modifier),
                    shape = RoundedCornerShape(6.dp),
                    color = if (isDark) Color(0xFF080D1A) else Color(0xFFF1F5F9),
                    border = BorderStroke(
                        0.8.dp,
                        if (isDark) Color(0xFF1E293B) else Color(0xFFE2E8F0)
                    )
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 7.dp, vertical = 3.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        Text(
                            text = "127.0.0.1:${state.gatewayPort}",
                            fontSize = 10.sp,
                            fontFamily = FontFamily.Monospace,
                            fontWeight = FontWeight.Medium,
                            color = if (isDark) Color(0xFFCBD5E1) else Color(0xFF334155),
                            softWrap = false
                        )
                        val isRelayActive = !strategyName.contains("未启用")
                        Box(
                            modifier = Modifier
                                .background(
                                    if (isRelayActive) {
                                        if (isDark) Color(0xFF0369A1).copy(alpha = 0.35f) else Color(0xFFE0F2FE)
                                    } else {
                                        if (isDark) Color(0xFF334155).copy(alpha = 0.40f) else Color(0xFFF1F5F9)
                                    },
                                    RoundedCornerShape(3.dp)
                                )
                                .padding(horizontal = 4.dp, vertical = 1.dp)
                        ) {
                            Text(
                                text = if (isRelayActive) "智能" else "直连",
                                fontSize = 9.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = if (isRelayActive) {
                                    if (isDark) Color(0xFF7DD3FC) else Color(0xFF0369A1)
                                } else {
                                    if (isDark) Color(0xFF94A3B8) else Color(0xFF64748B)
                                },
                                softWrap = false
                            )
                        }
                    }
                }
            }

            // 细分割线
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(0.8.dp)
                    .background(
                        Brush.horizontalGradient(
                            listOf(
                                Color.Transparent,
                                if (isDark) Color(0xFF1E293B) else Color(0xFFE2E8F0),
                                Color.Transparent
                            )
                        )
                    )
            )

            // 3. 底部：2x2 指标看板（活跃会话、账号池策略、最近调用、平均耗时，全面放大一阶字号）
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                // 第一行：活跃会话 & 账号池策略
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(text = "活跃会话", fontSize = 11.sp, fontWeight = FontWeight.Medium, color = labelColor)
                        Spacer(modifier = Modifier.height(2.dp))
                        Row(verticalAlignment = Alignment.Bottom) {
                            val activeCount = state.activeSessions.size
                            Text(
                                text = "$activeCount",
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Bold,
                                color = if (activeCount > 0) accentBlue else valueColor
                            )
                            Spacer(modifier = Modifier.width(2.dp))
                            Text(
                                text = "个",
                                fontSize = 11.sp,
                                color = labelColor
                            )
                        }
                    }

                    Column(modifier = Modifier.weight(1f)) {
                        Text(text = "账号池策略", fontSize = 11.sp, fontWeight = FontWeight.Medium, color = labelColor)
                        Spacer(modifier = Modifier.height(2.dp))
                        Text(
                            text = strategyName,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = valueColor,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                // 第二行：最近调用 & 平均耗时
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(text = "最近调用", fontSize = 11.sp, fontWeight = FontWeight.Medium, color = labelColor)
                        Spacer(modifier = Modifier.height(2.dp))
                        Row(verticalAlignment = Alignment.Bottom) {
                            val formattedCount = remember(state.totalRequestsToday) {
                                String.format(java.util.Locale.US, "%,d", state.totalRequestsToday)
                            }
                            Text(
                                text = formattedCount,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Bold,
                                color = valueColor
                            )
                            Spacer(modifier = Modifier.width(2.dp))
                            Text(text = "次", fontSize = 11.sp, color = labelColor)
                        }
                    }

                    Column(modifier = Modifier.weight(1f)) {
                        Text(text = "平均耗时", fontSize = 11.sp, fontWeight = FontWeight.Medium, color = labelColor)
                        Spacer(modifier = Modifier.height(2.dp))
                        Row(verticalAlignment = Alignment.Bottom) {
                            val rawLatency = state.avgLatencyText.trim()
                            val (latVal, latUnit) = remember(rawLatency) {
                                when {
                                    rawLatency.endsWith("ms") -> rawLatency.removeSuffix("ms").trim() to "ms"
                                    rawLatency.endsWith("s") -> rawLatency.removeSuffix("s").trim() to "s"
                                    rawLatency.isNotBlank() -> rawLatency to "ms"
                                    else -> "142" to "ms"
                                }
                            }
                            Text(
                                text = latVal,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Bold,
                                color = accentGreen
                            )
                            Spacer(modifier = Modifier.width(2.dp))
                            Text(text = latUnit, fontSize = 11.sp, color = labelColor)
                        }
                    }
                }
            }
        }
    }
}

private fun formatStrategyName(rawName: String): String {
    val raw = rawName.uppercase()
    return when {
        raw.contains("未启用") || raw.contains("DISABLED") || raw.contains("OFF") || raw.contains("关闭") -> "未启用"
        raw.contains("FAILOVER") || raw.contains("接力") || raw.contains("智能") -> "智能接力"
        raw.contains("STICKY") || raw.contains("隔离") || raw.contains("会话") -> "会话隔离"
        raw.contains("ROUND") || raw.contains("均衡") || raw.contains("轮询") || raw.contains("SWRR") -> "负载均衡"
        else -> rawName.ifBlank { "智能接力" }.take(4)
    }
}
