package com.yuzhiqiang.antigravity.contracts.fixtures

import com.yuzhiqiang.antigravity.contracts.app.update.UpdateService
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow

class FakeUpdateService : UpdateService {
    override val config = MutableStateFlow(AppConfig())
    var check: suspend () -> Result<ReleaseInfo?> = { error("Unexpected update check") }
    var cached: suspend () -> DownloadedUpdateArtifact? = { null }
    var transfer: () -> Flow<DownloadProgress> = { error("Unexpected download") }
    var installer: suspend (DownloadedUpdateArtifact) -> Result<Unit> = { error("Unexpected install") }
    var reveal: suspend (String) -> Result<Unit> = { error("Unexpected reveal") }
    var beforeSave: suspend () -> Unit = {}

    override suspend fun checkUpdate(currentVersion: String): Result<ReleaseInfo?> {
        val result = check()
        beforeSave()
        config.value = config.value.copy(lastCheckUpdateTimestamp = 123L)
        return result
    }
    override suspend fun findCachedArtifact(asset: ReleaseAsset, version: String) = cached()
    override fun download(asset: ReleaseAsset, version: String) = transfer()
    override suspend fun install(artifact: DownloadedUpdateArtifact) = installer(artifact)
    override suspend fun showInFolder(filePath: String) = reveal(filePath)
    override suspend fun ignoreVersion(version: String) {
        beforeSave()
        config.value = config.value.copy(ignoredVersion = version)
    }
    override suspend fun updateAutoCheck(enabled: Boolean) {
        beforeSave()
        config.value = config.value.copy(autoCheckUpdate = enabled)
    }
    override suspend fun updateIncludePrerelease(enabled: Boolean) {
        beforeSave()
        config.value = config.value.copy(includePrerelease = enabled)
    }
}
