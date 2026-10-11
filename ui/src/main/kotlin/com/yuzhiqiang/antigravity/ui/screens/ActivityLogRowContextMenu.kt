package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AccountCircle
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Fingerprint
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material.icons.outlined.Visibility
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
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenu
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem
import com.yuzhiqiang.antigravity.ui.components.StudioMenuDivider
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus

/**
 * 桌面端活动日志行原生右键上下文菜单容器 (ActivityLogRowContextMenuArea):
 *
 * 遵循 `/kmp-spec` 桌面端交互指南：
 * - 基于 PointerEventType.Press + isSecondaryPressed 精准捕获鼠标右键；
 * - 右键点击未选中的行时，即刻执行 [onSelect] 聚焦当前条目；
 * - 在光标位置弹出 [StudioDropdownMenu]，支持查看详情、复制请求 ID、路径、路由账号与错误日志。
 */
@Composable
internal fun ActivityLogRowContextMenuArea(
    uiModel: ActivityLogRowUiModel,
    onSelect: () -> Unit,
    modifier: Modifier = Modifier,
    s: Strings? = null,
    onCopyNotice: ((String) -> Unit)? = null,
    content: @Composable () -> Unit
) {
    val strings = s ?: LocalStrings.current
    var showMenu by remember { mutableStateOf(false) }
    var menuOffset by remember { mutableStateOf(DpOffset.Zero) }
    val density = LocalDensity.current
    val platform = LocalDesktopPlatform.current

    fun notifyCopied(text: String) {
        if (onCopyNotice != null) {
            onCopyNotice(text)
        } else {
            UiEventBus.showNotice(text, NoticeKind.SUCCESS)
        }
    }

    Box(
        modifier = modifier
            .pointerInput(uiModel.id) {
                awaitPointerEventScope {
                    while (true) {
                        val event = awaitPointerEvent()
                        if (event.type == PointerEventType.Press && event.buttons.isSecondaryPressed) {
                            event.changes.forEach { it.consume() }
                            val pos = event.changes.first().position
                            menuOffset = with(density) {
                                DpOffset(pos.x.toDp(), pos.y.toDp())
                            }
                            onSelect()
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
            modifier = Modifier.widthIn(min = 190.dp, max = 260.dp)
        ) {
            // 1. 👁️ 查看请求详情
            StudioDropdownMenuItem(
                text = strings.activityDetailTitle,
                leadingIcon = {
                    Icon(
                        Icons.Outlined.Visibility,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.primary
                    )
                },
                onClick = {
                    showMenu = false
                    onSelect()
                }
            )

            StudioMenuDivider()

            // 2. 🆔 复制请求 ID
            val isZh = strings.commonCopied.contains("已")
            val copyIdLabel = if (isZh) "复制请求 ID" else "Copy Request ID"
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
                    if (platform.copyToClipboard(uiModel.id)) {
                        notifyCopied(strings.commonCopied)
                    }
                }
            )

            // 3. 🔗 复制请求路径
            val copyPathLabel = if (isZh) "复制请求路径" else "Copy Request Path"
            StudioDropdownMenuItem(
                text = copyPathLabel,
                leadingIcon = {
                    Icon(
                        Icons.Outlined.Link,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                },
                onClick = {
                    showMenu = false
                    if (platform.copyToClipboard(uiModel.path)) {
                        notifyCopied(strings.commonCopied)
                    }
                }
            )

            // 4. 💬 复制会话 ID（若有）
            uiModel.sessionId?.let { sid ->
                StudioDropdownMenuItem(
                    text = strings.accountsPoolAssignedSessionIdCopied.replace("已复制", "复制"),
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.ChatBubbleOutline,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    },
                    onClick = {
                        showMenu = false
                        if (platform.copyToClipboard(sid)) {
                            notifyCopied(strings.accountsPoolAssignedSessionIdCopied)
                        }
                    }
                )
            }

            // 5. 👤 复制路由账号（若有）
            uiModel.accountBadge?.let { accBadge ->
                StudioDropdownMenuItem(
                    text = strings.accountsCopiedEmail.replace("已复制", "复制"),
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.AccountCircle,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    },
                    onClick = {
                        showMenu = false
                        if (platform.copyToClipboard(accBadge.displayEmail)) {
                            notifyCopied(strings.accountsCopiedEmail)
                        }
                    }
                )
            }

            // 6. 🤖 复制上游模型（若有）
            uiModel.upstreamModel?.let { upstreamModel ->
                StudioDropdownMenuItem(
                    text = strings.activityDetailCopyUpstreamModel,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.Dns,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    },
                    onClick = {
                        showMenu = false
                        if (platform.copyToClipboard(upstreamModel)) {
                            notifyCopied(strings.commonCopied)
                        }
                    }
                )
            }

            // 6. ⚠️ 复制错误信息（若有异常）
            uiModel.errorMessage?.let { errMsg ->
                StudioMenuDivider()
                StudioDropdownMenuItem(
                    text = strings.activityDetailCopyError,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.ErrorOutline,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.error
                        )
                    },
                    onClick = {
                        showMenu = false
                        if (platform.copyToClipboard(errMsg)) {
                            notifyCopied(strings.commonCopied)
                        }
                    }
                )
            }
        }
    }
}
