package com.yuzhiqiang.antigravity.ui.animation

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.border
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

/**
 * 通用高级巡航跑马灯流光边框动效 Modifier。
 *
 * 账号模块与概览/拓扑模块统一复用本组件，保持流光样式、转动速度、线条粗细与主题色彩一致。
 * 默认采用【方案二：感知频率阻尼平衡法】自适应调节不同尺寸卡片的周期与巡航速度，
 * 并收敛流光彗尾长度至 180dp ~ 240dp 黄金弧长（周长占比约 21% ~ 25%），呈现精致利落的高能脉冲彗星质感。
 *
 * @param enabled 是否开启跑马灯流光动画
 * @param cornerRadius 卡片圆角，默认 StudioDesignTokens.CornerRadius.card (12.dp)
 * @param strokeWidth 核心流光线条粗细，默认 3.6.dp（清晰饱满）
 * @param glowWidth 外层漫射光晕粗细，默认 8.0.dp（通透霓虹光环）
 * @param primaryColor 跑马灯彗头核心高亮色，默认跟随主题色 MaterialTheme.colorScheme.primary
 * @param accentColor 跑马灯彗尾过渡色，默认跟随主题色弱化 primaryColor.copy(alpha = 0.60f)
 * @param speed 跑马灯恒定巡航线速度；若为 null 则采用感知频率阻尼平衡法基于基准参考周长与舒适周期自适应调节
 * @param basePerimeter 感知频率阻尼基准参考周长，默认 AppTokens.Motion.servingBorderBasePerimeter (960.dp)
 * @param baseDurationMillis 感知频率阻尼基准舒适周期，默认 AppTokens.Motion.servingBorderBaseCycle (4500ms)
 * @param beamRatio 跑马灯彗尾占卡片周长比例；若为 null 则自适应收敛至 180dp ~ 240dp 黄金物理弧长折中
 * @param fallbackBorderOnReducedMotion 当弱动效模式关闭重复循环时是否退守绘制静态高亮边框；默认为 false，由宿主卡片自身的静态边框承担模型品牌或激活态呈现，避免重叠双边框
 */
