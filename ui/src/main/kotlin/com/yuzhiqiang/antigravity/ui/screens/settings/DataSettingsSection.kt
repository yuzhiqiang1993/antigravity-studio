package com.yuzhiqiang.antigravity.ui.screens.settings

import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ListAlt
import androidx.compose.material.icons.outlined.BarChart
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.Paid
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import com.yuzhiqiang.antigravity.ui.components.StudioSwitch
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.StudioCard
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import androidx.compose.runtime.rememberCoroutineScope
import kotlinx.coroutines.launch

@Composable
fun DataSettingsSection(
    loadError: String?,
    openDirectoryError: String?,
    customPricingPath: String?,
    collectNonChatLogs: Boolean,
    activityPersistenceEnabled: Boolean = true,
    activityRetentionDays: Int = 7,
    databaseFileSizeFormatted: String = "0 B",
    onUpdateCustomPricing: (String?) -> Unit,
    onUpdateCollectNonChatLogs: (Boolean) -> Unit,
    onUpdateActivityPersistenceEnabled: (Boolean) -> Unit = {},
    onUpdateActivityRetentionDays: (Int) -> Unit = {},
    onClearActivityHistoryDatabase: () -> Unit = {},
    onOpenDirectory: () -> Unit,
    s: Strings
) {
    val platform = LocalDesktopPlatform.current
    val scope = rememberCoroutineScope()

    Column(
        verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.md),
        modifier = Modifier.fillMaxWidth()
    ) {
        // 卡片 1：数据存储
        StudioCard(modifier = Modifier.fillMaxWidth()) {
            Column(
                modifier = Modifier.padding(horizontal = AppTokens.Spacing.card, vertical = AppTokens.Spacing.md),
                verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs)
            ) {
                SettingsCardTitle(Icons.Outlined.Folder, s.settingsStorageCardTitle)
                Spacer(Modifier.height(2.dp))
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                if (loadError != null) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(AppTokens.Radius.medium))
                            .background(MaterialTheme.colorScheme.errorContainer)
                            .padding(AppTokens.Spacing.md),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.sm)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Warning,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.error
                        )
                        Text(
                            text = loadError,
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onErrorContainer
                        )
                    }
                }

                SettingRow(
                    icon = Icons.Outlined.Folder,
                    title = s.settingsConfigDir,
                    description = s.settingsStorageDescription,
                    modifier = Modifier.padding(vertical = 4.dp)
                ) {
                    OutlinedButton(
                        onClick = onOpenDirectory,
                        shape = RoundedCornerShape(AppTokens.Radius.small),
                        modifier = Modifier.height(32.dp),
                        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 0.dp)
                    ) {
                        Text(
                            text = s.settingsOpenDirectory,
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Medium
                        )
                    }
                }

                if (openDirectoryError != null) {
                    Text(
                        text = openDirectoryError,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                        modifier = Modifier.padding(start = AppTokens.Spacing.card)
                    )
                }
            }
        }

        // 卡片 2：用量与日志
        StudioCard(modifier = Modifier.fillMaxWidth()) {
            Column(
                modifier = Modifier.padding(horizontal = AppTokens.Spacing.card, vertical = AppTokens.Spacing.md),
                verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs)
            ) {
                SettingsCardTitle(Icons.Outlined.BarChart, s.settingsUsageAndLogsTitle)
                Spacer(Modifier.height(2.dp))
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                // 自定义费率文件配置
                SettingRow(
                    icon = Icons.Outlined.Paid,
                    title = s.settingsCustomPricingTitle,
                    description = s.settingsCustomPricingDesc,
                    modifier = Modifier.padding(vertical = 4.dp)
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        if (!customPricingPath.isNullOrBlank()) {
                            OutlinedButton(
                                onClick = { onUpdateCustomPricing(null) },
                                shape = RoundedCornerShape(AppTokens.Radius.small),
                                modifier = Modifier.height(32.dp),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp)
                            ) {
                                Text(s.commonClear, style = MaterialTheme.typography.labelMedium)
                            }
                        }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    val picked = platform.pickFile(s.settingsCustomPricingFileDialogTitle, "json")
                                    if (picked != null) {
                                        onUpdateCustomPricing(picked)
                                    }
                                }
                            },
                            shape = RoundedCornerShape(AppTokens.Radius.small),
                            modifier = Modifier.height(32.dp),
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 0.dp)
                        ) {
                            Text(
                                text = if (customPricingPath.isNullOrBlank()) s.settingsCustomPricingSelectFile else WorkspacePathUtils.fileName(customPricingPath),
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f), modifier = Modifier.padding(vertical = 4.dp))

                // 收集非会话接口日志开关
                SettingRow(
                    icon = Icons.AutoMirrored.Outlined.ListAlt,
                    title = s.settingsCollectNonChatLogs,
                    description = s.settingsCollectNonChatLogsDesc,
                    modifier = Modifier.padding(vertical = 2.dp)
                ) {
                    StudioSwitch(
                        checked = collectNonChatLogs,
                        onCheckedChange = onUpdateCollectNonChatLogs
                    )
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f), modifier = Modifier.padding(vertical = 4.dp))

                // 日志持久化开关
                SettingRow(
                    icon = Icons.Outlined.BarChart,
                    title = s.settingsActivityPersistenceTitle,
                    description = s.settingsActivityPersistenceDesc,
                    modifier = Modifier.padding(vertical = 2.dp)
                ) {
                    StudioSwitch(
                        checked = activityPersistenceEnabled,
                        onCheckedChange = onUpdateActivityPersistenceEnabled
                    )
                }

                if (activityPersistenceEnabled) {
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f), modifier = Modifier.padding(vertical = 4.dp))

                    // 日志保留天数 (1~30天，默认7天)
                    SettingRow(
                        icon = Icons.Outlined.Folder,
                        title = s.settingsActivityRetentionTitle,
                        description = s.settingsActivityRetentionDesc(databaseFileSizeFormatted),
                        modifier = Modifier.padding(vertical = 4.dp)
                    ) {
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            listOf(3, 7, 14, 30).forEach { days ->
                                val isSelected = activityRetentionDays == days
                                OutlinedButton(
                                    onClick = { onUpdateActivityRetentionDays(days) },
                                    shape = RoundedCornerShape(AppTokens.Radius.small),
                                    modifier = Modifier.height(30.dp),
                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                                    colors = androidx.compose.material3.ButtonDefaults.outlinedButtonColors(
                                        containerColor = if (isSelected) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface,
                                        contentColor = if (isSelected) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurface
                                    )
                                ) {
                                    Text(
                                        text = s.formatCountdownDays(days.toLong()),
                                        style = MaterialTheme.typography.labelSmall.copy(fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Normal)
                                    )
                                }
                            }

                            OutlinedButton(
                                onClick = onClearActivityHistoryDatabase,
                                shape = RoundedCornerShape(AppTokens.Radius.small),
                                modifier = Modifier.height(30.dp),
                                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)
                            ) {
                                Text(
                                    text = s.settingsActivityClearDatabase,
                                    style = MaterialTheme.typography.labelSmall.copy(color = MaterialTheme.colorScheme.error)
                                )
                            }
                        }
                    }
                }
            }
        }
    }

}
