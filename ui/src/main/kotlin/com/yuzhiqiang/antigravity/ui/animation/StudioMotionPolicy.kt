package com.yuzhiqiang.antigravity.ui.animation

import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.snap
import androidx.compose.animation.core.spring
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf

@Immutable
data class StudioMotionPolicy(
    val reduceMotion: Boolean = false,
    val windowVisible: Boolean = true,
    val windowFocused: Boolean = true
) {
    val animate: Boolean get() = !reduceMotion && windowVisible
    val repeat: Boolean get() = animate && windowFocused

    fun duration(millis: Int): Int = if (animate) millis else 0

    fun <T> spatial(): FiniteAnimationSpec<T> = if (animate) {
        spring(dampingRatio = Spring.DampingRatioNoBouncy, stiffness = Spring.StiffnessMedium)
    } else snap()
}

val LocalStudioMotion = staticCompositionLocalOf { StudioMotionPolicy() }
