package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.animation.core.*
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import kotlinx.coroutines.launch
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
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.textColors
import org.jetbrains.compose.resources.painterResource
import androidx.compose.animation.animateColorAsState


import androidx.compose.foundation.Canvas
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import kotlin.math.cos
import kotlin.math.sin

/**
 * 中间 Studio 本地调度中枢组件（高长型科技控制塔卡片：宽 184dp x 高 256dp）
 *
 * 核心设计：
 * 1. 【高长型科技外框】：优雅的 184dp x 256dp 比例，带有发光科技外边框与深邃背景；
 * 2. 【无边框放大 Logo 与灵动动效】：品牌 Logo 放大透视，具备空闲态呼吸微光/轨道粒子、工作态高能声呐脉冲与双轨流光；
 * 3. 【极简网关胶囊】：居中显示网关地址标签，去除冗余标题与小胶囊，支持点击复制；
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
    val isWorking = state.activeChannelsCount > 0 ||
        state.activeSessions.any { it.isActivelyWorking && it.exitAlpha >= 1f }

    // 建议 3: 鼠标悬停微交互
    val hoverInteractionSource = remember { MutableInteractionSource() }
    val isHovered by hoverInteractionSource.collectIsHoveredAsState()
    val hoverScale by animateFloatAsState(
        targetValue = if (isHovered) 1.04f else 1.0f,
        animationSpec = spring(
            dampingRatio = Spring.DampingRatioMediumBouncy,
            stiffness = Spring.StiffnessLow
        ),
        label = "hubHoverScale"
    )

    // 建议 4: 数据激波（Blast Wave）- 当新请求穿梭中枢时瞬态扩散能量激波
    val blastProgress = remember { Animatable(0f) }
    val blastAlpha = remember { Animatable(0f) }

    LaunchedEffect(state.totalRequestsToday) {
        if (state.totalRequestsToday > 0 && motion.repeat) {
            blastProgress.snapTo(0f)
            blastAlpha.snapTo(0.65f)
            launch {
                blastProgress.animateTo(
                    targetValue = 1f,
                    animationSpec = tween(durationMillis = 650, easing = FastOutSlowInEasing)
                )
            }
            launch {
                blastAlpha.animateTo(
                    targetValue = 0f,
                    animationSpec = tween(durationMillis = 650, easing = LinearEasing)
                )
            }
        }
    }

    // 状态切换平滑交叉淡入淡出（400ms 丝滑过渡，避免突兀瞬变或 1ms 重绘 Bug）
    val workingAlpha by androidx.compose.animation.core.animateFloatAsState(
        targetValue = if (isWorking) 1f else 0f,
        animationSpec = tween(durationMillis = 400, easing = FastOutSlowInEasing),
        label = "hubWorkingAlpha"
    )
    val idleAlpha by androidx.compose.animation.core.animateFloatAsState(
        targetValue = if (isWorking) 0f else 1f,
        animationSpec = tween(durationMillis = 400, easing = FastOutSlowInEasing),
        label = "hubIdleAlpha"
    )


    val cardBg = if (isDark) {
        Color(0xFF0D1527).copy(alpha = 0.94f)
    } else {
        Color(0xFFFFFFFF)
    }

    val themePrimary = MaterialTheme.colorScheme.primary

    val borderColor = if (isDark) {
        if (isWorking) themePrimary.copy(alpha = 0.70f) else Color(0xFF334155).copy(alpha = 0.85f)
    } else {
        if (isWorking) themePrimary.copy(alpha = 0.55f) else Color(0xFFCBD5E1)
    }

    val s = LocalStrings.current
    val labelColor = MaterialTheme.textColors.secondary
    val valueColor = MaterialTheme.textColors.primary
    val unitColor = MaterialTheme.textColors.tertiary
    val accentActive = themePrimary
    val accentGreen = if (isDark) Color(0xFF4ADE80) else Color(0xFF16A34A)
    val strategyName = remember(state.routingStrategyName, s) {
        formatStrategyName(state.routingStrategyName, s)
    }


    val cardBorderColor = if (!state.isGatewayRunning) {
        if (isDark) Color(0xFF334155).copy(alpha = 0.5f) else Color(0xFFE2E8F0)
    } else {
        borderColor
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
                spotColor = if (!state.isGatewayRunning) (if (isDark) Color.Black.copy(alpha = 0.2f) else Color.Transparent)
                    else if (isWorking) themePrimary.copy(alpha = 0.45f)
                    else if (isDark) Color.Black.copy(alpha = 0.4f)
                    else themePrimary.copy(alpha = 0.15f),
                ambientColor = if (state.isGatewayRunning && isWorking) themePrimary.copy(alpha = 0.35f) else Color.Transparent
            ),
        shape = RoundedCornerShape(20.dp),
        color = cardBg,
        border = BorderStroke(width = 1.2.dp, color = cardBorderColor)
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = 12.dp, vertical = 12.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.SpaceBetween
            ) {
                val hubThemeColor = themePrimary

                // 1. 顶部：无边框放大 Logo + 灵动状态动效（附带鼠标悬停微交互与零重组空闲公转）
                HubCenterVisual(
                    hubThemeColor = themePrimary,
                    isDark = isDark,
                    workingAlpha = if (state.isGatewayRunning) workingAlpha else 0f,
                    idleAlpha = if (state.isGatewayRunning) idleAlpha else 0f,
                    hoverScale = hoverScale,
                    isHovered = isHovered,
                    blastProgress = blastProgress.asState(),
                    blastAlpha = blastAlpha.asState(),
                    contentDescription = s.topologyGatewayHubContentDesc,
                    hoverInteractionSource = hoverInteractionSource,
                    onCenterIconPositioned = onCenterIconPositioned
                )

                // 2. 中部：网关地址胶囊（集成状态呼吸小圆点 + 端口号 + 悬停 Tooltip）
                StudioTooltip(
                    text = if (state.isGatewayRunning) s.overviewGatewayRunningTooltip(state.gatewayPort) else s.overviewGatewayStoppedTooltip
                ) {
                    Surface(
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .then(if (onCopyAddress != null) Modifier.clickable { onCopyAddress() } else Modifier),
                        shape = RoundedCornerShape(6.dp),
                        color = if (isDark) {
                            if (!state.isGatewayRunning) Color(0xFF1E293B).copy(alpha = 0.5f)
                            else if (isWorking) themePrimary.copy(alpha = 0.12f)
                            else Color(0xFF080D1A)
                        } else {
                            if (!state.isGatewayRunning) Color(0xFFF1F5F9).copy(alpha = 0.8f)
                            else if (isWorking) themePrimary.copy(alpha = 0.08f)
                            else Color(0xFFF1F5F9)
                        },
                        border = BorderStroke(
                            0.8.dp,
                            if (isDark) {
                                if (!state.isGatewayRunning) Color(0xFF334155).copy(alpha = 0.5f)
                                else if (isWorking) themePrimary.copy(alpha = 0.35f)
                                else Color(0xFF1E293B)
                            } else {
                                if (!state.isGatewayRunning) Color(0xFFCBD5E1).copy(alpha = 0.6f)
                                else if (isWorking) themePrimary.copy(alpha = 0.25f)
                                else Color(0xFFE2E8F0)
                            }
                        )
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            GatewayStatusDot(
                                isRunning = state.isGatewayRunning,
                                isWorking = isWorking,
                                isDark = isDark
                            )

                            Text(
                                text = "127.0.0.1:${state.gatewayPort}",
                                fontSize = 11.sp,
                                fontFamily = FontFamily.Monospace,
                                fontWeight = FontWeight.SemiBold,
                                color = if (!state.isGatewayRunning) MaterialTheme.textColors.tertiary
                                    else if (isWorking) themePrimary
                                    else if (isDark) Color(0xFFE2E8F0)
                                    else Color(0xFF1E293B),
                                softWrap = false
                            )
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
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(text = s.topologyGatewayActiveSessions, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = labelColor)
                        Spacer(modifier = Modifier.height(2.dp))
                        Row(verticalAlignment = Alignment.Bottom) {
                            val activeCount = remember(state.activeSessions) {
                                state.activeSessions.map { it.sessionId }.distinct().size
                            }
                            Text(
                                text = "$activeCount",
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Bold,
                                color = if (activeCount > 0) accentActive else valueColor
                            )
                            if (s.topologyGatewayActiveUnit.isNotBlank()) {
                                Spacer(modifier = Modifier.width(2.dp))
                                Text(
                                    text = s.topologyGatewayActiveUnit,
                                    fontSize = 11.sp,
                                    color = unitColor
                                )
                            }
                        }
                    }

                    Column(modifier = Modifier.weight(1f)) {
                        Text(text = s.topologyGatewayPoolStrategy, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = labelColor)
                        Spacer(modifier = Modifier.height(2.dp))
                        Text(
                            text = strategyName,
                            fontSize = 14.sp,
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
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        StudioTooltip(
                            text = s.topologyGatewayRecentSampleTooltip
                        ) {
                            Column(modifier = Modifier.fillMaxWidth()) {
                                Text(text = s.topologyGatewayRecentRequests, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = labelColor)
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
                                    if (s.topologyGatewayRecentUnit.isNotBlank()) {
                                        Spacer(modifier = Modifier.width(2.dp))
                                        Text(text = s.topologyGatewayRecentUnit, fontSize = 11.sp, color = unitColor)
                                    }
                                }
                            }
                        }
                    }

                    Column(modifier = Modifier.weight(1f)) {
                        Text(text = s.topologyGatewayAvgLatency, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = labelColor)
                        Spacer(modifier = Modifier.height(2.dp))
                        Row(verticalAlignment = Alignment.Bottom) {
                            val rawLatency = state.avgLatencyText.trim()
                            val (latVal, latUnit) = remember(rawLatency) {
                                when {
                                    rawLatency.endsWith("ms") -> rawLatency.removeSuffix("ms").trim() to "ms"
                                    rawLatency.endsWith("s") -> rawLatency.removeSuffix("s").trim() to "s"
                                    rawLatency.isNotBlank() && rawLatency != "--" -> rawLatency to "ms"
                                    else -> "--" to "ms"
                                }
                            }
                            Text(
                                text = latVal,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Bold,
                                color = accentGreen
                            )
                            Spacer(modifier = Modifier.width(2.dp))
                            Text(text = latUnit, fontSize = 11.sp, color = unitColor)
                        }
                    }
                }
            }
        }
    }
}

private fun formatStrategyName(rawName: String, s: Strings): String {
    val raw = rawName.uppercase()
    return when {
        raw.contains("未启用") || raw.contains("DISABLED") || raw.contains("OFF") || raw.contains("关闭") -> s.accountsPoolDisabledStatus
        raw.contains("FAILOVER") || raw.contains("故障") -> s.accountsPoolStrategyRelay
        raw.contains("RESET") || raw.contains("重置") || raw.contains("EXPIRING") || raw.contains("临期") -> s.accountsPoolStrategyResetFirst
        raw.contains("STICKY") || raw.contains("粘性") || raw.contains("会话") -> s.accountsPoolStrategySticky
        raw.contains("ROUND") || raw.contains("均衡") || raw.contains("轮询") || raw.contains("分发") || raw.contains("SWRR") -> s.accountsPoolStrategyRoundRobin
        raw.contains("接力") -> s.accountsPoolStrategyRelay
        else -> if (rawName.isBlank()) s.accountsPoolStrategyRelay else rawName
    }
}

private data class HubTailSpec(val degOffset: Double, val alphaFactor: Float, val radiusDp: Float)

private val IDLE_TAIL_SPECS = arrayOf(
    HubTailSpec(-8.0, 0.45f, 1.4f),
    HubTailSpec(-16.0, 0.25f, 1.1f),
    HubTailSpec(-24.0, 0.10f, 0.8f)
)

private data class HubActiveAnimStates(
    val pulse1: State<Float>,
    val pulse2: State<Float>,
    val rotation: State<Float>,
    val resonance: State<Float>
)

private data class HubIdleAnimStates(
    val breath: State<Float>,
    val rotation: State<Float>
)

/**
 * 中枢顶部 Logo 与灵动科技光效核心组件
 * 采用推迟状态读取策略（DrawScope 与 graphicsLayer 阶段读取动画值），
 * 彻底消除动画高频推进引发的全局 Recomposition 开销。
 */
