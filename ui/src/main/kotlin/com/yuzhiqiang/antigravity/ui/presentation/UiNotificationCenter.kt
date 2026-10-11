package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.components.NoticeState
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * 受管的 UI 通知与全局确认对话框中心。
 * 通过 Koin 单例注入管理，解除全局静态单例状态污染与并发冲突。
 */
class UiNotificationCenter(
    private val debounceWindowMs: Long = 1000L
) {

    data class ConfirmDialogState(
        val title: String,
        val message: String,
        val confirmLabel: String? = null,
        val cancelLabel: String? = null,
        val isDestructive: Boolean = false,
        val onConfirm: () -> Unit,
        val onDismiss: (() -> Unit)? = null
    )

    private val _notice = MutableStateFlow<NoticeState?>(null)
    val notice: StateFlow<NoticeState?> = _notice.asStateFlow()

    private val _confirmDialog = MutableStateFlow<ConfirmDialogState?>(null)
    val confirmDialog: StateFlow<ConfirmDialogState?> = _confirmDialog.asStateFlow()

    private val _globalRefreshEvents = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val globalRefreshEvents: SharedFlow<Unit> = _globalRefreshEvents.asSharedFlow()

    @Volatile
    private var lastNoticeMessage: String? = null
    @Volatile
    private var lastNoticeTime: Long = 0L

    @Synchronized
    fun showNotice(message: String, kind: NoticeKind = NoticeKind.SUCCESS) {
        val now = System.currentTimeMillis()
        if (message == lastNoticeMessage && (now - lastNoticeTime) < debounceWindowMs) {
            return
        }
        lastNoticeMessage = message
        lastNoticeTime = now
        _notice.value = NoticeState(message = message, kind = kind)
    }

    @Synchronized
    fun dismissNotice() {
        lastNoticeMessage = null
        _notice.value = null
    }

    @Synchronized
    fun showConfirmDialog(state: ConfirmDialogState) {
        _confirmDialog.value = state
    }

    @Synchronized
    fun dismissConfirmDialog() {
        _confirmDialog.value = null
    }

    @Synchronized
    fun triggerGlobalRefresh() {
        _globalRefreshEvents.tryEmit(Unit)
    }

    @Synchronized
    fun reset() {
        lastNoticeMessage = null
        _notice.value = null
        _confirmDialog.value = null
    }
}
