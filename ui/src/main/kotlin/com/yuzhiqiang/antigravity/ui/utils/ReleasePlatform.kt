package com.yuzhiqiang.antigravity.ui.utils

import com.yuzhiqiang.antigravity.update.model.ReleaseInfo

internal fun ReleaseInfo.currentPlatformAsset() = resolvePlatformAsset(
    osName = System.getProperty("os.name", ""),
    osArch = System.getProperty("os.arch", "")
)
