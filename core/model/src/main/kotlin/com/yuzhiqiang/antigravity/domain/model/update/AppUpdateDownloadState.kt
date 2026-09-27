package com.yuzhiqiang.antigravity.domain.model.update

/**
 * 客户端下载更新的状态模型
 */
sealed class AppUpdateDownloadState {
    data object Idle : AppUpdateDownloadState()

    data class Downloading(
        val bytesDownloaded: Long,
        val totalBytes: Long,
        val progressRatio: Float,
        val speedBytesPerSec: Long
    ) : AppUpdateDownloadState()

    data class Completed(
        val artifact: DownloadedUpdateArtifact
    ) : AppUpdateDownloadState() {
        val targetPath: String get() = artifact.filePath
    }

    data class Failed(
        val error: String
    ) : AppUpdateDownloadState()
}
