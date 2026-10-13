package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase
import com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import kotlin.math.min

/**
 * 科技感全链路定向流转拓扑画布（单会话单光缆 · 色彩流向生命周期演变）
 *
 * 核心哲学：
 * 1. 【一个会话严格一条专属物理光缆（严格 1:1 映射）】：
 *    - 每一个会话连接一条端到端极致平顺的 S 阶贝塞尔光缆；
 *    - 消除双轨分叉占用，画布极致通透优雅；
 * 2. 【请求按宿主着色，回复统一翡翠绿】：
 *    - 请求光球由左向右运行，回复光球由右向左运行，各自持有独立时钟；
 *    - 模型思考期：去程光球抵达模型端点，端点柔和聚能呼吸静待吐字；
 *    - 会话退场时保留在途光球及对应光缆，直到最后一个光球抵达；
 * 3. 【多会话独立物理引出与接入】：
 *    - 同一宿主的并发会话端点错开引出；同一目标卡片的并发会话端点错开接入；
 *    - 每个请求和响应光球独立飞行，阶段切换不清除在途光球；
 * 4. 【精准宿主待机虚线】：仅对无活跃会话的宿主常驻微光虚线；一旦该宿主有活跃会话，仅该宿主虚线隐藏，其余宿主虚线继续保留。
 */
