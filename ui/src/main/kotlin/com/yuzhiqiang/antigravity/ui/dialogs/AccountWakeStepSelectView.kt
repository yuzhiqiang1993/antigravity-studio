package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.PersonSearch
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeItemState
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeProgress
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
import com.yuzhiqiang.antigravity.ui.components.StudioSearchField
import com.yuzhiqiang.antigravity.ui.components.StudioTonalButton
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.presentation.formattedCountdown
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark

/**
 * 步骤一：选择目标账号视图
 */
@Composable
internal fun StepSelectAccountsView(
    modifier: Modifier = Modifier,
    filteredAccounts: List<AccountInfo>,
    progress: AccountWakeProgress,
    quotas: Map<String, AccountQuotaSnapshot>,
    isPrivacyMode: Boolean,
    allAvailableTags: List<String>,
    selectedTagFilter: String?,
    searchQuery: String,
    isAllFilteredSelected: Boolean,
    onTagFilterChanged: (String?) -> Unit,
    onSearchQueryChanged: (String) -> Unit,
    onSelectAll: () -> Unit,
    onDeselectAll: () -> Unit,
    onSelectOnlyInactive: () -> Unit,
    onToggleAccountSelect: (String, Boolean) -> Unit
) {
    val s = strings()

    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // 1. 标签横向滚动药丸栏（仅在存在标签时显示）
        if (allAvailableTags.isNotEmpty()) {
            val tagScrollState = rememberScrollState()
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .horizontalScroll(tagScrollState),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                val isAllSelected = selectedTagFilter == null
                TagFilterPill(
                    label = s.accountsTagAll,
                    isSelected = isAllSelected,
                    enabled = !progress.isRunning,
                    onClick = { onTagFilterChanged(null) }
                )

                allAvailableTags.forEach { tag ->
                    val isSelectedTag = selectedTagFilter == tag
                    TagFilterPill(
                        label = tag,
                        isSelected = isSelectedTag,
                        enabled = !progress.isRunning,
                        onClick = { onTagFilterChanged(if (selectedTagFilter == tag) null else tag) }
                    )
                }
            }
        }

        // 2. 快捷选择与搜索栏（Studio 统一操作按钮与搜索框规范）
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                StudioCheckbox(
                    checked = isAllFilteredSelected,
                    onCheckedChange = { check ->
                        if (check) onSelectAll() else onDeselectAll()
                    },
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty()
                )

                StudioTonalButton(
                    text = "${s.accountsWakeSelectAll} (${filteredAccounts.size})",
                    onClick = onSelectAll,
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty(),
                    height = 28.dp,
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                    contentPadding = PaddingValues(horizontal = 8.dp)
                )

                StudioTonalButton(
                    text = s.accountsWakeDeselectAll,
                    onClick = onDeselectAll,
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty(),
                    height = 28.dp,
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                    contentPadding = PaddingValues(horizontal = 8.dp)
                )

                StudioTonalButton(
                    text = s.accountsWakeSelectOnlyInactive,
                    icon = Icons.Outlined.Schedule,
                    onClick = onSelectOnlyInactive,
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty(),
                    height = 28.dp,
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                    contentPadding = PaddingValues(horizontal = 8.dp)
                )
            }

            // 搜索框（Studio 标准统一搜索输入框）
            StudioSearchField(
                value = searchQuery,
                onValueChange = onSearchQueryChanged,
                placeholder = s.commonSearch,
                height = 28.dp,
                fontSize = StudioDesignTokens.TextSize.label,
                modifier = Modifier.width(180.dp)
            )
        }

        // 3. 账号列表（卡片级高质感）
        if (filteredAccounts.isEmpty()) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
                    .clip(RoundedCornerShape(12.dp))
                    .border(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f), RoundedCornerShape(12.dp)),
                contentAlignment = Alignment.Center
            ) {
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(Icons.Outlined.PersonSearch, contentDescription = null, modifier = Modifier.size(32.dp), tint = MaterialTheme.colorScheme.outline)
                    Text(
                        text = s.accountsWakeFilterEmpty,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    if (selectedTagFilter != null || searchQuery.isNotEmpty()) {
                        StudioTonalButton(
                            text = s.accountsWakeResetFilter,
                            onClick = {
                                onTagFilterChanged(null)
                                onSearchQueryChanged("")
                            },
                            height = 28.dp
                        )
                    }
                }
            }
        } else {
            LazyColumn(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
                    .clip(RoundedCornerShape(12.dp))
                    .border(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f), RoundedCornerShape(12.dp)),
                contentPadding = PaddingValues(8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                items(
                    items = filteredAccounts,
                    key = { it.id },
                    contentType = { "account_select_card" }
                ) { acc ->
                    val itemState = progress.states[acc.id] ?: AccountWakeItemState(
                        accountId = acc.id,
                        email = acc.email
                    )
                    val displayEmail = if (isPrivacyMode) acc.maskedEmail() else acc.email
                    val snapshot = quotas[acc.id]
                    val geminiCountdown = snapshot?.models?.firstOrNull {
                        it.family.equals("gemini", ignoreCase = true) && it.window == QuotaWindow.FIVE_HOUR
                    }?.formattedCountdown(s)
                    val claudeCountdown = snapshot?.models?.firstOrNull {
                        it.family.equals("claude", ignoreCase = true) && it.window == QuotaWindow.FIVE_HOUR
                    }?.formattedCountdown(s)

                    AccountSelectRowCard(
                        acc = acc,
                        displayEmail = displayEmail,
                        isSelected = itemState.isSelected,
                        geminiCountdown = geminiCountdown,
                        claudeCountdown = claudeCountdown,
                        selectedTagFilter = selectedTagFilter,
                        isRunning = progress.isRunning,
                        onToggle = { onToggleAccountSelect(acc.id, !itemState.isSelected) }
                    )
                }
            }
        }
    }
}

