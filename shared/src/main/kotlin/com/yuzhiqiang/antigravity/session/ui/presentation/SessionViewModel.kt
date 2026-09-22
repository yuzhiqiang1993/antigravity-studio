package com.yuzhiqiang.antigravity.session.ui.presentation

import androidx.lifecycle.ViewModel

class SessionViewModel(runtime: com.yuzhiqiang.antigravity.ui.presentation.AppRuntime) : ViewModel() {
    private val delegate = runtime.sessionDelegate

    val uiState get() = delegate.uiState

    fun onIntent(intent: SessionIntent) = delegate.onIntent(intent)
}
