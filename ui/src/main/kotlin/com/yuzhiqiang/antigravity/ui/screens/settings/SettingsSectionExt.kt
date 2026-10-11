package com.yuzhiqiang.antigravity.ui.screens.settings

import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Router
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.SmartToy
import androidx.compose.material.icons.outlined.Storage
import androidx.compose.ui.graphics.vector.ImageVector
import com.yuzhiqiang.antigravity.i18n.Strings

fun SettingsSection.icon(): ImageVector = when (this) {
    SettingsSection.GENERAL -> Icons.Outlined.Settings
    SettingsSection.NETWORK -> Icons.Outlined.Router
    SettingsSection.SUBAGENT -> Icons.Outlined.SmartToy
    SettingsSection.DATA -> Icons.Outlined.Storage
    SettingsSection.ABOUT -> Icons.Outlined.Info
}

fun SettingsSection.title(s: Strings): String = when (this) {
    SettingsSection.GENERAL -> s.settingsGeneral
    SettingsSection.NETWORK -> s.settingsNetwork
    SettingsSection.SUBAGENT -> s.settingsSubagentModel
    SettingsSection.DATA -> s.settingsData
    SettingsSection.ABOUT -> s.settingsAbout
}
