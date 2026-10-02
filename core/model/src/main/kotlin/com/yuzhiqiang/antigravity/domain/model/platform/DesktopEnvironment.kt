package com.yuzhiqiang.antigravity.domain.model.platform

/** 桌面入口采集的只读环境快照，UI 仅据此选择展示规则。 */
data class DesktopEnvironment(
    val osName: String,
    val osArch: String,
    val userHome: String,
    val processorCount: Int,
    val maxMemoryMb: Long,
    val renderApi: String? = null,
    val isHeadless: Boolean = false,
    val isBatterySaver: Boolean = false,
    val forceLowSpec: Boolean? = null,
) {
    val isMac: Boolean get() = osName.contains("mac", ignoreCase = true) || osName.contains("darwin", ignoreCase = true)
    val isWindows: Boolean get() = !isMac && osName.contains("win", ignoreCase = true)
}
