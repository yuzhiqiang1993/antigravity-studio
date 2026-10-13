package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.StudioSegmentedControl
import com.yuzhiqiang.antigravity.ui.components.StudioTabItem

/**
 * 账号列表顶栏模型族切换 Segmented Tab 组件。
 * 遵循 Antigravity Studio 全局统一规范，与模型管理、会话管理等模块保持 100% 视觉风格与交互一致。
 * 仅当账号池中存在支持 Claude 的账号时条件展示，支持 Gemini 算力池与 Claude 专享池快速切换。
 */
@Composable
internal fun AccountModelTabBar(
    selectedTab: AccountModelTab,
    onSelectTab: (AccountModelTab) -> Unit,
    geminiCount: Int,
    claudeCount: Int,
    s: Strings,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    val items = remember(geminiCount, claudeCount) {
        listOf(
            StudioTabItem(
                key = AccountModelTab.GEMINI,
                title = "Gemini",
                badge = geminiCount.toString()
            ),
            StudioTabItem(
                key = AccountModelTab.CLAUDE,
                title = "Claude",
                badge = claudeCount.toString()
            )
        )
    }

    StudioSegmentedControl(
        items = items,
        selectedKey = selectedTab,
        onSelect = onSelectTab,
        modifier = modifier,
        height = 32.dp
    )
}
