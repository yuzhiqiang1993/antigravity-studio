package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.presentation.PoolFamilyQuotaSummary
import com.yuzhiqiang.antigravity.ui.presentation.PoolWindowQuota
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import com.yuzhiqiang.antigravity.ui.theme.statusColors

/**
 * 账号池总配额全景大盘 (卡片化微型仪表面板)：
 * 采用模块化子卡片呈现，展示各模型族已获取配额的汇总点数、可用余量和账号数。
 */
@Composable
fun PoolQuotaRunway(
    summaries: List<PoolFamilyQuotaSummary>,
    activeTab: com.yuzhiqiang.antigravity.ui.screens.AccountModelTab = com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.GEMINI,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val gemini = summaries.firstOrNull { it.family == "gemini" }
    val claude = summaries.firstOrNull { it.family == "claude" }

    Column(
        modifier = modifier.width(320.dp).padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // 1. 顶部标题区
        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                text = s.accountsPoolQuotaOverview,
                style = MaterialTheme.typography.titleSmall.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 14.sp
                ),
                color = MaterialTheme.colorScheme.onSurface
            )
            Text(
                text = s.accountsPoolQuotaKnownOnly,
                style = MaterialTheme.typography.bodySmall.copy(
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f)
                )
            )
        }

        // 2 & 3. 按照当前激活的模型族优先展示
        if (activeTab == com.yuzhiqiang.antigravity.ui.screens.AccountModelTab.CLAUDE) {
            PoolFamilyCard(
                label = "Claude",
                summary = claude,
                accent = AppTokens.Brand.claude.accent,
                isDark = isDark,
                isActive = true
            )
            PoolFamilyCard(
                label = "Gemini",
                summary = gemini,
                accent = AppTokens.Brand.gemini.accent,
                isDark = isDark,
                isActive = false
            )
        } else {
            PoolFamilyCard(
                label = "Gemini",
                summary = gemini,
                accent = AppTokens.Brand.gemini.accent,
                isDark = isDark,
                isActive = true
            )
            PoolFamilyCard(
                label = "Claude",
                summary = claude,
                accent = AppTokens.Brand.claude.accent,
                isDark = isDark,
                isActive = false
            )
        }
    }
}

