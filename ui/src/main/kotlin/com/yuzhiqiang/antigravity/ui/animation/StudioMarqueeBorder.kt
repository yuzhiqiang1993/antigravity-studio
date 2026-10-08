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
 *
 * @param enabled 是否开启跑马灯流光动画
 * @param cornerRadius 卡片圆角，默认 StudioDesignTokens.CornerRadius.card (12.dp)
 * @param strokeWidth 核心流光线条粗细，默认 3.6.dp（清晰饱满）
 * @param glowWidth 外层漫射光晕粗细，默认 8.0.dp（通透霓虹光环）
 * @param primaryColor 跑马灯彗头核心高亮色，默认跟随主题色 MaterialTheme.colorScheme.primary
 * @param accentColor 跑马灯彗尾过渡色，默认跟随主题色弱化 primaryColor.copy(alpha = 0.60f)
 * @param speed 跑马灯恒定巡航线速度，默认统一为 AppTokens.Motion.servingBorderSpeed (200.dp/s)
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
    speed: Dp = AppTokens.Motion.servingBorderSpeed,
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

    // 采用 120 秒平滑连续时钟，速度恒定无视卡片尺寸与周长差异
    val cycleSeconds = 120f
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
        val speedPxPerSec = speed.toPx()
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

        // 流光长度占总周长比例 (约 36% 的大气华丽彗尾，极具视觉存在感)
        val beamRatio = 0.36f
        val totalBeamLength = totalLength * beamRatio
        // 无缝微元切片数 (48 片无缝对接采样，完全杜绝分段色斑与结节)
        val sliceCount = 48
        val sliceLength = totalBeamLength / sliceCount

        val segment = Path()

        onDrawWithContent {
            drawContent()

            if (totalLength <= 0f) return@onDrawWithContent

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

            val distance = elapsedSeconds * speedPxPerSec
            val head = if (totalLength > 0f) ((distance % totalLength) + totalLength) % totalLength else 0f

            // 顺时针同向巡航：所有切片与收口头部统一基于 head 向后展开，杜绝反向独立点
            for (i in 0 until sliceCount) {
                val progress = (i + 1f) / sliceCount
                // 宽动态发光强度：尾部保持清晰可见 (0.12 起步)，向头部强劲加速至 1.0 满格高光
                val intensity = 0.12f + 0.88f * (progress * progress)
                val beamColor = lerp(accentColor, primaryColor, progress)

                val distFromHeadStart = (sliceCount - i) * sliceLength
                val distFromHeadEnd = (sliceCount - 1 - i) * sliceLength

                val startDist = ((head - distFromHeadStart) % totalLength + totalLength) % totalLength
                val endDist = ((head - distFromHeadEnd) % totalLength + totalLength) % totalLength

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

                // 3. 彗核聚焦晶透亮辉 (Crystal Sparkle): 最前端 8 个切片叠加高能晶透白光核心
                if (i >= sliceCount - 8) {
                    val sparkleFactor = (i - (sliceCount - 9f)) / 8f
                    val sparkleAlpha = sparkleFactor * sparkleFactor
                    drawSubPath(
                        startDist = startDist,
                        endDist = endDist,
                        strokeColor = Color.White.copy(alpha = sparkleAlpha * (if (isDark) 0.95f else 0.85f)),
                        width = (coreStrokeWidth * 0.65f).coerceAtLeast(1.8f),
                        cap = StrokeCap.Butt
                    )
                }
            }

            // 4. 彗头极尖圆润收口 (Head Round Cap)，在同一个 head 坐标处绘制圆润饱满的彗头，严格与彗身同向
            val headPos = measure.getPosition(head)
            if (headPos != Offset.Unspecified) {
                // 外层环境微晕圆头
                drawCircle(
                    color = primaryColor.copy(alpha = if (isDark) 0.50f else 0.35f),
                    radius = glowStrokeWidth / 2f,
                    center = headPos
                )
                // 核心实心圆头
                drawCircle(
                    color = primaryColor.copy(alpha = if (isDark) 1.0f else 0.96f),
                    radius = coreStrokeWidth / 2f,
                    center = headPos
                )
                // 彗核晶透亮辉圆点
                drawCircle(
                    color = Color.White.copy(alpha = if (isDark) 0.95f else 0.85f),
                    radius = (coreStrokeWidth * 0.65f).coerceAtLeast(1.8f) / 2f,
                    center = headPos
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
 * 兼容按固定单圈耗时 durationMillis 驱动的重载。
 */
@Composable
fun Modifier.studioMarqueeBorder(
    enabled: Boolean = true,
    cornerRadius: Dp = StudioDesignTokens.CornerRadius.card,
    strokeWidth: Dp = 3.6.dp,
    glowWidth: Dp = 8.0.dp,
    primaryColor: Color = MaterialTheme.colorScheme.primary,
    accentColor: Color = primaryColor.copy(alpha = 0.60f),
    durationMillis: Int,
    fallbackBorderOnReducedMotion: Boolean = false
): Modifier {
    // 假设以标准卡片周长（约 1120dp）为基准换算等效线速度
    val effectiveSpeed = (1120.dp * 1000f / durationMillis.coerceAtLeast(100)).coerceIn(50.dp, 600.dp)
    return studioMarqueeBorder(
        enabled = enabled,
        cornerRadius = cornerRadius,
        strokeWidth = strokeWidth,
        glowWidth = glowWidth,
        primaryColor = primaryColor,
        accentColor = accentColor,
        speed = effectiveSpeed,
        fallbackBorderOnReducedMotion = fallbackBorderOnReducedMotion
    )
}
