package com.yuzhiqiang.antigravity.ui.dialogs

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
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Search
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.domain.model.quota.isCredentialExpired
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import com.yuzhiqiang.antigravity.ui.theme.statusColors

/**
 * 账号池中继与切号配置弹窗的可复用子组件与状态推导辅助类。
 */

internal enum class StandbyRank {
    PRIMARY,
    SECONDARY,
    STANDBY,
    LOW_QUOTA,
    INVALID_TOKEN,
    EXCLUDED,
    SERVING
}

internal data class Quadruple<A, B, C, D>(val first: A, val second: B, val third: C, val fourth: D)

internal fun getGeminiRemainingPercent(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Int? {
    val snapshot = quotas[acc.id] ?: return null
    val qList = snapshot.relevantQuotasForFamily("gemini", null)
    if (qList.isNotEmpty()) {
        val minFraction = qList.map { it.remainingFraction }.minOrNull() ?: return null
        return (minFraction * 100).toInt().coerceIn(0, 100)
    }
    val pro = snapshot.geminiProQuota() ?: return null
    return (pro.remainingFraction * 100).toInt().coerceIn(0, 100)
}

internal fun getClaudeRemainingPercent(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Int? {
    val snapshot = quotas[acc.id] ?: return null
    val isPro = isProAccount(acc, quotas)
    if (!isPro) return null
    val qList = snapshot.relevantQuotasForFamily("claude", null)
    if (qList.isNotEmpty()) {
        val minFraction = qList.map { it.remainingFraction }.minOrNull() ?: return null
        return (minFraction * 100).toInt().coerceIn(0, 100)
    }
    val claude = snapshot.claudeQuota() ?: return null
    return (claude.remainingFraction * 100).toInt().coerceIn(0, 100)
}

internal fun isProAccount(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Boolean {
    val snapshot = quotas[acc.id]
    return snapshot?.isPro == true ||
            snapshot?.tier == AccountTier.PRO ||
            snapshot?.tier == AccountTier.ULTRA ||
            snapshot?.tier == AccountTier.ENTERPRISE ||
            snapshot?.tierName?.contains("pro", ignoreCase = true) == true ||
            snapshot?.tierName?.contains("ultra", ignoreCase = true) == true ||
            snapshot?.tierName?.contains("enterprise", ignoreCase = true) == true ||
            acc.profile.tier == AccountTier.PRO ||
            acc.profile.tier == AccountTier.ULTRA ||
            acc.profile.tier == AccountTier.ENTERPRISE
}

internal fun getAccountWeeklyPercent(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Int? {
    val snapshot = quotas[acc.id] ?: return null
    if (snapshot.isForbidden || snapshot.isError) return 0
    val weekly = snapshot.weeklyQuotas()
    if (weekly.isNotEmpty()) {
        return weekly.map { if (it.isExhausted) 0 else it.percentage }.minOrNull()
    }
    return 100
}

internal fun getAccountFiveHourPercent(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Int? {
    val snapshot = quotas[acc.id] ?: return null
    if (snapshot.isForbidden || snapshot.isError) return 0
    val fiveHours = snapshot.relayCheckQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
    if (fiveHours.isNotEmpty()) {
        return fiveHours.map { if (it.isExhausted) 0 else it.percentage }.minOrNull()
    }
    return getAccountMinPercent(acc, quotas)
}

internal fun getAccountMinPercent(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Int? {
    val snapshot = quotas[acc.id] ?: return null
    val checkQuotas = relayCheckQuotasForAccount(acc, snapshot, quotas)
    if (checkQuotas.isEmpty()) return null
    val minFraction = checkQuotas.map { it.remainingFraction }.minOrNull() ?: return null
    return (minFraction * 100).toInt().coerceIn(0, 100)
}

private fun relayCheckQuotasForAccount(
    acc: AccountInfo,
    snapshot: AccountQuotaSnapshot,
    quotas: Map<String, AccountQuotaSnapshot>
) = if (isProAccount(acc, quotas)) {
    snapshot.relayCheckQuotas()
} else {
    val geminiOnly = snapshot.relayCheckQuotas()
        .filter { it.family == "gemini" || it.id.contains("gemini", ignoreCase = true) }
    if (geminiOnly.isNotEmpty()) geminiOnly else snapshot.relevantQuotasForFamily("gemini", null)
}

internal fun isTokenInvalid(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Boolean {
    if (acc.tokens.refreshToken.isBlank()) return true
    val snapshot = quotas[acc.id]
    return snapshot?.isForbidden == true || snapshot?.isError == true || acc.status == AccountStatus.EXPIRED || acc.status == AccountStatus.ERROR
}

internal fun isAccountAvailable(
    acc: AccountInfo,
    quotas: Map<String, AccountQuotaSnapshot>
): Boolean {
    if (isTokenInvalid(acc, quotas)) return false
    val snapshot = quotas[acc.id] ?: return true
    val checkQuotas = relayCheckQuotasForAccount(acc, snapshot, quotas)
    if (checkQuotas.isEmpty()) return true
    return checkQuotas.any { !it.isExhausted && it.percentage > 0 }
}

/**
 * 规范的预设选项 Chip 胶囊（1:1 对齐 Studio 全局预设选项规范）
 */
@Composable
internal fun RelayPresetChip(
    selected: Boolean,
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    tooltip: String? = null,
    isRecommended: Boolean = false
) {
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val bg = if (selected) {
        MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.22f else 0.12f)
    } else {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f)
    }
    val borderClr = if (selected) {
        MaterialTheme.colorScheme.primary.copy(alpha = 0.8f)
    } else {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.3f else 0.6f)
    }
    val textColor = if (selected) {
        MaterialTheme.colorScheme.primary
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }

    val chipContent: @Composable () -> Unit = {
        Surface(
            modifier = modifier
                .clip(RoundedCornerShape(8.dp))
                .clickable(onClick = onClick),
            shape = RoundedCornerShape(8.dp),
            color = bg,
            border = BorderStroke(1.dp, borderClr)
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Text(
                    text = label,
                    fontSize = 12.sp,
                    fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                    color = textColor,
                    maxLines = 1,
                    softWrap = false
                )
                if (isRecommended) {
                    Text(
                        text = "★",
                        fontSize = 10.sp,
                        fontWeight = FontWeight.Bold,
                        color = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.statusColors.success
                    )
                }
            }
        }
    }

    if (!tooltip.isNullOrBlank()) {
        StudioTooltip(text = tooltip) {
            chipContent()
        }
    } else {
        chipContent()
    }
}

/**
 * 模型余量徽标胶囊（Gemini 与 Claude 双模型遥测）
 */
@Composable
internal fun RelayModelQuotaCapsule(
    modelName: String,
    percent: Int?,
    isSupported: Boolean = true,
    isDark: Boolean
) {
    val text = if (!isSupported || percent == null) {
        "$modelName: --"
    } else {
        "$modelName: $percent%"
    }

    val status = MaterialTheme.statusColors
    val textColor = when {
        !isSupported || percent == null -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.55f)
        percent > 20 -> status.success
        percent in 1..20 -> status.warning
        else -> status.error
    }

    val bg = if (isDark) Color.White.copy(alpha = 0.05f) else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f)
    val borderClr = if (isDark) Color.White.copy(alpha = 0.12f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)

    Surface(
        shape = RoundedCornerShape(6.dp),
        color = bg,
        border = BorderStroke(1.dp, borderClr)
    ) {
        Text(
            text = text,
            fontSize = 10.sp,
            fontFamily = FontFamily.Monospace,
            fontWeight = FontWeight.SemiBold,
            color = textColor,
            maxLines = 1,
            softWrap = false,
            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
        )
    }
}

/**
 * 账号首字母头像
 */
@Composable
internal fun AccountAvatar(
    letter: String,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    Box(
        modifier = modifier
            .size(26.dp)
            .clip(CircleShape)
            .background(
                MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.22f else 0.12f)
            ),
        contentAlignment = Alignment.Center
    ) {
        Text(
            text = letter.uppercase(),
            fontSize = 12.sp,
            fontWeight = FontWeight.Bold,
            color = MaterialTheme.colorScheme.primary
        )
    }
}