/**
 * 步骤一账号选择卡片
 */
@Composable
private fun AccountSelectRowCard(
    acc: AccountInfo,
    displayEmail: String,
    isSelected: Boolean,
    geminiCountdown: String?,
    claudeCountdown: String?,
    selectedTagFilter: String?,
    isRunning: Boolean,
    onToggle: () -> Unit
) {
    val isDark = MaterialTheme.isDark
    Surface(
        shape = RoundedCornerShape(10.dp),
        color = if (isSelected) {
            MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.12f else 0.08f)
        } else {
            MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.18f else 0.28f)
        },
        border = BorderStroke(
            1.dp,
            if (isSelected) MaterialTheme.colorScheme.primary.copy(alpha = 0.5f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.20f)
        ),
        modifier = Modifier
            .fillMaxWidth()
            .pointerHoverIcon(PointerIcon.Hand)
            .clickable(enabled = !isRunning, onClick = onToggle)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            // 第一行：复选框 + 邮箱 + 标签
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                StudioCheckbox(
                    checked = isSelected,
                    onCheckedChange = { if (!isRunning) onToggle() },
                    enabled = !isRunning
                )

                Text(
                    text = displayEmail,
                    style = MaterialTheme.typography.bodyMedium.copy(
                        fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                        fontSize = 14.sp
                    ),
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )

                if (acc.tags.isNotEmpty()) {
                    acc.tags.forEach { tag ->
                        val isCurrentFilter = selectedTagFilter == tag
                        Surface(
                            shape = RoundedCornerShape(4.dp),
                            color = if (isCurrentFilter) MaterialTheme.colorScheme.primary.copy(alpha = 0.15f) else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f)
                        ) {
                            Text(
                                text = tag,
                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                                color = if (isCurrentFilter) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.dp)
                            )
                        }
                    }
                }
            }

            // 第二行：5H 配额窗口胶囊（缩进 26dp 与邮箱左对齐）
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(start = 26.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                QuotaStatusPill(
                    label = "Gemini",
                    countdown = geminiCountdown,
                    activeColor = MaterialTheme.colorScheme.primary
                )
                QuotaStatusPill(
                    label = "Claude",
                    countdown = claudeCountdown,
                    activeColor = MaterialTheme.colorScheme.secondary
                )
            }
        }
    }
}