@Composable
fun Modifier.studioMarqueeBorder(
    enabled: Boolean = true,
    cornerRadius: Dp = StudioDesignTokens.CornerRadius.card,
    strokeWidth: Dp = 3.6.dp,
    glowWidth: Dp = 8.0.dp,
    primaryColor: Color = MaterialTheme.colorScheme.primary,
    accentColor: Color = primaryColor.copy(alpha = 0.60f),
    speed: Dp? = null,
    basePerimeter: Dp = AppTokens.Motion.servingBorderBasePerimeter,
    baseDurationMillis: Int = AppTokens.Motion.servingBorderBaseCycle,
    beamRatio: Float? = null,
    sparkleColor: Color? = null,
    dualComet: Boolean = false,
    secondarySparkleColor: Color? = null,
    secondaryPrimaryColor: Color? = null,
    secondaryAccentColor: Color? = null,
    fallbackBorderOnReducedMotion: Boolean = false
): Modifier {
    if (!enabled) return this

    val motion = LocalStudioMotion.current
    if (!motion.repeat) {
        return if (fallbackBorderOnReducedMotion) {
            this.border(
                width = strokeWidth,
                color = primaryColor.copy(alpha = 0.85f),
                shape = RoundedCornerShape(cornerRadius)
            )
        } else {
            this
        }
    }

    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    // 采用 3600 秒（1小时）平滑连续长时钟驱动，彻底平抑短周期求模重置导致的单帧相位跳变，同时保持高精微秒级时间步长
    val cycleSeconds = 3600f
    val infiniteTransition = rememberInfiniteTransition(label = "studioMarqueeBorder")
    val elapsedSeconds by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = cycleSeconds,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = (cycleSeconds * 1000).toInt(), easing = LinearEasing),
            repeatMode = RepeatMode.Restart
        ),
        label = "studioMarqueeElapsed"
    )

    return this.drawWithCache {
        val coreStrokeWidth = strokeWidth.toPx()
        val glowStrokeWidth = glowWidth.toPx()
        // 关键居中对齐：卡片边框中心线固定位于 1.dp 处，流光以此为中轴严格对称绘制，杜绝内缩或偏离
        val borderCenterInset = 1.dp.toPx()
        val clampedRadius = (cornerRadius.toPx() - borderCenterInset).coerceAtLeast(0f)

        // 严格顺时针构建路径：保证在所有平台与图形后端中方向确定一致
        val path = buildClockwiseRoundRectPath(
            left = borderCenterInset,
            top = borderCenterInset,
            right = size.width - borderCenterInset,
            bottom = size.height - borderCenterInset,
            radius = clampedRadius
        )
        val measure = PathMeasure().apply { setPath(path, true) }
        val totalLength = measure.length

        // 感知频率阻尼平衡法计算等效巡航速度 (v = sqrt(L * L_base) / T_base)
        val speedPxPerSec = if (speed != null) {
            speed.toPx()
        } else {
            val basePerimeterPx = basePerimeter.toPx()
            val baseDurationSeconds = (baseDurationMillis / 1000f).coerceAtLeast(0.1f)
            calculateDampedMarqueeSpeed(
                perimeter = totalLength,
                basePerimeter = basePerimeterPx,
                baseDurationSeconds = baseDurationSeconds
            )
        }

        // 彗尾长度收敛（精炼克制，保持约 180dp ~ 240dp 黄金弧长，周长占比约 21% ~ 25%）
        val totalBeamLength = calculateMarqueeBeamLength(
            totalLength = totalLength,
            density = density,
            customRatio = beamRatio
        )

        // 极致性能无缝微元切片数 (24 片采样平衡视觉丝滑与 GPU DrawPath 负载，降低 50% 底层剖分与绘制开销)
        val sliceCount = 24
        val sliceLength = if (sliceCount > 0) totalBeamLength / sliceCount else 0f

        val segment = Path()

        onDrawWithContent {
            drawContent()

            if (totalLength <= 0f || totalBeamLength <= 0f) return@onDrawWithContent

            fun drawSubPath(startDist: Float, endDist: Float, strokeColor: Color, width: Float, cap: StrokeCap = StrokeCap.Butt) {
                if (startDist == endDist) return
                if (startDist < endDist) {
                    segment.reset()
                    measure.getSegment(startDist, endDist, segment)
                    drawPath(segment, strokeColor, style = Stroke(width, cap = cap))
                } else {
                    segment.reset()
                    measure.getSegment(startDist, totalLength, segment)
                    drawPath(segment, strokeColor, style = Stroke(width, cap = cap))
                    segment.reset()
                    measure.getSegment(0f, endDist, segment)
                    drawPath(segment, strokeColor, style = Stroke(width, cap = cap))
                }
            }

            fun drawComet(
                headDist: Float,
                cometPrimary: Color,
                cometAccent: Color,
                cometSparkle: Color?
            ) {
                // 顺时针同向巡航：所有切片与收口头部统一基于 headDist 向后展开，杜绝反向独立点
                for (i in 0 until sliceCount) {
                    val progress = (i + 1f) / sliceCount
                    // 宽动态发光强度：尾部保持清晰可见 (0.12 起步)，向头部强劲加速至 1.0 满格高光
                    val intensity = 0.12f + 0.88f * (progress * progress)
                    val beamColor = lerp(cometAccent, cometPrimary, progress)

                    val distFromHeadStart = (sliceCount - i) * sliceLength
                    val distFromHeadEnd = (sliceCount - 1 - i) * sliceLength

                    val startDist = ((headDist - distFromHeadStart) % totalLength + totalLength) % totalLength
                    val endDist = ((headDist - distFromHeadEnd) % totalLength + totalLength) % totalLength

                    // 1. 底层：柔和环境微晕 (Aura Glow) - 显著提升通透霓虹光环
                    drawSubPath(
                        startDist = startDist,
                        endDist = endDist,
                        strokeColor = beamColor.copy(alpha = intensity * (if (isDark) 0.50f else 0.35f)),
                        width = glowStrokeWidth,
                        cap = StrokeCap.Butt
                    )

                    // 2. 顶层：核心高能光轨 (Core Streamer) - 激光般连续纯净且高能饱满
                    drawSubPath(
                        startDist = startDist,
                        endDist = endDist,
                        strokeColor = beamColor.copy(alpha = (intensity * (if (isDark) 1.0f else 0.96f)).coerceIn(0f, 1f)),
                        width = coreStrokeWidth,
                        cap = StrokeCap.Butt
                    )

                    // 3. 彗核聚焦晶透亮辉 / 模型专属星辉 (最前端比例高能绽放)
                    val sparkleSlices = (sliceCount / 6).coerceAtLeast(4)
                    if (i >= sliceCount - sparkleSlices) {
                        val sparkleFactor = (i - (sliceCount - (sparkleSlices + 1f))) / sparkleSlices.toFloat()
                        val sparkleAlpha = sparkleFactor * sparkleFactor
                        if (cometSparkle != null) {
                            // 彗核前端专属模型色星辉微晕扩散 (与流光环境微晕有机融合，绽放宝石蓝/暖金光辉)
                            drawSubPath(
                                startDist = startDist,
                                endDist = endDist,
                                strokeColor = cometSparkle.copy(alpha = sparkleAlpha * (if (isDark) 0.60f else 0.42f)),
                                width = glowStrokeWidth * 0.80f,
                                cap = StrokeCap.Butt
                            )
                            // 融入模型专属色彩的高能光核 (完整包裹彗核前端，确立清晰辨识度)
                            drawSubPath(
                                startDist = startDist,
                                endDist = endDist,
                                strokeColor = cometSparkle.copy(alpha = (sparkleAlpha * (if (isDark) 1.0f else 0.95f)).coerceIn(0f, 1f)),
                                width = (coreStrokeWidth * 1.08f).coerceAtLeast(2.4f),
                                cap = StrokeCap.Butt
                            )
                        }
                        // 核心高能晶透白光极核 (极前端中心钻石高光)
                        drawSubPath(
                            startDist = startDist,
                            endDist = endDist,
                            strokeColor = Color.White.copy(alpha = sparkleAlpha * (if (isDark) 0.95f else 0.85f)),
                            width = (coreStrokeWidth * (if (cometSparkle != null) 0.45f else 0.65f)).coerceAtLeast(1.2f),
                            cap = StrokeCap.Butt
                        )
                    }
                }

                // 4. 彗头极尖圆润收口 (Head Round Cap)，在同一个 headDist 坐标处绘制圆润饱满的彗头，严格与彗身同向
                val headPos = measure.getPosition(headDist)
                if (headPos != Offset.Unspecified) {
                    // 外层环境微晕圆头
                    drawCircle(
                        color = cometPrimary.copy(alpha = if (isDark) 0.50f else 0.35f),
                        radius = glowStrokeWidth / 2f,
                        center = headPos
                    )
                    if (cometSparkle != null) {
                        // 模型专属星辉外圈微晕圆头
                        drawCircle(
                            color = cometSparkle.copy(alpha = if (isDark) 0.65f else 0.45f),
                            radius = (glowStrokeWidth * 0.75f) / 2f,
                            center = headPos
                        )
                        // 模型专属星辉实心核心圆头 (完整呈现纯正科技蓝/琥珀金光芒)
                        drawCircle(
                            color = cometSparkle.copy(alpha = if (isDark) 1.0f else 0.96f),
                            radius = (coreStrokeWidth * 1.08f) / 2f,
                            center = headPos
                        )
                    } else {
                        // 默认核心实心圆头
                        drawCircle(
                            color = cometPrimary.copy(alpha = if (isDark) 1.0f else 0.96f),
                            radius = coreStrokeWidth / 2f,
                            center = headPos
                        )
                    }
                    // 彗核晶透亮辉极核圆点 (聚焦在极中心)
                    drawCircle(
                        color = Color.White.copy(alpha = if (isDark) 0.95f else 0.85f),
                        radius = (coreStrokeWidth * (if (cometSparkle != null) 0.45f else 0.65f)).coerceAtLeast(1.2f) / 2f,
                        center = headPos
                    )
                }
            }

            val distance = elapsedSeconds * speedPxPerSec
            val head = if (totalLength > 0f) ((distance % totalLength) + totalLength) % totalLength else 0f

            // 绘制主彗星
            drawComet(
                headDist = head,
                cometPrimary = primaryColor,
                cometAccent = accentColor,
                cometSparkle = sparkleColor
            )

            // 若开启双星巡航模式，相隔 180° (相差半圈周长) 同向巡航追逐
            if (dualComet) {
                val head2 = if (totalLength > 0f) ((head + totalLength * 0.5f) % totalLength + totalLength) % totalLength else 0f
                drawComet(
                    headDist = head2,
                    cometPrimary = secondaryPrimaryColor ?: primaryColor,
                    cometAccent = secondaryAccentColor ?: accentColor,
                    cometSparkle = secondarySparkleColor ?: sparkleColor
                )
            }
        }
    }
}

