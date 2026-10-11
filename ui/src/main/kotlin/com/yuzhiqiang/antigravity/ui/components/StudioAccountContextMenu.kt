package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Fingerprint
import androidx.compose.material.icons.outlined.Key
import androidx.compose.material.icons.outlined.LocalOffer
import androidx.compose.material.icons.outlined.Refresh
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
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus

/**
 * 桌面端账号卡片原生右键上下文菜单容器 (StudioAccountContextMenuArea):
 *
 * 遵循 `/kmp-spec` 桌面端交互指南：
 * - 基于 PointerEventType.Press + isSecondaryPressed 监听鼠标右键点击；
 * - 在光标点击的相对像素点转换为 DpOffset 并精准唤起 [StudioDropdownMenu]；
 * - 提供快速复制邮箱、复制账号 ID、刷新配额、设为主用、唤醒测试、标签管理与物理删除等高频操作。
 */
@Composable
fun StudioAccountContextMenuArea(
    account: AccountCardUiModel,
    actions: AccountCardActions,
    modifier: Modifier = Modifier,
    isPrimary: Boolean = false,
    content: @Composable () -> Unit
) {
    var showMenu by remember { mutableStateOf(false) }
    var menuOffset by remember { mutableStateOf(DpOffset.Zero) }
    val density = LocalDensity.current
    val platform = LocalDesktopPlatform.current
    val s = strings()

    Box(
        modifier = modifier
            .pointerInput(account.id) {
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
            modifier = Modifier.widthIn(min = 190.dp, max = 250.dp)
        ) {
            // 1. 📋 复制账号邮箱
            StudioDropdownMenuItem(
                text = s.accountsCopiedEmail.replace("已复制", "复制"),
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
                    if (platform.copyToClipboard(account.email)) {
                        actions.onCopyEmail?.invoke() ?: UiEventBus.showNotice(s.accountsCopiedEmail, NoticeKind.SUCCESS)
                    }
                }
            )

            // 2. 🆔 复制账号 ID
            val isZh = s.commonCopied.contains("已")
            val copyIdLabel = if (isZh) "复制账号 ID" else "Copy Account ID"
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
                    if (platform.copyToClipboard(account.id)) {
                        UiEventBus.showNotice(s.commonCopied, NoticeKind.SUCCESS)
                    }
                }
            )

            // 3. 🔑 复制刷新凭据
            StudioDropdownMenuItem(
                text = s.accountsCopyToken,
                leadingIcon = {
                    Icon(
                        Icons.Outlined.Key,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                },
                onClick = {
                    showMenu = false
                    actions.onCopyToken.invoke()
                }
            )

            StudioMenuDivider()

            // 4. 🔄 刷新配额与状态
            StudioDropdownMenuItem(
                text = s.accountsRefreshThisTooltip,
                leadingIcon = {
                    Icon(
                        Icons.Outlined.Refresh,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.primary
                    )
                },
                onClick = {
                    showMenu = false
                    actions.onRefresh()
                }
            )

            // 5. ⚡ 唤醒与测试
            if (actions.onWake != null) {
                StudioDropdownMenuItem(
                    text = s.accountsWakeMenuLabel,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.Bolt,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    },
                    onClick = {
                        showMenu = false
                        actions.onWake.invoke()
                    }
                )
            }

            // 6. ⭐ 设为当前活跃账号 (非当前主用时显示)
            if (!isPrimary) {
                StudioDropdownMenuItem(
                    text = s.accountsSetAsActiveTooltip,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.CheckCircle,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                    },
                    onClick = {
                        showMenu = false
                        actions.onSetActive.invoke()
                    }
                )
            }

            // 7. 🏷️ 管理标签
            if (actions.onManageTags != null) {
                StudioDropdownMenuItem(
                    text = s.accountsTagManage,
                    leadingIcon = {
                        Icon(
                            Icons.Outlined.LocalOffer,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    },
                    onClick = {
                        showMenu = false
                        actions.onManageTags.invoke()
                    }
                )
            }

            // 8. 🌐 专属网络代理配置
            if (actions.onConfigureProxy != null) {
                StudioDropdownMenuItem(
                    text = s.accountsProxyConfigTitle,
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
                        actions.onConfigureProxy.invoke()
                    }
                )
            }

            StudioMenuDivider()

            // 9. 🗑️ 移除此账号 (危险操作红字)
            StudioDropdownMenuItem(
                text = s.accountsDeleteThisTooltip,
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
                    actions.onDelete()
                }
            )
        }
    }
}