@Composable
fun TopologyCanvas(
    hostAnchors: List<Offset>,
    sessionHostAnchors: List<Offset>,
    hubLeftAnchors: List<Offset>,
    sessionHubLeftAnchors: List<Offset>,
    hubRightAnchors: List<Offset>,
    sessionAnchors: List<Offset>,
    sessions: List<ActiveSessionNodeState>,
    idleSessionAnchor: Offset?,
    isDark: Boolean,
    modifier: Modifier = Modifier,
    activeHostIndices: Set<Int> = emptySet(),
    hostTypes: List<HostType> = emptyList(),
    themePrimary: Color = MaterialTheme.colorScheme.primary
) {
    val motion = LocalStudioMotion.current

    // 条件驱动时钟：当且仅当存在活跃/退场会话或 1500ms 粒子退场锁存激活时推进时钟；空闲待机 0 FPS
    var currentWallClockMs by remember { mutableStateOf(System.currentTimeMillis()) }
    var isClockActive by remember { mutableStateOf(false) }

    val hasInFlightRequests = sessions.isNotEmpty()

    LaunchedEffect(motion.repeat, hasInFlightRequests) {
        if (!motion.repeat) {
            isClockActive = false
            return@LaunchedEffect
        }
        if (hasInFlightRequests) {
            isClockActive = true
            currentWallClockMs = System.currentTimeMillis()
            while (true) {
                withFrameMillis {
                    currentWallClockMs = System.currentTimeMillis()
                }
            }
        } else if (isClockActive) {
            // 退场锁存期：会话结束或移除后保持 1500ms 推进，确保 1200ms 回传流星完整抵达入库并淡出
            val latchUntilMs = System.currentTimeMillis() + 1500L
            while (System.currentTimeMillis() < latchUntilMs) {
                withFrameMillis {
                    currentWallClockMs = System.currentTimeMillis()
                }
            }
            isClockActive = false
        }
    }

    val flightPackets = remember { TopologyFlightPackets() }
    val pathMeasure = remember { PathMeasure() }
    val pathDash = remember { Path() }
    val pathThrough = remember { Path() }
    val dashIntervals = remember { floatArrayOf(0f, 0f) }

    // 色彩规范：底层待机虚线高对比度调优（跟随当前选中的主题色）
    val themePrimary = MaterialTheme.colorScheme.primary
    val passiveDashColor = themePrimary.copy(alpha = if (isDark) 0.48f else 0.52f)

    Canvas(modifier = modifier.fillMaxSize()) {
        // 始终在 DrawScope 首行读取 currentWallClockMs 与 isClockActive，确保 SnapshotObserver 永不丢失帧订阅
        val clockMs = currentWallClockMs
        val active = motion.repeat && (hasInFlightRequests || isClockActive)
        val nowMs = if (active) {
            clockMs.coerceAtLeast(System.currentTimeMillis())
        } else {
            System.currentTimeMillis()
        }
        val packets = flightPackets.update(
            sessions, sessionHostAnchors, sessionAnchors,
            nowMs, motion.repeat
        )
        val cableTracks = topologyCableTracks(sessions, sessionHostAnchors, sessionAnchors, packets)
        val dashCyclePx = 9.dp.toPx()
        val dashPhase = if (active) ((nowMs * 0.016f) % dashCyclePx) else 0f
        dashIntervals[0] = 5.dp.toPx()
        dashIntervals[1] = 4.dp.toPx()
        val dashEffect = PathEffect.dashPathEffect(dashIntervals, -dashPhase)

        val hostCount = min(hostAnchors.size, hubLeftAnchors.size)

        // ========================================================
        // 1. 底层待机占位虚线（按宿主独立判定：仅对无活跃会话的宿主常驻保留；有活跃会话的宿主精准隐藏）
        // ========================================================
        for (i in 0 until hostCount) {
            // 当该宿主当前存在活跃会话时，精准隐藏该宿主的占位虚线；其他无活跃会话的宿主继续展示虚线！
            if (i in activeHostIndices || cableTracks.any { it.sourceHost == hostTypes.getOrNull(i) }) continue

            val p0 = hostAnchors[i]
            val p1 = hubLeftAnchors[i]
            if (p0 == Offset.Zero || p1 == Offset.Zero || p0.x >= p1.x) continue

            pathDash.reset()
            pathDash.moveTo(p0.x, p0.y)
            val dx = (p1.x - p0.x) * 0.48f
            pathDash.cubicTo(p0.x + dx, p0.y, p1.x - dx, p1.y, p1.x, p1.y)

            val hostType = hostTypes.getOrNull(i)
            val currentDashColor = if (hostType != null) {
                StudioThemeColors.hostTopologyColors(hostType, isDark).passiveDash
            } else {
                passiveDashColor
            }

            drawPath(
                path = pathDash,
                color = currentDashColor,
                style = Stroke(
                    width = 1.5.dp.toPx(),
                    cap = StrokeCap.Round,
                    pathEffect = dashEffect
                )
            )
        }

        // 2. 右侧静息待机虚线（中枢中心图标 -> 待命卡片，仅在全场无任何活跃会话时展示）
        if (cableTracks.isEmpty() && idleSessionAnchor != null && idleSessionAnchor != Offset.Zero && hubRightAnchors.isNotEmpty()) {
            val p0 = hubRightAnchors.first()
            val p1 = idleSessionAnchor
            if (p0.x < p1.x) {
                pathDash.reset()
                pathDash.moveTo(p0.x, p0.y)
                val dx = (p1.x - p0.x) * 0.48f
                pathDash.cubicTo(p0.x + dx, p0.y, p1.x - dx, p1.y, p1.x, p1.y)

                drawPath(
                    path = pathDash,
                    color = passiveDashColor,
                    style = Stroke(
                        width = 1.5.dp.toPx(),
                        cap = StrokeCap.Round,
                        pathEffect = dashEffect
                    )
                )
            }
        }

        // ========================================================
        // 3. 多会话端到端完整贯通光缆（宿主 -> 穿透中枢 -> 目标节点，绝不断裂）
        // ========================================================
        for (session in cableTracks) {
            val alpha = session.exitAlpha
            if (alpha <= 0.02f) continue

            val hp0 = session.from
            val sp1 = session.to

            val hasValidTrack = hp0 != Offset.Zero && sp1 != Offset.Zero && hp0.x < sp1.x
            if (!hasValidTrack) continue

            // 获取该会话源宿主专属拓扑色彩规范（发流穿透、思考聚能、响应回传）
            val hostColors = StudioThemeColors.hostTopologyColors(session.sourceHost, isDark)

            // 1. 构建端到端纯粹 S 阶贝塞尔光缆（宿主专属点直接连到目标卡片专属点，浑然天成连贯贯通）
            pathThrough.reset()
            pathThrough.moveTo(hp0.x, hp0.y)
            val dx = (sp1.x - hp0.x) * 0.5f
            pathThrough.cubicTo(hp0.x + dx, hp0.y, sp1.x - dx, sp1.y, sp1.x, sp1.y)

            pathMeasure.setPath(pathThrough, false)
            val totalLen = pathMeasure.length
            if (totalLen <= 0f) continue

            // 2. 状态与时钟判定
            val isResponsePhase = session.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK ||
                    session.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED

            val isForwardFlying = packets.any { it.requestId == session.requestId && it.isForward }

            val isStreamingBack = session.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK
            val isThinking = session.phase.isInFlight && !isForwardFlying && !isResponsePhase

            // 3. 动态光缆颜色与微柔光
            val thinkingSin = if (isThinking) {
                val t = ((nowMs % 3600L).toFloat() / 3600L)
                kotlin.math.sin(t * 2f * Math.PI.toFloat())
            } else 0f

            val returnSin = if (isStreamingBack) {
                val t = ((nowMs % 2600L).toFloat() / 2600L)
                kotlin.math.sin(t * 2f * Math.PI.toFloat())
            } else 0f

            val thinkingAlpha = if (isDark) (0.68f + 0.10f * thinkingSin) else (0.62f + 0.08f * thinkingSin)
            val thinkingGlowAlpha = if (isDark) (0.16f + 0.04f * thinkingSin) else 0.08f

            val pipeColor = when {
                !session.phase.isInFlight && !isResponsePhase -> Color.Gray.copy(alpha = 0.45f)
                isForwardFlying -> hostColors.forwardPipe.copy(alpha = if (isDark) 0.85f else 0.75f)
                isThinking -> hostColors.thinking.copy(alpha = thinkingAlpha)
                isStreamingBack -> {
                    val pulseAlpha = if (isDark) (0.85f + 0.10f * returnSin) else (0.75f + 0.08f * returnSin)
                    hostColors.returnPipe.copy(alpha = pulseAlpha)
                }
                else -> hostColors.returnPipe.copy(alpha = if (isDark) 0.65f else 0.55f)
            }

            val glowColor = when {
                !session.phase.isInFlight && !isResponsePhase -> Color.Transparent
                isForwardFlying -> hostColors.forwardGlow.copy(alpha = hostColors.forwardGlow.alpha * (if (isDark) 0.45f else 0.32f))
                isThinking -> hostColors.thinking.copy(alpha = thinkingGlowAlpha)
                isStreamingBack -> hostColors.returnGlow.copy(alpha = hostColors.returnGlow.alpha * (if (isDark) 0.55f else 0.40f))
                else -> hostColors.returnGlow.copy(alpha = hostColors.returnGlow.alpha * (if (isDark) 0.35f else 0.25f))
            }

            // 绘制整条精致光缆（纤细主管道 + 收敛微柔光，浅色背景下绝不繁杂厚重）
            val mainStrokeWidth = if (isStreamingBack) 1.8.dp.toPx() else 1.6.dp.toPx()
            val glowWidth = if (isDark) 3.6.dp.toPx() else 2.8.dp.toPx()
            val coreAlpha = if (isDark && isStreamingBack) (0.30f * alpha) else 0f

            drawPath(path = pathThrough, color = glowColor.copy(alpha = glowColor.alpha * alpha), style = Stroke(width = glowWidth, cap = StrokeCap.Round))
            drawPath(path = pathThrough, color = pipeColor.copy(alpha = pipeColor.alpha * alpha), style = Stroke(width = mainStrokeWidth, cap = StrokeCap.Round))
            if (coreAlpha > 0f) {
                drawPath(path = pathThrough, color = Color.White.copy(alpha = coreAlpha), style = Stroke(width = 0.6.dp.toPx(), cap = StrokeCap.Round))
            }

            if (!motion.repeat) continue

            // B. 模型思考期（去程球已入轨模型，接入端点柔和聚能呼吸）
            if (isThinking) {
                val pulseT = ((nowMs % 2400L).toFloat() / 2400L)
                val pulseAlpha = (0.25f + 0.60f * kotlin.math.sin(pulseT * 2f * Math.PI.toFloat())).coerceIn(0.1f, 0.85f)
                val waveRadius = 4.dp.toPx() + 5.dp.toPx() * pulseT
                val haloColor = hostColors.thinking

                drawCircle(
                    color = haloColor.copy(alpha = (1f - pulseT) * 0.35f * alpha),
                    radius = waveRadius,
                    center = sp1,
                    style = Stroke(width = 1.2.dp.toPx())
                )
                drawCircle(
                    color = haloColor.copy(alpha = pulseAlpha * alpha * (if (isDark) 1.0f else 0.85f)),
                    radius = 4.5.dp.toPx(),
                    center = sp1
                )
            }
        }

        for (packet in packets) {
            pathThrough.reset()
            pathThrough.moveTo(packet.from.x, packet.from.y)
            val dx = (packet.to.x - packet.from.x) * 0.5f
            pathThrough.cubicTo(
                packet.from.x + dx, packet.from.y,
                packet.to.x - dx, packet.to.y, packet.to.x, packet.to.y
            )
            pathMeasure.setPath(pathThrough, false)
            val progress = packet.progress(nowMs)
            val edgeFade = when {
                progress < 0.04f -> progress / 0.04f
                progress > 0.96f -> (1f - progress) / 0.04f
                else -> 1f
            }
            val color = packet.ballColor(isDark)
            drawCometPacket(
                pathMeasure = pathMeasure,
                distance = (if (packet.isForward) progress else 1f - progress) * pathMeasure.length,
                color = color.copy(alpha = color.alpha * edgeFade),
                isForward = packet.isForward,
                isDark = isDark
            )
        }
    }
}

