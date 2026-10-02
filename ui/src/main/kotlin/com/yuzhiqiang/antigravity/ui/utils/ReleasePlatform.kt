package com.yuzhiqiang.antigravity.ui.utils

import com.yuzhiqiang.antigravity.domain.model.platform.DesktopEnvironment
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo

internal fun ReleaseInfo.currentPlatformAsset(environment: DesktopEnvironment) = resolvePlatformAsset(
    osName = environment.osName,
    osArch = environment.osArch
)
