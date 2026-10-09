package com.yuzhiqiang.antigravity.ui.screens.overview

import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import antigravity_studio.shared.generated.resources.*
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.components.StatusBadge
import com.yuzhiqiang.antigravity.ui.components.StudioButton
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.components.StudioSwitch
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.ui.theme.textColors
import org.jetbrains.compose.resources.painterResource

@Immutable
data class HostCardData(
    val title: String,
    val subtitle: String? = null,
    val statusLabel: String,
    val statusTone: BadgeTone,
    val desc: String,
    val isProxyActive: Boolean,
    val isInstalled: Boolean = true,
    val needsUpdate: Boolean = false,
    val version: String? = null,
    val latestVersion: String? = null,
    val hasVersionUpdate: Boolean = false,
    val versionUpdateUrl: String? = null,
    val officialUrl: String? = null,
    val configuredEndpoint: String? = null,
    val targetEndpoint: String? = null,
    val integrationDetail: String,
    val onToggle: () -> Unit,
    val actionLabel: String? = null,
    val onAction: (() -> Unit)? = null,
    val onRefresh: () -> Unit,
    val onConfigurePath: (() -> Unit)? = null,
    val onKill: (() -> Unit)? = null,
    val killLabel: String? = null,
    val customPath: String? = null,
    val isLoading: Boolean = false,
    val isRefreshing: Boolean = false,
    val rolloutPercent: Int? = null,
    val hostType: com.yuzhiqiang.antigravity.domain.model.host.HostType? = null
) {
    val isStagedRollout: Boolean
        get() = rolloutPercent != null && rolloutPercent < 100
}

/**
 * 宿主环境卡片组件 (HostCardItem)：
 * - 遵循 Studio 全套毛玻璃与高光微描边设计系统
 * - 支持错落入场动效 (Staggered Cascade Entrance) 与 Hover 物理悬浮微升沉
 * - 深度重构代理状态嵌板 (Sub-surface Plate)，消除双 Badge 视觉干扰与生硬排版
 * - 优化操作按钮层级与高频交互，右下角刷新按钮具备平滑 360° 自转动量反馈
 */
