package com.yuzhiqiang.antigravity.ui.screens.settings

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.Cloud
import androidx.compose.material.icons.outlined.Computer
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Palette
import androidx.compose.material.icons.outlined.People
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import com.yuzhiqiang.antigravity.ui.components.StudioSwitch
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.DefaultSwitchTarget
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.StudioCard
import com.yuzhiqiang.antigravity.ui.components.StudioSegmentedControl
import com.yuzhiqiang.antigravity.ui.components.StudioTabItem
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.ThemePalette

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun GeneralSettingsSection(
    config: AppConfig,
    onUpdateLanguage: (AppLanguage) -> Unit,
    onUpdateThemeMode: (String) -> Unit,
    onUpdateThemePalette: (String) -> Unit = {},
    onUpdateReduceMotion: (Boolean) -> Unit = {},
    onUpdateAutoCheckUpdate: (Boolean) -> Unit,
    onUpdateDefaultSwitchTarget: (String) -> Unit = {},
    onUpdateAiTitleModel: (String) -> Unit = {},
    onConfigureHostPath: ((String, String) -> Unit)? = null,
    s: Strings
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.md),
        modifier = Modifier.fillMaxWidth()
    ) {
        // 卡片 1：通用偏好
        StudioCard(modifier = Modifier.fillMaxWidth()) {
            Column(
                modifier = Modifier.padding(horizontal = AppTokens.Spacing.card, vertical = AppTokens.Spacing.md),
                verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs)
            ) {
                SettingsCardTitle(Icons.Outlined.Settings, s.settingsGeneral)
                Spacer(Modifier.height(2.dp))
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                // 界面语言
                SettingRow(
                    icon = Icons.Outlined.Language,
                    title = s.settingsLanguage,
                    description = s.settingsLanguageDescription,
                    modifier = Modifier.padding(vertical = 4.dp)
                ) {
                    val languageItems = remember {
                        AppLanguage.values().map { lang ->
                            StudioTabItem(lang, lang.displayName)
                        }
                    }
                    val currentSelectedLang = remember(config.language) { AppLanguage.fromCode(config.language) }
                    StudioSegmentedControl(
                        items = languageItems,
                        selectedKey = currentSelectedLang,
                        onSelect = onUpdateLanguage,
                        height = 28.dp
                    )
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                // 主题模式
                SettingRow(
                    icon = Icons.Outlined.Palette,
                    title = s.settingsTheme,
                    description = s.settingsThemeDescription,
                    modifier = Modifier.padding(vertical = 4.dp)
                ) {
                    val themeItems = remember(s) {
                        listOf(
                            StudioTabItem("system", s.settingsThemeSystem),
                            StudioTabItem("light", s.settingsThemeLight),
                            StudioTabItem("dark", s.settingsThemeDark)
                        )
                    }
                    StudioSegmentedControl(
                        items = themeItems,
                        selectedKey = config.themeMode,
                        onSelect = onUpdateThemeMode,
                        height = 28.dp
                    )
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                // 配色方案 (赤橙黄绿青蓝紫 + 极简纯白)
                SettingRow(
                    icon = Icons.Outlined.Palette,
                    title = s.settingsThemePalette,
                    description = s.settingsThemePaletteDescription,
                    modifier = Modifier.padding(vertical = 4.dp)
                ) {
                    val currentPalette = config.themePalette.ifBlank { "white" }
                    FlowRow(
                        modifier = Modifier.widthIn(max = 520.dp),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        for (palette in ThemePalette.entries) {
                            val paletteId = palette.id
                            val paletteLabel = palette.labelProvider(s)
                            val colorDot = palette.previewColor
                            val selected = currentPalette == paletteId ||
                                    (paletteId == "purple" && currentPalette == "dawn") ||
                                    (paletteId == "blue" && currentPalette == "deep_ocean") ||
                                    (paletteId == "white" && currentPalette.isBlank())

                            val bg = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f)
                            val text = if (selected) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurfaceVariant
                            val border = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)

                            Row(
                                modifier = Modifier
                                    .height(30.dp)
                                    .clip(RoundedCornerShape(AppTokens.Radius.pill))
                                    .background(bg)
                                    .border(1.dp, border, RoundedCornerShape(AppTokens.Radius.pill))
                                    .clickable { onUpdateThemePalette(paletteId) }
                                    .padding(horizontal = 9.dp),
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(8.dp)
                                        .clip(RoundedCornerShape(AppTokens.Radius.pill))
                                        .background(if (selected && paletteId != "white") Color.White else colorDot)
                                        .border(
                                            width = if (paletteId == "white" && !selected) 1.dp else 0.5.dp,
                                            color = if (selected) MaterialTheme.colorScheme.onPrimary.copy(alpha = 0.8f) else MaterialTheme.colorScheme.outline.copy(alpha = 0.5f),
                                            shape = RoundedCornerShape(AppTokens.Radius.pill)
                                        )
                                )
                                Text(
                                    text = paletteLabel,
                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.5.sp),
                                    fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                                    color = text
                                )
                            }
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                SettingRow(
                    icon = Icons.Outlined.Settings,
                    title = s.settingsReduceMotion,
                    description = s.settingsReduceMotionDescription
                ) {
                    StudioSwitch(checked = config.reduceMotion, onCheckedChange = onUpdateReduceMotion)
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                // 会话标题提炼模型 (限定官方 Gemini 模型)
                SettingRow(
                    icon = Icons.Outlined.AutoAwesome,
                    title = s.settingsAiTitleModel,
                    description = s.settingsAiTitleModelDescription,
                    modifier = Modifier.padding(vertical = 4.dp)
                ) {
                    var expanded by remember { mutableStateOf(false) }
                    val currentModel = config.aiTitleModel.ifBlank { "gemini-3.8-flash-high" }

                    Box {
                        com.yuzhiqiang.antigravity.ui.components.StudioDropdownTrigger(
                            text = currentModel,
                            onClick = { expanded = !expanded },
                            isActive = expanded,
                            modifier = Modifier.widthIn(min = 220.dp)
                        )

                        com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenu(
                            expanded = expanded,
                            onDismissRequest = { expanded = false }
                        ) {
                            for (model in AppConfig.OFFICIAL_GEMINI_TITLE_MODELS) {
                                com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem(
                                    text = model,
                                    isSelected = currentModel == model,
                                    onClick = {
                                        onUpdateAiTitleModel(model)
                                        expanded = false
                                    }
                                )
                            }
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                // 自动检查更新
                SettingRow(
                    icon = Icons.Outlined.Sync,
                    title = s.settingsAutoCheckUpdate,
                    description = s.settingsAutoCheckUpdateDesc,
                    modifier = Modifier.padding(vertical = 2.dp)
                ) {
                    StudioSwitch(
                        checked = config.autoCheckUpdate,
                        onCheckedChange = onUpdateAutoCheckUpdate
                    )
                }
            }
        }

        // 卡片 2：账号与应用设置
        StudioCard(modifier = Modifier.fillMaxWidth()) {
            Column(
                modifier = Modifier.padding(horizontal = AppTokens.Spacing.card, vertical = AppTokens.Spacing.md),
                verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs)
            ) {
                SettingsCardTitle(Icons.Outlined.People, s.settingsAccountAndAppCardTitle)
                Spacer(Modifier.height(2.dp))
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                // 切号默认目标应用
                SettingRow(
                    icon = Icons.Outlined.People,
                    title = s.settingsDefaultSwitchTargetTitle,
                    description = s.settingsDefaultSwitchTargetDesc,
                    modifier = Modifier.padding(vertical = 4.dp)
                ) {
                    val targetItems = remember(s) {
                        listOf(
                            StudioTabItem(DefaultSwitchTarget.ALL.value, s.settingsDefaultSwitchTargetAll),
                            StudioTabItem(DefaultSwitchTarget.IDE_ONLY.value, s.settingsDefaultSwitchTargetIdeOnly),
                            StudioTabItem(DefaultSwitchTarget.APP_CLI_ONLY.value, s.settingsDefaultSwitchTargetAppCliOnly),
                            StudioTabItem(DefaultSwitchTarget.REMEMBER_LAST.value, s.settingsDefaultSwitchTargetRemember)
                        )
                    }
                    StudioSegmentedControl(
                        items = targetItems,
                        selectedKey = config.defaultSwitchTarget.ifBlank { "all" },
                        onSelect = onUpdateDefaultSwitchTarget,
                        height = 28.dp
                    )
                }

                if (onConfigureHostPath != null) {
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                    // 宿主路径配置 (与上方语言/主题/切号分段器 100% 保持完全统一的设计语言)
                    SettingRow(
                        icon = Icons.Outlined.Computer,
                        title = s.settingsHostPathsTitle,
                        description = s.settingsHostPathsDesc,
                        modifier = Modifier.padding(vertical = 4.dp)
                    ) {
                        Row(
                            modifier = Modifier
                                .height(28.dp)
                                .clip(RoundedCornerShape(8.dp))
                                .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
                                .border(
                                    width = 1.dp,
                                    color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.65f),
                                    shape = RoundedCornerShape(8.dp)
                                )
                                .padding(2.5.dp),
                            horizontalArrangement = Arrangement.spacedBy(2.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            listOf(
                                Triple("ide", "IDE", config.customHostPaths["ide"]),
                                Triple("app", "App", config.customHostPaths["app"]),
                                Triple("extension", "VS Code", config.customHostPaths["extension"]),
                                Triple("cli", "CLI", config.customHostPaths["cli"])
                            ).forEach { (key, title, customPath) ->
                                val hasCustom = !customPath.isNullOrBlank()
                                val bg = if (hasCustom) MaterialTheme.colorScheme.surface else Color.Transparent
                                val text = if (hasCustom) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                                val border = if (hasCustom) androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)) else null
                                val dialogTitle = if (key == "extension") "Visual Studio Code" else "Antigravity $title"

                                androidx.compose.material3.Surface(
                                    onClick = { onConfigureHostPath(key, dialogTitle) },
                                    shape = RoundedCornerShape(6.dp),
                                    color = bg,
                                    border = border,
                                    shadowElevation = if (hasCustom) 2.dp else 0.dp,
                                    modifier = Modifier.fillMaxHeight()
                                ) {
                                    Box(
                                        modifier = Modifier.padding(horizontal = 9.dp),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Text(
                                            text = if (hasCustom) s.settingsHostPathCustom(title) else s.settingsHostPathAuto(title),
                                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.5.sp),
                                            fontWeight = if (hasCustom) FontWeight.Bold else FontWeight.Medium,
                                            color = text
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
