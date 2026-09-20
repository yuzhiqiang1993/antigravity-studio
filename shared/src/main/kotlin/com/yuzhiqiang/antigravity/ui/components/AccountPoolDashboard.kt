package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.AltRoute
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.PowerSettingsNew
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.logging.AppLog

import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

/**
 * 账号池调度紧凑看板（AccountPoolDashboard）
 * 专精呈现多策略（主备接力、负载均衡、会话隔离）自适应调度指标与账号流转。
 * 支持独立卡片模式与顶栏内嵌微胶囊模式（inlineMode）。
 */
@Composable
fun AccountPoolDashboard(
    accounts: List<AccountInfo>,
    quotas: Map<String, AccountQuotaSnapshot>,
    relayConfig: AccountPoolRelayConfig,
    hostAccount: AccountInfo?,
    servingAccount: AccountInfo?,
    standbyAccounts: List<AccountInfo>,
    isRelaying: Boolean,
    isPrivacyMode: Boolean,
    onOpenSettings: () -> Unit,
    onToggleEnabled: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
    wrapInCard: Boolean = true
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val strategy = relayConfig.strategy

    // 提取当前备用账号 (接力中展示当前代跑账号；非接力展示唯一的首选待命账号)
    val currentBackupAccount = if (isRelaying && servingAccount != null) {
        servingAccount
    } else {
        standbyAccounts.firstOrNull()
    }

    // 辅助提取账号在保状态下的最小余量百分比 (涵盖 5 小时主力与周额度短板)
    fun getAccountRemainingPercent(acc: AccountInfo): Int? {
        val snapshot = quotas[acc.id] ?: return null
        val checkQuotas = snapshot.relayCheckQuotas()
        if (checkQuotas.isEmpty()) return null
        val minFraction = checkQuotas.map { it.remainingFraction }.minOrNull() ?: return null
        return (minFraction * 100).toInt().coerceIn(0, 100)
    }

    // 计算当前参与调度的健康账号集合 (排除黑名单且配额 > 阈值)
    val healthyPoolAccounts = remember(accounts, quotas, relayConfig) {
        accounts.filter { acc ->
            if (relayConfig.excludedAccountIds.contains(acc.id)) return@filter false
            val snapshot = quotas[acc.id] ?: return@filter true
            val checkQuotas = snapshot.relayCheckQuotas()
            if (checkQuotas.isEmpty()) return@filter true
            val thresholdFraction = if (relayConfig.enablePreemptiveRelay && relayConfig.preemptiveThresholdPercent > 0) {
                relayConfig.preemptiveThresholdPercent / 100.0
            } else {
                0.0
            }
            checkQuotas.all { !it.isExhausted && it.remainingFraction > thresholdFraction && it.percentage > (thresholdFraction * 100).toInt() }
        }
    }

    // 策略显示名
    val strategyName = when (strategy) {
        AccountPoolRelayStrategy.FAILOVER_RELAY -> s.accountsPoolStrategyRelay
        AccountPoolRelayStrategy.ROUND_ROBIN -> s.accountsPoolStrategyRoundRobin
        AccountPoolRelayStrategy.STICKY_SESSION -> s.accountsPoolStrategySticky
    }

    val content = @Composable {
        if (!relayConfig.enabled) {
            // 未开启状态：优雅引导条
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(
                        horizontal = StudioDesignTokens.Padding.topBarHorizontal,
                        vertical = 8.dp
                    ),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                // 1. 左侧：图标 + 标题 + "未开启" 徽标 + "检测到 X 个账号"
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    StudioTooltip(text = s.accountsRelayTooltip) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(26.dp)
                                    .clip(CircleShape)
                                    .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.6f else 0.8f)),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.AutoMirrored.Outlined.AltRoute,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                                    modifier = Modifier.size(16.dp)
                                )
                            }

                            Text(
                                text = s.accountsAggregatePoolTitle,
                                style = MaterialTheme.typography.titleSmall.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 14.sp
                                ),
                                maxLines = 1,
                                softWrap = false,
                                color = MaterialTheme.colorScheme.onSurface
                            )
                        }
                    }

                    // 状态徽标微胶囊: 未开启
                    Surface(
                        shape = RoundedCornerShape(10.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.5.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(6.dp)
                                    .clip(CircleShape)
                                    .background(MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f))
                            )
                            Text(
                                text = s.accountsBadgeDisabled,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.SemiBold
                                ),
                                maxLines = 1,
                                softWrap = false,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }

                    Text(
                        text = s.accountsRelayDetectAccounts(accounts.size),
                        style = MaterialTheme.typography.bodySmall.copy(
                            fontSize = 12.sp
                        ),
                        maxLines = 1,
                        softWrap = false,
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                    )
                }

                // 2. 中间：价值引导说明
                Text(
                    text = s.accountsRelayDisabledGuide,
                    style = MaterialTheme.typography.bodySmall.copy(
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Normal
                    ),
                    maxLines = 1,
                    softWrap = false,
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                    modifier = Modifier.padding(horizontal = 8.dp)
                )

                // 3. 右侧：[调度配置] + [开启调度]
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    // 次级按钮：调度配置 (呼出配置弹窗)
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.3f else 0.45f)),
                        modifier = Modifier
                            .clip(RoundedCornerShape(8.dp))
                            .clickable(onClick = onOpenSettings)
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Settings,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(13.dp)
                            )
                            Text(
                                text = s.accountsRelayConfigureBtn,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                softWrap = false,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }

                    // 主要按钮：开启调度 (一键直开)
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.22f else 0.12f),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.55f)),
                        modifier = Modifier
                            .clip(RoundedCornerShape(8.dp))
                            .clickable { onToggleEnabled(true) }
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Bolt,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(14.dp)
                            )
                            Text(
                                text = s.accountsRelayEnableBtn,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Bold,
                                maxLines = 1,
                                softWrap = false,
                                color = MaterialTheme.colorScheme.primary
                            )
                        }
                    }
                }
            }
        } else {
            // 已开启状态：极简精致三段式跑道
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(
                        horizontal = StudioDesignTokens.Padding.topBarHorizontal,
                        vertical = 8.dp
                    ),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                // 1. 左侧：标识 + 策略微胶囊（去除多余徽标，纯粹干净）
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    StudioTooltip(text = s.accountsRelayTooltip) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(26.dp)
                                    .clip(CircleShape)
                                    .background(MaterialTheme.colorScheme.primaryContainer),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.AutoMirrored.Outlined.AltRoute,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier.size(16.dp)
                                )
                            }

                            Text(
                                text = s.accountsAggregatePoolTitle,
                                style = MaterialTheme.typography.titleSmall.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 14.sp
                                ),
                                maxLines = 1,
                                softWrap = false,
                                color = MaterialTheme.colorScheme.onSurface
                            )
                        }
                    }

                    // 策略胶囊 (可点击直达配置)
                    StudioTooltip(text = "当前策略：$strategyName (点击调整调度规则)") {
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.5f else 0.65f),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .clickable(onClick = onOpenSettings)
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 7.dp, vertical = 3.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Text(
                                    text = strategyName,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.SemiBold
                                    ),
                                    maxLines = 1,
                                    softWrap = false,
                                    color = MaterialTheme.colorScheme.onSurface
                                )
                                Icon(
                                    imageVector = Icons.Outlined.Tune,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                                    modifier = Modifier.size(11.dp)
                                )
                            }
                        }
                    }
                }

                // 2. 中间：自适应核心指标跑道 (全局居中，去除多余修饰性标签与多余数量角标)
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .padding(horizontal = 10.dp),
                    contentAlignment = Alignment.Center
                ) {
                    when (strategy) {
                        AccountPoolRelayStrategy.FAILOVER_RELAY -> {
                            // 主备接力：展示单一备用待命或接力代跑账号（全自动榨干换号，无需冗余指标）
                            if (currentBackupAccount != null) {
                                val isCurrentServing = isRelaying && servingAccount?.id == currentBackupAccount.id
                                val currentEmail = if (isPrivacyMode) AppLog.maskEmail(currentBackupAccount.email) else currentBackupAccount.email
                                RelayAccountPill(
                                    role = if (isCurrentServing) s.accountsBadgeRelayServing else s.accountsPipelineRolePrimaryStandby,
                                    email = currentEmail,
                                    quotaPercent = getAccountRemainingPercent(currentBackupAccount),
                                    isActive = isCurrentServing,
                                    isDark = isDark
                                )
                            }
                        }

                        AccountPoolRelayStrategy.ROUND_ROBIN -> {
                            // 负载均衡：全池协同健康账号数 + 活跃账号胶囊（纯粹直接）
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Surface(
                                    shape = RoundedCornerShape(8.dp),
                                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f),
                                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
                                ) {
                                    Text(
                                        text = s.accountsPoolRunwayRoundRobinDesc(healthyPoolAccounts.size),
                                        style = MaterialTheme.typography.labelSmall.copy(
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.Medium
                                        ),
                                        maxLines = 1,
                                        softWrap = false,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp)
                                    )
                                }

                                if (servingAccount != null) {
                                    val servingEmail = if (isPrivacyMode) AppLog.maskEmail(servingAccount.email) else servingAccount.email
                                    RelayAccountPill(
                                        role = "活跃",
                                        email = servingEmail,
                                        quotaPercent = getAccountRemainingPercent(servingAccount),
                                        isActive = true,
                                        isDark = isDark
                                    )
                                }
                            }
                        }

                        AccountPoolRelayStrategy.STICKY_SESSION -> {
                            // 会话隔离：隔离池账号数胶囊（纯粹直接）
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Surface(
                                    shape = RoundedCornerShape(8.dp),
                                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f),
                                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
                                ) {
                                    Text(
                                        text = s.accountsPoolRunwayStickyDesc(healthyPoolAccounts.size),
                                        style = MaterialTheme.typography.labelSmall.copy(
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.Medium
                                        ),
                                        maxLines = 1,
                                        softWrap = false,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp)
                                    )
                                }
                            }
                        }
                    }
                }

                // 3. 右侧控制动作区：[⚙ 调度配置] + [⏻ 停用调度] (优雅中性次级按钮，拒绝粗暴大红)
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    // 次级按钮：调度配置
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.3f else 0.45f)),
                        modifier = Modifier
                            .clip(RoundedCornerShape(8.dp))
                            .clickable(onClick = onOpenSettings)
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Settings,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(13.dp)
                            )
                            Text(
                                text = s.accountsRelayConfigureBtn,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                softWrap = false,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }

                    // 停用调度按钮 (与配置按钮保持统一的中性质感，微弱暗红点缀，绝不抢戏)
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.5f),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.3f else 0.45f)),
                        modifier = Modifier
                            .clip(RoundedCornerShape(8.dp))
                            .clickable { onToggleEnabled(false) }
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.PowerSettingsNew,
                                contentDescription = null,
                                tint = if (isDark) Color(0xFFEF4444).copy(alpha = 0.85f) else Color(0xFFDC2626).copy(alpha = 0.85f),
                                modifier = Modifier.size(13.dp)
                            )
                            Text(
                                text = s.accountsRelayDisableBtn,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                softWrap = false,
                                color = if (isDark) Color(0xFFEF4444).copy(alpha = 0.85f) else Color(0xFFDC2626).copy(alpha = 0.85f)
                            )
                        }
                    }
                }
            }
        }
    }

    if (wrapInCard) {
        StudioCard(
            modifier = modifier.fillMaxWidth(),
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card)
        ) {
            content()
        }
    } else {
        Box(modifier = modifier.fillMaxWidth()) {
            content()
        }
    }
}

