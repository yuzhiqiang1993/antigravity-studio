package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.runtime.Composable
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.dialogs.ConfirmDialog


/**
 * 5. 删除确认对话框
 */
@Composable
fun SessionDeleteConfirmDialog(
    targetIds: List<String>,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit
) {
    val s = strings()
    ConfirmDialog(
        title = s.sessionsDeleteConfirmTitle,
        message = s.sessionsDeleteConfirmDesc,
        isDestructive = true,
        confirmLabel = s.sessionsBatchDeleteCount(targetIds.size),
        onConfirm = onConfirm,
        onDismiss = onDismiss
    )
}
