package com.yuzhiqiang.antigravity.ui.components.tour

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.foundation.focusable
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathOperation
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import kotlin.math.roundToInt

/**
 * 全屏暗色遮罩 + 弹性挖孔动画 + 动态多区域镂空 + 自适应防溢出气泡卡片的新手引导蒙层组件
 */
@Composable
fun SpotlightTourOverlay(
    manager: SpotlightTourManager,
    onComplete: () -> Unit
) {
    if (!manager.isActive) return

    val s = strings()
    val density = LocalDensity.current
    val currentStep = manager.currentStep
    val targetRect = manager.anchors[currentStep]
    val associatedStep = currentStep.associatedSidebarStep
    val associatedRect = associatedStep?.let { manager.anchors[it] }

    // 桌面端全屏键盘快捷键监听
    val focusRequester = remember { FocusRequester() }
    LaunchedEffect(manager.isActive) {
        if (manager.isActive) {
            focusRequester.requestFocus()
        }
    }

    // 维持上一次有效的目标 Rect，消除页面刚切换且组件未完成布局时的 (0,0) 飞梭抖动
    var lastValidRect by remember { mutableStateOf<Rect?>(null) }
    LaunchedEffect(targetRect) {
        if (targetRect != null && targetRect.width > 0 && targetRect.height > 0) {
            lastValidRect = targetRect
        }
    }
    val activeTargetRect = targetRect ?: lastValidRect

    // 挖孔平滑弹性动画 Spec（镜头对焦般灵动轻快）
    val cutoutSpringSpec = spring<Float>(
        dampingRatio = 0.82f,
        stiffness = Spring.StiffnessMediumLow
    )

    val defaultPadding = with(density) { 6.dp.toPx() }
    val animatedLeft by animateFloatAsState(
        targetValue = (activeTargetRect?.left ?: 0f) - defaultPadding,
        animationSpec = cutoutSpringSpec
    )
    val animatedTop by animateFloatAsState(
        targetValue = (activeTargetRect?.top ?: 0f) - defaultPadding,
        animationSpec = cutoutSpringSpec
    )
    val animatedRight by animateFloatAsState(
        targetValue = (activeTargetRect?.right ?: 0f) + defaultPadding,
        animationSpec = cutoutSpringSpec
    )
    val animatedBottom by animateFloatAsState(
        targetValue = (activeTargetRect?.bottom ?: 0f) + defaultPadding,
        animationSpec = cutoutSpringSpec
    )

    // 呼吸脉冲光晕动画
    val infiniteTransition = rememberInfiniteTransition()
    val pulseAlpha by infiniteTransition.animateFloat(
        initialValue = 0.45f,
        targetValue = 0.95f,
        animationSpec = infiniteRepeatable(
            animation = tween(1000, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        )
    )

    val primaryColor = MaterialTheme.colorScheme.primary

    // 动态卡片高度测量持有（避免硬编码 220dp 导致小屏幕/长文本脱节）
    var actualBubbleHeightPx by remember { mutableStateOf(0f) }

    BoxWithConstraints(
        modifier = Modifier
            .fillMaxSize()
            .focusRequester(focusRequester)
            .focusable()
            .onKeyEvent { keyEvent ->
                if (keyEvent.type == KeyEventType.KeyDown) {
                    when (keyEvent.key) {
                        Key.Escape -> {
                            manager.skipTour(onComplete)
                            true
                        }
                        Key.DirectionRight, Key.Enter, Key.Spacebar -> {
                            manager.nextStep(onComplete)
                            true
                        }
                        Key.DirectionLeft -> {
                            manager.prevStep()
                            true
                        }
                        else -> false
                    }
                } else false
            }
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null
            ) {
                // 仅消费背景点击，阻断穿透到底层；避免误触全屏跳步
            }
    ) {
        val screenWidthPx = constraints.maxWidth.toFloat()
        val screenHeightPx = constraints.maxHeight.toFloat()

        // 1. 全局暗色遮罩与多区域镂空挖孔 Canvas
        Canvas(modifier = Modifier.fillMaxSize()) {
            val screenPath = Path().apply {
                addRect(Rect(0f, 0f, size.width, size.height))
            }

            var combinedCutoutPath = Path()
            val hasTarget = targetRect != null && targetRect.width > 0 && targetRect.height > 0

            if (hasTarget) {
                // 主聚焦目标挖孔
                val mainCutout = Path().apply {
                    addRoundRect(
                        RoundRect(
                            left = animatedLeft,
                            top = animatedTop,
                            right = animatedRight,
                            bottom = animatedBottom,
                            cornerRadius = CornerRadius(14.dp.toPx(), 14.dp.toPx())
                        )
                    )
                }
                combinedCutoutPath = mainCutout

                // 若处于阶段二且关联了左侧导航 Tab，则同时镂空左侧对应的导航 Tab
                if (associatedRect != null && associatedRect.width > 0 && associatedRect.height > 0) {
                    val sidePadding = with(density) { 4.dp.toPx() }
                    val sideCutout = Path().apply {
                        addRoundRect(
                            RoundRect(
                                left = associatedRect.left - sidePadding,
                                top = associatedRect.top - sidePadding,
                                right = associatedRect.right + sidePadding,
                                bottom = associatedRect.bottom + sidePadding,
                                cornerRadius = CornerRadius(10.dp.toPx(), 10.dp.toPx())
                            )
                        )
                    }
                    combinedCutoutPath = Path.combine(
                        operation = PathOperation.Union,
                        path1 = combinedCutoutPath,
                        path2 = sideCutout
                    )
                }

                // 统一全屏差集镂空
                val finalMaskPath = Path.combine(
                    operation = PathOperation.Difference,
                    path1 = screenPath,
                    path2 = combinedCutoutPath
                )
                drawPath(path = finalMaskPath, color = Color.Black.copy(alpha = 0.72f))

                // 绘制主目标高亮呼吸边框
                drawRoundRect(
                    color = primaryColor.copy(alpha = pulseAlpha),
                    topLeft = Offset(animatedLeft, animatedTop),
                    size = Size(animatedRight - animatedLeft, animatedBottom - animatedTop),
                    cornerRadius = CornerRadius(14.dp.toPx(), 14.dp.toPx()),
                    style = Stroke(width = 2.5.dp.toPx())
                )

                // 绘制关联侧边栏导航项的高亮呼吸边框
                if (associatedRect != null && associatedRect.width > 0 && associatedRect.height > 0) {
                    val sidePadding = with(density) { 4.dp.toPx() }
                    val sLeft = associatedRect.left - sidePadding
                    val sTop = associatedRect.top - sidePadding
                    val sRight = associatedRect.right + sidePadding
                    val sBottom = associatedRect.bottom + sidePadding

                    drawRoundRect(
                        color = primaryColor.copy(alpha = pulseAlpha * 0.85f),
                        topLeft = Offset(sLeft, sTop),
                        size = Size(sRight - sLeft, sBottom - sTop),
                        cornerRadius = CornerRadius(10.dp.toPx(), 10.dp.toPx()),
                        style = Stroke(width = 2.dp.toPx())
                    )
                }
            } else {
                drawRect(color = Color.Black.copy(alpha = 0.72f))
            }
        }

        // 2. 指向性气泡卡片 (Coach Mark Card)
        val isSidePlacement = currentStep.isSidePlacement
        val bubbleWidthDp = 350.dp
        val bubbleWidthPx = with(density) { bubbleWidthDp.toPx() }
        val bubbleEstimatedHeightPx = if (actualBubbleHeightPx > 0f) actualBubbleHeightPx else with(density) { 220.dp.toPx() }
        val screenPaddingPx = with(density) { 16.dp.toPx() }

        val hasTarget = targetRect != null && targetRect.width > 0 && targetRect.height > 0
        val showArrow: Boolean
        val targetBubbleOffsetX: Float
        val targetBubbleOffsetY: Float
        val isTopPlacement: Boolean

        val targetArrowOffsetX: Float
        val targetArrowOffsetY: Float

        if (hasTarget) {
            showArrow = true
            if (isSidePlacement) {
                isTopPlacement = false
                val minX = screenPaddingPx
                val maxX = (screenWidthPx - bubbleWidthPx - screenPaddingPx).coerceAtLeast(minX)
                targetBubbleOffsetX = (animatedRight + with(density) { 18.dp.toPx() }).coerceIn(minX, maxX)

                // 侧边放置时：气泡中心垂直对齐目标中心，并严格约束在视口内（彻底解决底部裁剪与崩溃问题）
                val targetCenterY = animatedTop + (animatedBottom - animatedTop) / 2f
                val desiredY = targetCenterY - (bubbleEstimatedHeightPx / 2f)
                val minY = screenPaddingPx
                val maxY = (screenHeightPx - bubbleEstimatedHeightPx - screenPaddingPx).coerceAtLeast(minY)
                targetBubbleOffsetY = desiredY.coerceIn(minY, maxY)

                // 箭头动态跟随目标中心在气泡中的相对位置
                targetArrowOffsetX = with(density) { (-14).dp.toPx() }
                val minArrowY = with(density) { 20.dp.toPx() }
                val maxArrowY = (bubbleEstimatedHeightPx - with(density) { 36.dp.toPx() }).coerceAtLeast(minArrowY)
                targetArrowOffsetY = (targetCenterY - targetBubbleOffsetY - with(density) { 8.dp.toPx() })
                    .coerceIn(minArrowY, maxArrowY)
            } else {
                // 页面内放置：计算下方可用空间
                val spaceBelow = screenHeightPx - animatedBottom
                if (spaceBelow < bubbleEstimatedHeightPx + with(density) { 24.dp.toPx() }) {
                    // 下方空间不足，自动向上翻转（如宿主卡片网格）
                    isTopPlacement = true
                    val minY = screenPaddingPx
                    val desiredTopY = animatedTop - bubbleEstimatedHeightPx - with(density) { 16.dp.toPx() }
                    targetBubbleOffsetY = desiredTopY.coerceAtLeast(minY)
                } else {
                    isTopPlacement = false
                    val minY = screenPaddingPx
                    val maxY = (screenHeightPx - bubbleEstimatedHeightPx - screenPaddingPx).coerceAtLeast(minY)
                    targetBubbleOffsetY = (animatedBottom + with(density) { 16.dp.toPx() }).coerceIn(minY, maxY)
                }

                val minX = screenPaddingPx
                val maxX = (screenWidthPx - bubbleWidthPx - screenPaddingPx).coerceAtLeast(minX)
                targetBubbleOffsetX = (animatedLeft + with(density) { 20.dp.toPx() })
                    .coerceIn(minX, maxX)

                val targetCenterX = animatedLeft + (animatedRight - animatedLeft) / 2f
                val minArrowX = with(density) { 24.dp.toPx() }
                val maxArrowX = (bubbleWidthPx - with(density) { 36.dp.toPx() }).coerceAtLeast(minArrowX)
                targetArrowOffsetX = (targetCenterX - targetBubbleOffsetX - with(density) { 8.dp.toPx() })
                    .coerceIn(minArrowX, maxArrowX)
                targetArrowOffsetY = if (isTopPlacement) (bubbleEstimatedHeightPx - with(density) { 2.dp.toPx() }) else with(density) { (-14).dp.toPx() }
            }
        } else {
            // 目标锚点暂未就绪或未挂载时的优雅居中兜底展示（彻底杜绝黑屏卡死）
            showArrow = false
            isTopPlacement = false
            val minX = screenPaddingPx
            val maxX = (screenWidthPx - bubbleWidthPx - screenPaddingPx).coerceAtLeast(minX)
            targetBubbleOffsetX = ((screenWidthPx - bubbleWidthPx) / 2f).coerceIn(minX, maxX)

            val minY = screenPaddingPx
            val maxY = (screenHeightPx - bubbleEstimatedHeightPx - screenPaddingPx).coerceAtLeast(minY)
            targetBubbleOffsetY = ((screenHeightPx - bubbleEstimatedHeightPx) / 2f).coerceIn(minY, maxY)

            targetArrowOffsetX = 0f
            targetArrowOffsetY = 0f
        }

        // 气泡平滑滑动动画（让步骤切换时卡片和箭头轻快滑入）
        val bubbleSpringSpec = spring<Float>(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
        val animatedBubbleX by animateFloatAsState(targetBubbleOffsetX, bubbleSpringSpec)
        val animatedBubbleY by animateFloatAsState(targetBubbleOffsetY, bubbleSpringSpec)
        val animatedArrowX by animateFloatAsState(targetArrowOffsetX, bubbleSpringSpec)
        val animatedArrowY by animateFloatAsState(targetArrowOffsetY, bubbleSpringSpec)

        Box(
            modifier = Modifier
                .offset { IntOffset(animatedBubbleX.roundToInt(), animatedBubbleY.roundToInt()) }
                .width(bubbleWidthDp)
                .onSizeChanged { size ->
                    if (size.height > 0) {
                        actualBubbleHeightPx = size.height.toFloat()
                    }
                }
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null
                ) {
                    // 阻止气泡内部点击冒泡穿透
                }
        ) {
            // 气泡指示三角小箭头
            if (showArrow) {
                Canvas(
                    modifier = Modifier
                        .size(16.dp)
                        .offset { IntOffset(animatedArrowX.roundToInt(), animatedArrowY.roundToInt()) }
                ) {
                    val arrowPath = Path().apply {
                        if (isSidePlacement) {
                            // 朝左的三角箭头
                            moveTo(size.width, 0f)
                            lineTo(0f, size.height / 2f)
                            lineTo(size.width, size.height)
                            close()
                        } else if (isTopPlacement) {
                            // 朝下的三角箭头（当气泡翻转到上方时）
                            moveTo(0f, 0f)
                            lineTo(size.width, 0f)
                            lineTo(size.width / 2f, size.height)
                            close()
                        } else {
                            // 朝上的三角箭头（常规下方停靠）
                            moveTo(size.width / 2f, 0f)
                            lineTo(0f, size.height)
                            lineTo(size.width, size.height)
                            close()
                        }
                    }
                    drawPath(
                        path = arrowPath,
                        color = Color.White
                    )
                }
            }

                // 气泡卡片主体（纯白高对比度，确保在暗色遮罩上极具可读性）
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = Color.White,
                    shadowElevation = 14.dp,
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(AppTokens.Spacing.card),
                        verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.sm)
                    ) {
                        // 步骤指示标与跳过按钮
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            // 步骤徽章（如 1 / 10）
                            Surface(
                                shape = RoundedCornerShape(AppTokens.Radius.pill),
                                color = MaterialTheme.colorScheme.primaryContainer
                            ) {
                                Text(
                                    text = "${currentStep.order} / ${TourStep.entries.size}",
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.Bold,
                                    color = MaterialTheme.colorScheme.onPrimaryContainer,
                                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 3.dp)
                                )
                            }

                            TextButton(
                                onClick = { manager.skipTour(onComplete) }
                            ) {
                                Text(
                                    text = s.onboardingSkip,
                                    style = MaterialTheme.typography.labelMedium,
                                    color = StudioThemeColors.TourTextMuted
                                )
                            }
                        }

                        // 步骤内容平滑过渡动画（微向上淡入滑入）
                        AnimatedContent(
                            targetState = currentStep,
                            transitionSpec = {
                                (fadeIn(tween(220)) + slideInVertically(tween(220)) { 10 })
                                    .togetherWith(fadeOut(tween(140)))
                            },
                            label = "tour_step_content"
                        ) { step ->
                            val (stepTitle, stepDesc) = when (step) {
                                TourStep.SIDEBAR_OVERVIEW -> s.tourStep1Title to s.tourStep1Desc
                                TourStep.SIDEBAR_ACCOUNTS -> s.tourStep2Title to s.tourStep2Desc
                                TourStep.SIDEBAR_MODELS -> s.tourStep3Title to s.tourStep3Desc
                                TourStep.SIDEBAR_USAGE -> s.tourStep4Title to s.tourStep4Desc
                                TourStep.SIDEBAR_ACTIVITY -> s.tourStep5Title to s.tourStep5Desc
                                TourStep.SIDEBAR_SESSIONS -> s.tourStepSessionsSidebarTitle to s.tourStepSessionsSidebarDesc
                                TourStep.SIDEBAR_SETTINGS -> s.tourStep6Title to s.tourStep6Desc
                                TourStep.OVERVIEW_HERO_PROXY -> s.tourStep7Title to s.tourStep7Desc
                                TourStep.OVERVIEW_HOST_GRID -> s.tourStep8Title to s.tourStep8Desc
                                TourStep.ACCOUNTS_MANAGE -> s.tourStep9Title to s.tourStep9Desc
                                TourStep.MODELS_MANAGE -> s.tourStep10Title to s.tourStep10Desc
                                TourStep.USAGE_PANEL -> s.tourStep11Title to s.tourStep11Desc
                                TourStep.ACTIVITY_PANEL -> s.tourStep12Title to s.tourStep12Desc
                                TourStep.SESSIONS_PANEL -> s.tourStepSessionsPanelTitle to s.tourStepSessionsPanelDesc
                                TourStep.SETTINGS_PANEL -> s.tourStep13Title to s.tourStep13Desc
                                TourStep.ABOUT_REOPEN_CARD -> s.tourStep14Title to s.tourStep14Desc
                            }

                            Column(
                                verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs)
                            ) {
                                // 标题
                                Text(
                                    text = stepTitle,
                                    style = MaterialTheme.typography.titleMedium,
                                    fontWeight = FontWeight.Bold,
                                    color = StudioThemeColors.TourTextPrimary
                                )

                                // 详细说明文字
                                Text(
                                    text = stepDesc,
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = StudioThemeColors.TourTextSecondary,
                                    lineHeight = 20.sp
                                )
                            }
                        }

                        Spacer(modifier = Modifier.size(4.dp))

                        // 底部操作按钮
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            if (currentStep.order > 1) {
                                TextButton(
                                    onClick = { manager.prevStep() }
                                ) {
                                    Text(
                                        text = s.onboardingPrev,
                                        color = StudioThemeColors.TourTextSecondary
                                    )
                                }
                            } else {
                                Spacer(modifier = Modifier.width(1.dp))
                            }

                            Button(
                                onClick = { manager.nextStep(onComplete) },
                                shape = RoundedCornerShape(AppTokens.Radius.medium),
                                colors = ButtonDefaults.buttonColors(
                                    containerColor = MaterialTheme.colorScheme.primary,
                                    contentColor = Color.White
                                )
                            ) {
                                Row(
                                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    if (currentStep.order == TourStep.entries.size) {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            modifier = Modifier.size(16.dp)
                                        )
                                        Text(s.onboardingFinish, fontWeight = FontWeight.Bold)
                                    } else {
                                        Text(s.onboardingNext, fontWeight = FontWeight.SemiBold)
                                        Icon(
                                            imageVector = Icons.AutoMirrored.Filled.ArrowForward,
                                            contentDescription = null,
                                            modifier = Modifier.size(14.dp)
                                        )
                                    }
                            }
                        }
                    }
                }
            }
        }
    }
}
