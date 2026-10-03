package com.yuzhiqiang.antigravity.ui.screens.overview

import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import androidx.compose.foundation.BorderStroke
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.components.StudioButton
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark

/**
 * 零宿主环境启航面板 (HostOnboardingPanel):
 * 当用户机器上尚未检测到任何已安装宿主时展示，引导用户前往官方下载或手动接入。
 */
@Composable
fun HostOnboardingPanel(
    onDownloadOfficial: () -> Unit,
    onExploreAll: () -> Unit,
    onConfigurePath: () -> Unit,
    onCopyCliCommand: () -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.isDark
    val primaryColor = MaterialTheme.colorScheme.primary

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val cardBg = StudioGlassTokens.cardBackgroundColor(isDark)
    val borderColor by animateColorAsState(
        targetValue = StudioGlassTokens.cleanBorderColor(isDark, isHovered),
        animationSpec = tween(AppTokens.Motion.hover),
        label = "OnboardingBorderColor"
    )

    val hoverLift by animateDpAsState(
        targetValue = if (isHovered) (-2).dp else 0.dp,
        animationSpec = tween(AppTokens.Motion.hover),
        label = "OnboardingHoverLift"
    )
    val hoverElevation by animateDpAsState(
        targetValue = if (isHovered) 4.dp else 0.dp,
        animationSpec = tween(AppTokens.Motion.hover),
        label = "OnboardingHoverElevation"
    )

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 8.dp)
            .offset { IntOffset(0, hoverLift.roundToPx()) }
            .hoverable(interactionSource),
        shape = RoundedCornerShape(16.dp),
        color = cardBg,
        border = BorderStroke(StudioGlassTokens.borderWidth, borderColor),
        shadowElevation = hoverElevation,
        tonalElevation = 0.dp
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(28.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                Surface(
                    shape = RoundedCornerShape(12.dp),
                    color = primaryColor.copy(alpha = if (isDark) 0.22f else 0.12f),
                    border = BorderStroke(1.dp, primaryColor.copy(alpha = 0.35f)),
                    modifier = Modifier.size(46.dp)
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(
                            imageVector = Icons.Outlined.RocketLaunch,
                            contentDescription = null,
                            tint = primaryColor,
                            modifier = Modifier.size(26.dp)
                        )
                    }
                }

                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(
                        text = s.hostOnboardingTitle,
                        style = MaterialTheme.typography.titleMedium.copy(
                            fontWeight = FontWeight.Bold,
                            fontSize = 18.sp
                        ),
                        color = MaterialTheme.colorScheme.onSurface
                    )
                    Text(
                        text = s.hostOnboardingDesc,
                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 14.sp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            }

            // 快捷动作组：流式自适应排列
            FlowRow(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                // 1. 核心主操作：前往官方下载
                StudioButton(
                    text = s.hostDownloadOfficial,
                    onClick = onDownloadOfficial,
                    icon = Icons.Outlined.Download
                )

                // 2. 查看接入生态
                StudioOutlinedButton(
                    text = s.hostDiscoverMoreAction,
                    onClick = onExploreAll,
                    icon = Icons.Outlined.Explore
                )

                // 3. 配置自定义路径
                StudioOutlinedButton(
                    text = s.hostConfigurePath,
                    onClick = onConfigurePath,
                    icon = Icons.Outlined.FolderOpen
                )

                // 4. 复制 CLI 启动命令
                StudioOutlinedButton(
                    text = s.hostCopyCliLaunchCommand,
                    onClick = onCopyCliCommand,
                    icon = Icons.Outlined.ContentCopy
                )
            }
        }
    }
}
