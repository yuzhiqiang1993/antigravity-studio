package com.yuzhiqiang.antigravity.ui.screens.overview

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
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
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.ui.theme.isDark
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.components.StatusBadge
import com.yuzhiqiang.antigravity.ui.components.StudioButton
import com.yuzhiqiang.antigravity.ui.components.StudioTonalButton
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.screens.models.ActionSquareIcon
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import antigravity_studio.shared.generated.resources.*
import org.jetbrains.compose.resources.painterResource

@Immutable
data class HostCardData(
    val title: String,
    val subtitle: String? = null,
    val statusLabel: String,
    val statusTone: BadgeTone,
    val desc: String,
    val isProxyActive: Boolean,
    val needsUpdate: Boolean = false,
    val version: String? = null,
    val latestVersion: String? = null,
    val hasVersionUpdate: Boolean = false,
    val versionUpdateUrl: String? = null,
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
    val hostType: com.yuzhiqiang.antigravity.host.model.HostType? = null
)

/**
 * 宿主环境卡片组件 (HostCardItem)：
 * - 遵循 Studio 全套毛玻璃与高光微描边设计系统
 * - 紧凑清晰的信息架构：消除冗余废话，采用通透 Sub-Glass 状态条
 * - 对称规整的操作工具栏，支持 2x2 网格与宽屏弹性排版
 */