private data class CometTailSpec(val offsetDp: Float, val radiusDp: Float, val alphaRatio: Float)

private val COMET_TAIL_SPECS = arrayOf(
    CometTailSpec(5.0f, 2.8f, 0.60f),
    CometTailSpec(11.0f, 2.3f, 0.46f),
    CometTailSpec(18.0f, 1.9f, 0.34f),
    CometTailSpec(26.0f, 1.5f, 0.24f),
    CometTailSpec(35.0f, 1.1f, 0.15f),
    CometTailSpec(45.0f, 0.7f, 0.08f)
)

/**
 * 绘制高亮流星光脉冲粒子（严密遵循流向：顺流向左拖尾、逆流向右拖尾，无端点死点堆叠）
 */
private fun DrawScope.drawCometPacket(
    pathMeasure: PathMeasure,
    distance: Float,
    color: Color,
    isForward: Boolean,
    isDark: Boolean
) {
    val totalLen = pathMeasure.length
    if (totalLen <= 0f) return

    val clampedDist = distance.coerceIn(0f, totalLen)
    val headPos = pathMeasure.getPosition(clampedDist)

    // 严谨计算沿切线反向拖尾的微光粒子（静态规格迭代，零内存抖动与零临时集合分配）
    for (spec in COMET_TAIL_SPECS) {
        val offset = spec.offsetDp.dp.toPx()
        val tailDist = if (isForward) clampedDist - offset else clampedDist + offset
        if (tailDist in 0f..totalLen) {
            val tailPos = pathMeasure.getPosition(tailDist)
            drawCircle(
                color = color.copy(alpha = color.alpha * spec.alphaRatio),
                radius = spec.radiusDp.dp.toPx(),
                center = tailPos
            )
        }
    }

    // 核心外圈主色晕轮
    drawCircle(
        color = color.copy(alpha = color.alpha * (if (isDark) 0.85f else 0.95f)),
        radius = 3.8.dp.toPx(),
        center = headPos
    )

    if (isDark) {
        drawCircle(
            color = color.copy(alpha = color.alpha * 0.95f),
            radius = 1.8.dp.toPx(),
            center = headPos
        )
    } else {
        drawCircle(
            color = color.copy(alpha = color.alpha * 0.60f),
            radius = 1.1.dp.toPx(),
            center = headPos
        )
    }
}
