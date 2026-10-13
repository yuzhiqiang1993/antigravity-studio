package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.animation.*
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.AltRoute
import androidx.compose.material.icons.outlined.AccountCircle
import androidx.compose.material.icons.outlined.BarChart
import androidx.compose.material.icons.outlined.ChevronLeft
import androidx.compose.material.icons.outlined.Dashboard
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Forum
import androidx.compose.material.icons.outlined.Memory
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.*
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.textColors
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.boundsInParent
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.components.tour.LocalSpotlightTourManager
import com.yuzhiqiang.antigravity.ui.components.tour.TourStep
import com.yuzhiqiang.antigravity.ui.components.tour.tourAnchor
import com.yuzhiqiang.antigravity.ui.presentation.AppShellViewModel
import com.yuzhiqiang.antigravity.ui.presentation.NavTab
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlin.time.Duration.Companion.milliseconds

private data class SidebarItem(
    val tab: NavTab,
    val title: String,
    val icon: ImageVector
)

@Composable
fun AppSidebar(
    viewModel: AppShellViewModel,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val tourManager = LocalSpotlightTourManager.current
    val motion = com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion.current
    val currentTab by viewModel.currentTab.collectAsStateWithLifecycle()
    val isCollapsed by viewModel.isSidebarCollapsed.collectAsStateWithLifecycle()

    val mainItems = listOf(
        SidebarItem(NavTab.OVERVIEW, s.navOverview, Icons.Outlined.Dashboard),
        SidebarItem(NavTab.ACCOUNTS, s.navAccounts, Icons.Outlined.AccountCircle),
        SidebarItem(NavTab.MODELS, s.navModels, Icons.Outlined.Memory),
        SidebarItem(NavTab.SESSIONS, s.navSessions, Icons.Outlined.Forum),
        SidebarItem(NavTab.USAGE, s.navUsage, Icons.Outlined.BarChart),
        SidebarItem(NavTab.ACTIVITY, s.navActivity, Icons.Outlined.Description)
    )


    val targetWidth = if (isCollapsed) 72.dp else 228.dp
    val sidebarWidth by animateDpAsState(
        targetValue = targetWidth,
        animationSpec = tween(durationMillis = motion.duration(AppTokens.Motion.durationMedium), easing = FastOutSlowInEasing)
    )

    // 水平内边距平滑过渡，防止折叠瞬间产生边距突变
    val horizontalPadding by animateDpAsState(
        targetValue = if (isCollapsed) 8.dp else 12.dp,
        animationSpec = tween(durationMillis = motion.duration(AppTokens.Motion.durationMedium), easing = FastOutSlowInEasing)
    )

    // Logo 尺寸平滑过渡（64dp <-> 44dp）
    val logoSize by animateDpAsState(
        targetValue = if (isCollapsed) 44.dp else 64.dp,
        animationSpec = tween(durationMillis = motion.duration(AppTokens.Motion.durationMedium), easing = FastOutSlowInEasing)
    )

    // 品牌文字透明度与高度收放动画
    val titleAlpha by animateFloatAsState(
        targetValue = if (isCollapsed) 0f else 1f,
        animationSpec = tween(
            durationMillis = motion.duration(if (isCollapsed) AppTokens.Motion.hover else AppTokens.Motion.containerEnter),
            easing = FastOutSlowInEasing
        )
    )
    val titleHeight by animateDpAsState(
        targetValue = if (isCollapsed) 0.dp else 22.dp,
        animationSpec = tween(durationMillis = motion.duration(AppTokens.Motion.durationMedium), easing = FastOutSlowInEasing)
    )

    val brandGradient = Brush.horizontalGradient(
        colors = listOf(
            MaterialTheme.colorScheme.primary,
            MaterialTheme.colorScheme.tertiary,
            MaterialTheme.colorScheme.secondary
        )
    )

    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val outline = MaterialTheme.colorScheme.outline
    val outlineVariant = MaterialTheme.colorScheme.outlineVariant

    Box(
        modifier = modifier
            .width(sidebarWidth)
            .fillMaxHeight()
            .tourAnchor(TourStep.SIDEBAR_NAV, tourManager)
            .zIndex(10f)
    ) {
        PermanentDrawerSheet(
            modifier = Modifier
                .fillMaxSize()
                .drawBehind {
                    val strokeW = 1.dp.toPx()
                    drawLine(
                        color = if (isDark) outline.copy(alpha = 0.55f) else outlineVariant.copy(alpha = 0.85f),
                        start = Offset(size.width - strokeW / 2, 0f),
                        end = Offset(size.width - strokeW / 2, size.height),
                        strokeWidth = strokeW
                    )
                },
            drawerContainerColor = Color.Transparent,
            drawerShape = RoundedCornerShape(0.dp)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(
                        start = horizontalPadding,
                        end = horizontalPadding,
                        top = 36.dp,
                        bottom = 16.dp
                    ),
                horizontalAlignment = Alignment.CenterHorizontally
            ) {
                // Header: Logo 与品牌标题
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 4.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.Center
                ) {
                    BrandMark(
                        size = logoSize,
                        modifier = Modifier.clickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            onClick = { if (isCollapsed) viewModel.toggleSidebar() }
                        )
                    )

                    if (titleHeight > 0.dp) {
                        Spacer(Modifier.height((titleHeight * 0.35f).coerceAtLeast(0.dp)))
                        Box(
                            modifier = Modifier
                                .height(titleHeight)
                                .graphicsLayer {
                                    alpha = titleAlpha
                                    scaleX = (0.85f + 0.15f * titleAlpha).coerceIn(0f, 1f)
                                    scaleY = (0.85f + 0.15f * titleAlpha).coerceIn(0f, 1f)
                                },
                            contentAlignment = Alignment.Center
                        ) {
                            Text(
                                text = "Antigravity Studio",
                                style = TextStyle(
                                    brush = brandGradient,
                                    fontWeight = FontWeight.Bold,
                                    fontSize = StudioDesignTokens.TextSize.cardTitle,
                                ),
                                maxLines = 1
                            )
                        }
                    }
                }

                Spacer(Modifier.height(18.dp))
                HorizontalDivider(
                    thickness = 1.dp,
                    color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
                )
                Spacer(Modifier.height(12.dp))

                val itemBounds = remember { mutableStateMapOf<NavTab, androidx.compose.ui.geometry.Rect>() }
                val selectedBounds = itemBounds[currentTab]
                var lastMainBounds by remember { mutableStateOf<androidx.compose.ui.geometry.Rect?>(null) }
                SideEffect { if (selectedBounds != null) lastMainBounds = selectedBounds }
                val indicatorBounds = selectedBounds ?: lastMainBounds
                val indicatorY = animateFloatAsState(indicatorBounds?.top ?: 0f, motion.spatial(), label = "sidebarSelectionY")
                val indicatorHeight = animateFloatAsState(indicatorBounds?.height ?: 0f, motion.spatial(), label = "sidebarSelectionHeight")
                val indicatorAlpha = animateFloatAsState(if (selectedBounds != null) 1f else 0f,
                    tween(motion.duration(AppTokens.Motion.interaction)), label = "sidebarSelectionAlpha")
                val indicatorColor = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.65f else 0.85f)
                // 主导航条目列表 (M3 NavigationDrawerItem)
                Column(
                    modifier = Modifier.fillMaxWidth().drawBehind {
                        drawRoundRect(indicatorColor.copy(alpha = indicatorColor.alpha * indicatorAlpha.value),
                            topLeft = Offset(0f, indicatorY.value),
                            size = androidx.compose.ui.geometry.Size(size.width, indicatorHeight.value),
                            cornerRadius = androidx.compose.ui.geometry.CornerRadius(10.dp.toPx()))
                    },
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    mainItems.forEach { item ->
                        val anchorStep = when (item.tab) {
                            NavTab.OVERVIEW -> TourStep.SIDEBAR_OVERVIEW
                            NavTab.ACCOUNTS -> TourStep.SIDEBAR_ACCOUNTS
                            NavTab.MODELS -> TourStep.SIDEBAR_MODELS
                            NavTab.SESSIONS -> TourStep.SIDEBAR_SESSIONS
                            NavTab.USAGE -> TourStep.SIDEBAR_USAGE
                            NavTab.ACTIVITY -> TourStep.SIDEBAR_ACTIVITY
                            else -> null
                        }
                        val itemModifier = if (anchorStep != null) {
                            Modifier.tourAnchor(anchorStep, tourManager)
                        } else Modifier

                        AppSidebarDrawerItem(
                            item = item,
                            selected = currentTab == item.tab,
                            isCollapsed = isCollapsed,
                            onClick = { viewModel.selectTab(item.tab) },
                            modifier = itemModifier.onGloballyPositioned { itemBounds[item.tab] = it.boundsInParent() },
                            drawSelection = false
                        )
                    }
                }

                Spacer(Modifier.weight(1f))

                // 底部轻量内存指示（展开时可见，让用户清晰感知真实极简占用）
                AnimatedVisibility(
                    visible = !isCollapsed,
                    enter = fadeIn(animationSpec = tween(AppTokens.Motion.navigationEnter)),
                    exit = fadeOut(animationSpec = tween(AppTokens.Motion.navigationExit))
                ) {
                    var memorySnapshot by remember { mutableStateOf(com.yuzhiqiang.antigravity.ui.presentation.RuntimeMemoryTracker.currentSnapshot()) }
                    LaunchedEffect(Unit) {
                        while (isActive) {
                            delay(5000.milliseconds)
                            memorySnapshot = com.yuzhiqiang.antigravity.ui.presentation.RuntimeMemoryTracker.currentSnapshot()
                        }
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(6.dp))
                            .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f))
                            .padding(horizontal = 10.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(6.dp)
                                    .clip(CircleShape)
                                    .background(MaterialTheme.colorScheme.primary)
                            )
                            Text(
                                text = "RAM: ${memorySnapshot.usedMb} MB",
                                style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Medium),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                        Text(
                            text = "${(memorySnapshot.usageRatio * 100).toInt()}%",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.outline
                        )
                    }
                }
                Spacer(Modifier.height(6.dp))

                // 底部设置条目
                HorizontalDivider(
                    thickness = 1.dp,
                    color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
                )
                Spacer(Modifier.height(8.dp))

                val hasUpdateBadge by viewModel.hasNewVersionBadge.collectAsStateWithLifecycle()

                AppSidebarDrawerItem(
                    item = SidebarItem(NavTab.SETTINGS, s.navSettings, Icons.Outlined.Settings),
                    selected = currentTab == NavTab.SETTINGS,
                    isCollapsed = isCollapsed,
                    showBadge = hasUpdateBadge,
                    onClick = { viewModel.selectTab(NavTab.SETTINGS) },
                    modifier = Modifier.tourAnchor(TourStep.SIDEBAR_SETTINGS, tourManager)
                )
            }
        }

        // 贴边折叠/展开浮动手柄
        SidebarUnifiedEdgeHandle(
            isCollapsed = isCollapsed,
            onClick = { viewModel.toggleSidebar() },
            modifier = Modifier
                .align(Alignment.TopEnd)
                .zIndex(20f)
        )
    }
}