@Composable
private fun HubCenterVisual(
    hubThemeColor: Color,
    isDark: Boolean,
    workingAlpha: Float,
    idleAlpha: Float,
    hoverScale: Float,
    isHovered: Boolean,
    blastProgress: State<Float>,
    blastAlpha: State<Float>,
    contentDescription: String,
    hoverInteractionSource: MutableInteractionSource,
    onCenterIconPositioned: (LayoutCoordinates) -> Unit,
    modifier: Modifier = Modifier
) {
    val motion = LocalStudioMotion.current
    val orbitDashEffect = remember { PathEffect.dashPathEffect(floatArrayOf(4f, 8f)) }

    // 工作态时钟：仅在 motion.repeat 且 workingAlpha > 0.01f 时创建驱动
    val activeAnimStates = if (motion.repeat && workingAlpha > 0.01f) {
        val activeTransition = rememberInfiniteTransition(label = "hubActiveAnimationClock")
        val p1 = activeTransition.animateFloat(
            initialValue = 0f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 1800, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Restart
            ),
            label = "activePulse1"
        )
        val p2 = activeTransition.animateFloat(
            initialValue = 0f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(
                animation = tween(
                    durationMillis = 1800,
                    delayMillis = 900,
                    easing = FastOutSlowInEasing
                ),
                repeatMode = RepeatMode.Restart
            ),
            label = "activePulse2"
        )
        val rot = activeTransition.animateFloat(
            initialValue = 0f,
            targetValue = 360f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 2700, easing = LinearEasing),
                repeatMode = RepeatMode.Restart
            ),
            label = "activeRotation"
        )
        val res = activeTransition.animateFloat(
            initialValue = 1.0f,
            targetValue = 1.03f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 1200, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "activeResonance"
        )
        HubActiveAnimStates(p1, p2, rot, res)
    } else {
        HubActiveAnimStates(
            remember { mutableStateOf(0f) },
            remember { mutableStateOf(0f) },
            remember { mutableStateOf(0f) },
            remember { mutableStateOf(1.0f) }
        )
    }

    // 空闲态时钟：仅在 motion.repeat 且 idleAlpha > 0.01f 时创建驱动（恢复空闲待机公转微粒与呼吸微光）
    val idleAnimStates = if (motion.repeat && idleAlpha > 0.01f) {
        val idleTransition = rememberInfiniteTransition(label = "hubIdleAnimationClock")
        val breath = idleTransition.animateFloat(
            initialValue = 0f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 2100, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "idleBreath"
        )
        val rotation = idleTransition.animateFloat(
            initialValue = 0f,
            targetValue = 360f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 6000, easing = LinearEasing),
                repeatMode = RepeatMode.Restart
            ),
            label = "idleRotation"
        )
        HubIdleAnimStates(breath, rotation)
    } else {
        HubIdleAnimStates(
            remember { mutableStateOf(0f) },
            remember { mutableStateOf(0f) }
        )
    }

    Box(
        modifier = modifier
            .size(80.dp)
            .padding(top = 2.dp)
            .hoverable(hoverInteractionSource),
        contentAlignment = Alignment.Center
    ) {
        // 底层 Canvas：绘制状态光环与粒子能量场
        if (motion.repeat) {
            Canvas(modifier = Modifier.fillMaxSize()) {
                val center = Offset(size.width / 2f, size.height / 2f)

                // 1. 【工作状态】：高能雷达声波双层扩散 + 从容流转能量光弧（柔和扩散，拒绝高频眩晕）
                if (workingAlpha > 0.01f) {
                    val activePulse1 = activeAnimStates.pulse1.value
                    val activePulse2 = activeAnimStates.pulse2.value
                    val activeRotation = activeAnimStates.rotation.value

                    val pulseBaseRadius = 26.dp.toPx()
                    val pulseMaxSpread = 16.dp.toPx()

                    // 雷达波 1（舒缓向外延展）
                    val r1 = pulseBaseRadius + pulseMaxSpread * activePulse1
                    val a1 = (1f - activePulse1) * 0.35f * workingAlpha
                    drawCircle(
                        color = hubThemeColor.copy(alpha = a1),
                        radius = r1,
                        center = center,
                        style = Stroke(width = 1.2.dp.toPx())
                    )

                    // 雷达波 2
                    val r2 = pulseBaseRadius + pulseMaxSpread * activePulse2
                    val a2 = (1f - activePulse2) * 0.35f * workingAlpha
                    drawCircle(
                        color = hubThemeColor.copy(alpha = a2),
                        radius = r2,
                        center = center,
                        style = Stroke(width = 1.2.dp.toPx())
                    )

                    // 反应堆外层能量光弧（主弧 75 度，辅弧 30 度，从容平稳旋转）
                    rotate(activeRotation, pivot = center) {
                        val arcRadius = 35.dp.toPx()
                        val arcStroke = Stroke(
                            width = 1.8.dp.toPx(),
                            cap = StrokeCap.Round
                        )
                        drawArc(
                            color = hubThemeColor.copy(alpha = 0.80f * workingAlpha),
                            startAngle = 0f,
                            sweepAngle = 75f,
                            useCenter = false,
                            topLeft = Offset(center.x - arcRadius, center.y - arcRadius),
                            size = androidx.compose.ui.geometry.Size(arcRadius * 2, arcRadius * 2),
                            style = arcStroke
                        )
                        drawArc(
                            color = hubThemeColor.copy(alpha = 0.30f * workingAlpha),
                            startAngle = 180f,
                            sweepAngle = 30f,
                            useCenter = false,
                            topLeft = Offset(center.x - arcRadius, center.y - arcRadius),
                            size = androidx.compose.ui.geometry.Size(arcRadius * 2, arcRadius * 2),
                            style = arcStroke
                        )
                    }
                }

                // 2. 【空闲状态】：待机柔和光学径向羽化辉光 + 虚线轨道与彗星流光尾迹微粒
                if (idleAlpha > 0.01f) {
                    val idleBreath = idleAnimStates.breath.value
                    val idleRotation = idleAnimStates.rotation.value

                    // 光学径向羽化辉光
                    val haloRadius = (30.dp + 5.dp * idleBreath + if (isHovered) 4.dp else 0.dp).toPx()
                    val peakAlpha = (0.24f + 0.12f * idleBreath + if (isHovered) 0.08f else 0.0f) * idleAlpha
                    drawCircle(
                        brush = Brush.radialGradient(
                            colors = listOf(
                                hubThemeColor.copy(alpha = peakAlpha),
                                hubThemeColor.copy(alpha = peakAlpha * 0.40f),
                                Color.Transparent
                            ),
                            center = center,
                            radius = haloRadius
                        ),
                        radius = haloRadius,
                        center = center
                    )

                    // 极简虚线待机轨道
                    val orbitRadius = 35.dp.toPx()
                    drawCircle(
                        color = hubThemeColor.copy(alpha = (if (isDark) 0.18f else 0.12f) * idleAlpha),
                        radius = orbitRadius,
                        center = center,
                        style = Stroke(
                            width = 1.dp.toPx(),
                            pathEffect = orbitDashEffect
                        )
                    )

                    // 彗星流光尾迹 (静态常量配置迭代，零临时集合开销)
                    for (spec in IDLE_TAIL_SPECS) {
                        val tailRad = Math.toRadians(idleRotation.toDouble() + spec.degOffset)
                        val tx = center.x + orbitRadius * cos(tailRad).toFloat()
                        val ty = center.y + orbitRadius * sin(tailRad).toFloat()
                        drawCircle(
                            color = hubThemeColor.copy(alpha = spec.alphaFactor * idleAlpha),
                            radius = spec.radiusDp.dp.toPx(),
                            center = Offset(tx, ty)
                        )
                    }

                    // 主巡航微粒（粒子外圈柔光 + 实心能量核）
                    val rad = Math.toRadians(idleRotation.toDouble())
                    val px = center.x + orbitRadius * cos(rad).toFloat()
                    val py = center.y + orbitRadius * sin(rad).toFloat()
                    drawCircle(
                        color = hubThemeColor.copy(alpha = (0.35f + if (isHovered) 0.15f else 0f) * idleAlpha),
                        radius = (3.5.dp + if (isHovered) 1.dp else 0.dp).toPx(),
                        center = Offset(px, py)
                    )
                    drawCircle(
                        color = hubThemeColor.copy(alpha = 0.95f * idleAlpha),
                        radius = 1.8.dp.toPx(),
                        center = Offset(px, py)
                    )
                }

                // 3. 【数据激波 (Blast Wave)】：新请求通过中枢时的瞬态扩散能量激波环
                val currentBlastAlpha = blastAlpha.value
                if (currentBlastAlpha > 0.01f) {
                    val currentBlastProgress = blastProgress.value
                    val blastRadius = 24.dp.toPx() + 24.dp.toPx() * currentBlastProgress
                    drawCircle(
                        color = hubThemeColor.copy(alpha = currentBlastAlpha * (if (isDark) 0.85f else 0.65f)),
                        radius = blastRadius,
                        center = center,
                        style = Stroke(
                            width = (2.2.dp - 1.2.dp * currentBlastProgress).toPx()
                        )
                    )
                }
            }
        }

        // 上层：放大后的 Studio 品牌 Logo（支持悬停微弹动交互）
        Box(
            modifier = Modifier
                .size(54.dp)
                .onGloballyPositioned { iconCoords ->
                    onCenterIconPositioned(iconCoords)
                }
                .graphicsLayer {
                    val activeResonance = activeAnimStates.resonance.value
                    val targetScale = if (motion.repeat) {
                        (1.0f + (activeResonance - 1.0f) * workingAlpha) * hoverScale
                    } else {
                        hoverScale
                    }
                    scaleX = targetScale
                    scaleY = targetScale
                },
            contentAlignment = Alignment.Center
        ) {
            Icon(
                painter = painterResource(Res.drawable.ic_logo_transparent),
                contentDescription = contentDescription,
                tint = hubThemeColor,
                modifier = Modifier.size(52.dp)
            )
        }
    }
}

