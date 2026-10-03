package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.lazy.LazyItemScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.IntOffset
import com.yuzhiqiang.antigravity.ui.theme.AppTokens

/**
 * 拓扑左右两侧卡片（左侧宿主卡片、右侧会话卡片）通用的增减淡入淡出与位置重排动画修饰符
 */
fun LazyItemScope.animateTopologyCard(baseModifier: Modifier = Modifier): Modifier =
    baseModifier.animateItem(
        fadeInSpec = tween<Float>(AppTokens.Motion.durationMedium, easing = LinearOutSlowInEasing),
        fadeOutSpec = tween<Float>(AppTokens.Motion.durationShort, easing = FastOutLinearInEasing),
        placementSpec = tween<IntOffset>(AppTokens.Motion.durationLong, easing = FastOutSlowInEasing)
    )