/**
 * 封装 M3 NavigationDrawerItem 并支持平滑的展开/折叠自适应过渡
 */
@Composable
private fun AppSidebarDrawerItem(
    item: SidebarItem,
    selected: Boolean,
    isCollapsed: Boolean,
    showBadge: Boolean = false,
    drawSelection: Boolean = true,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val itemShape = RoundedCornerShape(10.dp)
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    NavigationDrawerItem(
        icon = {
            StudioTooltip(
                text = item.title,
                enabled = isCollapsed,
                positioning = TooltipAnchorPosition.Right
            ) {
                Box {
                    Icon(
                        imageVector = item.icon,
                        contentDescription = item.title,
                        modifier = Modifier.size(AppTokens.Size.navigationItemIconSize)
                    )
                    if (showBadge) {
                        Box(
                            modifier = Modifier
                                .size(AppTokens.Size.statusDot)
                                .align(Alignment.TopEnd)
                                .offset(x = 2.dp, y = (-2).dp)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.error)
                        )
                    }
                }
            }
        },
        label = {
            AnimatedVisibility(
                visible = !isCollapsed,
                enter = fadeIn(animationSpec = tween(AppTokens.Motion.navigationEnter)) + expandHorizontally(),
                exit = fadeOut(animationSpec = tween(AppTokens.Motion.navigationExit))
            ) {
                Text(
                    text = item.title,
                    style = MaterialTheme.typography.titleMedium.copy(
                        fontSize = StudioDesignTokens.TextSize.body,
                        fontWeight = if (selected) FontWeight.Bold else FontWeight.SemiBold
                    ),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        },
        selected = selected,
        onClick = onClick,
        modifier = modifier
            .fillMaxWidth()
            .height(AppTokens.Size.navigationItemHeight)
            .pointerHoverIcon(PointerIcon.Hand),
        shape = itemShape,
        colors = NavigationDrawerItemDefaults.colors(
            selectedContainerColor = if (drawSelection) MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.65f else 0.85f) else Color.Transparent,
            unselectedContainerColor = Color.Transparent,
            selectedIconColor = MaterialTheme.colorScheme.primary,
            unselectedIconColor = MaterialTheme.textColors.primary,
            selectedTextColor = MaterialTheme.colorScheme.primary,
            unselectedTextColor = MaterialTheme.textColors.primary
        )
    )
}

