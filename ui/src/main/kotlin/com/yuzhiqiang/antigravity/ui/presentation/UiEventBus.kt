package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.components.NoticeState
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow

/**
 * 全局 UI 事件总线门面：向后兼容桥接到受管的 [UiNotificationCenter]。
 * 解耦各领域 ViewModel 对 AppViewModel 的回调依赖。
 */
object UiEventBus {

    @Volatile
    private var delegate: UiNotificationCenter? = null

    fun initialize(center: UiNotificationCenter) {
        delegate = center
    }

    data class ConfirmDialogState(
        val title: String,
        val message: String,
        val confirmLabel: String? = null,
        val cancelLabel: String? = null,
        val isDestructive: Boolean = false,
        val onConfirm: () -> Unit,
        val onDismiss: (() -> Unit)? = null
    ) {
        fun toNotificationCenterState() = UiNotificationCenter.ConfirmDialogState(
            title = title,
            message = message,
            confirmLabel = confirmLabel,
            cancelLabel = cancelLabel,
            isDestructive = isDestructive,
            onConfirm = onConfirm,
            onDismiss = onDismiss
        )
    }

    private val fallbackCenter = UiNotificationCenter()
    private val activeCenter: UiNotificationCenter get() = delegate ?: fallbackCenter

    // region Notice
    val notice: StateFlow<NoticeState?> get() = activeCenter.notice
    val noticeEvents: kotlinx.coroutines.flow.Flow<NoticeState> get() = activeCenter.noticeEvents

    fun showNotice(message: String, kind: NoticeKind = NoticeKind.SUCCESS) {
        activeCenter.showNotice(message, kind)
    }

    fun dismissNotice() {
        activeCenter.dismissNotice()
    }
    // endregion

    // region ConfirmDialog
    val confirmDialog: StateFlow<UiNotificationCenter.ConfirmDialogState?> get() = activeCenter.confirmDialog

    fun showConfirmDialog(state: ConfirmDialogState) {
        activeCenter.showConfirmDialog(state.toNotificationCenterState())
    }

    fun showConfirmDialog(state: UiNotificationCenter.ConfirmDialogState) {
        activeCenter.showConfirmDialog(state)
    }

    fun dismissConfirmDialog() {
        activeCenter.dismissConfirmDialog()
    }
    // endregion

    // region GlobalRefresh
    val globalRefreshEvents: SharedFlow<Unit> get() = activeCenter.globalRefreshEvents

    fun triggerGlobalRefresh() {
        activeCenter.triggerGlobalRefresh()
    }
    // endregion

    fun reset() {
        activeCenter.reset()
    }
}
