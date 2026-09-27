package com.yuzhiqiang.antigravity.ui.di

import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.presentation.UiNotificationCenter
import org.koin.dsl.module

/**
 * UI 表现层专用 Koin DI 模块。
 * 纯净 UI 领域定义，对应用引擎与底层架构依赖零感知。
 */
val uiModule = module {
    single {
        UiNotificationCenter().also { center ->
            UiEventBus.initialize(center)
        }
    }
}
