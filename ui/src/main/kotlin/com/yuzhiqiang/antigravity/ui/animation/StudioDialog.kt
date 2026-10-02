package com.yuzhiqiang.antigravity.ui.animation

import androidx.compose.animation.core.MutableTransitionState
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.tween
import androidx.compose.animation.core.rememberTransition
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.yuzhiqiang.antigravity.ui.theme.AppTokens

private val LocalDialogVisibility = compositionLocalOf<MutableTransitionState<Boolean>?> { null }

/** Retains a closing dialog until its exit transition completes. Business callbacks run immediately. */
@Composable
fun <T : Any> StudioDialogHost(value: T?, content: @Composable (T) -> Unit) {
    var retained by remember { mutableStateOf(value) }
    SideEffect { if (value != null) retained = value }
    val visibility = remember { MutableTransitionState(false) }
    visibility.targetState = value != null
    if (visibility.currentState || visibility.targetState || !visibility.isIdle) {
        val displayed = value ?: retained
        if (displayed != null) {
            CompositionLocalProvider(LocalDialogVisibility provides visibility) { key(displayed) { content(displayed) } }
        }
    } else {
        SideEffect { retained = null }
    }
}

@Composable
fun StudioDialogHost(visible: Boolean, content: @Composable () -> Unit) {
    StudioDialogHost(value = Unit.takeIf { visible }) { content() }
}

@Composable
fun StudioDialog(
    onDismissRequest: () -> Unit,
    properties: DialogProperties = DialogProperties(),
    content: @Composable () -> Unit
) {
    val visibility = LocalDialogVisibility.current
    Dialog(onDismissRequest = { if (visibility?.targetState != false) onDismissRequest() }, properties = properties) {
        StudioDialogContent(content)
    }
}

@Composable
internal fun StudioDialogContent(content: @Composable () -> Unit) {
    val motion = LocalStudioMotion.current
    val visibility = LocalDialogVisibility.current ?: remember { MutableTransitionState(false).apply { targetState = true } }
    val transition = rememberTransition(visibility, label = "dialogVisibility")
    val alpha = transition.animateFloat(
        transitionSpec = { tween(motion.duration(if (targetState) AppTokens.Motion.containerEnter else AppTokens.Motion.containerExit)) },
        label = "dialogAlpha"
    ) { if (it) 1f else 0f }
    val scale = transition.animateFloat(
        transitionSpec = { tween(motion.duration(if (targetState) AppTokens.Motion.containerEnter else AppTokens.Motion.containerExit)) },
        label = "dialogScale"
    ) { if (it || !motion.animate) 1f else 0.97f }
    Box(
        Modifier.graphicsLayer {
            this.alpha = alpha.value
            scaleX = scale.value
            scaleY = scale.value
        }.studioInputEnabled(visibility.targetState),
        propagateMinConstraints = true
    ) {
        // A nested dialog has an independent lifecycle.
        CompositionLocalProvider(LocalDialogVisibility provides null, content = content)
    }
}
