package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.SyncAlt
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
import com.yuzhiqiang.antigravity.ui.components.StudioDialogSurface
import com.yuzhiqiang.antigravity.ui.components.StudioSwitch
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors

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

private fun isAccountSufficient(
    acc: AccountInfo,
    quotas: Map<String, AccountQuotaSnapshot>,
    thresholdPercent: Int,
    candidateMinPercent: Int
): Boolean {
    if (isTokenInvalid(acc, quotas)) return false
    val snapshot = quotas[acc.id] ?: return false
    val isPro = isProAccount(acc, quotas)
    val checkQuotas = if (!isPro) {
        val geminiOnly = snapshot.relayCheckQuotas().filter { it.family == "gemini" || it.id.contains("gemini", ignoreCase = true) }
        if (geminiOnly.isNotEmpty()) geminiOnly else snapshot.relevantQuotasForFamily("gemini", null)
    } else {
        snapshot.relayCheckQuotas()
    }
    if (checkQuotas.isEmpty()) return false
    val thresholdFraction = thresholdPercent / 100.0
    val minFraction = candidateMinPercent / 100.0
    return checkQuotas.all { !it.isExhausted && it.remainingFraction >= minFraction && it.remainingFraction > thresholdFraction }
}

/**
 * 规范的预设选项 Chip 胶囊（1:1 对齐 Studio 全局预设选项规范）
 */
