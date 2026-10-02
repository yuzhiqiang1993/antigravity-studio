package com.yuzhiqiang.antigravity.ui.platform

import androidx.compose.runtime.staticCompositionLocalOf
import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform

/** 由桌面组合根提供，缺失装配时立即失败，避免页面静默回退到真实平台单例。 */
val LocalDesktopPlatform = staticCompositionLocalOf<DesktopPlatform> {
    error("DesktopPlatform 未装配")
}
