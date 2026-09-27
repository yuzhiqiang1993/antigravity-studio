package com.yuzhiqiang.antigravity.services.update

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.app.update.UpdateService
import com.yuzhiqiang.antigravity.contracts.port.UpdateDownloaderPort
import com.yuzhiqiang.antigravity.contracts.port.UpdateInstallerPort
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.withContext

class DefaultUpdateService(
    private val configStore: ConfigRepository,
    private val checkRemote: suspend (String) -> Result<ReleaseInfo?>,
    private val findCached: suspend (ReleaseAsset, String) -> DownloadedUpdateArtifact?,
    private val downloadArtifact: (ReleaseAsset, String) -> Flow<DownloadProgress>,
    private val launchInstaller: suspend (DownloadedUpdateArtifact) -> Result<Unit>,
    private val revealInFolder: suspend (String) -> Result<Unit>,
    private val clock: () -> Long = System::currentTimeMillis
) : UpdateService {

    constructor(
        configStore: ConfigRepository,
        downloader: UpdateDownloaderPort,
        installer: UpdateInstallerPort,
        clock: () -> Long = System::currentTimeMillis
    ) : this(
        configStore = configStore,
        checkRemote = downloader::checkUpdate,
        findCached = downloader::findCachedArtifact,
        downloadArtifact = downloader::download,
        launchInstaller = installer::launchInstaller,
        revealInFolder = installer::revealInFolder,
        clock = clock
    )

    override val config get() = configStore.configState

    override suspend fun checkUpdate(currentVersion: String): Result<ReleaseInfo?> = withContext(Dispatchers.IO) {
        val result = checkRemote(currentVersion)
        currentCoroutineContext().ensureActive()
        (result.exceptionOrNull() as? CancellationException)?.let { throw it }
        configStore.updateConfig { it.copy(lastCheckUpdateTimestamp = clock()) }
        result
    }

    override suspend fun findCachedArtifact(asset: ReleaseAsset, version: String): DownloadedUpdateArtifact? =
        withContext(Dispatchers.IO) {
            findCached(asset, version)
        }

    override fun download(asset: ReleaseAsset, version: String): Flow<DownloadProgress> = flow {
        emitAll(downloadArtifact(asset, version))
    }

    override suspend fun install(artifact: DownloadedUpdateArtifact): Result<Unit> =
        launchInstaller(artifact)

    override suspend fun showInFolder(filePath: String): Result<Unit> =
        revealInFolder(filePath)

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
