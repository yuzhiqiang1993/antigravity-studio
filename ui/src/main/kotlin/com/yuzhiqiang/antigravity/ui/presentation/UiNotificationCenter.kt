package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.components.NoticeState
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.receiveAsFlow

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
    /**
     * 兼容性状态流，提供当前已生效的最新通知状态快照。
     */
    val notice: StateFlow<NoticeState?> = _notice.asStateFlow()

    private val _noticeEvents = Channel<NoticeState>(capacity = Channel.BUFFERED)
    /**
     * 基于缓冲 [Channel] 导出的单次通知事件流（遵循 MVI/UDF 瞬态副作用契约）。
     * 确保多条连续到达的瞬态提示不会因 StateFlow 合并或重组丢失。
     */
    val noticeEvents: Flow<NoticeState> = _noticeEvents.receiveAsFlow()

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
        val state = NoticeState(message = message, kind = kind)
        _notice.value = state
        _noticeEvents.trySend(state)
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
        while (_noticeEvents.tryReceive().isSuccess) {
            // 排空 channel 缓冲区残留事件
        }
    }
}