@Composable
fun HostCardItem(
    data: HostCardData,
    modifier: Modifier = Modifier,
    isVisible: Boolean = true
) {
    val platform = LocalDesktopPlatform.current
    val s = com.yuzhiqiang.antigravity.ui.i18n.strings()
    val isDark = MaterialTheme.isDark
    val warningColor = AppStatusColors.warning
    val successColor = AppStatusColors.success
    val primaryColor = MaterialTheme.colorScheme.primary
    val tertiaryColor = MaterialTheme.colorScheme.tertiary
    val secondaryColor = MaterialTheme.colorScheme.secondary

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    // 1. 串行入场动效（由外部串行控制器统一调度 isVisible 时序，消除内部并发竞态）
    val animAlpha = animateFloatAsState(
        targetValue = if (isVisible) 1f else 0f,
        animationSpec = tween(
            durationMillis = AppTokens.Motion.cardEnter,
            easing = AppTokens.Motion.fastOutSlowIn
        ),
        label = "HostCardAlpha"
    )

    val animOffsetY = animateDpAsState(
        targetValue = if (isVisible) 0.dp else 18.dp,
        animationSpec = tween(
            durationMillis = AppTokens.Motion.cardEnter,
            easing = AppTokens.Motion.fastOutSlowIn
        ),
        label = "HostCardOffsetY"
    )

    val animScale = animateFloatAsState(
        targetValue = if (isVisible) 1f else 0.96f,
        animationSpec = tween(
            durationMillis = AppTokens.Motion.cardEnter,
            easing = AppTokens.Motion.fastOutSlowIn
        ),
        label = "HostCardScale"
    )

    // 2. 悬浮物理升沉动效 (Hover Lift & Shadow)
    val hoverLift = animateDpAsState(
        targetValue = if (isHovered) (-2).dp else 0.dp,
        animationSpec = tween(AppTokens.Motion.hover),
        label = "HostCardHoverLift"
    )

    val cardElevation by animateDpAsState(
        targetValue = if (isHovered) StudioGlassTokens.cardElevationHovered else StudioGlassTokens.cardElevation,
        animationSpec = tween(AppTokens.Motion.hover),
        label = "HostCardElevation"
    )

    // 根据宿主类型确定官方专属矢量图标与品牌色彩
    val (hostDrawableRes, hostIconTint, hostIconBg) = remember(data.hostType, data.title, isDark) {
        when (data.hostType) {
            com.yuzhiqiang.antigravity.domain.model.host.HostType.APP -> {
                val color = StudioThemeColors.hostBrandColor(com.yuzhiqiang.antigravity.domain.model.host.HostType.APP, isDark)
                Triple(
                    Res.drawable.ic_host_antigravity_app,
                    color,
                    color.copy(alpha = if (isDark) 0.18f else 0.10f)
                )
            }
            com.yuzhiqiang.antigravity.domain.model.host.HostType.CLI -> {
                val color = StudioThemeColors.hostBrandColor(com.yuzhiqiang.antigravity.domain.model.host.HostType.CLI, isDark)
                Triple(
                    Res.drawable.ic_host_antigravity_cli,
                    color,
                    color.copy(alpha = if (isDark) 0.18f else 0.10f)
                )
            }
            com.yuzhiqiang.antigravity.domain.model.host.HostType.EXTENSION -> {
                val color = StudioThemeColors.hostBrandColor(com.yuzhiqiang.antigravity.domain.model.host.HostType.EXTENSION, isDark)
                Triple(
                    Res.drawable.ic_host_antigravity_extension,
                    color,
                    color.copy(alpha = if (isDark) 0.18f else 0.10f)
                )
            }
            com.yuzhiqiang.antigravity.domain.model.host.HostType.IDE -> {
                val color = StudioThemeColors.hostBrandColor(com.yuzhiqiang.antigravity.domain.model.host.HostType.IDE, isDark)
                Triple(
                    Res.drawable.ic_host_antigravity_ide,
                    color,
                    color.copy(alpha = if (isDark) 0.18f else 0.10f)
                )
            }
            null -> when {
                data.title.contains("扩展", ignoreCase = true) || data.title.contains("Plugin", ignoreCase = true) || data.title.contains("Extension", ignoreCase = true) -> {
                    val color = StudioThemeColors.hostBrandColor(com.yuzhiqiang.antigravity.domain.model.host.HostType.EXTENSION, isDark)
                    Triple(
                        Res.drawable.ic_host_antigravity_extension,
                        color,
                        color.copy(alpha = if (isDark) 0.18f else 0.10f)
                    )
                }
                data.title.contains("IDE", ignoreCase = true) -> {
                    val color = StudioThemeColors.hostBrandColor(com.yuzhiqiang.antigravity.domain.model.host.HostType.IDE, isDark)
                    Triple(
                        Res.drawable.ic_host_antigravity_ide,
                        color,
                        color.copy(alpha = if (isDark) 0.18f else 0.10f)
                    )
                }
                data.title.contains("App", ignoreCase = true) || data.title.contains("2.0", ignoreCase = true) -> {
                    val color = StudioThemeColors.hostBrandColor(com.yuzhiqiang.antigravity.domain.model.host.HostType.APP, isDark)
                    Triple(
                        Res.drawable.ic_host_antigravity_app,
                        color,
                        color.copy(alpha = if (isDark) 0.18f else 0.10f)
                    )
                }
                else -> {
                    val color = StudioThemeColors.hostBrandColor(com.yuzhiqiang.antigravity.domain.model.host.HostType.CLI, isDark)
                    Triple(
                        Res.drawable.ic_host_antigravity_cli,
                        color,
                        color.copy(alpha = if (isDark) 0.18f else 0.10f)
                    )
                }
            }
        }
    }

    val borderColor by animateColorAsState(
        targetValue = StudioGlassTokens.cleanBorderColor(isDark, isHovered),
        animationSpec = tween(AppTokens.Motion.hover),
        label = "HostCardBorderColor"
    )

    val cardBg = StudioGlassTokens.cardBackgroundColor(isDark)

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .graphicsLayer {
                alpha = animAlpha.value
                translationY = (animOffsetY.value + hoverLift.value).toPx()
                scaleX = animScale.value
                scaleY = animScale.value
            }
            .border(
                width = StudioGlassTokens.borderWidth,
                color = borderColor,
                shape = RoundedCornerShape(14.dp)
            )
            .hoverable(interactionSource),
        shape = RoundedCornerShape(14.dp),
        color = cardBg,
        shadowElevation = cardElevation,
        tonalElevation = 0.dp
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            // 1. Header: 专属图标 + (标题 + 版本药丸胶囊 / 副标题) + 状态徽标 (运行中带呼吸指示灯)
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Row(
                    modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Surface(
                        shape = RoundedCornerShape(10.dp),
                        color = hostIconBg,
                        border = BorderStroke(1.dp, hostIconTint.copy(alpha = 0.25f)),
                        modifier = Modifier.size(40.dp)
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Icon(
                                painter = painterResource(hostDrawableRes),
                                contentDescription = null,
                                tint = hostIconTint,
                                modifier = Modifier.size(22.dp)
                            )
                        }
                    }

                    Column(
                        modifier = Modifier.weight(1f, fill = false),
                        verticalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Text(
                                text = data.title,
                                modifier = Modifier.weight(1f, fill = false),
                                style = MaterialTheme.typography.titleMedium.copy(
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = StudioDesignTokens.TextSize.cardTitle
                                ),
                                color = MaterialTheme.textColors.primary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )

                            if (!data.version.isNullOrBlank()) {
                                val targetOfficialUrl = data.officialUrl ?: data.hostType?.officialUrl ?: data.versionUpdateUrl
                                val versionInteractionSource = remember { MutableInteractionSource() }
                                val isVersionHovered by versionInteractionSource.collectIsHoveredAsState()

                                val versionBg by animateColorAsState(
                                    targetValue = if (isVersionHovered && targetOfficialUrl != null) {
                                        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.85f else 0.95f)
                                    } else {
                                        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.55f else 0.70f)
                                    },
                                    animationSpec = tween(AppTokens.Motion.hover),
                                    label = "HostVersionPillBg"
                                )

                                val versionBorderColor by animateColorAsState(
                                    targetValue = if (isVersionHovered && targetOfficialUrl != null) {
                                        MaterialTheme.colorScheme.primary.copy(alpha = 0.50f)
                                    } else {
                                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.40f)
                                    },
                                    animationSpec = tween(AppTokens.Motion.hover),
                                    label = "HostVersionPillBorder"
                                )

                                val versionTextColor by animateColorAsState(
                                    targetValue = if (isVersionHovered && targetOfficialUrl != null) {
                                        MaterialTheme.colorScheme.primary
                                    } else {
                                        MaterialTheme.colorScheme.onSurfaceVariant
                                    },
                                    animationSpec = tween(AppTokens.Motion.hover),
                                    label = "HostVersionTextColor"
                                )

                                StudioTooltip(
                                    text = if (targetOfficialUrl != null) s.hostOpenOfficialPageTooltip else null,
                                    enabled = targetOfficialUrl != null
                                ) {
                                    Surface(
                                        shape = RoundedCornerShape(AppTokens.Radius.pill),
                                        color = versionBg,
                                        border = BorderStroke(1.dp, versionBorderColor),
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(AppTokens.Radius.pill))
                                            .then(
                                                if (targetOfficialUrl != null) {
                                                    Modifier
                                                        .hoverable(versionInteractionSource)
                                                        .pointerHoverIcon(PointerIcon.Hand)
                                                        .clickable(
                                                            interactionSource = versionInteractionSource,
                                                            indication = null
                                                        ) {
                                                            platform.openBrowser(targetOfficialUrl)
                                                        }
                                                } else Modifier
                                            )
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                        ) {
                                            Text(
                                                text = if (data.version.startsWith("v", ignoreCase = true)) data.version else "v${data.version}",
                                                maxLines = 1,
                                                softWrap = false,
                                                style = MaterialTheme.typography.labelSmall.copy(
                                                    fontSize = StudioDesignTokens.TextSize.micro,
                                                    fontWeight = FontWeight.SemiBold,
                                                    fontFamily = FontFamily.Monospace
                                                ),
                                                color = versionTextColor
                                            )

                                            if (targetOfficialUrl != null) {
                                                Icon(
                                                    imageVector = Icons.AutoMirrored.Outlined.OpenInNew,
                                                    contentDescription = null,
                                                    tint = versionTextColor.copy(alpha = if (isVersionHovered) 0.90f else 0.50f),
                                                    modifier = Modifier.size(10.dp)
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }

                        // 副标题与新版本升级微胶囊（优雅融入 Header，彻底消除破坏卡片排版的大横条）
                        if (!data.subtitle.isNullOrBlank() || (data.hasVersionUpdate && !data.latestVersion.isNullOrBlank())) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                if (!data.subtitle.isNullOrBlank()) {
                                    Text(
                                        text = data.subtitle,
                                        style = MaterialTheme.typography.bodySmall.copy(
                                            fontSize = StudioDesignTokens.TextSize.bodySmall
                                        ),
                                        color = MaterialTheme.textColors.secondary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }

                                if (data.hasVersionUpdate && !data.latestVersion.isNullOrBlank()) {
                                    val targetVerText = if (data.latestVersion.startsWith("v", ignoreCase = true)) data.latestVersion else "v${data.latestVersion}"
                                    val updateInteractionSource = remember { MutableInteractionSource() }
                                    val isUpdateHovered by updateInteractionSource.collectIsHoveredAsState()

                                    val accentColor = primaryColor
                                    val pillBg by animateColorAsState(
                                        targetValue = if (isUpdateHovered) {
                                            accentColor.copy(alpha = if (isDark) 0.20f else 0.12f)
                                        } else {
                                            accentColor.copy(alpha = if (isDark) 0.10f else 0.06f)
                                        },
                                        animationSpec = tween(AppTokens.Motion.hover),
                                        label = "UpdatePillBg"
                                    )
                                    val pillBorderColor by animateColorAsState(
                                        targetValue = if (isUpdateHovered) {
                                            accentColor.copy(alpha = if (isDark) 0.50f else 0.35f)
                                        } else {
                                            accentColor.copy(alpha = if (isDark) 0.25f else 0.16f)
                                        },
                                        animationSpec = tween(AppTokens.Motion.hover),
                                        label = "UpdatePillBorder"
                                    )

                                    val pillContent = @Composable {
                                        Surface(
                                            shape = RoundedCornerShape(AppTokens.Radius.pill),
                                            color = pillBg,
                                            border = BorderStroke(1.dp, pillBorderColor),
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(AppTokens.Radius.pill))
                                                .hoverable(updateInteractionSource)
                                                .pointerHoverIcon(if (data.versionUpdateUrl != null) PointerIcon.Hand else PointerIcon.Default)
                                                .clickable(
                                                    enabled = data.versionUpdateUrl != null,
                                                    interactionSource = updateInteractionSource,
                                                    indication = null
                                                ) {
                                                    data.versionUpdateUrl?.let { url ->
                                                        platform.openBrowser(url)
                                                    }
                                                }
                                        ) {
                                            Text(
                                                text = s.hostVersionUpdateAvailable(targetVerText, data.rolloutPercent),
                                                style = MaterialTheme.typography.labelSmall.copy(
                                                    fontSize = StudioDesignTokens.TextSize.micro,
                                                    fontWeight = FontWeight.SemiBold
                                                ),
                                                color = accentColor,
                                                maxLines = 1,
                                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp)
                                            )
                                        }
                                    }

                                    val stagedRolloutPercent = data.rolloutPercent
                                    if (data.isStagedRollout && stagedRolloutPercent != null) {
                                        StudioTooltip(
                                            text = s.hostVersionStagedRolloutTooltip(stagedRolloutPercent)
                                        ) {
                                            pillContent()
                                        }
                                    } else {
                                        pillContent()
                                    }
                                }
                            }
                        }
                    }
                }

                StatusBadge(
                    text = data.statusLabel,
                    tone = data.statusTone,
                    pulse = (data.statusTone == BadgeTone.SUCCESS)
                )
            }

            // 2. 核心代理模式状态嵌板 (Sub-surface Glass Plate: 清晰层次、消除双 Badge 杂乱感)
            Surface(
                shape = RoundedCornerShape(10.dp),
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.50f),
                border = BorderStroke(
                    1.dp,
                    MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.30f else 0.40f)
                ),
                modifier = Modifier.fillMaxWidth()
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        modifier = Modifier.weight(1f).padding(end = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        val dotColor = when {
                            data.needsUpdate -> warningColor
                            data.isProxyActive -> successColor
                            else -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                        }

                        // 状态微光指示槽
                        Box(
                            modifier = Modifier
                                .size(22.dp)
                                .clip(CircleShape)
                                .background(dotColor.copy(alpha = if (isDark) 0.16f else 0.12f)),
                            contentAlignment = Alignment.Center
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(8.dp)
                                    .clip(CircleShape)
                                    .background(dotColor)
                            )
                        }

                        Column(
                            modifier = Modifier.weight(1f),
                            verticalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Text(
                                text = s.hostProxyMode,
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 12.sp
                                ),
                                color = MaterialTheme.colorScheme.onSurface
                            )

                            Text(
                                text = data.integrationDetail,
                                style = MaterialTheme.typography.bodySmall.copy(
                                    fontSize = 12.sp,
                                    lineHeight = 16.sp,
                                    fontWeight = if (data.needsUpdate) FontWeight.SemiBold else FontWeight.Normal
                                ),
                                color = if (data.needsUpdate) {
                                    warningColor
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f)
                                },
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    Spacer(modifier = Modifier.width(8.dp))

                    if (data.needsUpdate) {
                        StudioButton(
                            text = s.hostUpdateAction,
                            onClick = data.onToggle,
                            enabled = !data.isLoading,
                            isLoading = data.isLoading,
                            icon = Icons.Outlined.Sync
                        )
                    } else {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            if (data.isLoading) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(16.dp),
                                    strokeWidth = 2.dp,
                                    color = MaterialTheme.colorScheme.primary
                                )
                            }
                            StudioSwitch(
                                checked = data.isProxyActive,
                                onCheckedChange = { data.onToggle() },
                                enabled = !data.isLoading && data.isInstalled
                            )
                        }
                    }
                }
            }

            // 自定义路径小提示（若有，点击可直接打开修改）
            if (!data.customPath.isNullOrBlank()) {
                val pathInteractionSource = remember { MutableInteractionSource() }
                val isPathHovered by pathInteractionSource.collectIsHoveredAsState()

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    modifier = Modifier
                        .clip(RoundedCornerShape(4.dp))
                        .then(
                            if (data.onConfigurePath != null) {
                                Modifier
                                    .hoverable(pathInteractionSource)
                                    .pointerHoverIcon(PointerIcon.Hand)
                                    .clickable(
                                        interactionSource = pathInteractionSource,
                                        indication = null
                                    ) { data.onConfigurePath.invoke() }
                            } else Modifier
                        )
                ) {
                    Icon(
                        Icons.Outlined.Folder,
                        contentDescription = null,
                        tint = if (isPathHovered && data.onConfigurePath != null) primaryColor else MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = data.customPath,
                        style = MaterialTheme.typography.bodySmall.copy(
                            fontSize = StudioDesignTokens.TextSize.micro,
                            fontFamily = FontFamily.Monospace,
                            fontWeight = if (isPathHovered && data.onConfigurePath != null) FontWeight.SemiBold else FontWeight.Normal
                        ),
                        color = if (isPathHovered && data.onConfigurePath != null) primaryColor else MaterialTheme.textColors.tertiary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }

            // 弹性占位：将操作栏推至底部，在不同文本行数下保证卡片绝对等高且按钮统一底对齐
            Spacer(modifier = Modifier.weight(1f))

            // 3. 底部操作栏: 统一右对齐的按钮操作组 (刷新、关闭进程、主操作)
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End)
            ) {
                // 1. 刷新状态按钮 (所有卡片均有)
                StudioOutlinedButton(
                    text = s.commonRefresh,
                    icon = Icons.Outlined.Refresh,
                    onClick = data.onRefresh,
                    enabled = !data.isLoading && !data.isRefreshing,
                    isLoading = data.isRefreshing
                )

                // 2. 关闭进程按钮 (仅运行态宿主展示，带微红警示描边)
                if (data.onKill != null) {
                    StudioOutlinedButton(
                        text = s.hostQuitTooltip,
                        icon = Icons.Outlined.PowerSettingsNew,
                        onClick = data.onKill,
                        enabled = !data.isLoading,
                        isDestructive = true
                    )
                }

                // 3. 核心主操作按钮 (重启 / 启动 / 复制启动命令 / 配置路径)
                val isCli = data.hostType == com.yuzhiqiang.antigravity.domain.model.host.HostType.CLI
                val isActionEnabled = when {
                    data.isLoading -> false
                    isCli -> data.isProxyActive
                    else -> true
                }

                if (data.onAction != null && data.actionLabel != null) {
                    if (isCli && !data.isProxyActive) {
                        StudioTooltip(text = s.hostCliLaunchCommandRequiresIntegration) {
                            StudioButton(
                                text = data.actionLabel,
                                onClick = data.onAction,
                                enabled = false,
                                isLoading = false
                            )
                        }
                    } else {
                        StudioButton(
                            text = data.actionLabel,
                            onClick = data.onAction,
                            enabled = isActionEnabled,
                            isLoading = false
                        )
                    }
                } else if (data.onConfigurePath != null && data.statusLabel == s.hostStatusNotInstalled) {
                    StudioOutlinedButton(
                        text = s.hostConfigurePath,
                        onClick = data.onConfigurePath,
                        enabled = !data.isLoading,
                        isLoading = false
                    )
                }
            }
        }
    }
}
