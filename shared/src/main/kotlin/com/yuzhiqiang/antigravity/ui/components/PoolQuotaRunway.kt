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
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.ui.presentation.PoolFamilyQuotaSummary
import com.yuzhiqiang.antigravity.ui.presentation.PoolWindowQuota

/**
 * 账号池总配额全景大盘 (卡片化微型仪表面板)：
 * 采用模块化子卡片呈现，展示各模型族已获取配额的汇总点数、可用余量和账号数。
 */
@Composable
fun PoolQuotaRunway(
    summaries: List<PoolFamilyQuotaSummary>,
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
                    fontSize = 13.5.sp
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

        // 2. Gemini 模块微卡片
        PoolFamilyCard(
            label = "Gemini",
            summary = gemini,
            accent = if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7),
            isDark = isDark
        )

        // 3. Claude 模块微卡片
        PoolFamilyCard(
            label = "Claude",
            summary = claude,
            accent = if (isDark) Color(0xFFFB923C) else Color(0xFFD97706),
            isDark = isDark
        )
    }
}

@Composable
private fun PoolFamilyCard(
    label: String,
    summary: PoolFamilyQuotaSummary?,
    accent: Color,
    isDark: Boolean
) {
    val s = strings()
    val cardBg = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f)
    val cardBorder = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.55f)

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
            // 卡片 Header：彩色圆点 + 品牌名 + 健康度药丸
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(6.dp)
                            .clip(CircleShape)
                            .background(accent)
                    )
                    Text(
                        text = label,
                        style = MaterialTheme.typography.labelLarge.copy(
                            fontWeight = FontWeight.Bold,
                            fontSize = 12.5.sp
                        ),
                        color = accent
                    )
                }

                if (summary?.fiveHour != null) {
                    val percent = summary.fiveHour.overallPercentage
                    val badgeColor = getQuotaColor(percent, isDark)
                    Surface(
                        shape = RoundedCornerShape(4.dp),
                        color = badgeColor.copy(alpha = if (isDark) 0.22f else 0.14f),
                        border = BorderStroke(0.5.dp, badgeColor.copy(alpha = 0.4f))
                    ) {
                        Text(
                            text = "${s.accountsPoolQuotaAverageLabel} ${percent}%",
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontWeight = FontWeight.Bold,
                                fontSize = 10.5.sp
                            ),
                            color = badgeColor,
                            modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
                        )
                    }
                }
            }

            // 双周期指标列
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
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    PoolMetricColumn(
                        label = s.accountsPoolQuotaFiveHourLabel,
                        quota = summary.fiveHour,
                        isDark = isDark,
                        modifier = Modifier.weight(1f)
                    )
                    PoolMetricColumn(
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
private fun PoolMetricColumn(
    label: String,
    quota: PoolWindowQuota?,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val percent = quota?.overallPercentage ?: 0
    val quotaColor = getQuotaColor(percent, isDark)

    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(3.dp)) {
        // 周期与微型进度条
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold
                ),
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            // 进度条
            MiniLinearBar(
                percent = percent,
                barColor = quotaColor,
                modifier = Modifier.weight(1f)
            )
        }

        // 点数总计 (等宽字体)
        Text(
            text = quota?.let { "${it.remainingPercentSum}% / ${it.maxPercentSum}%" }
                ?: s.accountsPoolQuotaNoData,
            style = MaterialTheme.typography.labelSmall.copy(
                fontFamily = FontFamily.Monospace,
                fontWeight = FontWeight.Bold,
                fontSize = 12.sp
            ),
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1
        )

        // 账号数
        if (quota != null) {
            Text(
                text = s.accountsPoolQuotaSampleCount(quota.validAccountCount),
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 10.5.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                ),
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
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val track = if (isDark) Color(0xFF334155).copy(alpha = 0.7f) else Color(0xFFE2E8F0)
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
    return when {
        percent > 50 -> if (isDark) Color(0xFF34D399) else Color(0xFF10B981)
        percent > 20 -> if (isDark) Color(0xFFFBBF24) else Color(0xFFF59E0B)
        else -> if (isDark) Color(0xFFF87171) else Color(0xFFEF4444)
    }
}
