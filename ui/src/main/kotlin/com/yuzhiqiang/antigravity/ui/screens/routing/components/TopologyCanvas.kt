package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.fillMaxSize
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
        val pathLeft = Path()
        val pathRight = Path()
        val dashEffect = PathEffect.dashPathEffect(floatArrayOf(5.dp.toPx(), 4.dp.toPx()), 0f)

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

            pathLeft.reset()
            pathLeft.moveTo(p0.x, p0.y)
            val dx = (p1.x - p0.x) * 0.48f
            pathLeft.cubicTo(p0.x + dx, p0.y, p1.x - dx, p1.y, p1.x, p1.y)

            drawPath(
                path = pathLeft,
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
                pathRight.reset()
                pathRight.moveTo(p0.x, p0.y)
                val dx = (p1.x - p0.x) * 0.48f
                pathRight.cubicTo(p0.x + dx, p0.y, p1.x - dx, p1.y, p1.x, p1.y)

                drawPath(
                    path = pathRight,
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
        // 3. 多会话端到端独立流转（一个会话一条专属光缆 · 色彩与流向生命周期演变）
        // ========================================================
        for (sIdx in 0 until sessionCount) {
            val session = sessions[sIdx]
            val alpha = session.exitAlpha
            if (alpha <= 0.02f) continue

            val hp0 = sessionHostAnchors[sIdx]      // 宿主侧专属引出端点
            val hp1 = sessionHubLeftAnchors[sIdx]   // 中枢左侧专属接入点
            val sp0 = hubRightAnchors[sIdx]         // 中枢右侧专属引出点
            val sp1 = sessionAnchors[sIdx]          // 目标卡片专属接入点

            val hasLeft = hp0 != Offset.Zero && hp1 != Offset.Zero && hp0.x < hp1.x
            val hasRight = sp0 != Offset.Zero && sp1 != Offset.Zero && sp0.x < sp1.x
            if (!hasLeft || !hasRight) continue

            // 确定当前生命周期的光缆颜色与光晕（四阶段真实流向建模）
            val phase = session.phase
            val currentPipeColor = when (phase) {
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> forwardPipeColor
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> forwardPipeColor.copy(alpha = forwardPipeColor.alpha * 0.45f)
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> returnPipeColor
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> returnPipeColor.copy(alpha = returnPipeColor.alpha * 0.75f)
            }
            val currentGlowColor = when (phase) {
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> forwardGlowColor
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> forwardGlowColor.copy(alpha = forwardGlowColor.alpha * 0.35f)
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> returnGlowColor
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> returnGlowColor.copy(alpha = returnGlowColor.alpha * 0.50f)
            }

            // 1. 构建左段光缆几何路径（宿主 -> 中枢）
            pathLeft.reset()
            pathLeft.moveTo(hp0.x, hp0.y)
            val hdx = (hp1.x - hp0.x) * 0.48f
            pathLeft.cubicTo(hp0.x + hdx, hp0.y, hp1.x - hdx, hp1.y, hp1.x, hp1.y)

            // 2. 构建右段光缆几何路径（中枢 -> 模型）
            pathRight.reset()
            pathRight.moveTo(sp0.x, sp0.y)
            val sdx = (sp1.x - sp0.x) * 0.48f
            pathRight.cubicTo(sp0.x + sdx, sp0.y, sp1.x - sdx, sp1.y, sp1.x, sp1.y)

            // 3. 绘制这根专属光缆（外发光晕 + 管道基色 + 激光白芯）
            // 左段光缆
            drawPath(path = pathLeft, color = currentGlowColor.copy(alpha = currentGlowColor.alpha * alpha), style = Stroke(width = 6.dp.toPx(), cap = StrokeCap.Round))
            drawPath(path = pathLeft, color = currentPipeColor.copy(alpha = currentPipeColor.alpha * alpha), style = Stroke(width = 2.2.dp.toPx(), cap = StrokeCap.Round))
            drawPath(path = pathLeft, color = Color.White.copy(alpha = 0.50f * alpha), style = Stroke(width = 0.8.dp.toPx(), cap = StrokeCap.Round))

            // 右段光缆
            drawPath(path = pathRight, color = currentGlowColor.copy(alpha = currentGlowColor.alpha * alpha), style = Stroke(width = 6.dp.toPx(), cap = StrokeCap.Round))
            drawPath(path = pathRight, color = currentPipeColor.copy(alpha = currentPipeColor.alpha * alpha), style = Stroke(width = 2.2.dp.toPx(), cap = StrokeCap.Round))
            drawPath(path = pathRight, color = Color.White.copy(alpha = 0.50f * alpha), style = Stroke(width = 0.8.dp.toPx(), cap = StrokeCap.Round))

            // ====================================================
            // 4. 真实生命周期粒子流转：
            //    - 阶段 1 (DISPATCHING)：天蓝光脉冲由宿主飞向模型，唤醒模型
            //    - 阶段 2 (THINKING)：宿主静止不发流，管线微光呼吸，模型端轻柔脉冲
            //    - 阶段 3 (STREAMING_BACK)：核心主阶段！极光绿 Token 光斑反向源源不断由模型飞回宿主
            //    - 阶段 4 (COMPLETED)：回答完毕，已交付，整条光缆平滑淡出退出
            // ====================================================
            if (!motion.repeat) continue

            when (phase) {
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> {
                    // 阶段 1：请求发射期（宿主 -> 中枢 -> 模型）
                    val dispatchCycleMs = 800L
                    val elapsed = (currentWallClockMs - session.startedAtMs).coerceAtLeast(0L)
                    val t = ((elapsed % dispatchCycleMs).toFloat() / dispatchCycleMs).coerceIn(0f, 1f)
                    val inFraction = (t / 0.50f).coerceIn(0f, 1f)
                    val outFraction = ((t - 0.48f) / 0.52f).coerceIn(0f, 1f)

                    if (t <= 0.55f) {
                        pathMeasure.setPath(pathLeft, false)
                        val len = pathMeasure.length
                        if (len > 0f) {
                            drawCometPacket(pathMeasure, inFraction * len, forwardPipeColor.copy(alpha = alpha), true)
                        }
                    }
                    if (t >= 0.45f) {
                        pathMeasure.setPath(pathRight, false)
                        val len = pathMeasure.length
                        if (len > 0f) {
                            drawCometPacket(pathMeasure, outFraction * len, forwardPipeColor.copy(alpha = alpha), true)
                        }
                    }
                }
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> {
                    // 阶段 2：模型思考中（宿主绝对不再发流！管线微光就绪，右侧目标端点柔和呼吸）
                    val pulseT = ((currentWallClockMs % 1200L).toFloat() / 1200L)
                    val pulseAlpha = (0.35f + 0.45f * kotlin.math.sin(pulseT * 2f * Math.PI.toFloat())).coerceIn(0.1f, 0.8f)
                    drawCircle(
                        color = forwardPipeColor.copy(alpha = pulseAlpha * alpha),
                        radius = 6.dp.toPx(),
                        center = sp1
                    )
                }
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> {
                    // 阶段 3：流式响应回传期（核心主阶段！模型 -> 中枢 -> 宿主 反向流光）
                    val returnCycleMs = 1200L
                    val elapsed = (currentWallClockMs - session.startedAtMs).coerceAtLeast(0L)
                    val rt = (elapsed % returnCycleMs).toFloat() / returnCycleMs
                    val inFraction = (rt / 0.50f).coerceIn(0f, 1f)
                    val outFraction = ((rt - 0.48f) / 0.52f).coerceIn(0f, 1f)

                    // 模型 -> 中枢 (逆向飞向中枢)
                    if (rt <= 0.55f) {
                        pathMeasure.setPath(pathRight, false)
                        val len = pathMeasure.length
                        if (len > 0f) {
                            drawCometPacket(pathMeasure, (1f - inFraction) * len, returnPipeColor.copy(alpha = alpha), false)
                        }
                    }

                    // 中枢 -> 宿主 (逆向飞回宿主)
                    if (rt >= 0.45f) {
                        pathMeasure.setPath(pathLeft, false)
                        val len = pathMeasure.length
                        if (len > 0f) {
                            drawCometPacket(pathMeasure, (1f - outFraction) * len, returnPipeColor.copy(alpha = alpha), false)
                        }
                    }
                }
                com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> {
                    // 阶段 4：交付完成留存期（粒子发射停止，光缆伴随 exitAlpha 优雅淡出退出）
                }
            }
        }
    }
}