/**
 * 极简小按钮
 */
@Composable
internal fun RelayToolbarButton(
    label: String,
    onClick: () -> Unit,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    Surface(
        shape = RoundedCornerShape(6.dp),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.3f else 0.45f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.25f else 0.4f)),
        modifier = modifier
            .clip(RoundedCornerShape(6.dp))
            .clickable(onClick = onClick)
    ) {
        Box(
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = label,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
    }
}

/**
 * 紧凑型筛选药丸按钮（支持选中高亮与图标）
 */
@Composable
internal fun RelayFilterChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    isDark: Boolean,
    modifier: Modifier = Modifier,
    leadingIcon: (@Composable () -> Unit)? = null,
    count: Int? = null,
    tooltip: String? = null
) {
    val bg = if (selected) {
        MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.25f else 0.15f)
    } else {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f)
    }
    val borderClr = if (selected) {
        MaterialTheme.colorScheme.primary.copy(alpha = 0.8f)
    } else {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.3f else 0.5f)
    }
    val textColor = if (selected) {
        MaterialTheme.colorScheme.primary
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }

    val chipContent: @Composable () -> Unit = {
        Surface(
            modifier = modifier
                .clip(RoundedCornerShape(8.dp))
                .clickable(onClick = onClick),
            shape = RoundedCornerShape(8.dp),
            color = bg,
            border = BorderStroke(1.dp, borderClr)
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (leadingIcon != null) {
                    leadingIcon()
                }
                Text(
                    text = label,
                    fontSize = 12.sp,
                    fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                    color = textColor,
                    maxLines = 1,
                    softWrap = false
                )
                if (count != null) {
                    Text(
                        text = "($count)",
                        fontSize = 10.sp,
                        color = textColor.copy(alpha = 0.75f)
                    )
                }
            }
        }
    }

    if (!tooltip.isNullOrBlank()) {
        StudioTooltip(text = tooltip) {
            chipContent()
        }
    } else {
        chipContent()
    }
}

