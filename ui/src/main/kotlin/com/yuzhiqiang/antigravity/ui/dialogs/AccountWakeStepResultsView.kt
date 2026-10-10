package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.ExpandLess
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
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
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeStatus
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.presentation.formattedCountdown
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.ui.theme.statusColors

/**
 * 步骤三：显示结果与后台执行视图（结果审计流面板）
 */
@Composable
internal fun StepExecutionResultsView(
    modifier: Modifier = Modifier,
    selectedAccounts: List<AccountInfo>,
    progress: AccountWakeProgress,
    quotas: Map<String, AccountQuotaSnapshot>,
    isPrivacyMode: Boolean,
    expandedAccountIds: Set<String>,
    wakePrompt: String,
    wakeGemini: Boolean,
    wakeClaude: Boolean,
    onToggleExpanded: (String) -> Unit
) {
    val s = strings()
    val isDark = MaterialTheme.isDark

    val successCount = remember(progress.states) {
        progress.states.values.count { it.status == AccountWakeStatus.SUCCESS || it.status == AccountWakeStatus.PARTIAL_SUCCESS }
    }
    val failedCount = remember(progress.states) {
        progress.states.values.count { it.status == AccountWakeStatus.FAILED || it.status == AccountWakeStatus.RATE_LIMITED }
    }

    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // 1. 顶部总览与进度面板
        Surface(
            shape = RoundedCornerShape(12.dp),
            color = if (progress.isRunning) {
                MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.16f else 0.22f)
            } else {
                MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.30f else 0.40f)
            },
            border = BorderStroke(
                1.dp,
                if (progress.isRunning) MaterialTheme.colorScheme.primary.copy(alpha = 0.35f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f)
            ),
            modifier = Modifier.fillMaxWidth()
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        if (progress.isRunning) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(16.dp),
                                strokeWidth = 2.dp,
                                color = MaterialTheme.colorScheme.primary
                            )
                            Text(
                                text = s.accountsWakeStep3RunningHint,
                                style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.SemiBold, fontSize = 12.sp),
                                color = MaterialTheme.colorScheme.primary
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Outlined.CheckCircle,
                                contentDescription = null,
                                tint = MaterialTheme.statusColors.success,
                                modifier = Modifier.size(16.dp)
                            )
                            Text(
                                text = s.accountsWakeStep3FinishedSummary(successCount, failedCount, progress.totalCount),
                                style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.SemiBold, fontSize = 12.sp),
                                color = MaterialTheme.colorScheme.onSurface
                            )
                        }
                    }

                    Surface(
                        shape = RoundedCornerShape(6.dp),
                        color = MaterialTheme.colorScheme.surface.copy(alpha = 0.7f),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                    ) {
                        Text(
                            text = "${progress.finishedCount} / ${progress.totalCount}",
                            style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold, fontSize = 10.sp),
                            color = if (progress.isRunning) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp)
                        )
                    }
                }

                // 进度条
                LinearProgressIndicator(
                    progress = {
                        if (progress.totalCount > 0) progress.finishedCount.toFloat() / progress.totalCount.toFloat() else 0f
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(4.dp)
                        .clip(RoundedCornerShape(2.dp)),
                    color = if (progress.isRunning) MaterialTheme.colorScheme.primary else MaterialTheme.statusColors.success,
                    trackColor = MaterialTheme.colorScheme.surfaceVariant
                )
            }
        }

        // 2. 执行状态与回显卡片流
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
                items = selectedAccounts,
                key = { it.id },
                contentType = { "account_wake_audit_card" }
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
                val isExpanded = acc.id in expandedAccountIds

                AccountAuditCard(
                    acc = acc,
                    itemState = itemState,
                    displayEmail = displayEmail,
                    geminiCountdown = geminiCountdown,
                    claudeCountdown = claudeCountdown,
                    isExpanded = isExpanded,
                    isRunning = progress.isRunning,
                    progressFinishedCount = progress.finishedCount,
                    progressTotalCount = progress.totalCount,
                    wakePrompt = wakePrompt,
                    wakeGemini = wakeGemini,
                    wakeClaude = wakeClaude,
                    onToggleExpanded = { onToggleExpanded(acc.id) }
                )
            }
        }
    }
}

/**
 * 执行审计卡片（带高颜值状态徽章与折叠控制台）
 */
