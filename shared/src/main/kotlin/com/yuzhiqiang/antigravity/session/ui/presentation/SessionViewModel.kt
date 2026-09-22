package com.yuzhiqiang.antigravity.session.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.session.domain.repository.SessionRepository

class SessionViewModel(
    sessionRepository: SessionRepository
) : ViewModel() {

    private val delegate = SessionDelegate(
        scope = viewModelScope,
        sessionRepository = sessionRepository,
        dispatchers = DefaultAppDispatchers()
    )

    val uiState get() = delegate.uiState

    fun onIntent(intent: SessionIntent) = delegate.onIntent(intent)
}
