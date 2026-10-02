package com.yuzhiqiang.antigravity.ui.animation

import androidx.compose.animation.*
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.clearAndSetSemantics
import com.yuzhiqiang.antigravity.ui.theme.AppTokens

@Composable
fun <T> StudioPageTransition(
    targetState: T,
    modifier: Modifier = Modifier,
    order: (T) -> Int = { 0 },
    contentKey: (T) -> Any? = { it },
    content: @Composable (T) -> Unit
) {
    val motion = LocalStudioMotion.current
    val distance = with(LocalDensity.current) { AppTokens.Motion.navigationOffset.roundToPx() }
    AnimatedContent(
        targetState = targetState,
        modifier = modifier,
        contentKey = contentKey,
        transitionSpec = {
            val direction = if (order(targetState) >= order(initialState)) 1 else -1
            val offset = if (motion.animate) distance * direction else 0
            (fadeIn(tween(motion.duration(AppTokens.Motion.navigationEnter))) +
                slideInHorizontally(motion.spatial()) { offset }).togetherWith(
                fadeOut(tween(motion.duration(AppTokens.Motion.navigationExit))) +
                    slideOutHorizontally(motion.spatial()) { -offset }
            ).using(SizeTransform(clip = true, sizeAnimationSpec = { _, _ -> motion.spatial() }))
        },
        label = "pageTransition"
    ) { page ->
        Box(Modifier.studioInputEnabled(contentKey(page) == contentKey(targetState))) { content(page) }
    }
}

/** Outgoing content stays drawable, but cannot handle input or accessibility actions. */
internal fun Modifier.studioInputEnabled(enabled: Boolean): Modifier = if (enabled) this else {
    this.clearAndSetSemantics { }
        .onPreviewKeyEvent { true }
        .pointerInput(Unit) {
            awaitPointerEventScope {
                while (true) awaitPointerEvent(PointerEventPass.Initial).changes.forEach { it.consume() }
            }
        }
}
