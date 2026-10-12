package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ArrowDownward
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

internal fun AccountsSortMode.directionLabel(direction: AccountsSortDirection, s: Strings): String {
    return if (direction == AccountsSortDirection.ASC) s.accountsDirectionAsc else s.accountsDirectionDesc
}

internal fun AccountsSortMode.fieldLabel(s: Strings): String = when (this) {
    AccountsSortMode.DEFAULT -> s.accountsSortByDefault
    AccountsSortMode.CLAUDE_PRIORITY -> s.accountsSortByClaudePriority
    AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC -> s.accountsGeminiWindowField(weekly = false, isQuota = true)
    AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC -> s.accountsGeminiWindowField(weekly = true, isQuota = true)
    AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC -> s.accountsGeminiWindowField(weekly = false, isQuota = false)
    AccountsSortMode.GEMINI_WEEKLY_RESET_ASC -> s.accountsGeminiWindowField(weekly = true, isQuota = false)
    AccountsSortMode.CLAUDE_AVAILABILITY -> s.accountsSortByClaudeAvailability
    AccountsSortMode.EMAIL_ASC -> s.accountsSortFieldEmail
}

internal fun AccountsSortMode.label(s: Strings, direction: AccountsSortDirection = defaultDirection): String {
    val order = directionLabel(direction, s)
    return "${fieldLabel(s)} · $order"
}

internal fun AccountsSortMode.tabAwareFieldLabel(s: Strings, modelTab: AccountModelTab): String = when (this) {
    AccountsSortMode.DEFAULT,
    AccountsSortMode.CLAUDE_PRIORITY -> s.accountsSortRoutingOrder
    AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC -> s.accountsSortFiveHourQuota
    AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC -> s.accountsSortWeeklyQuota
    AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC -> s.accountsSortFiveHourReset
    AccountsSortMode.GEMINI_WEEKLY_RESET_ASC -> s.accountsSortWeeklyReset
    AccountsSortMode.CLAUDE_AVAILABILITY -> s.accountsSortByClaudeAvailability
    AccountsSortMode.EMAIL_ASC -> s.accountsSortFieldEmail
}

internal fun AccountsSortMode.tabAwareChipLabel(
    s: Strings,
    direction: AccountsSortDirection = defaultDirection,
    modelTab: AccountModelTab = AccountModelTab.GEMINI
): String {
    val field = tabAwareFieldLabel(s, modelTab)
    val isDefaultOrder = (this == AccountsSortMode.DEFAULT || this == AccountsSortMode.CLAUDE_PRIORITY)
    if (isDefaultOrder && direction == defaultDirection) {
        return field
    }
    val order = directionLabel(direction, s)
    return "$field · $order"
}

@Composable
internal fun ColumnScope.AccountsSortMenuContent(
    sortMode: AccountsSortMode,
    onSortModeChange: (AccountsSortMode) -> Unit,
    direction: AccountsSortDirection = sortMode.defaultDirection,
    onDirectionChange: (AccountsSortDirection) -> Unit = {},
    modelTab: AccountModelTab = AccountModelTab.GEMINI,
    s: Strings
) {
    // 1. 智能调度分组
    MenuSectionLabel(s.accountsSortSectionSmart)
    val smartModes = if (modelTab == AccountModelTab.CLAUDE) {
        listOf(AccountsSortMode.CLAUDE_PRIORITY, AccountsSortMode.CLAUDE_AVAILABILITY)
    } else {
        listOf(AccountsSortMode.DEFAULT)
    }
    smartModes.forEach { mode ->
        StudioDropdownMenuItem(
            text = mode.tabAwareFieldLabel(s, modelTab),
            isSelected = sortMode == mode,
            showCheckSlot = true,
            onClick = { onSortModeChange(mode) }
        )
    }

    HorizontalDivider(
        modifier = Modifier.padding(vertical = 2.dp),
        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)
    )

    // 2. 配额余量与重置分组
    MenuSectionLabel(s.accountsSortSectionQuota)
    val quotaModes = listOf(
        AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC,
        AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC,
        AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC,
        AccountsSortMode.GEMINI_WEEKLY_RESET_ASC
    )
    quotaModes.forEach { mode ->
        StudioDropdownMenuItem(
            text = mode.tabAwareFieldLabel(s, modelTab),
            isSelected = sortMode == mode,
            showCheckSlot = true,
            onClick = { onSortModeChange(mode) }
        )
    }

    HorizontalDivider(
        modifier = Modifier.padding(vertical = 2.dp),
        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)
    )

    // 3. 基础属性分组
    MenuSectionLabel(s.accountsSortSectionBasic)
    val basicModes = listOf(AccountsSortMode.EMAIL_ASC)
    basicModes.forEach { mode ->
        StudioDropdownMenuItem(
            text = mode.tabAwareFieldLabel(s, modelTab),
            isSelected = sortMode == mode,
            showCheckSlot = true,
            onClick = { onSortModeChange(mode) }
        )
    }

    HorizontalDivider(
        modifier = Modifier.padding(vertical = 2.dp),
        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f)
    )
    MenuSectionLabel(s.accountsDirectionSection)
    val directionOptions = listOf(AccountsSortDirection.ASC, AccountsSortDirection.DESC)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 8.dp, vertical = 2.dp)
            .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.sm))
            .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f))
            .padding(2.dp),
        horizontalArrangement = Arrangement.spacedBy(4.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        directionOptions.forEach { value ->
            val selected = direction == value
            val segShape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs)
            val containerColor = if (selected) {
                MaterialTheme.colorScheme.primary.copy(alpha = 0.14f)
            } else {
                Color.Transparent
            }
            val borderColor = if (selected) {
                MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
            } else {
                Color.Transparent
            }
            val contentColor = if (selected) {
                MaterialTheme.colorScheme.primary
            } else {
                MaterialTheme.colorScheme.onSurfaceVariant
            }
            Row(
                modifier = Modifier
                    .weight(1f)
                    .height(28.dp)
                    .clip(segShape)
                    .background(containerColor)
                    .border(1.dp, borderColor, segShape)
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable { onDirectionChange(value) }
                    .padding(horizontal = 8.dp),
                horizontalArrangement = Arrangement.Center,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Icon(
                    imageVector = if (value == AccountsSortDirection.ASC) {
                        Icons.Outlined.ArrowUpward
                    } else {
                        Icons.Outlined.ArrowDownward
                    },
                    contentDescription = null,
                    modifier = Modifier.size(14.dp),
                    tint = contentColor
                )
                Spacer(modifier = Modifier.width(4.dp))
                Text(
                    text = sortMode.directionLabel(value, s),
                    style = MaterialTheme.typography.labelMedium,
                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                    color = contentColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
    }
}

@Composable
private fun MenuSectionLabel(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.labelSmall.copy(
            fontSize = StudioDesignTokens.TextSize.micro,
            fontWeight = FontWeight.SemiBold
        ),
        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
        modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp)
    )
}
