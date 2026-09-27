package com.yuzhiqiang.antigravity.contracts.app.update

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.StateFlow

interface UpdateService {
    val config: StateFlow<AppConfig>
    suspend fun checkUpdate(currentVersion: String): Result<ReleaseInfo?>
    suspend fun findCachedArtifact(asset: ReleaseAsset, version: String): DownloadedUpdateArtifact?
    fun download(asset: ReleaseAsset, version: String): Flow<DownloadProgress>
    suspend fun install(artifact: DownloadedUpdateArtifact): Result<Unit>
    suspend fun showInFolder(filePath: String): Result<Unit>
    suspend fun ignoreVersion(version: String)
    suspend fun updateAutoCheck(enabled: Boolean)
    suspend fun updateIncludePrerelease(enabled: Boolean)
}