/**
 * 构造严格顺时针方向的圆角矩形封闭路径。
 * 顶边(向右) -> 右上圆弧 -> 右边(向下) -> 右下圆弧 -> 底边(向左) -> 左下圆弧 -> 左边(向上) -> 左上圆弧。
 */
private fun buildClockwiseRoundRectPath(
    left: Float,
    top: Float,
    right: Float,
    bottom: Float,
    radius: Float
): Path {
    val path = Path()
    val width = (right - left).coerceAtLeast(0f)
    val height = (bottom - top).coerceAtLeast(0f)
    if (width <= 0f || height <= 0f) return path

    val maxRadius = minOf(width / 2f, height / 2f)
    val r = radius.coerceIn(0f, maxRadius)

    if (r <= 0f) {
        path.moveTo(left, top)
        path.lineTo(right, top)
        path.lineTo(right, bottom)
        path.lineTo(left, bottom)
        path.close()
        return path
    }

    path.moveTo(left + r, top)
    path.lineTo(right - r, top)
    path.arcTo(Rect(right - 2 * r, top, right, top + 2 * r), -90f, 90f, false)
    path.lineTo(right, bottom - r)
    path.arcTo(Rect(right - 2 * r, bottom - 2 * r, right, bottom), 0f, 90f, false)
    path.lineTo(left + r, bottom)
    path.arcTo(Rect(left, bottom - 2 * r, left + 2 * r, bottom), 90f, 90f, false)
    path.lineTo(left, top + r)
    path.arcTo(Rect(left, top, left + 2 * r, top + 2 * r), 180f, 90f, false)
    path.close()
    return path
}