/**
 * 网关状态微光指示灯组件 (GatewayStatusDot):
 * - 在线状态 (isRunning == true): 呈现翠绿色，带有柔和扩散的呼吸光晕 (Glow Pulse)；
 *   当有活跃请求穿梭中枢时 (isWorking == true)，脉冲呼吸频率与振幅自适应加快；
 * - 离线状态 (isRunning == false): 呈现中性静止暗色点，无外晕。
 */
@Composable
private fun GatewayStatusDot(
    isRunning: Boolean,
    isWorking: Boolean,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    val motion = LocalStudioMotion.current
    val dotGreen = if (isDark) Color(0xFF4ADE80) else Color(0xFF16A34A)
    val dotGray = if (isDark) Color(0xFF64748B) else Color(0xFF94A3B8)
    val targetColor = if (isRunning) dotGreen else dotGray

    val animatedColor by animateColorAsState(
        targetValue = targetColor,
        animationSpec = tween(300),
        label = "gatewayDotColor"
    )

    val pulseTransition = rememberInfiniteTransition(label = "gatewayDotPulse")
    val pulseAlpha by if (isRunning && motion.repeat) {
        pulseTransition.animateFloat(
            initialValue = if (isWorking) 0.85f else 0.5f,
            targetValue = if (isWorking) 0.15f else 0.12f,
            animationSpec = infiniteRepeatable(
                animation = tween(if (isWorking) 600 else 1400, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "gatewayDotPulseAlpha"
        )
    } else {
        remember { mutableStateOf(0f) }
    }

    val pulseSpread by if (isRunning && motion.repeat) {
        pulseTransition.animateFloat(
            initialValue = 1f,
            targetValue = if (isWorking) 1.8f else 1.4f,
            animationSpec = infiniteRepeatable(
                animation = tween(if (isWorking) 600 else 1400, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "gatewayDotPulseSpread"
        )
    } else {
        remember { mutableStateOf(1f) }
    }

    Canvas(modifier = modifier.size(8.dp)) {
        val center = Offset(size.width / 2f, size.height / 2f)
        val coreRadius = 2.8.dp.toPx()

        if (isRunning && pulseAlpha > 0f) {
            drawCircle(
                color = animatedColor.copy(alpha = pulseAlpha),
                radius = coreRadius * pulseSpread,
                center = center
            )
        }
        drawCircle(
            color = animatedColor,
            radius = coreRadius,
            center = center
        )
    }
}

