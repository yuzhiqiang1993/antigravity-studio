package com.yuzhiqiang.antigravity.update.model

sealed interface DownloadProgress {
    data class Progress(
        val bytesDownloaded: Long,
        val totalBytes: Long,
        val progressRatio: Float,
        val speedBytesPerSec: Long
    ) : DownloadProgress

    data class Completed(
        val artifact: DownloadedUpdateArtifact,
        val fromCache: Boolean = false
    ) : DownloadProgress
}