/**
 * 绘制高亮彗星光脉冲粒子（包含核心纯白高光与三级递减拖尾）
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

    // 1. 拖尾点 3（最长残影）
    val tailDist3 = if (isForward) max(0f, clampedDist - 20.dp.toPx()) else min(totalLen, clampedDist + 20.dp.toPx())
    val tailPos3 = pathMeasure.getPosition(tailDist3)
    drawCircle(
        color = color.copy(alpha = color.alpha * 0.15f),
        radius = 2.0.dp.toPx(),
        center = tailPos3
    )

    // 2. 拖尾点 2（中距残影）
    val tailDist2 = if (isForward) max(0f, clampedDist - 12.dp.toPx()) else min(totalLen, clampedDist + 12.dp.toPx())
    val tailPos2 = pathMeasure.getPosition(tailDist2)
    drawCircle(
        color = color.copy(alpha = color.alpha * 0.35f),
        radius = 3.2.dp.toPx(),
        center = tailPos2
    )

    // 3. 拖尾点 1（近身残影）
    val tailDist1 = if (isForward) max(0f, clampedDist - 6.dp.toPx()) else min(totalLen, clampedDist + 6.dp.toPx())
    val tailPos1 = pathMeasure.getPosition(tailDist1)
    drawCircle(
        color = color.copy(alpha = color.alpha * 0.55f),
        radius = 4.5.dp.toPx(),
        center = tailPos1
    )

    // 4. 核心头部外晕（高亮主色晕轮）
    drawCircle(
        color = color.copy(alpha = color.alpha * 0.75f),
        radius = 7.0.dp.toPx(),
        center = headPos
    )

    // 5. 核心高光纯白核（聚焦光斑）
    drawCircle(
        color = Color.White.copy(alpha = color.alpha),
        radius = 3.0.dp.toPx(),
        center = headPos
    )
}
