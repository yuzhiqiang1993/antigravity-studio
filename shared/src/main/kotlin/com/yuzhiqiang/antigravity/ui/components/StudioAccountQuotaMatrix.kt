package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.ui.animation.*
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors

/**
 * 仪表盘核心矩阵容器：
 * - 采用无缝 StudioCrossfade 交叉淡入溶解过渡动画，消除数据加载完成时的生硬跳变
 * - 支持流光骨架屏与真实配额仪表盘之间的丝滑切换
 */
@Composable
internal fun RingQuotaMatrixBlock(
    groups: List<QuotaGroup>,
    isDark: Boolean,
    isRefreshing: Boolean = false,
    modifier: Modifier = Modifier
) {
    Box(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 2.dp)
    ) {
        StudioCrossfade(
            targetState = groups,
            label = "quota_matrix_crossfade"
        ) { currentGroups ->
            if (currentGroups.isEmpty()) {
                // 骨架屏仪表盘：保持高度与正常卡片 100% 严格一致，流光呼吸加载
                QuotaDashboardSkeleton(
                    borderClr = if (isDark) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f) else MaterialTheme.colorScheme.primary.copy(
                        alpha = 0.15f
                    ), isDark = isDark, isRefreshing = isRefreshing
                )
            } else {
                val geminiGroup = currentGroups.firstOrNull { it.family == "gemini" } ?: currentGroups.firstOrNull()
                val claudeGroup = currentGroups.firstOrNull { it.family == "claude" } ?: currentGroups.getOrNull(1) ?: geminiGroup

                if (geminiGroup != null) {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        // 上部分: Gemini 模型族
                        RingFamilySection(group = geminiGroup, isDark = isDark)

                        if (claudeGroup != null && (claudeGroup != geminiGroup || currentGroups.size > 1)) {
                            HorizontalDivider(
                                color = if (isDark) Color.White.copy(alpha = 0.08f) else MaterialTheme.colorScheme.outlineVariant.copy(
                                    alpha = 0.4f
                                ),
                                thickness = 0.5.dp
                            )

                            // 下部分: Claude 模型族
                            RingFamilySection(group = claudeGroup, isDark = isDark)
                        }
                    }
                }
            }
        }
    }
}

/**
 * 仪表盘流光骨架屏组件：
 * 结构与真实数据 1:1 镜像，引入智能流光扫光 (studioShimmer)，保证高度 100% 绝对一致
 */
@Composable
private fun QuotaDashboardSkeleton(borderClr: Color, isDark: Boolean, isRefreshing: Boolean = false) {
    val s = strings()
    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        // 1. Gemini 模型骨架
        SkeletonFamilyBlock(title = s.accountsModelFamily("Gemini"), isDark = isDark, isRefreshing = isRefreshing)

        HorizontalDivider(color = borderClr.copy(alpha = 0.7f), thickness = 0.5.dp)

        // 2. Claude 模型骨架
        SkeletonFamilyBlock(title = s.accountsModelFamily("Claude"), isDark = isDark, isRefreshing = isRefreshing)
    }
}

@Composable
private fun SkeletonFamilyBlock(title: String, isDark: Boolean, isRefreshing: Boolean = false) {
    val s = strings()
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.bodyMedium.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = StudioDesignTokens.TextSize.body
                ),
                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.6f)
            )
            if (isRefreshing) {
                Box(
                    modifier = Modifier
                        .size(6.dp)
                        .clip(CircleShape)
                        .studioShimmer(shape = CircleShape, isDark = isDark)
                )
            }
        }

        SkeletonQuotaRow(title = s.accountsQuotaFiveHour, isDark = isDark, isRefreshing = isRefreshing)
        SkeletonQuotaRow(title = s.accountsQuotaWeekly, isDark = isDark, isRefreshing = isRefreshing)
    }
}

@Composable
private fun SkeletonQuotaRow(title: String, isDark: Boolean, isRefreshing: Boolean = false) {
    val s = strings()
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 2.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically
    ) {
        // 左侧骨架
        Column(
            modifier = Modifier.weight(1f).padding(end = 8.dp),
            verticalArrangement = Arrangement.spacedBy(3.dp)
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = StudioDesignTokens.TextSize.label,
                    fontWeight = FontWeight.SemiBold
                ),
                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.6f)
            )

            if (isRefreshing) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .height(10.dp)
                            .width(86.dp)
                            .studioShimmer(shape = RoundedCornerShape(3.dp), isDark = isDark)
                    )
                    Text(
                        text = s.accountsFetchingQuota,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = StudioDesignTokens.TextSize.resetCountdown
                        ),
                        color = MaterialTheme.colorScheme.primary.copy(alpha = 0.75f),
                        maxLines = 1
                    )
                }
            } else {
                Text(
                    text = s.accountsNoQuotaData,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = StudioDesignTokens.TextSize.resetCountdown,
                        fontWeight = FontWeight.Medium
                    ),
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f),
                    maxLines = 1
                )
            }
        }

        // 右侧骨架：占位数值 + 流光扫光空圆环
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text(
                text = "--%",
                style = MaterialTheme.typography.titleMedium.copy(
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Bold,
                    fontSize = StudioDesignTokens.TextSize.cardTitle
                ),
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f),
                textAlign = TextAlign.End,
                modifier = Modifier.width(42.dp)
            )

            // 占位圆环（流光动画）
            Box(
                modifier = Modifier
                    .size(22.dp)
                    .studioShimmer(shape = CircleShape, isDark = isDark)
            )
        }
    }
}