/**
 * 极简账号胶囊（RelayAccountPill）
 * 结构：[角色徽标] [单行邮箱] [电量百分比]
 * 采用严格的单行防挤压保护与微圆角设计，纯粹呈现状态，排版优雅清爽。
 */
@Composable
private fun RelayAccountPill(
    role: String,
    email: String,
    quotaPercent: Int? = null,
    isActive: Boolean = false,
    isDark: Boolean
) {
    Surface(
        shape = RoundedCornerShape(8.dp),
        color = if (isActive) Color(0xFF10B981).copy(alpha = if (isDark) 0.22f else 0.12f)
        else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f),
        border = BorderStroke(
            1.dp,
            if (isActive) Color(0xFF10B981).copy(alpha = 0.50f)
            else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
        )
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            // 角色微徽标
            Surface(
                shape = RoundedCornerShape(4.dp),
                color = if (isActive) Color(0xFF10B981).copy(alpha = if (isDark) 0.28f else 0.16f)
                else MaterialTheme.colorScheme.onSurface.copy(alpha = 0.08f)
            ) {
                Text(
                    text = role,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Bold
                    ),
                    maxLines = 1,
                    softWrap = false,
                    color = if (isActive) {
                        if (isDark) Color(0xFF10B981) else Color(0xFF047857)
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    },
                    modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp)
                )
            }

            // 邮箱单行防挤压截断 (max 180dp)
            Text(
                text = email,
                style = MaterialTheme.typography.bodySmall.copy(
                    fontFamily = FontFamily.Monospace,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium
                ),
                maxLines = 1,
                softWrap = false,
                overflow = TextOverflow.Ellipsis,
                color = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier.widthIn(max = 180.dp)
            )

            // 余量百分比（永不折行）
            if (quotaPercent != null) {
                Text(
                    text = "${quotaPercent}%",
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontFamily = FontFamily.Monospace,
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.Bold
                    ),
                    softWrap = false,
                    maxLines = 1,
                    color = if (quotaPercent > 20) {
                        if (isActive) {
                            if (isDark) Color(0xFF10B981) else Color(0xFF047857)
                        } else MaterialTheme.colorScheme.onSurfaceVariant
                    } else {
                        MaterialTheme.colorScheme.error
                    }
                )
            }
        }
    }
}