/**
 * 紧凑搜索框
 */
@Composable
internal fun RelaySearchField(
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    BasicTextField(
        value = value,
        onValueChange = onValueChange,
        singleLine = true,
        textStyle = MaterialTheme.typography.bodySmall.copy(
            color = MaterialTheme.colorScheme.onSurface,
            fontSize = 12.sp
        ),
        cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
        modifier = modifier,
        decorationBox = { innerTextField ->
            Row(
                modifier = Modifier
                    .fillMaxSize()
                    .clip(RoundedCornerShape(6.dp))
                    .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f))
                    .border(
                        1.dp,
                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.25f else 0.4f),
                        RoundedCornerShape(6.dp)
                    )
                    .padding(horizontal = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Search,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f),
                    modifier = Modifier.size(14.dp)
                )
                Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                    if (value.isEmpty()) {
                        Text(
                            text = placeholder,
                            fontSize = 10.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    innerTextField()
                }
                if (value.isNotEmpty()) {
                    Icon(
                        imageVector = Icons.Outlined.Close,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                        modifier = Modifier
                            .size(12.dp)
                            .clickable { onValueChange("") }
                    )
                }
            }
        }
    )
}

/**
 * 备用账号候选行
 */
@Composable
internal fun CandidateAccountRow(
    account: AccountInfo,
    quotas: Map<String, AccountQuotaSnapshot>,
    isPrivacyMode: Boolean,
    isIncluded: Boolean,
    isCurrentServing: Boolean,
    standbyRank: StandbyRank,
    strategy: AccountPoolRelayStrategy,
    isTokenInvalid: Boolean,
    onToggleIncluded: (Boolean) -> Unit,
    isDark: Boolean,
    s: com.yuzhiqiang.antigravity.i18n.sections.CoreStrings,
    onSelectTag: ((String) -> Unit)? = null
) {
    val displayEmail = if (isPrivacyMode) AppLog.maskEmail(account.email) else account.email
    val initialLetter = (account.displayName.ifBlank { account.email }).firstOrNull()?.toString() ?: "A"
    // 凭据失效账号已自动退出账号池，禁止手动重新勾选
    val isAutoExcluded = account.isCredentialExpired(quotas[account.id])
    val isPro = isProAccount(account, quotas)
    val geminiPct = getGeminiRemainingPercent(account, quotas)
    val claudePct = if (isPro) getClaudeRemainingPercent(account, quotas) else null

    // 行级 hover 背景动效
    val rowInteractionSource = remember { MutableInteractionSource() }
    val isRowHovered by rowInteractionSource.collectIsHoveredAsState()
    val rowBgAlpha by animateFloatAsState(
        targetValue = when {
            isRowHovered -> 1f
            isIncluded -> 0f
            else -> 0f
        },
        animationSpec = tween(AppTokens.Motion.durationShort)
    )
    val rowBgColor = MaterialTheme.colorScheme.primary.copy(
        alpha = (if (isDark) 0.06f else 0.04f) * rowBgAlpha
    )

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(6.dp))
            .background(rowBgColor)
            .clickable(
                interactionSource = rowInteractionSource,
                indication = null
            ) {
                // 凭据失效账号已自动退出账号池，禁止手动重新勾选
                if (!isAutoExcluded) onToggleIncluded(!isIncluded)
            }
            .hoverable(rowInteractionSource)
            .pointerHoverIcon(PointerIcon.Hand)
            .padding(horizontal = 6.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        // Left: Checkbox + Avatar + Email & Note + Tier
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.weight(1f, fill = false)
        ) {
            StudioCheckbox(
                checked = isIncluded,
                onCheckedChange = if (isAutoExcluded) null else onToggleIncluded,
                enabled = !isAutoExcluded
            )

            AccountAvatar(letter = initialLetter, isDark = isDark)

            Column(verticalArrangement = Arrangement.spacedBy(1.dp), modifier = Modifier.weight(1f, fill = false)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = displayEmail,
                        fontSize = 12.sp,
                        fontFamily = FontFamily.Monospace,
                        fontWeight = if (isIncluded) FontWeight.SemiBold else FontWeight.Normal,
                        color = if (isIncluded) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.55f),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )

                    val note = account.customNote
                    if (!note.isNullOrBlank()) {
                        Surface(
                            shape = RoundedCornerShape(4.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f)),
                            modifier = Modifier.widthIn(max = 120.dp)
                        ) {
                            Text(
                                text = note,
                                fontSize = 10.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    // 标签 (Tags) 胶囊
                    account.tags.take(2).forEach { tag ->
                        Surface(
                            shape = RoundedCornerShape(4.dp),
                            color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.5f),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.4f)),
                            modifier = Modifier
                                .pointerHoverIcon(PointerIcon.Hand)
                                .clickable { onSelectTag?.invoke(tag) }
                        ) {
                            Text(
                                text = tag,
                                fontSize = 10.sp,
                                fontWeight = FontWeight.Medium,
                                color = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                    if (account.tags.size > 2) {
                        Text(
                            text = "+${account.tags.size - 2}",
                            fontSize = 10.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }

                    // Tier badge
                    val tierStyle = StudioBadgeColors.tierBadge(
                        if (isPro) AccountTier.PRO else AccountTier.FREE,
                        isDark = isDark
                    )
                    Surface(
                        shape = RoundedCornerShape(4.dp),
                        color = tierStyle.bg,
                        border = BorderStroke(1.dp, tierStyle.border)
                    ) {
                        Text(
                            text = if (isPro) "Pro" else "Free",
                            fontSize = 10.sp,
                            fontWeight = FontWeight.Bold,
                            color = tierStyle.text,
                            modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp)
                        )
                    }
                }
            }
        }

        // Right: 双模型配额胶囊（与宿主行统一的高质感胶囊风格）+ 自适应状态徽章
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            RelayModelQuotaCapsule(
                modelName = "Gemini",
                percent = geminiPct,
                isSupported = true,
                isDark = isDark
            )
            RelayModelQuotaCapsule(
                modelName = "Claude",
                percent = claudePct,
                isSupported = isPro,
                isDark = isDark
            )

            // Standby Rank / State Badge（自适应宽度，避免死硬定宽造成的空洞）
            val status = MaterialTheme.statusColors
            val (badgeLabel, badgeBg, badgeText, badgeBorder) = when {
                isTokenInvalid -> Quadruple(
                    s.relayDialogStandbyInvalidToken,
                    status.errorContainer.copy(alpha = if (isDark) 0.55f else 0.70f),
                    status.onErrorContainer,
                    status.error.copy(alpha = if (isDark) 0.45f else 0.35f)
                )
                isCurrentServing && strategy == AccountPoolRelayStrategy.FAILOVER_RELAY -> Quadruple(
                    s.relayDialogStatusRelaying,
                    status.successContainer.copy(alpha = if (isDark) 0.55f else 0.70f),
                    status.onSuccessContainer,
                    status.success.copy(alpha = if (isDark) 0.45f else 0.35f)
                )
                isCurrentServing && strategy == AccountPoolRelayStrategy.RESET_FIRST -> Quadruple(
                    s.accountsBadgeExpiringServing,
                    status.warningContainer.copy(alpha = if (isDark) 0.55f else 0.70f),
                    status.onWarningContainer,
                    status.warning.copy(alpha = if (isDark) 0.45f else 0.35f)
                )
                !isIncluded -> Quadruple(
                    s.relayDialogStandbyExcluded,
                    MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.25f else 0.40f),
                    MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f),
                    MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.20f else 0.35f)
                )
                strategy == AccountPoolRelayStrategy.ROUND_ROBIN -> Quadruple(
                    s.relayDialogPoolMember,
                    status.successContainer.copy(alpha = if (isDark) 0.50f else 0.65f),
                    status.onSuccessContainer,
                    status.success.copy(alpha = if (isDark) 0.40f else 0.30f)
                )
                strategy == AccountPoolRelayStrategy.STICKY_SESSION -> Quadruple(
                    s.relayDialogSessionCandidate,
                    status.infoContainer.copy(alpha = if (isDark) 0.50f else 0.65f),
                    status.onInfoContainer,
                    status.info.copy(alpha = if (isDark) 0.40f else 0.30f)
                )
                standbyRank == StandbyRank.PRIMARY -> Quadruple(
                    s.relayDialogStandbyPrimary,
                    status.successContainer.copy(alpha = if (isDark) 0.50f else 0.65f),
                    status.onSuccessContainer,
                    status.success.copy(alpha = if (isDark) 0.40f else 0.30f)
                )
                standbyRank == StandbyRank.SECONDARY -> Quadruple(
                    s.relayDialogStandbySecondary,
                    status.infoContainer.copy(alpha = if (isDark) 0.50f else 0.65f),
                    status.onInfoContainer,
                    status.info.copy(alpha = if (isDark) 0.40f else 0.30f)
                )
                standbyRank == StandbyRank.LOW_QUOTA -> Quadruple(
                    s.relayDialogStandbyLowQuota,
                    status.warningContainer.copy(alpha = if (isDark) 0.50f else 0.70f),
                    status.onWarningContainer,
                    status.warning.copy(alpha = if (isDark) 0.45f else 0.35f)
                )
                else -> Quadruple(
                    s.relayDialogStandbyNormal,
                    MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.40f else 0.60f),
                    MaterialTheme.colorScheme.onSurfaceVariant,
                    MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.50f)
                )
            }

            Surface(
                shape = RoundedCornerShape(4.dp),
                color = badgeBg,
                border = BorderStroke(1.dp, badgeBorder),
                modifier = Modifier.defaultMinSize(minWidth = 56.dp)
            ) {
                Text(
                    text = badgeLabel,
                    fontSize = 10.sp,
                    fontWeight = FontWeight.Bold,
                    color = badgeText,
                    maxLines = 1,
                    softWrap = false,
                    textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                )
            }
        }
    }
}
