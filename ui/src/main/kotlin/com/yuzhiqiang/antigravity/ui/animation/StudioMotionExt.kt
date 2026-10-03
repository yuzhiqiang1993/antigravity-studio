package com.yuzhiqiang.antigravity.ui.animation

import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.theme.AppTokens

/**
 * 通用流光扫光 Modifier（共享 Brush 版本，推荐大盘与复杂骨架屏使用）
 */
fun Modifier.studioShimmer(
    brush: Brush,
    shape: Shape = RoundedCornerShape(4.dp)
): Modifier = this.clip(shape).background(brush)

/**
 * 通用高级流光扫光 Modifier（独立单组件便捷版本）
 */
@Composable
fun Modifier.studioShimmer(
    shape: Shape = RoundedCornerShape(4.dp),
    isDark: Boolean = MaterialTheme.colorScheme.surface.luminance() < 0.5f,
    durationMillis: Int = AppTokens.Motion.durationShimmer
): Modifier {
    val brush = rememberStudioShimmerBrush(isDark = isDark, durationMillis = durationMillis)
    return this.studioShimmer(brush = brush, shape = shape)
}

/**
 * 匀速旋转动画 Modifier (适用于刷新按钮、加载指示器)
 */
@Composable
fun Modifier.studioRotating(
    isRotating: Boolean,
    durationMillis: Int = AppTokens.Motion.durationRotate
): Modifier {
    if (!isRotating || !LocalStudioMotion.current.repeat) return this

    val transition = rememberInfiniteTransition(label = "studio_rotating_transition")
    val angle = transition.animateFloat(
        initialValue = 0f,
        targetValue = 360f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = durationMillis, easing = LinearEasing),
            repeatMode = RepeatMode.Restart
        ),
        label = "studio_rotating_angle"
    )

    return this.graphicsLayer { rotationZ = angle.value }
}

/**
 * 呼吸微脉冲动效 Modifier (适用于活跃状态点、正在使用的徽标等)
 */
@Composable
fun Modifier.studioPulse(
    isPulsing: Boolean,
    minScale: Float = 0.95f,
    maxScale: Float = 1.05f,
    durationMillis: Int = AppTokens.Motion.pulse
): Modifier {
    if (!isPulsing || !LocalStudioMotion.current.repeat) return this

    val transition = rememberInfiniteTransition(label = "studio_pulse_transition")
    val scale = transition.animateFloat(
        initialValue = minScale,
        targetValue = maxScale,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = durationMillis, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "studio_pulse_scale"
    )

    return this.graphicsLayer { scaleX = scale.value; scaleY = scale.value }
}
