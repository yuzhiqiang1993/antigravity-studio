package com.yuzhiqiang.antigravity.ui.screens.models

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Fingerprint
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Psychology
import androidx.compose.material.icons.outlined.Speed
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.input.pointer.isSecondaryPressed
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.DpOffset
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenu
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem
import com.yuzhiqiang.antigravity.ui.components.StudioMenuDivider
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus

/**
 * 桌面端模型卡片原生右键上下文菜单容器 (UniversalModelContextMenuArea):
 *
 * 遵循 `/kmp-spec` 桌面端交互指南：
 * - 基于 PointerEventType.Press + isSecondaryPressed 监听鼠标右键点击；
 * - 在光标点击的相对像素点转换为 DpOffset 并精准唤起 [StudioDropdownMenu]；
 * - 提供快速复制模型名称与 ID、连通性/延迟测速、启用/禁用切换、压缩策略配置、规格参数查看与编辑/删除。
 */
@Composable
fun UniversalModelContextMenuArea(
    state: UniversalModelCardUiState,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit
) {
    var showMenu by remember { mutableStateOf(false) }
    var menuOffset by remember { mutableStateOf(DpOffset.Zero) }
    val density = LocalDensity.current
    val platform = LocalDesktopPlatform.current
    val s = strings()

    Box(
        modifier = modifier
            .pointerInput(state.title, state.subtitle) {
                awaitPointerEventScope {
                    while (true) {
                        val event = awaitPointerEvent()
                        if (event.type == PointerEventType.Press && event.buttons.isSecondaryPressed) {
                            event.changes.forEach { it.consume() }
                            val pos = event.changes.first().position
                            menuOffset = with(density) {
                                DpOffset(pos.x.toDp(), pos.y.toDp())
                            }
                            showMenu = true
                        }
                    }
                }
            }
    ) {
        content()

        StudioDropdownMenu(
            expanded = showMenu,
            onDismissRequest = { showMenu = false },
            offset = menuOffset,
            modifier = Modifier.widthIn(min = 200.dp, max = 260.dp)
        ) {
            val isZh = s.commonCopied.contains("已")

            // 1. 📋 复制模型显示名称
            val copyNameLabel = if (isZh) "复制模型名称" else "Copy Model Name"
            StudioDropdownMenuItem(
                text = copyNameLabel,
                leadingIcon = {
                    Icon(
                        Icons.Outlined.ContentCopy,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                },
                onClick = {
                    showMenu = false
                    if (platform.copyToClipboard(state.title)) {
                        UiEventBus.showNotice(s.commonCopied, NoticeKind.SUCCESS)
                    }
                }
            )

            // 2. 🆔 复制底层模型 ID (subtitle 若与 title 不同)
            val modelId = state.subtitle
            if (!modelId.isNullOrBlank() && modelId != state.title) {
                val copyIdLabel = if (isZh) "复制模型 ID" else "Copy Model ID"
                StudioDropdownMenuItem(
                    text = copyIdLabel,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.Fingerprint,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    },
                    onClick = {
                        showMenu = false
                        if (platform.copyToClipboard(modelId)) {
                            UiEventBus.showNotice(s.commonCopied, NoticeKind.SUCCESS)
                        }
                    }
                )
            }

            StudioMenuDivider()

            // 3. ⚡ 触发连通性/延迟测速
            if (state.onTest != null) {
                StudioDropdownMenuItem(
                    text = s.modelsTestConnection,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.Speed,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                    },
                    onClick = {
                        showMenu = false
                        state.onTest.invoke()
                    }
                )
            }

            // 4. 🔄 切换启用/禁用状态
            val toggleLabel = if (state.isEnabled) {
                if (isZh) "禁用此模型" else "Disable Model"
            } else {
                if (isZh) "启用此模型" else "Enable Model"
            }
            StudioDropdownMenuItem(
                text = toggleLabel,
                leadingIcon = {
                    Icon(
                        if (state.isEnabled) Icons.Outlined.VisibilityOff else Icons.Outlined.CheckCircle,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = if (state.isEnabled) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary
                    )
                },
                onClick = {
                    showMenu = false
                    state.onToggleEnabled()
                }
            )

            // 5. ⚙️ 上下文压缩策略
            StudioDropdownMenuItem(
                text = s.modelsCompressionPolicy,
                leadingIcon = {
                    Icon(
                        Icons.Outlined.Tune,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                },
                onClick = {
                    showMenu = false
                    state.onEditCompressionPolicy()
                }
            )

            // 6. 👁️ 查看多模态视觉详情
            if (state.onOpenVisionDetail != null) {
                StudioDropdownMenuItem(
                    text = s.modelsVision,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.Visibility,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    },
                    onClick = {
                        showMenu = false
                        state.onOpenVisionDetail.invoke()
                    }
                )
            }

            // 7. 🧠 深度思考详情
            if (state.onOpenReasoningDetail != null) {
                StudioDropdownMenuItem(
                    text = s.modelsReasoning,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.Psychology,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    },
                    onClick = {
                        showMenu = false
                        state.onOpenReasoningDetail.invoke()
                    }
                )
            }

            // 8. ℹ️ 模型规格详情
            if (state.onOpenInfoDetail != null) {
                StudioDropdownMenuItem(
                    text = s.modelsSpecsDesc,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.Info,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    },
                    onClick = {
                        showMenu = false
                        state.onOpenInfoDetail.invoke()
                    }
                )
            }

            // 9. ✏️ 编辑模型配置
            if (state.onEdit != null) {
                StudioDropdownMenuItem(
                    text = s.modelsEditModel,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.Edit,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    },
                    onClick = {
                        showMenu = false
                        state.onEdit.invoke()
                    }
                )
            }

            // 10. 🗑️ 物理删除模型 (危险红)
            if (state.onDelete != null) {
                StudioMenuDivider()
                StudioDropdownMenuItem(
                    text = s.modelsDeleteModel,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.Delete,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.error
                        )
                    },
                    isDestructive = true,
                    onClick = {
                        showMenu = false
                        state.onDelete.invoke()
                    }
                )
            }
        }
    }
}