/**
 * 兼容按基准单圈耗时 durationMillis 驱动的重载。
 */
@Composable
fun Modifier.studioMarqueeBorder(
    enabled: Boolean = true,
    cornerRadius: Dp = StudioDesignTokens.CornerRadius.card,
    strokeWidth: Dp = 3.6.dp,
    glowWidth: Dp = 8.0.dp,
    primaryColor: Color = MaterialTheme.colorScheme.primary,
    accentColor: Color = primaryColor.copy(alpha = 0.60f),
    sparkleColor: Color? = null,
    dualComet: Boolean = false,
    secondarySparkleColor: Color? = null,
    secondaryPrimaryColor: Color? = null,
    secondaryAccentColor: Color? = null,
    durationMillis: Int,
    fallbackBorderOnReducedMotion: Boolean = false
): Modifier {
    return studioMarqueeBorder(
        enabled = enabled,
        cornerRadius = cornerRadius,
        strokeWidth = strokeWidth,
        glowWidth = glowWidth,
        primaryColor = primaryColor,
        accentColor = accentColor,
        sparkleColor = sparkleColor,
        dualComet = dualComet,
        secondarySparkleColor = secondarySparkleColor,
        secondaryPrimaryColor = secondaryPrimaryColor,
        secondaryAccentColor = secondaryAccentColor,
        baseDurationMillis = durationMillis,
        fallbackBorderOnReducedMotion = fallbackBorderOnReducedMotion
    )
}