@Composable
private fun RingFamilySection(
    group: QuotaGroup,
    isDark: Boolean = MaterialTheme.colorScheme.surface.luminance() < 0.5f
) {
    val s = strings()
    val fiveHour = group.buckets.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }
        ?: group.buckets.firstOrNull()
    val weekly = group.buckets.firstOrNull { it.window == QuotaWindow.WEEKLY }
        ?: group.buckets.getOrNull(1)

    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        // 模型族标题 (核心模块主体：采用主色调 onSurface 饱满粗体)
        Text(
            text = s.accountsModelFamily(group.label),
            style = MaterialTheme.typography.bodyMedium.copy(
                fontWeight = FontWeight.Bold,
                fontSize = 13.5.sp
            ),
            color = MaterialTheme.colorScheme.onSurface
        )

        fiveHour?.let { item ->
            RingQuotaRow(groupName = group.label, title = s.accountsQuotaFiveHour, item = item, isDark = isDark)
        }

        weekly?.let { item ->
            RingQuotaRow(groupName = group.label, title = s.accountsQuotaWeekly, item = item, isDark = isDark)
        }
    }
}

/**
 * 单条配额环形条目：
 * - 左侧：名称 + 高亮倒计时
 * - 右侧：动态滚动递增数值 (Animated Numeric Counter) + 弹性 Spring 环形进度圈
 */
@Composable
private fun RingQuotaRow(
    groupName: String,
    title: String,
    item: ModelQuotaInfo,
    isDark: Boolean = MaterialTheme.colorScheme.surface.luminance() < 0.5f
) {
    val s = strings()
    val targetPct = item.percentage.coerceIn(0, 100)
    val barColor = StudioThemeColors.quotaColor(targetPct, isDark)
    val isFull = targetPct >= 100
    val countdown = item.formattedCountdown(s)
    val formattedDate = item.resetTimeEpochSeconds?.let { epochSec ->
        val date = java.util.Date(epochSec * 1000L)
        java.text.SimpleDateFormat("MM/dd HH:mm", java.util.Locale.getDefault()).format(date)
    }

    // 复用全局统一的智能记忆滚动数字计数动画 (首次挂载 snap 稳定呈现，数据真实变更才平滑动画)
    val animatedPctFloat by rememberAnimatedQuotaPercentage(targetPercentage = targetPct)

    // 精简沉稳倒计时与精确时间点 (2天 20小时后重置 · 08/28 14:53)，满额时使用独立的健康暗绿色
    val fullColor = StudioThemeColors.quotaColor(100, isDark)
    val textSecondary = MaterialTheme.colorScheme.onSurfaceVariant
    val textTertiary = if (isDark) Color(0xFF94A3B8) else Color(0xFF475569) // 方案 A：Slate-600 (7.1:1 AAA 高对比度)

    val descAnnotated = remember(targetPct, countdown, formattedDate, isFull, isDark, fullColor, textSecondary, textTertiary, s) {
        buildAnnotatedString {
            if (isFull) {
                withStyle(
                    SpanStyle(
                        color = fullColor,
                        fontWeight = FontWeight.SemiBold
                    )
                ) {
                    append(s.accountsQuotaFull)
                }
            } else {
                withStyle(
                    SpanStyle(
                        color = textSecondary,
                        fontWeight = FontWeight.SemiBold,
                        fontFamily = FontFamily.Monospace
                    )
                ) {
                    if (countdown != null) {
                        append(countdown)
                        append(s.accountsQuotaResetInSuffix)
                    } else {
                        append(s.accountsQuotaResetSoon)
                    }
                }
                if (formattedDate != null) {
                    withStyle(
                        SpanStyle(
                            color = textTertiary,
                            fontWeight = FontWeight.Normal,
                            fontFamily = FontFamily.Monospace
                        )
                    ) {
                        append(" ($formattedDate)")
                    }
                }
            }
        }
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 2.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically
    ) {
        // 左侧：名称 + 高亮完整时间文案
        Column(
            modifier = Modifier.weight(1f).padding(end = 8.dp),
            verticalArrangement = Arrangement.spacedBy(1.dp)
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.bodySmall.copy(
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium
                ),
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )

            Text(
                text = descAnnotated,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = StudioDesignTokens.TextSize.resetCountdown
                ),
                maxLines = 1
            )
        }

        // 右侧：绝对垂直拉齐的 [平滑滚动百分比] + [弹性 Spring 环形圈 Gauge]
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text(
                text = "${animatedPctFloat.toInt()}%",
                style = MaterialTheme.typography.titleMedium.copy(
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Bold,
                    fontSize = StudioDesignTokens.TextSize.cardTitle
                ),
                color = barColor,
                textAlign = TextAlign.End,
                modifier = Modifier.width(42.dp)
            )

            StudioCircularGauge(
                percentage = targetPct,
                barColor = barColor,
                size = 22.dp,
                strokeWidth = 3.dp
            )
        }
    }
}

@Composable
fun StudioAccountQuotaMatrix(
    groups: List<QuotaGroup>,
    isDark: Boolean,
    isRefreshing: Boolean = false,
    modifier: Modifier = Modifier
) = RingQuotaMatrixBlock(
    groups = groups,
    isDark = isDark,
    isRefreshing = isRefreshing,
    modifier = modifier
)
