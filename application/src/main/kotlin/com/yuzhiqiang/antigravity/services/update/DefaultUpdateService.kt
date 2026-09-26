package com.yuzhiqiang.antigravity.services.update

import com.yuzhiqiang.antigravity.contracts.app.update.UpdateService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.update.engine.AppUpdateDownloader
import com.yuzhiqiang.antigravity.update.engine.AppUpdateInstaller
import com.yuzhiqiang.antigravity.update.engine.UpdateChecker
import com.yuzhiqiang.antigravity.update.model.DownloadProgress
import com.yuzhiqiang.antigravity.update.model.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.update.model.ReleaseAsset
import com.yuzhiqiang.antigravity.update.model.ReleaseInfo
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.withContext
import java.io.File

class DefaultUpdateService(
    private val configStore: ConfigRepository,
    private val checkRemote: suspend (String) -> Result<ReleaseInfo?> = { UpdateChecker.checkUpdate(it) },
    private val resolveTarget: (String) -> File = AppUpdateDownloader::resolveTargetFile,
    private val validateCache: suspend (ReleaseAsset, String, File) -> DownloadedUpdateArtifact? =
        { asset, version, file -> AppUpdateDownloader.tryValidateExistingArtifact(asset, version, file) },
    private val transfer: (ReleaseAsset, String, File) -> Flow<DownloadProgress> =
        { asset, version, file -> AppUpdateDownloader.download(asset, version, file) },
    private val launchInstaller: suspend (DownloadedUpdateArtifact) -> Result<Unit> = { AppUpdateInstaller.launchInstaller(it) },
    private val revealFile: suspend (File) -> Result<Unit> = AppUpdateInstaller::showInFolder,
    private val clock: () -> Long = System::currentTimeMillis
) : UpdateService {
    override val config get() = configStore.configState

    override suspend fun checkUpdate(currentVersion: String): Result<ReleaseInfo?> = withContext(Dispatchers.IO) {
        val result = checkRemote(currentVersion)
        currentCoroutineContext().ensureActive()
        (result.exceptionOrNull() as? CancellationException)?.let { throw it }
        configStore.updateConfig { it.copy(lastCheckUpdateTimestamp = clock()) }
        result
    }

    override suspend fun findCachedArtifact(asset: ReleaseAsset, version: String) = withContext(Dispatchers.IO) {
        validateCache(asset, version, resolveTarget(asset.name))
    }

    override fun download(asset: ReleaseAsset, version: String): Flow<DownloadProgress> = flow {
        val target = resolveTarget(asset.name)
        if (target.exists()) {
            val cached = validateCache(asset, version, target)
            currentCoroutineContext().ensureActive()
            if (cached != null) {
                emit(DownloadProgress.Completed(cached, fromCache = true))
                return@flow
            }
            require(target.isFile && target.delete()) { "无法清理已有更新文件：${target.absolutePath}" }
        }
        emitAll(transfer(asset, version, target))
    }.flowOn(Dispatchers.IO)

    override suspend fun install(artifact: DownloadedUpdateArtifact) = launchInstaller(artifact)
    override suspend fun showInFolder(filePath: String) = revealFile(File(filePath))

    override suspend fun ignoreVersion(version: String) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(ignoredVersion = version) }
    }

    override suspend fun updateAutoCheck(enabled: Boolean) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(autoCheckUpdate = enabled) }
    }

    override suspend fun updateIncludePrerelease(enabled: Boolean) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(includePrerelease = enabled) }
    }
}
