package com.yuzhiqiang.antigravity.contracts.app.settings

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import kotlinx.coroutines.flow.StateFlow

interface ConfigRepository {
    val configState: StateFlow<AppConfig>
    val currentConfig: AppConfig

    /** Applies the transform to the latest configuration; persistence failures propagate. */
    fun updateConfig(transform: (AppConfig) -> AppConfig)
}
