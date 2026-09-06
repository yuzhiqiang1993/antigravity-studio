package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.VerticalDivider
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import java.awt.Cursor

/**
 * 生产级 Master-Detail 经典双栏桌面原生分栏脚手架：
 * - 左侧导航面板 (Master List: 默认 380dp，自适应区间 320dp ~ 460dp)
 * - 中间桌面原生拖拽分割条 (Desktop Splitter)，带手型与悬停/拖拽动态高亮
 * - 右侧主舞台 (Detail Stage: Modifier.weight(1f) 自适应铺满剩余宽屏空间)
 */
@Composable
fun SessionMasterDetailScaffold(
    masterPanel: @Composable BoxScope.() -> Unit,
    detailStage: @Composable BoxScope.() -> Unit,
    modifier: Modifier = Modifier,
    initialMasterWidthDp: Float = 380f,
    minMasterWidthDp: Float = 320f,
    maxMasterWidthDp: Float = 460f
) {
    var masterWidth by remember { mutableStateOf(initialMasterWidthDp.dp) }
    val density = LocalDensity.current

    Row(modifier = modifier.fillMaxSize()) {
        // 1. 左侧 Master 导航列表面板 (360dp ~ 420dp 经典桌面宽度)
        Box(
            modifier = Modifier
                .width(masterWidth)
                .fillMaxHeight()
        ) {
            masterPanel()
        }

        // 2. 原生桌面可拖拽分割器 (Desktop Splitter)
        val splitterInteraction = remember { MutableInteractionSource() }
        val isHovered by splitterInteraction.collectIsHoveredAsState()
        var isDragging by remember { mutableStateOf(false) }

        val draggableState = rememberDraggableState { deltaPx ->
            val deltaDp = with(density) { deltaPx.toDp() }
            masterWidth = (masterWidth + deltaDp).coerceIn(minMasterWidthDp.dp, maxMasterWidthDp.dp)
        }

        val splitterColor = when {
            isDragging -> MaterialTheme.colorScheme.primary
            isHovered -> MaterialTheme.colorScheme.primary.copy(alpha = 0.70f)
            else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
        }

        Box(
            modifier = Modifier
                .width(8.dp)
                .fillMaxHeight()
                .hoverable(splitterInteraction)
                .pointerHoverIcon(PointerIcon(Cursor.getPredefinedCursor(Cursor.E_RESIZE_CURSOR)))
                .draggable(
                    state = draggableState,
                    orientation = Orientation.Horizontal,
                    onDragStarted = { isDragging = true },
                    onDragStopped = { isDragging = false }
                ),
            contentAlignment = Alignment.Center
        ) {
            VerticalDivider(
                thickness = if (isHovered || isDragging) 2.dp else 1.dp,
                color = splitterColor,
                modifier = Modifier.fillMaxHeight()
            )
        }

        // 3. 右侧 Detail 沉浸式主舞台 (充满全部剩余宽屏空间)
        Box(
            modifier = Modifier
                .weight(1f)
                .fillMaxHeight()
        ) {
            detailStage()
        }
    }
}
