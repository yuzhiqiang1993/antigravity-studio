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
import com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState
import com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion
import kotlin.math.max
import kotlin.math.min

/**
 * 科技感全链路定向流转拓扑画布（单会话单光缆 · 色彩流向生命周期演变）
 *
 * 核心哲学：
 * 1. 【一个会话严格一条专属物理光缆（严格 1:1 映射）】：
 *    - 每一个会话连接一条端到端极致平顺的 S 阶贝塞尔光缆；
 *    - 消除双轨分叉占用，画布极致通透优雅；
 * 2. 【去时天蓝发流，回时翡翠响应（同线因果色彩演变）】：
 *    - 请求发流期（isStreaming）：光缆亮起科技天蓝，天蓝光脉冲由左向右顺流而下；
 *    - 响应交付期（isCompleted）：同一根光缆瞬时演变为高亮翡翠绿，翡翠绿光脉冲由右向左逆流回传交付宿主；
 * 3. 【多会话独立物理引出与接入】：
 *    - 同一宿主的并发会话端点错开引出；同一目标卡片的并发会话端点错开接入；
 *    - 各会话独立时钟驱动，互不干扰；
 * 4. 【底层微光常驻虚线】：已开启代理的宿主常驻微光虚线，标识网络链路就绪。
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

    // 色彩规范
    val passiveDashColor = if (isDark) Color(0xFF38BDF8).copy(alpha = 0.22f) else Color(0xFF0284C7).copy(alpha = 0.18f)

    // 正向流蓝色调（发流穿透）
    val forwardPipeColor = if (isDark) Color(0xFF38BDF8).copy(alpha = 0.95f) else Color(0xFF0284C7).copy(alpha = 0.90f)
    val forwardGlowColor = if (isDark) Color(0xFF38BDF8).copy(alpha = 0.35f) else Color(0xFF0284C7).copy(alpha = 0.25f)

    // 反向流绿色调（响应回传）
    val returnPipeColor = if (isDark) Color(0xFF34D399).copy(alpha = 0.95f) else Color(0xFF059669).copy(alpha = 0.90f)
    val returnGlowColor = if (isDark) Color(0xFF34D399).copy(alpha = 0.35f) else Color(0xFF059669).copy(alpha = 0.25f)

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
            sessionHubLeftAnchors.size,
            hubRightAnchors.size,
            sessionAnchors.size
        )

        // ========================================================
        // 1. 底层常驻虚线（已开启代理的宿主 -> 中枢中心图标）
        // ========================================================
        for (i in 0 until hostCount) {
            val p0 = hostAnchors[i]
            val p1 = hubLeftAnchors[i]
            if (p0 == Offset.Zero || p1 == Offset.Zero || p0.x >= p1.x) continue

            pathDash.reset()
            pathDash.moveTo(p0.x, p0.y)
            val dx = (p1.x - p0.x) * 0.48f
            pathDash.cubicTo(p0.x + dx, p0.y, p1.x - dx, p1.y, p1.x, p1.y)

            drawPath(
                path = pathDash,
                color = passiveDashColor,
                style = Stroke(
                    width = 1.4.dp.toPx(),
                    cap = StrokeCap.Round,
                    pathEffect = dashEffect
                )
            )
        }

        // ========================================================
        // 2. 右侧静息待机虚线（中枢中心图标 -> 待命卡片）
        // ========================================================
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
                    color = passiveDashColor.copy(alpha = passiveDashColor.alpha * 0.7f),
                    style = Stroke(
                        width = 1.4.dp.toPx(),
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
            val hp1 = sessionHubLeftAnchors[sIdx]   // 中枢左侧专属接入点
            val sp0 = hubRightAnchors[sIdx]         // 中枢右侧专属引出点（与 hp1 水平对齐）
            val sp1 = sessionAnchors[sIdx]          // 目标卡片专属接入点

            val hasLeft = hp0 != Offset.Zero && hp1 != Offset.Zero && hp0.x < hp1.x
            val hasRight = sp0 != Offset.Zero && sp1 != Offset.Zero && sp0.x < sp1.x
            if (!hasLeft || !hasRight) continue

            // 确定当前生命周期的光缆颜色与光晕（四阶段真实流向建模）
            val phase = session.phase

            // 等待处理期长呼吸参数（周期放慢至 4000ms，极度舒缓安宁）
            // 等待处理期长呼吸参数（周期 3600ms，微幅静谧起伏，彻底消除剧烈大喘气感）
            val isThinking = phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING
            val isStreamingBack = phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK
            val thinkingCycleMs = 3600L
            val thinkingSin = if (isThinking) {
                val t = ((currentWallClockMs % thinkingCycleMs).toFloat() / thinkingCycleMs)
                kotlin.math.sin(t * 2f * Math.PI.toFloat())
            } else 0f

            // 流式回传期翡翠绿微流动（周期 2600ms，细腻沉稳）
            val returnSin = if (isStreamingBack) {
                val t = ((currentWallClockMs % 2600L).toFloat() / 2600L)
                kotlin.math.sin(t * 2f * Math.PI.toFloat())
            } else 0f

            // 1. 全面跟随全局主题色：处理中状态微幅呼吸（振幅仅 ±0.08~0.10，极致克制、沉稳安定）
            val thinkingAlpha = if (isDark) (0.68f + 0.10f * thinkingSin) else (0.62f + 0.08f * thinkingSin)
            val thinkingGlowAlpha = if (isDark) (0.16f + 0.04f * thinkingSin) else 0.08f

            val pipeColor = when (phase) {
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> forwardPipeColor.copy(alpha = if (isDark) 0.85f else 0.75f)
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> themePrimary.copy(alpha = thinkingAlpha)
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> {
                    val pulseAlpha = if (isDark) (0.85f + 0.10f * returnSin) else (0.75f + 0.08f * returnSin)
                    returnPipeColor.copy(alpha = pulseAlpha)
                }
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> returnPipeColor.copy(alpha = if (isDark) 0.65f else 0.55f)
            }

            // 2. 外层柔光收敛（浅色模式仅保留轻微边缘柔和，告别厚重蓝胶带视觉）
            val glowColor = when (phase) {
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> forwardPipeColor.copy(alpha = if (isDark) 0.15f else 0.08f)
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> themePrimary.copy(alpha = thinkingGlowAlpha)
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> returnPipeColor.copy(alpha = if (isDark) 0.20f else 0.10f)
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> returnPipeColor.copy(alpha = if (isDark) 0.12f else 0.06f)
            }

            // 1. 构建全链路贯通几何路径（宿主 -> 中枢左入点 -> 中枢水平贯通 -> 中枢右出点 -> 目标节点）
            pathThrough.reset()
            pathThrough.moveTo(hp0.x, hp0.y)
            // 左段：宿主 -> 中枢左侧接入点
            val hdx = (hp1.x - hp0.x) * 0.48f
            pathThrough.cubicTo(hp0.x + hdx, hp0.y, hp1.x - hdx, hp1.y, hp1.x, hp1.y)
            // 中段：中枢内部水平连贯直穿（hp1 -> sp0）
            pathThrough.lineTo(sp0.x, sp0.y)
            // 右段：中枢右侧引出点 -> 目标卡片接入点
            val sdx = (sp1.x - sp0.x) * 0.48f
            pathThrough.cubicTo(sp0.x + sdx, sp0.y, sp1.x - sdx, sp1.y, sp1.x, sp1.y)

            // 2. 绘制整条精致光缆（纤细主管道 + 收敛微柔光，浅色背景下绝不繁杂厚重）
            val mainStrokeWidth = if (isStreamingBack) 1.8.dp.toPx() else 1.6.dp.toPx()
            val glowWidth = if (isDark) 3.6.dp.toPx() else 2.8.dp.toPx()
            val coreAlpha = if (isDark && isStreamingBack) (0.30f * alpha) else 0f

            drawPath(path = pathThrough, color = glowColor.copy(alpha = glowColor.alpha * alpha), style = Stroke(width = glowWidth, cap = StrokeCap.Round))
            drawPath(path = pathThrough, color = pipeColor.copy(alpha = pipeColor.alpha * alpha), style = Stroke(width = mainStrokeWidth, cap = StrokeCap.Round))
            if (coreAlpha > 0f) {
                drawPath(path = pathThrough, color = Color.White.copy(alpha = coreAlpha), style = Stroke(width = 0.6.dp.toPx(), cap = StrokeCap.Round))
            }

            // ====================================================
            // 3. 全链路单光球连贯流转（去时一个球从左到右，回时一个球从右到左，极致连贯协调）：
            //    - 阶段 1 (DISPATCHING)：单一高能天蓝脉冲从宿主端点出发，穿透中枢飞向模型（周期 1200ms）
            //    - 阶段 2 (THINKING)：模型端点微幅聚能呼吸，光缆保持平稳静候（无飞行杂球，通道不中断）
            //    - 阶段 3 (STREAMING_BACK)：单一高能翡翠绿脉冲严格从模型端点出发，穿透中枢回传宿主（周期 1400ms）
            //    - 阶段 4 (COMPLETED)：交付完成收尾期平滑滑入宿主端点优雅淡出（1600ms 内连贯完成）
            // ====================================================
            if (!motion.repeat) continue

            when (phase) {
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> {
                    // 阶段 1：发流穿透期（单一流光球严格从左向右流向目标模型，周期 1200ms）
                    val dispatchCycleMs = 1200L
                    val elapsed = (currentWallClockMs - session.startedAtMs).coerceAtLeast(0L)
                    val pPhase = (elapsed % dispatchCycleMs).toFloat() / dispatchCycleMs

                    pathMeasure.setPath(pathThrough, false)
                    val len = pathMeasure.length
                    if (len > 0f) {
                        // 顺向正流：从 0 到 len（从左向右）
                        val currentDist = pPhase * len
                        val edgeFade = when {
                            pPhase < 0.06f -> pPhase / 0.06f
                            pPhase > 0.94f -> (1f - pPhase) / 0.06f
                            else -> 1f
                        }
                        drawCometPacket(
                            pathMeasure = pathMeasure,
                            distance = currentDist,
                            color = forwardPipeColor.copy(alpha = alpha * edgeFade),
                            isForward = true
                        )
                    }
                }
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> {
                    // 阶段 2：模型推理思考中（无飞行球体干扰，仅模型卡片接入端点柔和聚能呼吸，静待吐字）
                    val pulseT = ((currentWallClockMs % 2000L).toFloat() / 2000L)
                    val pulseAlpha = (0.25f + 0.60f * kotlin.math.sin(pulseT * 2f * Math.PI.toFloat())).coerceIn(0.1f, 0.85f)
                    val waveRadius = 4.dp.toPx() + 5.dp.toPx() * pulseT
                    val haloColor = themePrimary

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
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> {
                    // 阶段 3：流式响应回传期（单一翡翠绿流星球严格从右向左流回宿主，周期 1400ms，绝不突兀出现多球）
                    val returnCycleMs = 1400L
                    val elapsed = (currentWallClockMs - session.startedAtMs).coerceAtLeast(0L)
                    val pPhase = (elapsed % returnCycleMs).toFloat() / returnCycleMs

                    pathMeasure.setPath(pathThrough, false)
                    val len = pathMeasure.length
                    if (len > 0f) {
                        // 反向逆流：严格从右向左，距离从 len 递减到 0
                        val currentDist = (1f - pPhase) * len
                        val edgeFade = when {
                            pPhase < 0.06f -> pPhase / 0.06f
                            pPhase > 0.94f -> (1f - pPhase) / 0.06f
                            else -> 1f
                        }
                        drawCometPacket(
                            pathMeasure = pathMeasure,
                            distance = currentDist,
                            color = returnPipeColor.copy(alpha = alpha * edgeFade),
                            isForward = false
                        )
                    }
                }
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> {
                    // 阶段 4：交付完成收尾期（单一脉冲平滑滑入宿主端点优雅淡出，1600ms 内连贯完成）
                    val completeElapsed = currentWallClockMs - (session.completedAtMs ?: session.startedAtMs)
                    if (completeElapsed in 0L..1600L) {
                        val fadeFactor = (1f - (completeElapsed.toFloat() / 1600L)).coerceIn(0f, 1f)
                        val returnCycleMs = 1400L
                        val baseRt = (completeElapsed % returnCycleMs).toFloat() / returnCycleMs

                        pathMeasure.setPath(pathThrough, false)
                        val len = pathMeasure.length
                        if (len > 0f) {
                            val currentDist = (1f - baseRt) * len
                            val edgeFade = when {
                                baseRt < 0.06f -> baseRt / 0.06f
                                baseRt > 0.94f -> (1f - baseRt) / 0.06f
                                else -> 1f
                            }
                            drawCometPacket(
                                pathMeasure = pathMeasure,
                                distance = currentDist,
                                color = returnPipeColor.copy(alpha = alpha * edgeFade * fadeFactor),
                                isForward = false
                            )
                        }
                    }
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
    isForward: Boolean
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
        color = color.copy(alpha = color.alpha * 0.85f),
        radius = 5.8.dp.toPx(),
        center = headPos
    )

    // 核心纯白高光聚焦核
    drawCircle(
        color = Color.White.copy(alpha = color.alpha * 0.95f),
        radius = 2.8.dp.toPx(),
        center = headPos
    )
}
