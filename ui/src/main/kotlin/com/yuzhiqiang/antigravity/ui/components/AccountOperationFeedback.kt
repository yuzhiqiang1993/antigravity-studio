package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.runtime.Immutable

enum class AccountOperation { REFRESH, SWITCH }

@Immutable
data class AccountOperationFeedback(
    val id: Long,
    val message: String,
    val kind: NoticeKind? = null
) {
    val running: Boolean get() = kind == null
}

internal fun operationFeedbackIcon(feedback: AccountOperationFeedback): androidx.compose.ui.graphics.vector.ImageVector =
    when (feedback.kind) {
        NoticeKind.SUCCESS -> androidx.compose.material.icons.Icons.Outlined.Check
        NoticeKind.WARNING -> androidx.compose.material.icons.Icons.Outlined.WarningAmber
        NoticeKind.ERROR -> androidx.compose.material.icons.Icons.Outlined.ErrorOutline
        else -> androidx.compose.material.icons.Icons.Outlined.Refresh
    }
