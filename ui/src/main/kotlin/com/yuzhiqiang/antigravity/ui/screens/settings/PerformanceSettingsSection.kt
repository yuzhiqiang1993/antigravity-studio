package com.yuzhiqiang.antigravity.ui.screens.settings

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CleaningServices
import androidx.compose.material.icons.outlined.Memory
import androidx.compose.material.icons.outlined.Speed
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.components.StatusBadge
import com.yuzhiqiang.antigravity.ui.components.StudioCard
import com.yuzhiqiang.antigravity.ui.presentation.RuntimePerformanceSnapshot
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens

@Composable
fun PerformanceSettingsSection(
    performanceSnapshot: RuntimePerformanceSnapshot,
    onTrimMemory: () -> Unit,
    s: Strings,
    modifier: Modifier = Modifier
) {
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val isCpuIdle = performanceSnapshot.processNormalizedCpuPercent < 1.0

    StudioCard(modifier = modifier.fillMaxWidth()) {
        Column(
            modifier = Modifier.padding(horizontal = AppTokens.Spacing.card, vertical = AppTokens.Spacing.md),
            verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs)
        ) {
            SettingsCardTitle(Icons.Outlined.Speed, s.settingsPerfRealtimeTitle)
            Spacer(Modifier.height(2.dp))
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = AppTokens.Spacing.sm),
                horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.md)
            ) {
                ResourceMonitorPanel(
                    icon = Icons.Outlined.Speed,
                    title = s.settingsProcessCpuLabel,
                    subtitle = s.settingsProcessCpuDesc,
                    primaryValue = performanceSnapshot.formattedNormalizedCpu,
                    primaryTag = "(${s.settingsProcessCpuNormalizedLabel})",
                    topEndMeta = "${s.settingsSystemCpuLabel}: ${performanceSnapshot.formattedSystemCpu}",
                    progress = (performanceSnapshot.processNormalizedCpuPercent / 100.0).toFloat().coerceIn(0f, 1f),
                    bottomStartMeta = "${s.settingsProcessCpuPerCoreLabel}: ${performanceSnapshot.formattedProcessCpu}",
                    bottomEndMeta = "${performanceSnapshot.availableProcessors} ${s.settingsPerfCoreCountLabel}",
                    isDark = isDark,
                    modifier = Modifier.weight(1f),
                    badge = {
                        StatusBadge(
                            text = if (isCpuIdle) s.settingsCpuStatusIdle else s.settingsCpuStatusActive,
                            tone = if (isCpuIdle) BadgeTone.SUCCESS else BadgeTone.INFO,
                            showDot = true,
                            pulse = !isCpuIdle
                        )
                    }
                )

                ResourceMonitorPanel(
                    icon = Icons.Outlined.Memory,
                    title = s.settingsProcessRssLabel,
                    subtitle = s.settingsProcessRssDesc,
                    primaryValue = "${performanceSnapshot.displayRssMb} MB",
                    primaryTag = "(${s.settingsJvmHeapLabel}: ${performanceSnapshot.heapUsedMb} MB)",
                    topEndMeta = "${s.settingsJvmHeapCommittedLabel}: ${performanceSnapshot.heapCommittedMb} MB",
                    progress = performanceSnapshot.heapUsageRatio,
                    bottomStartMeta = "${s.settingsMetaspaceLabel}: ${performanceSnapshot.nonHeapUsedMb} MB",
                    bottomEndMeta = "${s.settingsMemoryMaxLabel}: ${performanceSnapshot.heapMaxMb} MB",
                    isDark = isDark,
                    modifier = Modifier.weight(1f)
                )
            }

            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

            SettingRow(
                icon = Icons.Outlined.CleaningServices,
                title = s.settingsMemoryStrategyLabel,
                description = s.settingsMemoryStrategyDesc,
                modifier = Modifier.padding(vertical = 4.dp)
            ) {
                OutlinedButton(
                    onClick = onTrimMemory,
                    shape = RoundedCornerShape(AppTokens.Radius.small),
                    modifier = Modifier.height(32.dp),
                    contentPadding = PaddingValues(horizontal = 14.dp, vertical = 0.dp)
                ) {
                    Text(
                        text = s.settingsMemoryTrimBtn,
                        style = MaterialTheme.typography.labelMedium,
                        fontWeight = FontWeight.Medium
                    )
                }
            }
        }
    }
}

@Composable
private fun ResourceMonitorPanel(
    icon: ImageVector,
    title: String,
    subtitle: String,
    primaryValue: String,
    primaryTag: String,
    topEndMeta: String,
    progress: Float,
    bottomStartMeta: String,
    bottomEndMeta: String,
    isDark: Boolean,
    modifier: Modifier = Modifier,
    badge: (@Composable () -> Unit)? = null
) {
    Surface(
        modifier = modifier,
        shape = RoundedCornerShape(AppTokens.Radius.medium),
        color = StudioGlassTokens.innerPanelBackgroundColor(isDark),
        border = BorderStroke(1.dp, StudioGlassTokens.innerPanelBorderColor(isDark))
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(AppTokens.Spacing.md),
            verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.md)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    modifier = Modifier.weight(1f, fill = false),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.sm)
                ) {
                    Box(
                        modifier = Modifier
                            .size(34.dp)
                            .clip(RoundedCornerShape(AppTokens.Radius.small))
                            .background(MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = icon,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(AppTokens.Size.iconMedium)
                        )
                    }
                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = title,
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                        Text(
                            text = subtitle,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                if (badge != null) {
                    Spacer(Modifier.width(AppTokens.Spacing.sm))
                    badge()
                }
            }

            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.Bottom,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        verticalAlignment = Alignment.Bottom,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = primaryValue,
                            style = MaterialTheme.typography.headlineSmall,
                            fontWeight = FontWeight.Bold,
                            color = MaterialTheme.colorScheme.onSurface
                        )
                        Text(
                            text = primaryTag,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(bottom = 2.dp)
                        )
                    }
                    Text(
                        text = topEndMeta,
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }

                LinearProgressIndicator(
                    progress = { progress },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(6.dp)
                        .clip(RoundedCornerShape(AppTokens.Radius.pill)),
                    color = MaterialTheme.colorScheme.primary,
                    trackColor = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
                )

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = bottomStartMeta,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    Text(
                        text = bottomEndMeta,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            }
        }
    }
}

