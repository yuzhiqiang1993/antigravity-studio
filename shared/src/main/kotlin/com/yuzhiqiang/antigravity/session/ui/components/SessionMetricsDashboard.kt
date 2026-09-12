package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.session.domain.model.MessageRole
import com.yuzhiqiang.antigravity.session.domain.model.SessionDetail
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens

/**
 * 会话核心指标仪表盘 (SessionMetricsDashboard):
 * 采用现代水平磁贴浮岛呈现 5 大关键量化指标：
 * 1. ⏱️ 交互周期与总耗时 (Duration)
 * 2. 👣 步骤分布 (User 问 / Assistant 答 / Tool 工具)
 * 3. 🪙 Token 消耗总量 (带输入/输出明细)
 * 4. 🧠 主要大模型 (Primary AI Model)
 * 5. 💾 物理存储体积 (Size)
 */
@Composable
fun SessionMetricsDashboard(
    summary: SessionSummary,
    detail: SessionDetail?,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    // 1. 计算耗时
    val durationText = remember(summary, detail) {
        val calculatedSpan = if (detail != null && detail.messages.size >= 2) {
            val first = detail.messages.first().timestampEpochMillis
            val last = detail.messages.last().timestampEpochMillis
            if (first > 0L && last > first) last - first else summary.updatedAtEpochMillis - summary.createdAtEpochMillis
        } else {
            summary.updatedAtEpochMillis - summary.createdAtEpochMillis
        }
        formatDuration(calculatedSpan.coerceAtLeast(0L))
    }

    // 2. 步骤分布统计
    val (userCount, assistantCount, toolCount) = remember(detail, summary) {
        if (detail != null && detail.messages.isNotEmpty()) {
            val u = detail.messages.count { it.role == MessageRole.USER }
            val a = detail.messages.count { it.role == MessageRole.ASSISTANT }
            val t = detail.messages.count { it.role == MessageRole.TOOL_EXECUTION }
            Triple(u, a, t)
        } else {
            Triple(1, 1, (summary.stepCount - 2).coerceAtLeast(0))
        }
    }

    // 3. 模型名称解析
    val modelName = remember(detail, s) {
        detail?.messages?.firstOrNull { it.role == MessageRole.ASSISTANT && !it.modelName.isNullOrBlank() }?.modelName
            ?: s.sessionsDefaultOfficialModel
    }

    // 4. Token 消耗统计
    val totalTokens = remember(summary, detail) {
        if (summary.totalTokens > 0L) {
            summary.totalTokens
        } else if (detail != null) {
            detail.messages.sumOf { it.inputTokens + it.outputTokens }
        } else {
            0L
        }
    }

    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.md),
        color = StudioGlassTokens.cardBackgroundColor(isDark),
        border = BorderStroke(1.dp, StudioGlassTokens.cleanBorderColor(isDark)),
        modifier = modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            // 1. ⏱️ 交互耗时
            MetricTile(
                icon = Icons.Outlined.Timer,
                label = s.sessionsMetricDuration,
                value = durationText
            )

            VerticalDivider(
                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f),
                modifier = Modifier.height(24.dp).padding(horizontal = 8.dp)
            )

            // 2. 👣 步骤与交互
            MetricTile(
                icon = Icons.Outlined.LinearScale,
                label = s.sessionsMetricInteractions,
                value = s.sessionsStepsCount(summary.stepCount),
                subText = s.sessionsInteractionsDetail(userCount, toolCount)
            )

            VerticalDivider(
                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f),
                modifier = Modifier.height(24.dp).padding(horizontal = 8.dp)
            )

            // 3. 🪙 Token 消耗
            MetricTile(
                icon = Icons.Outlined.Token,
                label = s.sessionsMetricTokens,
                value = if (totalTokens > 0L) "${totalTokens} Tk" else s.sessionsTokensUncounted
            )

            VerticalDivider(
                color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f),
                modifier = Modifier.height(24.dp).padding(horizontal = 8.dp)
            )

            // 4. 💾 物理存储与模型
            MetricTile(
                icon = Icons.Outlined.Storage,
                label = s.sessionsMetricSize,
                value = formatBytes(summary.sizeBytes),
                subText = modelName.replace("gemini-", "").take(12)
            )
        }
    }
}

@Composable
private fun RowScope.MetricTile(
    icon: ImageVector,
    label: String,
    value: String,
    subText: String? = null
) {
    Row(
        modifier = Modifier.weight(1f),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Box(
            modifier = Modifier
                .size(32.dp)
                .clip(RoundedCornerShape(8.dp))
                .background(MaterialTheme.colorScheme.primary.copy(alpha = 0.10f)),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                modifier = Modifier.size(16.dp),
                tint = MaterialTheme.colorScheme.primary
            )
        }
        Column(
            modifier = Modifier.weight(1f, fill = false),
            verticalArrangement = Arrangement.spacedBy(1.dp)
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Medium),
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.70f),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            Row(
                verticalAlignment = Alignment.Bottom,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = value,
                    style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                if (subText != null) {
                    Text(
                        text = subText,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.60f),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }
    }
}

