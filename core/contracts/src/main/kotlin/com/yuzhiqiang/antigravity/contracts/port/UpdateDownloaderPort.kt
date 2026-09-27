package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import kotlinx.coroutines.flow.Flow

/**
 * 远程更新检查、缓存查找与下载端口（由 :data 模块实现并提供）。
 */
interface UpdateDownloaderPort {
    suspend fun checkUpdate(currentVersion: String): Result<ReleaseInfo?>
    suspend fun findCachedArtifact(asset: ReleaseAsset, version: String): DownloadedUpdateArtifact?
    fun download(asset: ReleaseAsset, version: String): Flow<DownloadProgress>
}
