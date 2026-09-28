package com.yuzhiqiang.antigravity.host.events

import com.yuzhiqiang.antigravity.domain.model.host.HostEvent
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow

/**
 * 全局宿主事件分发与订阅中枢。
 * 承载文件变更和进程退出事件，解耦被动监听源与业务响应逻辑。
 */
object HostEventHub {

    private val _events = MutableSharedFlow<HostEvent>(
        extraBufferCapacity = 64,
        onBufferOverflow = BufferOverflow.DROP_OLDEST
    )
    val events: SharedFlow<HostEvent> = _events.asSharedFlow()

    /**
     * 发布事件（线程安全、非阻塞）
     */
    fun emit(event: HostEvent) {
        if (!_events.tryEmit(event)) {
            AppLog.w("HostEventHub") { "事件缓冲区已满，丢弃事件: $event" }
        }
    }
}
