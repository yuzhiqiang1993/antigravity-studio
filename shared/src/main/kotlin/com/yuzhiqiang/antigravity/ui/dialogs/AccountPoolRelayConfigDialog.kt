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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Computer
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.automirrored.outlined.AltRoute
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.*
import androidx.compose.runtime.*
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
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.ui.theme.statusColors
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
import com.yuzhiqiang.antigravity.ui.components.StudioDialogSurface
import com.yuzhiqiang.antigravity.ui.components.StudioSwitch
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import antigravity_studio.shared.generated.resources.*
import org.jetbrains.compose.resources.painterResource

private enum class StandbyRank {
    PRIMARY,
    SECONDARY,
    STANDBY,
    LOW_QUOTA,
    INVALID_TOKEN,
    EXCLUDED,
    SERVING
}

private data class Quadruple<A, B, C, D>(val first: A, val second: B, val third: C, val fourth: D)

private fun getGeminiRemainingPercent(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Int? {
    val snapshot = quotas[acc.id] ?: return null
    val qList = snapshot.relevantQuotasForFamily("gemini", null)
    if (qList.isNotEmpty()) {
        val minFraction = qList.map { it.remainingFraction }.minOrNull() ?: return null
        return (minFraction * 100).toInt().coerceIn(0, 100)
    }
    val pro = snapshot.geminiProQuota() ?: return null
    return (pro.remainingFraction * 100).toInt().coerceIn(0, 100)
}

private fun getClaudeRemainingPercent(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Int? {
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

private fun isProAccount(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Boolean {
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

private fun getAccountWeeklyPercent(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Int? {
    val snapshot = quotas[acc.id] ?: return null
    if (snapshot.isForbidden || snapshot.isError) return 0
    val weekly = snapshot.weeklyQuotas()
    if (weekly.isNotEmpty()) {
        return weekly.map { if (it.isExhausted) 0 else it.percentage }.minOrNull()
    }
    return 100
}

private fun getAccountFiveHourPercent(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Int? {
    val snapshot = quotas[acc.id] ?: return null
    if (snapshot.isForbidden || snapshot.isError) return 0
    val fiveHours = snapshot.relayCheckQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
    if (fiveHours.isNotEmpty()) {
        return fiveHours.map { if (it.isExhausted) 0 else it.percentage }.minOrNull()
    }
    return getAccountMinPercent(acc, quotas)
}

private fun getAccountMinPercent(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Int? {
    val snapshot = quotas[acc.id] ?: return null
    val isPro = isProAccount(acc, quotas)
    val checkQuotas = if (!isPro) {
        val geminiOnly = snapshot.relayCheckQuotas().filter { it.family == "gemini" || it.id.contains("gemini", ignoreCase = true) }
        if (geminiOnly.isNotEmpty()) geminiOnly else snapshot.relevantQuotasForFamily("gemini", null)
    } else {
        snapshot.relayCheckQuotas()
    }
    if (checkQuotas.isEmpty()) return null
    val minFraction = checkQuotas.map { it.remainingFraction }.minOrNull() ?: return null
    return (minFraction * 100).toInt().coerceIn(0, 100)
}

private fun isTokenInvalid(acc: AccountInfo, quotas: Map<String, AccountQuotaSnapshot>): Boolean {
    if (acc.tokens.refreshToken.isBlank()) return true
    val snapshot = quotas[acc.id]
    return snapshot?.isForbidden == true || snapshot?.isError == true || acc.status == AccountStatus.EXPIRED || acc.status == AccountStatus.ERROR
}

private fun isAccountAvailable(
    acc: AccountInfo,
    quotas: Map<String, AccountQuotaSnapshot>
): Boolean {
    if (isTokenInvalid(acc, quotas)) return false
    val snapshot = quotas[acc.id] ?: return true
    val isPro = isProAccount(acc, quotas)
    val checkQuotas = if (!isPro) {
        val geminiOnly = snapshot.relayCheckQuotas().filter { it.family == "gemini" || it.id.contains("gemini", ignoreCase = true) }
        if (geminiOnly.isNotEmpty()) geminiOnly else snapshot.relevantQuotasForFamily("gemini", null)
    } else {
        snapshot.relayCheckQuotas()
    }
    if (checkQuotas.isEmpty()) return true
    return checkQuotas.any { !it.isExhausted && it.percentage > 0 }
}

/**
 * 规范的预设选项 Chip 胶囊（1:1 对齐 Studio 全局预设选项规范）
 */
@Composable
private fun RelayPresetChip(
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
                modifier = Modifier.padding(horizontal = 9.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Text(
                    text = label,
                    fontSize = 11.5.sp,
                    fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                    color = textColor,
                    maxLines = 1,
                    softWrap = false
                )
                if (isRecommended) {
                    Text(
                        text = "★",
                        fontSize = 9.5.sp,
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
private fun RelayModelQuotaCapsule(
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
        shape = RoundedCornerShape(5.dp),
        color = bg,
        border = BorderStroke(1.dp, borderClr)
    ) {
        Text(
            text = text,
            fontSize = 11.sp,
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
private fun AccountAvatar(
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
private fun RelayToolbarButton(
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
                fontSize = 11.5.sp,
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
private fun RelayFilterChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    isDark: Boolean,
    modifier: Modifier = Modifier,
    leadingIcon: (@Composable () -> Unit)? = null,
    tooltip: String? = null
) {
    val bg = if (selected) {
        MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.22f else 0.12f)
    } else {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.3f else 0.45f)
    }
    val borderClr = if (selected) {
        MaterialTheme.colorScheme.primary.copy(alpha = 0.8f)
    } else {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.25f else 0.4f)
    }
    val textColor = if (selected) {
        MaterialTheme.colorScheme.primary
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }

    val chipContent: @Composable () -> Unit = {
        Surface(
            shape = RoundedCornerShape(6.dp),
            color = bg,
            border = BorderStroke(1.dp, borderClr),
            modifier = modifier
                .clip(RoundedCornerShape(6.dp))
                .clickable(onClick = onClick)
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (leadingIcon != null) {
                    leadingIcon()
                }
                Text(
                    text = label,
                    fontSize = 11.5.sp,
                    fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                    color = textColor
                )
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
private fun RelaySearchField(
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
            fontSize = 11.5.sp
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
                    .padding(horizontal = 7.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Search,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f),
                    modifier = Modifier.size(13.dp)
                )
                Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                    if (value.isEmpty()) {
                        Text(
                            text = placeholder,
                            fontSize = 11.sp,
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
private fun CandidateAccountRow(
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
    s: com.yuzhiqiang.antigravity.i18n.sections.CoreStrings
) {
    val displayEmail = if (isPrivacyMode) AppLog.maskEmail(account.email) else account.email
    val initialLetter = (account.displayName.ifBlank { account.email }).firstOrNull()?.toString() ?: "A"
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
            ) { onToggleIncluded(!isIncluded) }
            .hoverable(rowInteractionSource)
            .pointerHoverIcon(PointerIcon.Hand)
            .padding(horizontal = 6.dp, vertical = 5.dp),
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
                onCheckedChange = onToggleIncluded
            )

            AccountAvatar(letter = initialLetter, isDark = isDark)

            Column(verticalArrangement = Arrangement.spacedBy(1.dp), modifier = Modifier.weight(1f, fill = false)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = displayEmail,
                        fontSize = 12.5.sp,
                        fontFamily = FontFamily.Monospace,
                        fontWeight = if (isIncluded) FontWeight.SemiBold else FontWeight.Normal,
                        color = if (isIncluded) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.55f),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )

                    if (!account.customNote.isNullOrBlank()) {
                        Surface(
                            shape = RoundedCornerShape(4.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f)),
                            modifier = Modifier.widthIn(max = 120.dp)
                        ) {
                            Text(
                                text = account.customNote,
                                fontSize = 10.5.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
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
                            fontSize = 9.5.sp,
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

/**
 * 智能切号与自动接力配置对话框（严格遵循 Antigravity Studio 桌面端弹窗排版规范）
 */
@Composable
fun AccountPoolRelayConfigDialog(
    config: AccountPoolRelayConfig,
    accounts: List<AccountInfo>,
    hostAccounts: List<AccountInfo> = emptyList(),
    servingAccountId: String? = null,
    hostServingAccounts: Map<String, String> = emptyMap(),
    ideActiveEmail: String? = null,
    appCliActiveEmail: String? = null,
    quotas: Map<String, AccountQuotaSnapshot> = emptyMap(),
    isPrivacyMode: Boolean = false,
    onSave: (AccountPoolRelayConfig) -> Unit,
    onDismiss: () -> Unit
) {
    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        AccountPoolRelayPanel(
            config = config,
            accounts = accounts,
            hostAccounts = hostAccounts,
            servingAccountId = servingAccountId,
            hostServingAccounts = hostServingAccounts,
            ideActiveEmail = ideActiveEmail,
            appCliActiveEmail = appCliActiveEmail,
            quotas = quotas,
            isPrivacyMode = isPrivacyMode,
            onSave = onSave,
            onDismiss = onDismiss
        )
    }
}

/**
 * 弹窗内容主体：与窗口容器解耦，便于预览与快照自检。
 */
@Composable
internal fun AccountPoolRelayPanel(
    config: AccountPoolRelayConfig,
    accounts: List<AccountInfo>,
    hostAccounts: List<AccountInfo> = emptyList(),
    servingAccountId: String? = null,
    hostServingAccounts: Map<String, String> = emptyMap(),
    ideActiveEmail: String? = null,
    appCliActiveEmail: String? = null,
    quotas: Map<String, AccountQuotaSnapshot> = emptyMap(),
    isPrivacyMode: Boolean = false,
    onSave: (AccountPoolRelayConfig) -> Unit,
    onDismiss: () -> Unit
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    var strategy by remember { mutableStateOf(config.strategy) }
    var notifyOnRelay by remember { mutableStateOf(config.notifyOnRelay) }
    var excludedIds by remember { mutableStateOf(config.excludedAccountIds.toSet()) }
    var searchQuery by remember { mutableStateOf("") }
    var filterOnlyClaudeAvailable by remember { mutableStateOf(false) }

    // 宿主账号防御性回退，确保即使调用方未传 hostAccounts 也能从上下文解析 (G2)
    val effectiveHostAccounts = remember(hostAccounts, accounts, ideActiveEmail, appCliActiveEmail) {
        if (hostAccounts.isNotEmpty()) {
            hostAccounts
        } else {
            val list = mutableListOf<AccountInfo>()
            if (!ideActiveEmail.isNullOrBlank()) {
                accounts.firstOrNull { it.email.equals(ideActiveEmail, ignoreCase = true) }?.let { list.add(it) }
            }
            val appCliAccount = if (!appCliActiveEmail.isNullOrBlank()) {
                accounts.firstOrNull { it.email.equals(appCliActiveEmail, ignoreCase = true) }
            } else {
                accounts.firstOrNull { it.isActive }
            }
            if (appCliAccount != null) {
                list.add(appCliAccount)
            }
            if (list.isEmpty() && accounts.isNotEmpty()) {
                list.add(accounts.first())
            }
            list.distinctBy { it.id }
        }
    }

    val hostIds = remember(effectiveHostAccounts) { effectiveHostAccounts.map { it.id }.toSet() }
    val candidateAccounts = remember(accounts, hostIds) {
        accounts.filter { !hostIds.contains(it.id) }
    }

    val hasScreenedClaude = remember(candidateAccounts) {
        candidateAccounts.any { it.claudeStatus != ClaudeStatus.UNTESTED }
    }
    val availableClaudeCount = remember(candidateAccounts) {
        candidateAccounts.count { it.claudeStatus == ClaudeStatus.AVAILABLE }
    }

    val servingIds = remember(servingAccountId, hostServingAccounts) {
        val set = mutableSetOf<String>()
        if (servingAccountId != null) set.add(servingAccountId)
        set.addAll(hostServingAccounts.values)
        set
    }


    // 搜索过滤与 Claude 可用性快捷筛选
    val filteredCandidates = remember(candidateAccounts, searchQuery, filterOnlyClaudeAvailable) {
        val baseList = if (filterOnlyClaudeAvailable) {
            candidateAccounts.filter { it.claudeStatus == ClaudeStatus.AVAILABLE }
        } else {
            candidateAccounts
        }
        if (searchQuery.isBlank()) {
            baseList
        } else {
            val q = searchQuery.trim().lowercase()
            baseList.filter { acc ->
                acc.email.lowercase().contains(q) ||
                        (acc.customNote?.lowercase()?.contains(q) == true) ||
                        (acc.profile.name?.lowercase()?.contains(q) == true)
            }
        }
    }

    val targetCandidates = if (searchQuery.isNotBlank() || filterOnlyClaudeAvailable) filteredCandidates else candidateAccounts
    val selectedCandidateCount = remember(candidateAccounts, excludedIds) {
        candidateAccounts.count { !excludedIds.contains(it.id) }
    }

    // 计算单一待命首选 (周额度最多优先，周额度相同时看 5 小时额度最多)
    val includedCandidates = remember(candidateAccounts, excludedIds) {
        candidateAccounts.filter { !excludedIds.contains(it.id) }
    }
    val standbyOrderedIds = remember(includedCandidates, quotas, servingIds) {
        includedCandidates
            .filter { acc ->
                !servingIds.contains(acc.id) &&
                !isTokenInvalid(acc, quotas) &&
                isAccountAvailable(acc, quotas)
            }
            .sortedWith { a, b ->
                val aWeekly = getAccountWeeklyPercent(a, quotas) ?: 100
                val bWeekly = getAccountWeeklyPercent(b, quotas) ?: 100
                if (aWeekly != bWeekly) {
                    bWeekly.compareTo(aWeekly) // 降序：周额度最多优先
                } else {
                    val a5h = getAccountFiveHourPercent(a, quotas) ?: 100
                    val b5h = getAccountFiveHourPercent(b, quotas) ?: 100
                    b5h.compareTo(a5h) // 降序：5小时额度最多优先
                }
            }
            .map { it.id }
    }
    val primaryStandbyId = standbyOrderedIds.firstOrNull()

    StudioDialogSurface(
            modifier = Modifier
                .widthIn(min = 780.dp, max = 920.dp)
                .heightIn(min = 600.dp, max = 840.dp)
                .fillMaxWidth(0.92f)
                .fillMaxHeight(0.88f)
                .padding(16.dp),
            shape = RoundedCornerShape(24.dp)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(horizontal = 22.dp, vertical = 16.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                // 1. 顶部 Header (总开关与状态一体化 G1)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        modifier = Modifier
                            .weight(1f, fill = false)
                            .padding(end = 16.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(34.dp)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.6f else 0.8f)),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Outlined.AltRoute,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(19.dp)
                            )
                        }
                        Column(
                            verticalArrangement = Arrangement.spacedBy(2.dp),
                            modifier = Modifier.weight(1f, fill = false)
                        ) {
                            Text(
                                text = s.relayDialogTitle,
                                style = MaterialTheme.typography.titleMedium.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 17.sp
                                ),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            Text(
                                text = s.relayDialogSubtitle,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    // 右侧：关闭按钮
                    IconButton(onClick = onDismiss, modifier = Modifier.size(32.dp)) {
                        Icon(
                            imageVector = Icons.Outlined.Close,
                            contentDescription = s.commonClose,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))

                // 2. 调度策略与换号规则面板
                Surface(
                    shape = RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.16f else 0.25f),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.22f else 0.35f)),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    // 调度策略与换号规则表单（定宽标签 + 紧凑预设胶囊）
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                        verticalArrangement = Arrangement.spacedBy(7.dp)
                    ) {
                            // 行 1: 调度策略胶囊组（左）+ 换号桌面通知开关（右）
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                                    modifier = Modifier
                                        .weight(1f, fill = false)
                                        .padding(end = 12.dp)
                                ) {
                                    Text(
                                        text = s.relayDialogStrategyLabel,
                                        style = MaterialTheme.typography.bodyMedium.copy(
                                            fontWeight = FontWeight.Bold,
                                            fontSize = 12.sp
                                        )
                                    )
                                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                        listOf(
                                            Triple(AccountPoolRelayStrategy.FAILOVER_RELAY, s.relayDialogStrategyFailover, s.relayDialogStrategyFailoverTooltip),
                                            Triple(AccountPoolRelayStrategy.STICKY_SESSION, s.relayDialogStrategySticky, s.relayDialogStrategyStickyTooltip),
                                            Triple(AccountPoolRelayStrategy.ROUND_ROBIN, s.relayDialogStrategyRoundRobin, s.relayDialogStrategyRoundRobinTooltip)
                                        ).forEach { (st, label, tooltipText) ->
                                            RelayPresetChip(
                                                selected = strategy == st,
                                                label = label,
                                                tooltip = tooltipText,
                                                isRecommended = st == AccountPoolRelayStrategy.FAILOVER_RELAY,
                                                onClick = { strategy = st }
                                            )
                                        }
                                    }
                                }

                                StudioTooltip(text = s.relayDialogNotifyDesc) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(6.dp))
                                            .clickable { notifyOnRelay = !notifyOnRelay }
                                            .padding(horizontal = 4.dp, vertical = 2.dp)
                                    ) {
                                        Text(
                                            text = s.relayDialogNotifyLabel,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.Medium,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant
                                        )
                                        StudioSwitch(
                                            checked = notifyOnRelay,
                                            onCheckedChange = { notifyOnRelay = it }
                                        )
                                    }
                                }
                            }

                            // 动态策略单行说明条
                            val currentStrategyDesc = when (strategy) {
                                AccountPoolRelayStrategy.FAILOVER_RELAY -> s.relayDialogStrategyFailoverDesc
                                AccountPoolRelayStrategy.STICKY_SESSION -> s.relayDialogStrategyStickyDesc
                                AccountPoolRelayStrategy.ROUND_ROBIN -> s.relayDialogStrategyRoundRobinDesc
                            }
                            Surface(
                                shape = RoundedCornerShape(6.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.22f else 0.40f),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.15f else 0.25f)),
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Info,
                                        contentDescription = null,
                                        modifier = Modifier.size(13.dp),
                                        tint = MaterialTheme.colorScheme.primary.copy(alpha = 0.85f)
                                    )
                                    Text(
                                        text = currentStrategyDesc,
                                        fontSize = 11.5.sp,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                        }
                    }

                // 4. 中间备用账号候选池 (G4, G6, G7 - 自适应撑满全部可用剩余空间)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    // Toolbar 行
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Text(
                                text = s.relayDialogCandidateSectionTitle,
                                style = MaterialTheme.typography.bodyMedium.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 13.sp
                                )
                            )
                            Surface(
                                shape = RoundedCornerShape(6.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.4f else 0.6f),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))
                            ) {
                                Text(
                                    text = s.relayDialogCandidateCount(selectedCandidateCount, candidateAccounts.size),
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                )
                            }
                        }

                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (hasScreenedClaude) {
                                val chipLabel = if (availableClaudeCount > 0) {
                                    "${s.relayDialogFilterClaudeAvailable} ($availableClaudeCount)"
                                } else {
                                    s.relayDialogFilterClaudeAvailable
                                }
                                RelayFilterChip(
                                    label = chipLabel,
                                    selected = filterOnlyClaudeAvailable,
                                    onClick = { filterOnlyClaudeAvailable = !filterOnlyClaudeAvailable },
                                    isDark = isDark,
                                    tooltip = s.relayDialogFilterClaudeAvailableTooltip,
                                    leadingIcon = {
                                        Icon(
                                            painter = painterResource(Res.drawable.ic_claude),
                                            contentDescription = null,
                                            modifier = Modifier.size(13.dp),
                                            tint = Color.Unspecified
                                        )
                                    }
                                )
                            }

                            RelayToolbarButton(
                                label = s.relayDialogSelectAll,
                                onClick = {
                                    excludedIds = excludedIds - targetCandidates.map { it.id }.toSet()
                                },
                                isDark = isDark
                            )

                            RelayToolbarButton(
                                label = s.relayDialogDeselectAll,
                                onClick = {
                                    excludedIds = excludedIds + targetCandidates.map { it.id }.toSet()
                                },
                                isDark = isDark
                            )

                            RelaySearchField(
                                value = searchQuery,
                                onValueChange = { searchQuery = it },
                                placeholder = s.relayDialogSearchPlaceholder,
                                isDark = isDark,
                                modifier = Modifier
                                    .width(180.dp)
                                    .height(28.dp)
                            )
                        }
                    }

                    // 空候选安全防御警示 (G7)
                    if (config.enabled && selectedCandidateCount == 0) {
                        val status = MaterialTheme.statusColors
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = status.warningContainer.copy(alpha = if (isDark) 0.50f else 0.70f),
                            border = BorderStroke(1.dp, status.warning.copy(alpha = if (isDark) 0.5f else 0.4f)),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.WarningAmber,
                                    contentDescription = null,
                                    tint = status.warning,
                                    modifier = Modifier.size(16.dp)
                                )
                                Text(
                                    text = s.relayDialogEmptyCandidateWarning,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = status.onWarningContainer
                                )
                            }
                        }
                    }

                    // 独立固定视口与内部滚动条 (G6)
                    val candidateScrollState = rememberScrollState()
                    Surface(
                        shape = RoundedCornerShape(10.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.15f else 0.22f),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.20f else 0.35f)),
                        modifier = Modifier
                            .fillMaxWidth()
                            .weight(1f)
                    ) {
                        if (candidateAccounts.isEmpty()) {
                            Box(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .padding(20.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = s.relayDialogCandidateEmptyList,
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        } else if (filteredCandidates.isEmpty()) {
                            Box(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .padding(20.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                val emptyMsg = if (filterOnlyClaudeAvailable && searchQuery.isBlank()) {
                                    s.relayDialogEmptyClaudeAvailable
                                } else {
                                    s.relayDialogCandidateEmptySearch
                                }
                                Text(
                                    text = emptyMsg,
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        } else {
                            Column(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .verticalScroll(candidateScrollState)
                                    .padding(horizontal = 8.dp, vertical = 4.dp)
                            ) {
                                filteredCandidates.forEachIndexed { index, acc ->
                                    val isIncluded = !excludedIds.contains(acc.id)
                                    val isCurrentServing = servingIds.contains(acc.id)
                                    val tokenInvalid = isTokenInvalid(acc, quotas)
                                    val minPct = getAccountMinPercent(acc, quotas)
                                    val isExhausted = minPct != null && minPct <= 0

                                    val rank = when {
                                        tokenInvalid -> StandbyRank.INVALID_TOKEN
                                        isCurrentServing -> StandbyRank.SERVING
                                        !isIncluded -> StandbyRank.EXCLUDED
                                        isExhausted -> StandbyRank.LOW_QUOTA
                                        acc.id == primaryStandbyId -> StandbyRank.PRIMARY
                                        else -> StandbyRank.STANDBY
                                    }

                                    CandidateAccountRow(
                                        account = acc,
                                        quotas = quotas,
                                        isPrivacyMode = isPrivacyMode,
                                        isIncluded = isIncluded,
                                        isCurrentServing = isCurrentServing,
                                        standbyRank = rank,
                                        strategy = strategy,
                                        isTokenInvalid = tokenInvalid,
                                        onToggleIncluded = { checked ->
                                            excludedIds = if (checked) excludedIds - acc.id else excludedIds + acc.id
                                        },
                                        isDark = isDark,
                                        s = s
                                    )
                                    if (index < filteredCandidates.size - 1) {
                                        HorizontalDivider(
                                            color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.15f),
                                            modifier = Modifier.padding(horizontal = 6.dp)
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))

                // 5. 底部固定操作栏
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.End),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    TextButton(onClick = onDismiss) {
                        Text(s.commonCancel, fontSize = 12.5.sp)
                    }

                    Button(
                        onClick = {
                            onSave(
                                config.copy(
                                    strategy = strategy,
                                    enablePreemptiveRelay = false,
                                    preemptiveThresholdPercent = 0,
                                    candidateMinPercent = 0,
                                    excludedAccountIds = excludedIds.toList(),
                                    notifyOnRelay = notifyOnRelay
                                )
                            )
                            onDismiss()
                        },
                        shape = RoundedCornerShape(8.dp),
                        contentPadding = PaddingValues(horizontal = 18.dp, vertical = 0.dp),
                        modifier = Modifier.height(34.dp)
                    ) {
                        Text(s.commonSave, fontSize = 12.5.sp, fontWeight = FontWeight.Bold)
                    }
                }
            }
        }
}
