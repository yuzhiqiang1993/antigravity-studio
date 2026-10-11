package com.yuzhiqiang.antigravity.ui.app

import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEvent
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isAltPressed
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isMetaPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.type
import com.yuzhiqiang.antigravity.ui.presentation.AppShellViewModel
import com.yuzhiqiang.antigravity.ui.presentation.NavTab

/**
 * 桌面端全局快捷键动作枚举
 */
enum class AppShortcutAction {
    NAVIGATE_OVERVIEW,
    NAVIGATE_ACCOUNTS,
    NAVIGATE_MODELS,
    NAVIGATE_SESSIONS,
    NAVIGATE_USAGE,
    NAVIGATE_ACTIVITY,
    NAVIGATE_SETTINGS,
    TOGGLE_SIDEBAR,
    GLOBAL_REFRESH
}

/**
 * 桌面端顶层物理快捷键调度总线：
 * 遵循 CMP 桌面端规范拦截全局热键（Ctrl / Command 组合键）。
 */
object AppKeyboardShortcuts {

    fun resolveAction(keyEvent: KeyEvent): AppShortcutAction? {
        if (keyEvent.type != KeyEventType.KeyDown) return null
        if (!keyEvent.isCtrlPressed && !keyEvent.isMetaPressed) return null
        if (keyEvent.isAltPressed) return null

        return when (keyEvent.key) {
            Key.One -> AppShortcutAction.NAVIGATE_OVERVIEW
            Key.Two -> AppShortcutAction.NAVIGATE_ACCOUNTS
            Key.Three -> AppShortcutAction.NAVIGATE_MODELS
            Key.Four -> AppShortcutAction.NAVIGATE_SESSIONS
            Key.Five -> AppShortcutAction.NAVIGATE_USAGE
            Key.Six -> AppShortcutAction.NAVIGATE_ACTIVITY
            Key.Seven -> AppShortcutAction.NAVIGATE_SETTINGS
            Key.Comma -> AppShortcutAction.NAVIGATE_SETTINGS
            Key.B -> AppShortcutAction.TOGGLE_SIDEBAR
            Key.R -> AppShortcutAction.GLOBAL_REFRESH
            else -> null
        }

    }

    fun handleKeyEvent(
        keyEvent: KeyEvent,
        onSelectTab: (NavTab) -> Unit,
        onToggleSidebar: () -> Unit,
        onRefreshAll: () -> Unit
    ): Boolean {
        val action = resolveAction(keyEvent) ?: return false
        when (action) {
            AppShortcutAction.NAVIGATE_OVERVIEW -> onSelectTab(NavTab.OVERVIEW)
            AppShortcutAction.NAVIGATE_ACCOUNTS -> onSelectTab(NavTab.ACCOUNTS)
            AppShortcutAction.NAVIGATE_MODELS -> onSelectTab(NavTab.MODELS)
            AppShortcutAction.NAVIGATE_SESSIONS -> onSelectTab(NavTab.SESSIONS)
            AppShortcutAction.NAVIGATE_USAGE -> onSelectTab(NavTab.USAGE)
            AppShortcutAction.NAVIGATE_ACTIVITY -> onSelectTab(NavTab.ACTIVITY)
            AppShortcutAction.NAVIGATE_SETTINGS -> onSelectTab(NavTab.SETTINGS)
            AppShortcutAction.TOGGLE_SIDEBAR -> onToggleSidebar()
            AppShortcutAction.GLOBAL_REFRESH -> onRefreshAll()
        }
        return true
    }

    fun handleKeyEvent(keyEvent: KeyEvent, viewModel: AppShellViewModel): Boolean =
        handleKeyEvent(
            keyEvent = keyEvent,
            onSelectTab = viewModel::selectTab,
            onToggleSidebar = viewModel::toggleSidebar,
            onRefreshAll = viewModel::triggerGlobalRefresh
        )
}