@Composable
private fun AccountAuditCard(
    acc: AccountInfo,
    itemState: AccountWakeItemState,
    displayEmail: String,
    geminiCountdown: String?,
    claudeCountdown: String?,
    isExpanded: Boolean,
    isRunning: Boolean,
    progressFinishedCount: Int,
    progressTotalCount: Int,
    wakePrompt: String,
    wakeGemini: Boolean,
    wakeClaude: Boolean,
    onToggleExpanded: () -> Unit
) {
    val s = strings()
    val isDark = MaterialTheme.isDark

    Surface(
        shape = RoundedCornerShape(10.dp),
        color = when (itemState.status) {
            AccountWakeStatus.SUCCESS -> MaterialTheme.statusColors.success.copy(alpha = if (isDark) 0.12f else 0.08f)
            AccountWakeStatus.PARTIAL_SUCCESS -> MaterialTheme.statusColors.warning.copy(alpha = if (isDark) 0.12f else 0.08f)
            AccountWakeStatus.RATE_LIMITED -> MaterialTheme.statusColors.warning.copy(alpha = if (isDark) 0.15f else 0.10f)
            AccountWakeStatus.FAILED -> MaterialTheme.colorScheme.error.copy(alpha = if (isDark) 0.15f else 0.08f)
            AccountWakeStatus.RUNNING -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.15f else 0.08f)
            AccountWakeStatus.PENDING -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.18f else 0.28f)
        },
        border = BorderStroke(
            1.dp,
            when (itemState.status) {
                AccountWakeStatus.SUCCESS -> MaterialTheme.statusColors.success.copy(alpha = 0.35f)
                AccountWakeStatus.RATE_LIMITED -> MaterialTheme.statusColors.warning.copy(alpha = 0.45f)
                AccountWakeStatus.FAILED -> MaterialTheme.colorScheme.error.copy(alpha = 0.35f)
                AccountWakeStatus.RUNNING -> MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
                else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f)
            }
        ),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            // 第一行：邮箱标题 + 状态指示徽章 + 展开箭头
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable(onClick = onToggleExpanded),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 左侧：邮箱地址 + 标签
                Row(
                    modifier = Modifier.weight(1f, fill = false),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = displayEmail,
                        style = MaterialTheme.typography.bodyMedium.copy(
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 14.sp
                        ),
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    if (acc.tags.isNotEmpty()) {
                        acc.tags.forEach { tag ->
                            Surface(
                                shape = RoundedCornerShape(4.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f)
                            ) {
                                Text(
                                    text = tag,
                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.dp)
                                )
                            }
                        }
                    }
                }

                Spacer(modifier = Modifier.width(12.dp))

                // 右侧：状态指示徽章 + 展开/收起箭头
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    when (itemState.status) {
                        AccountWakeStatus.RUNNING -> {
                            Surface(
                                shape = RoundedCornerShape(12.dp),
                                color = MaterialTheme.colorScheme.primary.copy(alpha = 0.15f)
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.primary)
                                    Text(
                                        text = s.accountsWakeStatusRunning(progressFinishedCount + 1, progressTotalCount),
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.SemiBold),
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                }
                            }
                        }
                        AccountWakeStatus.SUCCESS -> {
                            val availableBadges = buildList {
                                if (itemState.geminiAssignedStatus == ModelAvailabilityStatus.AVAILABLE) add("Gemini 可用")
                                if (itemState.claudeAssignedStatus == ModelAvailabilityStatus.AVAILABLE) add("Claude 可用")
                            }
                            val successLabel = if (availableBadges.isNotEmpty()) {
                                "${s.accountsWakeStatusSuccess} · ${availableBadges.joinToString(" & ")} ●"
                            } else {
                                s.accountsWakeStatusSuccess
                            }
                            Surface(shape = RoundedCornerShape(12.dp), color = MaterialTheme.statusColors.success.copy(alpha = 0.15f)) {
                                Row(modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Icon(Icons.Outlined.CheckCircle, contentDescription = null, tint = MaterialTheme.statusColors.success, modifier = Modifier.size(14.dp))
                                    Text(text = successLabel, style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.Bold), color = MaterialTheme.statusColors.success)
                                }
                            }
                        }
                        AccountWakeStatus.PARTIAL_SUCCESS -> {
                            Surface(shape = RoundedCornerShape(12.dp), color = MaterialTheme.statusColors.warning.copy(alpha = 0.15f)) {
                                Row(modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Icon(Icons.Outlined.CheckCircle, contentDescription = null, tint = MaterialTheme.statusColors.warning, modifier = Modifier.size(14.dp))
                                    Text(text = s.accountsWakeStatusPartial, style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.Bold), color = MaterialTheme.statusColors.warning)
                                }
                            }
                        }
                        AccountWakeStatus.RATE_LIMITED -> {
                            Surface(shape = RoundedCornerShape(12.dp), color = MaterialTheme.statusColors.warning.copy(alpha = 0.18f)) {
                                Row(modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Icon(Icons.Outlined.WarningAmber, contentDescription = null, tint = MaterialTheme.statusColors.warning, modifier = Modifier.size(14.dp))
                                    Text(text = s.accountsWakeStatusRateLimited, style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.Bold), color = MaterialTheme.statusColors.warning)
                                }
                            }
                        }
                        AccountWakeStatus.FAILED -> {
                            Surface(shape = RoundedCornerShape(12.dp), color = MaterialTheme.colorScheme.error.copy(alpha = 0.15f)) {
                                Row(modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Icon(Icons.Outlined.ErrorOutline, contentDescription = null, tint = MaterialTheme.colorScheme.error, modifier = Modifier.size(14.dp))
                                    Text(text = s.accountsWakeStatusFailed, style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.Bold), color = MaterialTheme.colorScheme.error)
                                }
                            }
                        }
                        AccountWakeStatus.PENDING -> {
                            Icon(Icons.Outlined.Schedule, contentDescription = null, tint = MaterialTheme.colorScheme.outlineVariant, modifier = Modifier.size(16.dp))
                        }
                    }

                    Icon(
                        imageVector = if (isExpanded) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = if (isExpanded) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline
                    )
                }
            }

            // 第二行：5H 配额窗口倒计时胶囊独占整行展示
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable(onClick = onToggleExpanded),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                QuotaStatusPill(label = "Gemini", countdown = geminiCountdown, activeColor = MaterialTheme.colorScheme.primary)
                QuotaStatusPill(label = "Claude", countdown = claudeCountdown, activeColor = MaterialTheme.colorScheme.secondary)
            }

            // 折叠控制台审计面板
            AnimatedVisibility(visible = isExpanded) {
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = MaterialTheme.colorScheme.surface.copy(alpha = if (isDark) 0.65f else 0.9f),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 8.dp)
                ) {
                    Column(
                        modifier = Modifier.padding(10.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        // Prompt
                        Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) {
                            Text(
                                text = "${s.accountsWakeDetailsRequest}: ",
                                style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                                color = MaterialTheme.colorScheme.onSurface,
                                modifier = Modifier.width(76.dp)
                            )
                            Text(
                                text = itemState.prompt ?: wakePrompt,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }

                        // Gemini
                        if (wakeGemini || itemState.geminiModel != null || itemState.geminiResponse != null) {
                            Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) {
                                Text(
                                    text = "Gemini: ",
                                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                                    color = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier.width(76.dp)
                                )
                                Column(modifier = Modifier.weight(1f)) {
                                    if (itemState.geminiModel != null) {
                                        Text(
                                            text = "${s.accountsWakeDetailsModel}: ${itemState.geminiModel}",
                                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                    }
                                    val geminiDisplay = when {
                                        itemState.geminiResponse != null -> itemState.geminiResponse
                                        itemState.geminiMessage != null -> itemState.geminiMessage
                                        itemState.status == AccountWakeStatus.RUNNING -> s.accountsWakeDetailsCalling
                                        itemState.status == AccountWakeStatus.PENDING -> s.accountsWakeDetailsPendingCall
                                        else -> s.accountsWakeDetailsNoResponse
                                    }
                                    Text(
                                        text = geminiDisplay.orEmpty(),
                                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
                                        color = if (itemState.geminiSuccess == false) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                    if (itemState.geminiAssignedStatus != null) {
                                        Surface(
                                            shape = RoundedCornerShape(4.dp),
                                            color = when (itemState.geminiAssignedStatus) {
                                                ModelAvailabilityStatus.AVAILABLE -> MaterialTheme.statusColors.success.copy(alpha = 0.15f)
                                                ModelAvailabilityStatus.RESTRICTED -> MaterialTheme.colorScheme.error.copy(alpha = 0.15f)
                                                ModelAvailabilityStatus.RATE_LIMITED -> MaterialTheme.statusColors.warning.copy(alpha = 0.15f)
                                                else -> MaterialTheme.colorScheme.surfaceVariant
                                            },
                                            modifier = Modifier.padding(top = 2.dp)
                                        ) {
                                            Text(
                                                text = when (itemState.geminiAssignedStatus) {
                                                    ModelAvailabilityStatus.AVAILABLE -> "Gemini 可用性状态已同步：可用 ●"
                                                    ModelAvailabilityStatus.RESTRICTED -> "Gemini 可用性状态已同步：受限 (403)"
                                                    ModelAvailabilityStatus.RATE_LIMITED -> "Gemini 可用性状态已同步：限流 (429)"
                                                    else -> ""
                                                },
                                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.Bold),
                                                color = when (itemState.geminiAssignedStatus) {
                                                    ModelAvailabilityStatus.AVAILABLE -> MaterialTheme.statusColors.success
                                                    ModelAvailabilityStatus.RESTRICTED -> MaterialTheme.colorScheme.error
                                                    ModelAvailabilityStatus.RATE_LIMITED -> MaterialTheme.statusColors.warning
                                                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                                                },
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                            )
                                        }
                                    }
                                }
                            }
                        }

                        // Claude
                        if (wakeClaude || itemState.claudeModel != null || itemState.claudeResponse != null) {
                            Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) {
                                Text(
                                    text = "Claude: ",
                                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                                    color = MaterialTheme.colorScheme.secondary,
                                    modifier = Modifier.width(76.dp)
                                )
                                Column(modifier = Modifier.weight(1f)) {
                                    if (itemState.claudeModel != null) {
                                        Text(
                                            text = "${s.accountsWakeDetailsModel}: ${itemState.claudeModel}",
                                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                                            color = MaterialTheme.colorScheme.secondary
                                        )
                                    }
                                    val claudeDisplay = when {
                                        itemState.claudeResponse != null -> itemState.claudeResponse
                                        itemState.claudeMessage != null -> itemState.claudeMessage
                                        itemState.status == AccountWakeStatus.RUNNING -> s.accountsWakeDetailsCalling
                                        itemState.status == AccountWakeStatus.PENDING -> s.accountsWakeDetailsPendingCall
                                        else -> s.accountsWakeDetailsNoResponse
                                    }
                                    Text(
                                        text = claudeDisplay.orEmpty(),
                                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
                                        color = if (itemState.claudeSuccess == false) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                    if (itemState.claudeAssignedStatus != null) {
                                        Surface(
                                            shape = RoundedCornerShape(4.dp),
                                            color = when (itemState.claudeAssignedStatus) {
                                                ClaudeStatus.AVAILABLE -> MaterialTheme.statusColors.success.copy(alpha = 0.15f)
                                                ClaudeStatus.RESTRICTED -> MaterialTheme.colorScheme.error.copy(alpha = 0.15f)
                                                ClaudeStatus.RATE_LIMITED -> MaterialTheme.statusColors.warning.copy(alpha = 0.15f)
                                                else -> MaterialTheme.colorScheme.surfaceVariant
                                            },
                                            modifier = Modifier.padding(top = 2.dp)
                                        ) {
                                            Text(
                                                text = when (itemState.claudeAssignedStatus) {
                                                    ClaudeStatus.AVAILABLE -> "Claude 可用性状态已同步：可用 ●"
                                                    ClaudeStatus.RESTRICTED -> "Claude 可用性状态已同步：受限 (403)"
                                                    ClaudeStatus.RATE_LIMITED -> "Claude 可用性状态已同步：限流 (429)"
                                                    else -> ""
                                                },
                                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.Bold),
                                                color = when (itemState.claudeAssignedStatus) {
                                                    ClaudeStatus.AVAILABLE -> MaterialTheme.statusColors.success
                                                    ClaudeStatus.RESTRICTED -> MaterialTheme.colorScheme.error
                                                    ClaudeStatus.RATE_LIMITED -> MaterialTheme.statusColors.warning
                                                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                                                },
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