@Composable
private fun RelayPresetChip(
    selected: Boolean,
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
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

    Surface(
        modifier = modifier
            .clip(RoundedCornerShape(8.dp))
            .clickable(onClick = onClick),
        shape = RoundedCornerShape(8.dp),
        color = bg,
        border = BorderStroke(1.dp, borderClr)
    ) {
        Box(
            modifier = Modifier.padding(horizontal = 9.dp, vertical = 4.dp),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = label,
                fontSize = 11.5.sp,
                fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                color = textColor,
                maxLines = 1,
                softWrap = false
            )
        }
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

    val textColor = when {
        !isSupported || percent == null -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.55f)
        percent > 20 -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
        percent in 1..20 -> if (isDark) Color(0xFFFBBF24) else Color(0xFFD97706)
        else -> MaterialTheme.colorScheme.error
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
 * 宿主环境主账号列表行
 */
@Composable
private fun HostAccountRow(
    account: AccountInfo,
    quotas: Map<String, AccountQuotaSnapshot>,
    ideActiveEmail: String?,
    appCliActiveEmail: String?,
    totalHostCount: Int = 1,
    isPrivacyMode: Boolean,
    isCurrentlyRelayed: Boolean,
    isDark: Boolean,
    s: com.yuzhiqiang.antigravity.i18n.sections.CoreStrings
) {
    val displayEmail = if (isPrivacyMode) AppLog.maskEmail(account.email) else account.email
    val initialLetter = (account.displayName.ifBlank { account.email }).firstOrNull()?.toString() ?: "A"
    val isIde = !ideActiveEmail.isNullOrBlank() && account.email.equals(ideActiveEmail, ignoreCase = true)
    val isExplicitAppCli = !appCliActiveEmail.isNullOrBlank() && account.email.equals(appCliActiveEmail, ignoreCase = true)
    val isImplicitAppCli = appCliActiveEmail.isNullOrBlank() && (
        (isIde && totalHostCount <= 1) || (!isIde)
    )
    val isAppCli = isExplicitAppCli || isImplicitAppCli
    val isPro = isProAccount(account, quotas)
    val geminiPct = getGeminiRemainingPercent(account, quotas)
    val claudePct = if (isPro) getClaudeRemainingPercent(account, quotas) else null

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        // Left: Avatar + Identity + Badges
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.weight(1f, fill = false)
        ) {
            AccountAvatar(letter = initialLetter, isDark = isDark)

            Column(verticalArrangement = Arrangement.spacedBy(2.dp), modifier = Modifier.weight(1f, fill = false)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = displayEmail,
                        style = MaterialTheme.typography.bodyMedium.copy(
                            fontFamily = FontFamily.Monospace,
                            fontWeight = FontWeight.Bold,
                            fontSize = 13.sp
                        ),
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
                                fontSize = 11.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    // Host role badge
                    val hostRoleStyle = StudioBadgeColors.hostBadge(
                        isDualActive = isIde && isAppCli,
                        isIdeActive = isIde,
                        isDark = isDark
                    )
                    val hostRoleLabel = when {
                        isIde && isAppCli -> s.relayDialogHostRoleDual
                        isIde -> s.relayDialogHostRoleIde
                        isAppCli -> s.relayDialogHostRoleAppCli
                        else -> s.relayDialogHostRoleDefault
                    }
                    Surface(
                        shape = RoundedCornerShape(4.dp),
                        color = hostRoleStyle.bg,
                        border = BorderStroke(1.dp, hostRoleStyle.border)
                    ) {
                        Text(
                            text = hostRoleLabel,
                            fontSize = 10.sp,
                            fontWeight = FontWeight.Bold,
                            color = hostRoleStyle.text,
                            modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp)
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
                            modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp)
                        )
                    }

                    // Serving status badge
                    val servingBadgeStyle = if (isCurrentlyRelayed) {
                        StudioBadgeColors.suspendedBadge(isDark)
                    } else {
                        StudioBadgeColors.relayServingBadge(isDark)
                    }
                    val servingLabel = if (isCurrentlyRelayed) {
                        s.relayDialogHostStatusRelayed
                    } else {
                        s.relayDialogHostStatusDirect
                    }
                    Surface(
                        shape = RoundedCornerShape(4.dp),
                        color = servingBadgeStyle.bg,
                        border = BorderStroke(1.dp, servingBadgeStyle.border)
                    ) {
                        Text(
                            text = servingLabel,
                            fontSize = 10.sp,
                            fontWeight = FontWeight.Bold,
                            color = servingBadgeStyle.text,
                            modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp)
                        )
                    }
                }
            }
        }

        // Right: Dual Model Quotas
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
        }
    }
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

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(6.dp))
            .clickable { onToggleIncluded(!isIncluded) }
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

        // Right: Dual Model Quotas + Standby Rank Badge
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

            // Standby Rank / State Badge
            val (badgeLabel, badgeBg, badgeText, badgeBorder) = when {
                isTokenInvalid -> Quadruple(
                    s.relayDialogStandbyInvalidToken,
                    if (isDark) Color(0xFFEF4444).copy(alpha = 0.18f) else Color(0xFFFEE2E2),
                    if (isDark) Color(0xFFF87171) else Color(0xFFDC2626),
                    if (isDark) Color(0xFFEF4444).copy(alpha = 0.40f) else Color(0xFFFCA5A5)
                )
                isCurrentServing -> Quadruple(
                    s.relayDialogStatusRelaying,
                    if (isDark) Color(0xFF10B981).copy(alpha = 0.22f) else Color(0xFFECFDF5),
                    if (isDark) Color(0xFF34D399) else Color(0xFF047857),
                    Color(0xFF10B981).copy(alpha = 0.45f)
                )
                !isIncluded -> Quadruple(
                    s.relayDialogStandbyExcluded,
                    if (isDark) Color.White.copy(alpha = 0.05f) else Color(0xFFF3F4F6),
                    MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f),
                    if (isDark) Color.White.copy(alpha = 0.10f) else Color(0xFFE5E7EB)
                )
                standbyRank == StandbyRank.PRIMARY -> Quadruple(
                    s.relayDialogStandbyPrimary,
                    if (isDark) Color(0xFF10B981).copy(alpha = 0.20f) else Color(0xFFD1FAE5),
                    if (isDark) Color(0xFF34D399) else Color(0xFF047857),
                    Color(0xFF10B981).copy(alpha = 0.45f)
                )
                standbyRank == StandbyRank.SECONDARY -> Quadruple(
                    s.relayDialogStandbySecondary,
                    if (isDark) Color(0xFF0D9488).copy(alpha = 0.20f) else Color(0xFFCCFBF1),
                    if (isDark) Color(0xFF5EEAD4) else Color(0xFF0F766E),
                    if (isDark) Color(0xFF0D9488).copy(alpha = 0.45f) else Color(0xFF99F6E4)
                )
                standbyRank == StandbyRank.LOW_QUOTA -> Quadruple(
                    s.relayDialogStandbyLowQuota,
                    if (isDark) Color(0xFFF59E0B).copy(alpha = 0.16f) else Color(0xFFFFFBEB),
                    if (isDark) Color(0xFFFCD34D) else Color(0xFFB45309),
                    Color(0xFFF59E0B).copy(alpha = 0.40f)
                )
                else -> Quadruple(
                    s.relayDialogStandbyNormal,
                    if (isDark) Color.White.copy(alpha = 0.08f) else Color(0xFFF3F4F6),
                    if (isDark) Color(0xFFD1D5DB) else Color(0xFF4B5563),
                    if (isDark) Color.White.copy(alpha = 0.18f) else Color(0xFFD1D5DB).copy(alpha = 0.60f)
                )
            }

            Surface(
                shape = RoundedCornerShape(4.dp),
                color = badgeBg,
                border = BorderStroke(1.dp, badgeBorder)
            ) {
                Text(
                    text = badgeLabel,
                    fontSize = 10.sp,
                    fontWeight = FontWeight.Bold,
                    color = badgeText,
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
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    var relayEnabled by remember { mutableStateOf(config.enabled) }
    var strategy by remember { mutableStateOf(config.strategy) }
    var thresholdPercent by remember {
        mutableStateOf(if (config.preemptiveThresholdPercent > 0) config.preemptiveThresholdPercent else 5)
    }
    var candidateMinPercent by remember {
        mutableStateOf(if (config.candidateMinPercent > 0) config.candidateMinPercent else 15)
    }
    var notifyOnRelay by remember { mutableStateOf(config.notifyOnRelay) }
    var excludedIds by remember { mutableStateOf(config.excludedAccountIds.toSet()) }
    var searchQuery by remember { mutableStateOf("") }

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

    val servingIds = remember(servingAccountId, hostServingAccounts) {
        val set = mutableSetOf<String>()
        if (servingAccountId != null) set.add(servingAccountId)
        set.addAll(hostServingAccounts.values)
        set
    }

    val isCurrentlyRelaying = relayEnabled && (
        hostServingAccounts.values.any { sid -> effectiveHostAccounts.none { it.id == sid } } ||
        (servingAccountId != null && effectiveHostAccounts.none { it.id == servingAccountId })
    )

    // 搜索过滤
    val filteredCandidates = remember(candidateAccounts, searchQuery) {
        if (searchQuery.isBlank()) candidateAccounts
        else {
            val q = searchQuery.trim().lowercase()
            candidateAccounts.filter { acc ->
                acc.email.lowercase().contains(q) ||
                        (acc.customNote?.lowercase()?.contains(q) == true) ||
                        (acc.profile.name?.lowercase()?.contains(q) == true)
            }
        }
    }

    val targetCandidates = if (searchQuery.isNotBlank()) filteredCandidates else candidateAccounts
    val selectedCandidateCount = remember(candidateAccounts, excludedIds) {
        candidateAccounts.count { !excludedIds.contains(it.id) }
    }

    // 计算待命顺位 (严格按内核短板仲裁规则与 candidateMinPercent / thresholdPercent 进行顺位仲裁)
    val includedCandidates = remember(candidateAccounts, excludedIds) {
        candidateAccounts.filter { !excludedIds.contains(it.id) }
    }
    val standbyOrderedIds = remember(includedCandidates, quotas, servingIds, thresholdPercent, candidateMinPercent) {
        includedCandidates
            .filter { acc ->
                !servingIds.contains(acc.id) &&
                !isTokenInvalid(acc, quotas) &&
                isAccountSufficient(acc, quotas, thresholdPercent, candidateMinPercent)
            }
            .sortedByDescending { getAccountMinPercent(it, quotas) ?: 0 }
            .map { it.id }
    }
    val primaryStandbyId = standbyOrderedIds.firstOrNull()
    val secondaryStandbyId = standbyOrderedIds.getOrNull(1)

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        StudioDialogSurface(
            modifier = Modifier
                .widthIn(min = 720.dp, max = 780.dp)
                .fillMaxWidth(0.92f)
                .padding(16.dp),
            shape = RoundedCornerShape(24.dp)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 24.dp, vertical = 20.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                // 1. 顶部 Header (总开关与状态一体化 G1)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(34.dp)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.6f else 0.8f)),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.SyncAlt,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(19.dp)
                            )
                        }
                        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                text = s.relayDialogTitle,
                                style = MaterialTheme.typography.titleMedium.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 17.sp
                                )
                            )
                            Text(
                                text = s.relayDialogSubtitle,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }

                    // 右侧状态微胶囊 + 总开关 + 关闭按钮
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Surface(
                            shape = RoundedCornerShape(10.dp),
                            color = if (!relayEnabled) {
                                MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f)
                            } else if (isCurrentlyRelaying) {
                                MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.22f else 0.12f)
                            } else {
                                Color(0xFF10B981).copy(alpha = if (isDark) 0.2f else 0.12f)
                            },
                            border = BorderStroke(
                                1.dp,
                                if (!relayEnabled) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
                                else if (isCurrentlyRelaying) MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
                                else Color(0xFF10B981).copy(alpha = 0.35f)
                            )
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(6.dp)
                                        .clip(CircleShape)
                                        .background(
                                            if (!relayEnabled) MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f)
                                            else if (isCurrentlyRelaying) MaterialTheme.colorScheme.primary
                                            else Color(0xFF10B981)
                                        )
                                )
                                Text(
                                    text = if (!relayEnabled) s.relayDialogStatusDisabled
                                    else if (isCurrentlyRelaying) s.relayDialogStatusRelaying
                                    else s.relayDialogStatusEnabled,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.SemiBold
                                    ),
                                    color = if (!relayEnabled) MaterialTheme.colorScheme.onSurfaceVariant
                                    else if (isCurrentlyRelaying) MaterialTheme.colorScheme.primary
                                    else if (isDark) Color(0xFF34D399) else Color(0xFF059669)
                                )
                            }
                        }

                        StudioSwitch(
                            checked = relayEnabled,
                            onCheckedChange = { relayEnabled = it }
                        )

                        IconButton(onClick = onDismiss, modifier = Modifier.size(32.dp)) {
                            Icon(
                                imageVector = Icons.Outlined.Close,
                                contentDescription = s.commonClose,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))

                // 2. 宿主环境主账号卡片 (宿主清晰独立隔离 G2)
                Surface(
                    shape = RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.18f else 0.28f),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.22f else 0.35f)),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 14.dp, vertical = 9.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Dns,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier.size(14.dp)
                                )
                                Text(
                                    text = s.relayDialogHostSectionTitle,
                                    style = MaterialTheme.typography.labelLarge.copy(
                                        fontWeight = FontWeight.Bold,
                                        fontSize = 12.5.sp
                                    ),
                                    color = MaterialTheme.colorScheme.onSurface
                                )
                            }
                            Text(
                                text = s.relayDialogHostSectionSubtitle,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f)
                            )
                        }

                        if (effectiveHostAccounts.isEmpty()) {
                            Text(
                                text = s.relayDialogHostEmpty,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f),
                                modifier = Modifier.padding(vertical = 4.dp)
                            )
                        } else {
                            effectiveHostAccounts.forEachIndexed { idx, hostAcc ->
                                if (idx > 0) {
                                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.2f))
                                }
                                val isHostRelayed = if (hostServingAccounts.isNotEmpty()) {
                                    val sid = hostServingAccounts[hostAcc.id]
                                    sid != null && sid != hostAcc.id
                                } else {
                                    servingAccountId != null && servingAccountId != hostAcc.id && (effectiveHostAccounts.size <= 1 || hostAcc.id == effectiveHostAccounts.firstOrNull()?.id)
                                }
                                HostAccountRow(
                                    account = hostAcc,
                                    quotas = quotas,
                                    ideActiveEmail = ideActiveEmail,
                                    appCliActiveEmail = appCliActiveEmail,
                                    totalHostCount = effectiveHostAccounts.size,
                                    isPrivacyMode = isPrivacyMode,
                                    isCurrentlyRelayed = isHostRelayed,
                                    isDark = isDark,
                                    s = s
                                )
                            }
                        }
                    }
                }

                // 3. 调度策略与换号规则面板 (G5)
                Surface(
                    shape = RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.18f else 0.28f),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.22f else 0.35f)),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 14.dp, vertical = 9.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        // 1. 调度策略
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = s.relayDialogStrategyLabel,
                                style = MaterialTheme.typography.bodyMedium.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 12.5.sp
                                )
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                listOf(
                                    AccountPoolRelayStrategy.FAILOVER_RELAY to s.relayDialogStrategyFailover,
                                    AccountPoolRelayStrategy.STICKY_SESSION to s.relayDialogStrategySticky,
                                    AccountPoolRelayStrategy.ROUND_ROBIN to s.relayDialogStrategyRoundRobin
                                ).forEach { (st, label) ->
                                    RelayPresetChip(
                                        selected = strategy == st,
                                        label = label,
                                        onClick = { strategy = st }
                                    )
                                }
                            }
                        }

                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.15f else 0.25f))

                        // 2. 提前换号阈值
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = s.relayDialogThresholdLabel,
                                style = MaterialTheme.typography.bodyMedium.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 12.5.sp
                                )
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                listOf(
                                    3 to "≤ 3%",
                                    5 to "≤ 5% ${s.relayDialogRecommendedSuffix}",
                                    10 to "≤ 10%",
                                    15 to "≤ 15%",
                                    20 to "≤ 20%"
                                ).forEach { (pct, label) ->
                                    RelayPresetChip(
                                        selected = thresholdPercent == pct,
                                        label = label,
                                        onClick = { thresholdPercent = pct }
                                    )
                                }
                            }
                        }

                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.15f else 0.25f))

                        // 3. 备用号最低剩余额度
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = s.relayDialogCandidateMinLabel,
                                style = MaterialTheme.typography.bodyMedium.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 12.5.sp
                                )
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                listOf(
                                    10 to "≥ 10%",
                                    15 to "≥ 15% ${s.relayDialogRecommendedSuffix}",
                                    20 to "≥ 20%",
                                    30 to "≥ 30%",
                                    50 to "≥ 50%"
                                ).forEach { (minPct, label) ->
                                    RelayPresetChip(
                                        selected = candidateMinPercent == minPct,
                                        label = label,
                                        onClick = { candidateMinPercent = minPct }
                                    )
                                }
                            }
                        }

                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.15f else 0.25f))

                        // 4. 换号桌面通知
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Column(verticalArrangement = Arrangement.spacedBy(1.dp)) {
                                Text(
                                    text = s.relayDialogNotifyLabel,
                                    style = MaterialTheme.typography.bodyMedium.copy(
                                        fontWeight = FontWeight.Bold,
                                        fontSize = 12.5.sp
                                    )
                                )
                                Text(
                                    text = s.relayDialogNotifyDesc,
                                    style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.sp),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                                )
                            }
                            StudioSwitch(
                                checked = notifyOnRelay,
                                onCheckedChange = { notifyOnRelay = it }
                            )
                        }
                    }
                }

                // 4. 中间备用账号候选池 (G4, G6, G7)
                Column(
                    modifier = Modifier.fillMaxWidth(),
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

                            RelayToolbarButton(
                                label = s.relayDialogSelectSufficient,
                                onClick = {
                                    val sufficientIds = targetCandidates
                                        .filter { isAccountSufficient(it, quotas, thresholdPercent, candidateMinPercent) }
                                        .map { it.id }
                                        .toSet()
                                    val targetIds = targetCandidates.map { it.id }.toSet()
                                    excludedIds = (excludedIds + targetIds) - sufficientIds
                                },
                                isDark = isDark
                            )

                            RelaySearchField(
                                value = searchQuery,
                                onValueChange = { searchQuery = it },
                                placeholder = s.relayDialogSearchPlaceholder,
                                isDark = isDark,
                                modifier = Modifier
                                    .width(160.dp)
                                    .height(28.dp)
                            )
                        }
                    }

                    // 空候选安全防御警示 (G7)
                    if (relayEnabled && selectedCandidateCount == 0) {
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = if (isDark) Color(0xFF78350F).copy(alpha = 0.35f) else Color(0xFFFEF3C7),
                            border = BorderStroke(1.dp, if (isDark) Color(0xFFF59E0B).copy(alpha = 0.5f) else Color(0xFFFCD34D)),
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
                                    tint = if (isDark) Color(0xFFFBBF24) else Color(0xFFD97706),
                                    modifier = Modifier.size(16.dp)
                                )
                                Text(
                                    text = s.relayDialogEmptyCandidateWarning,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = if (isDark) Color(0xFFFDE68A) else Color(0xFF92400E)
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
                            .heightIn(min = 140.dp, max = 240.dp)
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
                                Text(
                                    text = s.relayDialogCandidateEmptySearch,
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
                                    val isLow = if (minPct != null) (minPct <= thresholdPercent || minPct < candidateMinPercent) else false

                                    val rank = when {
                                        tokenInvalid -> StandbyRank.INVALID_TOKEN
                                        isCurrentServing -> StandbyRank.SERVING
                                        !isIncluded -> StandbyRank.EXCLUDED
                                        isLow -> StandbyRank.LOW_QUOTA
                                        acc.id == primaryStandbyId -> StandbyRank.PRIMARY
                                        acc.id == secondaryStandbyId -> StandbyRank.SECONDARY
                                        else -> StandbyRank.STANDBY
                                    }

                                    CandidateAccountRow(
                                        account = acc,
                                        quotas = quotas,
                                        isPrivacyMode = isPrivacyMode,
                                        isIncluded = isIncluded,
                                        isCurrentServing = isCurrentServing,
                                        standbyRank = rank,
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

                // 5. 底部固定操作栏 (恢复默认保持开关状态不变 G6)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    TextButton(
                        onClick = {
                            strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
                            thresholdPercent = 5
                            candidateMinPercent = 15
                            notifyOnRelay = true
                            excludedIds = emptySet()
                            // relayEnabled 保持当前用户的状态不变
                        }
                    ) {
                        Text(
                            text = s.relayDialogResetDefault,
                            fontSize = 12.5.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }

                    Row(
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        TextButton(onClick = onDismiss) {
                            Text(s.commonCancel, fontSize = 12.5.sp)
                        }

                        Button(
                            onClick = {
                                onSave(
                                    config.copy(
                                        enabled = relayEnabled,
                                        strategy = strategy,
                                        enablePreemptiveRelay = true,
                                        preemptiveThresholdPercent = if (thresholdPercent > 0) thresholdPercent else 5,
                                        candidateMinPercent = candidateMinPercent,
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
    }
}
