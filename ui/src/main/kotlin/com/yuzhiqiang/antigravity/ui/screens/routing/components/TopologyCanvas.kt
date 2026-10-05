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
import com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import kotlin.math.max
import kotlin.math.min

private const val FORWARD_DURATION_MS = 2200L
private const val RETURN_DURATION_MS = 2400L

/**
 * 科技感全链路定向流转拓扑画布（单会话单光缆 · 色彩流向生命周期演变）
 *
 * 核心哲学：
 * 1. 【一个会话严格一条专属物理光缆（严格 1:1 映射）】：
 *    - 每一个会话连接一条端到端极致平顺的 S 阶贝塞尔光缆；
 *    - 消除双轨分叉占用，画布极致通透优雅；
 * 2. 【去时天蓝发流，回时翡翠响应（同线因果色彩演变）】：
 *    - 请求发流期：光缆亮起科技天蓝，天蓝光脉冲由左向右顺流而下（2200ms 完整贯通，绝不半途蒸发）；
 *    - 模型思考期：去程光球抵达模型端点，端点柔和聚能呼吸静待吐字；
 *    - 响应交付期：同一根光缆演变为高亮翡翠绿，翡翠绿光脉冲由右向左逆流回传交付宿主（2400ms 严格匀速，连贯完整）；
 * 3. 【多会话独立物理引出与接入】：
 *    - 同一宿主的并发会话端点错开引出；同一目标卡片的并发会话端点错开接入；
 *    - 各会话独立时钟驱动，互不干扰；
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
    activeHostIndices: Set<Int> = emptySet(),
    hostTypes: List<HostType> = emptyList(),
    themePrimary: Color = MaterialTheme.colorScheme.primary,
    modifier: Modifier = Modifier
) {
    val motion = LocalStudioMotion.current

    // 高精度 60FPS/120FPS 独立时钟驱动
    var currentWallClockMs by remember { mutableStateOf(System.currentTimeMillis()) }
    if (motion.repeat) {
        LaunchedEffect(Unit) {
            while (true) {
                withFrameMillis {
                    currentWallClockMs = System.currentTimeMillis()
                }
            }
        }
    }

    // 独立维护每个会话的回程起始时间与完成周期边界，杜绝状态切换时的突变或重叠出球
    val returnStartMap = remember { mutableMapOf<String, Long>() }
    val finalCycleMap = remember { mutableMapOf<String, Long>() }

    // 周期性清理已彻底退场的会话状态
    val activeSessionIds = remember(sessions) { sessions.map { it.sessionId }.toSet() }
    returnStartMap.keys.retainAll(activeSessionIds)
    finalCycleMap.keys.retainAll(activeSessionIds)

    // 色彩规范：底层待机虚线高对比度调优（加深颜色与不透明度，清晰可辨）
    val passiveDashColor = if (isDark) Color(0xFF38BDF8).copy(alpha = 0.48f) else Color(0xFF0284C7).copy(alpha = 0.52f)

    Canvas(modifier = modifier.fillMaxSize()) {
        val pathMeasure = PathMeasure()
        val pathDash = Path()
        val pathThrough = Path()
        val dashCyclePx = 9.dp.toPx()
        val dashPhase = if (motion.repeat) ((currentWallClockMs * 0.016f) % dashCyclePx) else 0f
        val dashEffect = PathEffect.dashPathEffect(floatArrayOf(5.dp.toPx(), 4.dp.toPx()), -dashPhase)

        val hostCount = min(hostAnchors.size, hubLeftAnchors.size)
        val sessionCount = minOf(
            sessions.size,
            sessionHostAnchors.size,
            sessionAnchors.size
        )

        // ========================================================
        // 1. 底层待机占位虚线（按宿主独立判定：仅对无活跃会话的宿主常驻保留；有活跃会话的宿主精准隐藏）
        // ========================================================
        for (i in 0 until hostCount) {
            // 当该宿主当前存在活跃会话时，精准隐藏该宿主的占位虚线；其他无活跃会话的宿主继续展示虚线！
            if (i in activeHostIndices) continue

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
        if (sessionCount == 0 && idleSessionAnchor != null && idleSessionAnchor != Offset.Zero && hubRightAnchors.isNotEmpty()) {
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
        for (sIdx in 0 until sessionCount) {
            val session = sessions[sIdx]
            val alpha = session.exitAlpha
            if (alpha <= 0.02f) continue

            val hp0 = sessionHostAnchors[sIdx]      // 宿主侧专属引出端点
            val sp1 = sessionAnchors[sIdx]          // 目标卡片专属接入点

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
            val forwardElapsed = (currentWallClockMs - session.startedAtMs).coerceAtLeast(0L)

            val isResponsePhase = session.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK ||
                    session.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED ||
                    session.isCompleted

            // 当进入响应回传阶段时，去程飞行立即结束，严禁同一条光缆上同时出现去程球与回程球！
            val isForwardFlying = !isResponsePhase && (forwardElapsed in 0L..FORWARD_DURATION_MS)

            if (session.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING) {
                // 新发流轮次：重置该会话的回程时间基准与完结标记
                returnStartMap.remove(session.sessionId)
                finalCycleMap.remove(session.sessionId)
            }

            // 注册回程起始基准时间戳（必须在去程球到达右端之后才可出发，因果严密）
            if (isResponsePhase && !returnStartMap.containsKey(session.sessionId)) {
                val earliestReturnStart = session.startedAtMs + FORWARD_DURATION_MS
                returnStartMap[session.sessionId] = max(currentWallClockMs, earliestReturnStart)
            }

            // 记录完成阶段对应的最终周期索引（杜绝重复产球）
            if ((session.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED || session.isCompleted) &&
                !finalCycleMap.containsKey(session.sessionId)
            ) {
                val returnStart = returnStartMap[session.sessionId] ?: currentWallClockMs
                val elapsedReturn = (currentWallClockMs - returnStart).coerceAtLeast(0L)
                finalCycleMap[session.sessionId] = elapsedReturn / RETURN_DURATION_MS
            }

            val isStreamingBack = session.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK
            val isCompleted = session.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED || session.isCompleted
            val isThinking = !isForwardFlying && !isResponsePhase

            // 3. 动态光缆颜色与微柔光
            val thinkingSin = if (isThinking) {
                val t = ((currentWallClockMs % 3600L).toFloat() / 3600L)
                kotlin.math.sin(t * 2f * Math.PI.toFloat())
            } else 0f

            val returnSin = if (isStreamingBack) {
                val t = ((currentWallClockMs % 2600L).toFloat() / 2600L)
                kotlin.math.sin(t * 2f * Math.PI.toFloat())
            } else 0f

            val thinkingAlpha = if (isDark) (0.68f + 0.10f * thinkingSin) else (0.62f + 0.08f * thinkingSin)
            val thinkingGlowAlpha = if (isDark) (0.16f + 0.04f * thinkingSin) else 0.08f

            val pipeColor = when {
                isForwardFlying -> hostColors.forwardPipe.copy(alpha = if (isDark) 0.85f else 0.75f)
                isThinking -> hostColors.thinking.copy(alpha = thinkingAlpha)
                isStreamingBack -> {
                    val pulseAlpha = if (isDark) (0.85f + 0.10f * returnSin) else (0.75f + 0.08f * returnSin)
                    hostColors.returnPipe.copy(alpha = pulseAlpha)
                }
                else -> hostColors.returnPipe.copy(alpha = if (isDark) 0.65f else 0.55f)
            }

            val glowColor = when {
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

            // ====================================================
            // 4. 全链路单一光球物理匀速流转（完整物理连续光缆，中枢实体自然遮挡）：
            //    - 去程：单一宿主主色高能脉冲从左端启程，以恒定线速度顺流滑入模型（2200ms 完整走完，绝不中途蒸发）
            //    - 思考：模型端点微幅聚能呼吸，光缆保持平稳静候（宿主专属微光，通道不中断）
            //    - 回程：单一宿主响应高能脉冲从右端启程，以恒定线速度逆流滑回宿主（2400ms 完整走完，绝不中途消失或分裂）
            // ====================================================

            // A. 去程单球（宿主专属主色光脉冲严格匀速顺流而下）
            if (isForwardFlying) {
                val forwardProgress = (forwardElapsed.toFloat() / FORWARD_DURATION_MS).coerceIn(0f, 1f)
                val currentDist = forwardProgress * totalLen
                val edgeFade = when {
                    forwardProgress < 0.04f -> forwardProgress / 0.04f
                    forwardProgress > 0.96f -> (1f - forwardProgress) / 0.04f
                    else -> 1f
                }
                drawCometPacket(
                    pathMeasure = pathMeasure,
                    distance = currentDist,
                    color = hostColors.forwardBall.copy(alpha = alpha * edgeFade),
                    isForward = true,
                    isDark = isDark
                )
            }

            // B. 模型思考期（去程球已入轨模型，接入端点柔和聚能呼吸）
            if (isThinking) {
                val pulseT = ((currentWallClockMs % 2400L).toFloat() / 2400L)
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

            // C. 回程单球（宿主专属响应高能脉冲严格匀速逆流回传宿主）
            val returnStart = returnStartMap[session.sessionId]
            if (returnStart != null && currentWallClockMs >= returnStart) {
                val returnElapsed = currentWallClockMs - returnStart
                val currentCycle = returnElapsed / RETURN_DURATION_MS
                val maxAllowedCycle = finalCycleMap[session.sessionId]

                if (maxAllowedCycle == null || currentCycle <= maxAllowedCycle) {
                    val cycleProgress = (returnElapsed % RETURN_DURATION_MS).toFloat() / RETURN_DURATION_MS
                    val currentDist = (1f - cycleProgress) * totalLen
                    val edgeFade = when {
                        cycleProgress < 0.04f -> cycleProgress / 0.04f
                        cycleProgress > 0.96f -> (1f - cycleProgress) / 0.04f
                        else -> 1f
                    }
                    val fadeFactor = if (isCompleted) {
                        val completeElapsed = currentWallClockMs - (session.completedAtMs ?: returnStart)
                        (1f - (completeElapsed.toFloat() / 300L)).coerceIn(0.2f, 1f)
                    } else 1f

                    drawCometPacket(
                        pathMeasure = pathMeasure,
                        distance = currentDist,
                        color = hostColors.returnBall.copy(alpha = alpha * edgeFade * fadeFactor),
                        isForward = false,
                        isDark = isDark
                    )
                }
            }
        }
    }
}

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

    // 严谨计算沿切线反向拖尾的微光粒子（越界自动略过，消除死点堆叠）
    // isForward = true（从左向右运动）：拖尾在后方，距离为 clampedDist - offset
    // isForward = false（从右向左运动）：拖尾在后方，距离为 clampedDist + offset
    val tailSpecs = listOf(
        3.5.dp.toPx() to (4.0.dp.toPx() to 0.60f),
        7.5.dp.toPx() to (3.2.dp.toPx() to 0.42f),
        12.0.dp.toPx() to (2.5.dp.toPx() to 0.28f),
        17.5.dp.toPx() to (1.8.dp.toPx() to 0.16f),
        23.0.dp.toPx() to (1.2.dp.toPx() to 0.08f)
    )

    for ((offset, spec) in tailSpecs) {
        val tailDist = if (isForward) clampedDist - offset else clampedDist + offset
        if (tailDist in 0f..totalLen) {
            val tailPos = pathMeasure.getPosition(tailDist)
            drawCircle(
                color = color.copy(alpha = color.alpha * spec.second),
                radius = spec.first,
                center = tailPos
            )
        }
    }

    // 核心外圈主色晕轮
    drawCircle(
        color = color.copy(alpha = color.alpha * (if (isDark) 0.85f else 0.95f)),
        radius = 5.8.dp.toPx(),
        center = headPos
    )

    if (isDark) {
        // 深色模式：纯白高光聚焦核，产生璀璨聚变发光感
        drawCircle(
            color = Color.White.copy(alpha = color.alpha * 0.95f),
            radius = 2.8.dp.toPx(),
            center = headPos
        )
    } else {
        // 浅色模式：以宿主高对比纯色为核心质感，辅以精巧高光微核（消除白底空心甜甜圈视觉缺陷）
        drawCircle(
            color = Color.White.copy(alpha = color.alpha * 0.60f),
            radius = 1.6.dp.toPx(),
            center = headPos
        )
    }
}
