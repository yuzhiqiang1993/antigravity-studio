package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip

internal fun AccountsSortMode.directionLabel(direction: AccountsSortDirection, s: Strings): String {
    val ascending = direction == AccountsSortDirection.ASC
    return when (this) {
        AccountsSortMode.DEFAULT,
        AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC,
        AccountsSortMode.GEMINI_WEEKLY_RESET_ASC -> if (ascending) s.accountsResetEarliest else s.accountsResetLatest
        AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC,
        AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC -> if (ascending) s.accountsQuotaLeast else s.accountsQuotaMost
        AccountsSortMode.CLAUDE_AVAILABILITY -> if (ascending) s.accountsClaudeAvailableFirst else s.accountsClaudeUnavailableFirst
        AccountsSortMode.EMAIL_ASC -> if (ascending) s.accountsEmailAscending else s.accountsEmailDescending
    }
}

internal fun AccountsSortMode.label(s: Strings, direction: AccountsSortDirection = defaultDirection): String {
    val order = directionLabel(direction, s)
    return when (this) {
        AccountsSortMode.DEFAULT -> "${s.accountsSortByDefault} · $order"
        AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC,
        AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC -> s.accountsGeminiWindowOrder(false, order)
        AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC,
        AccountsSortMode.GEMINI_WEEKLY_RESET_ASC -> s.accountsGeminiWindowOrder(true, order)
        AccountsSortMode.CLAUDE_AVAILABILITY -> "Claude · $order"
        AccountsSortMode.EMAIL_ASC -> "${s.accountsSortByEmailAsc} · $order"
    }
}

internal fun AccountsScope.label(s: Strings): String = when (this) {
    AccountsScope.ALL -> s.accountsScopeAll
    AccountsScope.UNRESTRICTED -> s.accountsScopeUnrestricted
    AccountsScope.RESTRICTED -> s.accountsScopeRestricted
}

@Composable
internal fun ColumnScope.AccountsSortMenuContent(
    sortMode: AccountsSortMode,
    onSortModeChange: (AccountsSortMode) -> Unit,
    direction: AccountsSortDirection = sortMode.defaultDirection,
    onDirectionChange: (AccountsSortDirection) -> Unit = {},
    scope: AccountsScope,
    onScopeChange: (AccountsScope) -> Unit,
    pinActive: Boolean,
    onPinActiveChange: (Boolean) -> Unit,
    s: Strings
) {
    MenuSectionLabel(s.accountsSortSection)
    AccountsSortMode.entries.forEach { mode ->
        StudioDropdownMenuItem(
            text = mode.label(s, if (mode == sortMode) direction else mode.defaultDirection),
            isSelected = sortMode == mode,
            showCheckSlot = true,
            onClick = { onSortModeChange(mode) }
        )
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    MenuSectionLabel(s.accountsDirectionSection)
    AccountsSortDirection.entries.forEach { value ->
        StudioDropdownMenuItem(
            text = sortMode.directionLabel(value, s),
            isSelected = direction == value,
            showCheckSlot = true,
            onClick = { onDirectionChange(value) }
        )
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    MenuSectionLabel(s.accountsScopeSection)
    AccountsScope.entries.forEach { value ->
        StudioDropdownMenuItem(
            text = value.label(s),
            isSelected = scope == value,
            showCheckSlot = true,
            onClick = { onScopeChange(value) }
        )
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    StudioTooltip(text = s.accountsPinActiveHint) {
        StudioDropdownMenuItem(
            text = s.accountsPinActive,
            isSelected = pinActive,
            showCheckSlot = true,
            onClick = { onPinActiveChange(!pinActive) }
        )
    }
    Text(
        text = s.accountsDisplayOnlyHint,
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp)
    )
}

@Composable
private fun MenuSectionLabel(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.labelSmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp)
    )
}