@Composable
private fun PoolFamilyCard(
    label: String,
    summary: PoolFamilyQuotaSummary?,
    accent: Color,
    isDark: Boolean,
    isActive: Boolean = false
) {
    val s = strings()
    val cardBg = if (isActive) {
        if (isDark) accent.copy(alpha = 0.08f) else accent.copy(alpha = 0.04f)
    } else {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f)
    }
    val cardBorder = if (isActive) {
        accent.copy(alpha = if (isDark) 0.45f else 0.55f)
    } else {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.55f)
    }

    val validAccountCount = summary?.effectiveCapacity?.validAccountCount
        ?: summary?.fiveHour?.validAccountCount
        ?: summary?.weekly?.validAccountCount
        ?: 0
    val weeklyExhaustedCount = summary?.weekly?.exhaustedAccountCount
        ?: summary?.effectiveCapacity?.exhaustedAccountCount
        ?: 0

    Surface(
        shape = RoundedCornerShape(8.dp),
        color = cardBg,
        border = BorderStroke(1.dp, cardBorder),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier.padding(10.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            // 卡片 Header：彩色圆点 + 品牌名 + 账号规模药丸徽章
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(8.dp)
                            .clip(CircleShape)
                            .background(accent)
                    )
                    Text(
                        text = label,
                        style = MaterialTheme.typography.labelLarge.copy(
                            fontWeight = FontWeight.Bold,
                            fontSize = 12.sp
                        ),
                        color = accent
                    )
                }

                if (validAccountCount > 0) {
                    val isExhaustedAlert = weeklyExhaustedCount > 0
                    val badgeBorder = if (isExhaustedAlert) {
                        MaterialTheme.statusColors.destructiveBorder
                    } else {
                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.3f else 0.5f)
                    }
                    val badgeBg = if (isExhaustedAlert) {
                        MaterialTheme.statusColors.destructiveContainer
                    } else {
                        MaterialTheme.colorScheme.surface.copy(alpha = if (isDark) 0.4f else 0.6f)
                    }
                    val badgeTextColor = if (isExhaustedAlert) {
                        MaterialTheme.statusColors.error
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.9f)
                    }

                    Surface(
                        shape = RoundedCornerShape(4.dp),
                        color = badgeBg,
                        border = BorderStroke(1.dp, badgeBorder)
                    ) {
                        Text(
                            text = if (isExhaustedAlert) {
                                "${s.accountsPoolQuotaSampleCount(validAccountCount)} · ${s.accountsPoolQuotaWeeklyExhaustedCount(weeklyExhaustedCount)}"
                            } else {
                                s.accountsPoolQuotaSampleCount(validAccountCount)
                            },

                            style = MaterialTheme.typography.labelSmall.copy(
                                fontWeight = FontWeight.Medium,
                                fontSize = 11.sp
                            ),
                            color = badgeTextColor,
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                        )
                    }
                }
            }

            // 双周期指标子卡片
            if (summary == null) {
                Text(
                    text = s.accountsPoolQuotaNoData,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            } else {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.Top,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    PoolWindowTile(
                        label = s.accountsPoolQuotaFiveHourLabel,
                        quota = summary.effectiveCapacity ?: summary.fiveHour,
                        isDark = isDark,
                        modifier = Modifier.weight(1f)
                    )
                    PoolWindowTile(
                        label = s.accountsPoolQuotaWeeklyLabel,
                        quota = summary.weekly,
                        isDark = isDark,
                        modifier = Modifier.weight(1f)
                    )
                }
            }
        }
    }
}

@Composable
private fun PoolWindowTile(
    label: String,
    quota: PoolWindowQuota?,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val percent = quota?.overallPercentage ?: 0
    val quotaColor = getQuotaColor(percent, isDark)
    val tileBg = MaterialTheme.colorScheme.surface.copy(alpha = if (isDark) 0.45f else 0.65f)
    val tileBorder = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.25f else 0.45f)

    Surface(
        shape = RoundedCornerShape(6.dp),
        color = tileBg,
        border = BorderStroke(1.dp, tileBorder),
        modifier = modifier
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 6.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            // 周期与健康度百分比
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = label,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold
                    ),
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                Text(
                    text = quota?.let { "$percent%" } ?: "--",
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontFamily = FontFamily.Monospace,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Bold
                    ),
                    color = quotaColor
                )
            }

            // 微型进度条
            MiniLinearBar(
                percent = percent,
                barColor = quotaColor,
                modifier = Modifier.fillMaxWidth()
            )

            // 点数总计 (分子/分母，去除冗余的重复百分号)
            Text(
                text = quota?.let { "${it.remainingPercentSum} / ${it.maxPercentSum}" }
                    ?: s.accountsPoolQuotaNoData,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Normal,
                    fontSize = 11.sp
                ),
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f),
                maxLines = 1
            )
        }
    }
}

@Composable
private fun MiniLinearBar(
    percent: Int,
    barColor: Color,
    modifier: Modifier = Modifier
) {
    val track = MaterialTheme.colorScheme.surfaceVariant
    val fraction = (percent / 100f).coerceIn(0f, 1f)

    Box(
        modifier = modifier
            .height(4.dp)
            .clip(RoundedCornerShape(2.dp))
            .background(track)
    ) {
        Box(
            modifier = Modifier
                .fillMaxHeight()
                .fillMaxWidth(fraction)
                .clip(RoundedCornerShape(2.dp))
                .background(barColor)
        )
    }
}

private fun getQuotaColor(percent: Int, isDark: Boolean): Color {
    return StudioThemeColors.quotaColor(percent, isDark)
}
