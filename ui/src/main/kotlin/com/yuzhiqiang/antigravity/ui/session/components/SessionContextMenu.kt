package com.yuzhiqiang.antigravity.ui.session.components

import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.DriveFileMove
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.input.pointer.isSecondaryPressed
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.DpOffset
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.domain.model.session.copyText
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenu
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem
import com.yuzhiqiang.antigravity.ui.components.StudioMenuDivider
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import java.io.File

/**
 * 桌面端原生右键上下文菜单容器 (SessionContextMenuArea):
 * - 基于 PointerEventType.Press + isSecondaryPressed 捕获鼠标右键
 * - 右键点击未选中的卡片时，即刻选中/聚焦当前会话
 * - 在鼠标点击的相对像素点转换为 DpOffset 并精准浮现 StudioDropdownMenu
 * - 包含 6 大核心操作：重命名、AI 智能提炼、变更所属工程、在文件管理器定位、复制 ID、物理删除(危险红)
 */
@Composable
fun SessionContextMenuArea(
    session: SessionSummary,
    onSelect: () -> Unit,
    onRename: () -> Unit,
    onMoveWorkspace: () -> Unit,
    onDelete: () -> Unit,
    onCopySessionId: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit
) {
    var showMenu by remember { mutableStateOf(false) }
    var menuOffset by remember { mutableStateOf(DpOffset.Zero) }
    val density = LocalDensity.current

    Box(
        modifier = modifier
            .pointerInput(session.id) {
                awaitPointerEventScope {
                    while (true) {
                        val event = awaitPointerEvent()
                        // 监听鼠标右键单击按压
                        if (event.type == PointerEventType.Press && event.buttons.isSecondaryPressed) {
                            event.changes.forEach { it.consume() }
                            val pos = event.changes.first().position
                            menuOffset = with(density) {
                                DpOffset(pos.x.toDp(), pos.y.toDp())
                            }
                            // 桌面原生核心体验：右键未选中的条目时，即刻聚焦该条目并弹出上下文菜单
                            onSelect()
                            showMenu = true
                        }
                    }
                }
            }
    ) {
        content()

        val s = strings()
        StudioDropdownMenu(
            expanded = showMenu,
            onDismissRequest = { showMenu = false },
            offset = menuOffset,
            modifier = Modifier.widthIn(min = 210.dp, max = 260.dp)
        ) {
            // 1. ✏️ 修改会话标题 (Rename)
            StudioDropdownMenuItem(
                text = s.sessionsRename,
                leadingIcon = {
                    Icon(
                        Icons.Outlined.Edit,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                },
                trailingText = "⌘R",
                onClick = {
                    showMenu = false
                    onRename()
                }
            )

            // 2. 📂 变更所属工程 (Move Workspace)
            StudioDropdownMenuItem(
                text = s.sessionsMoveWorkspace,
                leadingIcon = {
                    Icon(
                        Icons.AutoMirrored.Outlined.DriveFileMove,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                },
                trailingText = "⌘M",
                onClick = {
                    showMenu = false
                    onMoveWorkspace()
                }
            )

            // 4. 📂 打开所属项目
            StudioDropdownMenuItem(
                text = s.sessionsOpenWorkspace,
                leadingIcon = {
                    Icon(
                        Icons.AutoMirrored.Outlined.OpenInNew,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                },
                trailingText = "⌥⌘O",
                enabled = session.workspacePath.isNotBlank(),
                onClick = {
                    showMenu = false
                    val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(session.workspacePath)
                    val file = File(cleanPath)
                    val parent = file.parentFile
                    if (file.exists()) {
                        DesktopPlatformService.openDirectory(file)
                    } else if (parent?.exists() == true) {
                        DesktopPlatformService.openDirectory(parent)
                    }
                }
            )

            // 5. 📋 复制 Session ID
            StudioDropdownMenuItem(
                text = s.sessionsCopySessionId,
                leadingIcon = {
                    Icon(
                        Icons.Outlined.ContentCopy,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                },
                trailingText = "⌘C",
                onClick = {
                    showMenu = false
                    if (onCopySessionId != null) {
                        onCopySessionId()
                    } else {
                        copyToClipboard(session.copyText)
                    }
                }
            )

            // 分割线
            StudioMenuDivider()

            // 6. 🗑️ 物理删除会话 (Delete - 危险红色高亮)
            StudioDropdownMenuItem(
                text = s.sessionsDelete,
                leadingIcon = {
                    Icon(
                        Icons.Outlined.DeleteOutline,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.error
                    )
                },
                trailingText = "⌫",
                isDestructive = true,
                onClick = {
                    showMenu = false
                    onDelete()
                }
            )
        }
    }
}
