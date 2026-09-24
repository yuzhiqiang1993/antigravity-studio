package com.yuzhiqiang.antigravity.ui.screens.overview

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
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import antigravity_studio.shared.generated.resources.*
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.ui.animation.studioRotating
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.components.StatusBadge
import com.yuzhiqiang.antigravity.ui.components.StudioButton
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.components.StudioTonalButton
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.screens.models.ActionSquareIcon
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import com.yuzhiqiang.antigravity.ui.theme.isDark
import kotlinx.coroutines.delay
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
    val hostType: com.yuzhiqiang.antigravity.host.model.HostType? = null
)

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
    val s = com.yuzhiqiang.antigravity.i18n.strings()
    val isDark = MaterialTheme.isDark
    val warningColor = AppStatusColors.warning
    val successColor = AppStatusColors.success
    val primaryColor = MaterialTheme.colorScheme.primary
    val tertiaryColor = MaterialTheme.colorScheme.tertiary
    val secondaryColor = MaterialTheme.colorScheme.secondary

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    // 1. 串行入场动效（由外部串行控制器统一调度 isVisible 时序，消除内部并发竞态）
    val animAlpha by animateFloatAsState(
        targetValue = if (isVisible) 1f else 0f,
        animationSpec = tween(
            durationMillis = 240,
            easing = AppTokens.Motion.fastOutSlowIn
        ),
        label = "HostCardAlpha"
    )

    val animOffsetY by animateDpAsState(
        targetValue = if (isVisible) 0.dp else 18.dp,
        animationSpec = tween(
            durationMillis = 240,
            easing = AppTokens.Motion.fastOutSlowIn
        ),
        label = "HostCardOffsetY"
    )

    val animScale by animateFloatAsState(
        targetValue = if (isVisible) 1f else 0.96f,
        animationSpec = tween(
            durationMillis = 240,
            easing = AppTokens.Motion.fastOutSlowIn
        ),
        label = "HostCardScale"
    )

    // 2. 悬浮物理升沉动效 (Hover Lift & Shadow)
    val hoverLift by animateDpAsState(
        targetValue = if (isHovered) (-2).dp else 0.dp,
        animationSpec = tween(150),
        label = "HostCardHoverLift"
    )

    val cardElevation by animateDpAsState(
        targetValue = if (isHovered) StudioGlassTokens.cardElevationHovered else StudioGlassTokens.cardElevation,
        animationSpec = tween(150),
        label = "HostCardElevation"
    )

    // 根据宿主类型确定官方专属矢量图标与品牌色彩
    val (hostDrawableRes, hostIconTint, hostIconBg) = remember(data.hostType, data.title, isDark, primaryColor, tertiaryColor, secondaryColor) {
        when (data.hostType) {
            com.yuzhiqiang.antigravity.host.model.HostType.APP -> Triple(
                Res.drawable.ic_host_antigravity_app,
                primaryColor,
                primaryColor.copy(alpha = if (isDark) 0.18f else 0.10f)
            )
            com.yuzhiqiang.antigravity.host.model.HostType.CLI -> Triple(
                Res.drawable.ic_host_antigravity_cli,
                secondaryColor,
                secondaryColor.copy(alpha = if (isDark) 0.18f else 0.10f)
            )
            com.yuzhiqiang.antigravity.host.model.HostType.EXTENSION -> Triple(
                Res.drawable.ic_host_antigravity_extension,
                StudioThemeColors.HostExtension,
                StudioThemeColors.HostExtension.copy(alpha = if (isDark) 0.18f else 0.10f)
            )
            com.yuzhiqiang.antigravity.host.model.HostType.IDE -> Triple(
                Res.drawable.ic_host_antigravity_ide,
                tertiaryColor,
                tertiaryColor.copy(alpha = if (isDark) 0.18f else 0.10f)
            )
            null -> when {
                data.title.contains("扩展", ignoreCase = true) || data.title.contains("Plugin", ignoreCase = true) || data.title.contains("Extension", ignoreCase = true) -> Triple(
                    Res.drawable.ic_host_antigravity_extension,
                    StudioThemeColors.HostExtension,
                    StudioThemeColors.HostExtension.copy(alpha = if (isDark) 0.18f else 0.10f)
                )
                data.title.contains("IDE", ignoreCase = true) -> Triple(
                    Res.drawable.ic_host_antigravity_ide,
                    tertiaryColor,
                    tertiaryColor.copy(alpha = if (isDark) 0.18f else 0.10f)
                )
                data.title.contains("App", ignoreCase = true) || data.title.contains("2.0", ignoreCase = true) -> Triple(
                    Res.drawable.ic_host_antigravity_app,
                    primaryColor,
                    primaryColor.copy(alpha = if (isDark) 0.18f else 0.10f)
                )
                else -> Triple(
                    Res.drawable.ic_host_antigravity_cli,
                    secondaryColor,
                    secondaryColor.copy(alpha = if (isDark) 0.18f else 0.10f)
                )
            }
        }
    }

    val borderColor by animateColorAsState(
        targetValue = StudioGlassTokens.cleanBorderColor(isDark, isHovered),
        animationSpec = tween(150),
        label = "HostCardBorderColor"
    )

    val cardBg = StudioGlassTokens.cardBackgroundColor(isDark)

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .graphicsLayer {
                alpha = animAlpha
                translationY = (animOffsetY + hoverLift).toPx()
                scaleX = animScale
                scaleY = animScale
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
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 15.sp
                                ),
                                color = MaterialTheme.colorScheme.onSurface,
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
                                    animationSpec = tween(150),
                                    label = "HostVersionPillBg"
                                )

                                val versionBorderColor by animateColorAsState(
                                    targetValue = if (isVersionHovered && targetOfficialUrl != null) {
                                        MaterialTheme.colorScheme.primary.copy(alpha = 0.50f)
                                    } else {
                                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.40f)
                                    },
                                    animationSpec = tween(150),
                                    label = "HostVersionPillBorder"
                                )

                                val versionTextColor by animateColorAsState(
                                    targetValue = if (isVersionHovered && targetOfficialUrl != null) {
                                        MaterialTheme.colorScheme.primary
                                    } else {
                                        MaterialTheme.colorScheme.onSurfaceVariant
                                    },
                                    animationSpec = tween(150),
                                    label = "HostVersionTextColor"
                                )

                                StudioTooltip(
                                    text = if (targetOfficialUrl != null) s.hostOpenOfficialPageTooltip else null,
                                    enabled = targetOfficialUrl != null
                                ) {
                                    Surface(
                                        shape = RoundedCornerShape(AppTokens.Radius.pill),
                                        color = versionBg,
                                        border = BorderStroke(0.5.dp, versionBorderColor),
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
                                                            DesktopPlatformService.openBrowser(targetOfficialUrl)
                                                        }
                                                } else Modifier
                                            )
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(3.dp),
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                        ) {
                                            Text(
                                                text = if (data.version.startsWith("v", ignoreCase = true)) data.version else "v${data.version}",
                                                maxLines = 1,
                                                softWrap = false,
                                                style = MaterialTheme.typography.labelSmall.copy(
                                                    fontSize = 11.sp,
                                                    fontWeight = FontWeight.SemiBold,
                                                    fontFamily = FontFamily.Monospace
                                                ),
                                                color = versionTextColor
                                            )

                                            if (targetOfficialUrl != null) {
                                                Icon(
                                                    imageVector = Icons.Outlined.OpenInNew,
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
                                            fontSize = 11.5.sp
                                        ),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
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
                                        animationSpec = tween(150),
                                        label = "UpdatePillBg"
                                    )
                                    val pillBorderColor by animateColorAsState(
                                        targetValue = if (isUpdateHovered) {
                                            accentColor.copy(alpha = if (isDark) 0.50f else 0.35f)
                                        } else {
                                            accentColor.copy(alpha = if (isDark) 0.25f else 0.16f)
                                        },
                                        animationSpec = tween(150),
                                        label = "UpdatePillBorder"
                                    )

                                    Surface(
                                        shape = RoundedCornerShape(AppTokens.Radius.pill),
                                        color = pillBg,
                                        border = BorderStroke(0.6.dp, pillBorderColor),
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
                                                    DesktopPlatformService.openBrowser(url)
                                                }
                                            }
                                    ) {
                                        Text(
                                            text = s.hostVersionUpdateAvailable(targetVerText),
                                            style = MaterialTheme.typography.labelSmall.copy(
                                                fontSize = 11.sp,
                                                fontWeight = FontWeight.SemiBold
                                            ),
                                            color = accentColor,
                                            maxLines = 1,
                                            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp)
                                        )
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
                                    .size(7.dp)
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
                                    fontSize = 11.5.sp,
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

                    StatusBadge(
                        text = when {
                            data.needsUpdate -> s.hostStatusNeedsUpdate
                            data.isProxyActive -> s.hostStatusActive
                            else -> s.hostStatusInactive
                        },
                        tone = when {
                            data.needsUpdate -> BadgeTone.WARNING
                            data.isProxyActive -> BadgeTone.SUCCESS
                            else -> BadgeTone.NEUTRAL
                        },
                        showDot = false
                    )
                }
            }

            // 自定义路径小提示（若有）
            if (!data.customPath.isNullOrBlank()) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Icon(
                        Icons.Outlined.Folder,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.size(13.dp)
                    )
                    Text(
                        text = data.customPath,
                        style = MaterialTheme.typography.bodySmall.copy(
                            fontSize = 11.sp,
                            fontFamily = FontFamily.Monospace
                        ),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }

            // 弹性占位：将操作栏推至底部，在不同文本行数下保证卡片绝对等高且按钮统一底对齐
            Spacer(modifier = Modifier.weight(1f))

            // 3. 底部操作栏: 主操作 (重启/打开) + 辅助配置 (接入/恢复直连) + 右侧工具组
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    when {
                        // 场景 A: 配置待更新
                        data.needsUpdate -> {
                            StudioButton(
                                text = s.hostUpdateAction,
                                onClick = data.onToggle,
                                enabled = !data.isLoading,
                                isLoading = data.isLoading,
                                icon = Icons.Outlined.Sync
                            )
                        }

                        // 场景 B: 已接入代理态 -> 高频主操作优先 (重启/打开/复制启动命令)，配置操作作为辅助
                        data.isProxyActive -> {
                            if (data.onAction != null && data.actionLabel != null) {
                                StudioButton(
                                    text = data.actionLabel,
                                    onClick = data.onAction,
                                    enabled = !data.isLoading,
                                    isLoading = false
                                )
                            }

                            StudioOutlinedButton(
                                text = s.hostDisable,
                                onClick = data.onToggle,
                                enabled = !data.isLoading,
                                isLoading = data.isLoading,
                                customColor = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                            )
                        }

                        // 场景 C: 未接入代理态 (官方直连) -> 一键接入作为主操作，启动作为辅助
                        else -> {
                            StudioButton(
                                text = s.hostEnable,
                                onClick = data.onToggle,
                                enabled = !data.isLoading,
                                isLoading = data.isLoading
                            )

                            if (data.onAction != null && data.actionLabel != null) {
                                StudioTonalButton(
                                    text = data.actionLabel,
                                    onClick = data.onAction,
                                    enabled = !data.isLoading,
                                    isLoading = false
                                )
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

                Row(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (data.onKill != null) {
                        ActionSquareIcon(
                            icon = Icons.Outlined.PowerSettingsNew,
                            contentDescription = s.hostQuitTooltip,
                            tooltip = s.hostQuitTooltip,
                            onClick = if (!data.isLoading) data.onKill else null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.55f else 0.70f),
                            borderColor = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f),
                            size = 32.dp
                        )
                    }

                    ActionSquareIcon(
                        icon = Icons.Outlined.Refresh,
                        contentDescription = s.commonRefresh,
                        onClick = if (!data.isLoading && !data.isRefreshing) data.onRefresh else null,
                        iconModifier = Modifier.studioRotating(data.isRefreshing),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.55f else 0.70f),
                        borderColor = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f),
                        size = 32.dp
                    )
                }
            }
        }
    }
}
