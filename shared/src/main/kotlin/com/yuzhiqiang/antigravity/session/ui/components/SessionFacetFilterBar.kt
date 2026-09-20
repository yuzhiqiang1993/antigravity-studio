package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.session.data.source.WorkspacePathUtils
import com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType
import com.yuzhiqiang.antigravity.session.domain.model.displayName
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionIntent
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionUiState
import com.yuzhiqiang.antigravity.ui.components.StudioGlassSurface
import com.yuzhiqiang.antigravity.ui.components.StudioSlidingTabLayout
import com.yuzhiqiang.antigravity.ui.components.StudioTabItem
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import java.io.File

/**
 * 分面维度徽章标牌 (FacetDimensionLabel):
 * - 用于明确标识正交筛选维度（如“来源”、“工程”），采用微圆角矩形底座与语义图标
 * - 物理形态区别于可点击筛选的 Pill 药丸，强化标题层级与品牌科技感
 */
@Composable
private fun FacetDimensionLabel(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    text: String,
    modifier: Modifier = Modifier
) {
    val isDark = MaterialTheme.isDark
    Surface(
        shape = RoundedCornerShape(7.dp),
        color = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.14f else 0.08f),
        border = BorderStroke(
            1.dp,
            MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.32f else 0.20f)
        ),
        modifier = modifier.height(28.dp)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                modifier = Modifier.size(13.dp),
                tint = MaterialTheme.colorScheme.primary
            )
            Text(
                text = text,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontWeight = FontWeight.Bold,
                    fontSize = 11.5.sp,
                    letterSpacing = 0.5.sp
                ),
                color = MaterialTheme.colorScheme.primary
            )
        }
    }
}



@Composable
internal fun SessionFacetFilterBar(
    state: SessionUiState,
    onIntent: (SessionIntent) -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    StudioGlassSurface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
        elevation = 0.dp
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 10.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            FacetDimensionLabel(
                icon = Icons.Outlined.Devices,
                text = s.sessionsDimensionSource
            )

            val sourceTabs = remember(
                state.sessions.size,
                state.appCount,
                state.ideCount,
                state.cliCount,
                state.vscodeCount,
                state.intellijCount,
                state.androidStudioCount,
                state.xcodeCount,
                state.zedCount,
                state.jetbrainsCount,
                state.acpCount,
                s
            ) {
                val list = mutableListOf<StudioTabItem<SessionSourceType?>>()
                list.add(StudioTabItem(key = null, title = s.sessionsSourceAll, badge = state.sessions.size.toString()))

                if (state.appCount > 0) {
                    list.add(StudioTabItem(key = SessionSourceType.STANDALONE_APP, title = SessionSourceType.STANDALONE_APP.displayName(), badge = state.appCount.toString()))
                }
                if (state.ideCount > 0) {
                    list.add(StudioTabItem(key = SessionSourceType.IDE, title = SessionSourceType.IDE.displayName(), badge = state.ideCount.toString()))
                }
                if (state.cliCount > 0) {
                    list.add(StudioTabItem(key = SessionSourceType.CLI, title = SessionSourceType.CLI.displayName(), badge = state.cliCount.toString()))
                }
                if (state.vscodeCount > 0) {
                    list.add(StudioTabItem(key = SessionSourceType.VSCODE, title = SessionSourceType.VSCODE.displayName(), badge = state.vscodeCount.toString()))
                }
                if (state.intellijCount > 0) {
                    list.add(StudioTabItem(key = SessionSourceType.INTELLIJ_IDEA, title = SessionSourceType.INTELLIJ_IDEA.displayName(), badge = state.intellijCount.toString()))
                }
                if (state.androidStudioCount > 0) {
                    list.add(StudioTabItem(key = SessionSourceType.ANDROID_STUDIO, title = SessionSourceType.ANDROID_STUDIO.displayName(), badge = state.androidStudioCount.toString()))
                }
                if (state.xcodeCount > 0) {
                    list.add(StudioTabItem(key = SessionSourceType.XCODE, title = SessionSourceType.XCODE.displayName(), badge = state.xcodeCount.toString()))
                }
                if (state.zedCount > 0) {
                    list.add(StudioTabItem(key = SessionSourceType.ZED, title = SessionSourceType.ZED.displayName(), badge = state.zedCount.toString()))
                }
                if (state.jetbrainsCount > 0) {
                    list.add(StudioTabItem(key = SessionSourceType.JETBRAINS, title = SessionSourceType.JETBRAINS.displayName(), badge = state.jetbrainsCount.toString()))
                }
                if (state.acpCount > 0) {
                    list.add(StudioTabItem(key = SessionSourceType.ACP, title = SessionSourceType.ACP.displayName(), badge = state.acpCount.toString()))
                }
                list
            }

            StudioSlidingTabLayout(
                items = sourceTabs,
                selectedKey = state.activeSourceTab,
                onSelect = { onIntent(SessionIntent.SwitchSourceTab(it)) },
                tabHeight = 30.dp,
                scrollable = true,
                modifier = Modifier.weight(1f)
            )
        }
    }
}
