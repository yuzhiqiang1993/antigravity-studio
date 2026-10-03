package com.yuzhiqiang.antigravity.ui.screens.overview

import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Explore
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.dialogs.provider.dashedBorder
import com.yuzhiqiang.antigravity.ui.theme.isDark

/**
 * 接入更多客户端探索卡片 (AddHostDiscoveryCard):
 * - 在单宿主场景下与主力宿主卡片并排呈现，保持 2 列网格视觉平衡
 * - 采用虚线微描边与轻量通透毛玻璃质感，避免形成视觉干扰
 * - 提供一键探索生态向导，承载产品生态推广与一键接入价值
 */
@Composable
fun AddHostDiscoveryCard(
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.isDark
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val primaryColor = MaterialTheme.colorScheme.primary
    val baseBorderColor = if (isDark) {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
    } else {
        MaterialTheme.colorScheme.outline.copy(alpha = 0.25f)
    }
    val targetBorderColor = if (isHovered) primaryColor.copy(alpha = 0.65f) else baseBorderColor
    val borderColor by animateColorAsState(targetBorderColor, tween(AppTokens.Motion.navigationEnter))

    val baseCardBg = if (isDark) {
        MaterialTheme.colorScheme.surface.copy(alpha = 0.28f)
    } else {
        MaterialTheme.colorScheme.surface.copy(alpha = 0.45f)
    }
    val targetCardBg = if (isHovered) {
        if (isDark) primaryColor.copy(alpha = 0.08f) else primaryColor.copy(alpha = 0.05f)
    } else {
        baseCardBg
    }
    val cardBg by animateColorAsState(targetCardBg, tween(AppTokens.Motion.navigationEnter))

    val hoverLift by animateDpAsState(
        targetValue = if (isHovered) (-2).dp else 0.dp,
        animationSpec = tween(AppTokens.Motion.hover),
        label = "DiscoveryCardHoverLift"
    )

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .offset { IntOffset(0, hoverLift.roundToPx()) }
            .clip(RoundedCornerShape(14.dp))
            .dashedBorder(
                width = 2.dp,
                color = borderColor,
                cornerRadius = 14.dp,
                dashLength = 6.dp,
                gapLength = 4.dp
            )
            .clickable(
                interactionSource = interactionSource,
                indication = null,
                onClick = onClick
            )
            .pointerHoverIcon(PointerIcon.Hand),
        shape = RoundedCornerShape(14.dp),
        color = cardBg,
        shadowElevation = 0.dp
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = 24.dp, vertical = 20.dp),
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            // 图标徽记容器
            Surface(
                shape = CircleShape,
                color = if (isHovered) primaryColor.copy(alpha = 0.16f) else primaryColor.copy(alpha = 0.08f),
                modifier = Modifier.size(48.dp)
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Icon(
                        imageVector = Icons.Outlined.Add,
                        contentDescription = null,
                        tint = primaryColor,
                        modifier = Modifier.size(24.dp)
                    )
                }
            }

            Spacer(modifier = Modifier.height(12.dp))

            Text(
                text = s.hostDiscoverMoreTitle,
                style = MaterialTheme.typography.titleMedium.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 16.sp
                ),
                color = MaterialTheme.colorScheme.onSurface,
                textAlign = TextAlign.Center
            )

            Spacer(modifier = Modifier.height(6.dp))

            Text(
                text = s.hostDiscoverMoreSubtitle,
                style = MaterialTheme.typography.bodySmall.copy(
                    fontSize = 12.sp,
                    lineHeight = 18.sp
                ),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
                maxLines = 2
            )

            Spacer(modifier = Modifier.height(16.dp))

            StudioOutlinedButton(
                text = s.hostDiscoverMoreAction,
                onClick = onClick,
                icon = Icons.Outlined.Explore,
                customColor = primaryColor
            )
        }
    }
}
