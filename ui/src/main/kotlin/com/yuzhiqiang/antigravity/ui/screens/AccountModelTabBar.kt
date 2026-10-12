package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors

/**
 * 账号列表顶栏模型族切换 Segmented Tab 组件。
 * 仅当账号池中存在支持 Claude 的账号时条件展示，支持 Gemini 算力池与 Claude 专享池快速切换。
 */
@Composable
internal fun AccountModelTabBar(
    selectedTab: AccountModelTab,
    onSelectTab: (AccountModelTab) -> Unit,
    geminiCount: Int,
    claudeCount: Int,
    s: Strings,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    val containerShape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm)
    val containerBg = if (isDark) {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f)
    } else {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.50f)
    }
    val containerBorder = if (isDark) {
        Color.White.copy(alpha = 0.08f)
    } else {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.40f)
    }

    Row(
        modifier = modifier
            .wrapContentWidth()
            .clip(containerShape)
            .background(containerBg)
            .border(1.dp, containerBorder, containerShape)
            .padding(3.dp),
        horizontalArrangement = Arrangement.spacedBy(4.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        ModelTabItem(
            tab = AccountModelTab.GEMINI,
            label = s.accountsModelTabGemini(geminiCount),
            dotColor = StudioThemeColors.geminiModelColor(isDark),
            isSelected = selectedTab == AccountModelTab.GEMINI,
            isDark = isDark,
            onClick = { onSelectTab(AccountModelTab.GEMINI) }
        )

        ModelTabItem(
            tab = AccountModelTab.CLAUDE,
            label = s.accountsModelTabClaude(claudeCount),
            dotColor = StudioThemeColors.claudeModelColor(isDark),
            isSelected = selectedTab == AccountModelTab.CLAUDE,
            isDark = isDark,
            onClick = { onSelectTab(AccountModelTab.CLAUDE) }
        )
    }
}

@Composable
private fun ModelTabItem(
    tab: AccountModelTab,
    label: String,
    dotColor: Color,
    isSelected: Boolean,
    isDark: Boolean,
    onClick: () -> Unit
) {
    val shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs)
    val targetBg = if (isSelected) {
        if (isDark) MaterialTheme.colorScheme.surface.copy(alpha = 0.90f) else MaterialTheme.colorScheme.surface
    } else {
        Color.Transparent
    }
    val targetBorder = if (isSelected) {
        if (isDark) Color.White.copy(alpha = 0.15f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.60f)
    } else {
        Color.Transparent
    }
    val targetText = if (isSelected) {
        MaterialTheme.colorScheme.onSurface
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f)
    }

    val animatedBg by animateColorAsState(
        targetValue = targetBg,
        animationSpec = tween(AppTokens.Motion.interaction),
        label = "tabItemBg"
    )
    val animatedBorder by animateColorAsState(
        targetValue = targetBorder,
        animationSpec = tween(AppTokens.Motion.interaction),
        label = "tabItemBorder"
    )
    val animatedText by animateColorAsState(
        targetValue = targetText,
        animationSpec = tween(AppTokens.Motion.interaction),
        label = "tabItemText"
    )

    val interactionSource = remember { MutableInteractionSource() }

    Row(
        modifier = Modifier
            .clip(shape)
            .background(animatedBg)
            .border(1.dp, animatedBorder, shape)
            .pointerHoverIcon(PointerIcon.Hand)
            .clickable(
                interactionSource = interactionSource,
                indication = null,
                onClick = onClick
            )
            .padding(horizontal = 14.dp, vertical = 6.dp),
        horizontalArrangement = Arrangement.spacedBy(7.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Box(
            modifier = Modifier
                .size(7.dp)
                .clip(CircleShape)
                .background(dotColor)
        )
        Text(
            text = label,
            fontSize = StudioDesignTokens.TextSize.bodySmall,
            fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
            color = animatedText
        )
    }
}