@Composable
fun HostCardItem(
    data: HostCardData,
    modifier: Modifier = Modifier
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

    val cardElevation by animateDpAsState(
        targetValue = if (isHovered) StudioGlassTokens.cardElevationHovered else StudioGlassTokens.cardElevation,
        animationSpec = tween(150)
    )

    // 根据宿主类型确定官方专属矢量图标 (来自 antigravity.google 官方字形) 与品牌色彩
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
                Color(0xFF8B5CF6),
                Color(0xFF8B5CF6).copy(alpha = if (isDark) 0.18f else 0.10f)
            )
            com.yuzhiqiang.antigravity.host.model.HostType.IDE -> Triple(
                Res.drawable.ic_host_antigravity_ide,
                tertiaryColor,
                tertiaryColor.copy(alpha = if (isDark) 0.18f else 0.10f)
            )
            null -> when {
                data.title.contains("扩展", ignoreCase = true) || data.title.contains("Plugin", ignoreCase = true) || data.title.contains("Extension", ignoreCase = true) -> Triple(
                    Res.drawable.ic_host_antigravity_extension,
                    Color(0xFF8B5CF6),
                    Color(0xFF8B5CF6).copy(alpha = if (isDark) 0.18f else 0.10f)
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

    val borderColor by androidx.compose.animation.animateColorAsState(
        targetValue = StudioGlassTokens.cleanBorderColor(isDark, isHovered),
        animationSpec = androidx.compose.animation.core.tween(150)
    )

    val cardBg = StudioGlassTokens.cardBackgroundColor(isDark)

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .border(
                width = StudioGlassTokens.borderWidth,
                color = borderColor,
                shape = RoundedCornerShape(14.dp)
            )
            .hoverable(interactionSource),
        shape = RoundedCornerShape(14.dp),
        color = cardBg,
        shadowElevation = 0.dp,
        tonalElevation = 0.dp
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            // 1. Header: 专属图标 + (标题 + 版本药丸胶囊 / 副标题) + 状态徽标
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
                        border = androidx.compose.foundation.BorderStroke(1.dp, hostIconTint.copy(alpha = 0.25f)),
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
                                Surface(
                                    shape = RoundedCornerShape(AppTokens.Radius.pill),
                                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.55f else 0.70f),
                                    border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.5.dp)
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
                                            color = MaterialTheme.colorScheme.onSurfaceVariant
                                        )

                                        if (data.hasVersionUpdate && !data.latestVersion.isNullOrBlank()) {
                                            Box(
                                                modifier = Modifier
                                                    .size(5.dp)
                                                    .clip(CircleShape)
                                                    .background(Color(0xFFEF4444))
                                            )
                                        }
                                    }
                                }
                            }
                        }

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
                    }
                }

                StatusBadge(
                    text = data.statusLabel,
                    tone = data.statusTone
                )
            }

            // 1.5 独立版本更新提示条 (解决头部拥挤，醒目立体红点 + 外部跳转)
            if (data.hasVersionUpdate && !data.latestVersion.isNullOrBlank()) {
                val targetVerText = if (data.latestVersion.startsWith("v", ignoreCase = true)) data.latestVersion else "v${data.latestVersion}"
                val updateInteractionSource = remember { MutableInteractionSource() }
                val isUpdateHovered by updateInteractionSource.collectIsHoveredAsState()

                val bannerBg = if (isDark) {
                    if (isUpdateHovered) Color(0xFF451A1A).copy(alpha = 0.85f) else Color(0xFF3B1E1E).copy(alpha = 0.60f)
                } else {
                    if (isUpdateHovered) Color(0xFFFEE2E2) else Color(0xFFFEF2F2)
                }
                val bannerBorderColor = if (isDark) {
                    if (isUpdateHovered) Color(0xFFEF4444).copy(alpha = 0.65f) else Color(0xFFEF4444).copy(alpha = 0.35f)
                } else {
                    if (isUpdateHovered) Color(0xFFF87171) else Color(0xFFFECACA)
                }
                val bannerTextColor = if (isDark) Color(0xFFFCA5A5) else Color(0xFF991B1B)

                Surface(
                    shape = RoundedCornerShape(AppTokens.Radius.small),
                    color = bannerBg,
                    border = BorderStroke(1.dp, bannerBorderColor),
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(AppTokens.Radius.small))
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
                    Row(
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        // 醒目的立体小红点 (带高光)
                        Box(
                            modifier = Modifier
                                .size(7.dp)
                                .clip(CircleShape)
                                .background(Color(0xFFEF4444)),
                            contentAlignment = Alignment.Center
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(2.5.dp)
                                    .clip(CircleShape)
                                    .background(Color.White.copy(alpha = 0.85f))
                            )
                        }

                        Text(
                            text = s.hostVersionUpdateAvailable(targetVerText),
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.SemiBold
                            ),
                            color = bannerTextColor,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )

                        Spacer(modifier = Modifier.weight(1f))

                        if (data.versionUpdateUrl != null) {
                            Icon(
                                imageVector = Icons.Outlined.ArrowOutward,
                                contentDescription = null,
                                tint = bannerTextColor.copy(alpha = 0.85f),
                                modifier = Modifier.size(13.dp)
                            )
                        }
                    }
                }
            }

            // 2. 核心代理模式状态区 (与卡片本体完全融为一体，间距舒展有呼吸感)
            Box(
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            val dotColor = when {
                                data.needsUpdate -> warningColor
                                data.isProxyActive -> successColor
                                else -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f)
                            }
                            Box(
                                modifier = Modifier
                                    .size(7.dp)
                                    .clip(CircleShape)
                                    .background(dotColor)
                            )
                            Text(
                                text = s.hostProxyMode,
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 12.5.sp
                                ),
                                color = MaterialTheme.colorScheme.onSurface
                            )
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

                    Text(
                        text = data.integrationDetail,
                        style = MaterialTheme.typography.bodySmall.copy(
                            fontSize = 12.sp,
                            lineHeight = 17.sp,
                            fontWeight = if (data.needsUpdate) FontWeight.SemiBold else FontWeight.Normal
                        ),
                        color = if (data.needsUpdate) {
                            if (isDark) Color(0xFFFDE68A) else Color(0xFF92400E) // Amber-800 扎实深琥珀色 (对比度 6.2:1)
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        },
                        maxLines = 3,
                        overflow = TextOverflow.Ellipsis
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

            // 3. 底部操作栏: 主操作按钮 + 重启/启动 + 右侧工具组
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
                        data.needsUpdate -> {
                            StudioButton(
                                text = s.hostUpdateAction,
                                onClick = data.onToggle,
                                enabled = !data.isLoading,
                                isLoading = data.isLoading,
                                icon = Icons.Outlined.Sync
                            )
                        }
                        data.isProxyActive -> {
                            StudioOutlinedButton(
                                text = s.hostDisable,
                                onClick = data.onToggle,
                                enabled = !data.isLoading,
                                isLoading = data.isLoading,
                                customColor = MaterialTheme.colorScheme.primary
                            )
                        }
                        else -> {
                            StudioButton(
                                text = s.hostEnable,
                                onClick = data.onToggle,
                                enabled = !data.isLoading,
                                isLoading = data.isLoading
                            )
                        }
                    }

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

                Row(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (data.onKill != null) {
                        ActionSquareIcon(
                            icon = Icons.Outlined.PowerSettingsNew,
                            contentDescription = data.killLabel ?: s.hostKill,
                            tooltip = data.killLabel ?: s.hostKill,
                            onClick = if (!data.isLoading) data.onKill else null,
                            tint = MaterialTheme.colorScheme.error,
                            containerColor = MaterialTheme.colorScheme.errorContainer.copy(alpha = if (isDark) 0.35f else 0.22f),
                            borderColor = MaterialTheme.colorScheme.error.copy(alpha = 0.35f),
                            size = 32.dp
                        )
                    }

                    ActionSquareIcon(
                        icon = Icons.Outlined.Refresh,
                        contentDescription = s.commonRefresh,
                        onClick = if (!data.isLoading) data.onRefresh else null,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f),
                        borderColor = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f),
                        size = 32.dp
                    )
                }
            }
        }
    }
}
