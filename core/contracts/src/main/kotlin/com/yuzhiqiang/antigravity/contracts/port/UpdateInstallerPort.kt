package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact

/**
 * 跨平台更新安装器调度与文件管理器展示端口（由 :desktopApp 桌面模块实现）。
 */
interface UpdateInstallerPort {
    suspend fun launchInstaller(artifact: DownloadedUpdateArtifact): Result<Unit>
    suspend fun revealInFolder(filePath: String): Result<Unit>
}
