package com.yuzhiqiang.antigravity.session.domain.manager

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * 会话生命周期与活跃状态管理器
 */
interface SessionManager {
    /** 当前选中的活跃会话 ID */
    val activeSessionId: StateFlow<String?>

    /** 切换选中的活跃会话 */
    fun selectSession(sessionId: String?)
}

class DefaultSessionManager : SessionManager {
    private val _activeSessionId = MutableStateFlow<String?>(null)
    override val activeSessionId: StateFlow<String?> = _activeSessionId.asStateFlow()

    override fun selectSession(sessionId: String?) {
        _activeSessionId.value = sessionId
    }
}