/**
 * 统一贴边折叠/展开把手（带旋转与位移动效）
 */
@Composable
private fun SidebarUnifiedEdgeHandle(
    isCollapsed: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val s = strings()

    val handleOffsetX = animateDpAsState(
        targetValue = if (isCollapsed) 20.dp else 0.dp,
        animationSpec = tween(durationMillis = com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion.current.duration(AppTokens.Motion.durationMedium), easing = FastOutSlowInEasing)
    )
    val handleOffsetY = 36.dp

    val iconRotation = animateFloatAsState(
        targetValue = if (isCollapsed) 180f else 0f,
        animationSpec = tween(durationMillis = com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion.current.duration(AppTokens.Motion.durationMedium), easing = FastOutSlowInEasing)
    )

    val bg by animateColorAsState(
        targetValue = if (isHovered) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface,
        animationSpec = tween(AppTokens.Motion.hover)
    )
    val borderCol by animateColorAsState(
        targetValue = if (isHovered) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant,
        animationSpec = tween(AppTokens.Motion.hover)
    )
    val iconTint by animateColorAsState(
        targetValue = if (isHovered) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
        animationSpec = tween(AppTokens.Motion.hover)
    )

    val shape = if (isCollapsed) {
        RoundedCornerShape(topEnd = 6.dp, bottomEnd = 6.dp, topStart = 0.dp, bottomStart = 0.dp)
    } else {
        RoundedCornerShape(topStart = 6.dp, bottomStart = 6.dp, topEnd = 0.dp, bottomEnd = 0.dp)
    }

    Surface(
        modifier = modifier
            .offset { IntOffset(handleOffsetX.value.roundToPx(), handleOffsetY.roundToPx()) }
            .size(width = 22.dp, height = 28.dp)
            .clip(shape)
            .hoverable(interactionSource = interactionSource)
            .pointerHoverIcon(PointerIcon.Hand)
            .clickable(
                interactionSource = interactionSource,
                indication = null,
                onClick = onClick
            ),
        shape = shape,
        color = bg,
        border = BorderStroke(1.dp, borderCol),
        shadowElevation = if (isHovered) 2.dp else 1.dp
    ) {
        StudioTooltip(
            text = if (isCollapsed) s.sidebarExpand else s.sidebarCollapse,
            positioning = if (isCollapsed) TooltipAnchorPosition.Right else TooltipAnchorPosition.Left
        ) {
            Box(
                modifier = Modifier.fillMaxSize(),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Outlined.ChevronLeft,
                    contentDescription = if (isCollapsed) s.sidebarExpand else s.sidebarCollapse,
                    tint = iconTint,
                    modifier = Modifier
                        .size(16.dp)
                        .graphicsLayer { rotationZ = iconRotation.value }
                )
            }
        }
    }
}