/**
 * 感知频率阻尼平衡法：根据卡片闭合路径周长 L 计算单圈周期（秒）。
 *
 * 采用平方根阻尼平衡：
 * T = T_base * sqrt(L / L_base)
 *
 * 效果：
 * - 标准卡片（L = 960dp）周期为基准 4.5s
 * - 大卡片（L = 1120dp）周期约 4.86s（~4.8s），有效避免尺寸变大导致转圈过慢拖沓
 * - 小卡片（L = 720dp）周期约 3.90s（~3.9s），平抑转角频率，彻底消除急促晃眼感
 *
 * @param perimeter 闭合路径周长（单位与 basePerimeter 保持一致，例如 px 或 dp）
 * @param basePerimeter 基准参考周长（默认 960dp）
 * @param baseDurationSeconds 基准舒适周期（默认 4.5s）
 */
fun calculateDampedMarqueeDurationSeconds(
    perimeter: Float,
    basePerimeter: Float,
    baseDurationSeconds: Float
): Float {
    if (!perimeter.isFinite() || perimeter <= 0f ||
        !basePerimeter.isFinite() || basePerimeter <= 0f ||
        !baseDurationSeconds.isFinite() || baseDurationSeconds <= 0f
    ) return 0f
    return baseDurationSeconds * kotlin.math.sqrt(perimeter / basePerimeter)
}

/**
 * 感知频率阻尼平衡法：根据卡片闭合路径周长 L 计算等效物理巡航线速度（单位：距离/秒）。
 *
 * 对应的物理等效速度：
 * v(L) = L / T = sqrt(L * L_base) / T_base
 *
 * 满足恒等式：v(L) * T(L) == L
 *
 * @param perimeter 闭合路径周长（单位与 basePerimeter 保持一致，例如 px 或 dp）
 * @param basePerimeter 基准参考周长（例如 px 或 dp）
 * @param baseDurationSeconds 基准舒适周期（单位：秒）
 */
fun calculateDampedMarqueeSpeed(
    perimeter: Float,
    basePerimeter: Float,
    baseDurationSeconds: Float
): Float {
    if (!perimeter.isFinite() || perimeter <= 0f ||
        !basePerimeter.isFinite() || basePerimeter <= 0f ||
        !baseDurationSeconds.isFinite() || baseDurationSeconds <= 0f
    ) return 0f
    return kotlin.math.sqrt(perimeter * basePerimeter) / baseDurationSeconds
}

/**
 * 彗尾长度收敛（精炼克制高能彗星）：
 *
 * 基准占周长比例为 24%（0.24f），相比原 36% 大幅收敛，消除蛇形臃肿感；
 * 在大卡片（~1120dp）与小卡片（~720dp）上自适应折中，保持在 180dp ~ 240dp 黄金物理弧长，
 * 超大容器（>1120dp）严格收敛于 240dp 黄金弧长上限（不随周长无节制暴涨），
 * 超小容器（<720dp）限制不超过周长 25%，防止过度侵占小界面空间。
 *
 * @param totalLength 卡片总周长（像素）
 * @param density 屏幕密度，用于换算 dp 物理弧长限制
 * @param customRatio 自定义周长占比（若提供则直接按指定比例计算，并做安全区间约束）
 */
fun calculateMarqueeBeamLength(
    totalLength: Float,
    density: Float,
    customRatio: Float? = null
): Float {
    if (!totalLength.isFinite() || totalLength <= 0f) return 0f
    val safeDensity = if (density.isFinite() && density > 0f) density else 1f

    if (customRatio != null) {
        if (!customRatio.isFinite()) return 0f
        return (totalLength * customRatio.coerceIn(0.05f, 0.90f)).coerceAtLeast(0f)
    }

    val standardRatio = 0.24f
    val rawBeamLength = totalLength * standardRatio
    val minArcPx = 180f * safeDensity
    val maxArcPx = 240f * safeDensity
    val clampedArc = rawBeamLength.coerceIn(minArcPx, maxArcPx)
    val maxAllowedPx = totalLength * 0.25f
    return minOf(clampedArc, maxAllowedPx)
}

